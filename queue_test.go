package main

import (
	"fmt"
	"strings"
	"testing"
)

const (
	privateOldest    = `spacelift_worker_pool_oldest_pending_run_created_timestamp_seconds{worker_pool_id="p",worker_pool_name="pool"} `
	privateTruncated = `spacelift_worker_pool_pending_runs_truncated{worker_pool_id="p",worker_pool_name="pool"} `
	publicOldest     = "spacelift_public_worker_pool_oldest_pending_run_created_timestamp_seconds "
	publicTruncated  = "spacelift_public_worker_pool_pending_runs_truncated "
)

// pendingRuns renders a pool's search for its waiting runs and their total.
func pendingRuns(total int, hasNextPage bool, createdAt ...int64) string {
	edges := make([]string, 0, len(createdAt))
	for _, created := range createdAt {
		edges = append(edges, fmt.Sprintf(`{"node":{"run":{"createdAt":%d}}}`, created))
	}

	return fmt.Sprintf(
		`"searchSchedulableRuns":{"edges":[%s],"pageInfo":{"hasNextPage":%t}},"searchSchedulableRunsSuggestions":{"filteredCount":%d}`,
		strings.Join(edges, ","), hasNextPage, total)
}

// TestQueue covers what a private pool and the public one report for a given
// search. An empty wantTruncated or wantOldest means the series is absent.
func TestQueue(t *testing.T) {
	for _, test := range []struct {
		name, pool                string
		wantOldest, wantTruncated string
	}{
		{name: "nothing waiting", pool: pendingRuns(0, false), wantTruncated: "0"},
		{name: "oldest whatever the order", pool: pendingRuns(3, false, 300, 100, 200), wantOldest: "100", wantTruncated: "0"},
		// An older run could be among those left out.
		{name: "fewer returned than matched", pool: pendingRuns(3, false, 100, 200), wantTruncated: "1"},
		{name: "another page", pool: pendingRuns(1, true, 100), wantTruncated: "1"},
		// A run that started between the search and the count.
		{name: "more returned than matched", pool: pendingRuns(1, false, 100, 200), wantOldest: "100", wantTruncated: "0"},
		// A null is no answer, which must not read as an empty queue.
		{name: "null search", pool: `"searchSchedulableRuns":null,"searchSchedulableRunsSuggestions":{"filteredCount":0}`},
		{name: "null total", pool: `"searchSchedulableRuns":{"edges":[],"pageInfo":{"hasNextPage":false}},"searchSchedulableRunsSuggestions":null`},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := newGraphQLStub(t, fixture(t, "saas"))
			stub.failOperation("PrometheusExporter_Queue", `{"data":{"workerPools":[{"id":"p","name":"pool",`+test.pool+`}]}}`)
			stub.failOperation("PrometheusExporter_PublicQueue", `{"data":{"publicWorkerPool":{`+test.pool+`}}}`)
			output := gather(t, stub.allCollectors(t))

			for series, want := range map[string]string{
				privateOldest: test.wantOldest, privateTruncated: test.wantTruncated,
				publicOldest: test.wantOldest, publicTruncated: test.wantTruncated,
			} {
				if want == "" {
					if strings.Contains(output, "\n"+series) {
						t.Errorf("unexpected series %s in:\n%s", series, output)
					}
					continue
				}
				if !strings.Contains(output, "\n"+series+want+"\n") {
					t.Errorf("missing %q in:\n%s", series+want, output)
				}
			}
		})
	}
}

// TestQueueNullPublicPool serves a null public pool, which reports nothing.
func TestQueueNullPublicPool(t *testing.T) {
	stub := newGraphQLStub(t, fixture(t, "saas"))
	stub.failOperation("PrometheusExporter_PublicQueue", `{"data":{"publicWorkerPool":null}}`)
	output := gather(t, stub.allCollectors(t))

	for _, unwanted := range []string{publicOldest, publicTruncated} {
		if strings.Contains(output, unwanted) {
			t.Errorf("a null public pool still produced %q:\n%s", unwanted, output)
		}
	}
	if want := `spacelift_scrape_collector_success{collector="publicqueue"} 1`; !strings.Contains(output, want) {
		t.Errorf("missing %q in:\n%s", want, output)
	}
}
