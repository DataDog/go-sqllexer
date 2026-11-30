//go:build ignore

package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

type samples struct {
	ns     []float64
	bytes  []float64
	allocs []float64
}

func parseBenchFile(path string) (map[string]*samples, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	res := make(map[string]*samples)
	var order []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}
		name := stripCPUCount(fields[0])
		if _, err := strconv.ParseInt(fields[1], 10, 64); err != nil {
			continue
		}
		s, ok := res[name]
		if !ok {
			s = &samples{}
			res[name] = s
			order = append(order, name)
		}
		for i := 2; i+1 < len(fields); i += 2 {
			val, err := strconv.ParseFloat(fields[i], 64)
			if err != nil {
				continue
			}
			switch fields[i+1] {
			case "ns/op":
				s.ns = append(s.ns, val)
			case "B/op":
				s.bytes = append(s.bytes, val)
			case "allocs/op":
				s.allocs = append(s.allocs, val)
			}
		}
	}
	return res, order, sc.Err()
}

func stripCPUCount(name string) string {
	idx := strings.LastIndexByte(name, '-')
	if idx <= 0 {
		return name
	}
	if _, err := strconv.Atoi(name[idx+1:]); err == nil {
		return name[:idx]
	}
	return name
}

func stats(xs []float64) (med, lo, hi float64) {
	if len(xs) == 0 {
		return 0, 0, 0
	}
	cp := append([]float64(nil), xs...)
	sort.Float64s(cp)
	lo, hi = cp[0], cp[len(cp)-1]
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		med = cp[mid]
	} else {
		med = (cp[mid-1] + cp[mid]) / 2
	}
	return med, lo, hi
}

func mannWhitneyPValue(a, b []float64) float64 {
	n1, n2 := len(a), len(b)
	if n1 == 0 || n2 == 0 {
		return 1.0
	}
	u := 0.0
	for _, x := range a {
		for _, y := range b {
			if x < y {
				u += 1.0
			} else if x == y {
				u += 0.5
			}
		}
	}
	maxU := float64(n1 * n2)
	uMin := math.Min(u, maxU-u)
	if n1+n2 <= 20 {
		total := comb(n1+n2, n1)
		if total == 0 {
			return 1.0
		}
		k := int(math.Floor(uMin + 1e-9))
		ways := countULeq(n1, n2, k)
		p := 2.0 * float64(ways) / float64(total)
		if p > 1.0 {
			p = 1.0
		}
		return p
	}
	mean := maxU / 2.0
	std := math.Sqrt(maxU * float64(n1+n2+1) / 12.0)
	if std == 0 {
		return 1.0
	}
	z := math.Abs(u-mean) / std
	return math.Erfc(z / math.Sqrt2)
}

func comb(n, k int) uint64 {
	if k < 0 || k > n {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	var res uint64 = 1
	for i := 1; i <= k; i++ {
		res = res * uint64(n-k+i) / uint64(i)
	}
	return res
}

func countULeq(n1, n2, maxU int) uint64 {
	dp := make([][]uint64, n1+1)
	for i := range dp {
		dp[i] = make([]uint64, maxU+1)
	}
	dp[0][0] = 1
	for val := 0; val <= n2; val++ {
		for i := 1; i <= n1; i++ {
			for u := val; u <= maxU; u++ {
				dp[i][u] += dp[i-1][u-val]
			}
		}
	}
	var sum uint64
	for u := 0; u <= maxU; u++ {
		sum += dp[n1][u]
	}
	return sum
}

func pctDelta(base, head float64) float64 {
	if base == 0 {
		if head == 0 {
			return 0
		}
		return 100
	}
	return (head - base) / base * 100
}

func main() {
	title := flag.String("title", "Benchmark Gate Summary", "Markdown heading for the report")
	maxAllocsDelta := flag.Float64("max-allocs-delta", 0, "maximum allowed median allocs/op increase on any benchmark (hard fail)")
	maxBytesPct := flag.Float64("max-bytes-pct", 5.0, "maximum allowed median B/op percentage increase on any benchmark (hard fail)")
	maxNSGeomeanPct := flag.Float64("max-ns-geomean-pct", 5.0, "maximum allowed geomean ns/op percentage regression (hard fail)")
	maxNSSinglePct := flag.Float64("max-ns-single-pct", 20.0, "maximum allowed single-benchmark ns/op regression with p<0.01 (hard fail)")
	warnNSSinglePct := flag.Float64("warn-ns-single-pct", 5.0, "single-benchmark ns/op regression threshold to flag as warning (with p<0.05)")
	summaryPath := flag.String("summary", "", "optional path to append Markdown summary (e.g. $GITHUB_STEP_SUMMARY)")
	flag.Parse()

	if flag.NArg() != 2 {
		fmt.Fprintf(os.Stderr, "usage: go run benchgate.go [flags] <base.txt> <head.txt>\n")
		os.Exit(2)
	}

	baseMap, order, err := parseBenchFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "read base: %v\n", err)
		os.Exit(2)
	}
	headMap, _, err := parseBenchFile(flag.Arg(1))
	if err != nil {
		fmt.Fprintf(os.Stderr, "read head: %v\n", err)
		os.Exit(2)
	}

	var (
		out         strings.Builder
		violations  []string
		warnings    []string
		nsLogSum    float64
		nsCount     int
		bytesLogSum float64
		bytesCount  int
		allocLogSum float64
		allocCount  int
	)

	fmt.Fprintf(&out, "## %s\n\n", *title)
	out.WriteString("| Benchmark | ns/op (base -> head) | ns Δ | p | B/op (base -> head) | B Δ | allocs (base -> head) | alloc Δ | Status |\n")
	out.WriteString("|---|---:|---:|---:|---:|---:|---:|---:|---|\n")

	for _, name := range order {
		bs := baseMap[name]
		hs, ok := headMap[name]
		if !ok || len(bs.ns) == 0 || len(hs.ns) == 0 {
			continue
		}

		bNS, _, _ := stats(bs.ns)
		hNS, _, _ := stats(hs.ns)
		nsPct := pctDelta(bNS, hNS)
		pNS := mannWhitneyPValue(bs.ns, hs.ns)
		if bNS > 0 && hNS > 0 {
			nsLogSum += math.Log(hNS / bNS)
			nsCount++
		}

		bB, _, _ := stats(bs.bytes)
		hB, _, _ := stats(hs.bytes)
		bPct := pctDelta(bB, hB)
		if bB > 0 && hB > 0 {
			bytesLogSum += math.Log(hB / bB)
			bytesCount++
		}

		bA, _, _ := stats(bs.allocs)
		hA, _, _ := stats(hs.allocs)
		aDelta := hA - bA
		if bA > 0 && hA > 0 {
			allocLogSum += math.Log(hA / bA)
			allocCount++
		}

		var reasons []string
		if len(bs.allocs) > 0 && len(hs.allocs) > 0 && aDelta > *maxAllocsDelta {
			reasons = append(reasons, fmt.Sprintf("allocs +%.0f (> +%.0f)", aDelta, *maxAllocsDelta))
		}
		if len(bs.bytes) > 0 && len(hs.bytes) > 0 && bPct > *maxBytesPct && (hB-bB) >= 16 {
			reasons = append(reasons, fmt.Sprintf("B/op +%.1f%% (> +%.1f%%)", bPct, *maxBytesPct))
		}
		if nsPct > *maxNSSinglePct && pNS < 0.01 {
			reasons = append(reasons, fmt.Sprintf("ns/op +%.1f%% p=%.3f (> +%.1f%%)", nsPct, pNS, *maxNSSinglePct))
		}

		status := "PASS"
		if len(reasons) > 0 {
			status = "FAIL: " + strings.Join(reasons, "; ")
			violations = append(violations, fmt.Sprintf("%s: %s", name, strings.Join(reasons, "; ")))
		} else if nsPct > *warnNSSinglePct && pNS < 0.05 {
			status = fmt.Sprintf("WARN: ns/op %+.1f%% (p=%.3f)", nsPct, pNS)
			warnings = append(warnings, fmt.Sprintf("%s: ns/op %+.1f%% (p=%.3f)", name, nsPct, pNS))
		}

		fmt.Fprintf(&out, "| `%s` | %.1f -> %.1f | %+.1f%% | %.3f | %.0f -> %.0f | %+.1f%% | %.0f -> %.0f | %+.0f | %s |\n",
			name, bNS, hNS, nsPct, pNS, bB, hB, bPct, bA, hA, aDelta, status)
	}

	if nsCount == 0 {
		fmt.Fprintf(os.Stderr, "no matched benchmarks between %s and %s\n", flag.Arg(0), flag.Arg(1))
		os.Exit(2)
	}

	nsGeoPct := (math.Exp(nsLogSum/float64(nsCount)) - 1) * 100
	bytesGeoPct := 0.0
	if bytesCount > 0 {
		bytesGeoPct = (math.Exp(bytesLogSum/float64(bytesCount)) - 1) * 100
	}
	allocGeoPct := 0.0
	if allocCount > 0 {
		allocGeoPct = (math.Exp(allocLogSum/float64(allocCount)) - 1) * 100
	}

	fmt.Fprintf(&out, "\n**Geomean (%d benchmarks):** `ns/op %+.2f%%` | `B/op %+.2f%%` | `allocs/op %+.2f%%`\n",
		nsCount, nsGeoPct, bytesGeoPct, allocGeoPct)

	if nsGeoPct > *maxNSGeomeanPct {
		violations = append(violations, fmt.Sprintf("geomean ns/op %+.2f%% exceeds +%.1f%% budget", nsGeoPct, *maxNSGeomeanPct))
	}

	if len(warnings) > 0 {
		out.WriteString("\n### CPU Warnings (non-blocking; verify with interleaved local run)\n")
		for _, w := range warnings {
			fmt.Fprintf(&out, "- %s\n", w)
		}
	}

	if len(violations) > 0 {
		out.WriteString("\n### Gate Failures\n")
		for _, v := range violations {
			fmt.Fprintf(&out, "- %s\n", v)
		}
	} else {
		out.WriteString("\n**Gate result:** PASS\n")
	}

	report := out.String()
	fmt.Print(report)

	if *summaryPath != "" {
		f, err := os.OpenFile(*summaryPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "write summary: %v\n", err)
			os.Exit(2)
		}
		_, _ = f.WriteString(report)
		_ = f.Close()
	}

	if len(violations) > 0 {
		os.Exit(1)
	}
}
