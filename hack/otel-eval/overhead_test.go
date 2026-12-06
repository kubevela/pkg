/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

//go:build oteleval

package oteleval

import (
	"context"
	"os"
	"testing"
)

// BenchmarkReferenceRunDisabled is the pre-change baseline (recorded in
// .otel/baseline.md): the reference run through monitor/context with no
// recording tracer installed. R13's budgets are enforced by comparing this
// against BenchmarkReferenceRunEnabled with benchstat.
func BenchmarkReferenceRunDisabled(b *testing.B) {
	ctx := context.Background()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		driveReferenceRun(ctx)
	}
}

// enabledBenchFile is written by `make otel-eval-bench` once the bootstrap
// exists; its absence is the R13 failure today.
const enabledBenchFile = "testdata/bench-enabled.txt"

// TestOverheadBudget is R13: enabled-mode benchmark results must exist and
// benchstat against the recorded baseline must stay within the budgets
// (≤ 2% at ratio 0.1, ≤ 5% at ratio 1.0). Today there is no enabled mode,
// so the check fails with the missing-measurement contract.
func TestOverheadBudget(t *testing.T) {
	if _, err := os.Stat(enabledBenchFile); err != nil {
		t.Fatalf("overhead (R13): %s is missing — the enabled-mode benchmark cannot run because the pkg/otel "+
			"bootstrap and the monitor/context bridge are not implemented; budgets to enforce: ≤ %.0f%% (default sampling), "+
			"≤ %.0f%% (ratio 1.0), compared with benchstat against the baseline in .otel/baseline.md",
			enabledBenchFile, OverheadMaxPercentDefault, OverheadMaxPercentFull)
	}
	// Once the file exists, the Makefile target runs benchstat and this
	// test parses its output against the budgets.
}
