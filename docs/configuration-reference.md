# Configuration Reference

Complete reference for all Cordum configuration files, environment variables, and the config overlay system.

For a quick-start overview, see [configuration.md](configuration.md).

---

## Table of Contents

1. [Overview](#overview)
2. [system.yaml — System Configuration](#systemyaml--system-configuration)
3. [Config Overlay System](#config-overlay-system)
4. [pools.yaml — Worker Pool Routing](#poolsyaml--worker-pool-routing)
5. [timeouts.yaml — Timeout Configuration](#timeoutsyaml--timeout-configuration)
6. [safety.yaml — Safety Policy](#safetyyaml--safety-policy)
7. [output_scanners.yaml — Output Scanner Patterns](#output_scannersyaml--output-scanner-patterns)
8. [Environment Variables Master Table](#environment-variables-master-table)
9. [Cross-References](#cross-references)

---

## Overview

Cordum uses three configuration layers:

1. **YAML config files** — mounted into containers from `config/`
2. **Environment variables** — per-service settings, secrets, addresses
3. **Config overlay system** — runtime config stored in Redis, merged by scope hierarchy

### Config Files

| File | Purpose | Validated |
|------|---------|-----------|
| `config/pools.yaml` | Topic-to-pool routing, pool capability requirements | Yes (JSON Schema) |
| `config/timeouts.yaml` | Per-topic and per-workflow timeouts, reconciler settings | Yes (JSON Schema) |
| `config/safety.yaml` | Safety kernel input/output rules, MCP allow/deny lists | Yes (JSON Schema) |
| `config/output_scanners.yaml` | Output content scanner regex patterns (secret, PII, injection) | No |
| `config/system.yaml` | System-wide config (budgets, rate limits, models, SLOs) — stored via config service | No |
| `config/nats.dev-tls.conf` | NATS server config that Compose mounts as `/etc/nats/nats.conf` (JetStream `sync_interval`, TLS with client certificates). `config/nats.conf` is a no-TLS variant for local runs; `docker-compose.release.yml` uses `config/nats.release.conf` | N/A |

The control plane validates pools, timeouts, and safety files against embedded JSON schemas in `core/infra/config/schema/`. Invalid configs return errors; for timeouts, the system falls back to defaults.

### Config Loading Order

1. YAML files loaded from paths specified by env vars (or defaults)
2. On startup, `bootstrapConfig()` writes file-based pools/timeouts into the Redis config service
3. Runtime overlay from Redis config service takes precedence over files
4. Env vars override specific settings (e.g., `OUTPUT_POLICY_ENABLED` overrides safety.yaml)

---

## system.yaml — System Configuration

`config/system.yaml` is **not** mounted by default in Docker Compose. It is a payload for the config service — store it via `POST /api/v1/config` or let packs write fragments.

### safety

Controls system-wide safety defaults. These supplement the rule-based policy in `safety.yaml`.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `pii_detection_enabled` | bool | `true` | Enable PII detection in inputs |
| `pii_action` | string | `"block"` | Action on PII detection: `block`, `redact`, `warn` |
| `pii_types_to_detect` | string[] | `["email","phone"]` | PII categories to scan for |
| `injection_detection` | bool | `true` | Enable prompt injection detection |
| `injection_sensitivity` | string | `"high"` | Sensitivity level: `low`, `medium`, `high` |
| `content_filter_enabled` | bool | `true` | Enable content category filtering |
| `blocked_categories` | string[] | `["hate_speech","sexual_content"]` | Blocked content categories |
| `anomaly_detection` | bool | `false` | Enable anomaly detection |
| `allowed_topics` | string[] | `[]` | Allowlisted topics (empty = all allowed) |
| `denied_topics` | string[] | `[]` | Denylisted topics |

### budget

Cost control and attribution settings.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `daily_limit_usd` | float | `1000.0` | Daily spend limit in USD |
| `monthly_limit_usd` | float | `10000.0` | Monthly spend limit |
| `per_job_max_usd` | float | `5.0` | Maximum cost per single job |
| `per_workflow_max_usd` | float | `50.0` | Maximum cost per workflow run |
| `alert_at_percent` | int[] | `[50,75,90,100]` | Alert at these % of limit |
| `action_at_limit` | string | `"throttle"` | Action when limit hit: `throttle`, `deny`, `alert` |
| `cost_attribution_enabled` | bool | `true` | Enable per-tenant cost tracking |
| `cost_centers` | string[] | `[]` | Cost center tags for attribution |

### rate_limits

The `rate_limits` section of shipped `config/system.yaml` contains the concurrency and queue settings below, read by gateway admission helpers. It is separate from gateway HTTP request-rate limiting (`API_RATE_LIMIT_RPS` / `API_RATE_LIMIT_BURST`; [CLM-056, supported mechanism](contract/claims.yaml)).

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `concurrent_jobs` | int | `10000` | Active-job setting used with `queue_size` by gateway admission |
| `concurrent_workflows` | int | `5` | Gateway workflow-run concurrency setting |
| `queue_size` | int | `5000` | Additional capacity included in the gateway's active-job limit |

### retry

Default retry policy for jobs (overridable per-topic in `timeouts.yaml`).

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `max_retries` | int | `3` | Maximum retry attempts |
| `initial_backoff` | duration | `1s` | Initial backoff delay |
| `max_backoff` | duration | `30s` | Maximum backoff delay |
| `backoff_multiplier` | float | `2.0` | Exponential backoff multiplier |
| `retryable_errors` | string[] | `["network_error","timeout"]` | Error types that trigger retry |
| `non_retryable_errors` | string[] | `["bad_request"]` | Error types that skip retry |

### resources

Resource allocation defaults.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `default_priority` | string | `"interactive"` | Default job priority |
| `max_timeout_seconds` | int | `300` | Maximum allowed timeout |
| `default_timeout_seconds` | int | `60` | Default job timeout |
| `max_parallel_steps` | int | `10` | Max parallel workflow steps |
| `preemption_enabled` | bool | `true` | Allow job preemption |
| `preemption_grace_period` | int | `30` | Seconds before preemption |

### models

Allowed LLM model configuration.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `allowed_models` | string[] | `["gpt-4","llama-3","claude-3"]` | Permitted model identifiers |
| `default_model` | string | `"gpt-4"` | Default model for jobs |
| `fallback_models` | string[] | `["llama-3"]` | Models to try if primary unavailable |

### context

Context engine retrieval settings.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `allowed_memory_ids` | string[] | `["repo:*","kb:*"]` | Allowed memory ID patterns |
| `denied_memory_ids` | string[] | `[]` | Denied memory ID patterns |
| `max_context_tokens` | int | `4000` | Max tokens to retrieve |
| `max_retrieved_chunks` | int | `10` | Max chunks per retrieval |
| `cross_tenant_access` | bool | `false` | Allow cross-tenant context access |
| `allowed_connectors` | string[] | `["github","slack"]` | Permitted connector types |
| `redaction_policies` | object | `{}` | Config field defined but not yet consumed at runtime |

### slo

Service-level objective configuration.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `target_p95_latency_ms` | int | `1000` | Target p95 latency in milliseconds |
| `error_rate_budget` | float | `0.01` | Error rate budget (1%) |
| `timeout_seconds` | int | `60` | SLO evaluation window timeout |
| `critical` | bool | `false` | Mark as critical service |

### experiment (NOT YET IMPLEMENTED)

> Struct exists in code but no runtime code reads these fields.

```yaml
experiment:
  enabled: false
  name: ""
  buckets: []
```

### integrations (NOT YET IMPLEMENTED)

> Struct exists in code but no runtime code reads these fields.

```yaml
integrations:
  github:
    enabled: false
    connection_id: ""
    allowed_teams: []
    allowed_scopes: []
  gitlab:     # same structure
  slack:      # same structure
  jira:       # same structure
```

### observability (NOT YET IMPLEMENTED)

> No backing code or struct exists.

```yaml
observability:
  otel:
    enabled: false
    endpoint: ""
    protocol: "grpc"    # grpc | http
    headers: {}
    resource_attributes: {}
  grafana:
    base_url: ""
    dashboards:
      system_overview: ""
      workflow_performance: ""
```

### alerting (NOT YET IMPLEMENTED)

> No backing code or struct exists.

```yaml
alerting:
  pagerduty:
    enabled: false
    integration_key: ""
    severity: "critical"
  slack:
    enabled: false
    webhook_url: ""
    severity: "error"
```

---

## Config Overlay System

The config service stores configuration fragments in Redis, organized by scope hierarchy. Lower scopes override higher ones.

### Scope Hierarchy

```
system (global defaults)
  └── org (organization overrides)
       └── team (team overrides)
            └── workflow (workflow-specific)
                 └── step (step-specific)
```

### Redis Key Format

```
cfg:{scope}:{scope_id}
```

Examples:
- `cfg:system:default` — system-wide config (pools, timeouts, pack catalogs)
- `cfg:system:policy` — policy bundle fragments from packs
- `cfg:system:packs` — installed pack registry
- `cfg:system:pack_catalogs` — marketplace catalog definitions
- `cfg:org:acme-corp` — organization-level overrides
- `cfg:team:platform` — team-level overrides
- `cfg:workflow:my-workflow` — workflow-specific config

### Document Structure

Each config document in Redis is a JSON object:

```json
{
  "scope": "system",
  "scope_id": "default",
  "data": {
    "pools": { ... },
    "timeouts": { ... },
    "_poolsFileHash": "sha256...",
    "_timeoutsFileHash": "sha256..."
  },
  "revision": 3,
  "updated_at": "2026-01-15T10:30:00Z",
  "meta": {}
}
```

### bootstrapConfig() Behavior

On scheduler startup, `bootstrapConfig()` syncs file-based config into Redis:

1. Reads `cfg:system:default` from Redis
2. For pools and timeouts:
   - If the key **does not exist** in Redis, writes the file-based config (creates key)
   - If the key **exists**, compares SHA-256 hashes of the file content
   - If hashes **differ**, updates Redis with new file content (file wins)
   - If hashes **match**, no-op
3. This means dashboard/API changes to pools/timeouts persist until the file changes

### Config Reload

Config changes propagate to all replicas through two mechanisms:

1. **NATS notification (immediate)** — When `PUT /api/v1/config` writes to Redis, the API gateway publishes a lightweight notification to `sys.config.changed` (broadcast, empty queue group). All scheduler replicas subscribe and reload config from Redis immediately on receipt.

2. **Polling fallback (30s)** — Each scheduler replica polls Redis for config changes on a configurable interval. This catches any notifications missed due to transient NATS issues.

- **Env var**: `SCHEDULER_CONFIG_RELOAD_INTERVAL` (default `30s`)
- **NATS subject**: `sys.config.changed` — broadcast to all replicas
- On each reload (notification or poll), it reads `cfg:system:default` and compares hashes
- If pools changed: updates routing table live
- If timeouts changed: updates reconciler timeouts live

> **Note**: The NATS message is a notification only — it does not contain the config data itself. Replicas always reload from Redis to ensure consistency.

### Resetting Cached Config

To force a config reload from files:

```bash
# Delete the Redis config key (Compose stack: TLS-only Redis with a password)
docker compose exec redis redis-cli --tls --cacert /etc/cordum/tls/ca/ca.crt -a "$REDIS_PASSWORD" DEL cfg:system:default

# The next scheduler tick (or restart) will re-bootstrap from files
```

### Effective Config Resolution

The config service merges scopes top-down. For a given request context:

```
effective = merge(system, org, team, workflow, step)
```

Each scope's `data` map shallow-merges into the result. Keys in lower scopes override higher scopes.

### API Endpoints

- `GET /api/v1/config?scope={scope}&scope_id={id}` — read a config document
- `PUT /api/v1/config` — write/update a config document
- `GET /api/v1/config/effective?scope={scope}&scope_id={id}` — get merged effective config

### Fresh Install Behavior

On fresh installs, no `cfg:system:default` key exists in Redis. When the dashboard
requests `GET /api/v1/config` (which defaults to `scope=system&scope_id=default`),
the gateway returns `200 {}` — an empty JSON object. The dashboard renders its
built-in defaults (safety stance, rate limits, retention days, etc.) until an admin
saves settings via the Settings page or `POST /api/v1/config`.

No manual config seeding is required. Non-default scope queries (e.g.,
`?scope=org&scope_id=acme`) still return `404` if the config document does not exist.

---

## pools.yaml — Worker Pool Routing

Defines how job topics are routed to worker pools.

### Example

```yaml
topics:
  "job.default":         ["general"]
  "job.hello-pack.echo": ["hello-pack"]
  "job.code-review":     ["code-review", "general"]   # fallback order
  "job.compliance.*":    ["compliance"]

pools:
  general:
    requires: []
  hello-pack:
    requires: []
  code-review:
    requires: ["code.read", "code.write"]
  compliance:
    requires: ["compliance.review", "data.access"]
```

### Topics Section

Maps NATS subject patterns to ordered lists of pool names.

| Field | Type | Description |
|-------|------|-------------|
| `topics` | map[string]string[] | Topic pattern → ordered list of eligible pool names |

- Topics use exact match or NATS wildcard patterns
- The list ordering defines **fallback priority** — first pool with capacity wins
- Worker pool name must match the pool a worker heartbeats as

### Pools Section

Defines pool profiles and capability requirements.

| Field | Type | Description |
|-------|------|-------------|
| `pools` | map[string]PoolDef | Pool name → pool definition |
| `pools.*.requires` | string[] | Capabilities a worker must declare to join this pool |

### Routing Algorithm

1. Scheduler receives a job with topic (e.g., `job.code-review`)
2. Looks up topic in `topics` map → gets pool list `["code-review", "general"]`
3. For each pool in order:
   a. Checks if pool has workers with required capabilities (`requires` list)
   b. Checks if pool has capacity (workers available)
   c. First match wins — job dispatched to that pool
4. If no pool matches → job stays in pending state for reconciler

### Schema

Validated against `core/infra/config/schema/pools.schema.json`.

---

## timeouts.yaml — Timeout Configuration

Controls per-topic timeouts, per-workflow timeouts, and reconciler settings.

### Example

```yaml
reconciler:
  dispatch_timeout_seconds: 300    # 5 min for pending→dispatched
  running_timeout_seconds: 900     # 15 min default for running jobs
  scan_interval_seconds: 30        # check every 30s

topics:
  "job.compliance.review":
    timeout_seconds: 600           # 10 min timeout
    max_retries: 5
  "job.quick-check":
    timeout_seconds: 30
    max_retries: 1

workflows:
  "long-pipeline":
    child_timeout_seconds: 1800    # 30 min per step
    total_timeout_seconds: 7200    # 2 hr total
    max_retries: 2
```

### Reconciler Section

Controls how the scheduler detects and handles stalled jobs.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `dispatch_timeout_seconds` | int | `300` (5m) | Max time for pending → dispatched transition |
| `running_timeout_seconds` | int | `900` (15m) | Max time for dispatched → completed transition. Per-topic overrides available via `topics.<topic>.running_timeout_seconds`. |
| `scan_interval_seconds` | int | `30` | How often reconciler scans for stale jobs |

### Topics Section

Per-topic timeout overrides.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `topics.*.timeout_seconds` | int | (reconciler default) | Job execution timeout for this topic |
| `topics.*.max_retries` | int | `0` | Max retries for this topic |

### Workflows Section

Per-workflow timeout overrides.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `workflows.*.child_timeout_seconds` | int | (reconciler default) | Timeout per child step |
| `workflows.*.total_timeout_seconds` | int | (none) | Total workflow run timeout |
| `workflows.*.max_retries` | int | `0` | Max retries per step |

### Schema

Validated against `core/infra/config/schema/timeouts.schema.json`.

---

## safety.yaml — Safety Policy

Defines safety kernel input rules, output rules, and MCP (Model Context Protocol) configuration.

For full details on the safety kernel, see [safety-kernel.md](safety-kernel.md). For output policy, see [output-policy.md](output-policy.md).

### Example

```yaml
version: "1"
rules:
  - id: fraud-review
    match:
      capabilities: ["bank.transfer"]
      risk_tags: ["financial", "high_value"]
    decision: require_approval
    reason: "Financial transactions require human approval"

  - id: auto-allow-validators
    match:
      topics: ["job.validate.*"]   # topics take globs; capabilities match exact names only
    decision: allow
    reason: "Read-only validation is always safe"

output_policy:
  enabled: true            # runs the output_rules below; see Output Policy Section

output_rules:
  - id: secret_leak
    match:
      detectors: ["secret_leak"]
    decision: quarantine
    reason: "Potential secret in output"

  - id: pii
    match:
      detectors: ["pii"]
    decision: redact
    reason: "PII detected — redacting"

tenants:
  acme-corp:
    mcp:
      allow_servers: ["github", "slack"]   # a non-empty allow list denies every other server
  default: {}                              # empty lists: no MCP restriction
```

### Rules Section (Dispatch Rules)

| Field | Type | Description |
|-------|------|-------------|
| `rules[].id` | string | Unique rule identifier |
| `rules[].match.topics` | string[] | Topic globs (`path.Match` syntax, e.g. `job.validate.*`) |
| `rules[].match.capabilities` | string[] | Exact capability names (case-insensitive, no wildcards) |
| `rules[].match.risk_tags` | string[] | Matches when the job carries any of these risk tags |
| `rules[].match.labels` | map | Exact label key/value pairs; all must match |
| `rules[].match.label_threshold` | map | Label key to number. Matches when any listed label is a number above its threshold. A missing label is skipped. A value that does not parse as a number (`15,000`, `$15000`, `NaN`) makes a `deny`, `require_approval` or `throttle` rule match and an `allow` or `allow_with_constraints` rule not match |
| `rules[].decision` | string | `allow`, `deny`, `require_approval`, `throttle`, `allow_with_constraints` |
| `rules[].reason` | string | Human-readable reason |
| `rules[].constraints` | object | Returned with `allow_with_constraints` (see [safetykernel-constraints.md](operations/safetykernel-constraints.md)) |

Other `match` keys: `tenants`, `requires`, `pack_ids`, `actor_ids`, `actor_types`, `agent_risk_tiers`, `agent_data_classifications`, `label_allowlist`, `secrets_present`, `predicate`, `delegation`, `mcp`. All keys in one `match` must hold for the rule to match.

Rules are evaluated top-to-bottom and the first match wins, except that a matching `deny` rule without a `velocity` block outranks an earlier `require_approval` rule; an earlier `allow` still wins. A job that matches no rule gets `default_decision` (deny when unset). `throttle` has no per-rule duration: the scheduler requeues a throttled job after a fixed 5s delay. Use a `velocity` block (below) for rate-based rules.

### Velocity Rule Fragments

Velocity rules are regular `rules[]` entries stored as dedicated policy bundle
fragments at `cfg:system:policy -> bundles -> velocity/{id}`. They do **not**
change the safety-kernel evaluator; they only add managed rule fragments that
use the existing `velocity` block on `rules[]` entries.

Example fragment:

```yaml
version: "1"
rules:
  - id: login-burst
    match:
      topics: ["job.auth.login"]
      tenants: ["default"]
      risk_tags: ["auth"]
    velocity:
      max_requests: 3
      window_seconds: 60
      key: tenant
    decision: require_approval
    reason: "Repeated login attempts require review"
```

| Field | Type | Description |
|-------|------|-------------|
| `rules[].velocity.max_requests` | int | Requests allowed inside the sliding window before the rule fires |
| `rules[].velocity.window_seconds` | int | Sliding-window size in seconds (`1` to `86400`) |
| `rules[].velocity.key` | string | Bucket key expression (`tenant`, `topic`, `actor_id`, `actor_type`, `capability`, `pack_id`, or `labels.<key>`; compound keys use `:`) |

### Default Decision

The `default_decision` field at the top of `safety.yaml` selects the decision when no input rule matches a job. The shipped `config/safety.yaml` sets it to `deny` when loaded by the Safety Kernel ([CLM-014, supported configuration](contract/claims.yaml)). To allow specific topics in that policy, add `decision: allow` rules.

```yaml
# Shipped policy's decision for unmatched jobs
default_decision: deny
```

### Output Policy Section

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `output_policy.enabled` | bool | `false` | Set `true` to run `output_rules`. When it is `false` or omitted, the rules run only if `fail_mode` is unset too (legacy policies without an `output_policy` block), so `enabled: false` with any `fail_mode` turns output rules off. The scheduler checks output only when `OUTPUT_POLICY_ENABLED=true`. |
| `output_policy.fail_mode` | string | unset | `open` or `closed`. It does not change what happens when an output check fails; the scheduler handles that (see [Output Policy](output-policy.md#32-fail-mode)). Its only effect is on `enabled`, above. |

### Output Rules Section

| Field | Type | Description |
|-------|------|-------------|
| `output_rules[].id` | string | Unique rule identifier |
| `output_rules[].match.topics` | string[] | Topic patterns |
| `output_rules[].match.capabilities` | string[] | Capability patterns |
| `output_rules[].match.risk_tags` | string[] | Risk tag patterns |
| `output_rules[].match.content_patterns` | string[] | Regex patterns for content matching |
| `output_rules[].match.detectors` | string[] | Scanner detector names (`secret_leak`, `pii`, `injection`) |
| `output_rules[].match.max_output_bytes` | int | Maximum output size in bytes |
| `output_rules[].decision` | string | `allow`, `deny`, `quarantine`, `redact` |
| `output_rules[].reason` | string | Human-readable reason |

### Tenants Section

Per-tenant MCP access control. The Safety Kernel applies it after rule
evaluation and turns the decision into `deny` when the request's MCP server,
tool, resource or action is not allowed. Values are exact names
(case-insensitive, no wildcards). A deny entry always blocks; a non-empty
allow list blocks every value not in it.

| Field | Type | Description |
|-------|------|-------------|
| `tenants.*.mcp.allow_servers` / `deny_servers` | string[] | MCP server names |
| `tenants.*.mcp.allow_tools` / `deny_tools` | string[] | MCP tool names |
| `tenants.*.mcp.allow_resources` / `deny_resources` | string[] | MCP resource names |
| `tenants.*.mcp.allow_actions` / `deny_actions` | string[] | MCP action names |
| `tenants.*.allow_topics` / `deny_topics` | string[] | Legacy topic globs; used only when `rules` is empty |

### Schema

Validated against `core/infra/config/schema/safety_policy.schema.json`.

---

## output_scanners.yaml — Output Scanner Patterns

Defines regex-based content scanners for output policy enforcement. Loaded by the safety kernel when `OUTPUT_POLICY_ENABLED=true`.

### Example

```yaml
scanners:
  secret:
    patterns:
      - name: aws_access_key
        regex: "AKIA[0-9A-Z]{16}"
        severity: critical
        confidence: high
      - name: github_token
        regex: "gh[ps]_[A-Za-z0-9_]{36,}"
        severity: critical
        confidence: high
      - name: generic_api_key
        regex: "(?i)(api[_-]?key|apikey|secret[_-]?key)\\s*[:=]\\s*['\"]?[A-Za-z0-9/+=]{20,}"
        severity: high
        confidence: medium
  pii:
    patterns:
      - name: email_address
        regex: "[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\\.[a-zA-Z]{2,}"
        severity: medium
        confidence: high
      - name: ssn
        regex: "\\b\\d{3}-\\d{2}-\\d{4}\\b"
        severity: critical
        confidence: high
  injection:
    patterns:
      - name: prompt_injection
        regex: "(?i)(ignore previous|disregard|forget all|system prompt)"
        severity: high
        confidence: medium
```

### Scanner Definition

| Field | Type | Description |
|-------|------|-------------|
| `scanners` | map[string]Scanner | Scanner name → scanner definition |
| `scanners.*.patterns` | Pattern[] | List of regex patterns |
| `scanners.*.patterns[].name` | string | Pattern identifier |
| `scanners.*.patterns[].regex` | string | Go-compatible regex pattern |
| `scanners.*.patterns[].severity` | string | `critical`, `high`, `medium`, `low` |
| `scanners.*.patterns[].confidence` | string | `high`, `medium`, `low` |
| `scanners.*.patterns[].context_required` | bool | Whether surrounding context needed for match |

### Env Var

| Variable | Default | Description |
|----------|---------|-------------|
| `OUTPUT_SCANNERS_PATH` | `config/output_scanners.yaml` | Path to scanner definitions file |

---

## Environment Variables Master Table

### Global / Shared

<!-- docscheck: env endpoints -->
| Variable | Default | Required | Description |
|----------|---------|----------|-------------|
| `CORDUM_ENV` | — | No | Set to `production` or `prod` for strict security defaults |
| `CORDUM_PRODUCTION` | `false` | No | Alternative: set to `true` for production mode |
| `CORDUM_TLS_MIN_VERSION` | `1.2` (dev), `1.3` (prod) | No | Minimum TLS version: `1.2` or `1.3` |
| `CORDUM_LOG_FORMAT` | `text` | No | Log format: `json` or `text` |
| `CORDUM_GRPC_REFLECTION` | — | No | Set to `1` to enable gRPC reflection (dev only) |
| `NATS_URL` | `nats://localhost:4222` | Yes | NATS server URL |
| `REDIS_URL` | `redis://localhost:6379` | Yes | Redis URL (Compose: `rediss://:${REDIS_PASSWORD}@redis:6379` over TLS with `REDIS_TLS_*` — password required) |
| `NATS_USE_JETSTREAM` | `0` | No | Enable NATS JetStream: `0` or `1` |
| `POOL_CONFIG_PATH` | `config/pools.yaml` | No | Path to pools config |
| `TIMEOUT_CONFIG_PATH` | `config/timeouts.yaml` | No | Path to timeouts config. **Production mode**: if explicitly set and the file cannot be loaded or parsed, the scheduler exits with an error. In dev mode, falls back to built-in defaults with a warning. |
| `SAFETY_POLICY_PATH` | `config/safety.yaml` | No | Path to safety policy |
| `SAFETY_KERNEL_ADDR` | `localhost:50051` | No | Safety kernel gRPC address |
| `CONTEXT_ENGINE_ADDR` | `:50070` | No | Context engine gRPC address |
| `OUTPUT_POLICY_ENABLED` | `false` | No | Enable output policy scanning: `true`, `1` |
| `CORDUM_TENANT_ID` | — | No | Default tenant ID for SDK/MCP clients |
| `CORDUM_INSTANCE_ID` | `os.Hostname()` | No | Override pod name used in Prometheus `pod` label. Defaults to hostname; falls back to `"unknown"` |
| `CORDUM_HOOK_MAX_INPUT_BYTES` | `1048576` | No | Maximum stdin JSON payload size for `cordum-hook`; values above 8 MiB are ignored. |
| `CORDUM_AGENTD_HOOK_TIMEOUT` | `4.5s` | No | Total `cordum-hook` wall-clock budget for stdin read, local agentd decision, and response write. Values must stay strictly below Claude Code's 5s hook deadline; `>=5s` is rejected at startup. The default reserves `4s` for the agentd POST and `500ms` for response serialization/write; custom values shrink the agentd POST budget proportionally. |
| `CORDUM_AGENTD_GATEWAY_TIMEOUT` | `5s` | No | Per-call timeout for `cordum-agentd` Gateway lifecycle/evaluate/approval/evidence requests. |
| `CORDUM_AGENTD_URL` | `http://127.0.0.1:8765/v1/edge/hooks/claude` | No | Loopback-only local agentd decision endpoint used by `cordum-hook`; remote hosts are rejected. |
| `CORDUM_AGENTD_SOCKET` | `http://127.0.0.1:8765/v1/edge/hooks/claude` | No | `cordum-agentd` local bind URL. P0 accepts loopback HTTP only; Unix socket / named-pipe paths fail fast instead of silently disabling enforcement. |
| `CORDUM_AGENTD_FAIL_CLOSED` | `false` | No | When true, `cordum-hook` fails closed for every hook event except `FileChanged` if local agentd is unavailable, times out or returns an invalid response, and `cordum-agentd` fails closed instead of continuing degraded when the Gateway times out during its startup session or heartbeats keep failing. `enforce` mode denies `PreToolUse` in those cases without it. See [cordum-hook fail modes](edge/cordum-hook.md#fail-modes). |
| `CORDUM_AGENTD_STATE_DIR` | `~/.cordum/edge/sessions` | No | Root directory for small local agentd state files; never stores API keys, hook nonces, raw hook payloads, transcripts, or authorization headers. |
| `CORDUM_EDGE_POLICY_MODE` | `observe` | No | `cordum-agentd` session/evaluate policy mode: `observe`, `enforce`, or `enterprise-strict`. Enterprise-strict denies/fails closed when Cordum governance is unavailable. |
| `CORDUM_EDGE_MODE` | `observe` | No | Edge local hook mode: `observe`, `local-dev-enforce`, or `enterprise-strict`. |
| `CORDUM_EDGE_SESSION_ID` | — | No | Optional generated Claude settings/session correlation ID. Claude hook payload `session_id` remains the runtime source of truth. |
| `CORDUM_EDGE_EXECUTION_ID` | — | No | Optional Edge execution correlation ID forwarded from `cordum-hook` to local agentd. |
| `CORDUM_AGENTD_SAFE_ALLOW_CACHE` | `false` | No | Enables optional bounded in-memory cache for low-risk, cache-eligible Gateway `ALLOW` decisions only. Never caches approvals, high-risk/unknown actions, degraded decisions, raw payloads, tokens, or reviewer-updated input. |
| `CORDUM_AGENTD_SAFE_ALLOW_CACHE_TTL` | `5m` | No | Safe-allow cache TTL when the cache is enabled; bounded and validated by agentd. |
| `CORDUM_AGENTD_SAFE_ALLOW_CACHE_MAX_ENTRIES` | `128` | No | Safe-allow cache entry cap when the cache is enabled; invalid non-positive or very large values are rejected. |
| `CORDUM_AGENTD_INLINE_APPROVAL_WAIT` | `false` | No | Local/demo-only inline approval wait for Gateway `REQUIRE_APPROVAL`. Default behavior returns an approval ref/URL and asks the user to approve then retry. |
| `CORDUM_AGENTD_INLINE_APPROVAL_WAIT_TIMEOUT` | `30s` | No | Upper bound on the inline approval wait. For hook requests agentd ends the wait 1s before `cordum-hook`'s agentd budget (`4s` by default), so the wait lasts about 3s and the `30s` default never applies there. Approval allows the action and rejection denies it. An approval still pending when the wait ends, or a failed wait, gets the usual deny with `approval_ref` and retry guidance, and never consumes or caches an allow. |
| `CORDUM_EDGE_HEARTBEAT_TTL` | `30s` | No | Agentd Gateway heartbeat TTL for active Edge sessions. |
| `CORDUM_EDGE_HEARTBEAT_INTERVAL` | `TTL/2` | No | Agentd heartbeat interval; must be positive and no greater than half the TTL. |
| `CORDUM_EDGE_APPROVAL_WAIT_TIMEOUT` | — | No | Legacy/settings-generator placeholder for approval-wait UX. Agentd runtime inline wait uses `CORDUM_AGENTD_INLINE_APPROVAL_WAIT_TIMEOUT`. |
| `CORDUM_EDGE_PLATFORM` | — | No | Optional settings-generator platform marker for diagnostics and generated examples. |
| `CORDUM_EDGE_EXPORT_MAX_BYTES` | `10485760` (10 MiB) | No | Maximum serialized size of a `POST /api/v1/edge/sessions/{id}/export` response. Bundles larger than this return HTTP 413 with a hint to lower `max_events`. Clamped one-way: values below 1 KiB or above the 64 MiB ceiling fall back to the default. See [Edge evidence export](edge-export.md). |

Generated Claude settings and enterprise managed-settings templates must not contain long-lived `ANTHROPIC_API_KEY`, `CORDUM_API_KEY`, bearer tokens, raw prompts, or raw tool payloads. Enterprise deployments should use `cordum-agentd` memory/keychain/service bootstrap through Claude `apiKeyHelper` and MCP `headersHelper` placeholders. Claude tool actions are recorded as Edge sessions/executions/action events plus audit/artifact evidence; they are not Cordum Jobs unless linked to a real production workflow/job.

Edge observability reuses the existing Gateway metrics endpoint and audit/SIEM
pipeline. Metric labels are bounded (`layer`, `kind`, `decision`, `mode`,
`component`, stable `reason_code`, artifact/export result, hook event, cache
result, stream drop reason) and never include raw commands, prompts, paths,
signed URLs, IDs, or token values. See [edge-observability.md](edge-observability.md).

> **Prometheus pod label**: All Cordum metrics include a `pod` const label (`os.Hostname()` or `CORDUM_INSTANCE_ID`) so Prometheus can distinguish replicas in HA deployments. Use `sum by (pod) (cordum_scheduler_jobs_received_total)` for per-replica breakdown.

### Licensing

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_LICENSE_FILE` | — | Path to license JSON file. If not set, checks `~/.cordum/license.json` and `/etc/cordum/license.json` |
| `CORDUM_LICENSE_TOKEN` | — | License token (base64-encoded or raw JSON). Alternative to file-based licensing |
| `CORDUM_LICENSE_PUBLIC_KEY` | embedded | Base64-encoded Ed25519 public key for signature verification |
| `CORDUM_LICENSE_PUBLIC_KEY_PATH` | — | Path to public key file (alternative to inline) |

Without a valid license, entitlement resolution uses the Community defaults: 3 workers, 3 concurrent jobs, 500 RPS and 7-day audit retention. Loading or verification errors also select Community entitlements. These are configured limits, not a startup or deployment-wide enforcement guarantee ([CLM-025, supported](contract/claims.yaml)).

### Telemetry

> **Behavior change for upgrading operators**: Starting with this release, the
> **default** telemetry mode (`local_only`, i.e. `CORDUM_TELEMETRY_MODE` unset)
> now makes **up to two successful outbound HTTPS pings per install** to
> `telemetry.cordum.io` — a one-time install ping and a one-time first-use ping
> (see below). Each ping is delivered *at most once* on success, but a failed
> delivery is retried on a later collector start, so the actual number of
> outbound attempts may exceed two (and a permanently unreachable endpoint may
> result in fewer than two successfully delivered pings). Previously,
> `local_only` made **no** network calls at all. If you were relying on
> `local_only`'s old no-network behavior — including air-gapped or network-
> restricted self-hosted deployments — set `CORDUM_TELEMETRY_MODE=off` to
> restore fully local, zero-outbound-call telemetry. `local_only` no longer
> means "no remote calls"; it now means "no *ongoing* remote reporting."

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_TELEMETRY_MODE` | `local_only` | Telemetry mode: `off` (no collection, no pings — the only mode with zero outbound calls), `local_only` (collect to Redis; no ongoing reporting, but the two one-time pings below still fire), `anonymous` (collect and report aggregate stats every 24h, in addition to the two one-time pings) |
| `CORDUM_TELEMETRY_ENDPOINT` | `https://telemetry.cordum.io/v1/report` | HTTPS endpoint for anonymous telemetry reports and the one-time pings |

**One-time anonymous pings (opt-out).** Unless `CORDUM_TELEMETRY_MODE=off`, Cordum sends **at most one successful ping per event** over the lifetime of an install — an install ping and a first-use ping. A failed delivery releases its one-time marker and is retried on a later collector start, so total outbound attempts may exceed two while permanent delivery failures may yield fewer than two successful pings:

- **Install ping** — sent once on first collector startup. Contains: `install_id` (a SHA-256 digest that mixes in a random nonce), `event=install`, `schema_version`, Cordum `version`, `tier`, `mode`, `os`, `arch`. No usage counts, feature flags, or engagement data.
- **First-use ping** — sent once after the first job or workflow completes. Contains the install-ping fields plus `workers`, `jobs_24h`, `workflows_24h`, and `packs_installed`. No per-feature detail or engagement object.

Both pings fire in **both** `local_only` (default) and `anonymous` mode; only `off` suppresses them. Each succeeds at most once per install (idempotent across restarts and HA replicas); a failed send is retried until it succeeds or the install is switched to `off`. Switching to `off` before a ping has successfully fired cancels it.

Ongoing 24h aggregate reports (`event=periodic`) are sent **only** in `anonymous` mode.

Telemetry is independent from licensing. Telemetry payloads carry installation id, mode, version, tier and platform fields plus aggregated usage and feature signals; no payload field holds prompts, secrets, or job content. The data inventory (`docs/contract/data-inventory.yaml`, DI-C13 to DI-C15) still classes stored telemetry and exported reports as possibly holding personal data. Operators can opt out of everything (including the one-time pings) at any time via `CORDUM_TELEMETRY_MODE=off` or `POST /api/v1/telemetry/consent`.

### NATS TLS

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `NATS_TLS_CA` | — | CA certificate path for NATS TLS |
| `NATS_TLS_CERT` | — | Client certificate path |
| `NATS_TLS_KEY` | — | Client private key path |
| `NATS_TLS_INSECURE` | — | Skip TLS verification |
| `NATS_TLS_SERVER_NAME` | — | TLS server name override |

### NATS JetStream

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `NATS_JS_ACK_WAIT` | `10m` | JetStream ack wait duration |
| `NATS_JS_MAX_AGE` | `7d` | JetStream message max age |
| `NATS_JS_REPLICAS` | `1` | JetStream stream replication factor |

### Redis TLS

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `REDIS_TLS_CA` | — | CA certificate path for Redis TLS |
| `REDIS_TLS_CERT` | — | Client certificate path |
| `REDIS_TLS_KEY` | — | Client private key path |
| `REDIS_TLS_INSECURE` | — | Skip TLS verification |
| `REDIS_TLS_SERVER_NAME` | — | TLS server name override |
| `REDIS_CLUSTER_ADDRESSES` | — | Comma-separated cluster seeds (host:port) |

### Redis Data TTL

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `REDIS_DATA_TTL_SECONDS` | — | Data TTL in seconds (takes precedence) |
| `REDIS_DATA_TTL` | — | Data TTL as Go duration (e.g., `24h`) |

### Redis Connection Pool

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `REDIS_POOL_SIZE` | `20` | Max connections per Redis node. Each service replica opens up to this many connections. |
| `REDIS_MIN_IDLE_CONNS` | `5` | Minimum idle connections kept warm per Redis node. Reduces cold-start latency for bursty traffic. |

**Sizing guidance**: With N service replicas × P pool size × M Redis nodes, total connections ≈ N×P×M. For example, 3 scheduler replicas × 50 pool × 1 Redis = 150 connections. Redis default `maxclients` is 10000, so pool sizes up to 100 are safe for typical deployments. The scheduler benefits from higher pool sizes (recommend 50) due to concurrent job dispatch; other services can use the default 20.

Invalid values (non-numeric, zero, negative) are silently replaced with defaults and a warning is logged.

### Gateway

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `GATEWAY_GRPC_ADDR` | `:8080` | gRPC listen address (the dev `docker-compose.yml` host-maps this to `9080`; the release compose maps `8080:8080`) |
| `GATEWAY_HTTP_ADDR` | `:8081` | HTTP/REST listen address (TLS by default) |
| `GATEWAY_METRICS_ADDR` | `:9092` | Metrics listen address |
| `GATEWAY_METRICS_PUBLIC` | — | Set to `1` for non-loopback metrics in production |
| `GATEWAY_HTTP_TLS_CERT` | — | HTTP TLS certificate path |
| `GATEWAY_HTTP_TLS_KEY` | — | HTTP TLS private key path |
| `GRPC_TLS_CERT` | — | gRPC TLS certificate path |
| `GRPC_TLS_KEY` | — | gRPC TLS private key path |
| `GATEWAY_MAX_JOB_PAYLOAD_BYTES` | `2097152` (2 MiB) | Max job submission payload size in bytes |
| `GATEWAY_MAX_JSON_BODY_BYTES` | `2097152` (2 MiB) | Max JSON request body size in bytes |
| `TENANT_ID` | — | Single-tenant default ID |
| `ARTIFACT_MAX_BYTES` | — | Max artifact upload/download size |
| `WORKFLOW_FOREACH_MAX_ITEMS` | — | Max items in workflow for-each expansion |
| `POLICY_CHECK_FAIL_MODE` | `closed` | Gateway submit-time pre-check behavior when the Safety Kernel is unreachable. `closed` (default): reject the submit. `open`: accept it. The scheduler's dispatch-time mode is the config-service key `scheduler.input_fail_mode` ([safety-kernel.md](safety-kernel.md#10-input-policy-fail-mode)). |

### Gateway — MCP

Read by the gateway's built-in MCP server (`/mcp/*`). The standalone
`cordum-mcp` bridge has its own variables under [MCP Server](#mcp-server).

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_MCP_ENABLED` | `false` | Turns the gateway's MCP server on when the stored system config does not set `mcp.enabled`. A stored `mcp.enabled` always wins, so the variable is only a fallback. Accepts `1`, `true`, `yes` or `on` and `0`, `false`, `no` or `off`; any other value is ignored. A failed config read keeps MCP disabled and skips the variable. A stored `mcp.enabled` the gateway cannot read keeps MCP disabled, whatever the variable says. `docker-compose.dev.yml` defaults it to `true`, and `cordumctl up --dev` writes `true` to `.env` when no `CORDUM_MCP_ENABLED` is set, then stores `mcp.enabled=true` through the gateway when it reads `true`, after which the stored key wins |
| `CORDUM_MCP_TRANSPORT` | `http` | MCP transport used when the stored system config does not set `mcp.transport`; a stored `mcp.transport`, even an empty one, wins. A blank value is ignored. A failed config read keeps MCP disabled and skips the variable. No compose file sets it; `cordumctl up --dev` stores `mcp.transport=http` when the key is missing |
| `CORDUM_MCP_POLICY_GATE_ENABLED` | `false` | Turns the MCP policy gate on when the stored system config does not set `mcp.policy_gate_enabled`. A stored key always wins, and a stored value the gateway cannot read turns the gate on. Accepted values are those of `CORDUM_MCP_ENABLED`. A failed config read keeps MCP disabled and skips the variable. `docker-compose.dev.yml` defaults it to `true`, and `cordumctl up --dev` writes `true` to `.env` when it is unset and stores `mcp.policy_gate_enabled=true` when the key is missing, after which the stored key wins |
| `CORDUM_MCP_DESTRUCTIVE_TOOL_GLOBS` | `*delete*,*remove*,*archive*` | Comma-separated `path.Match` globs for tool names the MCP gate treats as destructive. A destructive call in a session that an earlier tool result tainted with a prompt injection is denied; the globs only scope that deny and never deny on their own. See [Session-taint destructive scope](edge/mcp-tool-policy.md#session-taint-destructive-scope) |
| `CORDUM_MCP_DESTRUCTIVE_MUTATION_ARG_KEYS` | `query,mutation,gql,graphql` | Comma-separated string arguments scanned for a GraphQL `mutation` document, so a passthrough tool that carries a destructive mutation counts as destructive |
| `CORDUM_MCP_DESTRUCTIVE_MUTATION_GLOBS` | `delete_*,archive_*,remove_*,delete,archive,remove` | Comma-separated globs for GraphQL mutation field names treated as destructive |
| `CORDUM_MCP_TAINT_FAILCLOSED_DESTRUCTIVE` | On in production (`CORDUM_ENV=production` or `prod`, or `CORDUM_PRODUCTION=true`), off elsewhere | Whether a destructive call fails closed when the session-taint lookup fails, since the session cannot be confirmed clean (reason `taint_lookup_unavailable_failclosed`). Failing closed denies the call (`service_unavailable`) unless `CORDUM_MCP_TAINT_FAILCLOSED_APPROVER` is `true`. An explicit `true` or `false` overrides the profile default; an unrecognized value logs a warning and keeps it |
| `CORDUM_MCP_TAINT_FAILCLOSED_APPROVER` | `false` | Set to `true` when a reviewer acts on approval holds: a call that fails closed under `CORDUM_MCP_TAINT_FAILCLOSED_DESTRUCTIVE` is then held for human approval instead of denied |
| `CORDUM_MCP_TAINT_BACKEND` | `redis` when the gateway has Redis | Session-taint store: `redis` (shared by gateway replicas) or `memory` (per process). An unknown value, or `redis` without Redis, selects `memory` |
| `CORDUM_MCP_TAINT_TTL` | `3600` | Seconds a session taint lasts in Redis. Keep it longer than an agent session: once the taint expires, a destructive call goes through. Invalid or non-positive values use the default |
| `CORDUM_MCP_DEDUPE_BACKEND` | `redis` when the gateway has Redis | Store behind the tools/call [retry dedupe](mcp-server.md#retry-dedupe): `redis` (shared by gateway replicas) or `memory` (per process). An unknown value, or `redis` without Redis, selects `memory` |
| `CORDUM_MCP_INBOUND_TRUSTED_KEY_<ID>` | — | ECDSA P-256 public key (base64 SPKI or PEM) that `POST /api/v1/mcp/verify-signature` trusts for key id `<ID>`; one variable per key. With no key, or a malformed one, the endpoint answers `503`. See [MCP outbound signing](mcp/outbound-signing.md) |

### Gateway — API Keys

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_API_KEY` | — | Single API key |
| `API_KEY` | — | Fallback if `CORDUM_API_KEY` not set |
| `CORDUM_API_KEYS` | — | Multiple keys: comma-separated or JSON array. An entry's role `admin`, `operator` or `viewer` is kept as written, and `secops` is an admin alias. Upgrading: an `operator` entry no longer gets admin, so set `role: admin` on any key that needs it |
| `CORDUM_API_KEYS_PATH` | — | Path to keys file (reloads on change) |
| `CORDUM_ALLOW_INSECURE_NO_AUTH` | — | Set to `1` for no-auth mode (dev only). In production the gateway refuses to start with it set. |
| `CORDUM_ALLOW_HEADER_PRINCIPAL` | — | Set to `true` to honour `X-Principal-Id` in production, for static keys without `principal_id` and for managed keys (always honoured outside production). A header principal is recorded for attribution only and never binds identity |

### Gateway — Rate Limiting

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `API_RATE_LIMIT_RPS` | License-derived | Gateway API limiter RPS setting; see the limiter behavior below |
| `API_RATE_LIMIT_BURST` | Twice the license-derived RPS | Gateway API limiter burst setting |
| `API_PUBLIC_RATE_LIMIT_RPS` | `20` | Public (unauthenticated) rate limit |
| `API_PUBLIC_RATE_LIMIT_BURST` | `40` | Public burst size |
| `REDIS_RATE_LIMIT` | `true` | Enable Redis-backed counters shared by gateway replicas using the same Redis. Counters use fixed one-second buckets (key format: `cordum:rl:{key}:{unix_second}`), compared with the configured burst. When `false`, the gateway uses per-process in-memory token buckets. While Redis is unreachable, the Redis-backed limiter denies requests (measured at the limiter only; see the [failure and partition behavior contract](contract/failure-behavior.md)). |

The HTTP limiter runs before authentication and uses the client IP for these requests. Redis-backed settings are capped by resolved entitlements; the in-memory limiter uses the RPS setting for token refill and the burst setting for capacity. See [CLM-056, supported limiter mechanism](contract/claims.yaml); this is not a per-tenant quota guarantee.

> **Horizontal scaling note**: With multiple gateway replicas, Redis-backed rate
> limiting (`REDIS_RATE_LIMIT=true`) is strongly recommended. Without it, each
> replica maintains its own in-memory token bucket, so the effective rate limit
> is multiplied by the number of replicas.

### Gateway — CORS

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_ALLOWED_ORIGINS` | — | Allowed CORS origins |
| `CORDUM_CORS_ALLOW_ORIGINS` | — | Alias for allowed origins |
| `CORS_ALLOW_ORIGINS` | — | Alias for allowed origins |

### Gateway — JWT Authentication

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_JWT_HMAC_SECRET` | — | HMAC secret for JWT signing |
| `CORDUM_JWT_PUBLIC_KEY` | — | RSA/EC public key (PEM) for JWT verification |
| `CORDUM_JWT_PUBLIC_KEY_PATH` | — | Path to public key file |
| `CORDUM_JWT_ISSUER` | — | Expected JWT issuer |
| `CORDUM_JWT_AUDIENCE` | — | Expected JWT audience |
| `CORDUM_JWT_DEFAULT_ROLE` | — | Default role for JWT tokens without role claim |
| `CORDUM_JWT_CLOCK_SKEW` | — | Allowed clock skew (e.g., `30s`) |
| `CORDUM_JWT_REQUIRED` | — | Set to `true` to require JWT for all requests |

### Gateway — OIDC Authentication

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_OIDC_ISSUER` | — | OIDC issuer URL |
| `CORDUM_OIDC_AUDIENCE` | — | Expected OIDC audience |
| `CORDUM_OIDC_CLAIM_TENANT` | — | JWT claim for tenant ID |
| `CORDUM_OIDC_CLAIM_ROLE` | — | JWT claim for user role |
| `CORDUM_OIDC_ALLOWED_ALGS` | — | Comma-separated allowed algorithms |
| `CORDUM_OIDC_JWKS_REFRESH_INTERVAL` | — | JWKS refresh interval (e.g., `1h`) |
| `CORDUM_OIDC_ISSUER_ALLOWLIST` | — | Comma-separated allowed issuers |
| `CORDUM_OIDC_ALLOW_PRIVATE` | — | Allow private/loopback issuer URLs |
| `CORDUM_OIDC_ALLOW_HTTP` | — | Allow HTTP (non-TLS) issuer URLs |

**HA note — JWKS coordination**: When running multiple gateway replicas, the OIDC provider
automatically coordinates JWKS fetches via Redis. The first replica to refresh fetches from
the IdP and writes the JWKS to `cordum:auth:jwks:<issuerHash>` (TTL 1h). Other replicas read
from this cache, reducing IdP load from N requests to 1 per refresh cycle. Each replica also
applies random jitter (0–30s initial, 0–15s per tick) to prevent thundering-herd requests.
If Redis is unavailable, replicas fall back to direct IdP fetches (same behavior as single-replica).

### Gateway — OIDC Authentication

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_OIDC_ENABLED` | `false` | Enable OIDC JWT validation for bearer tokens |
| `CORDUM_OIDC_ISSUER` | — | OpenID Connect issuer URL used for discovery |
| `CORDUM_OIDC_AUDIENCE` | — | Expected audience for bearer-token validation; browser callback validation uses `CORDUM_OIDC_CLIENT_ID` |
| `CORDUM_OIDC_CLAIM_TENANT` | `org_id` | Claim name used to resolve the Cordum tenant |
| `CORDUM_OIDC_CLAIM_ROLE` | `cordum_role` | Claim name used to resolve the Cordum role |
| `CORDUM_OIDC_CLIENT_ID` | — | Enable browser OIDC SSO with this client ID |
| `CORDUM_OIDC_CLIENT_SECRET` | — | Client secret used during the authorization-code exchange |
| `CORDUM_OIDC_REDIRECT_URI` | — | Absolute callback URL registered with the IdP (typically `https://<gateway>/api/v1/auth/sso/oidc/callback`) |
| `CORDUM_OIDC_SCOPES` | `openid,profile,email` | Comma-separated scopes requested during login |
| `CORDUM_OIDC_STATE_TTL` | `10m` | TTL for OIDC state / nonce tracking entries stored in Redis |
| `CORDUM_OIDC_ALLOWED_ALGS` | `RS256,RS384,RS512,ES256,ES384,ES512` | Restrict accepted signing algorithms |
| `CORDUM_OIDC_JWKS_REFRESH_INTERVAL` | `6h` | Background refresh interval for the issuer JWKS cache |
| `OIDC_JWKS_REFRESH_COOLDOWN` | `1m` | Minimum time between on-demand unknown-`kid` refresh attempts |
| `CORDUM_OIDC_ISSUER_ALLOWLIST` | — | Optional comma-separated allowlist of issuer hosts/domains |
| `CORDUM_OIDC_ALLOW_PRIVATE` | `false` in production | Allow private-network issuer hosts in production |
| `CORDUM_OIDC_ALLOW_HTTP` | `false` in production | Allow plain HTTP issuer / redirect URLs in production |
| `CORDUM_AUTH_REDIRECT_URL` | `<ui-origin>/login` | Post-auth redirect target used after OIDC or SAML completes |
| `CORDUM_AUTH_SESSION_TTL` | `24h` | Browser/session token TTL for password, OIDC, and SAML sign-ins |

**Helm / Compose note**: The Helm chart exposes these under `auth.oidc.*`.

### Gateway — SAML Authentication

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_SAML_ENABLED` | `false` | Enable the SAML service-provider endpoints on the gateway |
| `CORDUM_SAML_IDP_METADATA_URL` | — | Remote IdP metadata URL the gateway should fetch on startup |
| `CORDUM_SAML_IDP_METADATA` | — | Inline IdP metadata XML (use instead of the URL for air-gapped installs) |
| `CORDUM_SAML_BASE_URL` | `http://localhost:8081` | External gateway base URL used to publish metadata, ACS, and login endpoints. The compose stack needs `https://localhost:8081` (or its external HTTPS URL) |
| `CORDUM_SAML_CERT_PATH` | — | PEM certificate path for the service-provider signing / TLS cert |
| `CORDUM_SAML_KEY_PATH` | — | PEM private-key path paired with `CORDUM_SAML_CERT_PATH` |
| `CORDUM_SAML_ENTITY_ID` | metadata URL | Explicit SAML entity ID override for the service provider |
| `CORDUM_SAML_BINDING` | `redirect` | SP-initiated binding used for the login request (`redirect` or `post`) |
| `CORDUM_SAML_RESPONSE_BINDING` | `post` | Expected ACS response binding (`post` or `redirect`) |
| `CORDUM_SAML_ALLOW_IDP_INITIATED` | `false` | Allow IdP-initiated SSO responses with no stored RelayState |
| `CORDUM_SAML_STATE_TTL` | `10m` | TTL for SAML RelayState/request tracking entries stored in Redis |
| `CORDUM_AUTH_REDIRECT_URL` | `<ui-origin>/login` | Post-auth redirect target used after the ACS callback completes |
| `CORDUM_AUTH_SESSION_TTL` | `24h` | Browser/session token TTL for password, OIDC, and SAML sign-ins |

**Helm / Compose note**: The Helm chart exposes these under `auth.saml.*`, and `docker-compose.yml` includes the same gateway variables as commented examples for local development.

### Gateway — SCIM Provisioning

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_SCIM_BEARER_TOKEN` | — | Shared bearer token required by all SCIM 2.0 provisioning endpoints under `/api/v1/scim/v2/*` |

SCIM provisioning is additionally gated by the `SCIM` license entitlement. When the entitlement is disabled, discovery, user, and group routes return `403 tier_limit_exceeded` even if a bearer token is configured.

If `CORDUM_SCIM_BEARER_TOKEN` is unset, Cordum can generate and store a Redis-backed SCIM token through the admin settings API (`POST /api/v1/scim/settings/token`) and the dashboard page at `/settings/scim`. If the env var is set, that value is used unless an operator later creates a Redis-managed override.

SCIM response locations and the dashboard-published endpoint URL are derived from the external gateway base URL (`CORDUM_API_BASE_URL`, `CORDUM_API_BASE`, or `CORDUM_SAML_BASE_URL`).

**Helm note**: The Helm chart exposes these under `auth.scim.*`, including `auth.scim.existingSecret` for referencing an existing Kubernetes secret instead of placing the bearer token inline.

### Gateway — Advanced RBAC

Advanced RBAC provides role hierarchy with permission-based access control, gated by the `RBAC` license entitlement (Enterprise plan). When the entitlement is disabled, the gateway falls back to basic role string matching (admin/operator/viewer).

RBAC roles are stored in Redis (key prefix `rbac:role:`). Default roles (admin, operator, viewer) are bootstrapped on startup if not present.

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_RBAC_ROLE_DEFS` | — | JSON array of custom role definitions to seed on startup (optional) |

**Dashboard**: The roles management tab at `/settings/users` shows built-in and custom roles. Custom role creation/editing requires the RBAC entitlement.

**API**: Role management endpoints at `/api/v1/auth/roles` (see [API Reference](api-reference.md)).

### Gateway — User Authentication

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_USER_AUTH_ENABLED` | `false` | Enable user/password auth (Redis-backed) |
| `CORDUM_ADMIN_USERNAME` | `admin` | Default admin username |
| `CORDUM_ADMIN_PASSWORD` | — | Admin password (creates user on first startup) |
| `CORDUM_ADMIN_EMAIL` | — | Optional admin email |

### Gateway — Pack Marketplace

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_PACK_CATALOG_URL` | (built-in) | Official catalog URL |
| `CORDUM_PACK_CATALOG_ID` | (auto) | Catalog ID |
| `CORDUM_PACK_CATALOG_TITLE` | (auto) | Catalog display title |
| `CORDUM_PACK_CATALOG_DEFAULT_DISABLED` | — | Set to `1` to disable default catalog |
| `CORDUM_MARKETPLACE_ALLOW_HTTP` | — | Set to `1` for HTTP marketplace URLs |
| `CORDUM_MARKETPLACE_HTTP_TIMEOUT` | — | Fetch timeout (e.g., `15s`) |

### Scheduler

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `SCHEDULER_METRICS_ADDR` | `:9090` | Metrics listen address |
| `SCHEDULER_METRICS_PUBLIC` | — | Set to `1` for non-loopback metrics in production |
| `SCHEDULER_CONFIG_RELOAD_INTERVAL` | `30s` | Config overlay reload interval |
| `JOB_META_TTL` | — | Job metadata TTL (Go duration, e.g., `48h`) |
| `JOB_META_TTL_SECONDS` | — | Job metadata TTL in seconds (takes precedence) |
| `WORKER_SNAPSHOT_INTERVAL` | — | Worker state snapshot interval |
| `OUTPUT_POLICY_ENABLED` | `false` | Enable output policy: `true`, `1` |
| `POLICY_CHECK_FAIL_MODE` | `closed` | Does not select the scheduler's input fail mode. That mode is the config-service key `scheduler.input_fail_mode`: closed when unset, and `open` admits only topics listed in `scheduler.input_fail_open_scope`. Under the CAP-PRODUCTION profile, `open` here makes the scheduler refuse to start (exit 1): the scheduler sets its input fail-open flag from this variable, and the production startup check (`ValidateProductionStartup`) rejects that flag. A `scheduler.input_fail_mode` value overrides the flag only on config reloads, which start after that check, so it cannot avoid the refusal. See [safety-kernel.md](safety-kernel.md#10-input-policy-fail-mode) for the risk implications. |

### Gateway + Scheduler — Boundary Hardening

These flags control the canonical topic registry, schema enforcement, worker
identity, and readiness gating described in
[ADR 009](adr/009-control-plane-boundary-hardening.md). The authenticated
worker protocol is documented in [SDK handshake](sdk/handshake.md).

<!-- docscheck: env endpoints -->
| Variable | Default | Type | Service | Description |
|----------|---------|------|---------|-------------|
| `SCHEMA_ENFORCEMENT` | `warn` | string (`off`, `warn`, `enforce`) | gateway + scheduler | Controls how registered topic schemas are enforced. The gateway uses it at submit time for `POST /api/v1/jobs`; the scheduler uses the same mode before dispatch. `warn` logs violations and continues, `enforce` rejects/failed-jobs on schema mismatch, `off` skips schema validation. |
| `WORKER_ATTESTATION` | `off` | string (`off`, `warn`, `enforce`) | scheduler | Controls whether scheduler heartbeat processing requires a valid worker credential token. `warn` accepts the heartbeat but logs attestation failures; `enforce` rejects unattested heartbeats; `off` skips attestation checks. |
| `CORDUM_SDK_HANDSHAKE` | `off` in shipped manifests; explicit value required at boot | string (`off`, `warn`, `enforce`) | gateway + scheduler + workflow engine | Enables the authenticated CAP protobuf challenge/proof/session contract. In `warn`, tokenless heartbeat/capability advertisements are telemetry only and never refresh liveness, readiness, or dispatch state; invalid tokens are rejected. `enforce` requires bound authority on worker reports, capability/readiness updates, session ISSUE/RENEW, and every `JobRequest`; gateway, scheduler, and workflow publishers attach control-plane service credentials. Unknown or empty runtime values fail boot. |
| `CORDUM_HEARTBEAT_MODE` | `authority` | string (`authority`, `warn`, `telemetry`) | gateway + scheduler | Selects dispatch authority. `authority` uses legacy heartbeat TTL; `warn` enforces bound session state while comparing heartbeat and emitting disagreements; `telemetry` removes heartbeat from authority decisions. Must transition with `CORDUM_SDK_HANDSHAKE`. |
| `CORDUM_HANDSHAKE_SCHEDULER_ID` | — | string | scheduler | Scheduler proof identity. Required in handshake `warn`/`enforce`; workers pin the exact value. |
| `CORDUM_HANDSHAKE_SCHEDULER_KEY_ID` | — | string | scheduler | ID of the ECDSA P-256 scheduler proof key. Required in handshake `warn`/`enforce`. |
| `CORDUM_HANDSHAKE_PRIVATE_KEY_FILE` | — | path | scheduler | Private ECDSA P-256 scheduler proof key. Secret file; never log or distribute it. |
| `CORDUM_HANDSHAKE_PUBLIC_KEY_FILE` | — | path | scheduler | Matching public SPKI PEM. Scheduler verifies the pair at boot; distribute/pin this public key on workers. |
| `CORDUM_POLICY_SIGNING_KEY` / `CORDUM_POLICY_SIGNING_KEY_PATH` | — | secret or path | gateway + scheduler + workflow engine | Ed25519 key used for worker sessions and internal service tokens. Scheduler/gateway require it in active handshake mode; workflow engine requires it before `enforce`. Prefer secret/file injection in production. |
| `CORDUM_POLICY_SIGNING_KEY_ID` | `default` | string | gateway + scheduler + workflow engine | Ed25519 key ID. Must have a matching `CORDUM_POLICY_PUBLIC_KEY_<ID>` trust entry on every verifier. Helm active mode restricts IDs to letters, digits, and underscore so the environment name is exact. |
| `WORKER_READINESS_REQUIRED` | `false` | bool | scheduler | When `true`, scheduling only considers workers that have recently advertised matching `ready_topics` in their handshake. When `false`, workers without readiness data remain eligible for backward compatibility. |
| `WORKER_READINESS_TTL` | `60s` | duration | scheduler | Freshness window for handshake readiness state. After this TTL expires, the worker heartbeat may still be present, but readiness gating treats the worker as not ready until it handshakes again. Invalid or non-positive values fall back to `60s` with a warning log. |

Recommended rollout pairs:

<!-- docscheck: skip reason="rollout pair matrix of values, not an env variable table" -->
| Rollout phase | `CORDUM_SDK_HANDSHAKE` | `CORDUM_HEARTBEAT_MODE` |
|---|---|---|
| Compatibility/default | `off` | `authority` |
| Migration observation | `warn` | `warn` |
| Enforced target | `enforce` | `telemetry` |

The validation rule is class-based, not limited to those examples:
`off` requires `authority`; either active handshake mode (`warn` or `enforce`)
accepts either session-authority heartbeat mode (`warn` or `telemetry`). Thus
`enforce`+`warn` and `warn`+`telemetry` are valid when an operator needs their
respective disagreement/strictness trade-off.

Active handshake mode also requires `WORKER_ATTESTATION=off`; both mechanisms
consume `BusPacket.auth_token` with incompatible semantics, so scheduler boot
rejects a mixed configuration. The worker-session audience is fixed to
`cordum-scheduler` and is not configurable. A legacy capability handshake is
telemetry unless it is nested inside and signed by the authenticated proof
exchange; it cannot mint a session by itself.

Before selecting `enforce`, provision the Ed25519 signing/trust authority on
the gateway, scheduler, and workflow engine and upgrade every external job
producer to route through the authenticated gateway. The nine in-tree
JobRequest publishers are contract-tested to attach service authority. A
custom direct-NATS producer needs an explicitly provisioned Cordum
control-plane service identity; an ordinary CAP packet signature alone is not
that authority. Tokenless JobRequest traffic is rejected in enforce mode.

### Workflow Engine

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `WORKFLOW_ENGINE_HTTP_ADDR` | — | HTTP listen address |
| `WORKFLOW_ENGINE_SCAN_INTERVAL` | — | Run scan interval |
| `WORKFLOW_ENGINE_RUN_SCAN_LIMIT` | — | Max runs to scan per tick |
| `WORKFLOW_FOREACH_MAX_ITEMS` | — | Max items in for-each expansion |

### Safety Kernel

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `SAFETY_KERNEL_ADDR` | `localhost:50051` | gRPC listen address |
| `SAFETY_POLICY_PATH` | `config/safety.yaml` | Path to safety policy file |
| `SAFETY_POLICY_URL` | — | Load policy from URL instead of file |
| `SAFETY_POLICY_URL_ALLOWLIST` | — | Comma-separated allowed hostnames for URL loading |
| `SAFETY_POLICY_URL_ALLOW_PRIVATE` | — | Allow private/loopback policy URLs (not recommended) |
| `SAFETY_POLICY_MAX_BYTES` | — | Max policy file size |
| `SAFETY_KERNEL_TLS_CERT` | — | TLS server certificate |
| `SAFETY_KERNEL_TLS_KEY` | — | TLS server private key |
| `SAFETY_KERNEL_TLS_CA` | — | CA bundle the scheduler and gateway use to verify the Safety Kernel's TLS server certificate |
| `SAFETY_KERNEL_TLS_REQUIRED` | — | Require TLS for kernel connections |
| `SAFETY_KERNEL_INSECURE` | — | Skip TLS verification (dev only) |
| `SAFETY_DECISION_CACHE_TTL` | — | Decision cache TTL (e.g., `5s`, `250ms`) |
| `OUTPUT_SCANNERS_PATH` | `config/output_scanners.yaml` | Path to scanner patterns file |

### Safety Kernel — Policy Signature Verification

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `SAFETY_POLICY_PUBLIC_KEY` | — | Public key for signature verification (PEM) |
| `SAFETY_POLICY_SIGNATURE` | — | Inline signature |
| `SAFETY_POLICY_SIGNATURE_PATH` | — | Path to signature file |
| `SAFETY_POLICY_SIGNATURE_REQUIRED` | — | Require valid signature |

### Safety Kernel — Policy Reload / Overlays

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `SAFETY_POLICY_RELOAD_INTERVAL` | — | Policy file reload interval |
| `SAFETY_POLICY_CONFIG_SCOPE` | — | Config service scope for overlay |
| `SAFETY_POLICY_CONFIG_ID` | — | Config service scope ID |
| `SAFETY_POLICY_CONFIG_KEY` | — | Config service data key |
| `SAFETY_POLICY_CONFIG_DISABLE` | — | Disable config service overlay |

### Context Engine

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CONTEXT_ENGINE_ADDR` | `:50070` | gRPC listen address |
| `CONTEXT_ENGINE_TLS_CERT` | — | TLS server certificate |
| `CONTEXT_ENGINE_TLS_KEY` | — | TLS server private key |
| `CONTEXT_ENGINE_TLS_CA` | — | Client TLS CA (for connections to engine) |
| `CONTEXT_ENGINE_TLS_REQUIRED` | — | Require TLS connections |
| `CONTEXT_ENGINE_INSECURE` | — | Skip TLS verification |
| `CONTEXT_ENGINE_MAX_ENTRY_BYTES` | — | Max size per context entry |
| `CONTEXT_ENGINE_MAX_CHUNK_SCAN` | — | Max chunks to scan per retrieval |

### MCP Server

The standalone `cordum-mcp` bridge. Where a flag is named, the flag wins over
the variable.

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_GATEWAY_ADDR` | `http://localhost:8081` | Gateway the tools call (`--addr`). The compose stack serves `https://localhost:8081`, which also needs `CORDUM_MCP_ALLOW_PRIVATE_GATEWAY` |
| `CORDUM_API_KEY` | — | API key for gateway-backed MCP handlers |
| `CORDUM_TENANT_ID` | `default` | Tenant ID for MCP bridge/resource operations and signed calls. Outbound audit events record the value as set, with no fallback |
| `CORDUM_MCP_AGENT_ID` | — | Agent identity that scopes a stdio session (`--agent-id`). Resolved once at boot through `GET /api/v1/agents/<id>`; startup fails if it cannot be resolved. Unset, no scope filter applies. See [MCP scope filtering](mcp/scope-filtering.md#stdio-transport-cordum-mcp) |
| `CORDUM_MCP_GATEWAY_ALLOWLIST` | — | Comma-separated hosts or domains the gateway host must match (`--gateway-allowlist`); a domain also matches its subdomains. Unset, any host passes the allowlist check. See [Endpoint validation](mcp-server.md#endpoint-validation) |
| `CORDUM_MCP_ALLOW_PRIVATE_GATEWAY` | `false` | Allow a gateway on `localhost` or a private or loopback address (`--allow-private-gateway`). Accepts `1`/`true`/`yes`/`on` and `0`/`false`/`no`/`off`; any other value keeps the default |
| `MCP_TRANSPORT` | `stdio` | Transport mode: `stdio` (default) or `http` |
| `MCP_HTTP_ADDR` | `127.0.0.1:8090` | HTTP listen address (only used when `MCP_TRANSPORT=http`) |
| `CORDUM_MCP_HTTP_AUTH_TOKEN` | — | Bearer token every `/sse` and `/message` request must send (`--http-auth-token`). Required for a non-loopback `MCP_HTTP_ADDR` unless `--allow-unauthenticated-http` is passed |
| `CORDUM_TLS_CA` | — | PEM CA certificate(s) to trust for the gateway's TLS in addition to the system roots (`--cacert`), for example the compose stack's `./certs/ca/ca.crt`. Startup fails if the file cannot be read or holds no certificate |
| `CORDUM_MCP_OUTBOUND_SIGNING_KEY` | — | ECDSA P-256 private key (PEM, or base64 DER) that signs every gateway call. Unset along with `_PATH`, calls go unsigned and startup logs a warning; a malformed key fails startup. See [MCP outbound signing](mcp/outbound-signing.md) |
| `CORDUM_MCP_OUTBOUND_SIGNING_KEY_PATH` | — | File holding the signing key, read when `CORDUM_MCP_OUTBOUND_SIGNING_KEY` is unset |
| `CORDUM_MCP_OUTBOUND_SIGNING_KEY_ID` | `default` | Key ID sent in `X-Cordum-Key-Id`; verifiers look the public key up under it |
| `CORDUM_MCP_OUTBOUND_AGENT_ID` | `--agent-id` | Agent ID recorded on outbound audit events and sent in `X-Cordum-Agent-Id` on signed calls, where an empty value falls back to the tenant |
| `CORDUM_NATS_URL` | — | Sends `mcp.tool_outbound_invocation` audit events over NATS to the gateway's audit chain. Unset, or when NATS cannot be reached at startup, they are logged to stderr |

**HA note — HTTP transport**: Set `MCP_TRANSPORT=http` to enable HTTP mode, which exposes
`/sse` (SSE stream) and `/message` (POST JSON-RPC) endpoints. This allows running multiple
MCP server replicas behind a load balancer. The default `stdio` mode supports only a single
instance and is intended for local CLI integrations. HTTP mode calls the gateway with this
server's `CORDUM_API_KEY`, so it listens on loopback by default; to serve a load balancer,
set `MCP_HTTP_ADDR` (for example `:8090`) and `CORDUM_MCP_HTTP_AUTH_TOKEN`, or the process
refuses to start.

### Audit Export

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_AUDIT_EXPORT_TYPE` | — | Export type: `webhook`, `syslog`, `datadog`, `cloudwatch` |
| `CORDUM_AUDIT_EXPORT_WEBHOOK_URL` | — | Webhook endpoint URL |
| `CORDUM_AUDIT_EXPORT_WEBHOOK_SECRET` | — | Webhook HMAC signing secret |
| `CORDUM_AUDIT_EXPORT_SYSLOG_ADDR` | — | Syslog server address |
| `CORDUM_AUDIT_EXPORT_DD_API_KEY` | — | Datadog API key |
| `CORDUM_AUDIT_EXPORT_DD_SITE` | — | Datadog site (e.g., `datadoghq.com`) |
| `CORDUM_AUDIT_EXPORT_DD_TAGS` | — | Datadog tags (comma-separated) |
| `CORDUM_AUDIT_EXPORT_CW_LOG_GROUP` | — | CloudWatch log group |
| `CORDUM_AUDIT_EXPORT_CW_LOG_STREAM` | — | CloudWatch log stream |
| `AWS_REGION` | — | AWS region for CloudWatch |
| `AWS_ACCESS_KEY_ID` | — | AWS credentials |
| `AWS_SECRET_ACCESS_KEY` | — | AWS credentials |
| `AUDIT_TRANSPORT` | `buffer` | Audit transport: `buffer` (in-memory) or `nats` (NATS-backed, recommended for multi-replica) |
| `CORDUM_AUDIT_BUFFER_SIZE` | `1000` | In-memory audit buffer size (events) |
| `CORDUM_AUDIT_EXPORT_MAX_RETRIES` | `3` | Max retries before dropping a batch |

#### NATS-Backed Audit Pipeline

When `AUDIT_TRANSPORT=nats`, audit events are published to the NATS subject `sys.audit.export` instead of being buffered in per-process memory. A consumer subscribes with queue group `audit-exporters` so exactly one replica handles each event. This provides:

- **Crash resilience** — events survive process restarts when JetStream is enabled (at-least-once delivery)
- **Stateless replicas** — audit events are no longer tied to the process that generated them
- **Automatic fallback** — if NATS publish fails, events fall back to the local in-memory buffer

The consumer calls the configured SIEM exporter (`CORDUM_AUDIT_EXPORT_TYPE`) for each event. Failed exports trigger NATS redelivery (nak). Malformed messages are acked to prevent poison pill loops.

> **Note**: For production HA deployments, enable JetStream on the `sys` stream to get durable audit delivery. Without JetStream, audit events use core NATS (at-most-once).

### DLQ

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_DLQ_ENTRY_TTL_DAYS` | — | DLQ entry TTL in days |

### Worker SDK

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `NATS_URL` | `nats://localhost:4222` | NATS URL for worker connections |
| `WORKER_ID` | — | Explicit worker ID (auto-generated if not set) |

### CLI TLS

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_TLS_CA` | — | CA certificate path for CLI TLS verification |
| `CORDUM_TLS_INSECURE` | — | Set to `1` to skip TLS verification (dev/debug only) |

### Dashboard

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `CORDUM_API_UPSTREAM_SCHEME` | `http` | Set to `https` when gateway serves TLS |
| `CORDUM_DASHBOARD_EMBED_API_KEY` | — | Embed API key in dashboard (dev only) |

### Docker Compose Helpers

<!-- docscheck: env -->
| Variable | Default | Description |
|----------|---------|-------------|
| `COMPOSE_HTTP_TIMEOUT` | — | Docker Compose HTTP timeout |
| `DOCKER_CLIENT_TIMEOUT` | — | Docker client timeout |

---

## Cross-References

- [configuration.md](configuration.md) — Quick-start config overview
- [edge/cordum-hook.md](edge/cordum-hook.md) — Cordum Edge Claude command hook contract
- [edge-observability.md](edge-observability.md) — Cordum Edge metrics, logs, audit, and redaction contract
- [guides/tls-setup.md](guides/tls-setup.md) — TLS setup and troubleshooting
- [safety-kernel.md](safety-kernel.md) — Safety kernel architecture and evaluation
- [output-policy.md](output-policy.md) — Output scanning and quarantine system
- [DOCKER.md](DOCKER.md) — Docker Compose deployment and NATS JetStream durability
- [mcp-server.md](mcp-server.md) — MCP server configuration
- [api-reference.md](api-reference.md) — REST API documentation
- [adr/009-control-plane-boundary-hardening.md](adr/009-control-plane-boundary-hardening.md) — Topic Registry, Worker Credentials, schema enforcement design
- [AGENT_PROTOCOL.md](AGENT_PROTOCOL.md) — CAP v2.9.0 handshake, ready_topics, auth_token wire details
- [audit.md](audit.md) — Output Policy + Governance Timeline audit event types
- [delegation.md](auth/delegation.md) — A2A delegation tokens; rides on top of worker credentials
- [horizontal-scaling.md](horizontal-scaling.md) — Multi-replica deployment, Redis lock keys, NATS subject matrix
