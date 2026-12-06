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
	"fmt"
	"unicode/utf8"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// resolveSpan starts this context's own span exactly once (roots start on
// their first Fork; children are resolved at Fork time) and returns the
// context carrying it for child spans, plus the tree's off decision and
// tracer. It is safe for concurrent use with Commit and other Forks.
func (t *traceContext) resolveSpan() (stdctx.Context, bool, trace.Tracer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.resolved {
		t.resolved = true
		base := t.Context
		if t.parent != nil {
			pctx, off, tracer := t.parent.resolveSpan()
			t.otelOff, t.tracer = off, tracer
			if pctx != nil {
				base = pctx
			}
		} else if t.tracer == nil {
			// One provider lookup per tree, at the root. The decision is
			// pinned for the tree's lifetime: a provider installed later
			// applies to the next delivery attempt, never mid-tree.
			t.tracer = otel.Tracer(tracerScope)
		}
		// A context committed before it ever forked must not start a span
		// retroactively (Fork after Commit is legal in this API).
		if !t.otelOff && !t.ended {
			t.otelCtx, t.span = startSpan(t.tracer, base, t.name, t.attemptID)
			t.otelOff = t.span == nil
		}
	}
	if t.otelOff {
		return nil, true, nil
	}
	// otelCtx stays valid after the span ends: a child forked after this
	// context committed parents to the ended span, which OTel permits.
	return t.otelCtx, false, t.tracer
}

// startSpan starts a bridge span; it returns (nil, nil) when no real
// tracer provider is installed so that off stays free. A valid but
// sampled-out span is kept so it still ends and propagates correctly.
func startSpan(tracer trace.Tracer, parent stdctx.Context, name, attemptID string) (stdctx.Context, trace.Span) {
	ctx, span := tracer.Start(parent, name)
	if !span.SpanContext().IsValid() {
		return nil, nil
	}
	if span.IsRecording() {
		span.SetAttributes(attribute.String(attemptIDAttr, truncate(attemptID)))
	}
	return ctx, span
}

// endSpan attaches the context's tags as attributes (values capped, R10)
// and ends the bridge span, exactly once, if one was started.
func (t *traceContext) endSpan() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ended = true
	if t.span == nil {
		return
	}
	if t.span.IsRecording() {
		for i := 0; i+1 < len(t.tags); i += 2 {
			t.span.SetAttributes(attribute.String(
				truncate(fmt.Sprint(t.tags[i])), truncate(fmt.Sprint(t.tags[i+1]))))
		}
	}
	t.span.End()
	t.span = nil
}

// truncate caps attribute values at attrValueMaxLen bytes without ever
// splitting a multi-byte UTF-8 rune (OTLP strings must stay valid UTF-8).
func truncate(s string) string {
	if len(s) <= attrValueMaxLen {
		return s
	}
	n := attrValueMaxLen
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
