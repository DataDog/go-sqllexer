// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2026-present Datadog, Inc.

package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeSamples(nsBase, bytes, allocs float64) *samples {
	return &samples{
		ns:     []float64{nsBase, nsBase + 1, nsBase + 2, nsBase + 3, nsBase + 4, nsBase + 5},
		bytes:  []float64{bytes, bytes, bytes, bytes, bytes, bytes},
		allocs: []float64{allocs, allocs, allocs, allocs, allocs, allocs},
	}
}

func TestParseAndMannWhitney(t *testing.T) {
	raw := "BenchmarkNormalizer/Escaping/179-8   50000   2000 ns/op   664 B/op   10 allocs/op\n" +
		"BenchmarkLexer/Simple-16             90000    500 ns/op   144 B/op    3 allocs/op\n"
	m, order, err := parseBenchReader(strings.NewReader(raw))
	if err != nil || len(order) != 2 || order[0] != "BenchmarkNormalizer/Escaping/179" || suiteName(order[0]) != "BenchmarkNormalizer" || m[order[0]].allocs[0] != 10 {
		t.Fatalf("unexpected parse result: order=%v m=%+v err=%v", order, m, err)
	}

	p := mannWhitneyPValue([]float64{1, 2, 3, 4, 5, 6}, []float64{10, 11, 12, 13, 14, 15})
	if math.Abs(p-2.0/924.0) > 1e-6 {
		t.Fatalf("separated n=6: got p=%.6f, want %.6f", p, 2.0/924.0)
	}
	if pEq := mannWhitneyPValue([]float64{1, 2, 3}, []float64{1, 2, 3}); pEq < 0.99 {
		t.Fatalf("identical samples: got p=%.6f", pEq)
	}
	if got := pickLatestStableTag("v0.3.0-rc.1\nv0.3.0-beta.2\nv0.2.7\nv0.2.6\n"); got != "v0.2.7" {
		t.Fatalf("pickLatestStableTag: got %q, want v0.2.7", got)
	}
}

func TestEvaluateGateCatchesSuiteDilution(t *testing.T) {
	base, head := map[string]*samples{}, map[string]*samples{}
	var order []string
	for i := range 80 {
		name := "BenchmarkObfuscatorMore/c" + string(rune('a'+(i%26))) + "/" + strings.Repeat("x", i/26+1)
		order = append(order, name)
		base[name] = makeSamples(1000, 256, 5)
		head[name] = makeSamples(1000, 256, 5)
	}
	for _, sub := range []string{"A", "B", "C", "D", "E"} {
		name := "BenchmarkNormalizer/" + sub
		order = append(order, name)
		base[name] = makeSamples(1000, 512, 10)
		head[name] = makeSamples(1120, 512, 10)
	}

	rep, err := evaluateGate(base, order, head, order, defaultGateConfig())
	if err != nil {
		t.Fatalf("evaluateGate: %v", err)
	}
	if rep.Geomean.NSGeoPct >= 5.0 || rep.Passed {
		t.Fatalf("expected global geomean < 5%% and suite gate failure; got global=%.2f%% passed=%v", rep.Geomean.NSGeoPct, rep.Passed)
	}
}

func TestEvaluateGateFailureModesAndOutputs(t *testing.T) {
	base := map[string]*samples{
		"BenchmarkA/alloc": makeSamples(100, 64, 3),
		"BenchmarkA/bytes": makeSamples(100, 1000, 3),
		"BenchmarkA/slow":  makeSamples(100, 64, 3),
		"BenchmarkA/gone":  makeSamples(100, 64, 3),
	}
	head := map[string]*samples{
		"BenchmarkA/alloc": makeSamples(100, 64, 4),
		"BenchmarkA/bytes": makeSamples(100, 1100, 3),
		"BenchmarkA/slow":  makeSamples(130, 64, 3),
		"BenchmarkA/new":   makeSamples(100, 64, 3),
	}
	rep, err := evaluateGate(base, []string{"BenchmarkA/alloc", "BenchmarkA/bytes", "BenchmarkA/slow", "BenchmarkA/gone"},
		head, []string{"BenchmarkA/alloc", "BenchmarkA/bytes", "BenchmarkA/slow", "BenchmarkA/new"}, defaultGateConfig())
	if err != nil || rep.Passed || len(rep.Dropped) != 1 || len(rep.Added) != 1 {
		t.Fatalf("unexpected report: %+v err=%v", rep, err)
	}

	tmp := t.TempDir()
	sumPath, jsonPath := filepath.Join(tmp, "summary.md"), filepath.Join(tmp, "gate.json")
	if err := writeOutputs(rep, sumPath, jsonPath); err != nil {
		t.Fatalf("writeOutputs: %v", err)
	}
	md, _ := os.ReadFile(sumPath)
	for _, want := range []string{"### Per-suite summary", "### Gate failures", "### Why this failed and how to act", "### Dropped benchmarks", "<details>"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("summary missing %q", want)
		}
	}
	var decoded gateReport
	raw, _ := os.ReadFile(jsonPath)
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Passed || decoded.Matched != 3 {
		t.Fatalf("unexpected JSON: %+v err=%v", decoded, err)
	}
}
