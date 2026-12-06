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

	// Importing the cuex runtime is the point of this test: its package
	// init() must not install a real TracerProvider (KEP R1/R7 — the
	// provider becomes lazy; off means nothing constructed).
	_ "github.com/kubevela/pkg/cue/cuex/runtime"
)

// TestOffSwitchNothingConstructed is the off-switch check (R1, R2):
// with OTEL_CONFIG_FILE unset, no imported package may have installed a
// working TracerProvider, and no telemetry goroutines may exist. Today
// pkg/cue/cuex/runtime's init() installs an SDK provider, so this fails.
func TestOffSwitchNothingConstructed(t *testing.T) {
	if v, ok := os.LookupEnv("OTEL_CONFIG_FILE"); ok {
		t.Fatalf("precondition: OTEL_CONFIG_FILE must be unset in the harness environment, found %q", v)
	}

	_, span := otel.GetTracerProvider().Tracer("otel-eval-probe").Start(context.Background(), "probe")
	defer span.End()
	if span.SpanContext().IsValid() {
		t.Fatalf("off switch (R1): a real TracerProvider is installed with OTEL_CONFIG_FILE unset — "+
			"a probe span got valid trace/span ids (trace %s). pkg/cue/cuex/runtime's init() installs an SDK provider; "+
			"it must become lazy so that off constructs nothing", span.SpanContext().TraceID())
	}

	// Goroutine budget: nothing telemetry-related may run. The number here
	// is the test runtime's own baseline; the assertion is informational
	// until the bootstrap exists, then it becomes the regression guard.
	if n := runtime.NumGoroutine(); n > 25 {
		t.Logf("note: %d goroutines at off-switch check (baseline for later comparison)", n)
	}
}
