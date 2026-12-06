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
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	monitorctx "github.com/kubevela/pkg/monitor/context"
)

// driveReferenceRun walks the shape of the KEP's reference delivery attempt
// through the existing monitor/context API. Once the bridge (KEP R5) is
// implemented, each Fork/Commit pair below must produce an ended OTel span
// named after its id and carrying the attempt id attribute.
func driveReferenceRun(ctx context.Context) {
	attempt := monitorctx.NewTraceContext(ctx, "delivery.attempt")
	for _, stage := range []string{"application.parse", "policy.render"} {
		s := attempt.Fork(stage)
		s.Commit("ok")
	}
	exec := attempt.Fork("workflow.execution")
	for i := 0; i < 2; i++ {
		step := exec.Fork("workflow.step")
		for j := 0; j < 5; j++ {
			apply := step.Fork("resource.apply")
			apply.Commit("applied")
		}
		step.Commit("ok")
	}
	exec.Commit("ok")
	summary := attempt.Fork("delivery.summary")
	summary.Commit("succeeded")
	attempt.Commit("done")
}

// TestGoldenTraceReferenceRun is the golden-trace check (KEP R5, A4 shape):
// a recording tracer is installed, the reference run is driven through the
// existing fork sites' API, and the recorded spans must contain the
// required span-name set with the attempt id on every span.
func TestGoldenTraceReferenceRun(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(prev)

	driveReferenceRun(context.Background())

	spans := recorder.Ended()
	got := map[string]int{}
	for _, s := range spans {
		got[s.Name()]++
	}
	var missing []string
	for _, want := range RequiredReferenceSpans {
		if got[want] == 0 {
			missing = append(missing, want)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("golden trace (R5): monitor/context produced %d OTel span(s); required span names missing: %v\n"+
			"the Fork/Commit bridge is not implemented — Fork must start a span named after its id when a recording tracer is installed, and Commit must end it",
			len(spans), missing)
	}

	for _, s := range spans {
		found := false
		for _, attr := range s.Attributes() {
			if string(attr.Key) == AttemptIDAttribute {
				found = true
				if l := len(attr.Value.AsString()); l == 0 || l > AttributeValueMaxLen {
					t.Fatalf("span %q: %s length %d outside (0,%d]", s.Name(), AttemptIDAttribute, l, AttributeValueMaxLen)
				}
			}
		}
		if !found {
			t.Fatalf("span %q carries no %s attribute (KEP trace model: every delivery span is keyed by attempt)", s.Name(), AttemptIDAttribute)
		}
	}

	if n := len(spans); n > ReferenceRunMaxSpans {
		t.Fatalf("reference run produced %d spans, budget is %d (R14)", n, ReferenceRunMaxSpans)
	}
	fmt.Printf("golden trace: %d spans, names %v\n", len(spans), got)

	// Export the attribute keys the run used for weaver live-check (R8).
	if out := os.Getenv("OTEL_EVAL_ATTRS_OUT"); out != "" {
		keys := map[string]bool{}
		for _, s := range spans {
			for _, a := range s.Attributes() {
				keys[string(a.Key)] = true
			}
		}
		var lines []string
		for k := range keys {
			lines = append(lines, k)
		}
		sort.Strings(lines)
		if err := os.WriteFile(out, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatalf("writing %s: %v", out, err)
		}
	}
}

// TestIdleProducesNoSpans is R6: creating and committing a context that
// represents a no-change reconcile must emit zero spans. Until span
// creation is gated on the executor advancing state, the contract here is
// that a bare context commit stays silent; the check guards the gating once
// the bridge exists (today it passes vacuously only if the golden test
// fails for zero spans overall, so it asserts the inverse pairing).
func TestIdleProducesNoSpans(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(prev)

	idle := monitorctx.NewTraceContext(context.Background(), "idle-reconcile")
	idle.V(3)
	idle.Commit("no state transition")

	if n := len(recorder.Ended()); n != 0 {
		t.Fatalf("idle reconcile emitted %d span(s), want 0 (R6)", n)
	}
}
