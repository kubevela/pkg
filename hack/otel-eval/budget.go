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

// Package oteleval is the evaluation harness for the OpenTelemetry KEP
// (kubevela/design/vela-core/kep-opentelemetry.md). It encodes the KEP's
// requirement checks so that they fail against the current codebase and
// pass only when the implementation phases satisfy them. kubevela and
// workflow reuse these checks by importing this package in their own
// harness tests once they wire the shared bootstrap (KEP rollout table).
package oteleval

// Budgets and contracts from the KEP. These are the single source the
// checks read, so a KEP budget change is one edit here.
const (
	// ReferenceRunMaxSpans is R14: spans for the reference run
	// (3 components, 10 dispatched resources).
	ReferenceRunMaxSpans = 200
	// ReferenceRunMaxBytes is R14: exported OTLP bytes for the reference run.
	ReferenceRunMaxBytes = 128 * 1024
	// MaxSpansPerExtraResource is R14's linear-growth bound.
	MaxSpansPerExtraResource = 3
	// OverheadMaxPercentDefault and OverheadMaxPercentFull are R13.
	OverheadMaxPercentDefault = 2.0
	OverheadMaxPercentFull    = 5.0
	// AttributeValueMaxLen is R10.
	AttributeValueMaxLen = 256
	// AttemptIDAttribute is the identity attribute every delivery span
	// must carry (KEP trace model).
	AttemptIDAttribute = "kubevela.attempt.id"
)

// RequiredReferenceSpans is the minimal span-name set a reference delivery
// attempt must produce (golden-trace contract, R5 with the three-lifecycle
// model). Names are registry entries; the monitor/context bridge emits the
// Fork id as the span name.
var RequiredReferenceSpans = []string{
	"delivery.attempt",
	"application.parse",
	"policy.render",
	"workflow.execution",
	"workflow.step",
	"resource.apply",
	"delivery.summary",
}
