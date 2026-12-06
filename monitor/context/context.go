/*
Copyright 2022 The KubeVela Authors.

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

/*
This code file is credit to @leejanee and @FogDong
*/

package context

import (
	stdctx "context"
	"fmt"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"k8s.io/klog/v2"

	"github.com/kubevela/pkg/util/rand"
)

const (
	// spanTagID is the tag name of span ID.
	spanTagID = "spanID"
	// attemptIDAttr identifies one delivery attempt on every OTel span the
	// bridge emits (kep-opentelemetry.md trace model).
	attemptIDAttr = "kubevela.attempt.id"
	// attrValueMaxLen caps attribute values (KEP R10).
	attrValueMaxLen = 256
	// tracerScope is the instrumentation scope of the bridge.
	tracerScope = "github.com/kubevela/pkg/monitor/context"
)

// Context keep the trace info
type Context interface {
	stdctx.Context
	Logger
	GetContext() stdctx.Context
	SetContext(ctx stdctx.Context)
	AddTag(keysAndValues ...interface{}) Context
	Fork(name string, exporters ...Exporter) Context
	Commit(msg string)
	GetID() string
}

// Logger represents the ability to log messages, both errors and not.
type Logger interface {
	InfoDepth(depth int, msg string, keysAndValues ...interface{})
	Info(msg string, keysAndValues ...interface{})
	Error(err error, msg string, keysAndValues ...interface{})
	ErrorDepth(depth int, err error, msg string, keysAndValues ...interface{})
	Printf(format string, args ...interface{})
	V(level int)
}

type traceContext struct {
	stdctx.Context

	id             string
	name           string
	attemptID      string
	beginTimestamp time.Time
	logLevel       int

	tags      []interface{}
	exporters []Exporter
	parent    *traceContext

	// OTel bridge (KEP R5): the root's span starts lazily on the first
	// Fork — a context that never forks (an idle reconcile) emits nothing
	// (R6) — and every span ends in Commit. With no recording tracer
	// installed, spans stay nil and the bridge adds no work beyond a no-op
	// Start on first Fork.
	otelOnce sync.Once
	otelCtx  stdctx.Context
	span     trace.Span
	otelOff  bool
	tracer   trace.Tracer
}

// Fork a child Context extends parent Context
func (t *traceContext) Fork(id string, exporters ...Exporter) Context {
	name := id
	if id == "" {
		id = t.id
		name = t.name
	} else {
		id = t.id + "." + id
	}

	child := &traceContext{
		Context:        t.Context,
		id:             id,
		name:           name,
		attemptID:      t.attemptID,
		tags:           copySlice(t.tags),
		logLevel:       t.logLevel,
		parent:         t,
		beginTimestamp: time.Now(),
		exporters:      exporters,
	}
	pctx := t.ensureSpanContext()
	if t.otelOff {
		// The tree decided "off" at its root (no recording tracer): skip
		// even the no-op span start so that off adds no per-Fork work.
		child.otelOff = true
	} else {
		child.tracer = t.tracer
		child.otelCtx, child.span = startSpan(t.tracer, pctx, name, t.attemptID)
	}
	return child
}

// ensureSpanContext lazily starts this context's own span (roots start on
// their first Fork) and returns the context carrying it for child spans.
func (t *traceContext) ensureSpanContext() stdctx.Context {
	t.otelOnce.Do(func() {
		if t.span == nil {
			base := t.Context
			if t.parent != nil {
				base = t.parent.ensureSpanContext()
				t.otelOff = t.parent.otelOff
			}
			if !t.otelOff {
				if t.tracer == nil {
					// One provider lookup per tree, at the root.
					t.tracer = otel.Tracer(tracerScope)
				}
				t.otelCtx, t.span = startSpan(t.tracer, base, t.name, t.attemptID)
				t.otelOff = t.span == nil
			}
		}
	})
	if t.otelCtx != nil {
		return t.otelCtx
	}
	return t.Context
}

// startSpan starts a bridge span; it returns (nil, nil) when no recording
// tracer is installed so that off stays free.
func startSpan(tracer trace.Tracer, parent stdctx.Context, name, attemptID string) (stdctx.Context, trace.Span) {
	ctx, span := tracer.Start(parent, name)
	if !span.IsRecording() {
		return nil, nil
	}
	span.SetAttributes(attribute.String(attemptIDAttr, truncate(attemptID)))
	return ctx, span
}

func truncate(s string) string {
	if len(s) > attrValueMaxLen {
		return s[:attrValueMaxLen]
	}
	return s
}

// Commit finish the span record
func (t *traceContext) Commit(msg string) {
	msg = fmt.Sprintf("[Finished]: %s(%s)", t.id, msg)
	duration := time.Since(t.beginTimestamp)
	for _, export := range t.exporters {
		export(t, duration.Seconds())
	}
	if t.logLevel == 0 {
		klog.InfoSDepth(1, msg, t.getTagsWith("duration", duration.String())...)
	}
	t.endSpan()
}

// endSpan attaches the context's tags as attributes (values capped, R10)
// and ends the bridge span, if one was started.
func (t *traceContext) endSpan() {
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

func (t *traceContext) getTagsWith(keysAndValues ...interface{}) []interface{} {
	out := make([]interface{}, 0, len(t.tags)+len(keysAndValues)+2)
	out = append(out, t.tags...)
	out = append(out, keysAndValues...)
	return append(out, spanTagID, t.id)
}

// Info logs a non-error message with the given key/value pairs as context.
func (t *traceContext) Info(msg string, keysAndValues ...interface{}) {
	klog.InfoSDepth(1, msg, t.getTagsWith(keysAndValues...)...)
}

// GetContext get raw context.
func (t *traceContext) GetContext() stdctx.Context {
	return t.Context
}

// SetContext set raw context.
func (t *traceContext) SetContext(ctx stdctx.Context) {
	t.Context = ctx
}

func (t *traceContext) GetID() string {
	return t.id
}

// InfoDepth acts as Info but uses depth to determine which call frame to log.
func (t *traceContext) InfoDepth(depth int, msg string, keysAndValues ...interface{}) {
	klog.InfoSDepth(depth+1, msg, t.getTagsWith(keysAndValues...)...)
}

// Error logs an error, with the given message and key/value pairs as context.
func (t *traceContext) Error(err error, msg string, keysAndValues ...interface{}) {
	klog.ErrorSDepth(1, err, msg, t.getTagsWith(keysAndValues...)...)
}

// ErrorDepth acts as Error but uses depth to determine which call frame to log.
func (t *traceContext) ErrorDepth(depth int, err error, msg string, keysAndValues ...interface{}) {
	klog.ErrorSDepth(depth+1, err, msg, t.getTagsWith(keysAndValues...)...)
}

// Printf formats according to a format specifier and logs.
func (t *traceContext) Printf(format string, args ...interface{}) {
	klog.InfoSDepth(1, fmt.Sprintf(format, args...), t.getTagsWith()...)
}

// V reports whether verbosity at the call site is at least the requested level.
func (t *traceContext) V(level int) {
	t.logLevel = level
}

// AddTag adds some key-value pairs of context to a logger.
func (t *traceContext) AddTag(keysAndValues ...interface{}) Context {
	t.tags = append(t.tags, keysAndValues...)
	return t
}

// NewTraceContext new a TraceContext
func NewTraceContext(ctx stdctx.Context, id string) Context {
	if id == "" {
		id = "i-" + rand.RandomString(8)
	}
	return &traceContext{
		Context:        ctx,
		id:             id,
		name:           id,
		attemptID:      "i-" + rand.RandomString(8),
		beginTimestamp: time.Now(),
	}
}

func copySlice(in []interface{}) []interface{} {
	out := make([]interface{}, len(in))
	copy(out, in)
	return out
}

// Exporter export context info.
type Exporter func(t *traceContext, duration float64)

// DurationMetric export context duration metric.
func DurationMetric(h func(v float64)) Exporter {
	return func(t *traceContext, duration float64) {
		h(duration)
	}
}
