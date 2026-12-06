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

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// bridgeRecorder runs f with a recording tracer wired into a fresh context
// tree (bypassing the global provider, so tests stay order-independent)
// and returns the recorder.
func bridgeRecorder(t *testing.T, f func(root Context)) *tracetest.SpanRecorder {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = tp.Shutdown(stdctx.Background()) })
	root := NewTraceContext(stdctx.Background(), "root").(*traceContext)
	root.tracer = tp.Tracer(tracerScope)
	f(root)
	return recorder
}

// TestConcurrentForkAndCommit is the regression test for the data race
// between a context's first Fork resolving its span and a concurrent
// Commit ending it (caught by phase-6 review; fails under -race on the
// unsynchronized bridge).
func TestConcurrentForkAndCommit(t *testing.T) {
	recorder := bridgeRecorder(t, func(root Context) {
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
	})
	for _, s := range recorder.Started() {
		if !s.SpanContext().IsValid() {
			t.Fatalf("invalid span recorded")
		}
	}
}

// TestForkAfterCommitDoesNotRestartSpan: committing a context and then
// forking from it must not start a second span with the same name (the
// old lazy path leaked one), and every started span must end.
func TestForkAfterCommitDoesNotRestartSpan(t *testing.T) {
	recorder := bridgeRecorder(t, func(root Context) {
		child := root.Fork("child")
		child.Commit("first")
		grandchild := child.Fork("grandchild")
		grandchild.Commit("after parent commit")
		root.Commit("root")
	})
	started, ended := recorder.Started(), recorder.Ended()
	if len(started) != len(ended) {
		t.Fatalf("span leak: %d started, %d ended", len(started), len(ended))
	}
	names := map[string]int{}
	for _, s := range started {
		names[s.Name()]++
	}
	if names["child"] != 1 {
		t.Fatalf("committed span restarted: child started %d times (names: %v)", names["child"], names)
	}
}

// TestCommitTwiceEndsOnce: a double Commit must not double-End the span.
func TestCommitTwiceEndsOnce(t *testing.T) {
	recorder := bridgeRecorder(t, func(root Context) {
		child := root.Fork("child")
		child.Commit("once")
		child.Commit("twice")
		root.Commit("root")
	})
	if n := len(recorder.Ended()); n != 2 {
		t.Fatalf("expected 2 ended spans (child, root), got %d", n)
	}
}

// TestTruncateKeepsValidUTF8: the 256-byte cap must never split a rune
// (OTLP requires valid UTF-8 strings).
func TestTruncateKeepsValidUTF8(t *testing.T) {
	s := strings.Repeat("界", 100) // 300 bytes of 3-byte runes
	got := truncate(s)
	if len(got) > attrValueMaxLen {
		t.Fatalf("not truncated: %d bytes", len(got))
	}
	if !utf8.ValidString(got) {
		t.Fatalf("truncation produced invalid UTF-8")
	}
	if len(got) != 255 { // 85 whole runes; byte 256 would split the 86th
		t.Fatalf("expected 255 bytes after rune-safe cut, got %d", len(got))
	}
}

// TestAttemptIDInjection: a caller-provided attempt id (KEP R4) must land
// on every span.
func TestAttemptIDInjection(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = tp.Shutdown(stdctx.Background()) })
	root := NewTraceContextWithAttempt(stdctx.Background(), "root", "i-durable1").(*traceContext)
	root.tracer = tp.Tracer(tracerScope)
	root.Fork("step").Commit("done")
	root.Commit("root")
	for _, s := range recorder.Ended() {
		found := false
		for _, kv := range s.Attributes() {
			if string(kv.Key) == attemptIDAttr && kv.Value.AsString() == "i-durable1" {
				found = true
			}
		}
		if !found {
			t.Fatalf("span %q missing injected attempt id", s.Name())
		}
	}
}
