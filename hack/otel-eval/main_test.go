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
	"io"
	"os"
	"testing"

	"go.opentelemetry.io/otel"
	"k8s.io/klog/v2"
)

// offProbeSpanValid records, BEFORE any test runs, whether a probe span got
// valid ids from the untouched global provider. The off-switch test asserts
// on this value: otel's global provider is a delegator that cannot truly be
// "restored" once a test installs a real provider, so probing after other
// tests would make the off-switch result depend on test order (a phase-6
// review finding, reproduced with -run filters).
var offProbeSpanValid bool

// TestMain silences klog's sink for the harness: monitor/context logs every
// Commit, and writing that to the test's stderr both drowns the output and
// skews the benchmark with terminal I/O. The formatting work inside klog
// still runs, so the disabled-mode baseline keeps today's real logging cost
// minus the sink.
func TestMain(m *testing.M) {
	klog.LogToStderr(false)
	klog.SetOutput(io.Discard)
	_, span := otel.GetTracerProvider().Tracer("otel-eval-probe").Start(context.Background(), "probe")
	offProbeSpanValid = span.SpanContext().IsValid()
	span.End()
	os.Exit(m.Run())
}
