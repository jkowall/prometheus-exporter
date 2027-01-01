# Spacelift Prometheus Exporter

This repository contains a Prometheus exporter for exporting metrics from your Spacelift account.

![Dashboard Example](dashboard-example.png)

## Quick Start

The Spacelift exporter is provided as a statically linked Go binary and a Docker container. You can
find the latest release [here](https://github.com/spacelift-io/prometheus-exporter/releases/latest).
The Docker container is available from our public container registry:
`public.ecr.aws/spacelift/promex`.

### Authentication

The exporter uses
[Spacelift API keys](https://docs.spacelift.io/integrations/api#spacelift-api-key-greater-than-token)
to authenticate, and also needs to know your Spacelift account API endpoint. Your API endpoint is in
the format `https://<account>.app.spacelift.io`, for example `https://my-account.app.spacelift.io`.

**NOTE:** on current Spacelift SaaS any API key works, provided it can read the root space (the
`usage` field requires it). Self-Hosted releases older than August 2026 restrict `publicWorkerPool`,
`usage` and `metrics` to non-machine keys; on such a release, run the exporter with an admin user's
key or with `--partial-scrapes`, which serves the private worker pool metrics and reports the
restricted collectors as unsupported (see below). The opt-in `stacks` and `queue` collectors do not
work with a key whose `isMachineUser` flag is set, on any release, SaaS included; keys created in
the UI never set it (see [Sizing `stacks`](#sizing-stacks)).

#### OIDC API keys with rotating secrets

If your API key is configured for OIDC (the key ID has the form `oidc::<issuer>::<key-id>`), the
"secret" is an OIDC JWT issued by your identity provider rather than a static string. Use
`--api-key-secret-file` (or `SPACELIFT_PROMEX_API_KEY_SECRET_FILE`) to point at the file that holds
the token. The file is re-read on every token refresh, so projected Kubernetes service-account
tokens that rotate on disk are picked up automatically without restarting the exporter.

### Running via the Binary

Download the exporter binary from our
[releases](https://github.com/spacelift-io/prometheus-exporter/releases/latest) page, make sure it's
added to your PATH, and then use the `spacelift-promex serve` command to run the exporter binary:

```shell
spacelift-promex serve --api-endpoint "https://<account>.app.spacelift.io" --api-key-id "<API Key ID>" --api-key-secret "<API Key Secret>"
```

### Running via Docker

Use the following command to run the exporter via Docker:

```shell
docker run -it --rm -p 9953:9953 -e "SPACELIFT_PROMEX_API_ENDPOINT=https://<account>.app.spacelift.io" \
  -e "SPACELIFT_PROMEX_API_KEY_ID=<API Key ID>" \
  -e "SPACELIFT_PROMEX_API_KEY_SECRET=<API Key Secret>" \
  public.ecr.aws/spacelift/promex
```

### Running in Kubernetes

You can use the following Deployment definition to run the exporter:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: spacelift-promex
  labels:
    app: spacelift-promex
spec:
  replicas: 1
  selector:
    matchLabels:
      app: spacelift-promex
  template:
    metadata:
      labels:
        app: spacelift-promex
    spec:
      containers:
        - name: spacelift-promex
          image: public.ecr.aws/spacelift/promex:latest
          ports:
            - name: metrics
              containerPort: 9953
          readinessProbe:
            httpGet:
              path: /health
              port: metrics
            periodSeconds: 5
          env:
            - name: "SPACELIFT_PROMEX_API_ENDPOINT"
              value: "" # Add your endpoint here
            - name: "SPACELIFT_PROMEX_API_KEY_ID"
              value: "" # Add your API key here
            - name: "SPACELIFT_PROMEX_API_KEY_SECRET"
              value: "" # Add your secret here
            - name: "SPACELIFT_PROMEX_LISTEN_ADDRESS"
              value: ":9953"
```

To use the example deployment, make sure you fill in the API endpoint, API Key ID and API Key
Secret, as explained in the comments. For a production deployment we would recommend making use of
Kubernetes secrets rather than embedding the API key values directly.

## Port Number

By default the exporter listens on port 9953. To change this use the `--listen-address` flag or the
`SPACELIFT_PROMEX_LISTEN_ADDRESS` environment variable:

```shell
spacelift-promex serve --listen-address ":9999" --api-endpoint "https://<account>.app.spacelift.io" --api-key-id "<API Key ID>" --api-key-secret "<API Key Secret>"
```

## Custom CA Certificate

If your Spacelift endpoint uses a certificate chain that is not trusted by system CAs, you can add
an extra trusted root certificate with `--ca-cert-path` or `SPACELIFT_PROMEX_CA_CERT_PATH`.
The exporter keeps system CAs and appends the certificate from the path you provide.

```shell
spacelift-promex serve --ca-cert-path "/certs/spacelift-ca.crt" --api-endpoint "https://<account>.app.spacelift.io" --api-key-id "<API Key ID>" --api-key-secret "<API Key Secret>"
```

## Help

To get information about all the available commands and options, use the `help` command:

```shell
$ spacelift-promex help
NAME:
   spacelift-promex - Exports metrics from your Spacelift account to Prometheus

USAGE:
   spacelift-promex [global options] command [command options] [arguments...]

VERSION:
   0.0.1

COMMANDS:
   serve    Starts the Prometheus exporter
   help, h  Shows a list of commands or help for one command

GLOBAL OPTIONS:
   --help, -h     show help (default: false)
   --version, -v  print the version (default: false)


COPYRIGHT:
   Copyright (c) 2022 spacelift-io
```

To get information about an individual command, use the `--help` flag:

```shell
$ spacelift-promex serve --help
NAME:
   spacelift-promex serve - Starts the Prometheus exporter

USAGE:
   spacelift-promex serve [command options] [arguments...]

OPTIONS:
   --api-endpoint value, -e value    Your spacelift API endpoint (e.g. https://myaccount.app.spacelift.io) [$SPACELIFT_PROMEX_API_ENDPOINT]
   --ca-cert-path value              Path to a PEM-encoded CA certificate to trust in addition to system certificates [$SPACELIFT_PROMEX_CA_CERT_PATH]
   --api-key-id value, -k value      Your spacelift API key ID [$SPACELIFT_PROMEX_API_KEY_ID]
   --api-key-secret value, -s value  Your spacelift API key secret. Mutually exclusive with --api-key-secret-file. [$SPACELIFT_PROMEX_API_KEY_SECRET]
   --api-key-secret-file value       Path to a file containing the spacelift API key secret. The file is re-read on every token refresh, so this is the right choice for rotating secrets such as Kubernetes projected service-account tokens used with OIDC API keys. Mutually exclusive with --api-key-secret. [$SPACELIFT_PROMEX_API_KEY_SECRET_FILE]
   --is-development, -d              Uses settings appropriate during local development (default: false) [$SPACELIFT_PROMEX_IS_DEVELOPMENT]
   --listen-address value, -l value  The address to listen on for HTTP requests (default: ":9953") [$SPACELIFT_PROMEX_LISTEN_ADDRESS]
   --scrape-timeout value, -t value  The maximum duration to wait for a response from the Spacelift API during scraping (default: 5s) [$SPACELIFT_PROMEX_SCRAPE_TIMEOUT]
   --partial-scrapes                 Serve the metrics of the collectors that succeeded when another collector fails, instead of failing the whole scrape. A scrape in which no collector succeeds still returns HTTP 500 (default: false) [$SPACELIFT_PROMEX_PARTIAL_SCRAPES]
   --[no-]collector.publicworkerpool Enable the publicworkerpool collector (default: true) [$SPACELIFT_PROMEX_COLLECTOR_PUBLICWORKERPOOL]
   --collector.publicworkerpool.cache-ttl duration  Serve the publicworkerpool collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_PUBLICWORKERPOOL_CACHE_TTL]
   --[no-]collector.workerpools      Enable the workerpools collector (default: true) [$SPACELIFT_PROMEX_COLLECTOR_WORKERPOOLS]
   --collector.workerpools.cache-ttl duration       Serve the workerpools collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_WORKERPOOLS_CACHE_TTL]
   --[no-]collector.usage            Enable the usage collector (default: true) [$SPACELIFT_PROMEX_COLLECTOR_USAGE]
   --collector.usage.cache-ttl duration             Serve the usage collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_USAGE_CACHE_TTL]
   --[no-]collector.aggregates       Enable the aggregates collector (default: true) [$SPACELIFT_PROMEX_COLLECTOR_AGGREGATES]
   --collector.aggregates.cache-ttl duration        Serve the aggregates collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_AGGREGATES_CACHE_TTL]
   --[no-]collector.workerstatus     Enable the workerstatus collector (default: false) [$SPACELIFT_PROMEX_COLLECTOR_WORKERSTATUS]
   --collector.workerstatus.cache-ttl duration      Serve the workerstatus collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_WORKERSTATUS_CACHE_TTL]
   --[no-]collector.accountmetrics   Enable the accountmetrics collector (default: false) [$SPACELIFT_PROMEX_COLLECTOR_ACCOUNTMETRICS]
   --collector.accountmetrics.cache-ttl duration    Serve the accountmetrics collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_ACCOUNTMETRICS_CACHE_TTL]
   --[no-]collector.queue            Enable the queue collector (default: false) [$SPACELIFT_PROMEX_COLLECTOR_QUEUE]
   --collector.queue.cache-ttl duration             Serve the queue collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_QUEUE_CACHE_TTL]
   --[no-]collector.publicqueue      Enable the publicqueue collector (default: false) [$SPACELIFT_PROMEX_COLLECTOR_PUBLICQUEUE]
   --collector.publicqueue.cache-ttl duration       Serve the publicqueue collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_PUBLICQUEUE_CACHE_TTL]
   --[no-]collector.stacks           Enable the stacks collector (default: false) [$SPACELIFT_PROMEX_COLLECTOR_STACKS]
   --collector.stacks.cache-ttl duration            Serve the stacks collector's last result for this long instead of querying the API on every scrape. A failure is retried after at most 30s, or this duration if shorter, and a request cut short by --scrape-timeout is not kept. 0 queries on every scrape (default: 0s) [$SPACELIFT_PROMEX_COLLECTOR_STACKS_CACHE_TTL]
```

## Version

To get version information, use the `--version` flag:

```shell
$ spacelift-promex --version
spacelift-promex version 0.0.1
```

## Scrape failures

Each scrape issues one GraphQL request per enabled collector, concurrently, within one
`--scrape-timeout` deadline. `publicworkerpool`, `workerpools`, `usage` and `aggregates` are on by
default; the [opt-in collectors](#opt-in-collectors) are off. Enable or disable a collector with
`--[no-]collector.<name>` or `SPACELIFT_PROMEX_COLLECTOR_<NAME>=true|false`; a disabled collector
issues no request and emits no series.

By default, an error from any collector fails the whole scrape: `/metrics` returns HTTP 500 and
Prometheus records the target as down, so existing `up == 0` alerts keep working. The response body
names the collector that failed.

With `--partial-scrapes` (or `SPACELIFT_PROMEX_PARTIAL_SCRAPES=true`), `/metrics` returns HTTP 200
with the metrics of the collectors that succeeded, and the scrape fails only when no collector
succeeds. Alert on the individual collectors instead of, or as well as, the target:

```promql
spacelift_scrape_collector_success == 0
```

`spacelift_scrape_collector_supported == 0` means the deployment, tier or API key cannot supply that
collector's data: the field is gated for API keys, or the backend's schema lacks a field the
collector declares as one older backends may not have. One missing declared field makes the whole
collector report `supported` 0, even when its other fields exist. Any other missing field, such as a
typo, is a failure (`success` 0). Either way the API's message naming the field is in the
strict-mode HTTP 500 body and the exporter log. An unsupported collector is not a failure, and in
partial mode it does not fail the scrape while any collector still succeeds.

## Scrape interval and API load

The exporter does not poll on its own: every request to `/metrics` issues one GraphQL request per
enabled collector, live. API load is therefore set by your scrape configuration:

```text
requests per day, per collector = 86,400 / scrape interval in seconds x number of scrapers
```

A scraper is anything that requests `/metrics`: each replica of an HA Prometheus pair, a second
monitoring agent, or a probe pointed at `/metrics`. One exporter scraped every 15 seconds by an HA
pair issues 11,520 requests a day per collector; scraped every second, 172,800.

What each collector serves:

| Collector          | Serves                                                                                        |
| ------------------ | --------------------------------------------------------------------------------------------- |
| `workerpools`      | Per-pool pending runs and worker counts                                                       |
| `publicworkerpool` | Pending runs, busy workers and parallelism on the public worker pool                          |
| `usage`            | Billing-period start, end and usage counters                                                  |
| `aggregates`       | Account-wide stack counts by state, resource drift, average stack size and run-duration stats |
| `workerstatus`     | Opt-in: per-pool worker counts by status, listing every worker again                          |
| `accountmetrics`   | Opt-in: largest stack, resources by vendor, drift detection coverage, expiring runs           |
| `queue`            | Opt-in: when the oldest run waiting for each private pool was created                         |
| `publicqueue`      | Opt-in: the same for the public worker pool                                                   |
| `stacks`           | Opt-in, experimental: each stack's state, lock and disabled flags, listing every stack        |

Worker pool and stack-state series change as runs are queued, start and finish. How stale each
collector can be depends on what you alert or scale on: scrape it as often as its most
time-sensitive consumer needs, and no more often.

Recommendations:

- **Scrape every 30 to 60 seconds** unless an alert or autoscaler needs fresher data.
- **If you autoscale workers from these metrics** (for example with KEDA's Prometheus scaler), note
  that the scaler reads Prometheus, not the exporter, on its own schedule. While scrapes succeed,
  the newest sample it reads can be up to one scrape interval old, so scraping faster lets it see
  newly queued runs sooner, at the cost of more API load: a tradeoff between sample freshness and
  load, not a free win. A KEDA `ScaledJob` reads every `pollingInterval`. A `ScaledObject` checks
  activation every `pollingInterval` but scales through the HPA, which polls every 15 seconds by
  default. With `useCachedMetrics`, those polls are answered from the value KEDA fetched at the last
  `pollingInterval`, so Prometheus is queried once per `pollingInterval`.
- **Decide what the scaler does when a scrape fails.** A failed scrape leaves the scaler's query
  with no series: by default any collector error fails the whole scrape with HTTP 500, and with
  `--partial-scrapes` only the failed collector's series drop out. KEDA's Prometheus scaler reads an
  empty result as 0 by default (`ignoreNullValues` defaults to `true`), so a failure that lasts can
  scale workers down while runs are still queued. Set `ignoreNullValues: "false"` to make an empty
  result a scaler error, and on a `ScaledObject` set `fallback` to hold a replica count while the
  scaler fails. A `ScaledJob` does not support `fallback`. Both depend on the query returning no
  series when the metric is missing: a default such as `or vector(0)` turns a failed scrape back
  into 0.
- **To scrape worker pools faster than the rest**, run a second exporter with only `workerpools`
  (and `publicworkerpool`, if you use the public pool) enabled and scrape that one fast, and disable
  them on the first one (`--no-collector.workerpools`, plus `--no-collector.publicworkerpool` if
  you moved it). Each series is then exported once, and each scrape of the fast job issues one
  request per collector enabled on it. Add a `job` matcher to scaler queries as well. A second scrape job against the same exporter does not
  help: every request to `/metrics` runs every enabled collector.
- **Point liveness and readiness probes at `/health`**, never at `/metrics`. `/health` answers
  without querying the Spacelift API.

## Available Metrics

The following metrics are provided by the exporter:

| Metric                                                     | Labels                               | Description                                                                                    |
| ---------------------------------------------------------- | ------------------------------------ | ---------------------------------------------------------------------------------------------- |
| `spacelift_public_worker_pool_runs_pending`                |                                      | The number of runs in your account currently queued and waiting for a public worker            |
| `spacelift_public_worker_pool_workers_busy`                |                                      | The number of currently busy workers in the public worker pool for this account                |
| `spacelift_public_worker_pool_parallelism`                 |                                      | The maximum number of simultaneously executing runs on the public worker pool for this account |
| `spacelift_worker_pool_runs_pending`                       | `worker_pool_id`, `worker_pool_name` | The number of runs currently queued and waiting for a worker from a particular pool            |
| `spacelift_worker_pool_workers_busy`                       | `worker_pool_id`, `worker_pool_name` | The number of currently busy workers in a worker pool                                          |
| `spacelift_worker_pool_workers`                            | `worker_pool_id`, `worker_pool_name` | The number of workers in a worker pool                                                         |
| `spacelift_worker_pool_workers_drained`                    | `worker_pool_id`, `worker_pool_name` | The number of workers in a worker pool that have been drained                                  |
| `spacelift_current_billing_period_start_timestamp_seconds` |                                      | The timestamp of the start of the current billing period                                       |
| `spacelift_current_billing_period_end_timestamp_seconds`   |                                      | The timestamp of the end of the current billing period                                         |
| `spacelift_current_billing_period_used_private_seconds`    |                                      | The amount of private worker usage in the current billing period                               |
| `spacelift_current_billing_period_used_public_seconds`     |                                      | The amount of public worker usage in the current billing period                                |
| `spacelift_current_billing_period_used_seats`              |                                      | The number of seats used in the current billing period                                         |
| `spacelift_current_stacks_count_by_state`                  | `state`                              | The number of stacks grouped by state                                                          |
| `spacelift_current_resources_count_by_drift`               | `state`                              | The number of resources by drift                                                               |
| `spacelift_current_avg_stack_size_by_resource_count`       |                                      | The average stack size by resource count                                                       |
| `spacelift_current_average_run_duration`                   |                                      | The average run duration, in nanoseconds                                                       |
| `spacelift_current_median_run_duration`                    |                                      | The median run duration, in nanoseconds                                                        |
| `spacelift_scrape_collector_success`                       | `collector`                          | Whether the collector succeeded on the last scrape (1) or failed (0)                           |
| `spacelift_scrape_collector_supported`                     | `collector`                          | Whether the collector's data is available on this deployment, tier and API key (1) or not (0) |
| `spacelift_scrape_collector_duration_seconds`              | `collector`                          | The duration in seconds of the collector's request to the Spacelift API on the last scrape     |
| `spacelift_scrape_collector_cache_age_seconds`             | `collector`                          | The age of the data a cached collector served on the last scrape; only for collectors with a cache TTL, and only when it served data |
| `spacelift_scrape_duration_seconds`                        |                                      | The duration in seconds of the request to the Spacelift API for metrics (the whole scrape; collectors query concurrently) |
| `spacelift_build_info`                                     |                                      | Contains build information about the exporter (version, commit, etc)                           |

## Opt-in collectors

These collectors are off by default, so adding one to the exporter changes neither the documents
nor the series of the default scrape. Each one adds requests to every scrape, as the table below
lists. Enable them one at a time and watch
`spacelift_scrape_collector_duration_seconds{collector="<name>"}` and the series count.

| Collector      | Flag                       | Cost per scrape                                                                                                        |
| -------------- | -------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `workerstatus` | `--collector.workerstatus` | A second `workerPools` request that lists every worker of every pool, as `workerpools` does; 4 series per private pool |
| `accountmetrics` | `--collector.accountmetrics` | One `metrics` request with four fields; 4 series plus one per vendor in use |
| `queue` | `--collector.queue` | Another `workerPools` request, with a search and a count of waiting runs per pool; up to 2 series per private pool |
| `publicqueue` | `--collector.publicqueue` | One `publicWorkerPool` request with the same search and count; up to 2 series |
| `stacks` | `--collector.stacks` | One `stacks` request that lists all stacks the API key can read; up to 5 series per stack (see [Sizing `stacks`](#sizing-stacks)) |

Run opt-in collectors with `--partial-scrapes`. Every collector shares one `--scrape-timeout`
deadline, and in the default strict mode one collector that fails or runs out of time fails the
whole scrape, taking the default metrics down with it. With partial scrapes it costs only its own
series, and `spacelift_scrape_collector_success{collector="<name>"}` says so. The exporter logs a
warning at startup when an opt-in collector is enabled without `--partial-scrapes`.

| Metric                                    | Collector      | Labels                                         | Description                                                                                               |
| ----------------------------------------- | -------------- | ---------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| `spacelift_worker_pool_workers_by_status` | `workerstatus` | `worker_pool_id`, `worker_pool_name`, `status` | Workers by status: `idle`, `busy`, `drained_idle` (drained and idle) or `drained_busy` (drained and busy) |
| `spacelift_current_max_stack_resources` | `accountmetrics` | | The number of resources in the stack that has the most |
| `spacelift_current_resources_count_by_vendor` | `accountmetrics` | `vendor` | Resources by the vendor of the stack that manages them, such as `Terraform` or `OpenTofu`. Ansible stacks are not counted |
| `spacelift_current_stacks_count_by_drift_detection` | `accountmetrics` | `drift_detection` | Stacks with drift detection `enabled` and `disabled` |
| `spacelift_current_runs_scheduled_for_termination` | `accountmetrics` | | Unfinished runs that Spacelift will soon terminate because of their age |
| `spacelift_worker_pool_oldest_pending_run_created_timestamp_seconds` | `queue` | `worker_pool_id`, `worker_pool_name` | Creation time of the oldest run that is ready to start and waiting for a worker. Absent when there is none or when `spacelift_worker_pool_pending_runs_truncated` is 1 |
| `spacelift_worker_pool_pending_runs_truncated` | `queue` | `worker_pool_id`, `worker_pool_name` | 1 when the API returned only some of those runs, so the oldest is unknown; 0 when it returned all of them |
| `spacelift_public_worker_pool_oldest_pending_run_created_timestamp_seconds` | `publicqueue` | | The same for the account's runs on the public worker pool |
| `spacelift_public_worker_pool_pending_runs_truncated` | `publicqueue` | | The same for the public worker pool |
| `spacelift_stack_info` | `stacks` | `stack_id`, `stack_name`, `space_id` | Always 1; the stack's name and space, to join to the other stack series of the same target on `stack_id` |
| `spacelift_stack_state` | `stacks` | `stack_id`, `state` | Always 1, with the stack's current state as the API reports it, such as `FINISHED` or `FAILED` |
| `spacelift_stack_state_set_timestamp_seconds` | `stacks` | `stack_id` | When the stack entered its current state; absent when the API reports no time for the current state |
| `spacelift_stack_disabled` | `stacks` | `stack_id` | Whether the stack is disabled (1) or not (0) |
| `spacelift_stack_locked` | `stacks` | `stack_id` | Whether the stack is locked (1) or not (0); the lock owner is not exported |

`spacelift_worker_pool_workers_by_status` breaks the default pool series down by status. Both
drained statuses carry the `drained_` prefix because `spacelift_worker_pool_workers_drained`
counts every drained worker, idle or busy. `drained_idle` plus `drained_busy` normally equals
`spacelift_worker_pool_workers_drained`, and the four statuses normally sum to
`spacelift_worker_pool_workers`. The two collectors send separate requests, so a worker that
registers or changes state between them can make these differ for a scrape. `busy` plus
`drained_busy` equals `spacelift_worker_pool_workers_busy` when the API's `busyWorkers` count
matches the workers' `busy` flags: that series comes from the pool's `busyWorkers` field and not
from the worker list.

The collector does not declare `Worker.busy` as version gated, so a backend whose schema lacks it
reports the collector as failed rather than unsupported.

```promql
# Pools with drained workers that are still finishing a run
spacelift_worker_pool_workers_by_status{status="drained_busy"} > 0
```

`accountmetrics` adds the other current counts of the `metrics` API to those `aggregates` exports.
Like `aggregates`, it counts only what the API key can read. Its data moves slowly, so it suits a
[cache TTL](#collector-cache-ttl) of several minutes. Every field it reads is declared as version
gated, so a Self-Hosted release whose schema lacks one reports the collector as unsupported.

```promql
# Share of stacks with drift detection enabled
spacelift_current_stacks_count_by_drift_detection{drift_detection="enabled"}
  / ignoring(drift_detection) sum without (drift_detection) (spacelift_current_stacks_count_by_drift_detection)
```

`queue` and `publicqueue` show how far behind a worker pool is, as a stand-in for queue wait time:

```promql
# Pools whose oldest waiting run was created more than 10 minutes ago, or whose queue is too long
# for the API to return in full
time() - spacelift_worker_pool_oldest_pending_run_created_timestamp_seconds > 600
  or spacelift_worker_pool_pending_runs_truncated == 1
```

- **The age starts when the run was created, not when it became ready.** It includes any time the
  run was blocked behind another run on the same stack, so it is an upper bound on the wait for a
  worker.
- **Only runs in the `READY` state count.** A confirmed run waiting for a worker to apply it does
  not, because its age includes the plan and the wait for confirmation. It can still count in
  `runs_pending`, so that series can be above 0 while the oldest-run series is absent.
- **A truncated queue has no oldest-run series.** Alert on both, as above: an alert on the age alone
  resolves when the queue grows past what the API returns.
- **`queue` does not work with a key whose `isMachineUser` flag is set** (see
  [Sizing `stacks`](#sizing-stacks) for which keys those are). The API refuses the search on private
  pools to them, and the collector reads as unsupported. `publicqueue` works with either kind of key.
- **The runs and their count are not read at the same instant.** A run that is queued or starts
  between the two can misreport `truncated` for one scrape.

### Sizing `stacks`

`stacks` is experimental: its metric names and labels may change in a later release.

`stacks` does not work with an API key whose `isMachineUser` flag is set. That flag is narrower
than the Spacelift documentation's use of "machine users" for organization API keys: keys created in
the UI or with the Terraform provider never set it, so they work. Only a key created through the
GraphQL `apiKeyCreate` mutation with `machine: true` sets it. The UI does not show the flag; a space
admin can read it with `apiKey(id: "<key ID>") { isMachineUser }`. The API refuses the root `stacks`
field to such keys on every release, SaaS included: current releases answer "not available for
machine sessions", and releases built before late April 2026 leave the field out of the key's
schema. Either way the collector reports `spacelift_scrape_collector_supported{collector="stacks"} 0`
rather than a failure and serves no stack series, which is why the collector alert below checks
`supported` as well as `success`.

The listing holds the stacks, not modules, in the spaces the key can read, plus any stacks in the
legacy space that Stack Access policies grant it.

Each request lists all stacks the API key can read, in one response that grows with the number of
stacks. Without a cache, the formula in [Scrape interval and API load](#scrape-interval-and-api-load)
counts full listings: a 15s interval behind an HA pair is 11,520 a day, and a 60s interval from one
scraper is 1,440.

Set `--collector.stacks.cache-ttl` (see [Collector cache TTL](#collector-cache-ttl)). While listings
succeed, the exporter then lists stacks at most once per TTL, however often and by however many
scrapers it is scraped: a 5m TTL is at most 288 listings a day. A failed listing is retried after 30
seconds, or the TTL if that is shorter, so a listing that keeps failing runs up to 2,880 times a day,
and one that times out is retried on every scrape (see below). Stack series can be up to one TTL old,
plus the time the listing took, so an alert on a stack's state fires that much later. Pick the
longest TTL that your alerting tolerates.

The cache bounds the request rate, not the request's latency. A scrape that refreshes the cache, and
every scrape that arrives while that refresh is in flight, waits for it, and the exporter answers
`/metrics` only when every enabled collector has returned or the `--scrape-timeout` deadline has
passed. A slow listing therefore still delays the default metrics once per TTL, in partial mode as
well as strict mode: partial scrapes contain a collector's failure, not its latency. A refresh cut
short by `--scrape-timeout` is not cached, so if the listing cannot finish within it, every scrape
retries it and the TTL saves nothing. Watch
`spacelift_scrape_collector_duration_seconds{collector="stacks"}` on the scrapes that refresh, and
keep `--scrape-timeout` above it and below the Prometheus job's `scrape_timeout`, which must not
exceed its `scrape_interval`. If Prometheus gives up first, it records the whole target as down.

On an account large enough that a listing takes several seconds, also run `stacks` in a separate
exporter instance with only that collector enabled and scrape it with its own job, so its latency
and failures cannot reach the default metrics:

```shell
# Plus the usual API endpoint and key flags.
spacelift-promex serve --scrape-timeout=25s \
  --collector.stacks --collector.stacks.cache-ttl=5m \
  --no-collector.publicworkerpool --no-collector.workerpools \
  --no-collector.usage --no-collector.aggregates
```

```yaml
scrape_configs:
  - job_name: spacelift-stacks
    scrape_interval: 60s
    scrape_timeout: 30s
    static_configs:
      - targets: ["spacelift-promex-stacks:9953"]
```

The exporter warns at startup that `stacks` runs without `--partial-scrapes`. With no other
collector on this instance there are no default metrics for partial scrapes to protect, and strict
mode logs an unsupported result at error level, where partial mode logs a refused key only at debug
level.

Each stack has one `spacelift_stack_info`, `spacelift_stack_state`, `spacelift_stack_disabled` and
`spacelift_stack_locked` series, plus `spacelift_stack_state_set_timestamp_seconds` when the API
reports a time: up to 50,000 series for 10,000 stacks. The state is a label, so each state change a
scrape observes ends one `spacelift_stack_state` series and starts a new one, and Prometheus keeps
the ended series in its in-memory head block for a few hours. A stack that changes state often
therefore counts once for every state it has been seen in recently. Only `spacelift_stack_info`
carries the stack's name and space, so renaming a stack or moving it to another space replaces that
one series. Join it on `stack_id` and the target's `job` and `instance` to name the stack. Matching
on `stack_id` alone fails the whole query, with a duplicate-series error, as soon as two targets
expose the same stack:

```promql
spacelift_stack_state{state="FAILED"}
  * on (job, instance, stack_id) group_left (stack_name, space_id) spacelift_stack_info
```

Stack series are absent while the collector is failing: with `--partial-scrapes` and another
collector that succeeds, its families are missing from the scrape; otherwise the whole target is
down. A cache does not hide this, because a failed refresh is served as a failure rather than as the
previous listing. An alert on a stack's state therefore resolves on every failed or timed-out
`stacks` request and fires again on the next good one. Hold it with `keep_firing_for` (Prometheus
2.42 or later), and alert on the collector separately: on `success` for a failure, on `supported`
for a key or release that cannot read stacks, and on `up` when the target is down:

```yaml
groups:
  - name: spacelift-stacks
    rules:
      - alert: SpaceliftStackFailed
        expr: |
          spacelift_stack_state{state="FAILED"}
            * on (job, instance, stack_id) group_left (stack_name, space_id) spacelift_stack_info
        keep_firing_for: 10m
      - alert: SpaceliftStacksCollectorFailing
        expr: |
          spacelift_scrape_collector_success{collector="stacks"} == 0
            or spacelift_scrape_collector_supported{collector="stacks"} == 0
            or up{job="spacelift-stacks"} == 0
        for: 5m
```

To check that the listing is complete, compare `count(spacelift_stack_state)` with
`sum(spacelift_current_stacks_count_by_state)` from the default `aggregates` collector. They will not
always match: the count leaves out stacks that are being deleted and stacks granted only through
Stack Access policies, which the listing includes. A gap larger than those explain points at an
incomplete listing.

## Collector cache TTL

`--collector.<name>.cache-ttl` (or `SPACELIFT_PROMEX_COLLECTOR_<NAME>_CACHE_TTL`) makes a collector
whose requests succeed query the API at most once per TTL, however often and by however many
scrapers the exporter is scraped. Scrapes in between are served the outcome of the last request,
timed from when that request returned, and scrapes that arrive while a request is in flight wait
for it instead of issuing one alongside it. The first scrape after the TTL has passed issues a new
request. The default of `0` queries on
every scrape, as the exporter always has. A negative TTL is rejected at startup, a TTL set for a
disabled collector is ignored with a warning, and the startup log shows the TTL next to each enabled
collector that has one. See [Scrape interval and API load](#scrape-interval-and-api-load) for how
the scrape configuration sets the request rate without a TTL.

The series of a cached collector can be up to one TTL old, so a TTL suits a collector whose data is
slow-moving and whose consumers tolerate staleness, such as `aggregates`. Leave it at `0` for a
collector that an alert or autoscaler reads for fresh values, such as `workerpools`.

A failed request is served for at most 30 seconds, or the TTL if that is shorter, and the next scrape
after that retries. A failed refresh replaces the data it could not refresh, so an outage shows up
instead of the previous result being served. A request cut short by the scrape's own
`--scrape-timeout` is not cached at all. An unsupported result is kept for the whole TTL. A served failure counts like any other: by default
it fails the whole scrape, and with `--partial-scrapes` it sets that collector's
`spacelift_scrape_collector_success` to `0`.

A cached collector reports what it served:

- `spacelift_scrape_collector_success` and `spacelift_scrape_collector_supported` describe the
  outcome served.
- `spacelift_scrape_collector_duration_seconds` reports how long the scrape waited for the
  collector, so it reads near zero for a scrape served from cache.
- `spacelift_scrape_collector_cache_age_seconds` reports how old the data served is, measured from
  when its request returned. It is only emitted for collectors with a TTL, and only when the
  collector served data rather than a failure. It stays below the TTL, so alert on
  `spacelift_scrape_collector_success` rather than on the age.

## Example Dashboard

If you're looking for inspiration, you can find an example Grafana dashboard
[here](examples/example-dashboard.json).
