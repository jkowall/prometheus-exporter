package main

import (
	"strings"
	"testing"
)

// TestAccountMetricsNullMetrics serves a null `metrics` root without an error.
// The collector then reports nothing, rather than zero runs scheduled for
// termination, which would read as healthy.
func TestAccountMetricsNullMetrics(t *testing.T) {
	stub := newGraphQLStub(t, fixture(t, "saas"))
	stub.failOperation("PrometheusExporter_AccountMetrics", `{"data":{"metrics":null}}`)
	output := gather(t, stub.exporter(t, map[string]bool{"accountmetrics": true}, false))

	for _, family := range []string{
		"spacelift_current_max_stack_resources",
		"spacelift_current_resources_count_by_vendor",
		"spacelift_current_stacks_count_by_drift_detection",
		"spacelift_current_runs_scheduled_for_termination",
	} {
		if strings.Contains(output, family) {
			t.Errorf("%s is emitted for a null metrics root:\n%s", family, output)
		}
	}
	if want := `spacelift_scrape_collector_success{collector="accountmetrics"} 1`; !strings.Contains(output, want) {
		t.Errorf("missing %q in:\n%s", want, output)
	}
}

// TestAccountMetricsSkipsUnlabelledPoints leaves out a grouped value whose
// label the API did not return, since it cannot be attributed to a group.
func TestAccountMetricsSkipsUnlabelledPoints(t *testing.T) {
	stub := newGraphQLStub(t, fixture(t, "saas"))
	stub.failOperation("PrometheusExporter_AccountMetrics", `{"data":{"metrics":{
		"maxStackSizeByResourceCount":[],
		"resourcesCountByVendor":[{"value":9,"labels":[]},{"value":4,"labels":["Pulumi"]}],
		"driftDetectionCoverage":[{"value":9,"labels":[]}],
		"runsScheduledForTermination":{"totalCount":1}}}}`)
	output := gather(t, stub.exporter(t, map[string]bool{"accountmetrics": true}, false))

	for _, want := range []string{
		`spacelift_current_resources_count_by_vendor{vendor="Pulumi"} 4`,
		`spacelift_current_runs_scheduled_for_termination 1`,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
	for _, unwanted := range []string{`vendor=""`, "spacelift_current_stacks_count_by_drift_detection", "spacelift_current_max_stack_resources"} {
		if strings.Contains(output, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, output)
		}
	}
}
