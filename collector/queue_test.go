package collector

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func pageOf(t *testing.T, body string) schedulableRuns {
	t.Helper()

	var runs schedulableRuns
	if err := json.Unmarshal([]byte(body), &runs); err != nil {
		t.Fatalf("decoding page: %v", err)
	}

	return runs
}

// readyZeros is every READY count of an empty queue, in summary order.
var readyZeros = []runCount{
	{runKey: runKey{state: "READY", runType: "DESTROY", drift: false}},
	{runKey: runKey{state: "READY", runType: "DESTROY", drift: true}},
	{runKey: runKey{state: "READY", runType: "PARSE", drift: false}},
	{runKey: runKey{state: "READY", runType: "PARSE", drift: true}},
	{runKey: runKey{state: "READY", runType: "PROPOSED", drift: false}},
	{runKey: runKey{state: "READY", runType: "PROPOSED", drift: true}},
	{runKey: runKey{state: "READY", runType: "TASK", drift: false}},
	{runKey: runKey{state: "READY", runType: "TASK", drift: true}},
	{runKey: runKey{state: "READY", runType: "TESTING", drift: false}},
	{runKey: runKey{state: "READY", runType: "TESTING", drift: true}},
	{runKey: runKey{state: "READY", runType: "TRACKED", drift: false}},
	{runKey: runKey{state: "READY", runType: "TRACKED", drift: true}},
}

// readyWith returns readyZeros with the given READY counts set, after the
// given counts of other states, which sort before READY.
func readyWith(before []runCount, ready map[runKey]int) []runCount {
	out := append([]runCount(nil), before...)
	for _, zero := range readyZeros {
		zero.count = ready[zero.runKey]
		out = append(out, zero)
	}

	return out
}

func TestSummarizeQueue(t *testing.T) {
	int64p := func(v int64) *int64 { return &v }

	// A drift detection run and a non-drift run of the same state and type
	// are counted apart. The oldest run is neither the first nor the last
	// edge.
	const mixed = `{"edges":[
		{"node":{"run":{"createdAt":300,"state":"READY","type":"TRACKED","driftDetection":false}}},
		{"node":{"run":{"createdAt":100,"state":"PLANNING","type":"PROPOSED","driftDetection":true}}},
		{"node":{"run":{"createdAt":200,"state":"READY","type":"TRACKED","driftDetection":true}}},
		{"node":{"run":{"createdAt":400,"state":"READY","type":"PROPOSED","driftDetection":true}}}
	],"pageInfo":{"hasNextPage":false}}`
	mixedCounts := readyWith(
		[]runCount{{runKey: runKey{state: "PLANNING", runType: "PROPOSED", drift: true}, count: 1}},
		map[runKey]int{
			{state: "READY", runType: "PROPOSED", drift: true}: 1,
			{state: "READY", runType: "TRACKED", drift: false}: 1,
			{state: "READY", runType: "TRACKED", drift: true}:  1,
		})

	for _, test := range []struct {
		name  string
		page  string
		total int
		want  queueSummary
	}{
		{
			// Every READY type and drift value is reported as 0, so a
			// scaler selecting one series never finds it missing.
			name: "empty: READY zeros, no oldest",
			page: `{"edges":[],"pageInfo":{"hasNextPage":false}}`,
			want: queueSummary{counts: readyZeros},
		},
		{
			name:  "complete: oldest found whatever the order",
			page:  mixed,
			total: 4,
			want:  queueSummary{counts: mixedCounts, oldest: int64p(100)},
		},
		{
			name:  "one short: truncated, oldest withheld",
			page:  mixed,
			total: 5,
			want:  queueSummary{counts: mixedCounts, truncated: true},
		},
		{
			// The search reports hasNextPage false regardless, so only the
			// total says that runs are missing.
			name:  "partial with hasNextPage false: truncated, oldest withheld",
			page:  mixed,
			total: 750,
			want:  queueSummary{counts: mixedCounts, truncated: true},
		},
		{
			name:  "partial by hasNextPage alone: oldest withheld",
			page:  `{"edges":[{"node":{"run":{"createdAt":100,"state":"READY","type":"TRACKED","driftDetection":false}}}],"pageInfo":{"hasNextPage":true}}`,
			total: 1,
			want: queueSummary{
				counts:    readyWith(nil, map[runKey]int{{state: "READY", runType: "TRACKED", drift: false}: 1}),
				truncated: true,
			},
		},
		{
			// The total comes from a separate field, so a run starting or
			// finishing between the two can make it differ from the search.
			// More returned than counted is still everything.
			name:  "more returned than counted",
			page:  mixed,
			total: 3,
			want:  queueSummary{counts: mixedCounts, oldest: int64p(100)},
		},
		{
			// A type outside the known set is reported when returned, in
			// order, and its other drift value is not zero-filled.
			name: "unknown type",
			page: `{"edges":[
				{"node":{"run":{"createdAt":100,"state":"READY","type":"FUTURE_TYPE","driftDetection":true}}}
			],"pageInfo":{"hasNextPage":false}}`,
			total: 1,
			want: queueSummary{counts: slices.Concat(
				readyZeros[:2],
				[]runCount{{runKey: runKey{state: "READY", runType: "FUTURE_TYPE", drift: true}, count: 1}},
				readyZeros[2:],
			), oldest: int64p(100)},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := summarizeQueue(pageOf(t, test.page), test.total); !reflect.DeepEqual(got, test.want) {
				t.Errorf("summarizeQueue = %+v, want %+v", got, test.want)
			}
		})
	}
}
