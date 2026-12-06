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
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// TestCostBudgetReferenceRun is the cost check (R14): the reference run's
// spans are exported over OTLP/HTTP to a byte-counting sink; the run must
// produce the required span set within the span and byte budgets. Today it
// fails because no spans are produced at all (the required set is empty),
// which is reported as a budget-contract failure rather than a pass.
func TestCostBudgetReferenceRun(t *testing.T) {
	var bytes atomic.Int64
	var requests atomic.Int64
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		n := r.ContentLength
		if n < 0 {
			n = 0
		}
		bytes.Add(n)
		w.WriteHeader(http.StatusOK)
	}))
	defer sink.Close()

	exp, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpointURL(sink.URL),
		otlptracehttp.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("otlp exporter: %v", err)
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(prev)

	countingRecorder := newCountingProcessor()
	tp.RegisterSpanProcessor(countingRecorder)

	driveReferenceRun(context.Background())
	if err := tp.Shutdown(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}

	spans := countingRecorder.count.Load()
	if spans == 0 {
		t.Fatalf("cost budget (R14): the reference run exported 0 spans — the bridge is not implemented, so the "+
			"budget contract (≤ %d spans, ≤ %d bytes, required set %v) cannot be satisfied",
			ReferenceRunMaxSpans, ReferenceRunMaxBytes, RequiredReferenceSpans)
	}
	if spans > ReferenceRunMaxSpans {
		t.Fatalf("cost budget (R14): %d spans > budget %d", spans, ReferenceRunMaxSpans)
	}
	if b := bytes.Load(); b > ReferenceRunMaxBytes {
		t.Fatalf("cost budget (R14): %d exported bytes > budget %d", b, ReferenceRunMaxBytes)
	}
	t.Logf("reference run: %d spans, %d bytes in %d request(s)", spans, bytes.Load(), requests.Load())
}

type countingProcessor struct {
	count atomic.Int64
}

func newCountingProcessor() *countingProcessor { return &countingProcessor{} }

func (c *countingProcessor) OnStart(context.Context, sdktrace.ReadWriteSpan) {}
func (c *countingProcessor) OnEnd(sdktrace.ReadOnlySpan)                     { c.count.Add(1) }
func (c *countingProcessor) Shutdown(context.Context) error                  { return nil }
func (c *countingProcessor) ForceFlush(context.Context) error                { return nil }
