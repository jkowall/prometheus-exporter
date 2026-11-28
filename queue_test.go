package main

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"testing"
)

// TestQueueWithoutAnAnswer covers the nullable search and total, and the
// nullable public pool. A pool whose search or total the API returns as null,
// without an error, must report nothing rather than an empty queue: a
// truncated=0 series would claim the pool's queue was read in full. The
// private pools after it must still report.
func TestQueueWithoutAnAnswer(t *testing.T) {
	for _, test := range []struct {
		name, operation, response string
		// present must appear in the output; absent must not appear
		// anywhere in it.
		present, absent []string
	}{
		{
			name:      "private pools",
			operation: "PrometheusExporter_Queue",
			response: `{"data":{"workerPools":[` +
				`{"id":"pool-unanswered","name":"unanswered","searchSchedulableRuns":null,"searchSchedulableRunsSuggestions":{"filteredCount":0}},` +
				`{"id":"pool-uncounted","name":"uncounted","searchSchedulableRuns":{"edges":[],"pageInfo":{"hasNextPage":false}},"searchSchedulableRunsSuggestions":null},` +
				`{"id":"pool-ok","name":"ok","searchSchedulableRuns":{"edges":[{"node":{"run":{"createdAt":1752700000,"state":"READY","type":"TRACKED","driftDetection":false}}}],"pageInfo":{"hasNextPage":false}},"searchSchedulableRunsSuggestions":{"filteredCount":1}}]}}`,
			present: []string{
				`spacelift_scrape_collector_success{collector="queue"} 1`,
				`spacelift_worker_pool_schedulable_runs{drift="false",state="READY",type="TRACKED",worker_pool_id="pool-ok",worker_pool_name="ok"} 1`,
				`spacelift_worker_pool_oldest_schedulable_run_created_timestamp_seconds{worker_pool_id="pool-ok",worker_pool_name="ok"} 1.7527e+09`,
				`spacelift_worker_pool_schedulable_runs_truncated{worker_pool_id="pool-ok",worker_pool_name="ok"} 0`,
			},
			absent: []string{"pool-unanswered", "pool-uncounted"},
		},
		{
			name:      "public pool, null search",
			operation: "PrometheusExporter_PublicQueue",
			response:  `{"data":{"publicWorkerPool":{"searchSchedulableRuns":null,"searchSchedulableRunsSuggestions":{"filteredCount":0}}}}`,
			present:   []string{`spacelift_scrape_collector_success{collector="publicqueue"} 1`},
			absent:    []string{"spacelift_public_worker_pool_schedulable"},
		},
		{
			name:      "public pool, null total",
			operation: "PrometheusExporter_PublicQueue",
			response:  `{"data":{"publicWorkerPool":{"searchSchedulableRuns":{"edges":[],"pageInfo":{"hasNextPage":false}},"searchSchedulableRunsSuggestions":null}}}`,
			present:   []string{`spacelift_scrape_collector_success{collector="publicqueue"} 1`},
			absent:    []string{"spacelift_public_worker_pool_schedulable"},
		},
		{
			name:      "null public pool",
			operation: "PrometheusExporter_PublicQueue",
			response:  `{"data":{"publicWorkerPool":null}}`,
			present:   []string{`spacelift_scrape_collector_success{collector="publicqueue"} 1`},
			absent:    []string{"spacelift_public_worker_pool_schedulable"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := newGraphQLStub(t, fixture(t, "saas"))
			stub.failOperation(test.operation, test.response)

			output := gather(t, stub.allCollectors(t))

			for _, want := range test.present {
				if !strings.Contains(output, want) {
					t.Errorf("missing %q in:\n%s", want, output)
				}
			}

			for _, unwanted := range test.absent {
				if strings.Contains(output, unwanted) {
					t.Errorf("a search with no answer still produced series mentioning %q:\n%s", unwanted, output)
				}
			}
		})
	}
}

// series is one line of a gathered exposition: the metric name, its labels
// and its value.
type series struct {
	name   string
	labels map[string]string
	value  float64
}

// parseSeries reads a gathered exposition, skipping comments and the series
// whose value gather replaced with a placeholder, such as durations.
func parseSeries(output string) []series {
	var out []series
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// A label value may hold spaces, such as a pool name, so the value
		// is what follows the last space.
		i := strings.LastIndex(line, " ")
		value, err := strconv.ParseFloat(line[i+1:], 64)
		if err != nil {
			continue
		}
		s := series{name: line[:i], labels: map[string]string{}, value: value}
		if name, rest, ok := strings.Cut(line[:i], "{"); ok {
			s.name = name
			for _, pair := range strings.Split(strings.TrimSuffix(rest, "}"), `",`) {
				key, val, _ := strings.Cut(pair, `="`)
				s.labels[key] = strings.TrimSuffix(val, `"`)
			}
		}
		out = append(out, s)
	}

	return out
}

// queueRun is one edge of a schedulable runs search.
func queueRun(state, runType string, drift bool) string {
	return fmt.Sprintf(`{"node":{"run":{"state":%q,"type":%q,"driftDetection":%t}}}`, state, runType, drift)
}

// knownRunTypes are the run types whose READY series are always present.
var knownRunTypes = []string{"DESTROY", "PARSE", "PROPOSED", "TASK", "TESTING", "TRACKED"}

// TestQueueCountsDrift pins how runs are split by drift, on a private pool and
// on the public one: a drift detection run and a non-drift run of the same
// state and type are separate series, the READY series of every known type
// and drift value are present, 0 when no such run is waiting, and other
// states appear only when a run is in them.
func TestQueueCountsDrift(t *testing.T) {
	edges := `{"edges":[` + strings.Join([]string{
		queueRun("READY", "TRACKED", false),
		queueRun("READY", "TRACKED", true),
		queueRun("READY", "TRACKED", true),
		queueRun("READY", "PROPOSED", true),
		queueRun("PLANNING", "TRACKED", true),
	}, ",") + `],"pageInfo":{"hasNextPage":false}}`
	const total = `{"filteredCount":5}`

	want := map[string]float64{"PLANNING/TRACKED/true": 1}
	for _, runType := range knownRunTypes {
		want["READY/"+runType+"/false"] = 0
		want["READY/"+runType+"/true"] = 0
	}
	want["READY/TRACKED/false"] = 1
	want["READY/TRACKED/true"] = 2
	want["READY/PROPOSED/true"] = 1

	for _, test := range []struct {
		name, operation, response, family string
	}{
		{
			name:      "private pool",
			operation: "PrometheusExporter_Queue",
			response: `{"data":{"workerPools":[{"id":"pool","name":"pool",` +
				`"searchSchedulableRuns":` + edges + `,"searchSchedulableRunsSuggestions":` + total + `}]}}`,
			family: "spacelift_worker_pool_schedulable_runs",
		},
		{
			name:      "public pool",
			operation: "PrometheusExporter_PublicQueue",
			response: `{"data":{"publicWorkerPool":{` +
				`"searchSchedulableRuns":` + edges + `,"searchSchedulableRunsSuggestions":` + total + `}}}`,
			family: "spacelift_public_worker_pool_schedulable_runs",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := newGraphQLStub(t, fixture(t, "saas"))
			stub.failOperation(test.operation, test.response)

			got := map[string]float64{}
			for _, s := range parseSeries(gather(t, stub.allCollectors(t))) {
				if s.name == test.family {
					got[s.labels["state"]+"/"+s.labels["type"]+"/"+s.labels["drift"]] = s.value
				}
			}

			if !maps.Equal(got, want) {
				t.Errorf("%s by state/type/drift = %v, want %v", test.family, got, want)
			}
		})
	}
}

// TestQueueReadyMatchesRunsPending pins how the READY series relate to the
// default pool series, for every pool in every shape whose search is complete,
// the public pool included: READY summed across types and drift values is the
// pool's waiting runs, which the fixtures answer consistently with the pool's
// runs_pending series.
func TestQueueReadyMatchesRunsPending(t *testing.T) {
	// The public pool has no labels, so it is keyed as "public".
	poolOf := func(s series) (string, string, bool) {
		if name, ok := strings.CutPrefix(s.name, "spacelift_public_worker_pool_"); ok {
			return "public", name, true
		}
		if name, ok := strings.CutPrefix(s.name, "spacelift_worker_pool_"); ok {
			return s.labels["worker_pool_id"], name, true
		}
		return "", "", false
	}

	for _, shape := range []string{"saas", "self-hosted", "new-account"} {
		t.Run(shape, func(t *testing.T) {
			stub := newGraphQLStub(t, fixture(t, shape))

			pending, truncated, ready := map[string]float64{}, map[string]float64{}, map[string]float64{}
			for _, s := range parseSeries(gather(t, stub.allCollectors(t))) {
				pool, name, ok := poolOf(s)
				if !ok {
					continue
				}
				switch {
				case name == "runs_pending":
					pending[pool] = s.value
				case name == "schedulable_runs_truncated":
					truncated[pool] = s.value
				case name == "schedulable_runs" && s.labels["state"] == "READY":
					ready[pool] += s.value
				}
			}

			if _, ok := truncated["public"]; !ok {
				t.Error("no public pool queue to compare")
			}
			compared := 0
			for pool, flag := range truncated {
				if flag != 0 {
					continue
				}
				compared++
				if ready[pool] != pending[pool] {
					t.Errorf("pool %s: READY schedulable runs sum to %v, want runs_pending %v", pool, ready[pool], pending[pool])
				}
			}
			if compared < 2 {
				t.Fatalf("compared %d pools, want a private and the public one", compared)
			}
		})
	}
}

// TestPublicQueueTruncated pins that the public pool's total is read: two runs
// returned of three matched must report truncated and withhold the oldest-run
// time, which a total read as zero would not. The fixtures' public pools are
// complete, so their goldens cannot show this.
func TestPublicQueueTruncated(t *testing.T) {
	stub := newGraphQLStub(t, fixture(t, "saas"))
	stub.failOperation("PrometheusExporter_PublicQueue", `{"data":{"publicWorkerPool":{"searchSchedulableRuns":{"edges":[`+
		`{"node":{"run":{"createdAt":1752700000,"state":"READY","type":"TRACKED","driftDetection":false}}},`+
		`{"node":{"run":{"createdAt":1752700100,"state":"READY","type":"TRACKED","driftDetection":false}}}],`+
		`"pageInfo":{"hasNextPage":false}},"searchSchedulableRunsSuggestions":{"filteredCount":3}}}}`)

	output := gather(t, stub.allCollectors(t))

	for _, want := range []string{
		`spacelift_public_worker_pool_schedulable_runs{drift="false",state="READY",type="TRACKED"} 2`,
		`spacelift_public_worker_pool_schedulable_runs_truncated 1`,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}

	if strings.Contains(output, "spacelift_public_worker_pool_oldest_schedulable_run_created_timestamp_seconds ") {
		t.Errorf("a truncated public pool still reports its oldest-run time:\n%s", output)
	}
}
