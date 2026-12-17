// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2026-present Datadog, Inc.

package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type samples struct {
	ns, bytes, allocs []float64
}

type geoAccum struct {
	nsSum, bSum, aSum float64
	nsN, bN, aN       int
}

func (g *geoAccum) add(bNS, hNS, bB, hB, bA, hA float64) {
	if bNS > 0 && hNS > 0 {
		g.nsSum += math.Log(hNS / bNS)
		g.nsN++
	}
	if bB > 0 && hB > 0 {
		g.bSum += math.Log(hB / bB)
		g.bN++
	}
	if bA > 0 && hA > 0 {
		g.aSum += math.Log(hA / bA)
		g.aN++
	}
}

func (g geoAccum) summary() geomeanSummary {
	pct := func(sum float64, n int) float64 {
		if n == 0 {
			return 0
		}
		return (math.Exp(sum/float64(n)) - 1) * 100
	}
	return geomeanSummary{
		NSGeoPct:  pct(g.nsSum, g.nsN),
		BytesGeo:  pct(g.bSum, g.bN),
		AllocsGeo: pct(g.aSum, g.aN),
	}
}

type gateConfig struct {
	title, baseRef, headRef        string
	maxAllocsDelta, maxBytesPct    float64
	minBytesDelta, maxNSGeomeanPct float64
	maxSuiteNSPct, maxNSSinglePct  float64
	warnNSSinglePct                float64
	failOnDropped                  bool
}

type geomeanSummary struct {
	NSGeoPct  float64 `json:"ns_geo_pct"`
	BytesGeo  float64 `json:"bytes_geo_pct"`
	AllocsGeo float64 `json:"allocs_geo_pct"`
}

type benchDelta struct {
	Name       string   `json:"name"`
	Suite      string   `json:"suite"`
	BaseNS     float64  `json:"base_ns_op"`
	HeadNS     float64  `json:"head_ns_op"`
	NSPct      float64  `json:"ns_pct"`
	NSPValue   float64  `json:"ns_p_value"`
	BaseBytes  float64  `json:"base_b_op"`
	HeadBytes  float64  `json:"head_b_op"`
	BytesPct   float64  `json:"bytes_pct"`
	BaseAllocs float64  `json:"base_allocs_op"`
	HeadAllocs float64  `json:"head_allocs_op"`
	AllocDelta float64  `json:"allocs_delta"`
	Status     string   `json:"status"`
	Reasons    []string `json:"reasons,omitempty"`
}

type suiteDelta struct {
	Suite      string  `json:"suite"`
	Count      int     `json:"count"`
	NSGeoPct   float64 `json:"ns_geo_pct"`
	BytesGeo   float64 `json:"bytes_geo_pct"`
	AllocsGeo  float64 `json:"allocs_geo_pct"`
	FailCount  int     `json:"fail_count"`
	WarnCount  int     `json:"warn_count"`
	SuiteFail  bool    `json:"suite_fail"`
	StatusText string  `json:"status"`
}

type gateReport struct {
	Title      string         `json:"title"`
	BaseRef    string         `json:"base_ref,omitempty"`
	HeadRef    string         `json:"head_ref,omitempty"`
	Passed     bool           `json:"passed"`
	Matched    int            `json:"matched"`
	Added      []string       `json:"added,omitempty"`
	Dropped    []string       `json:"dropped,omitempty"`
	Geomean    geomeanSummary `json:"geomean"`
	Suites     []suiteDelta   `json:"suites"`
	Failures   []string       `json:"failures,omitempty"`
	Warnings   []string       `json:"warnings,omitempty"`
	Benchmarks []benchDelta   `json:"benchmarks"`
}

func defaultGateConfig() gateConfig {
	return gateConfig{
		title:           "Benchmark Gate Summary",
		maxAllocsDelta:  0,
		maxBytesPct:     5.0,
		minBytesDelta:   16,
		maxNSGeomeanPct: 5.0,
		maxSuiteNSPct:   5.0,
		maxNSSinglePct:  20.0,
		warnNSSinglePct: 5.0,
		failOnDropped:   true,
	}
}

func parseBenchReader(r io.Reader) (map[string]*samples, []string, error) {
	res := make(map[string]*samples)
	var order []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}
		if _, err := strconv.ParseInt(fields[1], 10, 64); err != nil {
			continue
		}
		name := stripCPUCount(fields[0])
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

func parseBenchFile(path string) (map[string]*samples, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	return parseBenchReader(f)
}

func stripCPUCount(name string) string {
	if idx := strings.LastIndexByte(name, '-'); idx > 0 {
		if _, err := strconv.Atoi(name[idx+1:]); err == nil {
			return name[:idx]
		}
	}
	return name
}

func suiteName(name string) string {
	if idx := strings.IndexByte(name, '/'); idx > 0 {
		return name[:idx]
	}
	return name
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	cp := append([]float64(nil), xs...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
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
				u++
			} else if x == y {
				u += 0.5
			}
		}
	}
	maxU := float64(n1 * n2)
	uMin := math.Min(u, maxU-u)
	if n1+n2 <= 20 {
		k := int(math.Floor(uMin + 1e-9))
		dp := make([][]uint64, n1+1)
		for i := range dp {
			dp[i] = make([]uint64, k+1)
		}
		dp[0][0] = 1
		for val := 0; val <= n2; val++ {
			for i := 1; i <= n1; i++ {
				for s := val; s <= k; s++ {
					dp[i][s] += dp[i-1][s-val]
				}
			}
		}
		var ways uint64
		for s := 0; s <= k; s++ {
			ways += dp[n1][s]
		}
		var total uint64 = 1
		c := min(n1, n2)
		for i := 1; i <= c; i++ {
			total = total * uint64(n1+n2-c+i) / uint64(i)
		}
		return math.Min(1.0, 2.0*float64(ways)/float64(total))
	}
	std := math.Sqrt(maxU * float64(n1+n2+1) / 12.0)
	if std == 0 {
		return 1.0
	}
	return math.Erfc(math.Abs(u-maxU/2.0) / std / math.Sqrt2)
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

func evaluateGate(baseMap map[string]*samples, baseOrder []string, headMap map[string]*samples, headOrder []string, cfg gateConfig) (*gateReport, error) {
	rep := &gateReport{Title: cfg.title, BaseRef: cfg.baseRef, HeadRef: cfg.headRef}

	type suiteState struct {
		geo                geoAccum
		count, fails, warn int
	}
	suites := make(map[string]*suiteState)
	var suiteOrder []string
	var globalGeo geoAccum

	for _, name := range baseOrder {
		bs := baseMap[name]
		hs, ok := headMap[name]
		if !ok || len(hs.ns) == 0 {
			if len(bs.ns) > 0 {
				rep.Dropped = append(rep.Dropped, name)
			}
			continue
		}
		if len(bs.ns) == 0 {
			continue
		}

		sName := suiteName(name)
		st, exists := suites[sName]
		if !exists {
			st = &suiteState{}
			suites[sName] = st
			suiteOrder = append(suiteOrder, sName)
		}
		st.count++

		bNS, hNS := median(bs.ns), median(hs.ns)
		bB, hB := median(bs.bytes), median(hs.bytes)
		bA, hA := median(bs.allocs), median(hs.allocs)
		nsPct, bPct, aDelta := pctDelta(bNS, hNS), pctDelta(bB, hB), hA-bA
		pNS := mannWhitneyPValue(bs.ns, hs.ns)

		globalGeo.add(bNS, hNS, bB, hB, bA, hA)
		st.geo.add(bNS, hNS, bB, hB, bA, hA)

		var reasons []string
		if len(bs.allocs) > 0 && len(hs.allocs) > 0 && aDelta > cfg.maxAllocsDelta {
			reasons = append(reasons, fmt.Sprintf("allocs +%.0f (> +%.0f)", aDelta, cfg.maxAllocsDelta))
		}
		if len(bs.bytes) > 0 && len(hs.bytes) > 0 && bPct > cfg.maxBytesPct && (hB-bB) >= cfg.minBytesDelta {
			reasons = append(reasons, fmt.Sprintf("B/op +%.1f%% (> +%.1f%%)", bPct, cfg.maxBytesPct))
		}
		if nsPct > cfg.maxNSSinglePct && pNS < 0.01 {
			reasons = append(reasons, fmt.Sprintf("ns/op +%.1f%% p=%.3f (> +%.1f%%)", nsPct, pNS, cfg.maxNSSinglePct))
		}

		status := "PASS"
		if len(reasons) > 0 {
			status = "FAIL"
			st.fails++
			rep.Failures = append(rep.Failures, fmt.Sprintf("%s: %s (repro: go test -run='^$' -bench='^%s$' -benchmem -count=6 .)",
				name, strings.Join(reasons, "; "), regexp.QuoteMeta(name)))
		} else if nsPct > cfg.warnNSSinglePct && pNS < 0.05 {
			status = "WARN"
			st.warn++
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: ns/op %+.1f%% (p=%.3f)", name, nsPct, pNS))
		}

		rep.Benchmarks = append(rep.Benchmarks, benchDelta{
			Name: name, Suite: sName,
			BaseNS: bNS, HeadNS: hNS, NSPct: nsPct, NSPValue: pNS,
			BaseBytes: bB, HeadBytes: hB, BytesPct: bPct,
			BaseAllocs: bA, HeadAllocs: hA, AllocDelta: aDelta,
			Status: status, Reasons: reasons,
		})
	}

	for _, name := range headOrder {
		if _, ok := baseMap[name]; !ok && len(headMap[name].ns) > 0 {
			rep.Added = append(rep.Added, name)
		}
	}
	rep.Matched = len(rep.Benchmarks)
	if rep.Matched == 0 {
		return nil, fmt.Errorf("no matched benchmarks between base and head")
	}

	rep.Geomean = globalGeo.summary()
	for _, sName := range suiteOrder {
		st := suites[sName]
		g := st.geo.summary()
		sd := suiteDelta{
			Suite: sName, Count: st.count,
			NSGeoPct: g.NSGeoPct, BytesGeo: g.BytesGeo, AllocsGeo: g.AllocsGeo,
			FailCount: st.fails, WarnCount: st.warn, SuiteFail: g.NSGeoPct > cfg.maxSuiteNSPct,
		}
		if sd.SuiteFail {
			rep.Failures = append(rep.Failures, fmt.Sprintf("suite %s: geomean ns/op %+.2f%% exceeds +%.1f%% budget (repro: make bench-gate BENCH='^%s')",
				sName, sd.NSGeoPct, cfg.maxSuiteNSPct, sName))
		}
		switch {
		case sd.SuiteFail || sd.FailCount > 0:
			sd.StatusText = "FAIL"
		case sd.WarnCount > 0:
			sd.StatusText = fmt.Sprintf("WARN (%d)", sd.WarnCount)
		default:
			sd.StatusText = "PASS"
		}
		rep.Suites = append(rep.Suites, sd)
	}

	if rep.Geomean.NSGeoPct > cfg.maxNSGeomeanPct {
		rep.Failures = append(rep.Failures, fmt.Sprintf("global geomean ns/op %+.2f%% exceeds +%.1f%% budget", rep.Geomean.NSGeoPct, cfg.maxNSGeomeanPct))
	}
	if cfg.failOnDropped && len(rep.Dropped) > 0 {
		rep.Failures = append(rep.Failures, fmt.Sprintf("%d baseline benchmark(s) missing in head: %s", len(rep.Dropped), strings.Join(rep.Dropped[:min(5, len(rep.Dropped))], ", ")))
	}
	rep.Passed = len(rep.Failures) == 0
	return rep, nil
}

func formatMarkdown(rep *gateReport) string {
	var out strings.Builder
	verdict := "PASS"
	if !rep.Passed {
		verdict = "FAIL"
	}
	fmt.Fprintf(&out, "## %s (%s)\n\n", rep.Title, verdict)
	fmt.Fprintf(&out, "**Geomean (%d matched, %d added, %d dropped):** `ns/op %+.2f%%` | `B/op %+.2f%%` | `allocs/op %+.2f%%`\n\n",
		rep.Matched, len(rep.Added), len(rep.Dropped), rep.Geomean.NSGeoPct, rep.Geomean.BytesGeo, rep.Geomean.AllocsGeo)

	out.WriteString("### Per-suite summary\n\n| Suite | Benchmarks | ns/op geomean | B/op geomean | allocs geomean | Status |\n|---|---:|---:|---:|---:|---|\n")
	for _, s := range rep.Suites {
		fmt.Fprintf(&out, "| `%s` | %d | %+.2f%% | %+.2f%% | %+.2f%% | %s |\n", s.Suite, s.Count, s.NSGeoPct, s.BytesGeo, s.AllocsGeo, s.StatusText)
	}
	if len(rep.Failures) > 0 {
		out.WriteString("\n### Gate failures\n\n")
		var hasMem, hasCPU, hasDropped bool
		for _, f := range rep.Failures {
			fmt.Fprintf(&out, "- %s\n", f)
			if strings.Contains(f, "allocs ") || strings.Contains(f, "B/op ") {
				hasMem = true
			}
			if strings.Contains(f, "ns/op ") {
				hasCPU = true
			}
			if strings.Contains(f, "missing in head") {
				hasDropped = true
			}
		}
		out.WriteString("\n### Why this failed and how to act\n\n")
		if hasMem {
			out.WriteString("- **Memory (`allocs/op > +0` or `B/op > +5%`):** heap allocations are deterministic (0% runner noise) and directly increase GC pressure on Agent/OTel query pipelines. Inspect escapes with `go build -gcflags='-m' .` and run `go test -v -run='^Test(AllocationBudgets|LinearComplexity)$' .`.\n")
		}
		if hasCPU {
			out.WriteString("- **CPU (suite or global geomean `> +5%`, or single benchmark `> +20%` with `p < 0.01`):** 6 interleaved same-runner rounds keep baseline noise under `1%`, and per-suite gating prevents hot-path slowdowns from hiding across 190+ benchmarks. Reproduce locally with the printed `repro:` command or `go test -run='^$' -bench='<pattern>' -cpuprofile=cpu.out .`.\n")
		}
		if hasDropped {
			out.WriteString("- **Dropped benchmarks:** baseline benchmarks missing in `HEAD` fail by default so coverage cannot disappear silently. Restore the benchmark or explain the removal in the PR description.\n")
		}
		out.WriteString("- **Intentional trade-off:** if a correctness fix requires extra memory or CPU, document the numbers in the PR description (the `benchmark` CI job is non-required so maintainers can approve deliberate trade-offs).\n")
	}
	if len(rep.Warnings) > 0 {
		out.WriteString("\n### CPU warnings (non-blocking)\n\n")
		for _, w := range rep.Warnings {
			fmt.Fprintf(&out, "- %s\n", w)
		}
	}
	if len(rep.Dropped) > 0 {
		out.WriteString("\n### Dropped benchmarks\n\n")
		for _, d := range rep.Dropped {
			fmt.Fprintf(&out, "- `%s`\n", d)
		}
	}
	fmt.Fprintf(&out, "\n<details>\n<summary>All %d benchmarks</summary>\n\n", rep.Matched)
	out.WriteString("| Benchmark | ns/op (base -> head) | ns Δ | p | B/op (base -> head) | B Δ | allocs (base -> head) | alloc Δ | Status |\n|---|---:|---:|---:|---:|---:|---:|---:|---|\n")
	for _, b := range rep.Benchmarks {
		status := b.Status
		if len(b.Reasons) > 0 {
			status = "FAIL: " + strings.Join(b.Reasons, "; ")
		} else if b.Status == "WARN" {
			status = fmt.Sprintf("WARN: ns/op %+.1f%% (p=%.3f)", b.NSPct, b.NSPValue)
		}
		fmt.Fprintf(&out, "| `%s` | %.1f -> %.1f | %+.1f%% | %.3f | %.0f -> %.0f | %+.1f%% | %.0f -> %.0f | %+.0f | %s |\n",
			b.Name, b.BaseNS, b.HeadNS, b.NSPct, b.NSPValue, b.BaseBytes, b.HeadBytes, b.BytesPct, b.BaseAllocs, b.HeadAllocs, b.AllocDelta, status)
	}
	out.WriteString("\n</details>\n\n")
	return out.String()
}

func writeOutputs(rep *gateReport, summaryPath, jsonPath string) error {
	md := formatMarkdown(rep)
	fmt.Print(md)
	if summaryPath != "" {
		f, err := os.OpenFile(summaryPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		_, wErr := f.WriteString(md)
		if cErr := f.Close(); wErr != nil {
			return wErr
		} else if cErr != nil {
			return cErr
		}
	}
	if jsonPath != "" {
		if err := os.MkdirAll(filepath.Dir(jsonPath), 0o755); err != nil {
			return err
		}
		raw, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(jsonPath, append(raw, '\n'), 0o644)
	}
	return nil
}

func bindGateFlags(fs *flag.FlagSet, cfg *gateConfig) {
	fs.StringVar(&cfg.title, "title", cfg.title, "Markdown heading")
	fs.StringVar(&cfg.baseRef, "base-ref", "", "base ref label for JSON")
	fs.StringVar(&cfg.headRef, "head-ref", "", "head ref label for JSON")
	fs.Float64Var(&cfg.maxAllocsDelta, "max-allocs-delta", cfg.maxAllocsDelta, "max median allocs/op increase")
	fs.Float64Var(&cfg.maxBytesPct, "max-bytes-pct", cfg.maxBytesPct, "max median B/op percentage increase")
	fs.Float64Var(&cfg.minBytesDelta, "min-bytes-delta", cfg.minBytesDelta, "min B/op increase before max-bytes-pct applies")
	fs.Float64Var(&cfg.maxNSGeomeanPct, "max-ns-geomean-pct", cfg.maxNSGeomeanPct, "max global geomean ns/op regression")
	fs.Float64Var(&cfg.maxSuiteNSPct, "max-suite-ns-pct", cfg.maxSuiteNSPct, "max per-suite geomean ns/op regression")
	fs.Float64Var(&cfg.maxNSSinglePct, "max-ns-single-pct", cfg.maxNSSinglePct, "max single-benchmark ns/op regression (p<0.01)")
	fs.Float64Var(&cfg.warnNSSinglePct, "warn-ns-single-pct", cfg.warnNSSinglePct, "single-benchmark ns/op warning threshold (p<0.05)")
	fs.BoolVar(&cfg.failOnDropped, "fail-on-dropped", cfg.failOnDropped, "fail on dropped baseline benchmarks")
}

func evalFiles(baseFile, headFile string, cfg gateConfig, summaryPath, jsonPath string) (bool, error) {
	baseMap, baseOrder, err := parseBenchFile(baseFile)
	if err != nil {
		return false, err
	}
	headMap, headOrder, err := parseBenchFile(headFile)
	if err != nil {
		return false, err
	}
	rep, err := evaluateGate(baseMap, baseOrder, headMap, headOrder, cfg)
	if err != nil {
		return false, err
	}
	return rep.Passed, writeOutputs(rep, summaryPath, jsonPath)
}

func runCompare(args []string) int {
	cfg := defaultGateConfig()
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	bindGateFlags(fs, &cfg)
	summaryPath := fs.String("summary", "", "path to append Markdown summary")
	jsonPath := fs.String("json", "", "path to write JSON report")
	if err := fs.Parse(args); err != nil || fs.NArg() != 2 {
		fmt.Fprintf(os.Stderr, "usage: benchgate compare [flags] <base.txt> <head.txt>\n")
		return 2
	}
	passed, err := evalFiles(fs.Arg(0), fs.Arg(1), cfg, *summaryPath, *jsonPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 2
	}
	if !passed {
		return 1
	}
	return 0
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func pickLatestStableTag(tagList string) string {
	for _, line := range strings.Split(tagList, "\n") {
		tag := strings.TrimSpace(line)
		lower := strings.ToLower(tag)
		if tag == "" || strings.Contains(lower, "alpha") || strings.Contains(lower, "beta") || strings.Contains(lower, "rc") {
			continue
		}
		return tag
	}
	return ""
}

func latestStableTag(dir string) (string, string, error) {
	out, err := gitOutput(dir, "tag", "--list", "v*", "--sort=-v:refname")
	if err != nil {
		return "", "", err
	}
	tag := pickLatestStableTag(out)
	if tag == "" {
		return "", "", nil
	}
	sha, err := gitOutput(dir, "rev-parse", tag+"^{commit}")
	return tag, sha, err
}

func buildRefBinary(repoDir, ref, binPath string) error {
	workDir := repoDir
	if ref != "" {
		wtDir, err := os.MkdirTemp("", "benchgate-wt-*")
		if err != nil {
			return err
		}
		defer func() {
			_, _ = gitOutput(repoDir, "worktree", "remove", "--force", wtDir)
			_ = os.RemoveAll(wtDir)
		}()
		if _, err := gitOutput(repoDir, "worktree", "add", "--detach", wtDir, ref); err != nil {
			return err
		}
		workDir = wtDir
	}
	cmd := exec.Command("go", "test", "-c", "-o", binPath, ".")
	cmd.Dir = workDir
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

func runBenchRound(binPath, benchRegex, benchTime, outFile string) error {
	args := []string{"-test.run=^$", "-test.bench=" + benchRegex, "-test.benchmem"}
	if benchTime != "" {
		args = append(args, "-test.benchtime="+benchTime)
	}
	out, err := exec.Command(binPath, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", binPath, err, string(out))
	}
	f, err := os.OpenFile(outFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, wErr := f.Write(out)
	if cErr := f.Close(); wErr != nil {
		return wErr
	} else if cErr != nil {
		return cErr
	}
	return nil
}

func runInterleaved(args []string) int {
	cfg := defaultGateConfig()
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	bindGateFlags(fs, &cfg)
	baseRef := fs.String("base", "origin/main", "base git ref")
	releaseTag := fs.String("release", "auto", "stable release tag ('auto' or '' to disable)")
	gateRelease := fs.Bool("gate-release", false, "fail exit code when PR vs last stable release exceeds thresholds (default: report-only)")
	benchRegex := fs.String("bench", ".", "benchmark regex")
	benchTime := fs.String("benchtime", "", "optional -test.benchtime")
	rounds := fs.Int("rounds", 6, "interleaved rounds")
	outDir := fs.String("out-dir", "bench", "output directory")
	summaryPath := fs.String("summary", "", "path to append Markdown summary")
	jsonDir := fs.String("json-dir", "", "directory for JSON reports")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	fail := func(err error) int {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 2
	}

	repoDir, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	baseSHA, err := gitOutput(repoDir, "rev-parse", *baseRef+"^{commit}")
	if err != nil {
		return fail(err)
	}
	headSHA, err := gitOutput(repoDir, "rev-parse", "HEAD")
	if err != nil {
		return fail(err)
	}

	var relTag, relSHA string
	if *releaseTag == "auto" {
		relTag, relSHA, _ = latestStableTag(repoDir)
	} else if *releaseTag != "" {
		relTag = *releaseTag
		if relSHA, err = gitOutput(repoDir, "rev-parse", relTag+"^{commit}"); err != nil {
			return fail(err)
		}
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return fail(err)
	}
	binDir, err := os.MkdirTemp("", "benchgate-bins-*")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = os.RemoveAll(binDir) }()

	type target struct{ ref, bin, txt string }
	targets := []target{
		{baseSHA, filepath.Join(binDir, "base.test"), filepath.Join(*outDir, "base.txt")},
		{"", filepath.Join(binDir, "pr.test"), filepath.Join(*outDir, "pr.txt")},
	}
	runRelease := relSHA != "" && relSHA != baseSHA
	if runRelease {
		targets = append(targets, target{relSHA, filepath.Join(binDir, "release.test"), filepath.Join(*outDir, "release.txt")})
	}
	for _, tgt := range targets {
		if err := buildRefBinary(repoDir, tgt.ref, tgt.bin); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(tgt.txt, nil, 0o644); err != nil {
			return fail(err)
		}
	}

	for r := 1; r <= *rounds; r++ {
		fmt.Fprintf(os.Stderr, "=== Interleaved round %d/%d ===\n", r, *rounds)
		for _, tgt := range targets {
			if err := runBenchRound(tgt.bin, *benchRegex, *benchTime, tgt.txt); err != nil {
				return fail(err)
			}
		}
	}

	runGate := func(title, bRef, baseFile, jsonName string) (bool, error) {
		c := cfg
		c.title, c.baseRef, c.headRef = title, bRef, headSHA
		jp := ""
		if *jsonDir != "" {
			jp = filepath.Join(*jsonDir, jsonName)
		}
		return evalFiles(baseFile, targets[1].txt, c, *summaryPath, jp)
	}

	baseTitle := fmt.Sprintf("Benchmark Gate: PR vs %s", *baseRef)
	if relTag != "" && relSHA == baseSHA {
		baseTitle = fmt.Sprintf("Benchmark Gate: PR vs %s (matches %s)", *baseRef, relTag)
	}
	okBase, err := runGate(baseTitle, *baseRef, targets[0].txt, "gate-base.json")
	if err != nil {
		return fail(err)
	}
	okRel := true
	if runRelease {
		relTitle := fmt.Sprintf("Benchmark Gate: PR vs %s (advisory)", relTag)
		if *gateRelease {
			relTitle = fmt.Sprintf("Benchmark Gate: PR vs %s", relTag)
		}
		if okRel, err = runGate(relTitle, relTag, targets[2].txt, "gate-release.json"); err != nil {
			return fail(err)
		}
	}
	if !okBase || (*gateRelease && !okRel) {
		return 1
	}
	return 0
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "run":
			os.Exit(runInterleaved(os.Args[2:]))
		case "compare":
			os.Exit(runCompare(os.Args[2:]))
		}
	}
	os.Exit(runCompare(os.Args[1:]))
}
