# flashduty o11y (traces, services & infrastructure) — command card

Prereq: `SKILL.md` and `reference/o11y.md` read. Covers distributed tracing (spans, traces, flamegraphs, service map/dependencies), APM service catalog & RED metrics, and infrastructure inventory (hosts, containers, K8s workloads/objects).

Read verbs are free. Mutating verbs (`service-star`, `service-unstar`, `object-*-update`) change state — confirm before running.

<!-- GENERATED:o11y[trace,service,object,infra,semantics] START · 由 flashduty __dump-commands 同步 · 勿手改 fence 内 -->

### infra-type-list
List infrastructure object types
- `--include-summary` bool — When true, include account-wide abnormal summary per object type.
- `--object-types` stringSlice — Optional subset of object types to summarize (up to 32).
- `--sample-limit` int64 — Maximum abnormal samples per type (1 to 20, default 5).
- `--timezone` string — IANA timezone name (e.g. Asia/Shanghai).
- body-only (`--data`): end (any); start (any)
- response: `{items: [...], complete, end, start, summary, timezone, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: id (string); integrations (array<object>); name (object); complete (boolean); items (array<object>); truncated (boolean); warnings (array<object>); code (string); field (string); message (string)

### object-concept-query
Query object golden concept
- `--concept` string (required) — Golden metric concept name to render and evaluate.
- `--data-source` string — Data source name (required for non-service objects).
- `--object-type` string (required) — Object type identifier (e.g. host, k8s_pod, service).
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: single object (`data` unwrapped to the top level) — fields: complete (boolean); concept (string); display_name (object); end (string); format (string); metric (string); query (string); start (string); timezone (string); unit (string); value (number); warnings (array<object>)

### object-filter-value-list
List object filter candidate values
- `--field` string (required) — Filter field to enumerate: cluster, namespace, node, kind, or workload. · enum: cluster | namespace | node | kind | workload
- `--limit` int64 — Maximum candidate values (1 to 1000, default 100).
- `--object-type` string (required) — K8s object type: k8s_cluster, k8s_node, k8s_workload, or k8s_pod. · enum: k8s_cluster | k8s_node | k8s_workload | k8s_pod
- `--search` string — Optional case-insensitive substring filter.
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); filter (object); start (any)
- response: `{items: [...], complete, end, start, timezone, truncated, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: count (integer); kind (string); namespace (string); value (string); code (string); field (string); message (string)

### object-info
Get object details
- `--data-source` string — Data source name (required for non-service objects).
- `--object-type` string (required) — Object type identifier.
- `--skip-golden` bool — When true for service objects, skip RED golden queries.
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: single object (`data` unwrapped to the top level) — fields: attribute_defs (array<object>); callers_db_system (string); clusters (array<object>); complete (boolean); dashboard (object); end (string); golden (array<object>); has_members (boolean); metric_sources (array<object>); metrics (array<string>); no_dashboard_reason (string); object (object); object_type_name (object); overview_charts (array<object>); replication (array<object>); selector (string); signals (array<string>); start (string); timezone (string); warnings (array<object>)

### object-k8s-container-list
List Kubernetes containers
- `--data-source` string (required) — Data source name.
- `--object-type` string (required) — Kubernetes object type (e.g. k8s_pod, k8s_workload).
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: `{items: [...], complete, end, start, timezone, truncated, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: container (string); image (string); last_exit_code (integer); last_seen_at (string); last_terminated_reason (string); node (string); pod (string); ready (boolean); restarts (integer); state_reason (string); code (string); field (string); message (string)

### object-k8s-event-list
List Kubernetes events
- `--data-source` string (required) — Data source name.
- `--limit` int64 — Maximum events to return (1 to 500, default 100).
- `--object-type` string (required) — Kubernetes object type (k8s_cluster, k8s_node, k8s_workload, k8s_pod).
- `--timezone` string — IANA timezone name.
- `--warning-only` bool — When true, return only Warning events.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: `{items: [...], complete, end, start, timezone, truncated, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: count (integer); first_seen_at (string); message (string); object_kind (string); object_name (string); reason (string); source (string); timestamp (string); type (string); code (string); field (string); message (string)

### object-k8s-rollout-list
List Kubernetes rollouts
- `--data-source` string (required) — Data source name.
- `--object-type` string (required) — Kubernetes object type (e.g. k8s_pod, k8s_workload).
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: `{items: [...], complete, end, start, timezone, truncated, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: rollout (object); timestamp (string); type (string); code (string); field (string); message (string)

### object-list
List objects
- `--attention` bool — When true on the first page, compute attention summary.
- `--cursor` string — Pagination cursor from previous response (name sort only).
- `--limit` int64 — Page size (1 to 1000, default 100).
- `--object-type` string (required) — Object type identifier (e.g. host, k8s_pod, service).
- `--sort-by` string — Sort key (name, or a sortable golden metric / RED metric name).
- `--sort-order` string — Sort direction: asc or desc. · enum: asc | desc
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); filter (object); start (any)
- response: `{items: [...], attention, attribute_columns, complete, end, environments, golden_columns, namespaces, next_cursor, sort_excluded, sort_fields, start, supports_host, supports_online_status, timezone, total, truncated, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: errors (array<object>); items (array<object>); all (boolean); display_name (object); format (string); name (string); summary (boolean); value_labels (object); display_name (object); format (string); name (string); unit (string); attributes (object); console_path (string); data_source (string); environments (array<string>); golden (array<object>); health (object); host (object); identity (object); identity_kind (string); kind (string); last_seen_at (string); last_seen_precision (string); name (string); object_type (string); red (object); status (string); version (object); code (string); field (string); message (string)

### object-member-list
List cluster members
- `--data-source` string (required) — Data source name.
- `--object-type` string (required) — Kubernetes object type (e.g. k8s_pod, k8s_workload).
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: `{items: [...], collected, complete, end, listed, start, timezone, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: collected (boolean); id (string); labels (object); object (object); code (string); field (string); message (string)

### object-metrics
Inspect object metric series stats
- `--data-source` string — Data source name (for non-service objects).
- `--env` string — Environment filter (supported for service objects only).
- `--metric` string — Optional single metric name to inspect in detail.
- `--mode` string — Inspection mode: stats (default) or names. · enum: stats | names
- `--object-type` string (required) — Object type identifier.
- body-only (`--data`): identity (object) (required)
- response: single object (`data` unwrapped to the top level) — fields: complete (boolean); date (string); metric_sources (array<object>); metrics (array<object>); too_many (boolean); total_series (integer); truncated (boolean); warnings (array<object>)

### object-overview
Get object troubleshooting overview
- `--data-source` string (required) — Data source name.
- `--object-type` string (required) — Non-service object type (e.g. host, k8s_workload, mysql_instance).
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: single object (`data` unwrapped to the top level) — fields: alerts (object); callers (object); data_source (string); end (string); events (object); identity (object); object (object); object_type (string); rollouts (object); services (object); start (string); timezone (string); warnings (array<object>)

### object-process-list
List host processes
- `--data-source` string (required) — Data source name.
- `--direction` string — Snapshot paging direction relative to time: prev or next. · enum: prev | next
- `--limit` int64 — Maximum processes returned.
- `--object-type` string (required) — Object type (must be host).
- `--search` string — Case-insensitive substring match on process name or command line.
- `--sort-by` string — Sort column: cpu (default) or memory. · enum: cpu | memory
- `--timezone` string — IANA timezone name for parsing time.
- body-only (`--data`): identity (object) (required); time (any)
- response: `{items: [...], complete, exited, matchable, retention_hours, snapshot_at, top_n, total, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: cmdline (string); cpu (number); exited_at (string); name (string); pid (integer); ppid (integer); rss (integer); service (object); started_at (string); user (string); cmdline (string); cpu (number); exited_at (string); name (string); pid (integer); ppid (integer); rss (integer); service (object); started_at (string); user (string); code (string); field (string); message (string)

### object-process-series
Get process CPU and memory series
- `--data-source` string (required) — Data source name.
- `--object-type` string (required) — Object type (must be host).
- `--pid` int64 (required) — Process ID from /o11y/object/process/list.
- `--process-started-at` int64 (required) — Process start Unix timestamp in milliseconds from started_at in /o11y/object/process/list.
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: single object (`data` unwrapped to the top level) — fields: complete (boolean); end (string); points (array<object>); start (string); timezone (string); warnings (array<object>)

### object-service-list
List services on an object
- `--data-source` string (required) — Data source name.
- `--env` string — Optional environment filter (empty string matches unset).
- `--object-type` string (required) — Object type: host or k8s_workload. · enum: host | k8s_workload
- `--timezone` string — IANA timezone name.
- body-only (`--data`): end (any); identity (object) (required); start (any)
- response: `{items: [...], complete, end, matchable, start, timezone, total, truncated, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: environments (array<string>); identity_kind (string); red (object); service_name (string); service_namespace (string); spans (integer); version (object); code (string); field (string); message (string)

### semantics-equivalence-list
List semantic equivalence mappings
- `--concept` string — Optional filter by canonical concept name.
- `--data-source` string — Optional filter by data source name.
- response: `{items: [...], build_version, complete, data_sources, version, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: description (string); name (string); aggregation (string); aliases (array<object>); concept (string); data_source (string); filter (string); kind (string); name (string); type (string); unit (string); code (string); field (string); message (string)

### semantics-pack-list
List semantic content packs
- response: `{items: [...], build_version, complete, version, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: components (array<string>); data_source (string); expected_metrics (array<object>); golden (array<object>); identity (object); object_type (string); public (boolean); version (string); code (string); field (string); message (string)

### service-info
Get service overview
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--mode` string — Optional mode; omit or pass overview for the service overview page. · enum: overview
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace (required when mode is overview; empty string for none).
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: single object (`data` unwrapped to the top level) — fields: alerts (object); async_hints (object); downstream (object); end (string); env (string); health (object); operations (object); red (object); red_previous_day (object); service_name (string); service_namespace (string); start (string); timezone (string); top_errors (object); version (object); versions (object); warnings (array<object>)

### service-list
List services
- `--cursor` string — Pagination cursor (only supported when sort_by is name).
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--limit` int64 — Maximum rows to return (1–1000, default 100).
- `--search` string — Substring filter matched against service names.
- `--series` bool — Whether to include mini trend series (default true).
- `--service-namespace` string — Namespace filter; null or omit for all, empty string for unset.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--sort-by` string — Sort field: attention (default), name, request_rate, error_rate, or p95. · enum: attention | name | request_rate | error_rate | p95
- `--sort-order` string — Sort direction: asc or desc (not applicable to attention). · enum: asc | desc
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- body-only (`--data`): services (array<object>)
- response: `{items: [...], end, environments, namespaces, next_cursor, sort_by, sort_order, start, timezone, total, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: alerts (object); environments (array<string>); health (object); last_seen_at (string); red (object); series (object); service_name (string); service_namespace (string); version (object); code (string); field (string); message (string)

### service-map
Get service map
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--external-http-top-n` int64 — Keep top N external HTTP peers per caller and roll up the rest (0 disables rollup).
- `--hops` int64 — Call hops around service_name: 1 (default) or 2.
- `--node-kinds` stringSlice — Optional node kinds filter; allowed values: service, database, queue, external, ip. · enum: service | database | queue | external | ip
- `--service-name` string — Optional center service name for focused map view.
- `--service-namespace` string — Namespace filter; null or omit for all, empty string for unset.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: single object (`data` unwrapped to the top level) — fields: count_basis (string); downstream_truncated (boolean); edges (array<object>); end (string); env (string); environments (array<string>); external_http_top_n (integer); filtered_edges (integer); filtered_nodes (integer); hops (integer); namespaces (array<string>); node_kinds (array<string>); nodes (array<object>); priority_truncated (boolean); scope (string); service_name (string); service_namespace (string); start (string); timezone (string); total_nodes (integer); truncated (boolean); upstream_truncated (boolean); warnings (array<object>); weighted_coverage (number)

### service-pod-list
List service pods
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace (service.namespace); empty string for none.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], complete, host_metrics, hosts, hosts_truncated, node_metrics, pod_metrics, pod_series, spans_without_host, spans_without_pod, truncated, warnings}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: golden (array<object>); host_id (string); host_name (string); object (object); spans (integer); cluster (string); containers (array<string>); golden (array<object>); namespace (string); node (string); node_golden (array<object>); node_host (object); object (object); other_services (array<object>); pod (string); spans (integer); complete (boolean); metrics (array<object>); pods (integer); step (integer); warnings (array<object>); code (string); field (string); message (string)

### service-star
Star or unstar a service
- `--service-name` string (required) — Service name to star or unstar.
- `--service-namespace` string (required) — Service namespace (empty string for none).
- `--starred` bool (required) — True to star the service, false to unstar it.
- response: `{items: [...]}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: service_name (string); service_namespace (string)

### service-star-list
List starred services
- response: same shape as `service-star` above

### trace-info <trace-id>
Get trace waterfall
- `--limit` int64 — Maximum spans to return (default 10000, max 50000).
- `<trace-id>` (positional, required) string — 32-character hexadecimal trace ID.
- response: single object (`data` unwrapped to the top level) — fields: complete (boolean); end (string); error_summary_truncated (boolean); has_missing_parents (boolean); spans (array<object>); start (string); total_spans (integer); trace_id (string); truncated (boolean); warnings (array<object>)

### trace-logs <trace-id>
Get trace logs
- `--cursor` string — Pagination cursor.
- `--expand` bool — Widen the lookup window from ±5 minutes to ±1 hour around the trace.
- `--limit` int64 — Maximum log rows per page.
- `--span-time` int64 — Fallback span start time (Unix timestamp in milliseconds or RFC3339) when trace cannot be located.
- `--timezone` string — IANA timezone for parsing span_time.
- `<trace-id>` (positional, required) string — 32-character hexadecimal trace ID.
- response: `{items: [...], complete, count_basis, covered_from, end, next_cursor, slow, span_set, start, timezone, warnings, weighted_coverage, window}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: attributes (object); body (string); id (string); resource (object); service (string); service_namespace (string); service_version (string); severity_number (integer); severity_text (string); span_id (string); status (string); timestamp (string); trace_id (string); code (string); field (string); message (string)

### trace-service-breakdown
Get service latency breakdown
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--operation` string — Optional operation span name filter.
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace; null to auto-resolve, empty string for none.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], algorithm, avg_ms, capped, complete, count_basis, covered_from, end, operation, requests, sampled_from, sampled_to, service_name, service_namespace, slow, span_set, start, timezone, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: calls_per_request (number); ip (boolean); kind (string); ms_per_request (number); peer (string); peer_type (string); requests (integer); service (object); share (number); code (string); field (string); message (string)

### trace-service-change-list
List service deploy markers
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace; null to auto-resolve, empty string for none.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], complete, count_basis, covered_from, end, service_name, service_namespace, slow, span_set, start, timezone, truncated, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: deploy (object); env (string); timestamp (string); type (string); code (string); field (string); message (string)

### trace-service-compare
Compare service error or slow attributes
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--focus` string (required) — Comparison focus: errors or slow. · enum: errors | slow
- `--operation` string — Optional operation span name filter.
- `--percentile` int64 — Slow-request threshold percentile when focus is slow: 90, 95 (default), or 99.
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace; null to auto-resolve, empty string for none.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--threshold-ms` float64 — Explicit slow-request threshold in milliseconds (overrides percentile when >0).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], capped, complete, count_basis, covered_from, end, focus, focus_requests, operation, percentile, requests, sampled_from, sampled_to, service_name, service_namespace, slow, span_set, start, threshold_ms, timezone, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: attribute (string); focus_count (number); focus_share (number); message (string); rest_count (number); rest_share (number); same (array<string>); scope (string); value (string); code (string); field (string); message (string)

### trace-service-downstream-list
List service downstream dependencies
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace; null to auto-resolve, empty string for none.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], complete, count_basis, covered_from, end, service_name, service_namespace, slow, span_set, start, timezone, truncated, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: avg_ms (number); calls (number); error_rate (number); errors (number); estimated (boolean); evidence (string); ip (boolean); p50_ms (number); p90_ms (number); p95_ms (number); p99_ms (number); peer (string); peer_type (string); rate (number); resolution (string); sampled_from (string); sampled_to (string); services (array<object>); code (string); field (string); message (string)

### trace-service-red
Get service RED metrics
- `--distribution` bool — Include latency distribution histogram bins (only without split_by).
- `--distribution-only` bool — Return only latency distribution bins without time-series points.
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--operation` string — Optional span operation name filter.
- `--operation-kind` string — Optional operation kind: server or consumer. · enum: server | consumer
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace; null to auto-resolve, empty string for none.
- `--service-version` string — Version filter; null for all, empty string for unset.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--skip-points` bool — Omit per-version time-series points when split_by is service_version.
- `--split-by` string — Optional grouping dimension: name or service_version. · enum: name | service_version
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--step` int64 — Bucket step in whole-minute seconds (0 for automatic, max 86400).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: single object (`data` unwrapped to the top level) — fields: complete (boolean); count_basis (string); covered_from (string); distribution (array<object>); end (string); groups (array<object>); points (array<object>); service_name (string); service_namespace (string); slow (boolean); span_set (string); start (string); step (integer); timezone (string); truncated (boolean); warnings (array<object>); weighted_coverage (number)

### trace-service-upstream-list
List service upstream callers
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--env` string — Environment filter; null or omit for all, empty string for unset.
- `--service-name` string (required) — Service name (service.name).
- `--service-namespace` string — Service namespace; null to auto-resolve, empty string for none.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], aggregated, complete, count_basis, covered_from, end, sampled_from, sampled_to, samples, service_name, service_namespace, slow, span_set, start, timezone, truncated, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: env (string); samples (integer); service_name (string); service_namespace (string); share (number); topic (string); type (string); code (string); field (string); message (string)

### trace-span-aggregate
Aggregate spans
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--formula` string — Optional arithmetic formula combining named queries.
- `--limit` int64 — Maximum groups to return.
- `--points-only` bool — Return only time-series points when step is set and group_by is empty.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--sort-order` string — Sort direction: desc (default) or asc. · enum: desc | asc
- `--span-set` string — Span set filter: entry (default), root, or all. · enum: entry | root | all
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--step` int64 — Step in seconds (omit/null for summary only, 0 for automatic).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- body-only (`--data`): calculated (array<object>); group_by (array<object>); queries (array<object>) (required)
- response: single object (`data` unwrapped to the top level) — fields: complete (boolean); count_basis (string); covered_from (string); end (string); group_count (integer); groups (array<object>); other (object); slow (boolean); span_set (string); start (string); step (integer); timezone (string); total (object); unit (string); warnings (array<object>); weighted_coverage (number)

### trace-span-facet-key-list
List span facet keys
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--limit` int64 — Maximum keys to return (default 100).
- `--query` string — Optional span search query string.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--span-set` string — Span set filter: entry (default), root, or all. · enum: entry | root | all
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], approximate, complete, count_basis, covered_from, end, sample_rows, sampled, slow, span_set, start, timezone, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: count (integer); field (string); key (string); kind (string); type (string); code (string); field (string); message (string)

### trace-span-facet-range
Get numeric span facet range
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--field` string (required) — Numeric field name (e.g. duration or @http.response.status_code).
- `--query` string — Optional span search query string.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--span-set` string — Span set filter: entry (default), root, or all. · enum: entry | root | all
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: single object (`data` unwrapped to the top level) — fields: buckets (array<object>); complete (boolean); count_basis (string); covered_from (string); end (string); field (string); max (number); min (number); quantiles (object); sample_rows (integer); sampled (boolean); scale (string); slow (boolean); span_set (string); start (string); timezone (string); unit (string); warnings (array<object>); weighted_coverage (number)

### trace-span-facet-value-list
List span facet values
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--field` string (required) — Field name whose values to count.
- `--limit` int64 — Maximum values to return (default 10).
- `--query` string — Optional span search query string.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--span-set` string — Span set filter: entry (default), root, or all. · enum: entry | root | all
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], approximate, complete, count_basis, covered_from, end, sample_rows, sampled, slow, span_set, start, timezone, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: count (integer); value (string); code (string); field (string); message (string)

### trace-span-histogram
Get span count histogram
- `--breakdown` string — Optional breakdown dimension (e.g. status).
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--query` string — Optional span search query string.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--span-set` string — Span set filter: entry (default), root, or all. · enum: entry | root | all
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--step` int64 — Bucket step in seconds (0 for automatic).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- body-only (`--data`): calculated (array<object>)
- response: single object (`data` unwrapped to the top level) — fields: buckets (array<object>); complete (boolean); count_basis (string); covered_from (string); end (string); slow (boolean); span_set (string); start (string); statuses (array<string>); step (integer); timezone (string); total (integer); warnings (array<object>); weighted_coverage (number)

### trace-span-info
Get span details
- `--span-id` string (required) — 16-character hexadecimal span ID.
- `--trace-id` string (required) — 32-character hexadecimal trace ID.
- response: single object (`data` unwrapped to the top level) — fields: attributes (object); complete (boolean); duration_ns (integer); events (array<object>); kind (string); links (array<object>); name (string); parent_span_id (string); resource (object); scope_name (string); scope_version (string); service (string); service_namespace (string); service_version (string); span_id (string); status (string); status_message (string); timestamp (string); trace_id (string); trace_state (string); warnings (array<object>)

### trace-span-list
List spans
- `--cursor` string — Pagination cursor from previous response.
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--limit` int64 — Maximum spans per page.
- `--query` string — Optional span search query string.
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--sort-by` string — Sort field: time (default) or duration. · enum: time | duration
- `--sort-order` string — Sort direction: desc (default) or asc. · enum: desc | asc
- `--span-set` string — Span set filter: entry (default), root, or all. · enum: entry | root | all
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- body-only (`--data`): calculated (array<object>)
- response: `{items: [...], complete, count_basis, covered_from, end, next_cursor, slow, span_set, start, timezone, warnings, weighted_coverage}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: attributes (object); calculated (object); duration_ns (integer); kind (string); name (string); parent_span_id (string); resource (object); service (string); service_namespace (string); service_version (string); span_id (string); status (string); timestamp (string); trace_id (string); code (string); field (string); message (string)

### trace-usage-list
List trace ingestion usage
- `--end` int64 — Range end (Unix timestamp in milliseconds or relative expression such as now).
- `--group-by` string — Optional grouping dimension: credential, protocol, or service. · enum: credential | protocol | service
- `--since` string — Window start, written to start (Unix milliseconds): a duration before now (30m, 2h, 7d), 'now', RFC3339, a date, a datetime, or Unix seconds/ms (one-second precision). Without --until the window ends now. Setting a field --data or --start/--end also sets is an error.
- `--start` int64 — Range start (Unix timestamp in milliseconds or relative expression such as -1h).
- `--timezone` string — IANA timezone name used for calendar alignment (default UTC).
- `--until` string — Window end, written to end (Unix milliseconds); same forms as --since, plus '+2h' for the future.
- response: `{items: [...], end, service_limit, start, summary, timezone}` page wrapper — pipe `--json | jq '.items[]'` (NOT top-level `.[]`) — items fields: credential_id (string); credential_prefix (string); dropped (object); hour (string); protocol (string); received (object); rejected (object); rejected_total (object); retained (object); retained_total (object); rewrite_removed_bytes (integer); sampled (object); service_name (string); service_namespace (string); service_other (boolean); credential_id (string); credential_prefix (string); dropped (object); hour (string); protocol (string); received (object); rejected (object); rejected_total (object); retained (object); retained_total (object); rewrite_removed_bytes (integer); sampled (object); service_name (string); service_namespace (string); service_other (boolean)

<!-- GENERATED:o11y[trace,service,object,infra,semantics] END -->
