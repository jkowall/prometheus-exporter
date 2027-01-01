package collector

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/spacelift-io/prometheus-exporter/client"
)

// accountMetrics collects the current-value fields of the `metrics` API that
// aggregates does not. It sends its own document because one field missing
// from an older backend's schema fails a whole document, which here costs only
// this collector and not the default aggregates.
type accountMetrics struct {
	maxStackResources          *prometheus.Desc
	resourcesCountByVendor     *prometheus.Desc
	stacksCountByDriftSchedule *prometheus.Desc
	runsNearingTermination     *prometheus.Desc
}

// NewAccountMetrics returns the collector of the remaining account-wide
// figures.
func NewAccountMetrics() Collector {
	return &accountMetrics{
		maxStackResources: prometheus.NewDesc(
			"spacelift_current_max_stack_resources",
			"The number of resources in the stack that has the most",
			nil,
			nil),
		resourcesCountByVendor: prometheus.NewDesc(
			"spacelift_current_resources_count_by_vendor",
			"The number of resources grouped by the vendor of the stack that manages them",
			[]string{"vendor"},
			nil),
		stacksCountByDriftSchedule: prometheus.NewDesc(
			"spacelift_current_stacks_count_by_drift_detection",
			"The number of stacks with drift detection enabled and disabled",
			[]string{"drift_detection"},
			nil),
		runsNearingTermination: prometheus.NewDesc(
			"spacelift_current_runs_scheduled_for_termination",
			"The number of unfinished runs that Spacelift will soon terminate because of their age",
			nil,
			nil),
	}
}

func (c *accountMetrics) Name() string { return "accountmetrics" }

func (c *accountMetrics) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.maxStackResources
	ch <- c.resourcesCountByVendor
	ch <- c.stacksCountByDriftSchedule
	ch <- c.runsNearingTermination
}

// VersionGatedFields declares every field the document selects under
// `metrics`, since an older backend's schema may lack any of them.
func (c *accountMetrics) VersionGatedFields() []string {
	return []string{
		"maxStackSizeByResourceCount",
		"resourcesCountByVendor",
		"driftDetectionCoverage",
		"runsScheduledForTermination",
		"totalCount",
	}
}

type accountMetricsQuery struct {
	// Metrics is nullable. A null without an error means the API has no
	// answer, which must not read as zero runs scheduled for termination.
	Metrics *struct {
		MaxStackSizeByResourceCount []dataPoint `graphql:"maxStackSizeByResourceCount"`
		ResourcesCountByVendor      []dataPoint `graphql:"resourcesCountByVendor"`
		DriftDetectionCoverage      []dataPoint `graphql:"driftDetectionCoverage"`
		RunsScheduledForTermination struct {
			TotalCount int `graphql:"totalCount"`
		} `graphql:"runsScheduledForTermination"`
	} `graphql:"metrics"`
}

func (c *accountMetrics) Collect(ctx context.Context, api client.Client) ([]prometheus.Metric, error) {
	var query accountMetricsQuery
	if err := api.QueryNamed(ctx, &query, nil, "AccountMetrics"); err != nil {
		return nil, err
	}

	if query.Metrics == nil {
		return nil, nil
	}

	var metrics []prometheus.Metric

	if points := query.Metrics.MaxStackSizeByResourceCount; len(points) > 0 {
		metrics = append(metrics, prometheus.MustNewConstMetric(c.maxStackResources, prometheus.GaugeValue, points[0].Value))
	}

	for _, vendor := range query.Metrics.ResourcesCountByVendor {
		if len(vendor.Labels) > 0 {
			metrics = append(metrics, prometheus.MustNewConstMetric(c.resourcesCountByVendor, prometheus.GaugeValue, vendor.Value, vendor.Labels[0]))
		}
	}

	for _, coverage := range query.Metrics.DriftDetectionCoverage {
		if len(coverage.Labels) > 0 {
			metrics = append(metrics, prometheus.MustNewConstMetric(c.stacksCountByDriftSchedule, prometheus.GaugeValue, coverage.Value, coverage.Labels[0]))
		}
	}

	return append(metrics, prometheus.MustNewConstMetric(
		c.runsNearingTermination, prometheus.GaugeValue, float64(query.Metrics.RunsScheduledForTermination.TotalCount))), nil
}
