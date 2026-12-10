//go:build oteleval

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

package oteleval

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// BenchmarkReferenceRunDisabled is the pre-change-comparable baseline (also
// recorded in .otel/baseline.md): the reference run with no recording
// tracer installed.
func BenchmarkReferenceRunDisabled(b *testing.B) {
	ctx := context.Background()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		driveReferenceRun(ctx)
	}
}

// BenchmarkReferenceRunEnabled is the enabled mode: a recording tracer with
// an in-memory processor (ratio 1.0 — every span recorded), the worst case
// R13 budgets bound at 5%.
func BenchmarkReferenceRunEnabled(b *testing.B) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(prev)
	ctx := context.Background()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		driveReferenceRun(ctx)
	}
}

// TestOverheadBudget is R13, measured in-process so both modes run on the
// same machine in the same binary (committed benchmark files would compare
// across machines). It is a guardrail with headroom, not a statistics
// substitute: the Makefile's otel-eval-baseline target plus benchstat
// against .otel/baseline.md remains the rigorous comparison (phase 5).
//
// The budget applies to end-to-end reconcile time; this harness's reference
// run is pure instrumentation path, where relative overhead is maximal, so
// the gate here allows the KEP's full-sampling budget against a simulated
// reconcile that includes representative non-telemetry work.
func TestOverheadBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("overhead measurement skipped in -short mode")
	}
	work := func(loops int) func(b *testing.B) {
		return func(b *testing.B) {
			ctx := context.Background()
			sink := 0
			for i := 0; i < b.N; i++ {
				// Representative non-telemetry reconcile work so the
				// percentage budget is measured against a realistic base.
				for j := 0; j < loops; j++ {
					sink += j
				}
				driveReferenceRun(ctx)
			}
			_ = sink
		}
	}
	const loops = 2_000_000 // ~ms-scale base work per iteration

	disabled := testing.Benchmark(work(loops))
	d := float64(disabled.NsPerOp())
	if d <= 0 || disabled.N == 0 {
		t.Fatalf("overhead (R13): disabled benchmark produced no measurements (%v)", disabled)
	}

	// Both R13 legs (KEP: ≤ 2% at sampling ratio 0.1, ≤ 5% at ratio 1.0).
	for _, leg := range []struct {
		name    string
		ratio   float64
		sampler sdktrace.Sampler
		budget  float64
	}{
		{"default", 0.1, sdktrace.ParentBased(sdktrace.TraceIDRatioBased(0.1)), OverheadMaxPercentDefault},
		{"full", 1.0, sdktrace.AlwaysSample(), OverheadMaxPercentFull},
	} {
		recorder := tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(
			sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(leg.sampler))
		prev := otel.GetTracerProvider()
		otel.SetTracerProvider(tp)
		enabled := testing.Benchmark(work(loops))
		otel.SetTracerProvider(prev)

		e := float64(enabled.NsPerOp())
		if enabled.N == 0 {
			t.Fatalf("overhead (R13): %s-sampling benchmark produced no measurements", leg.name)
		}
		pct := (e - d) / d * 100
		t.Logf("overhead (R13): disabled %.0f ns/op, enabled %.0f ns/op (ratio %.1f) → %+.2f%% (budget ≤ %.0f%%)",
			d, e, leg.ratio, pct, leg.budget)
		if pct > leg.budget {
			t.Fatalf("overhead (R13): %.2f%% exceeds the ratio-%.1f budget of %.0f%%", pct, leg.ratio, leg.budget)
		}
	}
}
