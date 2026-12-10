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
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	// Register this module's collectors so the scan sees them: pkg's only
	// collector today (controller_client_request_time_seconds, which has a
	// "cluster" label) registers into controller-runtime's registry from
	// controller/client's init(). Repos reusing the harness import their
	// own metrics packages in their harness wrapper.
	_ "github.com/kubevela/pkg/controller/client"
	_ "github.com/kubevela/pkg/monitor/metrics"
)

// objectNameLabels are label names that identify Kubernetes objects. R9
// (revision 2) prohibits NEW labels from this family; existing gated series
// (kubevela app_name/namespace labels) are grandfathered through the
// baseline file.
var objectNameLabels = map[string]bool{
	"app_name": true, "application": true, "name": true, "namespace": true,
	"resource_name": true, "object_name": true, "cluster": true,
}

const labelBaselineFile = "testdata/metric-label-baseline.txt"

// TestNoNewObjectNameMetricLabels is R9: gather from both registries this
// module writes to (the default one and controller-runtime's), collect
// (metric, label) pairs from the object-name family, and diff them against
// the reviewed baseline; any NEW pair fails.
//
// Honest limitation (phase-6 review): Gather only reports label pairs for
// series that have been OBSERVED, so a *Vec whose series were never
// exercised in this process is invisible here. pkg's known declared pair
// (controller_client_request_time_seconds{cluster}) is therefore carried in
// the baseline by review, not by observation; repos whose test wrappers
// exercise their metrics (kubevela's envtest suites do) get the full check.
func TestNoNewObjectNameMetricLabels(t *testing.T) {
	var found []string
	for _, g := range []prometheus.Gatherer{prometheus.DefaultGatherer, ctrlmetrics.Registry} {
		families, err := g.Gather()
		if err != nil {
			t.Fatalf("gather: %v", err)
		}
		for _, mf := range families {
			for _, m := range mf.GetMetric() {
				for _, lp := range m.GetLabel() {
					if objectNameLabels[lp.GetName()] {
						found = append(found, mf.GetName()+"{"+lp.GetName()+"}")
					}
				}
			}
		}
	}
	sort.Strings(found)
	found = dedupe(found)

	raw, err := os.ReadFile(labelBaselineFile)
	if err != nil {
		t.Fatalf("metric labels (R9): baseline %s is missing — generate it from the shipped metric set "+
			"with existing feature gates enabled, review it, and commit it; the check then fails only on NEW "+
			"object-name labels. Observed now in this module: %v", labelBaselineFile, found)
	}
	baseline := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			baseline[line] = true
		}
	}
	var fresh []string
	for _, f := range found {
		if !baseline[f] {
			fresh = append(fresh, f)
		}
	}
	if len(fresh) > 0 {
		t.Fatalf("metric labels (R9): NEW object-name labels not in the reviewed baseline: %v", fresh)
	}
}

func dedupe(in []string) []string {
	out := in[:0]
	var prev string
	for _, s := range in {
		if s != prev {
			out = append(out, s)
		}
		prev = s
	}
	return out
}
