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

package context

import (
	stdctx "context"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestOtelBridge(t *testing.T) {
	RegisterFailHandler(ginkgo.Fail)
	ginkgo.RunSpecs(t, "Fork/Commit OpenTelemetry Bridge Suite")
}

// bridgeTree wires a recording tracer into a fresh context tree, bypassing
// the global provider so specs stay order-independent, and returns the root
// together with the recorder. A non-empty attemptID exercises the durable
// attempt-id injection API (KEP R4).
func bridgeTree(attemptID string) (Context, *tracetest.SpanRecorder) {
	ginkgo.GinkgoHelper()
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	ginkgo.DeferCleanup(func() {
		Expect(tp.Shutdown(stdctx.Background())).To(Succeed())
	})
	var root Context
	if attemptID == "" {
		root = NewTraceContext(stdctx.Background(), "root")
	} else {
		root = NewTraceContextWithAttempt(stdctx.Background(), "root", attemptID)
	}
	root.(*traceContext).tracer = tp.Tracer(tracerScope)
	return root, recorder
}

// attributesOf flattens a recorded span's attributes for matcher use.
func attributesOf(s sdktrace.ReadOnlySpan) map[string]string {
	attrs := map[string]string{}
	for _, kv := range s.Attributes() {
		attrs[string(kv.Key)] = kv.Value.AsString()
	}
	return attrs
}

var _ = ginkgo.Describe("Fork/Commit OpenTelemetry bridge", func() {
	ginkgo.It("stays consistent under concurrent Fork and Commit", func() {
		// Regression for the data race between a context's first Fork
		// resolving its span and a concurrent Commit ending it (fails
		// under -race on the unsynchronized bridge).
		root, recorder := bridgeTree("")
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				root.Fork("step").Commit("done")
			}()
			wg.Add(1)
			go func() {
				defer wg.Done()
				root.Commit("racing commit")
			}()
		}
		wg.Wait()
		for _, s := range recorder.Started() {
			Expect(s.SpanContext().IsValid()).To(BeTrue(),
				"span %q was recorded with an invalid context", s.Name())
		}
	})

	ginkgo.It("does not restart a committed span on a later Fork, and ends every span", func() {
		root, recorder := bridgeTree("")
		child := root.Fork("child")
		child.Commit("first")
		grandchild := child.Fork("grandchild")
		grandchild.Commit("after parent commit")
		root.Commit("root")

		started, ended := recorder.Started(), recorder.Ended()
		Expect(ended).To(HaveLen(len(started)), "every started span must end")
		names := map[string]int{}
		for _, s := range started {
			names[s.Name()]++
		}
		Expect(names).To(HaveKeyWithValue("child", 1),
			"a committed span must not be restarted by a later Fork")
	})

	ginkgo.It("ends a span exactly once when Commit is called twice", func() {
		root, recorder := bridgeTree("")
		child := root.Fork("child")
		child.Commit("once")
		child.Commit("twice")
		root.Commit("root")
		Expect(recorder.Ended()).To(HaveLen(2)) // child and root, once each
	})

	ginkgo.It("lands a caller-provided attempt id on every span", func() {
		root, recorder := bridgeTree("i-durable1")
		root.Fork("step").Commit("done")
		root.Commit("root")
		spans := recorder.Ended()
		Expect(spans).NotTo(BeEmpty())
		for _, s := range spans {
			Expect(attributesOf(s)).To(HaveKeyWithValue(attemptIDAttr, "i-durable1"),
				"span %q is missing the injected attempt id", s.Name())
		}
	})

	ginkgo.It("exports tags added before Commit as attributes with capped values", func() {
		root, recorder := bridgeTree("")
		child := root.Fork("child")
		child.AddTag("step_name", "deploy", "oversized", strings.Repeat("x", 300))
		child.Commit("done")
		root.Commit("root")

		var attrs map[string]string
		for _, s := range recorder.Ended() {
			if s.Name() == "child" {
				attrs = attributesOf(s)
			}
		}
		Expect(attrs).To(HaveKeyWithValue("step_name", "deploy"))
		Expect(attrs["oversized"]).To(HaveLen(attrValueMaxLen),
			"tag values must be capped at the attribute limit (R10)")
	})

	ginkgo.Describe("truncate", func() {
		ginkgo.It("caps values without ever splitting a rune", func() {
			s := strings.Repeat("界", 100) // 300 bytes of 3-byte runes
			got := truncate(s)
			Expect(len(got)).To(BeNumerically("<=", attrValueMaxLen))
			Expect(utf8.ValidString(got)).To(BeTrue(),
				"truncation must keep valid UTF-8 (OTLP rejects invalid strings)")
			// 85 whole runes are 255 bytes; byte 256 would split the 86th.
			Expect(got).To(HaveLen(255))
		})
	})
})
