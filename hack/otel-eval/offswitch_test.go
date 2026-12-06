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
	"os"
	"runtime"
	"testing"

	"go.opentelemetry.io/otel"

	// Importing the cuex runtime is part of this test: importing it must
	// not install a real TracerProvider (KEP R1/R7 — the provider is lazy
	// and package-local; off means nothing constructed).
	cuexruntime "github.com/kubevela/pkg/cue/cuex/runtime"
)

// TestOffSwitchNothingConstructed is the off-switch check (R1, R2):
// with OTEL_CONFIG_FILE unset, no imported package may have installed a
// working global TracerProvider, and cuex's own lazy fallback provider
// must stay package-local — StartSpan returning valid span ids for its
// callers must not switch the monitor/context bridge on process-wide
// (phase-6 review finding, previously reproduced).
func TestOffSwitchNothingConstructed(t *testing.T) {
	if v, ok := os.LookupEnv("OTEL_CONFIG_FILE"); ok {
		t.Fatalf("precondition: OTEL_CONFIG_FILE must be unset in the harness environment, found %q", v)
	}

	// Probed in TestMain before any test could install a provider, so the
	// result cannot depend on test order.
	if offProbeSpanValid {
		t.Fatalf("off switch (R1): a real global TracerProvider was installed at process start " +
			"with OTEL_CONFIG_FILE unset — a probe span got valid trace/span ids before any test ran")
	}

	// Delta check: other tests may have pinned a provider into the global
	// delegator by now, so assert only what THIS call changes — cuex's
	// lazy fallback must keep its own spans valid without making the
	// global provider (which the bridge consults) start recording.
	_, before := otel.GetTracerProvider().Tracer("otel-eval-probe").Start(context.Background(), "probe-before")
	before.End()
	_, cuexSpan := cuexruntime.StartSpan(context.Background(), "off-switch-cuex-probe")
	cuexSpan.End()
	if !cuexSpan.SpanContext().IsValid() {
		t.Fatalf("cuex StartSpan no longer yields valid span ids standalone (its lazy fallback broke)")
	}
	_, after := otel.GetTracerProvider().Tracer("otel-eval-probe").Start(context.Background(), "probe-after")
	after.End()
	if !before.SpanContext().IsValid() && after.SpanContext().IsValid() {
		t.Fatalf("off switch (R1): calling cuex StartSpan installed a recording GLOBAL provider — " +
			"every Fork in the process would now record spans with telemetry off")
	}

	// Goroutine budget: nothing telemetry-related may run. The number here
	// is the test runtime's own baseline; the assertion is informational
	// until the bootstrap exists, then it becomes the regression guard.
	if n := runtime.NumGoroutine(); n > 25 {
		t.Logf("note: %d goroutines at off-switch check (baseline for later comparison)", n)
	}
}
