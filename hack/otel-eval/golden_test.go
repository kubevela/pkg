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

// registryDir is the weaver registry relative to this package.
const registryDir = "../../semconv/registry"

// driveReferenceRun walks the shape of the KEP's reference delivery attempt
// (R14: 3 components, 10 resources) through the existing monitor/context
// API: each Fork/Commit pair produces an ended OTel span named after its id
// and carrying the attempt id attribute. extraResources appends further
// resource.apply spans to the last component for the R14 linear-growth
// check.
func driveReferenceRun(ctx context.Context) { driveReferenceRunExtra(ctx, 0) }

func driveReferenceRunExtra(ctx context.Context, extraResources int) {
	attempt := monitorctx.NewTraceContext(ctx, "delivery.attempt")
	for _, stage := range []string{"application.parse", "policy.render"} {
		s := attempt.Fork(stage)
		s.Commit("ok")
	}
	exec := attempt.Fork("workflow.execution")
	perStep := []int{4, 3, 3} // 3 components, 10 resources (KEP R14)
	perStep[len(perStep)-1] += extraResources
	for _, resources := range perStep {
		step := exec.Fork("workflow.step")
		for j := 0; j < resources; j++ {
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
			"the Fork/Commit bridge regressed — Fork must start a span named after its id when a recording tracer is installed, and Commit must end it",
			len(spans), missing)
	}

	// R14 linear growth: one extra resource may add at most
	// MaxSpansPerExtraResource spans to the run.
	recorder2 := tracetest.NewSpanRecorder()
	tp2 := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder2))
	otel.SetTracerProvider(tp2)
	driveReferenceRunExtra(context.Background(), 1)
	if grown := len(recorder2.Ended()) - len(spans); grown > MaxSpansPerExtraResource {
		t.Fatalf("one extra resource added %d spans, budget is %d per resource (R14)", grown, MaxSpansPerExtraResource)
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

	// R8 for span names: weaver's text-input live-check validates attribute
	// keys only, so enforce the KEP's "span names are registry entries"
	// rule here — every emitted span name must have a span.kubevela.<name>
	// group in the registry.
	registryText := ""
	entries, err := os.ReadDir(registryDir)
	if err != nil {
		t.Fatalf("reading registry dir %s: %v", registryDir, err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".yaml") {
			b, err := os.ReadFile(registryDir + "/" + e.Name())
			if err != nil {
				t.Fatalf("reading registry file %s: %v", e.Name(), err)
			}
			registryText += string(b)
		}
	}
	for name := range got {
		if !strings.Contains(registryText, "span.kubevela."+name) {
			t.Fatalf("span name %q is emitted but not registered (R8): no span.kubevela.%s group in %s", name, name, registryDir)
		}
	}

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
// represents a no-change reconcile must emit zero spans. The bridge makes
// this structural: the root's span starts lazily on its first Fork, so a
// context that never forks constructs nothing.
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
