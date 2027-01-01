package collector

import (
	"context"
	"slices"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/spacelift-io/prometheus-exporter/client"
)

// runStateReady is the state of a run that could start as soon as a worker is
// free. A confirmed run waiting for a worker to apply it is left out: its
// creation time includes the plan and the wait for a confirmation, so it says
// nothing about the queue.
const runStateReady = "READY"

// searchPredicate keeps the runs whose field has one of the given enum values.
type searchPredicate struct {
	Field      string           `json:"field"`
	Constraint searchConstraint `json:"constraint"`
}

type searchConstraint struct {
	EnumEquals []string `json:"enumEquals"`
}

type searchOrder struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

// searchInput is the SearchInput variable of the schedulable runs search. It
// sets no page size: the search ignores `first` and reports hasNextPage false
// regardless, so completeness is judged against the search's own total (see
// pendingQueue.summarize).
type searchInput struct {
	Predicates []searchPredicate `json:"predicates"`
	OrderBy    []searchOrder     `json:"orderBy"`
}

// GetGraphQLType names the variable's type in the document, which the client
// would otherwise derive from the Go type name.
func (searchInput) GetGraphQLType() string { return "SearchInput" }

// searchSuggestionsInput is the SearchSuggestionsInput variable of the
// suggestions query, which is read only for its filteredCount. An empty field
// list asks for no per-field suggestions.
type searchSuggestionsInput struct {
	Predicates []searchPredicate `json:"predicates"`
	Fields     []string          `json:"fields"`
}

// GetGraphQLType names the variable's type in the document.
func (searchSuggestionsInput) GetGraphQLType() string { return "SearchSuggestionsInput" }

// queueVariables asks for the READY runs, oldest first, and for how many there
// are. The same predicate goes to both, so the two are comparable.
func queueVariables() map[string]any {
	ready := []searchPredicate{{Field: "state", Constraint: searchConstraint{EnumEquals: []string{runStateReady}}}}

	return map[string]any{
		"input": searchInput{Predicates: ready, OrderBy: []searchOrder{{Field: "createdAt", Direction: "ASC"}}},
		"total": searchSuggestionsInput{Predicates: ready, Fields: []string{}},
	}
}

// pendingQueue is one pool's READY runs and their total. Both fields are
// nullable.
type pendingQueue struct {
	Runs *struct {
		Edges []struct {
			Node struct {
				Run struct {
					CreatedAt int64 `graphql:"createdAt"`
				} `graphql:"run"`
			} `graphql:"node"`
		} `graphql:"edges"`
		PageInfo struct {
			HasNextPage bool `graphql:"hasNextPage"`
		} `graphql:"pageInfo"`
	} `graphql:"searchSchedulableRuns(input:$input)"`
	Total *struct {
		FilteredCount int `graphql:"filteredCount"`
	} `graphql:"searchSchedulableRunsSuggestions(input:$total)"`
}

// answered reports whether the API returned both the runs and their total. A
// null without an error means it has no answer for the pool, which must not
// read as an empty queue.
func (q pendingQueue) answered() bool { return q.Runs != nil && q.Total != nil }

// summarize returns the creation time of the oldest run and whether the search
// returned only some of the runs. The time is nil when no run is waiting, and
// when the result is truncated: the API's schema does not promise an order, so
// an older run could be among those left out.
//
// The runs and the total are separate fields of one request, so a run queued
// or started between the two can make a complete result read as truncated, or
// a partial one as complete, for that scrape.
func (q pendingQueue) summarize() (oldest *int64, truncated bool) {
	if q.Runs.PageInfo.HasNextPage || len(q.Runs.Edges) < q.Total.FilteredCount {
		return nil, true
	}

	for _, edge := range q.Runs.Edges {
		if created := edge.Node.Run.CreatedAt; oldest == nil || created < *oldest {
			oldest = &created
		}
	}

	return oldest, false
}

// queueDescs are the descriptors one pool's queue reports.
type queueDescs struct {
	oldest, truncated *prometheus.Desc
}

func newQueueDescs(prefix, pool string, labels []string) queueDescs {
	return queueDescs{
		oldest: prometheus.NewDesc(
			prefix+"_oldest_pending_run_created_timestamp_seconds",
			"The Unix creation time of the oldest run ready to start and waiting for a worker in "+pool+"; absent when there is none or when "+prefix+"_pending_runs_truncated is 1",
			labels,
			nil),
		truncated: prometheus.NewDesc(
			prefix+"_pending_runs_truncated",
			"Whether the API returned only some of the runs ready to start in "+pool+" (1), so the oldest one is unknown, or all of them (0)",
			labels,
			nil),
	}
}

func (d queueDescs) describe(ch chan<- *prometheus.Desc) {
	ch <- d.oldest
	ch <- d.truncated
}

// metrics returns a pool's series, or none when the API had no answer for it.
func (d queueDescs) metrics(q pendingQueue, labelValues ...string) []prometheus.Metric {
	if !q.answered() {
		return nil
	}

	oldest, truncated := q.summarize()

	var flag float64
	if truncated {
		flag = 1
	}
	out := []prometheus.Metric{prometheus.MustNewConstMetric(d.truncated, prometheus.GaugeValue, flag, labelValues...)}

	if oldest != nil {
		out = append(out, prometheus.MustNewConstMetric(d.oldest, prometheus.GaugeValue, float64(*oldest), labelValues...))
	}

	return out
}

// queueFields are the fields queue and publicQueue select that an older
// backend's schema may lack.
var queueFields = []string{"searchSchedulableRuns", "searchSchedulableRunsSuggestions", "filteredCount"}

// queue collects the age of every private worker pool's queue. Its request
// runs a search and a count per pool, which is why it is off by default. The
// API refuses that search to keys created as machine users, for which the
// collector reads as unsupported.
type queue struct {
	descs queueDescs
}

// NewQueue returns the private worker pool queue collector.
func NewQueue() Collector {
	return &queue{descs: newQueueDescs(
		"spacelift_worker_pool", "a worker pool", []string{"worker_pool_id", "worker_pool_name"})}
}

func (c *queue) Name() string { return "queue" }

func (c *queue) Describe(ch chan<- *prometheus.Desc) { c.descs.describe(ch) }

// VersionGatedFields declares the search fields.
func (c *queue) VersionGatedFields() []string { return slices.Clone(queueFields) }

type queueQuery struct {
	WorkerPools []struct {
		ID   string `graphql:"id"`
		Name string `graphql:"name"`
		pendingQueue
	} `graphql:"workerPools"`
}

func (c *queue) Collect(ctx context.Context, api client.Client) ([]prometheus.Metric, error) {
	var query queueQuery
	if err := api.QueryNamed(ctx, &query, queueVariables(), "Queue"); err != nil {
		return nil, err
	}

	var metrics []prometheus.Metric
	for _, pool := range query.WorkerPools {
		metrics = append(metrics, c.descs.metrics(pool.pendingQueue, pool.ID, pool.Name)...)
	}

	return metrics, nil
}

// publicQueue is queue for the account's runs on the public worker pool. It is
// separate so that either can be enabled alone, and because the API answers
// its search for machine users too.
type publicQueue struct {
	descs queueDescs
}

// NewPublicQueue returns the public worker pool queue collector.
func NewPublicQueue() Collector {
	return &publicQueue{descs: newQueueDescs("spacelift_public_worker_pool", "the public worker pool for this account", nil)}
}

func (c *publicQueue) Name() string { return "publicqueue" }

func (c *publicQueue) Describe(ch chan<- *prometheus.Desc) { c.descs.describe(ch) }

// VersionGatedFields declares the same fields as queue does.
func (c *publicQueue) VersionGatedFields() []string { return slices.Clone(queueFields) }

type publicQueueQuery struct {
	PublicWorkerPool *pendingQueue `graphql:"publicWorkerPool"`
}

func (c *publicQueue) Collect(ctx context.Context, api client.Client) ([]prometheus.Metric, error) {
	var query publicQueueQuery
	if err := api.QueryNamed(ctx, &query, queueVariables(), "PublicQueue"); err != nil {
		return nil, err
	}

	if query.PublicWorkerPool == nil {
		return nil, nil
	}

	return c.descs.metrics(*query.PublicWorkerPool), nil
}
