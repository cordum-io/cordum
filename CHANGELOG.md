# Changelog

All notable changes to this project will be documented in this file.
Format follows [Keep a Changelog](https://keepachangelog.com/).

## [Unreleased]

### Added
- `core/execgrant` OpenTrustFile loads executor grant trust from one operator file and publishes reloads atomically; no service uses it yet, and it performs no key custody, revocation or epoch checks.
- `core/execgrant` Verify authenticates signed grants against the executor's context; no service calls it yet, and revocation, authority epochs, usage counts and operator ceilings are not checked.
- Typed `core/k8sapply` v1 proposal validation and canonical grant-action parameters; executes nothing and is not yet used by any service.

- Add a qualification pin manifest schema, writer, validator, and image-digest comparison library; no qualification was run.

- Decision-log index keys expire with `CORDUM_DECISION_LOG_TTL_SECONDS`, refreshed
  at each append, in the store and the cordumctl governance helper (task-f6a68292).

### Fixed
- Dashboard audit verification distinguishes authenticated integrity from hash-chain-only linkage, shows events before HMAC activation, and reports missing, mismatched or unavailable signatures without a verified badge. No configuration changes are required.

- Edge agentd: when identical concurrent hook calls share one inline approval, each call's decision event carries the approval_ref, not only the first call's (task-d75a7d59).

- Audit chain verification lists at most 1,000 `missing` gap entries per walk while keeping the `compromised` verdict, and stops when its request context is cancelled (task-f52688f1).

- API-key issuance, worker credential issuance/rotation, and generic config writes
  now require durable, attributed audit admission before mutation; an audit failure
  returns an error without applying the change. Generic config writes cannot replace
  audit history. Applied API-key, worker credential, and worker-session revocations
  still complete with their existing success statuses when evidence storage fails,
  but report `Cordum-Audit-Status: unavailable`. No configuration change is required.

- Edge approvals: a program named by a path is bound only when the hook hashed the file exactly as written (task-d640f7fc).

- Docs: distinguish replay admission from completion and bound processed-marker and lease guarantees; neither promises exactly-once external effects.

- Approval repair binds the full policy identity: an approved job sent back to
  approval by an overlay-only policy change waits for a new human decision
  instead of being requeued by the reconciler (task-48e270e0).

- A schema re-registered while a delete of the same id runs keeps its index entry, so `GET /api/v1/schemas` still lists it (task-b618a94a).

- Edge agentd: an in-flight evaluation and a cached safe allow are shared only between hook calls with the same `artifact.*` and `kube.*` labels (task-e7eb34a4).

- Edge agentd: when a hook call stops waiting for an evaluation it shares with identical calls, nothing more is written to its event buffer after it returns (task-e515dc32).

- Safety kernel: graceful shutdown now also stops the admin HTTP server, and
  `safetykernel.RunWithEntitlementsContext` runs the kernel until its context
  is cancelled, so gateway tests stop the in-process kernels they start
  (task-1e40998f).

- Edge sessions: an idempotent replay of `POST /api/v1/edge/sessions` reports `session.assurance_state` from the session's current facts, as get and list do, so a session that has ended or whose heartbeat has lapsed replays as `stale` (task-bb5151fe).

- Audit: the NATS audit consumer logs a SIEM export failure and counts it in
  `cordum_audit_events_dropped_total{reason="export_failed"}`. The bus acks the
  message, so a failed export is not retried (task-02211eed).

- Safety kernel: under enforce, a legacy raw policy signature sidecar whose value
  is empty or not 64 bytes is refused as malformed (`ErrBundleSignatureMalformed`),
  like the JSON format; it was refused with a generic error (task-b8b18528).

- Safety Kernel: output scanner loading applies deterministic name precedence,
  and policy snapshots identify the installed scanner definitions. Review
  `OUTPUT_SCANNERS_PATH` to keep one definition per normalized scanner name and
  identical configuration across replicas (task-e8c671bc).

- Case-insensitive keyword redaction preserves surrounding UTF-8 text and masks
  the full matched keyword.
- Audit: after HMAC activation, every later event requires a valid signature;
  missing signatures make verification `compromised`. Verification without the
  key reports `partial`, which approval action gates treat as `compromised`.
  Verification responses include `hmac_activated_seq`, `unauthenticated_events`
  and `integrity` (`authenticated` or `hash_chain_only`), with `hmac_missing` and
  `hmac_unverified` gap types. Existing chains activate at their first signed
  append after upgrading; earlier events are reported as unauthenticated history.
  Once `CORDUM_AUDIT_HMAC_KEY` is set, keep it configured on every audit writer:
  subsequent unsigned events are reported as compromised. Review writer Redis
  ACLs for `audit:chain-meta:hmac-activation`, outside the `audit:chain:*`
  namespace: an HMAC-keyed append fails closed if its writer cannot write this
  key. Dashboard rendering
  of the new fields follows in M1-R11B (M1-R11, task-a9b23672).
- Scheduler: the deadline sweep re-checks the job's live deadline immediately
  before marking it TIMEOUT, so an extension visible at that check is not
  timed out from a stale sweep result (task-e2133924).

- MCP: approval records from the registry approval gate
  (`GET /api/v1/mcp/approvals` and the dashboard approval card) now store and
  show tool-call arguments in redacted form, the same form the `mcp.tool.pre`
  event shows. `args_hash` still binds the exact original arguments. Records
  written before the upgrade are not rewritten. No configuration needs review
  (task-2cdf90ac).

- Safety Kernel: policy snapshots cover the effective merged rules, defaults,
  invariants, bundle precedence, output scanner configuration and tag derivers.
  Bundle comments and installation timestamp edits that preserve merge order
  no longer change the identity. On upgrade, every active snapshot changes once;
  file-only deployments gain a `|cfg:` suffix. Request pending Edge approvals
  bound to the old snapshot again. For pending job approvals, see the
  job-approval upgrade note under Breaking changes below. Keep
  `OUTPUT_SCANNERS_PATH` content identical across kernel replicas (task-e8c671bc).

- Scheduler (CAP-PRODUCTION profile): a bus message whose earlier delivery did
  not finish, because its handler asked for a retry or the scheduler stopped
  during the run, is processed again on redelivery instead of being
  acknowledged as a duplicate. Only a message whose processing ended is
  acknowledged as a duplicate. A delivery that arrives while another delivery
  of the same message is still running is retried later instead of running
  alongside it. A handler error that is not retried now ends the message with
  a recorded failed outcome and a warning log. Operators should review
  `NATS_JS_ACK_WAIT` (default 10 minutes): a run that stopped is picked up
  again only if JetStream redelivers it before the signed packet expires (at
  most 5 minutes), so set it below that but above the longest handler run,
  because a delivery still running when it ends can be taken over by the
  redelivery (task-0a94d0cb).

- Schemas: ids containing `{` or `}` are rejected with HTTP 400. Documents
  stored earlier under such ids remain in Redis until an operator removes
  them directly. The schema index is written outside the owner-checked step
  so ordinary ids work on Redis Cluster (task-a5e549d0).
- Policy configuration: numeric confidence values must be finite. Invalid
  configurations return a validation error.
- MCP: JSON-RPC errors no longer expose execution ids. Errors caused by
  Cordum's own stores carry a fixed message, such as `internal error`, and
  the detail is in the gateway log (#492, task-e489e0c5).
- Scheduler: the tenant concurrency cap (`max_concurrent_jobs`) and the
  license tier's concurrent-job limit now hold when jobs of one tenant are
  admitted at the same time, on one scheduler or several. The check and the
  claim on a slot are one atomic Redis operation, and a slot goes back when
  the dispatch fails. A job no longer counts against itself and holds no slot
  once refused, which had kept workflow steps and DLQ retries from starting at
  a cap of 1 (task-8bab7c41).

- Python SDK: normalize PATH-discovered generator paths in Git Bash (task-33ed4117)
  when `MSYS_NO_PATHCONV=1`, preserving local-venv selection and WSL behavior.

- Bus: on core NATS, `Subscribe` and `SubscribeWithContext` return after the server has
  registered the subscription, as `QueueRespond` does, and a failed flush fails the call
  (task-1d6b97fc).

- Edge agentd: when a call waits inline for an approval, agentd's own decision event records the decision the hook applied: ALLOW once the approval is consumed, or DENY with the hook's reason when the approval is rejected, cannot be consumed, or comes back with constraints the hook cannot apply. A wait that ends unresolved still records REQUIRE_APPROVAL (task-4136b2a5).

- Python SDK: `cordum_sdk._generated` is regenerated from the OpenAPI spec. It gains
  the `create_edge_calibration_report` and `get_edge_calibration_report` endpoints and
  `EdgeSession.assurance_state`. `make openapi-validate`, which the OpenAPI Validate
  check runs, now fails when the spec's operationId count differs from the number of
  generated Python endpoint modules (task-1ab9fb7e).

- SDKs: the Go and Python clients retry a POST only when its idempotency key is
  non-blank after trimming, as the TypeScript client does. Listing POST in the Python
  `RetryPolicy.retryable_methods` does not make a POST without a key retryable
  (task-123a7aa8).

- Gateway: the `sys.job.>` and `sys.audit.>` stream subscriptions act on a job result
  sent under a worker session (handshake `warn` or `enforce`, or the production profile)
  only when the job is recorded under the session's tenant and, when the job has a
  dispatch record, that record names the same worker and tenant. A job stored without a
  tenant matches no worker session. A result that fails the check is acknowledged, is not
  relayed to stream clients or applied to a workflow run, and is logged as
  `bus tap packet refused` with `reason=dispatch` (`tap=job_stream` on `sys.job.>`).
  Results under a control-plane service token, and token-less packets in `warn` mode, are
  outside this check (task-68c9eb16).

- Gateway: the `sys.job.>` and `sys.audit.>` stream subscriptions relay a job request,
  job progress or job cancel sent under a worker session (handshake `warn` or `enforce`,
  or the production profile) only when it belongs to the session's tenant: a request
  must name the session's tenant, and a progress or cancel must name a job recorded under
  that tenant. A request without a tenant, or a progress or cancel for a job stored
  without one, matches no worker session. A packet that fails the check is acknowledged,
  is not relayed to stream clients, and is logged as `bus tap packet refused` with
  `reason=tenant`. Packets under a control-plane service token, and token-less packets in
  `warn` mode, are outside this check. The scheduler's own handling of these packets is
  unchanged (task-b0d537bc).

- Gateway: in the production profile, the `sys.job.>` and `sys.audit.>` stream
  subscriptions act on a job result sent under a worker session only when the job has a
  dispatch record that names the same worker and tenant. A result that fails the check is
  acknowledged, is not relayed to stream clients or applied to a workflow run, and is
  logged as `bus tap packet refused` with `reason=dispatch`. Other profiles are unchanged
  (task-9995f003).

- Approvals: an approve that fails after a policy-drift refresh, on a workflow-run lookup error
  or a failed resolution write, leaves the stored safety decision unchanged, so the same approve
  can be retried once the store recovers instead of answering 409 "job not awaiting approval"
  (task-39fdea50).

- MCP: the gateway's HTTP MCP endpoint now serves nine read tools instead of answering
  501 `read_only_unsupported`: listing jobs, runs, workflows, topics, agents and pending
  approvals, reading a run and its timeline, and verifying the audit chain. Each read runs through
  the route's own handler with the caller's tenant, so another tenant's objects are not
  returned. The stdio server's runs reads now use the `/api/v1/workflow-runs` routes, and
  both transports accept a list answered as a bare JSON array. `cordum_list_packs`,
  `cordum_list_workers` and `cordum_audit_query` are documented as unavailable over HTTP
  MCP (task-7c148803).

- cordumctl: the `CORDUM_ADMIN_PASSWORD` that `cordumctl up --dev` generates meets the gateway's password policy, so the admin user is seeded, and a `.env` definition that Compose reads as empty, such as `CORDUM_API_KEY="" # note` or `export CORDUM_API_KEY=`, is filled in place (task-d23dda77).

- cordumctl: concurrent `cordumctl up --dev` runs in one directory keep the `.env` credentials and `cordum.yaml` the first run wrote. A run that finds another in progress stops and asks you to retry, `.env` is replaced as a whole, and an existing `cordum.yaml` is never overwritten (task-bbb80101).

- Gateway: a job submit, over HTTP or gRPC, now stores its policy audit entry
  before the job is dispatched. While that entry cannot be stored, the submit
  fails with 503 (gRPC `Unavailable`), the job is set FAILED, and it is not
  dispatched (task-371805f0).

- Approvals: store the audit entry before applying an approval; if it cannot be
  stored, return 500 without applying the approval. An approval repair whose audit
  entry cannot be stored returns 500 and states that the repair was applied.

- Policy: policy bundle, output-rule, velocity-rule, publish, rollback and global
  policy writes now store the change and its policy audit entry together. A request
  whose audit entry cannot be stored fails and changes nothing, a write that races
  another policy change answers 409, and snapshot capture fails when its audit entry
  cannot be stored (task-be32bb1b).

- Packs: a pack install, uninstall or install rollback now stores its policy changes
  and their policy audit entry together. For an install or uninstall, an entry that
  cannot be stored leaves the policy, the config overlays and the pack registry
  unchanged. An install or uninstall whose own audit entry cannot be stored answers
  500 and says so (task-b2c7a413).

- Gateway: job remediation, DLQ retry, and workflow run start and rerun now store
  their policy audit entry before they dispatch work. While that entry cannot be
  stored they answer 5xx and dispatch nothing: a run start creates no run, and the
  new remediation job, retry job or rerun is set failed. Workflow creation, run
  deletion, eval dataset create, update and delete, and eval run delete answer 500
  and say the change was applied when their audit entry cannot be stored
  (task-b6fd4b98).

- Gateway: admin changes to users, passwords, API keys, config, schemas, pools,
  topics, worker credentials and agent identities now answer 500 when their policy
  audit entry cannot be stored. An API key whose entry cannot be stored is revoked
  and its secret is not returned, and a worker credential whose entry cannot be
  stored is not issued or rotated; the other changes are already applied, and the
  500 says so. Revoking a key, credential or agent identity, deleting a user, pool or
  topic, draining a pool and removing a topic from a pool still complete and log the
  lost entry (task-05f37291).

- Installer: `tools/scripts/install.ps1` runs under Windows PowerShell 5.1, as its
  `#Requires -Version 5.1` line says. Native stderr from a successful gpg call no
  longer stops it, the version-floor write no longer needs .NET Core, and CI runs the
  installer tests under Windows PowerShell 5.1 as well as pwsh (task-b60f0bf5).

- Packs: `POST /api/v1/packs/install` no longer ends without a response when the
  `system/default` config document does not exist. Pack topic registration now reads
  a missing document as one with no pool mappings, so those topics get no pool
  (task-71f10dbe).

- Edge approvals: an approval of a Bash command now also covers the files the command
  names, the git HEAD of its working directory and, for kubectl, the target context and
  namespace. cordum-hook adds a keyed digest of them to the approval's action identity
  and checks them again before an allowed command starts, so a change after the
  approval blocks the command until it is approved again. The hook labels a call
  `artifact.binding=bound` only when every part of it is on an allowlist: every byte is
  an ASCII letter or digit, a space, a tab or one of `- _ . / , : = @ +`; the program
  is `kubectl` or `sh`, `bash`, `zsh`, `dash`, `python`, `node`, `perl` or `ruby`,
  matched by its exact name; kubectl runs `apply`, `create` (from files, or a configmap
  or secret) or `get` with only the `--context`, `--namespace`/`-n`, `--kubeconfig`,
  `-f`/`--filename`, `--from-file`, `--from-env-file` and `-R`/`--recursive` flags, and
  every file those flags name is a regular file the hook hashed; an interpreter runs a
  script file the hook hashed, named without a `..` element. The kube target is read
  from the one file `--kubeconfig` names, the `KUBECONFIG` list or `.kube/config` under
  `HOME`: a missing or unreadable kubeconfig, and YAML with a repeated key, a merge key,
  an alias or a tag, leave the target unknown, and so do an unset `HOME` and, inside a
  pod, a context that names no namespace. On Windows, a name with a `:` after its
  drive, a file named with a `.` at the end of a path element and a file with the
  SYSTEM or READONLY attribute are unreadable, because Git Bash opens them as other
  files: it follows a SYSTEM `!<symlink>` file and a READONLY `.lnk` shortcut. Any
  other call is labelled `artifact.binding=unbound` with an `artifact.unbound_reason`
  (an unrecognized command, inline code, shell syntax, a URL or network path, a Windows
  device or path that depends on the current drive, a directory, an unreadable or
  oversized file, a name under /proc, /dev or /sys, by any spelling or symlink, a
  Windows device or namespace link target, a read-size mismatch, files that take over a
  second to read, an unknown kube context, or a test or build command), so a policy can
  deny it. A policy that requires binding therefore denies a call that names a READONLY
  file on Windows until its attribute is cleared. Where inputs can be collected, the
  digest still covers the files it names.
  Every tool other than Bash is labelled unbound without a digest, whatever its input
  holds, except Claude Code's tools that cannot run code (Read, Write, Edit, MultiEdit,
  NotebookEdit, Glob, Grep, LS, WebFetch, WebSearch and TodoWrite). Files a script or
  tool opens on its own, environment variables other than `KUBECONFIG` and `HOME`, and
  changes made while the hook reads are not covered (task-14d105fb).
- Python SDK: remove template-unused imports during generation with the pinned Ruff
  cleanup hook before formatting, without changing API or version markers (task-90b8033a).
- Edge hook: a CONSTRAIN decision that carries a constraint kind the hook cannot apply
  now blocks the tool call before it runs, and the hook reason and the Edge event name
  those kinds. An approved action whose consumed ALLOW still carries such a kind blocks
  the same way. The hook applies none of the five kinds (budgets, sandbox, toolchain,
  diff, redaction level) yet (task-aa7ceb05).
- MCP: a tool call whose policy decision carries a constraint kind the MCP tool-call
  path cannot apply is refused before the tool runs. The client gets JSON-RPC `-32098`
  (`not authorized`) with `error.data.sub_reason` `unenforceable_constraints` and
  `error.data.constraint_kinds` naming the kinds, and the Edge event records a blocked
  deny that keeps the constraint map. This covers ALLOW, ALLOW_WITH_CONSTRAINTS and
  REQUIRE_HUMAN decisions; an empty constraint map still runs the tool. The MCP path
  applies none of the five kinds (budgets, sandbox, toolchain, diff, redaction level)
  yet. The built-in action-gate pipeline emits no constraints, so only a deployment
  whose own `mcp.PolicyDispatcher` returns constraints sees these refusals; review such
  a dispatcher before upgrading (task-bcd5a28a).
- Edge sessions: the session create, get, list, end and export responses, and the
  session started and ended audit events, carry a server-derived `assurance_state`
  (compatibility, hook-mediated, unsupported or stale). Get, list and export derive it
  from the current facts, so a session whose heartbeat has lapsed or that has ended
  reports stale. `executor-enforced` is reserved and not reported (task-50b24bdf).
- Edge approvals: an approval now applies only to the exact original tool input it was
  granted for, through a keyed commitment that cordum-agentd computes before redaction
  and the Gateway binds into the approval's action hash. In enforce and
  enterprise-strict sessions a hook evaluation without a commitment is denied, so
  upgrade the Gateway and cordum-agentd together (task-6f885a33).
- Edge approvals: after a server-side approval wait, the Gateway re-checks the caller's
  credential and re-runs the policy check before it consumes the approval. A deny that
  applies by then, or a credential that no longer authenticates as the same principal,
  blocks the tool call and leaves the approval unconsumed (task-142fa2f0).
- Dashboard: the Edge session list and detail pages show the assurance state the server
  reports for each session, with a distinct label per state, and "Not reported" when the
  server sends no recognized value. The session list can be filtered by assurance state,
  and the policy-mode chip now reads "policy <mode>" (task-9b412c07).
- Pools: removing a pool's last topic mapping
  (`DELETE /api/v1/pools/{name}/topics/{topic}`), and force-deleting a pool that was a
  topic's only pool, now remove the topic from the stored `system/default` document, so
  routing no longer sends the topic to that pool. Before, the topic key stayed stored
  after the 204 (task-61be8263).

- `cordumctl` treats a `.env` line holding only `export` as Docker Compose does: the line defines nothing, and the rest of the file is read.

### Documentation

- Docs: `docs/audit-chain.md`, `docs/api/audit-verify.md`, `docs/audit-operations.md`, `docs/redis-security.md` and `docs/audit.md` now state audit HMAC activation: an unsigned event after activation is an `hmac_missing` gap and verification is `compromised`, verifying without the key is `partial` with `hmac_unverified`, the verify response's `hmac_activated_seq`, `unauthenticated_events` and `integrity` fields, the gateway's Redis access to `audit:chain-meta:hmac-activation`, and the dashboard's authenticated versus hash-chain-only display (task-f25f0f2a).

- Docs: clarify async output quarantine's first-release limit and the snapshot binding required to repair an approved job (task-2af674a9).

- Pack policy snapshots: correct `docs/pack.md` to describe install-order changes
  that change the winning rule or default, and stability for bundle comments and
  `installed_at` edits that preserve merge order (task-b4eaa1d5).

- Input policy: `docs/safety/decision-thresholds.md` and claim CLM-086 now state that the `require_human` thresholds act only on input deny rules marked `reviewable: true`, and name the tests that cover it (task-4adb51d1).

- Edge observe contract: clarify that reachable governance applies deny, approval and
  throttle decisions, while a Gateway or kernel outage allows with degraded evidence.
  Add observe decision tests and close the matrix's agentd throttle test gap; runtime
  behavior is unchanged (task-c4d75415).

- Data handling: `docs/configuration-reference.md` no longer says telemetry never collects PII or that the install ping's `install_id` holds none; it names the payload fields and says the data inventory (`docs/contract/data-inventory.yaml`, DI-C13 to DI-C15) classes stored telemetry and exported reports as possibly holding personal data. `docs/mcp/mutating-tools.md` drops the nonexistent `CORDUM_MCP_APPROVAL_TTL` and the 30-minute expiry: a pending MCP approval expires 5 minutes after the gate requests it, and its records outlive it (DI-C46, DI-C02) (task-56db1261).
- Policy and pack signing: `docs/deployment/policy-signing.md`, `docs/packs/signing.md`, `docs/production.md`, `docs/safety-kernel.md`, `docs/edge-policy.md` and `docs/troubleshooting.md` now say that in the production profile an unset `CORDUM_POLICY_STRICT` means `enforce` for the safety kernel and for the gateway's policy-store writes, that the gateway refuses unsigned packs unless `CORDUM_GATEWAY_PACK_STRICT=false`, that a bundle save without a signing key is refused with `503` `POLICY_SIGNING_REQUIRED`, and that `signature_enforcement` in `GET /api/v1/status` reports both modes. `SAFETY_POLICY_PUBLIC_KEY` is the legacy Ed25519 key, not ECDSA (task-6824851c).
- Delegation tokens: `docs/auth/delegation.md` states the parent-token tenant and expiry rules, the chain-link expiry check at verification, which permissions verification re-checks scope against, and the `delegation_issuer_chain` field of the Policy Decision Log record and the stored safety decision (task-ee196c6d).
- Release documentation now describes the combined image/binary qualification record, digest-gated publication, eight-image checks and branch-based dry runs, including untested coverage and skipped publication steps (task-d9e90910).
- Metric names: `docs/production.md`, `docs/output-safety.md`, `docs/k8s-deployment.md`, `docs/troubleshooting.md`, `docs/scheduler.md`, `docs/release-notes/unreleased.md` and `ROADMAP.md` now use the exported names, for example `cordum_scheduler_output_policy_skipped_total`, `cordum_scheduler_scheduler_dispatch_latency_seconds` and `cordum_api_gateway_http_requests_total`. Names that no Cordum process exports are removed: two rows of the `docs/k8s-deployment.md` metrics table, and the DLQ-depth and worker-heartbeat example alert rules. The workflow metrics in `docs/production.md` are marked as not exported (task-5d45fd40).
- Input fail mode: `docs/safety-kernel.md` section 10 now says when a change to `scheduler.input_fail_mode` or `scheduler.input_fail_open_scope` takes effect: on a config-change notification or the 30-second reload, after a cached tenant entry is refreshed, and never for a tenant whose configuration has not loaded, whose jobs are requeued even in `open` mode. `ROADMAP.md` names the counter `cordum_scheduler_input_fail_open_total` and says open input mode admits only listed topics (task-c399879b).
- Metric names: `docs/scheduler-internals.md` section 10, `docs/CORE.md` and `docs/AGENT_PROTOCOL.md` now use the exported names, for example `cordum_scheduler_jobs_received_total`, `cordum_scheduler_scheduler_dispatch_latency_seconds` and `cordum_scheduler_validation_rejections_total` (task-f8ddafe6).
- Security contract: `docs/contract/README.md` indexes the M0 contract artifacts, names the check for each, states contract version 1 and lists the enforced-cell test gaps at the freeze. New cross-check tests in `tests/contract` reject a `verified` claim that names a `violated` invariant, and a claim invariant id missing from `invariants.yaml` (task-e2f303cd).
- Protected-operation contract: `docs/contract/protected-operation.md` now points to [ADR-011](docs/adr/011-execution-grant-format.md), the proposed execution-grant format, for M2A-01's open questions and the grant issuer key row. ADR-011 is a design; it implements no schema, verifier, broker or protected operation (task-e43b5876).
- Enforcement matrix: `docs/contract/enforcement-matrix.yaml` has a `ref_tests` section that links each code ref of an enforced cell to existing tests, or records a gap where none exists (three today: the agentd throttle mapping, the scheduler throttle requeue and the `budgets.max_concurrent_jobs` limit). `tests/contract` rejects a missing or orphan entry, an unknown test, an empty list without a gap and a gap alongside tests (task-4c0b9fe8).
- MCP docs: `docs/mcp/approval_hold.md` and `docs/mcp-server.md` now state that a policy-gated `tools/call` with a blank agent ID answers `-32098` `no_identity` before any approval access, and that missing tenant, session or execution metadata answers `-32097` `missing_mcp_metadata` for plain and ref-bearing calls (task-850c7a0e).
- OpenAPI: `PUT /api/v1/policy/output/rules/{id}` (`upsertOutputRule`) now describes what the gateway does. It enables or disables an existing output rule, takes a body with only `enabled`, and returns the rule id, `enabled`, `bundle_id` and `updated_at`. The spec lists its `403` and `404` responses, its `409` (`POLICY_SIGNING_REQUIRED` when, under enforce, the stored bundle holding the rule does not verify; `POLICY_VERSION_CONFLICT` when the policy changed during the write) and its `503` (`POLICY_SIGNING_REQUIRED` when, under enforce, no trusted policy signing key resolves). The regenerated dashboard, TypeScript and Python clients type the body and result as `OutputRuleToggleRequest` and `OutputRuleToggleResult` (task-8823f912).

### Breaking changes

- Policy changes need a second principal in the production profile. A write
  through the policy routes that changes an enabled policy bundle (publish,
  rollback, bundle PUT and DELETE, global policy PUT, velocity rule create,
  update and delete, output rule upsert) no longer takes effect at once. It
  answers 202 with `{"status": "pending_approval", "change_id": "..."}` and
  stores a pending change. The change becomes active only when a different
  principal calls `POST /api/v1/policy/changes/{id}/approve`, which the
  gateway authorizes like the other policy write routes and with the new
  `policy.approve` permission (admins hold it through `admin.*`). The
  author's own approval, from the same user, the same API key owner or an
  overlapping identity, is refused with 403 `self_approval_denied` and
  changes nothing. A change proposed without an authenticated author can
  never be approved. If the policy changes after the proposal, the approval
  answers 409 `POLICY_VERSION_CONFLICT` and the change must be proposed
  again. Propose, approve and activate each store a policy audit entry
  (`policy_change.propose`, `policy_change.approve`,
  `policy_change.activate`); when that entry cannot be stored, the call
  answers 500 and the step does not happen. Writes that touch
  only disabled bundles commit as before. Policy pack install and resign are
  not covered. Operators: `CORDUM_POLICY_CHANGE_APPROVAL` controls this. It
  is on by default in the production profile and off elsewhere; `off`,
  `false`, `0` or `no` turn it off, and any other value turns it on. Before
  upgrading a production deployment where one administrator publishes
  policy alone, grant `policy.approve` to a second principal or set the
  variable to `off`. The OpenAPI spec and the generated Python, TypeScript
  and dashboard clients add the 202 response and `approvePolicyChange`
  (task-b4a3efcb).

- `PUT /api/v1/policy/shadows/{id}` uses the same candidate validation as
  bundle PUT. Content that parses but fails validation, such as an invalid
  or unsafe pattern, now returns 400 `POLICY_VALIDATION_FAILED` and stores
  nothing. Shadows stored earlier are not re-validated. No configuration
  needs review (task-f7d6c906).

- Approval decisions require a writable policy audit log (config-service Redis).
  Rejecting a job returns 500 and leaves it awaiting approval if its audit entry
  cannot be stored. Edge approve and reject store a policy audit entry with
  resource_type `edge_approval`, listed by `GET /api/v1/policy/audit`, before the
  decision takes effect; if storage fails, the call returns 500 and the approval
  stays pending and unclaimable. Operators should watch the
  "policy audit entry not persisted" ERROR log. No configuration change is
  needed (task-698412c9).

- Safety Kernel output and content scanning: a scan whose finding limit (10
  per pattern, 32 per scanner, 32 per rule) drops matches now reports itself
  as saturated and adds a high-severity `scan_saturated` finding. An output
  rule with decision `redact` whose findings are saturated now returns
  `quarantine`, so no partly redacted output is released. This includes
  outputs where several scanners together pass 32 findings. Allow, deny and
  quarantine rules keep their decision. LLM ingest redaction
  (`RedactContent`) now masks every match, with no finding limit. An input
  rule whose keyword scan saturates carries the `scan_saturated` finding.
  The PII card scanner now checks every card-shaped candidate before
  applying its limit. New metric: `cordum_safety_scan_saturated_total{scanner}`.
  Operators should review `redact` output rules that see high-volume output,
  since those outputs may now be quarantined, and watch the new metric
  (task-17a1b222).

- Job approvals compare the full policy identity. After any identity change,
  including policy bundle edits, the reconciler's next sweep invalidates every
  job still waiting for approval, including workflow approval gates. These jobs
  end `DENIED` without dispatch; requesters must resubmit. A job approved before
  that sweep is re-checked at dispatch.
  Approved jobs now request a fresh Safety Kernel decision at dispatch. A current
  deny prevents dispatch, and an approval satisfies an approval requirement only
  under the same policy identity. If changed policy still requires approval, the
  job returns to approval. When the kernel is unavailable, the configured input
  fail mode applies: requeue, or scoped fail-open with a bypass label where
  permitted. Review `scheduler.input_fail_mode` and
  `scheduler.input_fail_open_scope` for kernel outages.
  Upgrade: the snapshot change in task-e8c671bc changes every active snapshot
  once, so the first reconciler sweep invalidates every job approval pending at
  upgrade. Decide pending approvals before upgrading, or expect resubmissions
  (task-87c1aae1).

- Safety Kernel: reject the whole policy candidate instead of skipping malformed
  bundles or input/output rules with invalid decisions, unsafe or uncompilable
  patterns, invalid scopes, or unknown scanners/detectors. Startup fails on an
  invalid candidate; reload retains the last known-good policy and records
  `cordum_safety_policy_candidate_rejected_total` and a `safety.policy_change`
  audit event with decision `rejected` (once while the rejection is unchanged).
  Before upgrading, review policy configuration behind
  `skipping malformed policy fragment`, `skipping input rule`,
  `skipping output rule`, rejected-pattern,
  and unknown-scanner warnings: those errors now prevent startup. Bundles over
  the plan's bundle limit remain skipped and logged as
  `custom policy bundle skipped by tier limit` (task-38e28b7b).

- Policy publish, bundle PUT and global policy PUT now reject candidates with
  invalid input/output decisions, unsafe or uncompilable patterns, or invalid
  input scopes using the Safety Kernel's validator. A refusal returns HTTP 400
  naming the failing bundles and rules without storing the policy or its audit.
  Scanner and detector references remain kernel reload-time checks. Before
  upgrading, review authoring clients and stored bundles: bundle PUT now also
  refuses invalid draft content, even with `enabled: false` (task-596ef1bd).

- Input policy: `require_human` thresholds (`min_severity_for_deny`,
  `min_confidence_for_deny` and `downgrade_when_prompt_only`) apply only to input
  rules marked `reviewable: true`. Unmarked input deny rules, including kernel
  invariant input rules, stay `DENY`. Before upgrading, set `reviewable: true`
  on each input deny rule that should send ambiguous matches to approval
  (task-21842f05).

- Policy decisions: a request rejected by a kernel invariant, policy deny rule,
  tenant MCP deny, effective-config deny or input-rule deny is denied even when
  an action gate or a rule asks for human approval. A matching non-velocity deny
  rule outranks an earlier `require_approval` rule, and input rules also run when
  a rule asks for approval. A `DENY` carries neither `approval_required` nor an
  approval reference. Decision-cache entries from earlier versions are not reused.
  Before upgrading, review policies where a `require_approval` rule precedes a
  deny rule matching the same requests: those requests are denied instead of
  waiting for approval (task-3eb30660).

- Scheduler: a job's policy constraints require exact `enforces.<kind>` entries in
  the receiving worker's heartbeat capabilities, except the scheduler-handled
  `budgets.max_runtime_ms`, `budgets.max_retries` and `budgets.max_concurrent_jobs`.
  For example, declare `enforces.sandbox.isolated` through the Go SDK's
  `runtime.Config.Capabilities`. A selected target missing a declaration causes
  the job to end `DENIED`, with DLQ reason code `constraint_unenforced` and a reason
  naming the worker and uncovered kinds, rather than dispatching with constraints
  only passed in `CORDUM_POLICY_CONSTRAINTS`. Cordum does not verify a worker's
  declaration. Before upgrading, review policies returning sandbox, toolchain,
  diff, `redaction_level` or `budgets.max_artifact_bytes` constraints, and declare
  only kinds the worker actually applies (task-c5611f8b).

- Context engine memory is stored per tenant. `BuildWindowRequest` has a new
  `tenant_id` field. `BuildWindow` and `UpdateMemory` use stored memory only
  for a request whose `tenant_id` is set, under the id
  `<tenant>/<memory id>`. An id that already starts with `<tenant>/` is used
  as is, and any other id containing `/` is refused. Without a usable
  tenant, `BuildWindow` builds the window from the request payload alone,
  and a chat or RAG `UpdateMemory` returns an error. Workflow-run chat
  stores its history under the same id, qualified with the run's tenant.
  Memory stored under an id without a tenant segment before this release is
  not read (task-eeaba4b9).

- Config: documents at team, workflow and step scope are stored per tenant,
  under `cfg:{scope}:{tenant}/{id}` with the tenant path-escaped.
  `GET /api/v1/config` and `PUT`/`POST /api/v1/config` at those scopes use
  the caller's tenant; a caller with cross-tenant access selects one with
  `X-Tenant-ID`. Effective config merges only the documents of the tenant it
  is computed for. Documents stored at `cfg:{scope}:{id}` are not read; write
  them again from their tenant (task-80a785cd).

- Config: team, workflow and step documents record their tenant. A document
  stored at `cfg:{scope}:{tenant}/{id}` without that tenant recorded is not
  read and not merged into effective config, and `PUT`/`POST /api/v1/config`
  answer `403` instead of replacing it. Delete such a key in Redis, then
  write the document again from its tenant (task-42142ce4).

- Auth: a static API key entry (`CORDUM_API_KEYS`, `CORDUM_API_KEYS_PATH`)
  whose role is `operator` now authenticates as `operator` instead of
  `admin`. `admin` and `viewer` are also kept as written, and `secops` is
  still an admin alias. Under the RBAC entitlement such a key gets the
  operator role's permissions instead of `admin.*`, so it is refused, for
  example, `agents.write`, `config.write`, `apiKeys.write` and
  `users.write`. Without the entitlement it still passes the routes' role
  checks, except where a handler needs the `admin` role itself: it can
  issue a delegation only for its own linked agent, a high-risk shadow
  exception asks it for step-up, and chat it posts as `agent` or `system`
  is recorded as `user`. Set `role: admin` on any static key that needs
  admin (task-18bdea37).

- Edge classifier: build and test commands (package-manager test and build scripts,
  `go test` and `go build`, `pytest`, `vitest`, `cargo test` and `cargo build`,
  `make build` and `make test`) are labelled `command.class=arbitrary_code` instead of
  `safe`, because they run repository code. Only the read-only git commands stay `safe`.
  agentd never serves these commands from the safe-allow cache and, in enforce mode,
  denies them while the gateway is unavailable. The label does not confine a command
  once it is allowed. The example Edge pack's production template now requires
  approval for them (`claude-code.require-approval-for-build-test`), and the demo
  policy still allows them. Upgrade note: a policy rule matching `command.class: safe`
  for these commands no longer matches; match `arbitrary_code` (task-d040242d).

- Delegation tokens: child issuance requires the parent's tenant and caps expiry
  at the parent's expiry. Chain-link expiry checks use the configured clock leeway.
  Upgrade note: a token with an expired chain link beyond that leeway is no longer
  accepted (PR1-25).

- Production recovery now requires a completed backup checksum manifest and
  its digest from a trusted external catalog before deleting data. Redis
  recovery also requires complete shard topology evidence and stable primary
  identities throughout restoration. Older backups need separate validation
  and shard-coverage evidence before use (#593).

- K8s production overlay: the Redis cluster bus runs over TLS. A running
  cluster needs [Runbook H](docs/redis-operations.md#runbook-h-turn-on-tls-for-the-cluster-bus)'s
  runtime switch on every node before any Redis pod restarts (task-2a7ba91e).

- Keys created by a managed API key with an expiry inherit that expiry when
  `expiresAt` is omitted or empty. An explicit later expiry returns 403;
  callers must request an equal or earlier expiry.

- Production requires `SAFETY_KERNEL_TLS_CLIENT_CA` and
  `CONTEXT_ENGINE_TLS_CLIENT_CA`; the respective service will not start without
  its client CA. Safety Kernel callers must set `SAFETY_KERNEL_TLS_CLIENT_CERT`
  and `SAFETY_KERNEL_TLS_CLIENT_KEY` to a client keypair signed by that CA.
  External Context Engine callers must present a client certificate from its CA.

- Without advanced RBAC, a managed API key needs the `admin` scope to submit
  `delegation_audience_agent_id` for an agent other than its own. Keys holding
  only job-write scopes must use their own agent as the audience. With RBAC,
  the existing `delegation.impersonate` permission check is unchanged.

- Managed API key grants are limited to scopes held by the calling key;
  requests for other scopes return 403. A bare scope (`admin`, `write`,
  `operator`, `read` or `viewer`) is held only by a key that has the same bare
  scope, and a `<resource>:<verb>` or `<resource>:*` scope by a key whose own
  scopes match it. Existing `admin`, `write` and `operator` keys must request
  held scopes when creating keys. A managed key can no longer create a key
  without scopes. `/api/v1/audit/legal-hold` and `/api/v1/audit/legal-holds`
  use the `legalhold` resource: `audit:write` and `audit:*` keys no longer
  authorize those routes. Static keys are unchanged.

- Managed API key scopes now apply to the gateway gRPC API, matched as on the
  HTTP routes: `SubmitJob` requires a scope covering `jobs:write`, and
  `GetJobStatus` a scope covering `jobs:read`. A managed key with scopes is
  refused on any other gRPC method. Scoped keys whose scopes do not cover
  `jobs:write`, such as `policy:write` keys, can no longer submit jobs over
  gRPC, and scoped keys whose scopes do not cover `jobs:read`, such as
  `jobs:write` keys, can no longer read job status over gRPC. Managed keys
  without scopes, static keys and JWT callers are unchanged.

- The gateway gRPC API no longer accepts a user session token in `x-api-key`
  or `api-key` metadata and refuses it as an invalid API key. gRPC clients
  present an API key there, or a gateway JWT or OIDC token as
  `authorization: Bearer <token>`. Sessions on the HTTP API are unchanged.

- With `AUDIT_TRANSPORT=nats`, the gateway's audit consumer chains and exports
  only `sys.audit.export` packets that carry a valid audit-publisher service
  token: `api-gateway` or `cordum-scheduler` signed by a key in
  `CORDUM_POLICY_PUBLIC_KEY_<ID>` (or derived from
  `CORDUM_POLICY_DEV_SIGNING_SEED`), or `cordum-mcp` or `cordum-safety-kernel`
  signed by its own `CORDUM_AUDIT_PUBLIC_KEY_` key (or derived from
  `CORDUM_AUDIT_DEV_SIGNING_SEED`). Any other packet is acknowledged, logged
  without its token or payload, counted in
  `cordum_audit_events_dropped_total{reason="service_token"}`, and neither
  chained nor exported. A malformed key in either set fails gateway startup.
  Before upgrading, configure the publishers' signing keys and give the gateway
  their public keys, in development too: a publisher without a key sends
  events the consumer drops.

- Under the production profile, `CORDUM_AUDIT_DEV_SIGNING_SEED` and `CORDUM_POLICY_DEV_SIGNING_SEED` are refused; set a real signing key. (task-b0318ca0)

- Worker ids `cordum-mcp` and `cordum-safety-kernel` are reserved. The handshake
  and bound session tokens refuse these worker ids; rename any worker registered
  under either id before upgrading.

- The deployment manifests provision the audit-publisher keys for
  `sys.audit.export` service tokens; create them before upgrading
  (task-022f53b0). Helm: `audit.publisherKeys.safetyKernel.privateKeySecret`
  (`name`, `key`) renders the safety kernel's `CORDUM_AUDIT_SIGNING_KEY` and is
  required when `global.production=true`; `audit.publisherKeys.keyId` sets its
  key id; `audit.publisherKeys.safetyKernel.publicKeySecret` and
  `audit.publisherKeys.mcp.publicKeySecret` give the gateway its
  `CORDUM_AUDIT_PUBLIC_KEY_` variables. With `audit.transport=nats`,
  `workerTrust.sessionSigning` is required even when `workerTrust.mode=off`.
  K8s production overlay: the safety kernel needs Secret `cordum-audit-signing`
  (`signing-key`, optional `key-id`); Secrets `cordum-policy-signing`
  (`signing-key`, `key-id`) for the scheduler and `cordum-audit-trust`
  (`cordum-safety-kernel`, `cordum-mcp`) for the gateway are optional.
  `docker-compose.release.yml` requires `CORDUM_AUDIT_SIGNING_KEY`.

- cordum-mcp and the safety kernel attach a service token, with subject
  `cordum-mcp` or `cordum-safety-kernel`, to the audit events they publish on
  `sys.audit.export`. The token is minted with `CORDUM_AUDIT_SIGNING_KEY`,
  `CORDUM_AUDIT_SIGNING_KEY_PATH` or `CORDUM_AUDIT_DEV_SIGNING_SEED`, with the
  key id in `CORDUM_AUDIT_SIGNING_KEY_ID`. Under the production profile each
  refuses to start without that key: cordum-mcp once `CORDUM_NATS_URL` dials,
  and the safety kernel with NATS and shadow evaluation on. Provision the key
  before upgrading.

- Edge managed settings: managed-settings verification fails closed on
  unsupported conditional or background hook modifiers, and command hooks
  must have the correct type and tool-event coverage (#492, task-99f50a3d).

- Python SDK: `cordum_sdk._generated` is regenerated from the OpenAPI spec.
  `CreateWorkerCredentialBody` is now `CreateWorkerCredentialRequest`. The
  `CreateShadowAgentFindingRequest*` models are gone and
  `create_shadow_agent_finding` takes an untyped JSON body, because that
  schema's `anyOf` yields no model in openapi-python-client 0.21.7
  (task-e8e6840b).

- Edge managed settings: `cordumctl edge managed-settings verify` and the
  doctor's compliance check require an independent expected MCP gateway URL
  (`--mcp-gateway-url`) and cannot report OK without it. Ambiguous URLs or
  JSON and inline MCP exceptions fail verification (#492, task-15747cc6).

- K8s production overlay: before `kubectl apply -k`, delete the
  `cordum-redis-cluster-init` Job and the `cordum-nats` StatefulSet (its PVCs
  stay), since both changes touch immutable fields (#492, task-6654d7e5).

- K8s production overlay: delete the `cordum-nats` StatefulSet with
  `--cascade=orphan`, so its pods keep serving, and re-apply the overlay: the
  new StatefulSet adopts the running pods. The `cordum-redis-cluster-init` Job
  exits 0 when all 6 Redis nodes already report `cluster_state:ok` instead of
  failing on the existing cluster (task-b24a3699).

- Helm installs with TLS verify the gateway certificate by its Service FQDN
  (`<release>-api-gateway.<namespace>.svc.cluster.local`). Certificates from
  `cordumctl generate-certs` need `--san` for that name, or the dashboard gets
  502 (#492, task-22fc92b7).

- `cordumctl` defaults to `https://localhost:8081`; a gateway without TLS needs
  `--gateway http://...` (#492, task-75cb9729).

- MCP gate: in production, a destructive MCP call whose taint lookup fails is
  denied instead of held. Deployments that want the hold, from the production
  default or `CORDUM_MCP_TAINT_FAILCLOSED_DESTRUCTIVE=true`, must also set
  `CORDUM_MCP_TAINT_FAILCLOSED_APPROVER=true` (#492, task-17c794b6).

- MCP gate: invariant `match.mcp` lists are read the way the Safety Kernel
  reads them (`config.MCPRuleMatch`), so `allow_servers`, `allow_resources`
  and `allow_actions` now apply. The gate has no resource or action, so a
  non-empty `allow_resources` or `allow_actions` list blocks every gated call
  (#492, task-780cf46a).

- Edge managed settings: `cordumctl edge managed-settings verify` and the
  doctor's compliance check flag managed files exported before this release:
  4 critical drifts until they are re-exported (#492, task-514d2456).

- MCP upstream validation rejects `0.0.0.0/8` and carrier-grade NAT
  (`100.64.0.0/10`) endpoints at registration and at use, the same as
  `url_guard`. There is no opt-in for private upstreams, so an upstream hosted
  on a Tailscale tailnet needs a public endpoint. (#492, task-35d6ac5b)

- Safety Kernel: a rule's `match.mcp` lists now have one meaning
  (`config.MCPRuleMatch`). A rule with MCP lists never matches a non-MCP job.
  On a deny-class rule the lists name the calls the rule blocks; on an
  allow-class rule they name the calls it permits. Tenant `mcp` lists are no
  longer copied into the generated topic rules; `MCPAllowed` still enforces
  them. Go callers of `config.MatchRule` pass the rule (#492, task-ad7ba6ce).

- Legal-hold endpoints check tenant access, and creating a legal hold without
  `tenant_id` now applies it to the caller's tenant (#492, task-4ab53a76).

- `cordum-mcp` HTTP mode binds `127.0.0.1:8090` by default and needs an
  inbound bearer token (`--http-auth-token` / `CORDUM_MCP_HTTP_AUTH_TOKEN`)
  for any other bind; without one it refuses to start unless
  `--allow-unauthenticated-http` is passed (#492, task-ee0dc819).

### Changed

- Docs: the public claims baseline (`docs/contract/public-claims-baseline.md` and
  `docs/contract/public-claims/`) classifies the protection, security, support, maturity and
  benchmark statements in README.md, SECURITY.md, ROADMAP.md, BENCHMARKS.md, `docs/` and the
  website against `docs/contract/claims.yaml`, which also holds entries for those statements,
  among them ROADMAP.md's shipped items (CLM-027, CLM-028). `TestPublicClaimsBaseline`, run by
  `go test ./...`, checks the inventory. The cordum docs statements it classed overstated or
  unverifiable are now corrected or qualified (M0-07-DOCS).
- Ops documentation: scope configuration, deployment, performance and audit statements to their recorded evidence.

- Edge documentation: scope classifier, agentd and tenant-isolation statements to the recorded contract boundaries and tests.

- JetStream streams take `NATS_JS_MAX_AGE` at bus start. When `CORDUM_SYS` or
  `CORDUM_JOBS` exists with another MaxAge, bus init updates that stream in
  place to the configured value and keeps its messages, sequence numbers and
  other settings; the server then removes messages older than the new MaxAge.
  An unchanged setting leaves the streams as they are. If the server refuses
  the update, bus init logs the error and the stream keeps its MaxAge. The
  DI-C21 retention proof is `TestRetentionProofDIC21` (PR2-08, task-5c098d99).
- Copilot: when `COPILOT_SESSION_MAX_MESSAGES` trims a session, its title is derived
  again from the oldest retained message with text (task-74816afd).

- Eval run index keys follow `CORDUM_EVAL_RUN_TTL_SECONDS`. Each eval run create
  sets the TTL of the tenant's `eval:run:<tenant>:idx:t` key and of the run's
  `idx:ds:<dataset>` key to the run TTL, and removes from both keys the runs whose
  record has expired. A run whose record is present keeps its index entries. The
  DI-C37 store retention proof is `TestRetentionProofDIC37` (PR2-08,
  task-397716a3).
- Job index and event keys follow `JOB_META_TTL`. On each scan the scheduler
  reconciler removes a job's id from the `job:index:<state>` sets and
  `job:recent`, and deletes its `job:events:<id>` list, once the job's
  `job:meta` and `job:state` keys have both expired. A job with either key
  present keeps its index entries and its events. The DI-C22 and DI-C24
  retention proofs are `TestRetentionProofDIC22` and `TestRetentionProofDIC24`
  (PR2-08, task-3d7cab89).
- Edge shadow findings: every finding write also stores an index record,
  `edge:shadow:finding-index:<hash>` keyed by a hash of tenant and id, holding
  the index values the finding was written under and no id or tenant. It expires
  at the finding's terminal retention plus 90 days. Read-time cleanup of a stale
  id removes it from every index set the record names, then deletes the record;
  an id live under another tenant keeps its shared index members. The DI-C31
  retention proof is `TestRetentionProofDIC31` (PR2-08, task-89109425).

- Login: failed-login counters are kept per tenant. The per-IP and per-username counters key on the login's tenant (base64url-encoded), so failures recorded for a username count only toward that username's limits in that tenant. Counters recorded before this release are not read and expire within the lockout period.

- Velocity rule stats: for callers without cross-tenant access, `GET /api/v1/policy/velocity-rules/stats` counts only buckets recorded under the caller's own tenant. Buckets without a tenant segment count only for callers with cross-tenant access.
- Safety kernel: velocity rules count each tenant's requests in that tenant's own bucket, `cordum:velocity:{rule}:{tenant}:{key}` with the tenant base64url-encoded. A request without a tenant counts in the default tenant's bucket. Counts held under `cordum:velocity:{rule}:{key}` age out with their window.

- A key that a managed API key creates through `POST /api/v1/auth/keys` is
  stored only if the calling key is unexpired when the gateway checks it and
  still unrevoked when the key is written; otherwise the request gets 403 and
  no key is stored.

- Managed API key scopes now cover the `/api/v1/edge` routes. `/api/v1/edge/approvals` maps to
  the `approvals` resource, `/api/v1/edge/mcp` to `mcp`, `/api/v1/edge/shadow-agents`,
  `/api/v1/edge/shadow` and `/api/v1/edge/binary-integrity` to `audit`, and every other
  `/api/v1/edge` path to the new `edge` resource. `edge:read`, `edge:write` and `edge:*` can be
  minted, so an `edge:write` key can create an Edge session, which records the key id as its
  principal. The legacy role scopes (`read`/`viewer`, `write`/`operator`, `admin`) now reach the
  Edge routes at their verb level, as on every other mapped resource. Unscoped managed keys still
  act as `viewer`.

- With `CORDUM_SDK_HANDSHAKE=enforce`, the workflow engine verifies the
  `cordum-scheduler` service token before applying a result from
  `sys.internal.job.result.accepted`. Verification uses
  `CORDUM_POLICY_PUBLIC_KEY_<ID>` or the public half of the engine's own
  `CORDUM_POLICY_SIGNING_KEY` when its key id is not already configured.
  Other results are dropped and logged without credentials or payloads.
  Off and warn modes are unchanged.

- A managed API key (`ck_`) now authenticates as its own principal, its key id. In the
  production profile, where `X-Principal-Id` is ignored by default, it can therefore submit a
  job through `POST /api/v1/jobs` or gRPC `SubmitJob`, and the job records that id as its
  principal and actor; before, both refused it with `authenticated job identity mismatch`.
  Existing keys take their id as principal with no migration, and a stored managed key without
  an id is refused. Where `X-Principal-Id` is honored (outside production, or with
  `CORDUM_ALLOW_HEADER_PRINCIPAL=true`), the header still replaces the key's principal as an
  asserted one, for attribution only. Audit records for a managed key keep `identity_source`
  `api_key:<id>` and the key's name.

- Redis: clients built by `core/infra/redisutil` (`NewClient`, and `ParseOptions`
  passed to `redis.NewClient`) apply a call's context deadline to socket reads
  and writes. A call with no earlier deadline is still bounded by the client's
  socket timeouts (`REDIS_READ_TIMEOUT` and `REDIS_WRITE_TIMEOUT` for
  `NewClient`) (task-031de737).
- Store: `store.RedisStore` operations (`PutContext`, `GetContext`,
  `DeleteContext`, `PutResult` and `GetResult`) keep a caller's context
  deadline, whether longer or shorter than 2s, and apply their 2s default
  only to a context without a deadline (task-46ad2f61).
- Docs: the policy-authority snapshot section and output-policy scanner definitions describe the kernel's effective-policy snapshot and the identical-scanner-file requirement across kernel replicas (task-9cf5a7b5).
- Docs: the Safety Kernel reload section and MCP policy-bundle tool page now describe whole-candidate policy validation and the last known-good policy on a rejected reload (task-eb096e08).

- Docs: the scheduler-internals approval flow and the approval troubleshooting tables now describe the fresh Safety Kernel decision at dispatch and the `DENIED` outcome when a policy change invalidates a waiting approval (task-43dd48e1).
- Docs: Edge overview, Claude Code, CLI and runbook outage statements now follow
  the failure and partition behavior contract's measured hook and Gateway probes.
  The P0 decision table is labeled design intent; agentd Gateway-outage handling
  in enforce and observe remains not measured (M0-06-DOCS-EDGE-OVERVIEW, task-0a0d8d11).
- Guardrails demo: `tools/scripts/demo_guardrails_run.sh` reads `CORDUM_API_KEY`
  (then `API_KEY`) and `REDIS_PASSWORD` from the repository's `.env` when the
  environment does not set them, taking a key's last definition as Docker
  Compose does. CONTRIBUTING.md gains maintainer notes on the smoke and E2E
  scripts, and docs/configuration-reference.md lists `CORDUM_MCP_ENABLED`,
  `CORDUM_MCP_TRANSPORT` and `CORDUM_MCP_POLICY_GATE_ENABLED` (#591,
  task-6fbc97b4).
- Docs: the gRPC services and Safety Kernel pages give the output metadata check's timeout as
  its `500ms` default, which `CORDUM_OUTPUT_META_TIMEOUT_MS` overrides, instead of `100ms`
  (task-5295965c).
- Docs: the cordum-agentd, cordum-hook, Edge configuration and edge doctor pages and the
  configuration references now state Edge outage behavior as the failure and partition
  behavior contract records it. In enforce mode the hook denies `PreToolUse` when agentd times
  out or returns a degraded answer, without needing `CORDUM_AGENTD_FAIL_CLOSED`; that flag also
  fails the other hook events closed and makes agentd stop instead of running degraded when the
  Gateway times out at startup or heartbeats keep failing. Outcomes the contract does not
  measure are written as not measured (M0-06-DOCS-EDGE, task-911d525a).
- Docs: the output-policy, output-safety, gRPC services and Docker pages and ADR-005 now state
  the output checks' fail modes as the failure and partition behavior contract records them. The
  synchronous metadata check is fail-open. The asynchronous content check follows the
  config-service key `scheduler.output_fail_mode`, closed when unset and forced closed by the
  production identity profile; `output_policy.fail_mode` in `config/safety.yaml` and
  `OUTPUT_POLICY_FAIL_MODE` do not select it. Output-check outage outcomes are not measured
  (M0-06-DOCS-OUTPUT, task-5bf25656).
- Docs: the eval dataset, extraction and runner pages describe dataset versions as write-once
  through the API (CLM-080) instead of immutable. The LangChain tutorial, the Edge P0 threat
  model and the Edge P0 acceptance evidence record now state their safety-gating,
  destructive-command, invariant-floor and approval statements at the status recorded in
  docs/contract/claims.yaml (CLM-002, CLM-013, CLM-016, CLM-084). The decision-log page labels
  its 500 ms figure as a nightly benchmark threshold, not a measured result or a performance
  commitment (M0-07-DOCS-INTERNAL, task-18dca3ee).
- Docs: the policy-authority pages (docs/policy/global-authority.md, docs/policy/tiers.md,
  docs/safety/decision-thresholds.md, docs/topics/registry.md and
  docs/operations/safetykernel-constraints.md) now state the invariants floor, the decision
  threshold, pack-install rollback and the constraint extension fields at the status recorded
  in docs/contract/claims.yaml and docs/contract/invariants.yaml. The floor is described as rule
  order inside the four evaluators, and enforcement of the three constraint extension fields as
  not measured (M0-07-DOCS-POLICY, task-a961d583).
- Docs: the audit-verify API page, two OpenAPI operation descriptions, and the audit-chain,
  image-tag, policy-signing, pack-signing, binary-signing and agentd-keychain pages now qualify
  their integrity, signing and key-handling statements against the claim register (CLM-052,
  CLM-057, CLM-059, CLM-083, CLM-087, CLM-088). The audit-verify latency figures are labelled as
  an April 2026 dev-stack measurement that was not re-measured for the current release and is
  not a performance commitment (M0-07-DOCS-AUDIT, task-39319cd9).

- Docs: the MCP approval pages (docs/mcp-server.md, docs/mcp-tools-reference.md and, under docs/mcp,
  approval_hold.md, mutating-tools.md, per-tool-approval.md and quickstart-vscode-copilot.md) now
  state approval, single-use, provenance and scope claims at the status recorded in
  docs/contract/claims.yaml. They name the preapproval exemption, the six mutating tools not yet
  wired on the gateway's HTTP MCP endpoint and the cross-tenant access rule of the MCP approve
  call, and no longer use `cordum_submit_job` as an approval example (M0-07-DOCS-MCP-APPROVAL,
  task-3adad44c).
- Docs: corrected overstated statements in the MCP prerequisites, outbound-signing, prompts and
  scope-preapproval pages. The prerequisites page drops the 100 req/s per API key figure, the
  `Retry-After` header and a `cordumctl` command that does not exist, and says the MCP endpoints
  share the gateway's API rate limiter, whose default rate comes from the license tier. The
  outbound-signing page says only the verifying side checks the clock-skew window, the prompts
  page says no test checks prompt output for secrets, and the scope-preapproval page names the
  admin-role check on agent-identity writes and links the claim register entries for it and for
  the audit chain (M0-07-DOCS-MCP-SCOPE, task-768d5fdd).

- Docs: README.md, SECURITY.md and ROADMAP.md now state protection, support and release
  claims at the status recorded in docs/contract/claims.yaml: scoped Edge, approval,
  provenance, quarantine, audit and plan-limit statements; a three-class demo without
  a timing claim; qualified Copilot phases.
- Docs: BENCHMARKS.md now says its figures are dated January 2026, have not been re-measured for
  the current release and are not a performance commitment or SLA, and that the benchmarks and
  scripts it named are not in this repository. It drops the production-grade, production-ready
  and battle-tested wording, three summary lines that went beyond the file's own figures and the
  commands that called the missing scripts, and qualifies the competitor comparison and the
  anonymized deployment figures (M0-07-DOCS-BENCH, task-4290ac28).
- Docs: ADR-001, ADR-005, ADR-008 and the v1.3.0 and unreleased release notes now state their
  pre-dispatch, CSP, eval-dataset and MCP-approval statements at the status recorded in
  docs/contract/claims.yaml (CLM-010, CLM-013, CLM-016, CLM-050, CLM-080). ADR-001 gets a
  neutral title and a dated status note: a `THROTTLE` decision requeues the job, and its
  performance target is not measured. The released v1.3.0 MCP highlight is kept as written,
  with a dated qualification after it. The ADR decisions and statuses are unchanged
  (M0-07-DOCS-ADR, task-7d6203ff).
- Docs: the LLM-proxy governance, observability, shadow-scanner, shadow-remediation and
  managed-settings deploy pages and the edge-doctor CLI page now state their redaction,
  observe-only, error-detail and managed-settings statements at the status recorded in
  docs/contract/claims.yaml (CLM-028, CLM-074, CLM-075, CLM-076, CLM-077). The LLM-proxy page
  says a secret is kept from the provider only if the proxy applies the `redact` advisory and
  that proxy routing is not qualified, verifier dependency outages are written as not
  measured, and the managed-settings verifier checks its 18 invariants and reports drift
  (M0-07-DOCS-EDGE-2, task-40f56a8f).
- Docs: the architecture pages (docs/CORE.md, docs/README.md, docs/system_overview.md,
  docs/scheduler-internals.md, docs/backend_capabilities.md, docs/backend_feature_matrix.md,
  docs/api-reference.md, docs/edge.md and docs/horizontal-scaling.md) now describe the run
  timeline, legal holds, Edge capture and export, message delivery and latency figures at the
  status recorded in docs/contract/claims.yaml (CLM-002, CLM-008, CLM-009, CLM-010, CLM-060,
  CLM-064, CLM-065). The run timeline is described as keeping its newest 1000 entries, legal
  holds as releasable, and the latency figures as unmeasured design targets
  (M0-07-DOCS-ARCH, task-86c1b7d4).

- Docs: the Safety Kernel guide, scheduler internals, configuration reference, production
  runbook, threat model and dashboard page spec now name the settings that select each fail
  mode. The scheduler's input and output modes are the config-service keys
  `scheduler.input_fail_mode` and `scheduler.output_fail_mode`, closed when unset;
  `POLICY_CHECK_FAIL_MODE` selects the Gateway submit pre-check; and open input mode admits
  only topics listed in `scheduler.input_fail_open_scope`. The rate-limit pages no longer say
  that a Redis outage falls back to in-memory limits: the Redis-backed limiter denies while
  Redis is unreachable. The failure and partition behavior contract records that its cited
  tests pass at `da5f9bda` (task-ca72211e).
- `cordumctl pack install`, upgrades and uninstall use the gateway pack API,
  applying the gateway's checks to every install. Install requires `packs.install`
  (`auth.PermPacksInstall`) or admin, and prints the returned pack worker credential
  to stdout. `/api/v1/config` preserves server-managed `system/policy` bundles and
  the `system/packs` registry, returning `CONFIG_KEY_FORBIDDEN` for changes; use
  the policy bundle API or the pack API instead. Older cordumctl versions must
  be upgraded to install or uninstall packs against this gateway.
- Migrated the shared dashboard DataTable to TanStack React Table 9.3.1 with
  explicit sorting, sizing and visibility features, preserving its existing
  rendering and interaction contracts (task-fa2b4cef).
- The dashboard DataTable primitive exports `DataTableColumn` and
  `DataTableSorting` aliases; callers import column types from the primitive
  instead of TanStack, without changing table behavior (task-fc8b600a).

### Added

- Audit: `cordum_audit_export_backlog` counts events accepted by the buffered
  SIEM exporter that have not yet been exported or dropped, including queued
  and in-flight events. Under `AUDIT_TRANSPORT=nats`, the broker backlog is the
  JetStream consumer's pending count; this gauge does not include it
  (task-75606d62).

- Retention contract (PR2-08): a deletion-proof map, `TestRetentionProofMapContract`
  checker and Redis `tracescan` helper, plus `TestRetentionBackupWindow` pinning
  the 9-day backup window in `deploy/k8s/production` when jobs run on schedule.
  The checker rejects pending cells; this map claims no deletion guarantee
  beyond the cited tests.

- CI: the required OpenAPI Validate check regenerates the Python client with
  `sdk/python/scripts/generate.sh` and fails when the result differs from the committed
  `sdk/python/src/cordum_sdk/_generated`. A spec change that alters the generated client,
  including one that only changes schemas or response codes, must ship the regenerated
  client. To check locally, install the generator extra (`sdk/python/README.md`) and run
  `bash sdk/python/scripts/check-generated.sh` (task-3d040551).

- Safety kernel: when one of its action-layer gates denies a request, the kernel
  publishes an `actiongate.denied` audit event on `sys.audit.export`, which the
  gateway's audit consumer exports to SIEM and appends to the audit chain. The kernel
  uses the shadow-evaluation audit publisher for these events, with its service token
  when a key is configured. Without NATS, or where that publisher cannot be built
  (production without a usable `CORDUM_AUDIT_SIGNING_KEY`, or a malformed key), the
  kernel logs these decisions only, warns once at startup, and still starts
  (task-ad7391d0).

- Managed API keys: the scope resource `mcpgateway` covers the gateway's MCP endpoints.
  `GET /mcp/sse` and `GET /mcp/status` need `mcpgateway:read`, and `POST /mcp/message`
  needs `mcpgateway:write`. `mcpgateway:read`, `mcpgateway:write` and `mcpgateway:*`
  can be minted. The bare `admin`, `write` and `operator` scopes match it as they
  match other resources, and `read` and `viewer` match its read routes. `mcp:*`
  scopes do not cover these endpoints (task-10c21744).

- Gateway, scheduler and workflow engine: the Safety Kernel clients can present a TLS client certificate from `SAFETY_KERNEL_TLS_CLIENT_CERT` and `SAFETY_KERNEL_TLS_CLIENT_KEY` (both or neither, and only with `SAFETY_KERNEL_TLS_CA`), reloaded when the files change. The bundled Compose files, Helm chart and k8s production overlay point them at the existing client keypair under `/etc/cordum/tls/client/` (task-0102f2cc)

- Retry-layer contract: `docs/contract/retry-layers.md` lists each retry layer on the job and
  workflow-step paths (client, bus, scheduler, worker handler, workflow step, manual DLQ retry)
  with its trigger, whether it runs the job handler again, its limit and default, the setting
  that changes it and code references, and states each path's cap on handler runs per original
  request as a product of the layer limits. `TestRetryLayersContract` in `tests/contract` checks
  that the references resolve, the quoted defaults match the code and each cap equals its
  product (task-f55862da).
- `tools/perfharness/cmd/perfworker`: a perf-harness worker in pool `perf`. `job.perf`
  succeeds after `--service-time`, `job.perf.fail` fails every handler attempt, and
  `--handler-retries` sets the CAP runtime handler retries. It counts every handler run
  per `perf_request_id` and serves the counts as JSON on a loopback-only `GET /counts`
  (`--counts-addr`, default `127.0.0.1:9092`). No result is measured or published
  (PR2-10-WORKER, task-f0acac46).

- `POST /api/v1/edge/calibration-reports` summarizes the policy decisions recorded in
  observe-mode Edge sessions for a time window, repositories and labels: deny and
  require-approval counts per rule, policy rules with no matching event, the most affected
  tools and command classes, and approval requests per UTC day. The report is stored under
  a content-derived id, and `GET /api/v1/edge/calibration-reports/{id}` returns it
  (M5-01B, task-c574681e). The report also counts what candidate shadow policy bundles
  would decide (deny and require-approval per bundle and rule) over the tenant's whole
  window, not filtered by repository or label, and the assurance state of the observed
  sessions at report time (M5-01C, task-bdf2f376).
- `cordumctl edge calibration-report [--since T] [--until T] [--repos a,b] [--labels k=v,...]`
  creates a calibration report through that API and prints a text summary of each section,
  or the server's JSON unchanged with `--json`. `cordumctl edge calibration-report get <id>`
  fetches a stored report by its id (M5-01, task-9e3c8fbf).

- Execution grant v1 schema (M2A-02A) and `core/execgrant` canonical bytes, strict
  decoder and golden vectors; no service issues, signs or verifies grants yet (task-85bb037a).

- Release-compose install: when none of `CORDUM_POLICY_SIGNING_KEY`,
  `SAFETY_POLICY_PUBLIC_KEY` and `SAFETY_POLICY_SIGNATURE` is set, `quickstart.sh`
  on `docker-compose.release.yml` generates an Ed25519 key with
  `cordumctl pack keygen`, signs `config/safety.yaml` under key id `default` and
  writes all three to `.env`. A re-run leaves `.env` unchanged, operator values
  are kept, and a partial setting or a non-default `CORDUM_POLICY_SIGNING_KEY_ID`
  stops with a named error before any write. `install.sh` with
  `USE_RELEASE_IMAGES=1` now pulls images before quickstart only on a re-install.
  `tools/scripts/quickstart_policy_bootstrap_test.sh` covers these cases
  (task-5dc8476c).
- Artifacts: tenant-scoped, write-once SHA-256 content storage rechecks bytes on reads and supports extend-only retention; no service uses it yet (task-0e661014).

- Decision records: for a job dispatched under a delegation token, the Policy
  Decision Log record and the job's stored safety decision carry
  `delegation_issuer_chain`, the issuer agent ids of the job's delegation lineage,
  root issuer first. Jobs without delegation produce the same records as before
  (task-be2a9f2e).

- Gateway: MCP env defaults (from PR #591). When the stored system config has no
  `mcp.enabled`, `mcp.transport` or `mcp.policy_gate_enabled` key, the gateway reads
  `CORDUM_MCP_ENABLED`, `CORDUM_MCP_TRANSPORT` and `CORDUM_MCP_POLICY_GATE_ENABLED`
  instead. A stored key always wins, and a failed config read leaves MCP disabled
  whatever the environment says. `docker-compose.dev.yml` sets both flags to `true`
  for the dev gateway, and the sample `config/system.yaml` gains an `mcp` block
  (enabled, HTTP transport, policy gate on) (task-314e6394).
- cordumctl: `cordumctl up --dev` (from PR #591) needs no `CORDUM_API_KEY` beforehand.
  It writes each missing dev credential to `.env`: a generated `CORDUM_API_KEY`,
  `REDIS_PASSWORD` and `CORDUM_ADMIN_PASSWORD`, `CORDUM_ADMIN_USERNAME=admin`, and both
  `CORDUM_MCP_*` flags set to `true`. Values already set are kept, an empty definition
  such as `.env.example`'s `CORDUM_API_KEY=` is filled in place, and `.env` is
  restricted to `0600` before any credential is written (task-d4334a04).
- cordumctl: `cordumctl up --dev` also writes a CLI context: `cordum.yaml` next to the
  compose file, with the `https://localhost:8081` gateway, the detected dev CA and
  `enforce` policy mode. It keeps an existing `cordum.yaml` and prints the next steps.
  When the environment does not set `CORDUM_API_KEY`, the `--api-key` default and
  `cordumctl edge claude` read it from `./.env`, and `cordumctl edge doctor` takes its
  flag defaults from the edge config (task-4d382942).
- cordumctl: `cordumctl up --dev` (from PR #591) also runs `docker-compose.dev.yml` when
  it sits next to the compose file and `--file` is not given. With `--detach` (the
  default) it then waits for the gateway and fills in missing MCP keys of the stored
  system config: `mcp.transport: http`, `mcp.policy_gate_enabled: true`, and
  `mcp.enabled: true` only when `CORDUM_MCP_ENABLED` (environment first, then `.env`)
  reads as true, so seeding never overrides an explicit `false` (task-ada11a03).
- cordumctl: `generate-certs --san` adds names such as the Helm gateway FQDN
  (#492, task-fb3f0bbb).

- Cordum Edge checks the Claude Code version before relying on `onFailure`
  (v2.1.295+): `cordumctl edge doctor` gains a `claude_code_version` check,
  and `cordumctl edge claude` in enterprise-strict refuses to launch an older
  Claude Code (#492, task-d9dd5d4e).

- `PUT /api/v1/agents/{id}` accepts `agent_id` to link a worker, with the same
  checks as create (#492, task-bc7181da).

- `cordum-mcp --cacert` / `CORDUM_TLS_CA` trusts the gateway's private CA, and
  the pinned-IP transport keeps the caller's TLS config (#492, task-9a3e9e6c).

- Added `docs/contract/data-inventory.yaml` (PR2-07): data classes with storage,
  content, retention, deletion-path and legal-hold fields, separating local
  endpoint copies from control-plane data. `tests/contract` checks its setting
  and code references; complete key/stream coverage and cleanup guarantees
  are not claimed by this inventory.

- Added `TestDataInventoryKeyCoverage` (PR2-07-KEYS): `tests/contract` parses
  the non-test Go files under `core/` and `cmd/` and requires every key-shaped
  string literal and JetStream stream name to map to a data-inventory entry or
  a `not_tenant_data` classification, and every Redis stream writer to a
  `redis_stream` entry. It fails on an unmapped item and on a classification
  that no longer matches the code. The validator refuses classification
  patterns that use identity placeholders such as `{tenant}` or `{user}`.
  Entries DI-C22 to DI-C53 add the job, workflow, identity, session, edge,
  evaluation and coordination key families. The guard checks mapping only and
  adds no deletion or legal-hold behavior.

- Added [failure and partition behavior](docs/contract/failure-behavior.md)
  (M0-06, task-51b08640): required and current behavior for low-risk,
  approval-required and protected actions when Redis, NATS, the Safety Kernel,
  the Gateway as seen from Edge, the approval store, the audit sink, the policy
  source or the license is unavailable. The contract cites characterization
  tests and lists unmeasured behavior and gaps with owners. Three new
  characterization tests accompany it; runtime behavior is unchanged.

- Added `tools/releasequal`: a release qualification record schema and library
  binding source SHAs to image and binary digests, gates, results and open
  exceptions (PR2-02, task-fd0efd22). `go run ./tools/releasequal/cmd/release-qual`
  writes entries, assembles, validates and checks records, and
  `release-qual publish -- CMD` starts CMD only when every named digest is the
  qualified one (PR2-02-CLI, task-cc3f03b6). `docker.yml` now builds each
  release image once and pushes it by digest without tags; the smoke check and
  the Trivy OS scan run on that pushed digest, and the run uploads a
  `qualification-record` artifact. The Trivy coverage exception records that
  fixed OS-package findings at any severity fail the gate; unfixed findings
  are ignored and application dependencies are not scanned. Cosign signs that
  digest, and the release tags are applied to it, only through
  `release-qual publish`, and the job
  fails unless every tag resolves to it. If a gate fails on a tag push, the
  untagged, unsigned digest stays in GHCR and Docker Hub. A push to a
  `release-dry-run/**` branch runs the same image and record jobs against
  job-local registries and skips the registry logins, Docker Hub, signing, the
  SARIF upload, issue creation, the published-image smoke and the Helm chart
  (PR2-02-IMAGES, task-f393ecf3). `release.yml` runs inside the `docker.yml`
  release run, so one run writes one qualification record with the 8 images
  and 15 Edge binaries (sha256 of the staged bytes). Edge binaries are published
  only through `release-qual publish` against that record; the record explicitly
  states that no release-time test or scan runs against the binaries
  (PR2-02-BINARIES, task-151c9d78).

- License-state behavior contract (`docs/contract/license-behavior.md`): one row per license state and capability class, checked by `TestLicenseBehaviorContract`; a cell not yet tested names the row that will test it.
- Added the [planned first protected-operation contract](docs/contract/protected-operation.md)
  for Kubernetes manifest apply, with a proposed reference boundary, credential
  inventory and measurable acceptance ideas. Broker/grant enforcement is future
  work; runtime acceptance evidence is not measured.
- `GET /api/v1/status` has a new admin-only `signature_enforcement` field that
  reports the signature mode in effect at each enforcement point; it changes no
  mode or default. `policy` gives, per policy source (`file`, `url`, `store`),
  the weakest mode (`off`, `warn` or `enforce`) among safety kernels with a live
  report, plus `reporters` and `consistent`, and is `{"status":"unknown"}` when
  no report is available or one cannot be parsed. Each safety kernel publishes
  the modes its own policy loaders resolve to the Redis key
  `cordum:safety:policy_signature:<instance id>`, with a TTL of twice
  `SAFETY_POLICY_RELOAD_INTERVAL` and at least 60s. `packs.strict` is the
  gateway's pack-install strictness from `CORDUM_GATEWAY_PACK_STRICT` or
  `cfg:packs:strict_mode`.

#### demo/cap-mcp-governed — CAP worker calls governed Cordum MCP tools and waits for human approval (2026-11-11, task-ba678d95)

- New CAP v2.17.0 demo worker on `job.cap-mcp-governed.create-workflow` and `worker.cap-mcp-governed.jobs`. Each job opens an MCP session on the gateway's `/mcp/message`, then runs `initialize`, `resources/read cordum://jobs/<job_id>`, `cordum_status` and `cordum_create_workflow`, in that order.
- On JSON-RPC `-32099` it polls `GET /api/v1/mcp/approvals/{id}` until a human decides. After approval it retries with byte-identical arguments exactly once. It never calls approve or reject.
- Failed jobs report one of 10 documented codes (`invalid_input`, `mcp_unavailable`, `mcp_protocol_error`, `mcp_call_failed`, `mcp_approval_rejected`, `mcp_approval_expired`, `mcp_approval_not_found`, `mcp_approval_timeout`, `mcp_approval_invalid`, `worker_shutdown`), never server text or the API key.
- Unsigned agent, so compat CAP profile only. It needs the default `mcp.policy_gate_enabled=false`, because it does not send `_approval_ref`. `demo/cap-mcp-governed/README.md` covers setup.

#### demo/cap-mcp-governed — governed end-to-end test in CI: operator approval, self-approval refusal and policy deny (2026-11-14, task-4ec9af00)

- New `demo/cap-mcp-governed/pack` (topic route plus a deny and an allow rule), `demo/cap-mcp-governed/integration_test.sh`, and the `demo-cap-mcp-governed-e2e` workflow, which runs the demo worker against the source-built compose demo stack nightly, on dispatch and on pull requests that change the demo.
- The test asserts that a policy-denied job creates no approval and no workflow, that the worker cannot approve its own request (403 `self_approval_denied`), that an operator approval runs the call once and adds exactly one workflow, and that no credential reaches the artifacts. It prints `CAP-MCP GOVERNED DEMO OK` once.
- Limits: unsigned worker on the compat CAP profile, and MCP with `policy_gate_enabled=false`.
- `tools/scripts/workflow_credential_guard.py` registers the new workflow and its six masked credentials. Failure artifacts are redacted before upload.

#### demo/a2a-governed — governed A2A end-to-end test in CI: input-required resume, Cordum safety decisions and policy deny (2026-11-13, task-171d7f02)

- New `demo/a2a-governed`. Its pack registers `job.a2a-governed.turns` and `job.a2a-governed.denied`, routes both to pool `a2a-governed`, and adds the rules `a2a-governed-denied` and `a2a-governed-allow`. It also has `integration_test.sh` and the `demo-a2a-governed-e2e` workflow. The workflow builds `cap-a2a-bridge` and the example worker from cordum-io/cap at pinned commit `3216b280`, then runs them on the host against the default compose stack, with TLS on HTTP, NATS and Redis.
- The test asserts four outcomes. An allowed A2A turn ends `INPUT_REQUIRED`, and its resume ends `COMPLETED`. Each of those jobs is `SUCCEEDED`, with an `ALLOW` decision by `a2a-governed-allow`. A turn on the denied topic ends `REJECTED`, and its job is `DENIED` by `a2a-governed-denied` and never dispatched. On success it prints `A2A GOVERNED DEMO OK` once.
- Compat profile only. Cordum admits the bridge's raw, unsigned `sys.job.submit` only while handshake is `off` or `warn`, so the bridge and the worker run with `CAP_A2A_DEV_UNSIGNED=1`. The A2A result does not reflect Cordum's output-safety verdict. `demo/a2a-governed/README.md` lists the limitations.
- `tools/scripts/workflow_credential_guard.py` adds an inventory row for the new workflow and its three generated credentials.

### Changed

- The eight required checks also run on `merge_group` events, with OpenAPI
  Validate comparing each group against its base commit. No check's content
  changed; enabling the merge queue remains a maintainer change to the Main
  ruleset (task-fd34e921).

### Security

- With `CORDUM_SDK_HANDSHAKE=warn` or `enforce`, the gateway's heartbeat,
  DLQ and event-stream subscriptions check packet session or service tokens.
  Warn mode still admits packets without a token. DLQ and output-policy audit
  publishers attach their service token; relayed stream events carry no credential.
  Set `CORDUM_SDK_HANDSHAKE` and `CORDUM_HEARTBEAT_MODE` identically on the
  gateway and scheduler (as in Docker Compose, Helm and the production K8s overlay).

- The workflow engine's accepted-result consumer checks the scheduler service
  token at `bus.PublishedAt` when JetStream delivery metadata is present,
  otherwise at receive time.

- The audit consumer checks publisher service tokens at `bus.PublishedAt`
  when JetStream delivery metadata is present, otherwise at receive time.

- Gateway and scheduler NATS audit publishers attach a control-plane service
  token (`servicetoken`, type `cordum-service`, subjects `api-gateway` and
  `cordum-scheduler`) to events on `sys.audit.export` when
  `CORDUM_POLICY_SIGNING_KEY`, `CORDUM_POLICY_SIGNING_KEY_PATH`, or
  `CORDUM_POLICY_DEV_SIGNING_SEED` is configured. With `CORDUM_ENV=production`
  and `AUDIT_TRANSPORT=nats`, the gateway requires that key when the NATS audit
  pipeline is enabled.

- MCP gateway: the Edge session that `POST /api/v1/mcp/gateway/clients/connect`
  creates, and its events, record only the principal a credential vouches
  for. A principal named only by the `X-Principal-Id` header is no longer
  recorded as their `principal_id` (task-a4604f76).

- Agent identities: an agent can no longer exempt its own mutating MCP calls from human approval. `POST /api/v1/agents` and `PUT /api/v1/agents/{id}` answer 403 `AGENT_SELF_PREAPPROVAL_DENIED` when the caller's own principal would set `preapproved_mutating_tools` on the identity it is linked to, or link itself (`agent_id`) to an identity that has or gets such tools. Another admin can still grant them (task-2f34e241).
- Edge: `cordumctl edge managed-settings verify` now applies generate's
  secret-pattern check to the trusted and configured MCP gateway URLs, so a
  credential such as `access_token=` or `api_key=` in the query string fails
  verification as it already failed generation (task-c0c679b6).
- Edge: the session sweeper keeps sessions under legal hold. Before each
  deletion it checks the tenant's audit legal hold, and it keeps the
  expired sessions, executions and events of a tenant under an active hold
  or whose hold check fails. If the gateway's legal hold store fails to
  start, Edge session retention deletes nothing until the gateway restarts
  (task-eab83dcc).

- Edge: retention cleanup commits each page of an expired session, including
  the pages of a background continuation, in one Redis transaction that
  watches and reads the tenant's audit legal hold, so once a legal hold is
  created no more of that tenant's sessions are deleted. A page whose hold
  cannot be read, or changes before it commits, is kept until a later sweep
  and counted in `cordum_edge_fail_closed_total`. On Redis Cluster
  deployments the transaction cannot span hash slots, so Edge session
  retention is paused there until legal holds support Redis Cluster
  (task-6f8621c4).

- Gateway: a stored `mcp.enabled`, `mcp.transport` or `mcp.policy_gate_enabled`
  key now blocks its `CORDUM_MCP_*` env default even when the gateway cannot
  read the value (null, a number, an unknown string, or an `mcp` value that is
  not an object). An unreadable `mcp.enabled` keeps MCP disabled, an unreadable
  `mcp.policy_gate_enabled` turns the policy gate on, and a stored empty
  `mcp.transport` keeps the default transport (task-9127e6e8).

- `cordumctl policy resign` skips bundle IDs the API cannot address without changing their identity, continues past them under `--all`, and reports the ID returned by the gateway (task-64199d9b).
- Policy: toggling an output rule (`PUT /api/v1/policy/output/rules/{id}`)
  re-signs the bundle that holds the rule only when its stored content
  verifies against its stored signature and the policy trust store. Under
  the enforce signature mode an unverified bundle is refused with 409
  `POLICY_SIGNING_REQUIRED` and nothing is written; re-sign it with
  `cordumctl policy resign --bundle <id>` or reinstall its pack. In warn or
  off mode the bundle is re-signed only when its stored content verifies and
  a policy signing key loads; otherwise the toggled content is stored
  unsigned and any stale signature is removed. The audit entry names the
  bundle and the new signature's key id and hash (task-90788e98).

- MCP: `tools/call` refuses arguments that repeat an object key, at any
  depth, with JSON-RPC -32602 `invalid params`, before the policy check and
  any approval. A tool therefore runs only with the argument values that
  were checked and bound by the approval hash. Clients must send each key
  once (task-891fcef5).

- MCP approvals: the approval args hash keeps string whitespace, empty
  values and nulls; only JSON formatting and key order are canonical. An
  approval therefore matches only a call that sends the same argument
  values. A pending approval whose arguments held such values must be
  approved again after the upgrade (task-6a6c26d5).

- MCP gateway: an invariant floor deny is answered like an action-gate deny
  (an `isError` result, audited as deny) instead of JSON-RPC `-32603` with
  decision=allow (#492, task-5244dea7).

- MCP gateway: invariants also run on `tools/call` forwarded to a fronted
  upstream, with `mcp.policy_gate_enabled` on or off. `deny_servers` and
  `allow_servers` match the upstream's name (#492, task-d41ed620).

- Gateway: approvals and job detail take a job's workflow link from the
  engine-set `WorkflowId` (#492, task-ab587c37).

- Scheduler: the Safety Kernel check and the saga take a job's workflow link
  from the engine-set `WorkflowId` (#492, task-cb754b80).

- MCP gateway: invariants run on every built-in `tools/call`, not only on
  approval-gated tools, with `mcp.policy_gate_enabled` on or off
  (#492, task-950b90b1).

- Gateway: job submit over HTTP, gRPC and MCP drops client workflow-context
  labels (`workflow_id`, `run_id`, `step_id`, `workflow`, `workflow_run_id`
  and `workflow.*`), and a workflow step's `route_labels` can't set them
  (#492, task-849e359b).

- Gateway: a `block` invariant, like every invariant whose decision is not
  allow-class (`config.IsAllowClassDecision`), now denies at the MCP gate,
  and `policybundles.ApplyInvariants` prepends it like `deny`, so a tenant
  allow for the same jobs no longer wins over it (#492, task-780cf46a).

- Edge: ConfigChange denies no longer emit an invalid `hookSpecificOutput`.
  The hook prints only the documented top-level `decision` and `reason`
  (#492, task-8cb78a96).

- Edge: a broken `cordum-hook` now blocks. Fail-closed sessions (every mode
  except observe) and the managed template set `"onFailure": "block"` on
  `PreToolUse`, `UserPromptSubmit` and `ConfigChange`, which needs Claude Code
  v2.1.295 or later. The managed MCP allowlist matches the Cordum MCP gateway
  by `serverUrl` instead of `serverName` (#492, task-514d2456).

- When HMAC is enabled, compliance exports (`GET /api/v1/audit/export`) check
  event HMAC tags with the server key, as `/api/v1/audit/verify` does, so an
  event whose tag does not verify makes the export's chain verification
  compromised (#492, task-e8ceef5d).
- Safety Kernel: `block`, and every alias `normalizeDecision` maps to deny, is
  now deny-class. In the Safety Kernel and its GlobalPolicy view, a `block`
  invariant, like every invariant whose decision is not allow-class
  (`config.IsAllowClassDecision`), is prepended like `deny`, so it beats a
  tenant allow for the same jobs (#492, task-2521c8f2).

- Safety Kernel: `label_threshold` resolves an unreadable label value
  restrictively. A value that does not parse as a number makes a `deny`,
  `require_approval` or `throttle` rule match and an `allow` or
  `allow_with_constraints` rule not match (#492, task-ad7ba6ce).

- Gateway: job submit over HTTP, gRPC and MCP drops client `approval_*`,
  `gate_type`, `cordum.bus_msg_id` and `policy.attachment_id` labels and logs
  the dropped keys, and a workflow step's `route_labels` can't set them. gRPC
  `SubmitJob` rejects `_governance.*` and `_ma.*` labels with
  `InvalidArgument`, as HTTP submit answers 400 (#492, task-5e03cb28).

- Scheduler: the reconciler's approval auto-repair requires the job's stored
  approval record; a legacy label-only approval also needs its recorded
  approver (`approval_by`) (#492, task-211fb5da).

- Scheduler and gateway: the approval repair loop no longer re-approves a job
  whose approval snapshot changed; it waits for a fresh human decision.
  Approve answers `already_approved` only from the stored approval record
  (#492, task-4c3bb574).

- Scheduler: the approval fast path and the pending replayer require the job's
  stored approval record (decision `approve` plus `approval_by`, written only
  by the approve and repair paths) on top of the job-hash and snapshot binding
  (#492, task-d0b0f0ce).

- Upgrade note, production signed-content enforcement. In the production
  profile (`CORDUM_ENV=production` or `CORDUM_PRODUCTION=true`) with no
  override, the safety kernel activates config-store policy only when its
  signature verifies, and the gateway refuses unsigned packs and stores signed
  pack policy fragments.
  - `deploy/k8s/production`, and any deployment with `CORDUM_ENV=production`
    and no explicit override, now refuses unsigned packs.
  - The packs in the official catalog are not yet signed. Until they are,
    production refuses them unless `CORDUM_GATEWAY_PACK_STRICT=false` is set.
    That override restores the previous pack behavior, and the admin-only
    `signature_enforcement.packs.strict` field of `GET /api/v1/status`
    reports it.
  - `CORDUM_POLICY_STRICT=warn` explicitly restores the previous policy-store
    behavior.
  - A production gateway with no policy signing key boots, then refuses policy
    writes with 503 `POLICY_SIGNING_REQUIRED`. Configure a policy signing key
    whose public half the policy trust store holds
    (`CORDUM_POLICY_PUBLIC_KEY_<ID>`), or set an explicit
    `CORDUM_POLICY_STRICT=warn` to restore the previous write behavior.
  - Before upgrading, export the safety kernel's
    `CORDUM_POLICY_PUBLIC_KEY_<ID>` and run
    `cordumctl policy verify-store --gateway <url> --api-key <admin key>`.
    It exits 0 when the store is clean, 1 when it lists bundles that would be
    refused, and 2 on a configuration error. Against a gateway at v1.0.0 or
    older that has no policy document, it exits 2.
  - Re-sign the listed bundles that no pack owns with
    `cordumctl policy resign --bundle <id> [--bundle <id> ...]` or
    `cordumctl policy resign --all`. Both need an admin key, and the gateway
    needs a policy signing key its trust store holds.
  - Fix pack-owned policy fragments by reinstalling the pack.

- Policy signing upgrade tools: the safety kernel's boot check uses
  `policysign.ResolveMode`, reporting `enforce` in production when
  `CORDUM_POLICY_STRICT` is unset and refusing startup without a trusted
  `CORDUM_POLICY_PUBLIC_KEY_<ID>`. `cordumctl policy verify-store` lists unsigned,
  malformed, untrusted-key, stale-signature and bad-signature store bundles,
  reports pack reinstallation remedies, exits nonzero on refusals and writes
  nothing. `cordumctl policy resign --bundle <id>` (or explicit `--all`) signs
  current stored content through `POST /api/v1/policy/bundles/{id}/resign` using
  the gateway's trusted signing key. This admin-role action stores one audit
  entry per bundle, never runs automatically and refuses pack-owned fragments
  or a missing or untrusted signing key.

- Gateway: policy audit entries are stored independently of the client
  request's lifetime. A concurrent change to the audit log is retried, and an
  entry that still cannot be stored is logged at ERROR. Policy writes that need
  an atomic audit record can commit the policy document and its audit entry in
  one Redis transaction. A co-located audit document keeps both keys in one
  Redis Cluster slot, and the policy audit API (`GET /api/v1/policy/audit`)
  returns entries from both audit documents.

- Gateway: velocity-rule create and update, and the output-rule enable toggle,
  store their policy bundle with a signature from the configured policy signing
  key (`CORDUM_POLICY_SIGNING_KEY`). When the policy store's signature mode is
  enforce, these writes are refused before any change with 503
  `POLICY_SIGNING_REQUIRED` unless a signing key whose public half the policy
  trust store holds (`CORDUM_POLICY_PUBLIC_KEY_<ID>`) is configured. Enforce
  means `policysign.ResolveMode` resolves enforce (for example the production
  profile with `CORDUM_POLICY_STRICT` unset, or an explicit `enforce`) or the
  value is unrecognised. Under an explicit `CORDUM_POLICY_STRICT=warn` or `off`,
  a write that cannot be signed with a trusted key still proceeds, with a
  warning. The gateway's boot-time move of legacy policy bundles from
  `system/default` to `system/policy` never signs content. Under enforce it moves
  them only when every legacy bundle with content already carries a signature
  that verifies under the policy trust store; otherwise it moves nothing and
  refuses to start with `policy.legacy_migration_unverified`, the count, and the
  re-sign steps in `docs/deployment/policy-signing.md`.

- Job submit and delegation token issue fail closed when the agent identity
  store cannot be read (task-7ded46ca). HTTP job submit and gRPC `SubmitJob`
  return 503 / `Unavailable` with a generic message when the worker-link lookup
  for the submit's principal fails, before the policy check, job persistence
  and publish. Before, the failure was read as "no linked agent": the policy
  check and the audit trail ran without the agent, so a deny or approval rule
  keyed on that agent did not apply. Delegation issue by a non-admin caller
  returns 503 and audits outcome `error` instead of a 403 `denied`. An absent
  or dangling link and an empty principal behave as before. This was
  CodeRabbit's finding on #570.

#### core/controlplane/gateway — production pack trust (2026-11-13, task-a9787d2f)
- In the production profile (`CORDUM_ENV=production` or `CORDUM_PRODUCTION=true`),
  upload and marketplace installs default to requiring a pack signature verified
  against a trusted publisher key. With no trusted publisher key, every pack is
  refused. The development profile is unchanged.
- Explicit downgrade: `CORDUM_GATEWAY_PACK_STRICT=false` or Redis
  `cfg:packs:strict_mode=false` disables pack enforcement unless either setting
  is explicitly true. The gateway logs the downgrade at startup and on every
  unsigned install. The release compose sets this downgrade until official packs
  are signed; production deployments without an override remain strict.
- Pack policy fragments are signed with the configured usable policy signing key.
  Enforced policy-store mode refuses an install before any write when its fragment
  cannot be signed under the policy trust store (`pack.policy_unsigned`). An
  undetermined mode is enforced. Explicit `CORDUM_POLICY_STRICT=warn` or `off`
  permits unsigned storage with a warning when no usable signing key is available.

- Safety kernel: one signature rule now covers every policy source (file, URL
  and config store), and `policysign.ResolveMode` exposes it. In the production
  profile (`CORDUM_ENV=production` or `CORDUM_PRODUCTION=true`) with
  `CORDUM_POLICY_STRICT` unset, a config-store policy bundle becomes active only
  when its signature verifies against the policy trust store
  (`CORDUM_POLICY_PUBLIC_KEY_<ID>`); a refused bundle leaves the active policy in
  place. With `CORDUM_POLICY_STRICT` unset, `SAFETY_POLICY_SIGNATURE_REQUIRED=true`
  also enforces for every source. Signature metadata with a missing or
  unsupported algorithm, or a missing, undecodable or wrong-length value, is
  refused as malformed for every source. An explicit `CORDUM_POLICY_STRICT` still
  wins: `warn` logs signature failures and keeps loading, and `off` skips
  verification. The development profile is unchanged.

#### core/controlplane/gateway — Edge LLM and runtime ingest accept only an authenticated proxy or collector identity (2026-11-13, task-3b633938)

- **Behavior change** for `POST /api/v1/edge/llm/events` and
  `POST /api/v1/edge/runtime/events`. The LLM proxy or runtime collector
  identity now comes only from an authenticated principal. A principal named
  only by the `X-Principal-Id` header is refused with 403, like a missing
  one, in every profile, and nothing is ingested. Callers notice this where
  the header is read as a principal: development, and production with
  `CORDUM_ALLOW_HEADER_PRINCIPAL=true`. Principals bound by an API key, a
  session, or JWT/OIDC ingest as before.
- Migration: authenticate each proxy and collector with a static API key
  bound to its principal (`principal_id` in `CORDUM_API_KEYS`, equal to its
  `source.source_id`), or with a session or OIDC login. Managed API keys
  carry no principal and cannot name one.

#### core/controlplane/gateway — copilot session detail is returned only to its authenticated owner (2026-11-13, task-3b633938)

- **Behavior change** for `GET /api/v1/copilot/sessions/{sessionId}`. The
  session owner now comes only from an authenticated principal. A principal
  named only by the `X-Principal-Id` header gets 401 and no session data, in
  every profile. Callers notice this where the header is read as a
  principal: development, and production with
  `CORDUM_ALLOW_HEADER_PRINCIPAL=true`. Principals bound by an API key, a
  session, or JWT/OIDC read their own sessions as before.
- Migration: sign in to the dashboard with a session or OIDC login, or use a
  static API key bound to the owning principal.

#### core/controlplane/gateway — delegation tokens are issued only to an authenticated caller's linked agent (2026-11-14, task-fe3faf16)

- **Behavior change.** A non-admin caller of
  `POST /api/v1/agents/{id}/delegate` must be authenticated as the worker
  linked to the delegating agent.
- A principal named only by the `X-Principal-Id` header no longer identifies
  that worker, in any profile: the request gets 403 and a denied
  `delegation.issue` audit event, and no token is issued.
- Admin callers are unchanged.
- `Migration:` managed API keys carry no principal, so a managed key with only
  an operator or write scope can no longer issue delegation tokens. Issue them
  with an admin credential, or with a session or OIDC login whose principal is
  the linked worker.

#### core/controlplane/gateway — Edge approvals use only an authenticated principal for access and resolver identity (2026-11-14, task-fe3faf16)

- **Behavior change.** A principal named only by `X-Principal-Id` (an unbound
  static or managed API key) is no longer the caller's own principal for Edge
  approvals. A user or viewer caller without an authenticated principal lists
  no approvals and gets 404 for a single approval and for `POST .../wait`.
  Admin and operator callers still see every approval in the tenant.
- When such a caller approves or rejects, `resolver_id` and `resolved_by`
  record the API key identity and role, not the header value. A caller whose
  `X-Principal-Id` matches the requester is still refused as self-approval.
- `Migration:` give each approver, and each `cordum-agentd` that waits on
  approvals with a user or viewer key, a credential that carries its
  principal: a static API key with `principal_id` in `CORDUM_API_KEYS`, or a
  session or OIDC login.

#### core/controlplane/gateway — Edge session ownership binds to the authenticated key (2026-11-15, task-cf94ebba)

- **Behavior change** for `POST /api/v1/edge/sessions` and
  `POST /api/v1/edge/evaluate`. A session's `principal_id`, its owner, now
  comes only from an authenticated principal: a static API key bound to a
  `principal_id`, a session, or a JWT/OIDC login. Evaluate on a session that
  has a `principal_id` accepts only a caller authenticated as that principal.
- A credential with no bound principal, such as an unbound static API key or
  a managed API key, creates a session with an empty `principal_id`, and the
  name it sends in `X-Principal-Id` is kept as `principal_display_name`
  unless the request sets one. Such sessions no longer match
  `GET /api/v1/edge/sessions?principal_id=`. Callers notice this where the
  header is read as a principal: development, and production with
  `CORDUM_ALLOW_HEADER_PRINCIPAL=true`.
- The dashboard's Edge sessions list, its search and the session detail page
  show `principal_display_name` when a session has no `principal_id`, and
  the detail page marks it as a display name (task-b5d2cde2).
- `Migration:` a session that such a credential created before this change
  keeps the header name as its `principal_id`, so evaluate refuses it with
  403; start a new session. To own sessions and list them by principal, use
  a static API key with a `principal_id` in `CORDUM_API_KEYS`, or a session
  or OIDC login.

#### Header-asserted principals never authorize a job's agent identity (2026-11-13, task-850216cf)

- **Behavior change** for job submit, in every profile. A principal taken
  from the `X-Principal-Id` header or `x-principal-id` gRPC metadata is
  caller-asserted: it is still recorded for attribution, but it never
  authorizes a client `labels.agent_id`. Such a submit is refused (HTTP 403,
  gRPC `PermissionDenied`) before the policy check and publish, and gRPC
  `SubmitJob` infers no agent for it. Principals bound by an API key, a
  session, or JWT/OIDC bind as before.
- **Production default change.** Managed API keys now ignore
  `X-Principal-Id` in the production profile, as static keys do, unless
  `CORDUM_ALLOW_HEADER_PRINCIPAL=true`. When that flag is set in production,
  the gateway logs a startup warning naming it.
- Migration: callers that send `labels.agent_id` authenticate as the worker,
  with a worker credential (an API key bound to the worker principal), a
  session, OIDC or a delegation token. Production dashboard or edge
  deployments that sent `X-Principal-Id` with a managed key move to a session
  or OIDC login or a principal-bound key, or set
  `CORDUM_ALLOW_HEADER_PRINCIPAL=true` for attribution only.

#### core/controlplane/gateway — job submit infers an agent only from the authenticated principal (2026-11-14, task-491f974b)

- **Behavior change** for job submit on HTTP and gRPC, in every profile. A
  submit without `labels.agent_id` gets the agent linked to its principal
  only when that principal is authenticated (by an API key bound to it, a
  session, or JWT/OIDC) and the job is attributed to it.
- A principal named by the request (`principal_id` in the HTTP body or the
  gRPC request, or the `X-Principal-Id` header) never selects a worker link.
  Such a job carries no inferred `agent_id`, so policy rules keyed on that
  agent no longer match it, and allow rules fail closed. A
  `delegation_audience_agent_id` override on such a submit now requires the
  `delegation.impersonate` permission.
- This is a behavior change for static API keys whose callers name a
  `principal_id`.
- Migration: authenticate as the worker with a worker credential (an API key
  bound to the worker principal), a session or an OIDC login, or use a
  delegation token.

#### core/controlplane/gateway — HTTP MCP trace parents and fronted upstreams act only for an authenticated, bound caller (2026-11-14, task-d78b4830)

- The Edge session and execution that the gateway creates for an HTTP MCP
  session are owned by the authenticated principal. A principal named only by
  the `X-Principal-Id` header owns neither and is kept as the
  `asserted_principal_id` label for attribution.
- A fronted MCP upstream serves only a caller with an active bound agent
  identity, like the built-in tool registry. With no identity, or a suspended
  or revoked binding, `tools/list` is empty and `tools/call` is refused with
  `-32098` `no_identity` before the upstream is called, whether
  `mcp.policy_gate_enabled` is off or on.

#### core/controlplane/gateway — MCP requests take identity only from an authenticated principal (2026-11-14, task-e3562f91)

- **Behavior change** for HTTP MCP clients (`/mcp/sse` and `/mcp/message`).
  The agent identity, and the principal that MCP approvals and the policy
  gate use, now come only from an authenticated principal. A principal named
  only by the `X-Principal-Id` header resolves no agent identity, in every
  profile: `tools/list` is empty and `tools/call` is refused with `-32098`
  `no_identity`, so no approval is requested for it. Callers notice this
  where the header is read as a principal: development, and production with
  `CORDUM_ALLOW_HEADER_PRINCIPAL=true`. Principals bound by an API key, a
  session, or JWT/OIDC resolve their identity as before.
- The self-approval check still compares the approver with the requesting
  API key and any principal the request named, so a header principal can
  only make it refuse more.
- Migration: give each MCP client a credential that carries the principal
  linked to its agent identity: a static API key with `principal_id` in
  `CORDUM_API_KEYS`, or a session or OIDC login. Managed API keys carry no
  principal and cannot bind an MCP client.

#### core/mcp, core/controlplane/gateway — MCP HTTP/SSE sessions are bound to the caller that opened them (2026-11-14, task-2ec67dc4)

- **Behavior change** for HTTP MCP clients: a `/mcp/message` with an unknown
  or foreign session id gets HTTP 404 with JSON-RPC error `-32001`
  (`session not found`); reconnect to `/mcp/sse` for a new id. The SSE stream
  and its POSTs must use the same tenant, credential and principal.
- The gateway uses a client-supplied session id for Edge trace parents and
  call metadata only after the transport confirms that the caller owns the
  session. See the `/mcp/sse` notes in `docs/mcp-server.md`.

#### MCP `X-Agent-Id` can only confirm the principal-bound agent identity (2026-10-26, task-eb2d6f28)

- **Behavior change** for MCP clients that select an agent identity with the
  `X-Agent-Id` header. HTTP MCP requests now run as the agent identity linked
  to the authenticated principal in the request tenant. No header, or a header
  equal to that identity's `id`, resolves to it. Any other header value, an
  unlinked principal, or a link to another tenant resolves to no identity:
  `tools/list` is empty and `tools/call` is refused with `-32098`
  `no_identity`, with `mcp.policy_gate_enabled` on or off (task-f6d83860).
- Approval records, preapproval checks, policy-gate call metadata and Edge
  trace labels now carry the bound identity `id` (empty when there is none),
  never the header value. The principal no longer stands in for a missing
  agent ID, and the header no longer stands in for a missing principal.
- Why: any caller in a tenant could previously act as any agent identity in
  that tenant, including its `allowed_tools` and `preapproved_mutating_tools`,
  by naming it in the header.
- Migration: link each MCP client's principal to its identity
  (`POST /api/v1/agents` with `"agent_id": "<principal id>"`, or a worker
  credential with `agent_id`), then send the bound `id` in `X-Agent-Id` or drop
  the header. See "Agent identity binding" in `docs/mcp-server.md`.

#### core/controlplane/gateway — production gateways hold destructive MCP calls when the session-taint lookup fails (2026-11-13, task-dddb761f)

- **Production default change.** With `mcp.policy_gate_enabled=true` and
  `CORDUM_MCP_TAINT_FAILCLOSED_DESTRUCTIVE` unset, a gateway running with
  `CORDUM_ENV=production` or `prod`, or `CORDUM_PRODUCTION=true`, now fails
  closed: a destructive MCP call (by default a tool matching `*delete*`,
  `*remove*` or `*archive*`, or GraphQL arguments carrying such a mutation)
  whose session-taint lookup fails is held for Edge approval
  (`REQUIRE_HUMAN`, `taint_lookup_unavailable_failclosed`) instead of
  running. Dev and demo profiles keep the fail-open default. An explicit
  `true` or `false` always wins, and an unrecognized value falls back to the
  profile default with a warning.
- **Operational impact:** during a session-taint store outage, production
  holds every destructive MCP call for an Edge approval, for every identity,
  including scope-preapproved CI bots. Scope preapproval does not waive this
  hold. To keep the previous fail-open behavior, set
  `CORDUM_MCP_TAINT_FAILCLOSED_DESTRUCTIVE=false`.
- The gateway now reads the flag through
  `actiongates.ResolveFailClosedDestructiveOnTaintLookupError`, which had no
  caller, and its own default-off parser is removed. A tainted destructive
  call is still denied in every profile, and the safety kernel is unchanged.

#### Integration batch 2 review fixes (2026-11-13, #579)

- `GET /api/v1/status` caches its response per caller role and tenant. A
  cached entry is served only to the role and tenant it was built for, so
  admin-only infrastructure fields and per-tenant pipeline counts stay with
  their audience. The cache holds at most 256 entries.
- The gateway's pack strict-mode resolver no longer caches a failed Redis read.
  The failing call still returns the default, but the next call reads Redis
  again. An unset key is still cached for the TTL.
- The workflow credential scanner carries tracing from a `bash -i --rcfile`
  (or `--init-file`) rcfile into the program or script that shell runs. An
  rcfile that leaves `set -x` on makes later credential registrations count
  as used before registration.
- An MCP call that policy allows but the invariant floor refuses now closes its
  allowed `mcp.tool.pre` event with a blocked `mcp.tool.failed` event, as a
  policy deny does, so the Edge event stream never keeps an allowed call with
  no outcome.

#### Scheduler input outage exceptions use named topic scopes (2026-11-13, task-7803f261)

- `scheduler.input_fail_mode=open` admits only topics named in
  `scheduler.input_fail_open_scope`, a system- or tenant-level list such as
  `[{"rule":"reports-read","topics":["job.reports.read"]}]`. Topics match exactly;
  a tenant list replaces the system list, and approval-gate subjects are excluded.
- Errors after a kernel answer, including a failed decision-record write, requeue
  the job in both input modes. A kernel decision returned at the check deadline is kept.
- The `safety.bypass_admit` audit event carries `scope_rule`, and
  `cordum_scheduler_input_fail_open_total` gains a `scope_rule` label alongside `topic`.
- The scheduler publishes its audit events on `sys.audit.export`. A gateway with
  an active exporter and `AUDIT_TRANSPORT=nats` exports events when it consumes that subject.
- **Upgrade:** deployments using `input_fail_mode=open` must add `input_fail_open_scope`
  with the topics they class as low risk. Without a scope, open mode requeues every job
  while the kernel is unavailable.

#### Scheduler fail-open admission reads one config snapshot (2026-11-13, task-5ef67585)

- A tenant whose fail-mode config has not loaded is requeued instead of inheriting
  the system fail-open scope. The lookup starts a background refresh, and the
  tenant's jobs are decided once its config has loaded.
- Each fail-open decision takes the input mode and scope from one configuration:
  the tenant's effective config as last loaded (system and tenant settings merged)
  when either key is present in it, otherwise the current system config. A present
  mode other than `open`, including an empty, null or non-string value, is closed.
  A reload publishes the system mode and scope together, and removing
  `scheduler.input_fail_mode` or `scheduler.input_fail_open_scope` from the system
  config now publishes that key's default (closed mode, no topics) instead of
  keeping the previous value.

- `tools/scripts/install.sh` and `install.ps1` verify `SHA256SUMS.sigstore.json`,
  a keyless Sigstore signature, with cosign before checking checksums and
  installing binaries. `verify-blob` pins the identity to `release.yml` at a
  `v<semver>` tag of `cordum-io/cordum`, with the GitHub Actions OIDC issuer.
  Missing cosign is refused unless `--insecure-allow-missing-cosign` /
  `-InsecureAllowMissingCosign` is passed; that flag logs a
  `binary-signature-unverified` audit event and still enforces checksums.
  (PR2-03, task-83a43ecf)

- The binary release workflow signs `SHA256SUMS` keylessly with GitHub OIDC and
  Sigstore: `release.yml` job `sign-manifest` runs `cosign sign-blob` and writes
  `SHA256SUMS.sigstore.json`. Before the upload, the same job runs
  `tools/scripts/install.sh` on the release, which checks the signature and
  every checksum, and requires it to refuse a copy with one changed byte.
  `publish-binaries` in `docker.yml` requires `SHA256SUMS.sigstore.json` on the
  canonical repository and publishes it with the binaries; `SHA256SUMS.asc`
  stays optional. A `release-dry-run/**` run shows this end to end; no tagged
  release has used it yet. (PR2-03-PIPELINE, task-182f2cd5)

- HTTP job submit (task-ed8bd5e2): a client `labels.agent_id` is honored only when the request's principal is the authenticated principal; naming another worker's `principal_id` to validate the label is now refused with 403 before the policy check, matching gRPC SubmitJob. Requests without the label are unchanged.

- MCP invariants match `deny_servers` against both the serving registry's
  effective `ApprovalScope` (including runtime `mcp_policy` overrides) and the
  MCP server name (`cordum.builtin` or a fronted upstream's name). The floor
  applies at action-gate approval mint, `_approval_ref` resume, and every
  policy-gate ALLOW, including tools without `RequiresApproval` that previously
  skipped it. The action-gate handoff previously matched by tool name only;
  invariant lookups now read only the policy config document (task-b81f0840;
  PR #541 review thread).

- Release images move off Alpine 3.21, which alpinelinux.org/releases.json lists
  as end-of-life on 2026-11-01. The control-plane and `demo-quickstart-worker`
  runtime stages use `alpine:3.24`, and the dashboard uses
  `nginxinc/nginx-unprivileged:1.30-alpine3.24` (was `1.27-alpine`, which is on
  Alpine 3.21). Every runtime stage still runs `apk upgrade --no-cache`;
  builder stages are unchanged.

- Non-release images also move off end-of-life Alpine 3.19, 3.20 and 3.21 to
  `alpine:3.24`, the branch the release images use: the seven
  `validate-secrets` init containers in `deploy/k8s/base.yaml`, and the runtime
  stages of `Dockerfile.localcap`, `demo/mock-bank` and the Go example workers
  (`demo-guardrails`, `hello-worker-go`, `multi-topic-worker-go`). The init
  scripts, builder stages and Helm chart are unchanged (task-7abb1816).

#### core/controlplane/gateway — gateway worker-link readers resolve within the request tenant (2026-11-11, task-283f2317)

- `POST /api/v1/agents`: the `agent_id` worker-conflict check (409 `AGENT_WORKER_CONFLICT`) now considers only the caller's tenant. Another tenant's link for the same worker ID neither blocks registration nor reveals that it exists.
- HTTP and gRPC job submit, `POST /api/v1/agents/{id}/delegate`, the agent GET worker-id fallback, worker-credential proof preservation and MCP principal-fallback identity resolution now look up the worker link in the request tenant. A principal whose only link points at another tenant's agent gets no auth-derived `agent_id`: on HTTP job submit, a client `labels.agent_id` is refused with 403; it also fails the non-admin delegation principal check with 403.
- Slice 2 of 3 of task-c1effd5b. Writers still write the legacy global key, so registering the same worker ID in a second tenant still replaces the first tenant's link. That tenant's readers then resolve nothing (fail closed) until the capstone moves writers to per-tenant links.

#### Worker→agent identity links are tenant-qualified (2026-11-11, task-c1effd5b)

- Worker and principal links to agent identities now live per tenant, in the Redis hash `agent:worker-links:<tenant>`.
- Another tenant's agent registration (`POST /api/v1/agents` with `agent_id`), or its worker-credential issue, rotate or revoke for the same worker or principal ID, can no longer replace or delete a tenant's link, so it no longer changes that tenant's MCP identity binding. This was CodeRabbit's outside-diff finding on #490, and it removes the interim limitation noted in the task-283f2317 entry above.
- Pre-existing global `agent:by-worker:<worker>` links keep resolving for the tenant that owns the linked agent, and that tenant's next unlink retires them. Nothing writes them any more.
- Go API: `AgentIdentityStore.GetByWorkerID` is removed (use `GetByWorkerIDForTenant`); `UnlinkWorker` takes the tenant ID; `LinkWorker` rejects unknown or untenanted agents.
- gRPC `SubmitJob` now binds `labels.agent_id` the same way HTTP job submit does. A client `agent_id` that differs from the agent linked to the principal in the request tenant, that is sent with no link, or whose principal comes from the request's `principal_id` instead of the authenticated identity, is refused with `PermissionDenied` before the policy check. Before this change, the label went unchecked into the policy check and the audit trail. This was CodeRabbit's finding on #537.
- With `labels.agent_id` omitted, gRPC `SubmitJob` now infers the linked agent only for the authenticated principal. A request with no authenticated principal (no auth context, or a credential without a principal ID) that names a worker in `principal_id` gets no `agent_id`. Before this change, outside the production profile, it got that worker's linked agent in the policy check and the audit trail. This was CodeRabbit's finding on #548.
- Slices: task-76c90c6e, task-283f2317.

#### TypeScript SDK — dev-only minimatch advisory GHSA-g3hv-75wg-m249 (2026-11-11, task-f09d31be)

- Scope `minimatch` overrides to `@typescript-eslint/typescript-estree` and `@ts-morph/common`, using `^11.0.1` while both parents still require the vulnerable 10.x line. Remove these overrides when both parents support the patched line. This changes SDK development tooling, not the published SDK runtime.

#### dashboard — dev-only minimatch advisory GHSA-g3hv-75wg-m249 (2026-11-11, task-3c2704b3)

- `dashboard/package.json` overrides `minimatch@^10.0.0` to `^11.0.1`, in `pnpm.overrides` and in the npm `overrides` mirror. No minimatch 10.x release carries the fix. eslint, `@eslint/config-array` and `@typescript-eslint/typescript-estree` still declare `^10`, and they call only `Minimatch#match` and `minimatch()`, which 11.x keeps.
- typedoc, typedoc-plugin-coverage and typedoc-plugin-markdown are removed from the install with pnpm `-` overrides. typedoc 0.28 calls `Minimatch#matchOne`, which 11.x removed. orval 8.31.0 loads typedoc only for its `docs` output, which the dashboard does not configure. Until typedoc supports minimatch 11, enabling that output fails at import. orval stays at 8.31.0.

#### Service client certificate requirement (2026-11-16, task-66bee998)

- The Safety Kernel and Context Engine require and verify client certificates
  against their configured client CA before serving gRPC calls. Outside
  production, an unset client CA retains server-only TLS or plaintext behavior.

### Fixed

- MCP mutating-tools documentation distinguishes audit event types from
  path-dependent event counts and uses the emitted audit field names.

- Worker reads: a worker belongs to the tenant of its worker credential. For a
  caller without cross-tenant access, `GET /api/v1/workers` lists only that
  tenant's workers, `GET /api/v1/workers/{id}` and
  `GET /api/v1/workers/{id}/jobs` answer 404 for any other worker, and the jobs
  list holds only that tenant's jobs. A worker without a credential record is
  listed only to callers with cross-tenant access (task-fa19ec96).

- Mock-bank demo: `demo/mock-bank/integration_test.sh` issues worker
  credentials in the API key's tenant for `megacorp-transfer-agent-01` and
  `megacorp-transfer-agent-02` (`cordumctl worker credential create`, with
  the printed token discarded) before it waits for their heartbeats, so
  `GET /api/v1/workers` lists both agents. A rerun replaces both credentials.
  The demo's other workers stay without credentials (task-50828e1f).

- Test and demo scripts: `tools/scripts/e2e_test.sh` and
  `tools/scripts/demo_guardrails_run.sh` issue a worker credential in the API
  key's tenant for the worker each one starts (`hello-worker`,
  `demo-guardrails-worker`) before waiting for its heartbeat, so
  `GET /api/v1/workers` lists it. The token is discarded, and a rerun
  replaces the credential (task-e7d1fe1d).

- Production gate: before it starts or reuses the mock-bank fleet,
  `tools/scripts/production_gate.sh` issues a worker credential in the API
  key's tenant for each of the seven workers `demo/mock-bank/worker` starts,
  so its readiness check finds them in `GET /api/v1/workers`. Each token is
  discarded, and a new start replaces the credentials (task-729c47ac).

- Governed A2A demo: `demo/a2a-governed/integration_test.sh` issues a worker
  credential in the API key's tenant for `a2a-demo-worker` before it waits
  for the worker's heartbeat, so `GET /api/v1/workers` lists the worker and
  `GET /api/v1/workers/a2a-demo-worker/jobs` returns its jobs. The token is
  discarded, and a rerun replaces the credential (task-f1a5c71d).

- Workflow runs: `POST /api/v1/workflows/{id}/runs/{run_id}/cancel` reads the run's tenant before cancelling; a failed lookup returns `503`, and a run whose tenant cannot be read returns `404 run not found` to callers without cross-tenant access.

- Audit: submit, approve and reject audit events and spans name the agent in a job's `agent_id` label only when that agent belongs to the job's tenant; otherwise they carry the label's id with no name or risk tier.

- Approvals: when a job's tenant cannot be read, callers without cross-tenant
  access get `404 job not found` from `POST /api/v1/approvals/{job_id}/approve`,
  `/reject` and `/repair`, and a failed tenant lookup returns `503` from all
  three.
- Approvals: `POST /api/v1/approvals/{job_id}/approve` and `/reject` check the
  job's tenant before its state. A caller who may not access that tenant gets
  `403 tenant access denied` (`404 job not found` when the job's tenant cannot
  be read) for a job in any state, and no audit entry is written
  (task-c043017a).
- Jobs: when a job's tenant cannot be read, for example after its metadata
  expires (`JOB_META_TTL`, 7 days by default), callers without cross-tenant
  access get `404 job not found` from `GET /api/v1/jobs/{id}/decisions`,
  `POST /api/v1/jobs/{id}/cancel`, `DELETE /api/v1/dlq/{job_id}` and
  `POST /api/v1/dlq/{job_id}/retry` for that job, and `NOT_FOUND` from gRPC
  `GetJobStatus`. A failed tenant lookup returns `503` (gRPC `UNAVAILABLE`).
  The output entries of `GET /api/v1/policy/audit?type=output` and
  `GET /api/v1/policy/output/stats` include the job only for callers with
  cross-tenant access, who can read its decisions and status and delete its
  DLQ entry. The DLQ entry keeps its own expiry
  (`CORDUM_DLQ_ENTRY_TTL_DAYS`, 30 days by default) (task-e845f244).
- Workflow runs: `POST /api/v1/workflows/{id}/runs` stores each `Idempotency-Key`
  reservation per tenant and workflow, under `wf:run:idem:{hash}`. A key stored
  as `wf:run:idempotency:{key}` before this release still returns its run when
  the repeat comes from that run's tenant and workflow (task-0b797b4b).
- Config: `PUT` and `POST /api/v1/config` accept only the scopes `system`,
  `org`, `team`, `workflow` and `step`, the same set `GET /api/v1/config`
  accepts. Any other `scope` string gets 400 `CONFIG_REQUEST_INVALID`
  ("invalid scope"), and the config store is neither read nor written. The
  gateway reads its MCP argument-redaction rules from scope `gateway`; that
  scope is not written through this endpoint (task-13eb1d1e).
- Jobs: a submit whose idempotency key matches a legacy unscoped key
  (`job:idempotency:{key}`) reuses that key's job only when the job's stored
  tenant equals the caller's tenant. When the job's tenant cannot be read,
  for example after its metadata expires (`JOB_META_TTL`, 7 days by default),
  the submit is handled as a new job under the caller's tenant-scoped key
  (task-e9209d0e).

- Policy audit: each entry records a tenant: the job's tenant for job
  entries, otherwise the tenant of a caller without cross-tenant access.
  For callers without cross-tenant access, `GET /api/v1/policy/audit` lists
  only entries recorded for their own tenant. Entries recorded before this
  release carry no tenant and are listed only to callers with cross-tenant
  access (task-1dbaae72).

- `cordumctl governance tail` records a decision only from a `sys.audit.export` packet whose service token verifies as the audit export consumer requires: an `api-gateway` or `cordum-scheduler` token under the control-plane keys (`CORDUM_POLICY_PUBLIC_KEY_*`), or a publisher's token under its own `CORDUM_AUDIT_PUBLIC_KEY_*` key. The tail reads these keys from its environment, like the gateway. Other packets are counted as `refused` and write nothing (task-876183dc).

- In production mode, the scheduler applies the API gateway's cancel and
  approval-rejection job results, which carry no dispatch fence, and forwards
  them to the workflow engine. Any other result without a fence is dropped and
  logged as `no_dispatch_fence`.

- Delegation issuance: a parent-token tenant mismatch returns HTTP 400 with
  `DELEGATION_REQUEST_INVALID` and `tenant_mismatch` (task-9b21101b).

- The Python SDK's mypy target is now 3.10, the SDK's supported minimum. mypy
  no longer prints its "Python 3.9 is not supported" configuration warning
  (task-ec93b7c3).

- Policy output-rule toggles with no usable policy signing key (warn or off
  mode) now drop the bundle's previous signature instead of retaining one
  that no longer matches the changed content. The audit entry records that
  the bundle was stored unsigned (task-b75f9f8a).

- `cordumctl up --dev` seeds through an absolute CA path when the compose
  file is in another directory, and posts only the `mcp` config key so
  unrelated config edits are preserved (task-e49aae16).

- Data inventory: general `cfg:{scope}:{id}` config documents have their own
  entry, DI-C54, and DI-C05 now covers only the policy audit document. The
  inventory key scanner reads file-level values from top-level declarations
  only, so a local const or var no longer overrides one (task-4420e46c).

- `cordumctl pack install` no longer counts directories against the
  2,048-file pack limit. A pack with 2,048 regular files spread over
  subdirectories was refused before upload, although both the CLI and the
  gateway extractors accept it (task-d1935e3a).

- K8s restore runbooks: NATS restores run from a nats-box pod and remove each
  stream first, and `redis-operations.md` has a Redis "Restore From Backup"
  procedure. The old steps copied an RDB into a running pod, which Redis
  ignores with `appendonly yes` (#492, task-e01597ea).

- Kubernetes: `cordum-quota` now admits the production overlay. Its default
  install, with each HPA at minReplicas, sets about 20.7 CPU and 20.6Gi of
  limits, over the quota's 16 CPU and 16Gi, so ResourceQuota admission
  refused some of its pods. The quota is now 12 CPU and 16Gi of requests and
  48 CPU and 48Gi of limits, which also fits every HPA at maxReplicas plus
  the surge pods of a rolling update (task-de0abf3f).
- K8s: the production NATS backup CronJob failed on every run: natscli has no
  `--tlscacert`. It passes `--tlsca` (#492, task-81fe0880).

- K8s: the production NetworkPolicies blocked NATS and Redis peer traffic, the
  backup jobs, the Redis init Job, and the gateway and scheduler calls to the
  safety kernel. The jobs are labelled, and each of those flows has its own
  rule (#492, task-81fe0880).

- MCP approvals: VS Code `type:"http"` (session-less) callers can claim
  their approval on retry, and their prompt-injection taint now carries
  across POSTs. Two callers never share either (#492, task-dcd2a4fb).

- cordumctl reads and writes `.env` by Docker Compose's rules, so the CLI, `.env` and
  the Gateway agree on each credential. `.env` values lose an inline ` #` comment and
  take Compose's quoting, escapes and `${VAR}` interpolation, and the last definition
  of a key wins. `up --dev` quotes a credential it copies when Compose would otherwise
  read it differently, and a blank `CORDUM_API_KEY` or `REDIS_PASSWORD` exported in the
  shell no longer hides the `.env` value from Compose (#591 CodeRabbit r4580272519,
  r4580272522 and r4580272526; task-2dfac489).
- Python SDK: an error response whose body is not the `Error` schema, such as
  a proxy's HTML page or the nested `{"error": {...}}` envelope, now raises the
  typed `CordumError` subclass for its status instead of `KeyError` or
  `JSONDecodeError`. The client maps the status from the raw response before
  the generated parser reads the body (task-4458e689).

- Python SDK: `scripts/generate.sh` and `scripts/generate.ps1` run from a
  fresh virtualenv on Python 3.11 to 3.13. The `generator` extra pins
  openapi-python-client 0.21.7 and the packages that break or change its
  output, and the scripts fix `PYTHONHASHSEED` and run `ruff format`, so two
  runs give byte-identical output. The regenerated client gains the
  operations and fields added to the spec since #403, such as
  `resign_policy_bundle` and `UpdateAgentBody.agent_id`. The package now
  depends on `python-dateutil`, which the generated models import
  (task-e8e6840b).

- K8s: the production NATS cluster could not start: the `nats:2.10` image has
  no shell, and ordered startup stalled on pod 0 until JetStream had a meta
  leader. The flags are passed as args, and the pods start in parallel (#492,
  task-6654d7e5).

- K8s: the production Redis cluster never formed, because its init Job sent no
  password. Its bus listened on 10000, not 16379; Redis never got SIGTERM, so
  every stop ended in SIGKILL; and replicas never synced. Replication now runs
  over TLS with the client certificate and `masterauth` (#492, task-6654d7e5).

- K8s: the base Redis ran `--appendonly yes` on a read-only root filesystem
  with nothing mounted at `/data`. It now has an `emptyDir` there (#492,
  task-df8c78f8).

- cordumctl: `pack install` prints the generated worker token only when stdout
  is a terminal; otherwise it prints a note on stderr in its place. Pass
  `--worker-token-file <path>` to save the token to a file with mode 0600
  instead (task-e1c892cb).

- Quickstart: the ready banner no longer prints the first 8 characters of the API
  key, and on a GitHub Actions runner `quickstart.sh` registers the API key and
  Redis password it generates as log masks before their first use (task-d09113ce).

- K8s: `kubectl apply -k` works for the production and local overlays. There
  is a new `deploy/k8s/base/` kustomization, and the production NATS config is
  a patch (#492, task-023a084d).

- Helm: with TLS on, the dashboard nginx verifies the gateway certificate on
  `/api/v1/stream` too. A `gateway.service.httpPort` other than 8081 works, and
  `nats.auth.token` reaches the services instead of locking them out (#492,
  task-18cf3f3d).

- Helm: the default install shipped a broken dashboard: the browser was given
  the in-cluster gateway name as its API base. It now uses `/api/v1` through
  the dashboard nginx, and that nginx verifies the gateway certificate when TLS
  is on (#492, task-22fc92b7).

- Dashboard Copy URL: the K8s ingresses route `/mcp` (#492, task-4b713944).

- Dashboard Copy URL: it now copies a URL that works. In compose it is
  `http://localhost:8082/mcp/sse`, through a new SSE-safe `/mcp/` location in
  the dashboard nginx (#492, task-b60c84c4).

- Dashboard tiles: the MCP Port and "Auth required" tiles showed settings the
  gateway never reads; both are removed, and the settings hook no longer
  writes `mcp.require_auth` back (#492, task-b60c84c4).

- The dashboard dev server proxies to `https://localhost:8081`, including the
  stream WebSocket, and verifies the dev CA (#492, task-f770fda9).

- `install.sh` brings the stack up through `quickstart.sh` (certs, `.env`,
  `REDIS_PASSWORD`). The guardrails and mock-bank demos use `tls://` and
  `rediss://` with the client certificate (#492, task-f770fda9).

- Compose drops the `NATS_TOKEN` that the dev NATS server never checked
  (#492, task-f770fda9).

- The `cordumctl init` scaffold starts, and serves its gateway over HTTPS
  (#492, task-75cb9729).

- Long-lived SSE sessions rotate their Edge execution and session before the
  Edge store caps, and claims keep working across rotation (#492,
  task-6052fd78).

- `CORDUM_EDGE_MAX_EXECUTIONS_PER_SESSION` now reaches the gateway's store
  (#492, task-52cd466b).

- The gateway exports its Edge metrics; it built its Edge store on a no-op
  recorder (#492, task-483967bb).

- `POST /api/v1/jobs` honors the `Idempotency-Key` header when the body key is
  empty; the body wins if both are set. The spec advertised the header, but the
  handler ignored it, so Python SDK and curl retries could create duplicate
  jobs. The TypeScript SDK now sends the body field too (#492, task-e5c933b8).

- OpenAPI: `POST /mcp/message` lists the status codes the transport returns
  (202, 404, 408, 413, 429, 500 and 504), `createAgent` documents `agent_id`
  and `AGENT_WORKER_CONFLICT`, and `createAgent` and `updateAgent` list their
  500. The dashboard and TypeScript SDK clients are regenerated (#492,
  task-b698a3fe).

- Cordum Edge: agentd ends an inline approval wait 1 s before cordum-hook's
  budget runs out. So an approval nobody resolved in time returns its
  `approval_ref`, not a generic timeout (#492, task-c2664488).

- Copilot hooks: the generated file has `"version": 1`; denies exit 2, with a
  top-level `permissionDecision`, so they block in both the Copilot CLI and
  VS Code harnesses; the approval URL stays in the deny reason; the doctor
  warns only on problems a corrected file fixes; the docs explain how to write
  the file by hand and list what Copilot hooks cannot enforce. None of this
  has been verified in a live Copilot session yet (#492, task-1fdbc65a).

- A DLQ retry drops the original job's server-owned labels. With
  `cordum.bus_msg_id`, a retried approved job went out with the approval
  republish's JetStream msg-id and could be dropped as a duplicate. The
  retry keeps `WorkflowId` (#492, task-95631c1a).

- MCP approvals: rejecting either half of an MCP approval (the Edge approval
  or the legacy record) resolves both, and the Edge approval is the pair's
  single consume token, so one approval runs one call (#492, task-1e1f64c7).

- MCP approvals: the approval docs and the mutating tools' approval hint now
  say that approving or rejecting either the MCP approval record or its Edge
  approval resolves both, that only a retry carrying `_approval_ref` resumes
  the call, and that a failed Edge mint leaves no record (task-918d58bd).

- MCP approvals: the policy-gate steps for `cordum_create_workflow` in the
  MCP tools reference now say that approving or rejecting either the MCP
  approval record or its Edge approval resolves both, and that the Edge
  approval is the pair's single consume token (task-9f1c174f).

- MCP approvals: a re-ask returns the caller's pending approval instead of
  minting another (#492, task-2a9d0a7c).

- MCP approvals: a repeat of a gated call whose legacy approval is still
  pending, such as a redelivered or concurrent duplicate, gets the caller's
  pending approval back instead of queuing a second one, as re-asks already
  did under the policy gate. `cordum_create_workflow` called with an
  `idempotency_key` and no `id` writes one workflow per key, so a repeated
  delivery returns the same `workflow_id` instead of creating a second
  workflow (task-1bf8c325).

- MCP server: a policy-gate call without metadata gets `-32097`, as
  documented (#492, task-11710a81).

- The MCP gateway policy fields `tenants.<tenant>.mcp.gateway_enabled`,
  `upstream_servers` and `allowed_upstreams` are flagged as reserved, not
  enforced. The Safety Kernel logs one warning, naming the tenants, whenever
  it installs a policy that sets them (#492, task-54af6cf7).

- `safety_policy.schema.json` now matches the Go struct. It used to reject
  fields the kernel reads: top-level `require_human`,
  `match.delegation.delegation_required`.
  `TestSafetyPolicySchemaMatchesStruct` now fails on drift in either
  direction. `max_output_bytes`, `allowed_destinations` and
  `redact_patterns` stay accepted but are documented as deprecated no-ops;
  the kernel never enforced them. Rejecting them now could stop a kernel
  from loading a policy that followed the docs (#492, task-885597c3).

- On Redis Cluster (the production K8s overlay), every audit chain append
  failed with `CROSSSLOT`. The chain now has a cluster path built from
  single-key steps: a compare-and-append on the stream. The single-node
  scripts are unchanged. Integration tests run against a real cluster when
  `CORDUM_TEST_REDIS_CLUSTER_ADDRESSES` is set (#492, task-871667e0).

- MCP upstreams: `safety.mcp.allow_plain_http` is honoured by the Redis
  upstream registry on create and update (#492, task-3bbc0e1d).

- Scheduler: an approved job whose dispatch failed and was retried stays
  approved while its job hash and approval snapshot still match, instead of
  going back to `APPROVAL_REQUIRED` with its approval reset to pending
  (#492, task-7717cb4e).

- Scheduler: jobs on `job.guard`, where cap's Python `@guard` files approval
  requests, are completed once allowed or approved instead of being
  dispatched to a topic no worker serves. `config/pools.yaml` registers
  `job.guard` (#492, task-6fe90276).

- On the gateway's HTTP MCP transport, the job, workflow and run ids that
  `cordum_cancel_job`, `cordum_trigger_workflow`, `cordum_approve_job`,
  `cordum_reject_job` and the `cordum://workflows/{id}/runs` and
  `cordum://workflows/{id}/runs/{runId}` resources send to the REST handlers
  are path-escaped in the gateway's in-process requests, and the
  `cordum://jobs` status filter is query-escaped, so a value that contains
  reserved URL characters is looked up as itself. A tool or resource handler
  that fails unexpectedly returns JSON-RPC `-32603` with a fixed message
  (task-7efdf077).

- On the gateway's HTTP MCP transport (`/mcp/sse` and `/mcp/message`),
  `resources/read` of `cordum://jobs/{id}` and the `cordum_get_job` and
  `cordum_status` tools return the job and the system status instead of a
  `read_only_unsupported` error. They run the checks of
  `GET /api/v1/jobs/{id}` and `GET /api/v1/status`, so a job in another
  tenant, or a missing job, returns an error and no job data
  (task-43c69929).

- The dashboard image's build stage runs on the build host's platform. Its
  linux/arm64 image copies the same static dist/ as linux/amd64 instead of
  running pnpm, tsc and Vite under QEMU emulation, where a release dry run's
  arm64 Vite build stalled (task-efd2850d).

- `POST /api/v1/agents` fails closed with 500 when the worker-link lookup
  fails, instead of creating an agent identity or link it could not check.

- Audit publishing tolerates a missing fallback or exporter: events without a
  usable sink are dropped, logged and counted in
  `cordum_audit_events_dropped_total{reason}`. cordum-mcp's NATS audit fallback
  writes to stderr when no SIEM exporter is configured.

- The Safety Kernel now counts shadow_eval audit events that fail to publish to
  NATS in `cordum_audit_events_dropped_total{reason="no_fallback"}`. They were
  discarded uncounted before. Shadow events are diagnostic, so this is an
  observability fix; failed events are still never republished.

- cordum-mcp writes its stderr audit events at every `CORDUM_LOG_LEVEL`, and
  the text log format prints each event as JSON text. cordum-mcp also closes
  its audit sender before it stops, so events queued in the NATS fallback
  buffer are exported first (task-aaf54d0e).

- `POST /api/v1/approvals/{job_id}/approve` and `/reject` now return 503 when a
  store read that their checks depend on fails: the job state, the stored
  request, the submitter or the workflow run. The job stays in APPROVAL, no
  approval is recorded and nothing is published. A job with no recorded
  submitter, or whose workflow run no longer exists, is handled as before
  (PR1-17, task-a4da0522).

- MCP approval gate: with `mcp.policy_gate_enabled=true`, when the registry
  gate's Edge approval mint fails (a policy snapshot changed during the call, a
  missing pre-event, or an Edge store error), the dual-written MCP approval
  record is expired at once instead of staying PENDING until its TTL, so
  approvers see no orphan row. The call's `mcp.tool_invocation` no longer
  reports `approval_status=required` for it. (task-fbe79532; PR #541 review
  thread)
- MCP approval resume: a call resumed with `_approval_ref` is refused with
  `-32096` `policy_snapshot_changed` when policy was published between the
  approval claim and the call's `mcp.tool.pre` stamp. Nothing runs and the
  approval is used up, so the client retries without `_approval_ref`.
- MCP dedupe: a resumed call takes its dedupe slot over in one write, and a call
  that held the slot before can no longer publish to it or delete it. An
  identical call without `_approval_ref` used to be able to cache a second
  pending hold over the executed result. `DedupeStore` gains `CompareAndSwap`
  and `CompareAndDelete`.
- The mutating MCP tool descriptions and `docs/mcp/mutating-tools.md` describe
  the Edge approval flow used when `mcp.policy_gate_enabled=true`: approve the
  `approval_ref`, then retry with `_approval_ref`.
- The governed MCP demo worker retries a `429` on the approval poll, and its
  README lists the MCP, agent identity and endpoint prerequisites.
- Schemas: a new schema id belongs to the tenant that registers it. A caller
  bound to one tenant lists and reads platform schemas and its own tenant's;
  another tenant's schema, like an id with no schema, answers `404` to a read
  or delete. A register over another tenant's id, and a register over or
  delete of a platform schema, answer `403`. Schemas registered before this
  release, by pack install or by a cross-tenant caller, are platform schemas:
  every tenant can read them and only a cross-tenant caller can change or
  delete them (task-01abd084).
- Schemas: a tenant-bound register, read or delete checks the owner tenant and
  acts on the schema document in one atomic Redis step. The owner tenant of a
  schema id is stored at `cordum:schema:owner:{schema:<id>}`, in the same Redis
  Cluster hash slot as the document (task-3963d7b0).
- Schemas: a tenant-bound delete of an id that no tenant owns takes its answer
  from the atomic Redis step that checks the owner and removes the document
  (task-d2fbe1d4).
- Schemas: a tenant-bound schema list includes an id only when one atomic
  Redis read shows the id's document and an owner of none or the caller
  (task-240cdf5c).
- Edge approvals: a held MCP call whose arguments differ from a still-pending
  hold of the same tool in the same session now gets its own approval ref. It
  used to get the first hold's ref, so resuming it failed with `-32096`
  `args_mismatch` until that approval was used or expired. A hold made after a
  policy change likewise gets a new approval instead of one that fails
  `policy_mismatch`. An identical retry still returns the existing ref
  (task-29afcbe9).

- The dashboard test run no longer fails after every test passes when a console line, written by work that outlived its test file, is still being delivered as the Vitest worker shuts down (`EnvironmentTeardownError: Closing rpc while "onUserConsoleLog" was pending`). `dashboard/vitest.config.ts` ignores exactly that error, so every other unhandled error still fails the run. `KeyboardShortcutsHelp.test.tsx`, which produced it, now answers the AppShell's requests in-process and waits for them to settle (task-04eef2b3).

#### core/mcp — the MCP invocation audit keeps a consumed human approval when scope preapproval also applies (2026-11-12, task-74f4c01e)

- MCP audit: when a tool call both consumes a human approval and passes a
  scope preapproval, the `mcp.tool_invocation` event now records
  `approval_status=consumed` with that approval's `approval_id`, instead of
  `preapproved` with no `approval_id`. This happens under
  `mcp.policy_gate_enabled=true`, when an identity whose
  `PreapprovedMutatingTools` covers a `RequiresApproval` tool resumes an
  action-gate hold with `_approval_ref`. Authorization is unchanged.
- MCP audit: an `_approval_ref` resume whose new evaluation allows the call,
  for example after the session-taint lookup recovers, now records that
  `approval_ref` on its `mcp.tool.post` or `mcp.tool.failed` event, as a
  `REQUIRE_HUMAN` resume already did. Authorization is unchanged.

#### core/mcp, core/controlplane/gateway — a preapproved identity's action-gate MCP hold returns a resumable approval ref (2026-11-12, task-06784e6d)

- MCP (`mcp.policy_gate_enabled=true`): scope preapproval no longer
  short-circuits an action-gate REQUIRE_HUMAN hold. Today that is the
  destructive-call hold when the session-taint store is unavailable and
  `CORDUM_MCP_TAINT_FAILCLOSED_DESTRUCTIVE` is on (by default in production
  profiles; see task-dddb761f under Security). A
  preapproved identity now receives the same resumable
  `approval pending: <approval_ref>` as any identity, instead of an empty,
  cached `approval pending: ` that could never execute or resume.
  Preapproval still waives the per-tool approval of `RequiresApproval`
  tools.
- The action-gate handoff no longer falls back to the legacy MCP approval
  store. Without an Edge approval mint or Edge session metadata, or when a
  handoff returns no approval reference, the call fails closed with
  `-32097` and nothing is cached. A policy gate wired by hand without an
  Edge store now returns `-32097` here instead of a legacy approval id.

#### core/mcp, core/controlplane/gateway — a policy publish during a policy-gated MCP call is retryable, not a store outage (2026-11-11, task-11b3c5ef)

- With `mcp.policy_gate_enabled=true`, a call whose policy changed between
  its `mcp.tool.pre` event and the Edge approval mint returns `-32096`
  `kind=policy_snapshot_changed` (retry the call) instead of
  `approval_store_unavailable`. Nothing is minted in that case. Genuine
  Edge store outages still return `approval_store_unavailable`.

#### core/mcp, core/controlplane/gateway — an action-gate REQUIRE_HUMAN MCP call resumes with its `_approval_ref` (2026-11-11, task-cd9df90a)

- MCP (`mcp.policy_gate_enabled=true`): a tool call held REQUIRE_HUMAN by
  the action-gate pipeline can now be resumed with its Edge
  `_approval_ref` and executes exactly once. The resume is no longer
  answered from the cached `approval pending` result, and it never mints a
  fresh approval. SecOps invariants still deny on resume (task-cd9df90a).

- The seven mutating MCP tools' descriptions no longer tell clients to surface
  `/approvals?mcp=<id>`; the dashboard Approvals page ignores that parameter, so
  the link never selected the approval. They now point to `/approvals` and ask
  the client to show the `approval_id` so the operator can find the request.
  `docs/mcp-tools-reference.md` and `docs/mcp/mutating-tools.md` match. Approval
  behaviour and the `-32099` error are unchanged.

- Dashboard tables: clicking the icon inside a row's button, link or
  `data-row-action` control no longer also runs the row's click action, such as
  opening the job. `DataTable` skipped its interactive-child check when the
  click landed on the icon's SVG element, because the check accepted only HTML
  elements (task-30740b03).

- MCP over HTTP with `mcp.policy_gate_enabled=true`: a `tools/call` without a
  bound agent identity now returns `-32098` `no_identity`, matching the
  gate-off path, instead of `-32603` or `-32097` `missing_mcp_metadata`
  (task-f6d83860). The server refuses it before any approval is read, so a call
  that carries an `_approval_ref` no longer touches that approval. A request
  missing its tenant, session or execution metadata still fails closed with its
  old error.

### CI and documentation

- `go test ./...` checks marked env names, defaults and endpoints in the docs, and Platform Smoke runs the quickstart's marked commands against its stack and counts the rest with reasons.
- The docs check (`tools/docscheck`) closes a code fence only at a closing line indented by at most 3 spaces, and checks a `curl -G` or `curl --get` example that sends data as GET. Combined short flags such as `-sG` are not parsed (task-17cc8197).
- Five review corrections (task-127a7dba). The VS Code Copilot MCP quickstart asks for a static API key with a configured principal, because the generated `mcp.json` carries the credential only in `X-API-Key`. The data-inventory contract test binds a JetStream stream name to the innermost function parameter that declares it, so a parameter that shadows a file-level const no longer reads as that const's value. The A2A governed demo fails whenever the worker log names the denied job. The configuration reference states that `POLICY_CHECK_FAIL_MODE=open` makes the scheduler refuse to start under CAP-PRODUCTION. The release Alpine upgrade guard reads each word before `apk upgrade --no-cache` after removing quotes and backslashes, so `"exit" 0`, `\exit 0` and `e"xi"t 0` fail closed.
- The workflow credential scanner no longer reports `SOURCE_OVERSIZE` for a locally built native binary that a workflow runs, such as the `bin/cordumctl` that three demo workflows run for `generate-certs`, so a clean checkout and a built one scan the same. A file over the 256 KiB source bound counts as a program on an exec edge only when it starts with an ELF, PE or Mach-O header and has a NUL byte in its first line. An oversized script, and a `source` or `bash` edge to any oversized file, still report `SOURCE_OVERSIZE` (task-13b4b48c).
- Added `docs/contract/threat-model.md`, the platform threat model for the M0 security contract: assets, adversaries, trust boundaries, a trusted-component inventory covering every `cmd/` service, reference-monitor properties with their current status, five explicit non-promises and the deployment boundary. Documentation only; no behavior changes.
- Qualified three platform security-posture statements against `docs/contract/threat-model.md` (task-d056042e): ADR-001's "Zero-trust guarantee" bullet is now marked as design intent with a dated status note, and `docs/mcp/scope-filtering.md` no longer labels the MCP controls a "zero-trust stack" or "zero-trust controls". The threat model rates these mechanisms `supported`, not `enforced` or `verified`. Clarified that qualification requires protected transport on every Gateway client/proxy hop; deployment remains unverified.
- Corrected three Edge doc statements that overclaimed (task-91ca9904). `docs/edge/llm-proxy-governance.md` states that the LLM adapter scans only the first 16 KiB of each `content` or `messages[i].content` value, so a secret found only past that bound gets `decision=record` with `truncated=true` and reaches the provider if the proxy forwards `record` unchanged. It distinguishes pre-append rejections, which add no events, from append errors, which may already have committed and require reconciliation. `docs/edge/managed-settings-deploy.md` describes the shared `generate` and `verify` checks: both reject URL userinfo and query-string credentials detected by the secret-pattern heuristic. CLM-028's boundary names the ingestion limits. Documentation only; no behavior changes.
- Nightly soak bounds (task-a7c48ad2): compare post-warm-up memory medians over first/last K snapshots (default 5, minimum 3), retaining the 50% relative limit and 32 MiB floor. Missing/malformed metrics, insufficient samples, missing containers and zero load now fail explicitly. Helm reports drift/restarts as not evaluated rather than passing. Results include evaluation/window/baseline fields; the wiki documents the 20-minute example and metrics-source controls. All 83 contract assertions are retained.
- Nightly soak restart check (task-14c37ef5): restart counts now come from `docker inspect` RestartCount instead of the `docker compose ps` Status text, which only shows an exit code, so a container that restarted and is Up again now fails the soak; an unreadable count fails instead of reading as 0.
- The workflow credential scanner carries options that a file run with `source` or `.` leaves set (tracing on, errexit off) into the shell that ran it, as a `set` at that line would. This includes nested sources, functions a sourced file defines, and an rcfile that sources such a file. The analysis is bounded per job at 1000 distinct sourced-file analyses: past that bound each further sourced file counts as leaving tracing on and errexit off, and a credential job reports `SOURCE_LIMIT` (task-3d6be9e2). The options in force at a `return` that ends the sourced file count, as well as those at its end. A sourced file that turns errexit back on, or tracing off, on every path restores that option in the caller. A `case` arm written with a leading `(` runs in the shell that runs the case (task-92a5adaf).
- The workflow credential scanner treats tracing that a function defined in a sourced file may turn on, and errexit that such a function may leave off, as in force throughout the shell that sourced the file, as it already does for a function defined in that shell's own file. A later `set +x` or `set -e`, inline or in another sourced file, no longer hides a later call to the function, including a call made inside that reset file. A nested source passes the function on, and an unparsable sourced file, or one past the per-job analysis bound, counts as defining such a function (task-9ce68782).
- The docs check (`tools/docscheck`) no longer reads a flag definition's default value and usage text, as in `fs.String("api-key-env", "CORDUM_API_KEY", ...)`, as that variable's code default, so CORDUM_API_KEY's no-default rows no longer fail TestDocsMatchProduct (task-342b89d0).
- `COMMANDS.md`'s NATS Operations commands now connect to the Compose NATS over mutual TLS: each passes `--server tls://localhost:4222` and the dev CA, client certificate and key that `cordumctl generate-certs` writes, and the stream commands name `CORDUM_JOBS` instead of `JOBS` (task-45ebb83b).
- The Redis restore in `docs/redis-operations.md` imports each backup file into the running cluster, so every key reaches the primary that owns its slot under any slot layout, including a cluster re-created after a full loss, and no Redis pod restarts. Before it empties the cluster it checks every node and backup file, and afterwards it compares the count of keys without a TTL with the backup's. The toolbox pod now sets memory requests and limits (task-4dd14329).
- The workflow credential scanner reads a `set` or `return` that follows a condition's reserved word (`if`, `elif`, `while`, `until`, `!`), `builtin` or `command` as the command bash runs in that shell. A sourced function such as `relax() { set +e; if return 0; then :; fi; set -e; }` now counts as returning with errexit off, `builtin set -x`, `command set -x` and `if set -x; then :; fi` turn tracing on, `if set -e; then :; fi` turns errexit back on, and a mask-failure block that returns in a condition before it clears the credential no longer counts as clearing it (task-2c63dd9c, task-f33bf0c3).
- `docs/edge/observability.md` cites every call site of `cordum_edge_fail_closed_total` by file and line: agentd and the Claude hook runner when they fail closed, and the Edge retention sweeper, which counts a cleanup page that the legal-hold guard keeps with `mode="unknown"` and `reason_code` `retention_hold_unverifiable` or `retention_hold_changed` (task-49549242).
- On a Windows host the workflow credential scanner reports a drive-letter operand (`source C:/x`, `bash C:/x`, `bash --rcfile C:/x`) as a missing source, as it does on Linux, instead of failing with a file-not-found error. (task-a160f44a)

### Added

- Invariant catalog `docs/contract/invariants.yaml` (I01-I10) with entry points, linked tests and a finding-to-invariant map, checked by `go test ./tests/contract/... -run Invariants` (part of `make test`). Contract artifact only; runtime behavior is unchanged.
- Claim register schema and validator: `docs/contract/claims.yaml` and the Go
  package `tests/contract`, run by `go test ./...`. The register lists protection
  claims in README.md and SECURITY.md. Runtime behavior is unchanged.
- Enforcement support matrix: `docs/contract/enforcement-matrix.yaml` records,
  for each entry point and each control, whether the control is enforced,
  advisory, ignored or not applicable, with a code reference. A validator in
  `tests/contract` keeps its columns in step with the policy constraint model.
  Runtime behavior is unchanged.

### Changed

- Docs: DESIGN.md, docs/CORE.md and docs/mcp-server.md now state which policy
  constraints the scheduler enforces and which are advisory or planned, and link
  to `docs/contract/enforcement-matrix.yaml`.

- Aligned the `SAFETY_KERNEL_TLS_CA` description in `docs/configuration-reference.md` and `docs/safety-kernel.md` with `docs/contract/threat-model.md`: it is the CA bundle the scheduler and gateway use to verify the Safety Kernel's TLS server certificate. Documentation only; no behavior changes.

- Docs: the policy-signing threat model in `docs/deployment/policy-signing.md` now qualifies its entry-point coverage statement against the claims register (task-984731be).

- Restore docs: select per-store backup ids and state their consistency limit;
  stop backup and retention Jobs before restoring; validate both stream snapshots
  before deleting either stream and stop at the first restore error (task-35d87632).

## [v1.3.3] - 2026-11-26

Security patch release: the v1.3.2 tag plus the fixes of #605 and the label
handling of #590, adapted to the `release/1.3` branch.

### Security

#### Policy scope, agent identity and job source come from server-side sources only (2026-11-26)

- Landed on main in #605 (989dcafa4).
- Safety Kernel: the kernel chose the rule section of a job from its topic and
  from its MCP labels (`mcp.server`, `mcp_tool`, `mcpAction` and the other
  alias names). Labels come from the client. A job that declares an MCP call
  is now checked against the same rules as a job without the labels, plus
  the rules with `match.mcp` lists, in the order the policy lists them.
- Edge evaluate: the policy mapper now also drops `agent_id`,
  `secrets_present`, the `mcp` alias names and the workflow and job scope
  labels from request and session labels. The gateway sets `agent_id` from
  the worker link of the principal. The `workflow_run_id` and `job_id` of a
  session stay on the event as evidence and no longer select workflow or job
  override rules.
- Job submit: `_source=pack` is set only when a principal with a worker link
  sends a `pack_id`. Every other caller gets `_source=api`.
- Job submit and workflow steps (label handling of #590): HTTP and gRPC job
  submit drop client labels that only Cordum services write (`approval_*`,
  `gate_type`, `cordum.bus_msg_id`, `policy.attachment_id` and the workflow
  context). The workflow engine drops them, and the `_` system labels, from
  the route labels of a step.
- Affected: 1.0.0 through 1.3.2.
- Operators: upgrade. See `docs/release-notes/v1.3.3.md` for the behavior
  changes.

## [v1.3.2] - 2026-11-25

Security patch release: the v1.3.1 tag plus one fix, cherry-picked from main
onto the `release/1.3` branch.

### Security

#### Edge evaluate no longer passes client-supplied system labels to the Safety Kernel (2026-11-25, GHSA-j33m-mr27-pmw3)

- Landed on main in #603 (3a9c9e1f).
- `POST /api/v1/edge/evaluate` passed request and session labels with a `_`
  prefix to the Safety Kernel. With `CORDUM_DELEGATION_POLICY_ENABLED=true`,
  the kernel read forged `_delegation.*` labels as gateway-verified delegation
  metadata. A caller with `jobs:write` could then change the result of rules
  that use `match.delegation` or a `delegation.*` predicate on
  `job.edge.action`.
- The Edge policy mapper now drops every untrusted label with a `_` prefix,
  which is the rule the gateway already applies on job submit. Each drop
  increments `cordum_edge_request_labels_stripped_total{namespace="_"}`.
- Affected: 1.0.0 through 1.3.1, only when delegation policy is enabled and a
  policy bundle has delegation rules that match `job.edge.action`.
- Operators: upgrade. No configuration change is necessary.
- Reported by Yuchen Xue (theodorically).

## [v1.3.1] - 2026-11-11

Changes on main since the v1.3.0 tag (d027ae97, 2026-11-11).

### Changed

- Dependency updates (#528, from #525 and #526): crewjam/saml 0.6.1 -> 0.6.3
  (root Go module) and the dashboard dev dependency rollup-plugin-visualizer
  7.1.2 -> 7.1.3.

### Security

#### MCP approval-store outage errors no longer leak the Redis address (2026-11-11, task-66234a92)

- Landed in #528 (from #523).
- When the MCP approval store is unreachable, an approval-required HTTP MCP
  `tools/call` now returns `-32096` with `error.data` =
  `{"kind": "approval_store_unavailable", "reason": "approval store unavailable"}`
  and runs nothing. It used to return `-32603`, and its `error.data` echoed
  the raw Redis error, internal host:port included.
- The Edge-mint `-32096` `reason` no longer echoes the store error either.
  Operators find the cause in the gateway log
  (`mcp approval store unavailable`).

### Fixed

- `demo/quickstart/Dockerfile` runs `apk upgrade` in its runtime stage, as the
  control-plane Dockerfile already does. The v1.3.0 publish run failed the
  `demo-quickstart-worker` Trivy gate on zlib 1.3.2-r1 from the `alpine:3.21`
  base (CVE-2026-4738, fixed in zlib 1.4-r0), which also skipped the
  published-image smoke test and the Helm chart for that tag (#531).

### CI and documentation

- The Lighthouse CI (`/login`) PR comment shows the category scores again. The
  comment read `dashboard/.lighthouseci/manifest.json`, but the
  `temporary-public-storage` upload never writes a manifest, so every PR showed
  "artifacts unavailable: ENOENT". The job now also writes LHCI's filesystem
  manifest, and when results are missing the comment states the lhci and
  manifest step outcomes. Assertions and thresholds are unchanged
  (#528, from #522).

## [v1.3.0] - 2026-11-11

Changes on main since the v1.2.0 tag (3244b541, 2026-07-21).

### Changed

#### CAP dependency promoted to the published v2.17.0 release (2026-07-22, task-a24b53c5)

- Landed in #408 (root and `sdk` modules pin v2.17.0) and #441, which folds
  the CAP v2.17.0 capstone #410 (this entry and
  `tools/scripts/cap_version_consistency_test.go`).
- Root and nested `sdk` modules pin the released `github.com/cordum-io/cap/v2 v2.17.0`
  (tag commit `e580c670d54a7563c749835c7dd09d81f116c823`), completed as a full
  release: GitHub Release published, `cap-sdk-node`/`cap-sdk-python`/`cordum-guard`
  2.17.0 live on npm/PyPI, Go module verified against the public proxy with a
  clean module cache. The CAP `release/manifest.json` promotion (release block
  2.16.1 -> 2.17.0 on cap `main`) lands separately via cap PR #90.
- Added `tools/scripts/cap_version_consistency_test.go`: root, nested SDK, and CI
  `CAP_REV`/`CAP_HANDSHAKE_CAP_SHA` must agree on one exact published CAP
  tag/commit pair, with pseudo-versions and CAP `replace` directives rejected.
- Documentation current-support claims were corrected to introduction-provenance
  phrasing (for example "introduced in CAP v2.13.1") so they stay truthful across
  future dependency bumps; explicitly historical sections are unchanged.
- Not included in this promotion: the interop surfaces tracked by task-674
  (TraceContext, WorkflowEvent, A2A bridge, governed MCP demo) — none of these
  are part of CAP v2.17.0.

#### Dependency updates (#400, #401, #402, #404, #408, #441, c7d33432, #467, #482, #483, #484, #494, #497, #499, #524)

- CAP: `github.com/cordum-io/cap/v2` moved from v2.15.1 (at the v1.2.0 tag),
  through the interim pseudo-version pinned by #394, to the published v2.16.1
  (#404), then to v2.17.0 in both the root and nested `sdk` modules (#408).
- Go modules (root): go-deps group bumps in #400 (nats.go 1.52.0, grpc 1.82.1,
  x/crypto 0.54.0, x/sync 0.22.0), #441 (#436, 26 updates) and c7d33432 (#453:
  otel 1.47.0 / otelgrpc 0.72.0, grpc 1.84.0, nats-server 2.15.1,
  nats.go 1.54.0, client_golang 1.25.0, go-redis 9.23.0, miniredis 2.40.0,
  x/crypto 0.57.0, x/net 0.59.0, x/sys 0.49.0, k8s.io 0.35.9), then #467
  (x/crypto 0.58.0, x/net 0.60.0, x/term 0.47.0, x/text 0.43.0).
- Go modules (`sdk`): google.golang.org/grpc 1.79.3 -> 1.82.1 (#402), then
  1.83.2 (#441, from #433).
- Dashboard: dashboard-deps group bumps in #401 (32 updates), #441 (#437,
  46 updates; orval 8 with the regenerated client, #435; vite dagre/graphlib
  CJS aliases) and c7d33432 (#451/#456: react 19.3, vite 8.3, framer-motion 14,
  radix, react-query, lucide, eslint, knip, postcss 8.5.30), then #467
  (#464: nuqs 2.10.2, dompurify 3.4.17; orval stays locked at 8.31.0 because
  8.42 needs Node 21+). Held back on
  their current majors: `@tanstack/react-table` ^8, vitest ^4, jsdom ^29 and
  msw ^2.
- `sdk/typescript`: vitest 4.1.11 and lockfile refreshes (#441: #438, #439,
  #434); undici 7.30.1 and brace-expansion lockfile-only updates (c7d33432:
  #448, #449); `test-browser` source-map-js 1.2.2 (c7d33432: #454). The
  generated `sdk/typescript/src/_generated/schema.d.ts` was regenerated
  (233 operations) in #441.
- Go modules (root): go-deps group bump in #497 (go-jose/v4 4.1.5 -> 4.1.6,
  nats.go 1.54.0 -> 1.55.0).
- Go modules (`sdk`): github.com/klauspost/compress 1.18.4 -> 1.18.7 (#482).
- `sdk/typescript`: vitest and @vitest/mocker 4.1.11 -> 4.1.12, with the SDK
  browser smoke job pinned to a supported Ubuntu runner (#483), and vite
  8.0.16 -> 8.3.5 (#484).
- Dashboard: typed forms migrated to Zod 4 (zod 3.25.76 -> 4.6.6,
  @hookform/resolvers 5.9.2); React Hook Form tracks raw input and parsed
  output separately (#494). Then the dashboard-deps group with 14 updates
  (#499): @dagrejs/dagre 3.1.3, @dagrejs/graphlib 4.0.7, @hookform/resolvers
  6.0.0, @tanstack/react-query 5.104.5, @tanstack/react-virtual 3.14.22,
  framer-motion 14.6.0, lucide-react 1.61.0, react-hook-form 7.91.0,
  zod 4.6.7, zustand 5.0.16, @typescript-eslint/parser 8.72.0, knip 6.43.0,
  postcss 8.5.31 and vite 8.3.5.
- `sdk/typescript` (#524, from #513): the remaining Dependabot alerts are closed
  by `test-browser` vite 8.3.7 and an npm `overrides` entry that lifts `tsup`'s
  esbuild to 0.28.2 (GHSA-g7r4-m6w7-qqqr; tsup 8.5.1 pins esbuild ^0.27.0 and
  tsup 9 needs Node 22.18+).
- Go modules (root) (#524, from #508): crewjam/saml 0.5.1 -> 0.6.1, go-jose/v4
  4.1.6 -> 4.1.9, nats-server 2.15.1 -> 2.15.2, grpc 1.84.0 -> 1.85.0,
  x/oauth2 0.38.0, x/sync 0.25.0, x/sys 0.50.0 and k8s.io api, apimachinery
  and client-go 0.35.9 -> 0.35.10.
- Dashboard (#524, from #509): the dashboard-deps group with 18 updates,
  including @hookform/resolvers 6 -> 7.0.3, @tanstack/react-query 5.107.1,
  @tanstack/react-virtual 3.14.26, framer-motion 14.10.1, lucide-react 1.70.0,
  react-router-dom 7.18.5, zustand 5.1.0, @lhci/cli 0.16.0, eslint 10.14.0,
  tailwindcss 4.3.5, postcss 8.5.32 and vite 8.3.6. Then 14 patched transitive
  packages pinned through pnpm `overrides`, listed in `dashboard/CHANGELOG.md`
  (#524, from #510).
- GitHub Actions pins (#524, from #503, #505, #506, #507):
  pypa/gh-action-pypi-publish 1.14.3, github/codeql-action 4.39.3,
  docker/login-action 4.8.0 and pnpm/action-setup 6.1.1.

### Security

#### core/infra/store, core/controlplane/scheduler — worker-to-agent links resolve only within the worker's tenant (2026-11-11, task-76c90c6e)

- Landed in #524 (from #518).
- Added `AgentIdentityStore.GetByWorkerIDForTenant(ctx, tenantID, workerID)`.
  It reads the per-tenant link hash `agent:worker-links:<tenant>` first, then
  falls back, read-only, to the legacy global `agent:by-worker:<worker>` key.
  It returns an identity only when that identity belongs to `tenantID`, and a
  per-tenant entry never falls back.
- The scheduler's worker-handshake trust resolver looks the link up in the
  tenant of the worker's credential. The `AgentResolver` scopes store links to
  the tenant of the worker's cached credential, and a worker with no cached
  tenant gets no store-link label.
- Slice 1 of 3 of task-c1effd5b. Links are still written only to the legacy
  global key, so existing links keep resolving for their owning tenant.
  Gateway readers move in slice 2. The capstone moves the writers and retires
  the global read.

#### core/mcp + gateway — approval-required MCP tools fail closed when no approval gate is wired; `cordum_create_workflow` executes after approval (2026-11-10, task-b62ae307)

- Landed in #524 (from #511).
- **Behavior change.** Before, a tool that required approval ran ungated when no approval gate was wired. Now `ToolRegistry.Call` refuses it with `ErrApprovalGateUnavailable`, returns JSON-RPC `-32097 gateway misconfigured`, and never runs the handler. This covers built-in `RequiresApproval` tools and `mcp_policy` tools rules. It affects:
  - an API gateway that has no Redis client;
  - the standalone `cordum-mcp` binary (stdio and HTTP), which wires no gate and until now executed all 7 mutating tools without approval.

  Tools that do not require approval are unchanged.
- `cordum_create_workflow` on the API gateway's HTTP MCP endpoint now creates the workflow when, after a distinct operator approves, the client retries with byte-identical arguments. It runs the `POST /api/v1/workflows` handler under the caller's auth context, so permission (`workflows-write` or admin), tenant and validation are identical. Approvals are consume-once.
- The other 6 mutating tools are still not wired on the gateway; after approval they return an `isError` result with `mcp service bridge unavailable`. `docs/mcp-tools-reference.md` documents the flow.

#### CAP-PRODUCTION — fail-closed exact-wire trust, attempt fencing, durable effects, and structured resources (2026-07-21, task-a13f83fa)

- Landed in #394.
- Added the explicit `CORDUM_CAP_PROFILE` switch. The scheduler advertises
  `cap_production` only after authenticated handshake enforcement, exact-wire
  raw admission, replay, local key/session authority, outbound subject-bound
  signing, the sealed resource allowlist, input/output safety, and closed fail
  modes are live. Readiness derives authenticated NATS transport from the
  established connection configuration (verified TLS plus credentials or
  mutual TLS), so setting only the CAP profile cannot bypass transport checks.
  Unknown profile values or missing dependencies refuse boot;
  the shipped default remains `compat`.
- Bound signed messages to versioned canonical bytes carrying a random message
  ID, actual subject audience, expiry and key ID. Exact redelivery is
  idempotent; message-ID/digest conflict, unknown/retired key, unavailable
  replay authority, tamper and identity/session mismatch fail closed.
- Added atomic Redis Cluster-safe dispatch/attempt fencing and durable result
  application under `job:{<base64url(job_id)>}:runtime`. Late result,
  progress, or worker-cancel events cannot affect another attempt; a durable
  outbox resumes interrupted projection without reapplying logical state.
  Scheduler-authored terminal outcomes route directly to the trusted accepted
  stream; that stream is JetStream-durable, and broker message IDs include the
  dispatch/attempt so retries of one job are not collapsed together.
- Safety cache ALLOW entries now bind the active policy snapshot, full
  deterministic request/identity and verified referenced content. Omitted,
  expired, size/type/digest-mismatched or otherwise unverified content cannot
  serve or populate a cached ALLOW.
- Installed a sealed `cordum-redis` ResourceRef resolver with authenticated
  tenant/job namespace binding, a 2 MiB cap, three exact media types, expiry,
  size and SHA-256 verification. Resource-provided credentials, generic URI
  fallback, HTTP/file resolution, traversal and unknown resolvers are denied.
- The API gateway and workflow engine still report incomplete production
  readiness and intentionally refuse `CORDUM_CAP_PROFILE=production`; this is
  not yet a full-stack activation claim. The operator guide documents that
  boundary, key rotation, compatibility telemetry, and migration.

#### dashboard — vulnerable dependency refresh (2026-10-28)

- Landed in #494.
- Production transitive dependencies: fast-uri 3.1.2 -> 3.1.9, and the
  optional jsPDF DOMPurify reference consolidated on the existing patched
  3.4.17 (the DOMPurify 3.4.2 lock entry is gone).
- Undici 7.29.1 -> 7.30.1 within the existing jsdom range, and Vitest with
  its exact companion packages aligned on 4.1.12, for the Undici and Vitest
  security advisories the commit names; qs 6.15.2 -> 6.16.1.

### Fixed

#### core/controlplane/gateway — the MCP policy snapshot is read with one Redis GET, however many workflows exist (2026-11-11, task-2688feeb)

- Landed in #524 (from #517).
- Every read of the MCP policy snapshot went through `loadPolicyBundles`. The snapshot is the policy config doc's updated-at, which EDGE-103 approval mints and `_approval_ref` consumes bind to. That call also listed every workflow (a `ZREVRANGE` of up to 10000 ids plus one pipelined `GET` per workflow), only to discard the result. The provider now reads just the policy config doc. The value is unchanged, and a missing doc or a read error still yields an empty snapshot, which fails closed.

#### core/mcp, core/controlplane/gateway — policy-gate MCP approvals resume exactly once (2026-11-11, task-63400922)

- Landed in #524 (from #519).
- MCP (`mcp.policy_gate_enabled=true`): approval-required tools now mint an Edge `_approval_ref` bound to the real policy pre-event, and resuming with it executes exactly once. The Edge approval is the single authority under the policy gate. Approval-store outages on resume now return -32096 instead of -32602 (task-63400922).

#### core/controlplane/gateway — HTTP MCP approval-required tools return -32099 again on production gateways (2026-10-26, task-f44be149)

- Landed in #496.
- With `mcp.policy_gate_enabled=false` (the default), every approval-required HTTP MCP tool call failed with `-32096 approval_store_unavailable`. The gateway always builds an Edge store, so the approval gate tried to mint an Edge approval that had no parent action event and no `_approval_ref` consumer. The Edge approval mint is now wired only together with the policy gate's approval hold, with the same server name. With the policy gate off, the legacy MCP approval store is the sole authority: approve as a distinct operator, then retry with byte-identical arguments, which executes once. Wherever a mint is attempted, an Edge store outage still fails closed with -32096. The -32099 `retry_hint` now matches the resume path: `retry_with_same_args` for legacy approvals, and `retry_with_approval_ref` only when an Edge `approval_ref` was minted.

#### core/controlplane/gateway — MCP approval-required (-32099) responses no longer fail to encode on the legacy path (2026-10-26, task-ff988dfa)

- Landed in #491.
- Legacy MCP approval expiry was decoded as Unix seconds instead of microseconds, so without an Edge store (or without Edge session metadata) HTTP MCP answered `500 encode response` for any approval-required tool call. `expires_at` in the -32099 payload now reflects the approval TTL.

#### tools/scripts/soak_test.sh — memory-drift gate stops failing the nightly soak on integer truncation and warm-up heap growth (2026-10-17)

- The nightly **Soak Test (stability)** job failed every night on its memory-drift gate. Example from the 2026-10-17 run: `cordum-api-gateway-1: 3.52% -> 8.71% (166% growth)` and `cordum-safety-kernel-1: 2.59% -> 4.05% (100% growth)`. The check truncated docker stats percentages to integers before dividing, so 2.59 → 4.05 was computed as 2 → 4 = 100%. It also compared against an idle pre-load sample, where the Go services sit at 13–18MiB inside 512MiB limits and legitimately grow once load starts. **Fix:** growth is computed in floating point by `memory_drift_findings` in `soak_test_lib.sh`, which uses only POSIX awk features so mawk and gawk agree. The baseline is re-captured after `SOAK_WARMUP_SECONDS` of load (default 300, capped at half the run). A container fails only when its growth exceeds both `SOAK_MEMORY_DRIFT_PCT` and the new absolute floor `SOAK_MEMORY_DRIFT_MIN_MIB` (default 32); growth past only the relative limit is reported as a warning. Replaying the 2026-10-17 metrics artifact through the new logic gives zero failures and two warnings (api-gateway +17MiB and redis +12MiB after warm-up). New cases in `soak_test_lib.test.sh`, which runs in CI, pin the decimal math, the MiB conversion and the FAIL/WARN split.

#### core/controlplane/gateway — compat profile re-enables the legacy memory pointer reader (2026-09-03, integration-nightly gate 16)

- `GET /api/v1/memory?key=|?ptr=` answered every request with 400
  "structured resource reference required" since the CAP-PRODUCTION
  landing (#394): the gateway's resource reader is fail-closed by default
  and `RunWithAuth` never called `WithLegacyMemoryCompatibility` for the
  default/compat profile, unlike the embedded workflow engine right above
  it. The gateway now opts the legacy Redis pointer bridge in under the same
  `!capProfile.IsProduction()` guard, which also restores the raw
  `context_ptr`/`result_ptr` echoes on job and approval views. CAP-PRODUCTION
  stays fail-closed. Fixes production gate 16 (Degradation) in the
  "Integration (Nightly)" workflow, red since 2026-07-23, and the dashboard
  memory inspector.

#### sdk/python — generated client covers every OpenAPI operation again (#403)

- Added the two missing endpoint modules (`ingest_edge_llm_events`,
  `resolve_memory_resource`) and their model dependencies. The OpenAPI spec
  had 233 operationIds against 231 generated modules, which failed
  `test_every_operation_id_generates_endpoint_module`.

### CI and documentation

- Folded in #524: the compliance-export leak-check test no longer flakes on
  timestamps that contain forbidden digit runs (#514); the MCP consume-once
  claim test detects a lost WATCH (#520); the workflow credential guard
  follows transitive credential sources and checks redaction bindings
  (#516); gofmt drift is cleared in `core/` (#515, #521); and the Grafana
  overview dashboard shows real approval and dispatch panels, checked by a
  dashboard contract workflow (#500).
- Helm chart publication now waits for successful published-image smoke tests
  (#493). A failed, cancelled or skipped image job prevents the chart from
  being published with missing images.
- CI workflows mask generated credentials (#431): new
  `tools/scripts/github_actions_mask_env.sh` and
  `tools/scripts/workflow_credential_guard.py`, applied to the nightly,
  integration-nightly, e2e, platform-smoke, demo-mock-bank-e2e and
  edge-fake-hook-e2e workflows, with guard tests that preserve generator
  failures and failure artifacts.
- Star Tracker: dropped the timestamped stargazer media type (#406), then fell
  back to count-only tracking when no `STARGAZER_PAT` secret is present (#409).
- GitHub Actions bumps: codeql-action/analyze 4.37.2 (#395), setup-python 7
  (#396), sticky-pull-request-comment 3.0.5 (#397), gh-action-pypi-publish
  1.14.1 (#398), setup-go 7 (#399), and SHA bumps in `ci.yml`, `docker.yml`
  and `docker-main.yml` (#441: #411-#415).
- GitHub Actions bumps folded in #467: codeql-action init, autobuild and
  analyze pinned together at 4.38.3 (#458 had moved only autobuild, which
  CodeQL rejects), setup-node 7, cache 6, docker/login-action 4.6.0 and
  docker/setup-qemu-action 4.4.0. Dependabot now groups
  `github/codeql-action*` and ignores orval minor updates (#467).
- GitHub Actions bumps folded in #474: codeql-action/upload-sarif 4.38.3
  (#470), gh-action-pypi-publish 1.14.2 (#471), golangci-lint-action 9.3.0
  (#472) and pnpm/action-setup 6.1.0 (#473).
- Dependabot defers the semver-major dashboard updates that need Node 22 or a
  migration (`@tanstack/react-table` 9, vitest 5, jsdom 30, msw 3); dashboard
  CI runs Node 20 from `dashboard/.nvmrc` (dda9f0aa).
- The handshake interop test's pinned NATS server version follows the
  nats-server dependency (2.14.6 in #441, 2.15.1 in c7d33432).
- README refreshed for adoption clarity: one Quickstart flow, a fixed dead
  link, and SDK links pointing at the published PyPI/npm packages (#405).
- Line endings renormalized to match `.gitattributes`; content-identical
  (#407).
- CI masks runtime-minted credentials before first use (#487): production
  gates 9 and 16 and the e2e admin login register every runtime-minted
  password, session and API key with `::add-mask::` right after it is
  generated or received, fail the run when registration fails, and print
  only the status of credential-endpoint responses. The contract test
  `tools/scripts/runtime_credential_masking.test.sh` runs in the Lint job.
- `.github/workflows/recover-dashboard-v1.2.0.yml` stays on main as a
  read-only check that verifies the recovered dashboard 1.2.0 digest
  without registry writes, and the dashboard Vitest step keeps console
  diagnostics alongside the JUnit report (#495).
- GitHub Actions bumps: the codeql-action group (upload-sarif, init,
  autobuild, analyze) 4.38.3 -> 4.39.1 (#477), codecov-action 7.1.1 (#478),
  docker/build-push-action 7.4.0 (#479), github-action-benchmark 1.22.2
  (#480) and docker/setup-buildx-action 4.4.1 (#481).
- The handshake interop test derives the embedded NATS server version from
  build information instead of a hand-edited literal, with a `go list -m`
  fallback for Go releases before 1.27 whose test binaries record no
  dependencies; the bus reconnect test waits for the restored subscription
  (#486).
- README rewritten: unsourced analyst statistics and the integration-pack
  count removed, the comparison matrix replaced with an agent-stack layer
  map, and the per-repository license split and versioning streams stated
  (#488).
- Release history reconciled (#489): the `[v1.2.0]` section split out of
  `[Unreleased]`, older entries moved under "Earlier changes", and
  `docs/release-notes/v1.3.0.md` added.

Direct commits without PR numbers: c7d33432 (dependency consolidation),
dda9f0aa (Dependabot deferrals), 832236ad (compat memory pointer reads) and
d2f6ec2b (soak memory-drift gate).

## [v1.2.0] - 2026-07-21

Tagged at 3244b541 on 2026-07-21. The
[GitHub Release](https://github.com/cordum-io/cordum/releases/tag/v1.2.0) was
published on 2026-10-17 without binary assets.

The original image run missed the dashboard. On 2026-10-27, dashboard
`1.2.0` was recovered from the exact tagged source and published to GHCR and
Docker Hub for `linux/amd64` and `linux/arm64`, with SBOMs, provenance and
keyless signatures. Anonymous native pulls, signature and health checks
[passed](https://github.com/cordum-io/cordum/actions/runs/40509395712), as did
an isolated fresh installation of the published Helm chart. The existing chart
and floating image aliases were unchanged by the repair. The recovered
dashboard uses the
[recovery workflow signing identity](https://github.com/cordum-io/cordum/blob/a0350ab9a47430ef4c03bd242815dd4911016210/.github/workflows/recover-dashboard-v1.2.0.yml),
so its verifier must use that exact branch identity rather than the normal
release-tag identity.

Changes on main from v1.1.0 (6835c06b) to the v1.2.0 tag.

### Security

#### CAP + scheduler/gateway — authenticated P-256 worker proof and bound session authority replace self-asserted handshake trust (2026-07-19, task-a4b71af7)

- Landed in #389, with a follow-up for the same task in #390.
- Added one protobuf challenge/authenticate/result contract on
  `sys.worker.handshake.challenge` and
  `sys.worker.handshake.authenticate`. Scheduler-signed P-256 challenges,
  worker P-256 proof, tenant/worker/agent/key/audience correlation, atomic Redis
  challenge consumption, and Ed25519 active-session state are all required
  before a token is minted. The fixed audience is `cordum-scheduler`.
- The legacy generic capability `Handshake`, old handshake/renew subjects,
  heartbeats, NATS identity, and one-time bearer credentials cannot mint a
  session. In WARN, tokenless heartbeat/capability data is telemetry only and
  cannot refresh trusted liveness/readiness or the dispatch snapshot.
- Stable Go, Python, and Node CAP artifacts expose equivalent public worker
  trust APIs, strict validation, lifecycle/renewal, and installed-artifact real
  NATS interoperability evidence. Renewal requires the current bound token and
  replaces/revokes the prior JTI.
- Scheduler/gateway boot now requires an explicit compatible class:
  `off` only with `authority`, or `warn`/`enforce` with
  `warn`/`telemetry`. The recommended rollout remains `off`+`authority` ->
  `warn`+`warn` -> `enforce`+`telemetry`. Active handshake
  refuses legacy `WORKER_ATTESTATION=warn|enforce`, partial/mismatched P-256
  scheduler proof, missing Ed25519 signing/trust authority, or unavailable
  Redis/config/audit dependencies.
- Compose, release/HA Compose, Kubernetes base, and Helm ship the explicit
  compatibility default `off`+`authority`. Helm active mode accepts secret refs
  only and fails rendering on incomplete proof/signing refs. The strict
  deployment validator and its mutation self-test are required in CI lint.
- Documentation now covers enrollment, rotation/revocation, renewal,
  least-privilege NATS TLS/auth/ACLs, secret-safe diagnostics, strict rollout
  and rollback, and rejection remediation. No certification, adopter, or
  external interoperability claim is implied by repository-local evidence.

#### core/controlplane/scheduler + gateway + core/workflow — control-plane service tokens + subject-binding harden the session-token gate for enforce (2026-06-03, task-948d913b)

- Landed in #341.
- Three entangled hardenings of the Phase-2 session-token gate (`CORDUM_SDK_HANDSHAKE`) so it can run in `enforce`:
  - **Internal-broadcast auth (CodeRabbit PR #326 #7).** Under enforce, peer schedulers dropped the control plane's OWN internal `JobResult`/`JobCancel` broadcasts (they carried no auth token), so a cancel flipped the local job store but never propagated across schedulers. Fixed with a stateless, short-TTL (~5m) Ed25519 **service token** (`typ=cordum-service`, synthetic `_system` tenant) minted by each producer with the signing key it already holds and verified by a peer with `checkActive=false` — no Redis active record (a service token is unrevocable-by-design, bounded by the short TTL + key rotation). New neutral package `core/auth/servicetoken` (imports only `core/policysign` + stdlib — proven no import cycle) owns the mint primitive + the reserved-identity allowlist `{cordum-scheduler, api-gateway, workflow-engine}` as the single source of truth. Explicitly NOT a `SenderId/RequestedBy==defaultSenderID` exemption (that field is worker-forgeable). Attached at the scheduler's three self-reject emitters, the gateway cancel-ack result + cancel broadcast (cancel-ack `JobResult.WorkerId` is now set to `api-gateway` so the binding accepts it), and the workflow-engine cancel.
  - **Forge vuln (subject-binding) — found in review, not by CodeRabbit.** `verifySessionToken` switched on the verdict but DISCARDED `result.Claims`, so a provisioned worker A holding its OWN valid token could publish `JobResult{WorkerId:"w-victim"}` / `JobCancel{RequestedBy:"w-victim"}` and drive a victim job to SUCCEEDED/cancelled. The gate now binds `strings.TrimSpace(Claims.Subject) == packet identity` AND `safeSenderID(packet) == packet identity` on every token-verified packet (the warn/off/token-less paths, where Claims is nil, are intentionally untouched) and rejects + logs a SECURITY event on mismatch (never logging the token).
  - **Fail-open foot-gun (strict boot).** A typo'd `CORDUM_SDK_HANDSHAKE` (e.g. `enforse`) silently degraded to warn/admit. `buildSessionTokenMiddleware` now uses `ParseHandshakeModeStrict`, which refuses to boot on any non-empty value that does not round-trip to `off`/`warn`/`enforce`. The lenient `ParseHandshakeMode` is retained for non-boot callers.
- Non-spoofable rests on TWO jointly-required guards (omitting either reopens the hole): (1) the signed `typ` header is asserted on BOTH verify paths (a worker's `cordum-session` token cannot ride the no-active-check service path, and a service token cannot be presented as a worker token), and (2) the reserved control-plane identities are reserved at handshake-issue time, so a worker can never handshake AS a service and obtain a real worker token whose Subject impersonates a control-plane service.
- **Behavior change:** a typo'd `CORDUM_SDK_HANDSHAKE` now refuses to boot (previously degraded silently to warn). **New requirement:** the workflow-engine now needs the shared Ed25519 signing key (it loaded none before); enabling `enforce` fleet-wide requires the key deployed to scheduler + api-gateway + workflow-engine first, so `enforce` stays OFF until then. Cross-service admit/reject matrix verified by `TestEnforce_CrossServiceBroadcastMatrix`. General-purpose platform security hardening (demo-neutral).

#### Security fixes from the v1.2.0 cycle (#335, #336, #362)

- MCP agent identity lookups are scoped to the request tenant and fail closed
  when it is absent; previously an empty-tenant lookup let an authenticated
  tenant assume another tenant's MCP identity (#362).
- The scheduler keeps the delegation dispatch token on retryable failures
  instead of clearing it before lineage is persisted (#362).
- The safety kernel runs input scanners on THROTTLE decisions too, and the
  file/URL policy load uses the same signature verifier as the Redis bundle
  path, honouring `CORDUM_POLICY_STRICT` (#362).
- `handleApproveJob` fails closed (503) when the tenant lookup errors (#362).
- Go stdlib and module CVEs reported by govulncheck: go.mod requests the
  go1.26.5 toolchain and golang.org/x/net moved to 0.55.0 (#362).
- MCP approval resolution is scoped by tenant (#336).
- The safety kernel fails closed on an unreadable result pointer in gRPC
  `CheckOutput` and on truncated output scans (#335).

### Added

- GitHub Copilot (VS Code agent mode) governed through Cordum's MCP server:
  `cordumctl mcp attach --client vscode` emits Copilot's `mcp.json`, tool calls
  are recorded as Copilot audit sessions in a Redis-backed store, and
  `X-Copilot-Session-Id` links jobs to the session (#370).
- GitHub Copilot agent hooks: `cordum-hook copilot <event>` routes chat turns
  and tool actions through the existing Edge hook stack (#371).
- LLM-proxy ingest endpoint `POST /api/v1/edge/llm/events` for governing
  Copilot chat turns, behind `CORDUM_EDGE_LLM_INGEST_ENABLED` (default off)
  (#372).
- Edge approvals on the dashboard Approvals page (`?lane=edge`); approval
  listing accepts session_id-only queries, and the default Edge approval TTL
  is 20 minutes instead of 5 (#342).
- Edge classifier routes Bash file arguments and Grep/Glob paths through
  secret-path detection, so the deny-secret-reads policy applies regardless of
  tool (EDGE-073); the Claude Code launcher fails closed in every policy mode
  except observe (#363).
- `cordumctl edge doctor` reports the effective fail-open/fail-closed posture
  and gains a `--fail-closed` flag; the Edge docs qualify their enforce
  fail-closed claims (#391).

### Changed

- **Telemetry behavior change:** the default `local_only` telemetry mode now
  sends at most one successful install ping and one first-use ping to
  `telemetry.cordum.io`; set `CORDUM_TELEMETRY_MODE=off` for zero outbound
  calls (#363).
- Go 1.26: the go directive moved to 1.26.3 and CI pins Go 1.26.x (#380).
- Go module bumps: golang.org/x/net 0.55.0 (#377), go-deps group with
  22 updates (#393), and golang.org/x/crypto 0.52.0 in `sdk` (#379).
- Dashboard bumps: vite 8.0.16 (#348) and the dashboard-deps group with
  48 updates (#388). `sdk/typescript` bumps: vite 8.0.16 (#349), js-yaml and
  @redocly/openapi-core (#378).

### Fixed

- Scheduler critical-section state writes use the lock-fence context, so
  writes after lock-renewal abandonment no longer race the takeover handler
  (#339).
- The audit buffer drains queued events on `Close` with a fresh bounded
  context instead of dropping them with `context canceled` (#337).
- `github.com/cordum-io/cap/v2` repinned off a deleted CAP commit, restoring
  builds without a warm module cache (#392).
- A gateway shadow-exception test no longer uses a hardcoded expiry date that
  had passed (#361).

### CI and documentation

- Full CI and CodeQL run on stacked `moe/**` pull requests (#340).
- Scheduled and PR workflows recovered: license env isolation, live workflow
  gates, nightly soak over trusted TLS (#382).
- Dependabot configuration for Go modules and dashboard npm dependencies
  (#353).
- GitHub Actions bumps: golangci-lint-action 9.2.1 (#330), cosign-installer
  4.1.2 (#334), docker/metadata-action 6.1.0 then 6.2.0 (#331, #383),
  docker/login-action 4.2.0 (#332), codeql-action 4.36.2 (#333),
  codeql-action/upload-sarif (#386), codeql-action/analyze 4.37.1 (#385),
  trivy-action (#344), download-artifact 8 (#346), github-script 9 (#345),
  codecov-action 7.0.0 (#343), setup-helm 5.0.0 then 5.0.1 (#347, #384),
  find-comment 4.0.0 (#369), setup-qemu-action 4.1.0 (#367), setup-node 6
  (#365), pnpm/action-setup 6.0.9 (#364), checkout 7 (#374), cache 5 (#366),
  lychee-action 2.9.0 (#387).
- `SECURITY.md` replaces unsupported maturity claims (#381).

## Earlier changes (recorded under [Unreleased] up to v1.1.0; not split per release)

### Added

#### tools/scripts — landing vet gate catches a committed *_test.go with dropped impl before squash-merge (2026-06-02, task-fd1c736c)

- New `tools/scripts/landing_vet_gate.sh` runs `go vet ./...` over the root module **and** the separate `sdk/` module (root `go vet ./...` does not descend into nested modules) and exits non-zero on any vet error. The governor runs it before squash-merging the shared consolidation branch into `main` (mandatory whenever the batch touches any `*_test.go`) and refuses to merge on failure. It catches the "cascade-drop" class — a checkpoint that COMMITS a `*_test.go` while DROPPING the production impl it references (which left the `cmd/cordum-scheduler` + `core/controlplane/scheduler` test packages uncompilable during the task-5c18f890 landing) — in seconds at landing instead of ~10 min later in the CI `test` (`-race`) / `lint` (`vet`) jobs, where it blocks unrelated tasks. `go build ./...` does NOT catch this (it ignores `_test.go`). Documented in `docs/processes/per-task-checklist.md`. Demo-neutral landing-process hardening.

#### core/mcp - destructive taint-lookup fail-closed flag (2026-05-31, task-098b8d02)

- Added default-OFF `CORDUM_MCP_TAINT_FAILCLOSED_DESTRUCTIVE`: when enabled, a destructive MCP call whose session-taint lookup errors is held with `REQUIRE_HUMAN` (`taint_lookup_unavailable_failclosed`) instead of proceeding as clean. Read-side taint persist remains fail-open, tainted destructive calls still hard-DENY with `session_tainted_prompt_injection`, and flag-OFF preserves the existing fail-open behavior for compatibility.

#### core/edge/shadow/ci — GitLab CI / Jenkins / Buildkite / CircleCI shadow detectors (2026-05-18, task-5d8c904c, EDGE-143.3)

- `core/edge/shadow/ci/` (new package) — observe-only shadow detectors for the four additional CI providers covered by design doc §8.2–§8.5. Files: `provider.go` (shared types: `Provider` enum aliasing `shadow.CIProvider*` constants, `Run` snapshot, `OIDCClaims`/`OIDCConfig`/`OIDCClaimsProvider`/`OIDCTokenProvider`, `TenantResolver` interface, `ProviderScanner` interface, `Observer` interface + `nopObserver`, `Config`, bounded scan constants `MaxRunsPerScan=30`/`MaxBuildsPerScan=30`/`MaxResponseBodyBytes=2 MiB`/`DefaultHTTPTimeout=15s`); `detector.go` (`Detector` orchestrator + `EmitRun` shared pipeline calling exactly one `shadow.Store.CreateFinding` per run with `SourceType=ci`, `CIProvider` set to the exact provider enum, §6.3/§6.4 resolved tenant/principal, §14 false-positive controls, `SignalSet`/`Confidence`/`FirstSeen`/`LastSeen`/`RetentionClass=ShadowRetentionDefault`); `oidc.go` (generic coreos/go-oidc/v3 verifier + `LoadOIDCConfigFromEnv` implementing Q6 binding ruling — GitLab.com SaaS default `https://gitlab.com`, self-hosted GitLab + Jenkins/Buildkite/CircleCI operator-only, literal `disabled` forces tier-2 fallback); `mapping.go` (`DefaultResolver` with §6.3 OIDC→org/repo→quarantine and §6.4 oidc_subject→workflow_actor→unknown precedence); `redaction.go` (`RedactCIPath` per-provider scheme prefixes + URL-query strip + `shadow.RedactPath`; `SanitizeEvidenceText` with `secretLikePatterns` including GitLab `glpat-` PAT shape; `SanitizeEnvKeys` 64-byte cap + dedup; `capEvidenceSummary` runs `shadow.StripSecretMarkers` as defense-in-depth before bounding to `shadow.MaxEvidenceSummaryBytes`); `observer.go` (`PrometheusObserver` with bounded `source_type` label clamped to `gitlab_ci|jenkins|buildkite|circleci|other`); `http.go` (shared minimal read-only HTTP client with bearer/token-header/basic-auth injection, `io.LimitReader` body cap, `redactURLForError` strips scheme://host + query from wrapped errors); `gitlab.go` / `jenkins.go` / `buildkite.go` / `circleci.go` (per-provider scanners over native read API surfaces). No new external dependencies — the four scanners share one minimal HTTP client rather than vendoring `xanzy/go-gitlab` (archived March 2025) or `go-buildkite/v3`. 23 focused tests under `core/edge/shadow/ci/` covering OIDC fallback per provider (8), tenant/principal precedence (6), per-provider end-to-end emit (4), observer bounded labels (2), redaction + env-key dedup (5), cross-provider observe-only-via-HTTP-method assertion (1). Q6 binding governor ruling lives on `comment-a17f4f1c` on `task-de50a293`.

#### core/mcp — Cross-process MCP retry-dedupe via Redis SETNX (2026-05-18, task-4e5d34d2)

- `core/mcp/dedupe_store.go` (new) introduces the `DedupeStore` interface (`LoadOrStore`/`Store`/`Delete`) plus `NewInProcessDedupeStore()` (sync.Map-backed default) and public constants `MCPDedupeKeyPrefix = "mcp:dedupe:"` + `MCPDedupeTTL = 10m`. `core/mcp/dedupe_redis.go` (new) adds `RedisDedupeStore` (SET NX EX MCPDedupeTTL winner-selection, GET decode on NX-miss, in-process fail-soft on any Redis error per taskRail #3) and `SelectDedupeStore(hint, client)` honoring `CORDUM_MCP_DEDUPE_BACKEND={redis,memory}` (defaults to Redis when client wired, in-process otherwise; unknown values fall back to in-process without panic). `ToolCallDeps.DedupeState` type changed from `*sync.Map` to `DedupeStore`; `dedupeBegin`/`dedupeFinish` now handle both backends with a 50ms poll + MCPDedupeTTL deadline-breaker on the Redis loser path. `core/controlplane/gateway/mcp_policy_wire.go` passes `s.jobStore.Client()` into `BuildMCPPolicyDeps` so multi-instance HA gateway deployments collapse identical retries across instances; today's single-instance gateway keeps in-process semantics. Test coverage: `core/mcp/dedupe_redis_test.go` (6 tests including TestRedisDedupeStore_CrossProcessCollapses), `core/mcp/policy_evaluate_dedupe_inprocess_test.go` (4 tests including error-delete + ctx-cancel waiter contracts), `core/controlplane/gateway/mcp_policy_wire_dedupe_backend_test.go` (5 backend-selection tests).

### Fixed

#### cmd/cordum-scheduler — /health handler deps are now race-free during startup (2026-06-02, task-db950d76)

- The scheduler metrics/health HTTP server is started in a goroutine (`ListenAndServe`) with `healthDep` already registered as the `/health` handler, but its backing pointer fields (`jobStore`/`bus`/`safetyClient`) were assigned later on the main goroutine after multi-second blocking dependency init (Redis/NATS/safety-kernel construction). `healthDeps.ServeHTTP` reads exactly those three fields, and the struct had no synchronization — so a `/health` request landing in the startup window was an unsynchronized concurrent read/write (a genuine data race under the Go memory model and a `go test -race` failure, the canonical CI gate). Functional impact was benign (nil-checked fields read as `degraded`/503, the correct mid-startup answer); the real cost was UB / torn-pointer read + a flaky `-race` CI signal. **Fix:** `healthDeps` now carries a `sync.RWMutex`; a new `setDeps` publishes the three fields under the write lock and `ServeHTTP` snapshots them under the read lock before doing its (slower) Ping I/O outside the lock. The mutex (rather than reordering the server start to after dep wiring) is deliberate so `/health` keeps serving a correct `degraded`/503 liveness answer throughout dep init instead of refusing connections — avoiding a liveness probe killing the pod during slow startup. Readiness probes (which close over already-assigned locals) were never affected. A focused reproduction (`health_race_test.go`: 8 concurrent `/health` readers vs. a `setDeps` writer) is clean (`-race` verified in Linux/WSL CI per `CLAUDE.md`; this box is CGO-off, so `-count=3` is the local substitute). Confined to `cmd/cordum-scheduler/main.go` (+ `health_race_test.go`). General-purpose platform fix (demo-neutral).

#### cmd/cordum-scheduler + core/controlplane/scheduler — restored the dropped Phase-2 session-token wiring (2026-06-02, task-5c18f890 re-land via task-db950d76)

- task-5c18f890's worker session-token trust gate was QA-approved, but its implementation was partially lost during a shared-branch land-deliverables cascade (impl stranded in a stash while its tests were committed), leaving the `cmd/cordum-scheduler` and `core/controlplane/scheduler` test packages failing to compile (`undefined: buildSessionTokenMiddleware`; `*Engine has no method WithSessionMiddleware`) — a CI `go test ./...` build break that also blocked task-db950d76. **Fix:** restored verbatim from the approved change — `cmd/cordum-scheduler/main.go` `buildSessionTokenMiddleware`/`newSessionTokenMiddleware` + the `CORDUM_SDK_HANDSHAKE` wiring (back-compat admit when unset/off; fail-closed under `enforce` without key material; warn degrades to admit); `Engine.WithSessionMiddleware`; and the typed-first `auth_token` reads in `authTokenFromPacket`/`extractSessionToken` (cap/v2 `BusPacket.auth_token` field 18, with the legacy unknown-field fallback retained). The full approved suite (`session_middleware_test.go`, `engine_session_wiring_test.go`, `engine_session_verify_test.go`, `token_middleware_test.go`) now compiles and passes. The incomplete landing is tracked for re-QA in a follow-up ticket. General-purpose platform security fix (demo-neutral).

#### core/controlplane/safetykernel — decision cache no longer serves a stale ALLOW after an agent risk-tier/classification escalation (2026-06-02, task-8e3812d4)

- The decision-cache key (`cacheKeyForRequest`) hashes only the `PolicyCheckRequest` proto (minus `JobId`) plus the policy snapshot, computed BEFORE `enrichAgentContext` resolves the agent's `RiskTier`/`DataClassifications`/`Name`/`Team` from the (mutable) `AgentIdentityStore` into the local `PolicyInput` — and `matchRule` gates on those fields. Because `getCachedDecision` invalidates only on `policyVersion` + expiry, escalating an agent in the store (with no change to request bytes or policy) left a previously-cached ALLOW served for up to the cache TTL — a policy that should now DENY/REQUIRE_HUMAN kept serving the stale ALLOW; the 30s agent cache compounded the window. Severity LOW because the decision cache is off by default (`SAFETY_DECISION_CACHE_TTL` unset = 0); it only bites deployments that enable decision caching for horizontal scaling. **Fix:** requests carrying an `agent_id` label now bypass the decision cache (read AND write) when an agent store is wired — mirroring the existing velocity and action-descriptor bypasses — so an agent request always re-evaluates against the current identity and no cached ALLOW can outlive an escalation. The bypass is gated on `s.agentStore != nil`, so the label stays inert (and caching is preserved) for deployments without agent enrichment; non-agent requests and the cache-off default path are unchanged, and there is no extra Redis round-trip (the chosen bypass avoids the alternative of folding a store version/etag into the key). Confined to `core/controlplane/safetykernel/kernel.go` (+ tests). General-purpose platform security fix (demo-neutral).

#### dashboard — usePolicyAccess now fails CLOSED while auth-config is undefined (loading / fetch error) (2026-06-02, task-9cb66eb5)

- `usePolicyAccess` (`dashboard/src/hooks/usePolicyAccess.ts`) derived `requiresAuth = Boolean(!!authConfig && (...))`, so while `authConfig` was undefined — every initial render before `/auth/config` resolves, and persistently if that request 403s/errors/times out (`useAuthConfig` is a plain `useQuery` with no `initialData`) — `requiresAuth` collapsed to `false` and `derivePolicyAccess` returned EVERY capability `true` (`canEdit`, `canPublish`, `canRelease`, `canManageOutputRules`, `canManageTenants`; `isReadOnly:false`). Privileged affordances (Edit, Publish, Rollback, Release/Deny from quarantine, Manage tenants) rendered clickable for unauthenticated/viewer users on every policy-governance page load and permanently on auth-config fetch failure — the exact opposite of the sibling `usePermission`, which deliberately treats `authConfig === undefined` as fail-CLOSED (and has a passing test for it). **Fix:** `usePolicyAccess` now returns a fail-closed result (all caps `false`, unconditionally — so an admin mid-load is denied too) while `authConfig` is undefined, mirroring `usePermission`; the no-auth allow-all branch only triggers once the config has RESOLVED with every auth mode confirmed disabled (genuine no-auth deployments still work). The first render now denies, so there is no flash-of-allowed (deny → maybe-allow, not allow → retract). The backend Safety Kernel remains the real enforcement boundary; this corrects the client-side display contract. The parallel `ProtectedRoute` fail-open (mounts protected pages on auth-config error/undefined) is tracked as a follow-up in task-d59f3df2. Confined to `dashboard/src/hooks/usePolicyAccess.ts` (+ test); `src/api/generated` untouched. General-purpose platform (dashboard) security fix (demo-neutral).

#### dashboard — ProtectedRoute now fails CLOSED while auth-config is undefined (loading placeholder / error redirect) (2026-06-02, task-d59f3df2)

- `ProtectedRoute` (`dashboard/src/components/ProtectedRoute.tsx`) derived `requiresAuth = !!authConfig && (password_enabled||user_auth_enabled||saml_enabled||oidc_enabled)`, so while `authConfig` was undefined — every initial render before `/auth/config` resolves, and persistently if that request 403s/errors/times out (`useAuthConfig` is a plain `useQuery` with no `initialData`) — `requiresAuth` collapsed to `false`, `isAuthorized` became `true`, and the protected shell (`AppShell` + governance pages) MOUNTED for an unauthenticated user; the redirect-to-login effect (gated `!authLoading && !isAuthorized`) never fired because `isAuthorized` was already `true`. Same root cause as the sibling `usePolicyAccess` fail-open (task-9cb66eb5), one layer up (page MOUNT vs. affordance display). **Fix:** the gate is now three-state — while `authLoading` it renders a `role="status"` loading placeholder (the existing `LoadingScreen`) instead of mounting children or redirecting; once loading is done a missing config (`!authConfig`, covering an undefined/null error response) keeps `requiresAuth=true` so an unauthenticated user is redirected to `/login?returnUrl=…`; a RESOLVED config with every auth mode disabled still mounts (genuine no-auth deployments unaffected). The derivation is stateless, so a transient `/auth/config` error that later refetches re-evaluates and mounts (no latched-denied), and `/login` is rendered outside the protected tree so the error-state redirect cannot loop. The live-app gate is the fail-closed `useRequireAuth`/`ProtectedRoutes`, and the backend Safety Kernel remains the real enforcement boundary, so this closes a display-only page-shell mount / info-disclosure on a (currently unwired) latent component. Confined to `dashboard/src/components/ProtectedRoute.tsx` (+ `oidc-auth-gate.test.ts`, 5 added cases); `src/api/generated` untouched. General-purpose platform (dashboard) security fix (demo-neutral).

#### core/mcp — in-process session-taint store is now bounded (TTL + max-entry cap) (2026-06-02, task-e8960f8d)

- `inProcessTaintStore` (`core/mcp/taint_store.go`) wrote `s.m[key] = taint` with no TTL, no size cap, and no eviction (clean reads never delete, by design), accumulating one permanent entry per distinct `(tenant, session)` that ever tripped the prompt-injection scanner — for the whole process lifetime. This store is used when Redis is absent / `CORDUM_MCP_TAINT_BACKEND=memory`, AND as the per-instance fallback `RedisTaintStore` writes into on ANY Redis error. Because MCP/edge session ids are largely client-supplied, an attacker repeatedly tripping the scanner across fabricated session ids could drive monotonic map growth (memory-exhaustion DoS); a long-running single-instance or Redis-degraded gateway leaked under organic load too. **Fix:** the store is now bounded two ways, mirroring its siblings (`filterCache`'s cap+eviction and `RedisTaintStore`'s TTL): a per-entry TTL (resolved from `CORDUM_MCP_TAINT_TTL` / `defaultTaintTTL` = 1h, so the memory backend matches the Redis lifetime) checked on `GetTaint` and swept opportunistically, plus a `maxInProcessTaints` = 10 000 cap with batched oldest-by-expiry eviction (expired entries dropped first; if still over cap, the oldest are dropped to a low watermark in one sweep, so eviction amortizes to ~O(1) per write rather than O(n)). The bound is **fail-safe**: a missing/expired taint is the clean-case default, so eviction can only ever lose a taint (degrading the defense-in-depth content layer for one call — which still gets its own primary action-gate authorization — never fabricating one); a tainted session stays tainted within the cap+TTL. The Redis-backed store's TTL behavior is unchanged; the bound also protects the Redis-error fallback path. Confined to `core/mcp/taint_store.go` (+ tests). General-purpose platform hardening (demo-neutral).

#### core/controlplane/gateway/policybundles — replay/evals/simulation bundle merge now matches the kernel (install-recency + rule-ID dedup) (2026-06-02, task-0ba2bc0d)

- The gateway policy-bundle merge behind policy REPLAY, the EVALS runner, simulation, edge tier-evidence, and the Global policy view (`BuildPolicyFromBundles` → `MergeSafetyPolicies`) diverged from the authoritative safety-kernel merge: it sorted bundles ALPHABETICALLY (never reading `installed_at`) and appended rules with NO duplicate-id detection, while the kernel (`loadFragments`/`mergePolicies`) orders by `installed_at` ascending (recency wins) and dedupes rule ids last-seen-wins. Because `SafetyPolicy.Evaluate` is first-match, two co-installed bundles defining the same rule id with different decisions made replay/evals return the alphabetically-first bundle's decision while production returned the most-recently-installed one — so the tooling operators use to validate policy before rollout could predict ALLOW where production DENYs (or vice-versa). `MergeSafetyPolicies` also dropped `InputRules` entirely on multi-bundle merges. **Fix:** `BuildPolicyFromBundles` now mirrors `loadFragments` with two passes — PASS 1 hashes `{key, content}` in alphabetical order (so the `cfg:<sha>` snapshot stays install-order-independent), PASS 2 merges fragments by `installed_at` ASC with a bundle-key alphabetical tiebreak (new `bundleInstalledAt` mirrors the kernel's `fragmentInstalledAt`); `MergeSafetyPolicies` now dedupes Rules, OutputRules **and** InputRules by id last-seen-wins via a shared generic `mergeRulesByID` helper, matching `mergePolicies`. Replay/evals/simulation/tier-evidence/global now produce the same first-match decision production enforces. Single-bundle / no-duplicate behavior and the snapshot hash are unchanged. Confined to `core/controlplane/gateway/policybundles/{bundles.go,merge.go}` (+ tests); also repointed stale doc comments in `core/controlplane/safetykernel/global_policy.go` that wrongly attributed `FromSafetyPolicy`'s merged policy/snapshot and invariant precedence to the gateway's `BuildPolicyFromBundles`/`MergeSafetyPolicies` (the kernel actually uses `loadFragments`/`mergePolicies` and `applyKernelInvariants`; the safetykernel package makes zero code calls to the gateway funcs). The durable DRY follow-up — extracting ONE shared merge used by both the kernel and the gateway — is tracked in task-48567e75. General-purpose platform tooling-integrity fix (demo-neutral).

#### core/{infra/config,controlplane/safetykernel,controlplane/gateway/policybundles} — kernel adopts the gateway's any-enable OutputPolicy cross-fragment merge; per-caller merge option collapsed (2026-06-02, task-198acafd)

- Follow-up to task-48567e75 (which extracted ONE shared `config.MergePolicies` for the kernel loader + gateway bundle compiler but PRESERVED two residual divergences behind a `PolicyMergeOptions.MergeOutputPolicy` flag). The kernel cross-fragment merge kept only the oldest (base) fragment's `OutputPolicy` and ignored later fragments, while the gateway OR-merged `OutputPolicy.Enabled` and took the first non-empty `FailMode` — so for multiple bundles disagreeing on output policy, replay/evals/simulation (gateway) predicted output scanning ENABLED while the kernel enforced the oldest fragment's setting (the same replay-vs-prod gap class task-0ba2bc0d fixed for rules). **Fix:** the any-enable + first-non-empty-`FailMode` semantics are now the SINGLE canonical behavior for both callers — the kernel adopts the gateway's rule, so a guard enabled by ANY bundle stays enabled (fail-safe, consistent with the default-deny/fail-closed kernel rail and with both sides' invariants overlay, which already any-enabled `OutputPolicy`). `PolicyMergeOptions` (and the `MergeOutputPolicy` flag) is removed; `MergePolicies(base, extra)` is now optionless and both `safetykernel.mergePolicies` and `policybundles.MergeSafetyPolicies` delegate to it identically, so kernel and gateway produce identical `OutputPolicy` for multi-bundle inputs. The second divergence (gateway `CloneSafetyPolicy` dropping `SafetyPolicy.RequireHuman`, read by the kernel at `kernel.go:1530`) was already resolved by task-48567e75's shared clone, which preserves it; a regression test pins it. Single-bundle / common-case behavior is unchanged (any-enable only affects multi-bundle disagreement, and only ever flips `Enabled` false→true — never weakening output scanning). The kernel-enforcement change (oldest-wins → any-enable) was governor-signed-off. Confined to `core/infra/config/policy_merge.go` + the two delegating callers (+ tests). General-purpose platform tooling-integrity fix (demo-neutral).

#### core/controlplane/safetykernel — rules referencing an unknown scanner are now observable, not silently inert (2026-06-02, task-0c508199)

- `scanWithScanners` (`core/controlplane/safetykernel/output_policy.go`) silently `continue`s past any rule scanner/detector name not in the loaded registry, and neither `compileInputRules` nor `compileOutputRules` validated the names — so a single typo (`pii_detector` for `pii`) or a custom scanner that failed to load from `output_scanners.yaml` turned an entire `deny`/`quarantine` rule into a silent no-op: `evaluate{Input,Output}Rule` saw no findings → no match → content passed, on a component whose contract is fail-closed/default-deny. **Fix:** `compileInputRules`/`compileOutputRules` now receive the scanner registry (`s.scanners`, wired from `setPolicyWithInvariants`) and call `warnUnknownScanners`, which surfaces every unresolved scanner/detector name as a loud `slog.Warn` (rule id + unknown names + the known-scanner set) plus a registered `cordum_safety_unknown_scanner_total` counter — so the misconfiguration is observable at policy-load/hot-reload time instead of silent. Names are alias-normalized before the lookup (`secret_leak`→`secret`, `code_injection`→`injection`) and validated against the registry's built-ins **and** YAML-loaded scanners. The fix is deliberately **observability-only and behavior-preserving**: it does **not** drop the unknown name from the rule (pruning a rule's only scanner to empty would flip `evaluate*Rule` into a metadata-only **match-all** over-block) and does **not** fail the policy load (one typo must not brick a default-deny kernel). Confined to `core/controlplane/safetykernel/{output_policy.go,input_policy.go,kernel.go}` (+ tests). General-purpose platform security fix (demo-neutral).

#### core/edge/agentd — inline-wait approval now consumes the single-use approval before ALLOW (2026-06-02, task-2c330c82)

- With inline approval wait (the `cordumctl edge claude` default — `launcher_metadata.go:101` hardcodes `CORDUM_AGENTD_INLINE_APPROVAL_WAIT=true`), a `REQUIRE_APPROVAL` evaluate was resolved by `approvalRequiredDecision` → `WaitForApproval` (`POST /api/v1/edge/approvals/{ref}/wait`), a **read-only poll** that never calls `ClaimApproval` / sets `ConsumedAt`. On `Status=approved`, agentd returned `DecisionAllow`, so the record stayed `Status=approved, ConsumedAt=nil` and the EDGE-011 consume-once CAS was side-stepped — the same human approval authorized the destructive action on the inline-wait turn **and** could be consumed once more on a later identical `action_hash` (EDGE-039), i.e. two authorized executions from one approval. **Fix:** inline-wait ALLOW is now gated on a single-use consume CAS performed by that turn — after the wait reports approved, agentd re-issues `/edge/evaluate` carrying the `approval_ref` (`WaitForApproval=false`) so the Gateway's existing `consumeEdgeEvaluateApproval` → `ClaimApproval` CAS runs; ALLOW is returned only when the Gateway confirms the consume, otherwise it fails closed (DENY). A passive "approved" poll no longer authorizes execution. Confined to `core/edge/agentd/{approval_waiter.go,evaluator.go}`; the non-inline evaluate-with-`approval_ref` consume path, the rejection/timeout/degraded DENY paths, and the SafeAllowCache (which never caches `REQUIRE_APPROVAL`/`approval_ref` responses) are unchanged. General-purpose platform hardening.

#### core/workflow — standalone workflow-engine reconciler⇄engine run-lock self-contention fixed (2026-06-02, task-1b101328)

- In the deployed `cordum-workflow-engine` (part of the default compose stack), the engine is wired `WithRunLocker(jobStore)` and the reconciler is handed the **same** `jobStore` (`runner.go:130`/`:152`); both lock `runLockKey(runID)`. The reconciler acquired that key (`RedisJobStore.TryAcquireLock` is a non-reentrant `SetNX`), then — still holding it — called `engine.HandleJobResult`/`StartRun`, which re-acquired the **same** key via the engine's `lockManager`, hit contention, and returned `nil` doing **no work** (no error logged; the bus ACKs). Net: every `JobResult` delivery and every stuck-run reconcile was a fail-silent self-no-op — standalone runs never advanced past a dispatched step and stuck runs were never recovered. Invisible elsewhere because the gateway in-process engine (`gateway.go:600`) is built **without** a run-locker. **Fix:** the reconciler and engine now share exactly **one** acquisition of `runLockKey(runID)`. Added `lockManager.acquireLocal` (per-run *local* mutex only) plus lock-held engine entrypoints `handleJobResultLockHeld`/`startRunLockHeld`; the reconciler — which already holds the distributed lock — calls those, so the engine still takes the local mutex (preserving intra-process mutual exclusion, including the no-locker gateway path) but no longer self-contends on the distributed `SetNX`. Engine failures on the reconciler path now **surface** instead of being silently ACK-and-dropped. The reconciler also re-reads the run after its per-step advance loop before stuck-step recovery, since `RedisStore.UpdateRun` is a full-object overwrite. Confined to `core/workflow/{engine.go,engine_state.go,reconciler.go}`; gateway / delay-poller / API paths and the `core/infra/store` lock primitives are unchanged. General-purpose platform hardening (demo-neutral).

#### core/controlplane/gateway — governance health-check now verifies the audit HMAC chain (2026-06-02, task-b119e1d4)

- `governanceHealthDeps.VerifyChain` built `audit.VerifyOptions` without the HMAC key and never inspected `result.HMACSeen`, so for an HMAC-signed chain the HMAC tags were not verified (`HMACVerified=0`) yet `Status` stayed `ok`, mapping to `governance.ChainStatusOK` — a false-green on the `/api/v1/governance/health` chain-integrity factor (same false-green class as the compliance/SOC2-export fix, task-33485ac3). The health check now injects the server's HMAC key when HMAC is enabled (`s.auditChainer.HMACEnabled()` → `HMACKeyForVerify()`, sourced only from the configured chainer, never request input) and fail-closes `ok → partial` (→ `governance.ChainStatusPartial`) when HMAC-tagged events are seen but no key is configured — mirroring `/api/v1/audit/verify` (`handlers_audit_verify.go`). Confined to `core/controlplane/gateway/handlers_governance_health.go`; non-HMAC/dev chains still report `ChainStatusOK` (no over-downgrade). Regression tests in `handlers_governance_health_verifychain_test.go` cover no-key→partial, key→ok, wrong-key→compromised, and non-HMAC→ok. Sibling of task-33485ac3 (found by its DoD#2 sweep).

#### sdk/runtime — heartbeat & handshake BusPacket `trace_id` fix (2026-05-31, task-6e9c230d)

- The SDK worker-runtime heartbeat and handshake publishers emitted `BusPacket`s with an empty `trace_id`. The live path (`runtime.HeartbeatPayload`/`WithMemory`/`WithProgress`, used by every CAP worker) delegates to CAP's `capworker.HeartbeatPayloadWithProgress`, which hardcodes `TraceId:""`; the cordum wrapper's old `applyHeartbeatOptions` left it untouched (and returned the raw payload unchanged on the no-option path). CAP v2.x `ValidateBusPacket` rejects an empty `trace_id`, so the scheduler/gateway bus consumer dropped **every** `sys.heartbeat` (`bus: packet invalid … missing required field(s): trace_id`) → degraded/empty worker-capacity TTL registry and broken pool scheduling. The SDK now stamps `trace_id = workerID` (the natural correlation id, equal to `SenderId`): `sdk/runtime/bus_helpers.go` replaces `applyHeartbeatOptions` with `finalizeHeartbeatPayload`, which always re-stamps `trace_id` (and `created_at` when nil, to satisfy CAP's stricter SDK validator) before applying options; the inline `Worker` heartbeat/handshake builders in `sdk/runtime/worker.go` set `TraceId` in the struct literal *before* signing so it is inside the signed bytes. Two demo workers that build heartbeats inline (`demo/quickstart/worker`, `demo/mock-bank/worker`) were swept for the same omission. `sys.heartbeat` is a non-durable core-NATS subject (no JetStream backlog), so rejects stop the moment each emitter runs the fixed SDK. Regression tests `TestHeartbeatPayload_SetsTraceID`, `TestWorker_HeartbeatPacket_SetsTraceID`, `TestWorker_HandshakePacket_SetsTraceID` assert the published packets pass CAP `ValidateBusPacket`. The upstream CAP root cause (`HeartbeatPayloadWithProgress` hardcoding `TraceId:""`) is tracked separately in task-672ad19a. Sibling fix: the `sys.audit.export` `trace_id` fix in task-15f8c51f.

#### core/mcp — content session-taint scan-coverage hardening (2026-05-31, task-a3871d1b)

- The read-result prompt-injection scan (`scanResultForSessionTaint`) previously concatenated all `Content[].Text` plus `StructuredContent` and truncated at one global 256 KiB cap, so an injection in a field *after* earlier large content — or in `StructuredContent` once `Content` filled the cap, or split across the cap boundary — was never scanned and the session was never tainted, letting a subsequent destructive call through. Replaced `assembleResultScanContent` with `scanResultUnits`: each `Content[].Text` and each `StructuredContent` string leaf is scanned as its own bounded window, oversized fields are split with overlap (so a phrase straddling a boundary is still caught), and scanning stops at the first finding or a total-bytes/window-count DoS budget. Enforcement stays content/shape-aware (no tool-name glob); the clean-session negative control (no taint → delete allowed) is preserved. New `taint_policy_test.go` cases cover boundary, structured-content, overlap, negative-control, and DoS-bounded coverage. The deliberate fail-open taint posture is unchanged; a destructive-path fail-closed recommendation is captured separately (`Monday-demo/artifacts/taint-fail-open-decision.md`) pending governor sign-off.

#### core/audit — SIEM audit export `trace_id` fix (2026-05-30, task-15f8c51f)

- `NATSAuditPublisher.Send` now stamps a non-empty `TraceId` on the `sys.audit.export` BusPacket (correlation-first: `Extra["trace_id"]` → `EventHash` → generated UUID). CAP `ValidateBusPacket` rejects an empty/whitespace `trace_id`, so before this fix the bus NAK-looped **every** audit-export event and the `NATSAuditConsumer` — and therefore all four SIEM sinks (webhook/syslog/Datadog/CloudWatch) — was never reached. Confined to `core/audit/nats.go`; regression test `TestNATSAuditPublisher_SetsTraceID` asserts the precedence and that the published packet passes CAP validation.

#### Cross-cutting Go hygiene fail-closed sweep (2026-05-20, task-0c2d2ffe)

- Binary integrity request-size handling now uses typed `errors.As(*http.MaxBytesError)` detection; Redis MCP upstream registry readiness no longer mutates the clock function during concurrent access; cordumctl atomic settings/config writers fsync temp files before close+rename; `AdvanceFloor` removes temp files on every non-success path; file log ingestion closes the active file on context cancellation; MCP policy dedupe publishes panic errors before re-panicking so duplicate callers fail closed; MCP gateway health now returns 401 when tenant resolution fails.
- Audit webhook export now fails closed when `CORDUM_AUDIT_EXPORT_WEBHOOK_URL` is set without a 32+ character `CORDUM_AUDIT_EXPORT_WEBHOOK_SECRET`, matching the existing short-secret rejection and surfacing unsigned-webhook misconfiguration at startup.

#### core/edge/runtimeingest — Runtime replay correctness sweep (2026-05-20, task-bdd3e81d)

- Runtime ingest replay keys now use `sha256(tenant_id):sha256(collector_id)` under `edge:rt:nonce:*`, preventing delimiter collisions between tenant/collector tuples that contain `:`. **Operator migration:** this key format is wire-incompatible with existing replay-window entries; wait one `ReplayWindowTTL` (1 hour) after deploy for old keys to age out, or flush matching `edge:rt:nonce:*` keys during rollout.
- Runtime ingest append-failure cleanup releases nonce reservations with a detached 5s context so client disconnects/timeouts do not leave orphan replay entries. Parent session/execution validation now caches lookups per request, reducing same-parent 256-event batches to one session lookup and one execution lookup before append.
- Runtime replay opt-out parsing now rejects unrecognized `CORDUM_EDGE_RUNTIME_REPLAY_REQUIRED` values instead of treating typos as the default, and runtime ingestion docs now match the adapter's `RedactionHashNone` behavior plus `invalid_request` raw-field error code.

#### core/controlplane/gateway + core/edge — Approval governance fail-closed audit fixes (2026-05-20, task-433b0830)

- Wired the governance evaluator into nested delegation issuance so scope escalation fires on real handler requests and records the firing governance rule in delegation SIEM audit extras.
- Approval self-approval guards now persist/check composite requester identities (API-key hash + principal) for MCP and Edge approvals; submitter API-key hashes now use 8 sha256 bytes instead of 4.
- Approval reason/note free text is redacted and size-capped before job-label persistence and audit emission; approve/reject audit entries now carry `reason` plus redacted note metadata.
- Edge approval lifecycle cleanup now skips expired tuple approvals, sweeps pending expirations periodically with metrics, removes rejected/expired approvals from action-hash indexes, bounds approval-analytics cache entries, and returns typed claim conflicts for terminal approval states.
- MCP approval handlers no longer echo raw internal errors to clients; they log full details server-side and return generic stable error codes, including `approval_already_resolved` for terminal-state conflicts.

#### core/controlplane — Fail-closed output policy + scheduler retry caps on Redis read errors (2026-05-20, task-8b4077ba)

- Output policy now fails closed when a result-pointer Redis `Get` returns a non-`redis.Nil` error: it emits a WARN with the pointer key and quarantines the output with a `pointer_unreadable` finding instead of scanning empty bytes and allowing by default.
- Scheduler dispatch now preserves retry caps when `JobStore.GetAttempts` is unreadable: max-scheduling and policy `max_retries` gates log WARN context and pessimistically treat the unknown attempt count as the cap, preventing poison-pill redis-timeout retry loops.

#### core/{controlplane/gateway/auth,edge} — Audit-fix: SSRF hardening (MCP non-strict default + OIDC DNS-rebinding + JWT issuer fallback) (2026-05-20, task-18f139d2)

- **MAJOR — `core/controlplane/gateway/handlers_mcp_upstreams_helpers.go` `mcpUpstreamPolicyInputs`** — when an operator declares a tenant allowlist (`safety.mcp.allowed_upstreams`) but does not explicitly set `safety.mcp.policy_mode`, the helper now returns `enterprise-strict` instead of empty. Pre-fix the validator's strict gates (allowlist enforcement, HTTPS-only, DNS-fail-closed) stayed dormant despite the operator's clear intent, so plain HTTP upstreams and hostnames that fail DNS at registration but rebind to internal IPs later passed through. Plain HTTP is now rejected by default in every mode and can only be restored through trusted tenant config `safety.mcp.allow_plain_http=true`; query/body downgrades are rejected. Regression: `TestMCPUpstreamPolicyInputs_DefaultsToStrictWhenAllowlistExists`, `TestRegisterMCPUpstream_HTTPRejectedWhenAllowlistConfigured`, `TestRegisterMCPUpstream_HTTPAllowedWithTenantOptIn`.
- **MAJOR — `core/edge/mcp_upstream_registry.go` + `core/edge/mcp_upstream_validation.go` IP pinning** — `UpstreamServer` gains a server-managed `resolved_ips []string` field; `ValidateMCPUpstream` records the registration-time DNS resolution onto the record (sorted + deduped). New `RevalidateMCPUpstreamAtUse(ctx, upstream)` re-resolves the hostname at dial time and rejects when the current IP set differs from the pinned registration-time IP set, lands in the SSRF deny-set (loopback, RFC1918, link-local incl. 169.254.169.254, IPv6 ULA, multicast, unspecified), or matches a cloud-metadata host. The DNS-rebinding window between registration and use is closed: hostnames that resolved public at register-time but later swap to a different public IP or IMDS are refused before the dial. `core/mcp` gateway upstream handling now invokes this use-time guard before selecting an enabled upstream. New package var `edge.MCPHostLookup` allows tests to inject deterministic resolver responses. Regression: `TestValidateMCPUpstream_PinsResolvedIPs`, `TestRevalidateMCPUpstreamAtUse_RejectsRebindToInternalIP`, `TestRevalidateMCPUpstreamAtUse_RejectsDifferentPublicIP`, `TestMCPGatewayUpstreamPathRevalidatesPinnedIPs`.
- **MAJOR — `core/controlplane/gateway/auth/oidc.go` `validateOIDCURL` + `newOIDCHTTPClient`** — `ensurePublicHost` now runs in ALL environments unless `CORDUM_OIDC_ALLOW_PRIVATE=true` (dev/test escape hatch); pre-fix the check was gated on `env.IsProduction()`, so dev/staging deployments accepted an OIDC issuer URL that pointed at `metadata.google.internal` / 169.254.169.254 and leaked discovery + JWKS to the cloud metadata service. New `newOIDCHTTPClient()` installs a `net.Dialer.Control` hook that inspects the resolved IP at connect time and refuses dials to private/loopback/link-local addresses, providing DNS-rebinding defense in depth for both the initial discovery and every subsequent `refreshJWKS` call (the discovery-time URI is reused verbatim, so an attacker controlling DNS could rebind between fetches without this guard). Regression: `TestOIDC_RejectsMetadataHostInAllEnvs`, `TestOIDC_AllowsPrivateHostWhenOptedIn`, `TestNewOIDCHTTPClient_GuardsPrivateIPsAtConnect`, `TestNewOIDCHTTPClient_AllowsPrivateWhenOptedIn`.
- **MAJOR — `core/controlplane/gateway/auth/jwt.go` `newJWTValidatorFromEnv`** — when `env.IsProduction()` is true and `CORDUM_JWT_ISSUER` is unset, the constructor now returns `error("jwt: CORDUM_JWT_ISSUER required in production")` (refuse-to-start at gateway init). Pre-fix it silently defaulted to the well-known string `"cordum"` (or `"cordum-dev"` in non-prod), so an attacker who learned the platform default could forge an `iss` claim and pair it with `allow_cross_tenant:true` against any HS256 secret they obtained. Mirrors the existing audience guard at `validateClaims`. Non-prod continues to fall back to `"cordum-dev"` so local development requires no extra env-var. Regression: `TestJWTValidator_RefusesToStartInProdWithoutIssuer`, `TestJWTValidator_ProdModeViaCordumEnv`, `TestJWTValidator_NonProdStillDefaultsIssuer`.

**Operator migration — refuse-to-start (#4) is operational impact:**
- Production deployments (`CORDUM_PRODUCTION=true` or `CORDUM_ENV=production`) MUST set `CORDUM_JWT_ISSUER` explicitly before the next gateway restart. Self-hosted demos that previously relied on the `"cordum"` default will refuse to start otherwise — set the variable to the same string (`CORDUM_JWT_ISSUER=cordum`) to preserve existing tokens, or rotate to a new value if no live signed tokens depend on the old issuer.
- Dev/test deployments using a local mock OIDC IdP (httptest, docker-compose) must opt into the loopback/private escape hatch with `CORDUM_OIDC_ALLOW_PRIVATE=true`; the in-tree test fixtures (`newMockOIDCServer`, `newMockOIDCFlowServer`, `newMockOIDCServerWithCounter`) already set this automatically for unit tests.
- Tenants that intentionally use cleartext MCP upstreams must set `safety.mcp.allow_plain_http=true`; otherwise registration rejects `http://` endpoints even outside enterprise-strict mode. This is a tenant config setting only, never a request parameter.
- `MCPUpstreamServer.resolved_ips` is a server-managed read-only field; clients MUST NOT submit values on write.

Test additions: `core/edge/mcp_upstream_ssrf_test.go`, `core/controlplane/gateway/handlers_mcp_upstreams_ssrf_test.go`, `core/controlplane/gateway/auth/jwt_ssrf_test.go`, `core/controlplane/gateway/auth/oidc_ssrf_test.go`. `go test -count=3 ./core/edge/ ./core/controlplane/gateway/auth/ ./core/controlplane/gateway/` PASS on targeted runs (edge 0.5s, auth 10.8s, gateway 1.5s). `go vet` + `gofmt -l` clean.

#### core/mcp — Audit-fix: MCP gateway policy bypass + dedupe cache + upstream validation (1 CRITICAL + 5 HIGH) (2026-05-20, task-72958802)

- **CRITICAL — `core/mcp/policy_evaluate.go` semanticDedupeKeyForCall** — folds `sha256(canonicalJSON(params.Arguments))` into the action hash via new `actionTupleHashWithArgs` + `canonicalArgumentsHash` helpers. Pre-fix, tools whose args carried no path-like key (cordum_audit_query?q=, cordum_query_policy?bundle=, generic SQL `query=`, any cordum_* tool with non-path args) collapsed every distinct arg set into one dedupe slot for the full MCPDedupeTTL — call #2 with attacker-chosen args silently served call #1's cached result without re-evaluating policy, calling upstream, or emitting a pre-event audit row. **DEPLOY COORDINATION: Dedupe key change is wire-incompatible with existing cached entries. Operators MUST flush `mcp:dedupe:*` keys before deploying the new binary, otherwise pre-flush call #2s with distinct args may still hit stale post-flush keys at one TTL crossover.**
- **HIGH — `core/mcp/policy_evaluate.go` DENY cache invalidation** — when `EvaluateToolCall` returns DENY, the new `skipDedupeCache` flag routes the defer through `dedupeFinishNoCache` which publishes the outcome to in-process waiters AND deletes the cross-process Redis slot. Pre-fix, DENY decisions wrote a 10-min COMPLETED record so a subsequent policy-bundle update that flipped the tuple to ALLOW returned stale DENY for the full TTL.
- **HIGH — `core/mcp/outbound/nonce.go` per-call ctx** — `NonceStore.SeenAndRecord` interface now accepts `ctx context.Context` as its first parameter. `RedisNonceStore` drops the captured `context.Background()` field and wraps the caller ctx with `NonceStoreCommandTimeout = 500ms` so a wedged Redis surfaces as a bounded error instead of a stuck verifier goroutine (DoS amplifier). `InMemoryNonceStore` accepts ctx for interface uniformity but ignores it (no I/O). `Verifier.VerifyRequest` accepts ctx and propagates it; all internal call sites updated.
- **HIGH — `core/controlplane/gateway/handlers_mcp_verify.go` verifier reload** — package-level `sync.Once` singleton replaced with per-`*server` `atomic.Pointer[mcpVerifierState]` backed by `buildMCPVerifierFromEnv` + new `s.reloadMCPVerifier()` method. Pre-fix the trust store was built once per OS process from `os.Environ()` and could not be reloaded after operator key rotation — the comment claimed "lazy getter per server" but the implementation was a package-global. Now `reloadMCPVerifier` clears the pointer so the next call re-reads env.
- **HIGH — `core/controlplane/gateway/handlers_mcp_upstreams_helpers.go` config-driven policy mode** — `mcpUpstreamPolicyInputs` now reads `safety.mcp.policy_mode` from the configsvc Effective tree via new `extractMCPPolicyMode` helper instead of returning `""` unconditionally. The `PolicyModeEnterpriseStrict` branch in `mcp_upstream_validation.go` (HTTPS-only, allowlist gate, fail-closed-on-DNS) is now reachable from the API surface — per-tenant strict-mode opt-in is wired. Coordinates with the default-strict + plain-HTTP rejection work in task-18f139d2.
- **HIGH — `core/mcp/bridge_readonly.go` getJSON SSRF guard** — applies `validateAndResolveOutboundURL` + `pinnedDialer` (mirroring `doRequest` in bridge.go) so every read-only path (jobs/runs/workflows/packs/topics/workers/agents/approvals/audit-query/audit-verify/status) gets the IP-pin protection that GETs were previously missing on `b.baseURL`. DNS rebinding attacks targeting internal hosts (RFC1918, link-local, IMDS) are now rejected pre-dial.
- **MEDIUM — Code-naming unification** — `edgeErrCodeReplayWindowFull` renamed `REPLAY_WINDOW_FULL → replay_window_full` to match the 24 other `/api/v1/edge/*` codes (lower_snake). `mcp_verifier_unavailable` renamed → new `errorCodeMCPVerifierUnavailable = "MCP_VERIFIER_UNAVAILABLE"` to match the 6 other MCP gateway codes (UPPER_SNAKE). OpenAPI enum + dashboard codegen updated to match.
- **MEDIUM — `core/controlplane/gateway/handlers_mcp_verify.go` body cap + decoder error sanitization** — `mcpVerifySignatureMaxBodyBytes = 64 KiB` applied via `http.MaxBytesReader` before json decode (admin-authenticated CPU pin via repeated ecdsa.VerifyASN1 calls on oversized bodies). Decoder errors no longer leak Go struct shape — server logs detail, client gets generic `"request body is not valid JSON"` 400.
- **MEDIUM — `core/mcp/outbound/signing.go` nonce TTL = 2*clockSkew** — pre-fix `nonceStore.SeenAndRecord(nonce, v.clockSkew)` set TTL equal to the timestamp acceptance window, so a nonce from a packet arriving at the late edge of the clockSkew window had no remaining store coverage when its timestamp twin arrived at the early edge of the next window. Now `2*v.clockSkew` ensures every accepted timestamp has full replay coverage.
- **MEDIUM — `core/controlplane/gateway/handlers_mcp.go` SSE re-auth first tick** — `mcpSSEReauthFirstTick = 1s`; the ticker fires the first re-auth shortly after connect, then `ticker.Reset(mcpSSEReauthInterval)` reverts to the longer 5-min cadence. Pre-fix a revoked API key remained usable on an established SSE for up to 5 minutes. (Confirmed already-applied at HEAD via task-1a2c6cf8 commit 5e79e45d; this entry documents the audit-fix coverage.)

Test additions: `core/mcp/policy_evaluate_audit_dedupe_test.go`, `core/mcp/bridge_readonly_audit_test.go`, `core/mcp/outbound/nonce_audit_test.go`, `core/controlplane/gateway/handlers_mcp_verify_audit_test.go`, `core/controlplane/gateway/handlers_mcp_audit_test.go`, `core/controlplane/gateway/handlers_edge_errors_audit_test.go`. `go test ./core/mcp/... -count=3` PASS (31s). `go test ./core/mcp/outbound/... -count=3` PASS (2.3s). Focused gateway audit-test set at `-count=3` PASS (6.2s).

#### PR #276 code-cleanup bundle — multi-signal dedup cap + sanitizeUpstreamError signature (2026-05-17, task-513e3c1b)

- `core/edge/shadow/finding_store_redis.go` — defence-in-depth cap added at the entry of `listFindingsByMultiSignal` (line 511) so a future internal caller that bypasses the handler-layer `parseShadowFindingListQuery` gate cannot trigger unbounded fan-out across signal indexes. Reuses existing `maxShadowSignalSetEntries=16` const and `ErrValidation` sentinel; mirrors the `CreateFindingExtension` signal-cap pattern at finding_store.go:634. (Cap addition was captured by sibling commit 19e7dab1.)
- `core/edge/shadow/finding_store_redis_test.go` — `TestListFindings_MultiSignalCapEnforcedAtListLayer` pins the redundant store-layer check: submitting 17 signals returns `ErrValidation` with message `"signals exceeds max 16 entries"` and zero accumulated findings. PASS at `-count=3`.
- `core/mcp/policy_evaluate.go` — dropped the unused `ArgumentRedactor` parameter from `sanitizeUpstreamError` (option a from the PR review): function body uses the package-level `upstreamErrorRedactPatterns` regex set, so the param was misleading on the signature. Updated the sole call site at line 835 and refreshed the InvokeToolWithPolicy default-deps comment that referenced the helper. No behavior change.

#### CI — PR #276 Sub-C: CI / release infra cluster (#6, #23, #28) (2026-05-17, task-ba430336)

- `Makefile` — extended the explicit-`bash` invocation pattern (established by the `release-local:` target in commit 1f409017) to the three `soak-ws*` targets at :139 / :143 / :147. They previously bare-invoked `./tools/scripts/ws_soak_test.sh <mode>`, which relies on the script's 0755 mode bit and `#!/bin/bash` shebang resolving — both of which can fail on Windows checkouts (git reports the file 100644) and minimal CI containers (no `/bin/bash`). Now reads `bash tools/scripts/ws_soak_test.sh <mode>`, mirroring `release-local:` at :157. Resolves the sibling-target scope of CodeRabbit PR #276 #28.
- CodeRabbit PR #276 #6 (release.yml step-level `if: secrets.X != ''` antipattern at :255) and #23 (binaries-pr-validation.yml missing `tools/scripts/release-local.sh` paths trigger at :24) were **already resolved upstream** before this task claimed:
  - **#6** → commit 1f409017 (May 16, "EDGE-151 reopen #1") introduced the dedicated `Probe for Tier 1 secrets` step (release.yml:283-295) materialising `GPG_RELEASE_KEY_PRIVATE` via `env:` and writing `has_gpg=true|false` to `$GITHUB_OUTPUT`. Downstream signing gates on `steps.tier1_secrets.outputs.has_gpg`; the per-job sign-darwin/sign-windows pattern at :128-138 / :183-194 uses the same output-based gate. Fail-closed canonical-tag gate lives at `publish` (:344-355): refuses to publish a `cordum-io/cordum` release tag when `release/SHA256SUMS.asc` is absent.
  - **#23** → commit c3623021 (May 16, "review: address 13 CodeRabbit findings on PR #276") added `'tools/scripts/release-local.sh'` to the `pull_request: paths:` filter at binaries-pr-validation.yml:16.
- Cross-workflow audit (`.github/workflows/` = 17 yml files): `grep -P 'if:\s*(\$\{\{)?\s*secrets\.'` returned **0 step-level antipattern hits** at HEAD. The cluster is fully scrubbed.
- Verification: `actionlint .github/workflows/release.yml .github/workflows/binaries-pr-validation.yml` EXIT=0; `python -m yamllint -d relaxed` EXIT=0 (only pre-existing line-length warnings); `python -c "import yaml; yaml.safe_load(open(p)) ..."` parses both files cleanly. `make release-local` not exercised locally (no `make` on the worker's MSYS PATH; exercised by binaries-pr-validation.yml install-tamper job on every PR).

#### core/mcp — PR #276 Sub-B: deterministic retry-dedupe key + production DedupeState wiring (2026-05-17, task-23ccc2d8)

- `core/mcp/policy_evaluate.go` — replaced the `EventIDFactory`-derived `dedupeKey` (was: random per call → dedupe never hit across retries) with semantic `computeSemanticDedupeKey(tenant, server, tool, action_hash, session, execution, principal)` returning hex SHA-256 over the canonical form joined by 0x1F unit-separator (collision-resistant against pipe-bearing tenant / tool identifiers). The new helper `semanticDedupeKeyForCall(ctx, params, server)` resolves CallMetadata + `ActionTupleHash` before the pipeline runs, so two retries of the same logical tool call share a single singleflight slot regardless of EventID drift. Updated `dedupeBegin` / `dedupeFinish` signatures to take the pre-computed key. EventID stays random for tracing. (Resolves CodeRabbit PR #276 #4.)
- `core/controlplane/gateway/mcp_policy_wire.go` — `BuildMCPPolicyDeps` now wires `DedupeState: &sync.Map{}` so production retry-dedupe is enabled (previously the field was `nil` and `dedupeBegin` short-circuited, leaving every retry to emit a fresh pre/post pair).
- `core/mcp/policy_evaluate_dedupe_test.go` (new) — `TestPolicyEvaluate_RetryIdempotent` (5 sequential retries with default random `EventIDFactory` collapse to 1 upstream call + 2 events), `TestPolicyEvaluate_ConcurrentRace` (20 goroutines with shared `sync.Map` and a `gate`-blocked upstream caller collapse to 1 upstream call + 2 events via atomic counter), `TestDedupeKey_SemanticDerivation` (8-row table covering same-inputs / per-field divergence / pipe-smuggling delimiter collision resistance / cross-tenant safety). All pass at `-count=10` with zero flake.
- In-process singleflight (`sync.Map.LoadOrStore` + done channel) is race-safe within a process; the CodeRabbit #5 cross-process concern is scope-reduced per architect authorization and tracked as follow-up Moe task task-4e5d34d2 (Redis SETNX-backed `DedupeStore` for multi-instance HA). Today's gateway is single-instance per deployment unit.
- Doc: `docs/mcp-server.md` § Retry dedupe.

#### CI — EDGE-PR276-CI: Resolved 3 high-severity CodeQL `go/allocation-size-overflow` alerts on PR #276 (2026-05-17, task-8002b1ee)

- `core/edge/shadow/finding_store_redis.go` — extracted `clampListPageSize(int) int` helper that bounds a caller-supplied page size to `[1, MaxListPageSize=200]` (substituting `DefaultListPageSize=50` for non-positive input). Replaced the inline clamp in `ListFindings` with a helper call, and added a defence-in-depth `limit = clampListPageSize(limit)` at the top of `listFindingsByMultiSignal` so the bound is visible inside the function's scope at every `make([]ShadowAgentFinding, 0, limit)` / `make(map[string]struct{}, limit)` site. The functional bound is unchanged (already enforced by the caller); the change surfaces the sanitizer to CodeQL's interprocedural dataflow so the rule's `go/allocation-size-overflow` analysis recognises the cap. Resolves alerts on `finding_store_redis.go:394` (EDGE-141 commit 4b905793, `ListFindings`), `:491` and `:492` (EDGE-143.5 commit f8a96949, `listFindingsByMultiSignal`).
- `core/edge/shadow/finding_store_redis_test.go` — `TestClampListPageSize` (10-row table) pins the bound contract; `TestListFindings_LimitCapAcrossPaths` (3 sub-tests) exercises end-to-end caps on the single-signal path, the multi-signal path, and the zero-limit default fallback with `total = MaxListPageSize + 25` records. All shadow-package tests PASS under `-count=3` (0 regressions vs baseline).

#### CI — EDGE-PR276-CI: Resolved Dashboard Tests workflow failure on PR #276 (2026-05-17, task-ee9e72a1)

- `dashboard/src/api/generated/` — regenerated via `pnpm run generate-api` (orval) to match the OpenAPI spec. EDGE-141 (ShadowAgentFinding store + APIs), EDGE-142 (shadow remediation generator), EDGE-143.5 (ShadowAgentFinding §10.1/§10.2 extensions), EDGE-144 (runtime event ingestion adapter), and EDGE-151 + EDGE-151-FOLLOWUP (binary-integrity events) had added OpenAPI routes/schemas in `docs/api/openapi/cordum-api.yaml` without regenerating the matching TypeScript models. The CI step `pnpm run check-api-codegen` therefore detected DRIFT and exited 1 BEFORE vitest could run on PR #276 run 25995773025 job 76409883974 (commit `edc61060`). After regeneration the check returns `[check-api-codegen] OK — generated tree matches the spec`.
- `dashboard/src/components/timeline/lanes/MCPLane.tsx`, `dashboard/src/pages/AgentsPage.tsx` — removed two stale `// eslint-disable-next-line react-hooks/exhaustive-deps` comments that referenced an unconfigured rule. `eslint-plugin-react-hooks` is not in `dashboard/package.json` and `dashboard/eslint.config.mjs` does not register a `react-hooks` plugin, so ESLint reported the disable comments as `Definition for rule 'react-hooks/exhaustive-deps' was not found` (2 errors) on the `pnpm run lint` step. No behavior change — the comments had no enforcement effect.
- Verification on commit `f66aa9c2` (HEAD of `wip/2026-05-15-orphan-rescue`): `pnpm run check-api-codegen` EXIT=0; `gh pr checks 276` reports `Dashboard Tests: SUCCESS (pass)` on CI run 25998861418. tsc-error-count and vitest-failed-count on tracked HEAD code: 0 / 0 (no regression vs branch-point baseline per DASHBOARD VERIFICATION RAIL).

#### CI — EDGE-PR276-CI: Resolved Lint workflow failure on PR #276 (2026-05-17, task-4dafd1dd)

- **golangci-lint stage** cleared across follow-up commits 3e7c5b41, 0d77e64f, f66aa9c2: `errcheck` on `cmd/cordumctl/mcp_attach.go:21,39,44,61,68` + `cmd/cordumctl/mcp_attach_common.go:70,76,80,85` + `core/controlplane/gateway/handlers_edge_binary_integrity.go` `fmt.Fprint*` / `Body.Close()`, plus `unused` drop of dead `validFindingStatus` map and S1011 `for/append` → `append(slice, slice...)` simplification on `core/edge/shadow/k8s/signals_test.go:309`. All sites the rule named are wrapped with `if err := …; err != nil { … }` or guarded `_ = …` per safe-discard rule.
- **EDGE-071 secret-leak audit stage** (`tools/scripts/lint_no_secret_log.sh` Phase 2) cleared on commit 5273b348: `cordum_fake_` prefix added to 11 real-secret-shape literals across `cmd/cordumctl/shadow_remediate_test.go:246,250`, `core/controlplane/gateway/handlers_edge_shadow_agents_test.go:303`, `core/controlplane/gateway/handlers_edge_shadow_remediation_test.go:139`, `core/edge/shadow/finding_store_redis_test.go:101`, `core/edge/shadow/k8s/signals_test.go:271-275`, `core/edge/shadow/remediation_test.go:210,213,424,466,479`. Redaction-under-test semantics preserved — the regex still matches the `sk-ant-…20-char-suffix` shape inside the prefixed string, so `Contains("sk-ant-")` post-redaction assertions still hold.
- Lint check on CI run 25999261697 / job 76419290299 (commit 5273b348) = SUCCESS in 2m34s. No production code touched; pure test-fixture + errcheck wrapping. Local verification: `golangci-lint run --timeout=5m` (v2.11.4, mirrors CI) → 0 issues; `bash tools/scripts/lint_no_secret_log.sh` (with untracked peer-WIP excluded as CI sees) → OK; `go test ./core/edge/shadow/ ./core/edge/shadow/k8s/ ./core/controlplane/gateway/ ./cmd/cordumctl/ -count=1 -timeout 5m` → all 4 packages PASS (shadow 1.045s, k8s 0.234s, gateway 86.562s, cordumctl 13.020s).

#### Edge — EDGE-142 Shadow remediation generator (2026-05-17, task-4cd8299f)

- `core/edge/shadow/remediation.go` (new) — public contract for the remediation generator: `RemediationActionKind` enum (8 kinds — `attach_mcp_gateway`, `use_cordumctl_edge_claude`, `deploy_managed_settings`, `disable_unmanaged_config`, `route_through_llm_proxy`, `run_edge_doctor`, `investigate_process`, `manual_review`), `RemediationAudience` enum (`dev|enterprise|both`), `RemediationSeverity` enum, `RemediationStep`, `RemediationPlan`, `RemediationAPIRequest`, `GeneratorOptions` with `OmitCommands` semantic (zero = include, true = strip). Shape-agnostic `findingFeatures` projection lets both `ShadowAgentFinding` (EDGE-141) and `Finding` (EDGE-140 scanner) feed the same generator.
- `core/edge/shadow/remediation_generator.go` (new) — pure, side-effect-free classifier + step emitter. Side-effect free: no filesystem, no network, no Redis, no Safety Kernel, no Cordum Jobs. Deterministic step IDs + ordering (byte-stable JSON across repeated calls). Audience-aware resolver (`enterprise` upgrades `use_cordumctl_edge_claude` → `deploy_managed_settings`). Backup-precedes-disable ordering, every destructive step `preview_only=true` + `requires_backup=true` + `destructive=true`. Severity from risk (low/medium/high/critical→high). 16 KiB plan-size cap with manual-review fallback.
- `core/edge/shadow/remediation_generator.go` — redaction routed through the existing `stripSecretMarkers` helper (no second redaction subsystem). `safeProductName` and `sortedSignals` strip secrets AND non-printable runes so a malicious uploader cannot smuggle terminal escapes / `sk-…` tokens via `agent_product` or `signal_set` into the operator-facing summary. All commands use literal placeholders only (`<gateway-url>`, `<tenant-id>`, `<principal-id>`, `<output-dir>`, `<llm-proxy-url>`, `<api-key-helper-command>`, `<unmanaged-config-path>`, `<path-to-managed-settings.json>`, `<finding-id>`) — never live secrets.
- `core/controlplane/gateway/handlers_edge_shadow_remediation.go` (new) + `gateway.go` (+1 route registration line) — `POST /api/v1/edge/shadow-agents/{finding_id}/remediation`. Auth: `PermAuditRead` or `admin` role (same gate as the existing GET handler). Body is optional `{audience, omit_commands}`. Response wraps the plan with `finding_id` + `tenant_id`. Uses existing Edge helpers throughout — `requireEdgePermissionOrRole`, `shadowFindingStoreOrUnavailable`, `edgeTenantFromRequest`, `requireEdgePathParam`, `decodeJSONBody`, `writeEdgeJSONDecodeError`, `writeEdgeError`, `writeShadowFindingStoreError`, `writeEdgeInternalError`. Read-only — no store mutation, no audit emission, no Cordum Job creation.
- `cmd/cordumctl/shadow_remediate.go` (new) + `cmd/cordumctl/shadow.go` (dispatch extended `<scan>` → `<scan|remediate>`) — `cordumctl shadow remediate --finding-file <path|-> [--audience dev|enterprise|both] [--json] [--omit-commands]`. Offline by default; never calls Gateway, never requires API keys. Auto-detects lifecycle vs scanner finding shape via `finding_id`/`agent_product`/`product` discriminators. Stdin via `-` reads up to 64 KiB (`io.LimitReader` cap). Exit 0 success, 2 parse/validation/unsupported flag.
- `docs/api/openapi/cordum-api.yaml` — added the `POST /api/v1/edge/shadow-agents/{finding_id}/remediation` operation + 6 new schemas: `ShadowAgentRemediationRequest`, `ShadowAgentRemediationResponse`, `ShadowRemediationPlan`, `ShadowRemediationStep`, `ShadowRemediationAPIRequest`, `ShadowRemediationActionKind`. `TestOpenAPICoverage` and `TestRouteCoverage*` pass under `-count=1`.
- `docs/edge/shadow-remediation.md` (new) — classification table, audience matrix, placeholder reference, backup/preview/destructive contract, full API and CLI examples, error-code mapping, advisory-only limitations and future-enforcement seam.
- `docs/edge/shadow-agent-findings.md` — cross-linked to the new remediation doc.
- 25 new generator tests (`core/edge/shadow/remediation_test.go`) + 9 Gateway-handler tests (`handlers_edge_shadow_remediation_test.go`) + 11 CLI tests (`cmd/cordumctl/shadow_remediate_test.go`). Coverage: dev/enterprise/both audience parity, classification across signals + evidence types + product paths, nil/empty/unknown fallback, secret-marker stripping in product label + signal label + evidence summary + metadata, terminal-escape stripping, backup-before-disable ordering, deterministic JSON across repeated calls, OmitCommands strips Command + APIRequest.Body, invalid audience defaulting, oversized metadata bounding, scanner shape parity, tenant isolation (cross-tenant returns 404 not 403), missing finding, store unavailable, no-tenant-header rejection, no-secret-leakage in CLI text + JSON output, stdin support, deterministic text across runs, invalid JSON exit-2, missing flag exit-2, unknown flag exit-2.
- No dashboard files changed; the DASHBOARD VERIFICATION RAIL does not apply. No Cordum Jobs created, no Safety Kernel call, no enforcement — task rail #1 "advisory unless enforcement mode is explicitly implemented later" is honoured everywhere.

#### Edge — EDGE-143.6 Operator exception API + Q8 step-up auth (2026-05-17, task-cb1f5f2f)

- `core/edge/shadow/exception.go` (new) — operator-defined exception model implementing design doc §10.3. `Exception` struct (ExceptionID with `shadow_exc_` prefix, TenantID, CreatedBy, CreatedAt, ExpiresAt, Reason ≤512 bytes, ScopeSourceType/ScopeSourceID/ScopeSignalSet/ScopeRiskLevel, Status `active|revoked|expired`, StepUpFactor, RevokedBy/RevokedAt/RevocationReason). `CreateExceptionRequest`, `ListExceptionsQuery`, `ExceptionPage`, `RevokeExceptionRequest`. New constants: `FindingStatusManagedSkip="managed_skip"`, `FalsePositiveReasonOperatorException="operator_exception"`, `StepUpFactorMFARecent|SignedAdminToken|None`. `normalizeAndValidateException` enforces tenant + created_by required, expires_at must be future AND ≤90 days (§10.3 max), reason ≤512 bytes, source_type enum-gated, signal_set ≤16 entries each matching `[a-z0-9_]{1,32}` deduped, risk enum-gated. `matchesFinding` predicate: same tenant AND source_type match AND (source_id empty OR equal) AND risk match AND (signal_set empty OR any-of overlap); expired/revoked exceptions never match.
- `core/edge/shadow/exception_redis.go` (new) — `RedisStore` implementations: `CreateException` (per-tenant cap of 1000 enforced before write; pipelined SET + tenant-ZADD with best-effort rollback on failure), `GetException` (cross-tenant probe → `ErrNotFound`; lazy `active→expired` transition on read), `ListExceptions` (ZRevRangeByScore on tenant index + MGet + in-memory scope filter, cursor-paginated via creation-score), `RevokeException` (active→revoked terminal; idempotent same-revoker, `ErrTerminalConflict` on different-revoker double-revoke), `MatchActiveExceptions` (bounded tenant-scan via `ZRevRange[0,1000]` + scope predicate), `recordExceptionMembership` (best-effort per-exception finding-membership ZSET). New keyspace: `edge:shadow:exception:<id>`, `edge:shadow:exception:tenant:<tenant_id>`, `edge:shadow:index:exception:<id>` (latter from §10.5 spec).
- `core/edge/shadow/finding_store.go` — extended `shadow.Store` interface with 5 new methods (CreateException / GetException / ListExceptions / RevokeException / MatchActiveExceptions).
- `core/edge/shadow/finding_store_redis.go` — extended `CreateFinding` with emit-time suppression: after validation, if no caller-supplied ExceptionID, scans active exceptions and stamps the first scope match's `ExceptionID`, sets `FalsePositiveReason="operator_exception"`, and flips `Status=managed_skip` BEFORE the index pipeline runs. Existing `IncludeManagedSkip=false` filter at finding_store_redis.go:932 already hides such records from default `ListFindings`; `?include_managed_skip=true` returns them. After pipeline success, best-effort `recordExceptionMembership` adds the finding to the exception's per-exception index.
- `core/controlplane/gateway/handlers_edge_shadow_exception_handlers.go` (new, ~400 lines) — 4 handlers: `handleCreateShadowException` (POST `/api/v1/edge/shadow/exception`), `handleGetShadowException` (GET `/api/v1/edge/shadow/exception/{exception_id}`), `handleRevokeShadowException` (DELETE same path; reads exception FIRST to mirror create-time step-up gate per Q8), `handleListShadowExceptions` (GET `/api/v1/edge/shadow/exceptions`). Baseline auth `requireEdgePermissionOrRole(auth.PermAuditExport, "admin", "user")`. Step-up gate `requireExceptionStepUp(w, r, required)` returns `(StepUpFactor, ok)`: admin role → `signed_admin_token`; explicit `PermShadowExceptionHighRisk` under entitled RBAC → `mfa_recent`; gate-failure writes 403 with code `step_up_required` and `details.required = "mfa_recent|signed_admin_token"`. CreatedBy + StepUpFactor are stamped from auth, NOT trusted from wire body. Tenant from `X-Tenant-ID` header.
- `core/controlplane/gateway/handlers_edge_shadow_agents.go` — `handleCreateShadowAgentFinding`: after CreateFinding returns a finding with `ExceptionID != ""`, calls `emitShadowExceptionAppliedAudit(r, principal, finding)` which loads the exception and emits `shadow_agent.exception_applied` carrying the authoritative `step_up_factor` recorded at the exception's create time (so SIEM rules pivot on auth-tier-at-time-of-action without joining live RBAC state).
- `core/controlplane/gateway/gateway.go` — 4 new routes registered after the existing `/shadow-agents/.../remediation` route.
- `core/controlplane/gateway/auth/rbac.go` — new constant `PermShadowExceptionHighRisk = "shadow.exception.high_risk"` analogous to `PermDelegationImpersonate`. Added to `AllPermissions` together with `PermDelegationImpersonate` (which was previously omitted from the canonical list).
- `core/controlplane/gateway/handlers_edge_errors.go` — new error code `edgeErrCodeStepUpRequired = "step_up_required"` with usage doc.
- `core/audit/exporter.go` — added 3 event constants `EventShadowAgentExceptionCreated`, `EventShadowAgentExceptionRevoked`, `EventShadowAgentExceptionApplied`. `core/audit/soc2.go` — matching SOC2 mappings (CC7.2 + CC8.1 for create/revoke; CC7.2 for applied).
- `docs/api/openapi/cordum-api.yaml` — 4 new paths (createShadowException / getShadowException / revokeShadowException / listShadowExceptions) + 4 new schemas (`ShadowException`, `CreateShadowExceptionRequest`, `RevokeShadowExceptionRequest`, `ListShadowExceptionsResponse`); reused existing `TenantID` parameter and `EdgeBadRequest|Unauthorized|Forbidden|NotFound|Conflict|ServiceUnavailable|InternalServerError` response refs + `EdgeError` schema. NO parallel doc surfaces.
- `docs/edge/shadow-scanner.md` — added §9.4 documenting the 4 endpoints, baseline + step-up auth pattern, scope predicate, 90-day expires_at cap, emit-time suppression mechanics, 3 audit events with their Extra payloads, the 3-value `StepUpFactor` enum mapping, and the per-tenant cap of 1000.
- 10 new store tests (`core/edge/shadow/exception_test.go`) + 11 new handler tests (`core/controlplane/gateway/handlers_edge_shadow_exception_handlers_test.go`). All PASS under `-count=3` (store 2.817s, handler 2.171s). Broader regression: shadow ok, audit ok, auth ok 91.569s, gateway default-tag ok 83.965s, gateway integration-tag ok 85.038s. Zero new failures vs branch-point baseline.
- Q8 binding governor ruling on task-de50a293 (`comment-a17f4f1c`) enforced: risk=high CREATE requires step-up (admin role OR PermShadowExceptionHighRisk); risk=high REVOKE uses same auth tier as the original create; failure returns 403 with code `step_up_required`. step_up_factor recorded on every audit event (incl. `"none"` for medium/low) so SIEM can pivot on auth-tier-at-time-of-action. NO parallel auth subsystem — reuses the existing `requirePermissionOrRole` pattern analogous to `auth.PermDelegationImpersonate`.

#### Edge — EDGE-143.7 Shadow remediation cluster + CI scope templates (2026-05-17, task-8ab4001f)

- `core/edge/shadow/k8s_templates.go` (new) — 4 step-builder functions extending the EDGE-142 remediation generator with the §12.1 Kubernetes scope templates: `buildTenantLabelMissingSteps` (`namespace_untenanted` signal → `kubectl … label namespace … cordum.io/tenant-id=<id> --overwrite` patch + indicator-pod re-annotation), `buildUnmanagedWorkloadSteps` (`unmanaged_workload` → Option A WorkloadAllowlist append OR Option B `cordum-agentd` sidecar strategic-merge patch, marked `requires_backup=true`), `buildRebaseAgentImageSteps` (`untrusted_agent_image` → `kubectl set image` to `<cordum-allowlisted-registry>` after `jsonpath` confirmation), `buildExtendEgressPolicySteps` (`egress_bypass` → NetworkPolicy YAML patch with `kubectl diff` preview + `kubectl apply` adding `<llm-proxy-cidr>` + `cordum.io/llm-proxy` namespaceSelector to `egress.to[]`). Image string extracted from `evidence_summary` `image=…` marker or `metadata.container_image` via `extractImageFromFeatures`.
- `core/edge/shadow/ci_templates.go` (new) — 3 step-builder functions for the §12.1 CI scope templates: `buildAddCordumEdgeAttachSteps` (`missing_cordum_attach` → per-provider workflow snippet via `cordumEdgeAttachSnippet`; covers `github_actions` with `cordum/cordum-edge-attach@v1`, `gitlab_ci` with include block, `jenkins` groovy stage with `withCredentials`, `buildkite` with `cordum/cordum-edge-attach#v1` plugin, `circleci` with `cordum/cordum-edge-attach@1.0` orb, plus generic shell fallback for `other`), `buildConfigureOIDCTrustSteps` (`unmanaged_oidc` → per-provider `CORDUM_EDGE_SHADOW_OIDC_TRUST_<short>` + `CORDUM_EDGE_SHADOW_OIDC_AUDIENCE_<short>` env block per Q6 with well-known issuer URLs pre-filled: `token.actions.githubusercontent.com`, `gitlab.com`, `agent.buildkite.com`, `oidc.circleci.com/org/<org-id>`, plus `<jenkins-oidc-issuer-url>` placeholder), `buildRouteCISDKThroughProxySteps` (`direct_provider_endpoint`+`source_type=ci` → Option A per-provider env block setting `ANTHROPIC_BASE_URL`/`OPENAI_BASE_URL` to `<llm-proxy-url>` OR Option B `POST /api/v1/edge/shadow/exception` template referencing EDGE-143.6 with mandatory `<rfc3339-timestamp>` `expires_at`; enterprise audience adds a third step recommending central CI-template integration).
- `core/edge/shadow/remediation.go` — added 7 new `RemediationActionKind` constants (`apply_tenant_label`, `adopt_unmanaged_workload`, `rebase_agent_image`, `extend_egress_policy`, `add_cordum_edge_attach`, `configure_oidc_trust`, `route_ci_sdk_through_proxy`) and extended the shape-agnostic `findingFeatures` projection with 7 §10.1 fields (`clusterID`, `namespace`, `workloadKind`, `workloadName`, `podUID`, `repo`, `workflowID`) plus matching `normalizeShadowAgentFinding` field copies.
- `core/edge/shadow/remediation_generator.go` — `classify()` extended to dispatch the 4 K8s + 3 CI scope signals BEFORE the EDGE-142 generic signals so a K8s or CI finding can never decay to the local-wrapper path; `direct_provider_endpoint` requires `source_type=ci` to disambiguate from the local-scope `direct_provider_url` signal. `buildSteps()` switch extended with 7 new cases. `remediationSummary`/`riskExplanation`/`recommendedAction`/`safetyNotes` extended with K8s + CI scope wording — Q5 enforce-scope-out reminders ("Cordum NEVER mutates Kubernetes cluster state", "Cordum NEVER mutates CI provider repos, workflows, or trust roots") added to the safety notes for the 7 new kinds.
- `core/edge/shadow/testdata/` (new directory) — 15 golden files covering all 7 templates (4 K8s plus 1 CI direct-provider-SDK plus 5+5 per-provider sub-variants for missing-Cordum-attach and unmanaged-OIDC). Regenerate intentional changes with `go test ./core/edge/shadow/ -run 'TestK8sTemplate_|TestCITemplate_' -update`.
- `docs/edge/shadow-remediation.md` — classification table extended with the 7 new rows; added a §"EDGE-143.7 — Kubernetes + CI scope templates (design doc §12.1)" section documenting per-template trigger, inputs (§10.1 fields), output shape, plus the Q5 enforce-scope-out structural guarantee — all 7 builder signatures listed verbatim so a future reviewer can see at a glance that no Kubernetes / GitHub / GitLab / Jenkins / Buildkite / CircleCI client handle ever reaches a template function.
- 19 new test cases (`core/edge/shadow/k8s_templates_test.go` 8 cases + `ci_templates_test.go` 11 cases) all PASS under `-count=3`. Coverage: per-template action-kind assertion, command-substring assertions (kubectl flag set, YAML patch shape, env-var name), per-provider snippet tags for CI templates, severity propagation (egress-bypass → high, direct-provider-SDK → high), `TestK8sTemplate_NoMutation` and `TestCITemplate_NoMutation` enforce that no template emits a Cordum-side mutating API request — only EDGE-143.6's `POST /api/v1/edge/shadow/exception` is whitelisted as the explicit operator-acked alternative.
- Templates output operator-actionable text ONLY — NO Cordum-side cluster or CI mutation. Q5 enforce-scope-out (binding governor ruling `comment-a17f4f1c` on parent task-de50a293) is structurally guaranteed: every builder signature is `(kind RemediationActionKind, f findingFeatures)` or `(…, audience RemediationAudience)`; no Kubernetes client / dynamic client / REST mapper / discovery client / GitHub client / GitLab API client is reachable from any builder. Reuses EDGE-142's existing template-registration + dispatch (switch on `RemediationActionKind`) + helper-extension pattern. No parallel generator package, no parallel doc, no separate enforce path.

#### Edge — EDGE-143.1 Kubernetes shadow detector library (2026-05-17, task-8f72d421)

- `core/edge/shadow/k8s/` (new package) — observe-only Kubernetes shadow-agent detector library. Vendors `k8s.io/client-go@v0.34.8` as the **first Kubernetes dependency in cordum** (transitive: `k8s.io/api`, `k8s.io/apimachinery`). 9 signal extractors implementing design doc §7.1 verbatim: `k8s_heartbeat_missing` (with §14 N=3-consecutive-poll gate for false-positive suppression), `k8s_unmanaged_process` (PodSpec.Containers[].Command/Args[0] leading-token match), `k8s_unmanaged_mcp_service` (Service.Spec.Ports[].Name ∈ {mcp, mcp-stdio, mcp-sse, mcp-http} missing cordum gateway adoption label), `k8s_unmanaged_workload` (OwnerReference traversal + allowlist check), `k8s_untrusted_agent_image` (registry-prefix match), `k8s_namespace_untenanted` (namespace missing tenant label + indicator aggregation), `k8s_admission_observed` (admission log tail; observe-only, never installs webhook), `k8s_egress_bypass` (NetworkPolicy.Spec.Egress.To outside LLM proxy allowlist; risk=high), `k8s_ephemeral_indicator` (per §14 NEVER auto-promoted without corroboration). Tenant + principal mapping per design doc §6.1/§6.2 5-tier precedence chain: pod label → namespace label → cluster config → SA config → quarantine. Data minimization at extraction time per §5: no env-var values, no Secret bodies, no command-arg values beyond leading token, no full URLs with query strings — defense-in-depth via duplicated 8-pattern secret-marker regex strip (mirrors `core/edge/shadow/redaction.go:23-36`) + ≤2048-byte length cap on every persisted string.
- `core/edge/shadow/k8s/` — observe-mode-only by **type-system constraint**: detector struct exposes only read methods of `kubernetes.Interface` via narrow sub-interfaces (`podLister`, `nsLister`, `svcLister`, `saLister`, `npLister`); no Create/Update/Patch/Delete is reachable from the detector. Defense-in-depth `CORDUM_EDGE_SHADOW_K8S_ENFORCE` env var defaults OFF; current task ships **zero enforce code** — future enforce-mode requires the ADR per design doc §11.3. Emits findings via the existing EDGE-141 `shadow.Store.CreateFinding` API (no parallel store) with the EDGE-143.5 §10.1 typed fields (`source_type="kubernetes"`, `cluster_id`, `namespace`, `workload_kind`, `workload_name`, `pod_uid`, `tenant_source`, `principal_source`, `signal_set`, `confidence`, `first_seen`, `last_seen`, `retention_class="shadow_default"`). Observability via `Observer` interface (`RecordFindingEmit(signal, risk)` counter hook + `EmitAudit(audit.SIEMEvent)` audit hook) with bounded labels per design doc §13 (no tenant/cluster_id/namespace/workload_name as metric labels — high cardinality).
- 14 new tests across `detector_test.go` + `signals_test.go` — table-driven against `k8s.io/client-go/kubernetes/fake.NewSimpleClientset()` + miniredis-backed `shadow.Store`. Coverage: per-signal field-mapping assertions, §14 N-consecutive-poll gate, OwnerReference traversal for workload-kind resolution, 5-tier tenant mapping precedence (one t.Run per tier), data-minimization canary defense (pod with 5 canary strings across Env/Args/Secret-mount; asserts none appear in any persisted finding field), observe-mode no-mutation gate (fake.Actions() must contain zero create/update/patch/delete verbs), §10.1 typed-fields round-trip, observability spy assertions.

#### Edge — EDGE-143.5 ShadowAgentFinding store extensions (2026-05-17, task-973d8bd7)

- `core/edge/shadow/finding_store.go` — added `ShadowFindingRetentionClass` enum (`shadow_short` / `shadow_default` / `shadow_long`) + `SourceType*` and `CIProvider*` constant blocks; extended `ShadowAgentFinding` and `CreateFindingRequest` with the 23 §10.1 fields (`source_type`, `source_id`, `cluster_id`, `namespace`, `workload_kind`, `workload_name`, `pod_uid`, `ci_provider`, `repo`, `ref`, `workflow_id`, `job_id`, `run_id`, `runner_id`, `tenant_source`, `principal_source`, `signal_set`, `confidence`, `first_seen`, `last_seen`, `false_positive_reason`, `exception_id`, `retention_class`); extended `ListFindingsQuery` with the 11 §10.2 filter dimensions; added `validateShadowExtensions` (enum gates + byte caps per §10.1, signal_set ≤16 entries `[a-z0-9_]{1,32}`, confidence ∈ [0,1], first_seen ≤ last_seen, ci_provider+repo mutual, retention_class enum); added `applyReadDefaults` for §10.4 backward-compat (`source_type=""` → `local` on read).
- `core/edge/shadow/finding_store_redis.go` — added 4 new index key prefixes + helpers: `edge:shadow:index:source:<v>`, `edge:shadow:index:cluster:<v>`, `edge:shadow:index:repo:<provider>:<org/repo>`, `edge:shadow:index:signal:<v>`. **NOT tenant-scoped** per the Q7 binding governor ruling (store-level federation, not detector-level); cross-tenant index entries are filtered out by `ListFindings`' read-time tenant gate and **never deleted** as stale (cross-tenant data-loss guard via new `indexIsTenantScoped` discriminator on `chooseIndex`). `CreateFinding` pipeline emits to all 4 new indexes conditionally (source always; cluster only when set; repo composite only when ci_provider+repo both set; signal per non-empty entry). `chooseIndex` priority extended (repo > cluster > source-non-local > signal-single > status > risk > agent > owner > tenant) with the `source_type=local` backward-compat fallback to the tenant index. Multi-signal any-of (`signals[] > 1`) bypasses `chooseIndex` via a new `listFindingsByMultiSignal` path: per-signal `zScanDescending` + in-memory dedupe + post-filter; single-page only. `matchesPostFilters` extended with all 11 §10.2 dimensions including `includeManagedSkip` (default `false` excludes findings with `false_positive_reason != ""`). `opportunisticCleanup` ZREMs from the source bucket for all 4 enum values; cluster/repo/signal are open-set and intentionally leak (matches the existing agent/owner cleanup pattern; correctness preserved because the deleted JSON key is treated as stale on next read).
- `core/edge/shadow/finding_store_redis.go` — per-finding terminal-retention: added `WithShadowRetentionClasses` opt + `shadowRetention` field on `RedisStore` + `defaultShadowRetention()` baseline (7d/90d/365d); `shadowRetentionFromEnv` overlays `CORDUM_EDGE_SHADOW_RETENTION_SHORT/DEFAULT/LONG` (positive `time.ParseDuration` values only; `0` / negative / malformed → startup error per the EDGE-141 convention). `retentionFor(rc)` returns the class TTL; empty class falls back to `terminalRetention` so legacy EDGE-141 records keep their existing lifecycle. `isExpiredTerminal` and the `transitionFinding` terminal-`Expire` block both use `retentionFor(f.RetentionClass)`.
- `core/edge/shadow/finding_store_redis.go` — `NewRedisStore` signature changed from `(*RedisStore)` to `(*RedisStore, error)` so env-var parse failures surface fail-fast at startup (§10.5). Updated 2 callers: `core/controlplane/gateway/gateway.go` (wraps `fmt.Errorf("shadow finding store: %w", err)`) and `core/controlplane/gateway/handlers_edge_shadow_agents_test.go` (fatals the test).
- `core/controlplane/gateway/handlers_edge_shadow_agents.go` — `shadowAgentCreateRequest` wire type extended with all 23 §10.1 fields (omitempty); `handleCreateShadowAgentFinding` forwards all 23 from body to store. `parseShadowFindingListQuery` extended with 11 §10.2 query params — `source_type` and `ci_provider` are enum-gated, `cluster_id`/`namespace`/`repo`/`exception_id` byte-capped, `repo` without `ci_provider` returns 400, repeated `?signal=` capped at 16 entries with per-entry regex, `confidence_min` ∈ [0,1] ParseFloat-validated, `first_seen_after`/`last_seen_before` RFC3339-parsed, `include_managed_skip` ParseBool. All reject paths use the existing `writeEdgeError`+`edgeErrCodeInvalidRequest` envelope.
- `docs/api/openapi/cordum-api.yaml` — `ShadowAgentFinding` and `CreateShadowAgentFindingRequest` schemas extended with the 23 §10.1 properties (typed: enum / number+format:float+min/max / array+maxItems+items.pattern / string+format:date-time+nullable). `GET /api/v1/edge/shadow-agents` extended with the 11 §10.2 query params (`source_type` enum, `cluster_id`/`namespace`/`repo`/`exception_id` typed strings with maxLength, `signal` array with `explode:true`+`maxItems:16`+items.pattern, `confidence_min` number with min/max, `first_seen_after`/`last_seen_before` date-time, `include_managed_skip` boolean). All optional so legacy responses validate. Both `TestOpenAPICoverage` and `TestRouteCoverage` pass under default and `-tags=integration`.
- `docs/edge/shadow-scanner.md` — added §9.1 documenting the shipped §10 deltas (23 fields, 11 filters, 4 indexes, retention class table) + the 3 env vars + the §10.4 backward-compat behavior + the Q7 cross-tenant safety contract.
- 16 new tests (`core/edge/shadow/finding_store_extensions_test.go` — 13 functions including the table-driven `TestExtensionsFilters_PerDim` 15-subtest matrix and `TestExtensionsRetention_EnvVarParseError` 3-subtest matrix) + 2 new handler-level validation tests (`handlers_edge_shadow_agents_extensions_test.go` — 16-subtest validation matrix + 17-signal-cap test, separate file to dodge the task-4cd8299f file collision on the existing `handlers_edge_shadow_agents_test.go`). Coverage includes: full-field round-trip; legacy JSON read-back (defaults `source_type=local`); per-dimension filter routing; combined AND query; the Q7 cross-cluster no-tenant-leak invariant (3 tenants share an index, query returns only the asking tenant's records, AND verifies the other tenant's record is NOT deleted); ZADD-on-create for the 4 new indexes including conditional skip for empty fields; ZREM cleanup of the source bucket; per-retention-class TTL boundaries at day 8/95/370; legacy `retention_class=""` fallback to `terminalRetention`; all §10.2 query-param parse errors return 400; 17 signals cap rejected.
- Backward-compatible with EDGE-141: legacy records continue to round-trip and surface in lists; the gateway startup is unchanged in behavior when no `CORDUM_EDGE_SHADOW_RETENTION_*` env vars are set. **NOT tenant-scoped indexes** (Q7) are intentional design, not a bug — see `docs/edge/shadow-scanner.md` §9.1 for the cross-tenant safety contract.

#### Edge — EDGE-151-DOWNGRADE binary version-floor enforcement (2026-05-17, task-3166dda6)

- `tools/sign/version.go` (new) — `SemverCompare`, `VerifyVersionFloor`, `AdvanceFloor`, `ReadFloor`, `EmbedVersion`, `ParseVersion`, plus `FloorMetadata` struct and four new error sentinels (`ErrDowngradeAttempt`, `ErrFloorAdvanceFailed`, `ErrInvalidVersion`, `ErrNoVersionEmbedded`). Hand-rolled semver-2.0 comparator with natural-sort for `<alpha-prefix><digit-suffix>` pre-release identifiers (so `v1.0.0-rc2 < v1.0.0-rc10` matches operator expectations) — no new external dep added. Floor file write is atomic via write-tmp + `os.Rename`.
- `tools/sign/verifier.go` — `parseManifest` now skips lines starting with `#`, tolerating the new `# version: vN.N.N` metadata line emitted by `EmbedVersion`.
- `tools/sign/cmd/version-cli` (new) — `compare <a> <b>` and `monotonic-or-fail <new> <prior>` subcommands. The CI release-tag monotonicity gate and the install path share the same comparator through this binary.
- `tools/scripts/install.sh` + `install.ps1` — parse the embedded version from the manifest, resolve the persisted floor file (default `$HOME/.cordum/binary-version-floor.json`; override via `CORDUM_BINARY_FLOOR_FILE` / `-FloorFile`), refuse `BINARY-VERIFY-FAIL: downgrade attempt <cand> < <floor>` unless `--rollback-operator-override --rollback-reason <text>` is supplied. On successful activation the floor is rewritten atomically and a `binary-floor-advance` or `binary-floor-rollback` audit JSON-line is emitted on stderr (additive to the existing `binary-verify-{ok,fail}` schema, with extra `from`/`to`/`operator`/`reason` fields). Argv-parse-time guard refuses the override flag without a non-empty reason. Both shells explicitly reject malformed `# version:` strings before the compare (defense-in-depth against the `semver_lt` exit-2 sentinel silently riding through).
- `tools/scripts/release-local.sh` — embeds `# version: $RELEASE_LOCAL_VERSION` (default `v0.0.0-dev`) into SHA256SUMS before detach-signing.
- `.github/workflows/release.yml` — new `version-monotonicity` job runs first on `v*` tag push: refuses any tag whose semver is not strictly greater than the most-recent prior tag, preventing accidental sibling-release downgrade at tag time. The existing `sign-manifest` job now embeds `# version: <pushed-tag>` into the manifest before GPG detach-sign so production releases ship with the floor-enforcement metadata.
- `docs/security/binary-signing.md` — §2(g) flipped from "OUT OF SCOPE" to "ADDRESSED by EDGE-151-DOWNGRADE"; new §8A documents the manifest-embed format, the floor file shape and location, the operator-override flag pair, the audit-event schema, the CI monotonicity gate, and the out-of-scope residuals (floor-file tampering, CI-bypass via repo-admin, non-semver tags, external CVE lookup).
- 14 new automated test cases: 8 in `tools/sign/version_test.go` covering SemverCompare ordering (incl. pre-release and natural-sort), VerifyVersionFloor refuse/accept paths, AdvanceFloor + ReadFloor roundtrip + malformed-rejection, EmbedVersion idempotent + conflict-rejection, ParseVersion + missing-version detection. 8 in `tools/sign/cmd/version-cli/main_test.go` covering the CI gate's monotonic-or-fail and compare subcommands. 1 in `tools/sign/verifier_test.go` confirming the existing parseManifest tolerates the embedded `# version:` line. `install_test.sh` and `install_test.ps1` extended to 7+ scenarios each covering downgrade-refused, legit-upgrade, operator-rollback (with reason), garbage-version-rejection, and rollback-without-reason-refused.
- `cmd/cordum-agentd/` NOT touched — the daemon does not perform runtime upgrades; the install scripts are the only floor-mutating actors.

#### Edge — EDGE-144 runtime event ingestion adapter design + skeleton (2026-05-17, task-f2bf3c65)

- `core/edge/runtimeingest/` (new package) — `Adapter` validates + maps bounded, redacted runtime telemetry envelopes (process exec, file read/write, network connect, DNS query) into existing `edge.AgentActionEvent` records with `layer=runtime`, `decision=RECORDED`, `rule_tier=""`. `DecodeBatch` uses strict-schema (`json.Decoder.DisallowUnknownFields`) so smuggled raw keys (argv/args/cmdline/command_line/env/environment/file_content/file_contents/packet/payload/body/request_body/response_body/headers/header/cookie/cookies/secret/secrets/token/tokens/password/passwords/api_key/apikey/private_key/dns_response/response) are rejected at the wire boundary before reaching the redactor. Per-batch cap (`MaxRuntimeBatchEvents=256`), per-envelope JSON-size cap (`MaxRuntimeEnvelopeBytes=4 KiB`), per-redacted-string cap (`MaxRuntimeRedactedStringBytes=256`), per-label-entries cap (`MaxRuntimeLabelEntries=16`). Deterministic FNV-1a sampling keyed by `source_id|kind|source_event_id` so retries land in the same bucket; `MapResult.Dropped` reports `sampled_out` drops without persisting. Stable `EventID = "runtime-<fnv64a hex>"` so two batches with the same envelope idempotently produce the same event id.
- `core/controlplane/gateway/handlers_edge_runtime_ingest.go` (new) — `POST /api/v1/edge/runtime/events`. **Disabled by default**: returns 503 `service_unavailable` until `CORDUM_EDGE_RUNTIME_INGEST_ENABLED=true|1|yes` is set. When enabled, reuses existing Edge auth (`requireEdgePermissionOrRole(PermJobsWrite, "admin", "user")`), tenant resolution (`edgeTenantFromRequest` — X-Tenant-ID required, body/header mismatch → 403 `tenant_mismatch`), parent validation (`validateEdgeEventParents` — missing session/execution → 404, execution-session mismatch → 400 `execution_session_mismatch`), and persists via the existing atomic `edge.Store.AppendEvents` path — never NATS, never raw Redis. All-or-nothing batch acceptance — a single invalid envelope aborts the whole batch with no partial Redis writes. Per-route 1 MiB body cap via `http.MaxBytesReader` independent of the global maxBody middleware.
- `core/controlplane/gateway/gateway.go` — registered `POST /api/v1/edge/runtime/events` route between `/sessions/{id}/export` and the memory-pointers block; `core/controlplane/gateway/edge_routes_test.go` — added the new route to `edgeRouteExpectations()` so future refactors cannot silently drop it.
- `docs/api/openapi/cordum-api.yaml` — added the runtime/events path + 9 schemas (`EdgeRuntimeIngestSource`, `EdgeRuntimeProcessSummary`, `EdgeRuntimeFileSummary`, `EdgeRuntimeNetworkSummary`, `EdgeRuntimeDNSSummary`, `EdgeRuntimeEventEnvelope` with `additionalProperties:false`, `EdgeRuntimeIngestRequest`, `EdgeRuntimeIngestDropReport`, `EdgeRuntimeIngestResponse`). Validates clean: `bash tools/scripts/openapi-validate.sh` → "Woohoo! Your API description is valid".
- `docs/edge/runtime-ingestion.md` (new) — full operator contract: schema-mapping table for all 5 runtime kinds → existing `EventKind` constants; wire envelope JSON example; field rules including the forbidden raw-key list; constants table (caps, sampling); tenant + source-id auth flow; disabled-by-default rationale (503 chosen over 404 so operators can probe and managed-settings can flip the flag without redeploying); response shape; full error-code mapping table; 4-phase rollout (skeleton → metrics → adapter daemon → dashboard, all separate future tasks); "Why this shape" closure section.
- Tests (15 gateway + 50 adapter = 65 new tests, all PASS under `-count=3`): disabled→503, missing tenant header, no auth, body/header tenant mismatch, cross-tenant parents (no leak), missing parent, execution-session mismatch, empty batch, missing source_id, forbidden raw key (raw URL not echoed in error), oversize batch, GET method rejected, end-to-end Redis persistence with redaction round-trip (AKIA token does not survive), all-or-nothing partial-batch rejection. Adapter: each-kind mapping, stable EventID, unknown kind, required-field gate, batch-cap boundary (exact-cap accepted, cap+1 rejected), envelope-byte cap, label overflow, redaction of secret-shape strings in file/network/DNS, status enum mapping, artifact pointer pass-through, artifact cross-tenant reject, deterministic sampling stability, and DisallowUnknownFields rejecting 26 distinct forbidden top-level keys.
- **Out of scope for this task** (deferred to future EDGE-* tasks): the eBPF/Tetragon/Falco collector binary, runtime enforcement, dashboard timeline surface, new retention class, NATS subject, per-event Cordum Job mapping. Skeleton ships with the route present and disabled so operators can roll forward without redeploying.

#### Edge — EDGE-141 shadow finding store + APIs (2026-05-17, task-06aaab74)

- `core/edge/shadow/finding_store.go` (new) — `ShadowAgentFinding` lifecycle record + `FindingStatus` enum (`detected|resolved|suppressed`) distinct from the scanner-only EDGE-140 `Finding.Status`. Reuses `RedactConfigSummary` / `RedactPath` / `stripSecretMarkers` from the existing scanner package; defines a smaller `EvidencePointer` (URI + SHA256 + retention + redaction + per-tenant ownership) because shadow findings have no session/execution context and the existing `edgecore.ArtifactPointer` validation rejects empty session/execution/event ids. Validation rejects empty tenant/owner/principal/agent_product/risk/evidence_type, requires `evidence_summary` OR `evidence_artifact_ptr`, caps summary at 2 KiB, runs secret-marker stripping, generates `edge_shadow_<hex>` ids when callers omit them, and normalises UTC timestamps via an injectable `now` func.
- `core/edge/shadow/finding_store_redis.go` (new) — `shadow.RedisStore` wraps the shared gateway Redis client (no new connection, no Close ownership). Keyspace per PRD: `edge:shadow:finding:<id>` JSON + `edge:shadow:index:<tenant>` broadest ZSET + `edge:shadow:index:<tenant>:status:/:risk:/:agent:/:owner:` secondaries. `CreateFinding` is atomic via `TxPipeline` with best-effort JSON rollback on partial failure; idempotent on byte-equal re-create. `ListFindings` picks the narrowest index (status > risk > agent > owner > tenant fallback) and post-filters with bounded over-scan; cursor is opaque (`<score>:<id>`); stale or cross-tenant index members are cleaned opportunistically. `ResolveFinding` / `SuppressFinding` use atomic JSON + status-index move; terminal-state cross transitions return `ErrTerminalConflict`. Configurable `DefaultTerminalRetention=90d`; expired terminals are hidden from get/list and purged on the next list call.
- `core/controlplane/gateway/handlers_edge_shadow_agents.go` (new) — 5 handlers + the /ignore alias under `/api/v1/edge/shadow-agents`. All routes reuse existing Edge auth (`requireEdgePermissionOrRole(PermAuditExport|PermAuditRead, "admin")`), tenant resolution (`edgeTenantFromRequest`), and error envelope (`writeEdgeError`). Store errors map to 400/404/409/503/sanitised-500. Emits `shadow_agent.{detected,resolved,suppressed}` audit events on success ONLY; payloads carry tenant + finding + agent + risk + status + redacted_path + optional artifact pointer URI/SHA256 + bounded reason. `evidence_summary` is deliberately omitted from audit payloads (defense-in-depth despite ingest-time redaction).
- `core/audit/exporter.go` — added 3 audit event constants `EventShadowAgentDetected/Resolved/Suppressed`. `core/audit/soc2.go` — SOC2 control mapping (detected → CC7.2; resolved/suppressed → CC7.2 + CC8.1).
- `core/controlplane/gateway/gateway.go` — added `shadowFindingStore shadow.Store` field; init alongside `edgeStore`; registered 6 routes (canonical + /ignore alias).
- Tests (20 new across 2 files): store-level miniredis coverage (create persists all fields, rejects missing/oversized/secret evidence, get tenant isolation, list filters & cursor pagination, invalid cursor 400, resolve+suppress idempotency, cross-terminal 409, terminal retention hides expired + cleans stale indexes, nil-store ErrStoreUnavailable, closed-store error surfaces); gateway-level routing through `s.registerRoutes(mux)` (create→get→list happy path with audit + redaction assertions, tenant isolation 404, missing tenant header 400, bad filters 400, 503 on nil store, resolve+suppress audit emission, cross-terminal 409, /ignore alias path, raw-secret-stripping at the boundary, route-table coverage, resolve immutability for tenant_id/finding_id/evidence_summary/owner).
- `docs/api/openapi/cordum-api.yaml` — 6 path objects + 6 schemas (`ShadowAgentFinding`, `ShadowEvidencePointer`, `ShadowAgentFindingPage`, `CreateShadowAgentFindingRequest`, `ResolveShadowAgentFindingRequest`, `SuppressShadowAgentFindingRequest`). Net OpenAPI delta: +7 documented operations covering every new route.
- `docs/edge/shadow-agent-findings.md` (new) — operator-facing reference for the lifecycle states, endpoints, filters, evidence/redaction contract, retention, audit event names, SOC2 mappings, and the explicit scope boundaries (observe-only; no enforcement / remediation / dashboard / Cordum Job creation in this task).
- Observe/warn ONLY. No dashboard work, no enforcement hooks, no Cordum Job creation, no new Redis connection or event bus.

#### Docs — EDGE-143 design doc for Kubernetes / CI shadow detection (2026-05-17, task-de50a293)

- `docs/edge/kubernetes-ci-shadow-detector-design.md` (new) — design-only architecture & privacy specification for cluster-scope and CI-scope shadow-agent detection. Extends the EDGE-140 local-host scanner (`docs/edge/shadow-scanner.md`) and the in-flight EDGE-141 server-side finding store + EDGE-142 remediation generator to Kubernetes pods and CI runners (GitHub Actions, GitLab CI, Jenkins, Buildkite, CircleCI). Specifies: (a) detection signals — pod/namespace/workload metadata, workflow/job/runner metadata, direct provider-traffic hostname/category/counts only, never payload; (b) tenant/principal mapping precedence chains (pod label → namespace label → cluster config → SA config → quarantine; OIDC claim → repo map → workspace map → quarantine); (c) data minimization with extraction-time redaction + EDGE-140 secret-shape regex strip + 2048-byte cap; (d) proposed additive `ShadowAgentFinding` field set (`source_type`, `cluster_id`, `namespace`, `workload_kind/name`, `pod_uid`, `ci_provider`, `repo`, `workflow_id/job_id/run_id`, `runner_id`, `signal_set`, `confidence`, `first_seen/last_seen`, `false_positive_reason`, `exception_id`, `retention_class`) with backward-compat default `source_type="local"` for existing rows; (e) exception API `POST /api/v1/edge/shadow/exceptions`; (f) three rollout modes (observe-only default, warn = webhook to operator pipeline, enforce = ADR-gated future); (g) remediation classes mapped to EDGE-142 (`attach_mcp_gateway`, `attach_edge_session`, `deploy_managed_settings`, `route_via_llm_proxy`, `register_ci_workflow`, `declare_exception`, `resolve_manually`) with mandatory preview + backup/change-ticket gate on every mutating action; (h) false-positive controls for fork PRs, dependabot/renovate, ephemeral runners, managed-but-late heartbeat, telemetry gaps; (i) security/privacy review checklist (14 PR-template items); (j) 8 open questions blocking implementation tasks. **No production cluster code, no dashboard surface, no Cordum Jobs per agent action, no customer-cluster mutation, no TLS interception, no payload or secret capture by default** — design is observe-first, P3, and requires human signoff before any follow-up implementation task (EDGE-143.1 through EDGE-143.10 proposed) is filed.
- `docs/edge/shadow-scanner.md` — §9 Roadmap updated: EDGE-141/142 status refreshed from PLANNING to WORKING, EDGE-143 row links to the new design doc. The legacy assertion that EDGE-143 would design the P3 dashboard surface is corrected to note the dashboard is intentionally deferred (per the new design doc §17, the dashboard is its own future task family with its own ADR).

#### Dashboard — EDGE-105 MCP lane on Edge Session detail (2026-05-17, task-a04699dc)

- `dashboard/src/components/timeline/lanes/MCPLane.tsx` (new) — the MCP timeline lane mounted below the existing P0 hook timeline on `EdgeSessionDetailPage`. Classifies each `AgentActionEvent` into Servers / Tools / Approvals / Failures categories and renders one row per MCP-relevant event with a distinct icon + decision badge + relative timestamp. Click expands an inline inspector body. Honors the global `<MotionConfig reducedMotion="user">` wrapper.
- `dashboard/src/components/timeline/inspector/MCPInspector.tsx` (new) — six-field row-expand body: upstream server (`event.labels.mcp_server` with `agentProduct` fallback), tool name, decision (StatusBadge), approval link (router `Link` to `/approvals/<approvalRef>` when set), redacted args (`inputRedacted`), redacted result (`labels.result_redacted`). Renders an artifact-pointer chip with sha256-short when `event.artifactPtrs[0]` is present; external link uses `rel="noopener noreferrer"`.
- `dashboard/src/state/mcpLaneFilters.ts` (new) — Zustand slice + URL parse/serialize helpers for the chip-toggle filter state. The URL query `?mcp_lane=servers,tools,approvals,failures` shares the filter across operators; invalid tokens are silently dropped, and an empty parse falls back to the default all-active state.
- `dashboard/src/lib/redaction.ts` (new) — client-side defense-in-depth sanitizer. `sanitizeMCPField` trusts the `<name>_redacted` suffix verbatim (server-side redaction is authoritative); if only a bare sensitive field (`prompt`, `tool_input`, `result`, `args`, etc.) is present it returns the stable placeholder `"[redacted by client sanitizer]"`. `sanitizeMCPPayload` serializes the redacted blob when any `_redacted` key is present, else walks the raw payload and replaces sensitive field values.
- `dashboard/src/pages/EdgeSessionDetailPage.tsx` — three-line ADD only: import `MCPLane` and mount `<MCPLane events={events} />` between the existing P0 timeline section and `EdgeArtifactsPanel`. Zero modifications to the P0 hook timeline, `groupEdgeEvents`, or `TimelineGroupRow`; task rail #2 ("do not duplicate P0 timeline components; extend reusable lanes") honored.
- Tests (22 new): `MCPLane.test.tsx` (10) covers all event-kind rendering, the chip-toggle filter, the empty state, the bare-leak defense, the trusted `_redacted` pass-through, approval-link navigation, the artifact-pointer chip, the strict axe-core gate, the XSS escape, and URL parsing. `MCPInspector.test.tsx` (3) covers six-field render and absent-data fallbacks. `redaction.test.ts` (9) covers the field- and payload-level sanitizer contracts.
- `docs/mcp-server.md` — new "Dashboard MCP Lane" section documenting the lane surface, filter chip UX, inspector layout, redaction contract, empty state, and accessibility posture.

#### Tools — Self-test harness for the EDGE-068 argv-only exec lint (2026-05-17, task-c000a477)

- `tools/scripts/lint_no_secret_log.test.sh` (new, executable) — exercises Phase 4 of `lint_no_secret_log.sh` against three fixture corpora under `tools/scripts/testdata/lint_no_secret_log/`:
  - `phase4_pass/` — argv-only `exec.Command` plus the `go test -c` false-positive defense (the `-c` flag here is the go-test compile flag, not a shell command flag).
  - `phase4_fail/` — eight shell-spawn patterns: `sh -c`, `/bin/sh -c`, `bash -c`, `cmd /C`, `cmd.exe /c`, `powershell -Command`, a multi-line `exec.CommandContext` split across source lines (exercises the awk paren tracker), and `/usr/bin/sh -c` (absolute path).
  - `phase4_exception/` — the `cmd/cordumctl/doctor.go:878-883` runtime.GOOS branch with `// no-shell-exec-lint: operator-confirmed doctor repair only` markers, plus a minimum-shape inline marker.
  Plus T11 default-tree invariant: with `LINT_SCAN_ROOTS_OVERRIDE` unset, the lint must still exit 0 on the real `cmd/` and `core/` trees so the fixture corpus cannot bleed into the production scan.
- `tools/scripts/lint_no_secret_log.sh` — Phase 4 only: new `LINT_SCAN_ROOTS_OVERRIDE` env var (colon-separated dirs) replaces the default `cmd/` + `core/` find roots when set. Used exclusively by the test harness. Unset preserves the historical scan behaviour bit-for-bit.
- `docs/no-shell-exec-lint.md` (new) — documents the argv-only convention, why hook-boundary subprocesses must not route through a shell, the `// no-shell-exec-lint: <reason>` marker shape and required reason text, the current exception list (`cmd/cordumctl/doctor.go:880,882`), and the procedure for adding a new exception (architect review + marker + exception-list update in the same commit).
- `.github/workflows/ci.yml` — `go-test` job now runs `bash tools/scripts/lint_no_secret_log.test.sh` immediately after `lint_no_secret_log.sh` so a regression that silently weakens the guard fails CI.

### Changed

#### Dashboard — Jobs + Job Detail refresh: unified search, fold I/O into Overview, remove Policy Trace tab (2026-05-16, task-cafacca3)

- `dashboard/src/pages/JobsPage.tsx` — main search input placeholder expanded to "Search jobs (ID, topic, pool, tenant, session, run, trace)"; the underlying `filtered` predicate now matches `pool`, `tenant`, and `getJobParentRefs(j).sessionId` alongside the prior ID/topic/trace/run fields so users don't need to open the advanced filter bar to find jobs by those fields.
- `dashboard/src/pages/JobDetailPage.tsx` — tabs reduced from 5 to 2 (Overview + Audit Chain). Inputs + Outputs tab content (Context BlobViewer + Result BlobViewer) folded into Overview as `CollapsibleSection` rows below `AgentExecutionsPanel`. Policy Trace tab removed entirely (unused per task description); `GovernanceTimeline` import deleted from this page — the component file stays because `RunDetailPage.tsx` still consumes it. Legacy `?tab=inputs|outputs|policy-trace` deep-links gracefully migrate to Overview via the activeTab derivation so bookmarks don't 404.
- Tests: 4 obsolete tab-click tests (Inputs/Outputs/Overview-clears-tab-param + the 5-label tab-set assertion) deleted as the assertions test removed UI. New replacement asserts exactly 2 tabs (Overview + Audit Chain) and that GovernanceTimeline does not mount. One pre-existing test (`does not double-print ctx.run_id`) refined from page-wide assertion to the GenericContext-curated-row invariant — the new Context BlobViewer in Overview legitimately echoes raw ctx in JSON.

#### Dashboard — Agent Fleet consolidated from 4 tabs to 2 (2026-05-16, task-083581ca)

- `dashboard/src/pages/AgentsPage.tsx` — `topTabs` reduced 4→2 (Fleet Overview + Identities). Pool Topology absorbed into Fleet Overview as a segmented view-mode toggle (Table / By Pool) with `?view=by-pool` query-state persistence. Agent Registry deleted as redundant — its worker table duplicated Fleet Overview's; the standalone `AgentRegistryTab` function and the `useWorkers` import removed (~75 LOC). Identity Directory renamed to Identities (same content + EntitlementGate wrapper).
- Backward-compatibility migration: mount-time `useEffect` rewrites legacy `?tab=pools|registry|identity` query params via `setSearchParams(..., { replace: true })` so existing bookmarks resolve to the new tab+view combination (pools → fleet+view=by-pool; registry → fleet; identity → identities).
- `dashboard/src/pages/AgentsPage.test.tsx` — 2 new assertions: exactly `{Fleet Overview, Identities}` top-level tabs render; `{Pool Topology, Agent Registry, Identity Directory}` labels are absent. 3/3 PASS post-impl.

#### Dashboard — Edge promoted to top-level sidebar section; redundant Dead Letters entry removed (2026-05-16, task-266f21ad)

- `dashboard/src/components/layout/AppShell.tsx` — APP_SHELL_NAV_SECTIONS now ships 6 sections (Run, **Edge**, Govern, Catalog, Audit, Settings). The new `Edge` section sits between Run and Govern and contains: `Edge Sessions` (`/edge/sessions`), `Edge Approvals` (`/edge/approvals`), `Edge Audit` (`/edge/audit`). The Edge Sessions item moved out of Run so the Edge subsystem has visible breadth in the IA instead of being buried as one item in Run.
- `Dead Letters` sidebar entry removed from the Audit section. DLQ content has been folded into JobsPage as `?status=dlq` since task-0bcb9411; the sidebar entry was a redirect-stub that added navigation noise without a dedicated destination. `/dlq` URL still redirects via `App.tsx::DlqRouteRedirect` so bookmarked links resolve.
- `dashboard/src/App.tsx` — added 2 Navigate redirect routes:
  - `/edge/approvals` → `/approvals?lane=edge`
  - `/edge/audit` → `/audit?event_type_prefix=edge`
  Pathname-prefix routing (`findActiveSection`) keeps Edge highlighted at click time; post-redirect the section reflects WHERE the user IS (Run/Approvals or Audit), an accepted UX trade-off vs introducing a query-aware section matcher.
- `dashboard/src/pages/ApprovalsPage.tsx` — reads `?lane` from the URL; when `lane=edge`, filters approvals to those where `decisionSummary.source.startsWith("edge")`. Today's /approvals feed primarily carries gateway approvals; edge-source approvals populate the filtered view once edge sources are routed through the global feed.
- `dashboard/src/pages/AuditLogPage.tsx` — adds an `event_type_prefix` query state via nuqs; when set, filters events client-side by `e.action.startsWith(prefix)`. Same dependency on a future audit-feed wiring for the prefix to surface non-zero results; the URL contract is wired now.
- Tests: `dashboard/src/components/layout/AppShell.test.tsx` (updated existing 3 assertions + added 4 new) and `dashboard/src/App.routing.test.ts` (added 3 redirect-route source-regex assertions including `/dlq` preservation). 44/44 PASS post-impl.

### Added

#### EDGE-143.2 — GitHub Actions CI shadow detector (observe-only) (2026-05-17, task-42467eb5)

- `core/edge/shadow/github/` — new observe-only GitHub Actions detector library using `github.com/google/go-github/v74/github` and the existing EDGE-141 `shadow.Store.CreateFinding` path. Six signal extractors implement design doc §8.1: known agent action reference or `run:` leading-token match, missing `cordum/cordum-edge-attach` / EdgeSession heartbeat, self-hosted runner without Cordum label, CI env-var **names** only, known agent/MCP config-file presence with redacted path/summary, and direct-provider endpoint hostnames from operator-supplied log metadata.
- OIDC attribution follows §6.3/§6.4 precedence with real `coreos/go-oidc` verification (discovery/JWKS signature, expiry, issuer, and audience): verified claims first (`iss` default `https://token.actions.githubusercontent.com` per Q6 / `comment-a17f4f1c`, audience default `cordum-edge`, overrides via `CORDUM_EDGE_SHADOW_OIDC_TRUST_github` and `CORDUM_EDGE_SHADOW_OIDC_AUDIENCE_github`, `sub` persisted as `principal_id`), then configured org/repo map, then quarantine/`unknown`. `CORDUM_EDGE_SHADOW_OIDC_TRUST_github=disabled` skips the claims provider and falls back to org/repo mapping.
- False-positive controls per §14: ephemeral runner suppresses the self-hosted-runner signal; fork PRs route to quarantine with `fork_pr_ephemeral`; scheduled jobs, dependabot/renovate, test fixtures, and dev sandboxes are tagged with bounded `false_positive_reason` values.
- Data minimization is enforced at extraction time: no env-var values, no `${{ secrets.* }}` expansions, no raw log bodies, no full URLs with query strings, no config-file contents. Evidence stores bounded repo/run/signal metadata, sanitized env-var names, `github://org/repo/path` redacted paths, `shadow.RedactConfigSummary` output, and provider hostnames only.
- Observability: bounded Prometheus observer metrics `cordum_edge_shadow_finding_emit_total{source_type="github_actions",signal,risk}`, `cordum_edge_shadow_oidc_verify_total{provider,result}`, and `cordum_edge_shadow_gh_rate_limit_remaining{provider}`; audit events use `Action="shadow_agent.observed"` / `EventType="edge.shadow_finding_created"` with `source_type=github_actions`, and OIDC failures emit `shadow_agent.oidc_verify_failed`.
- Tests: `core/edge/shadow/github/detector_test.go`, `reopen_test.go`, and `oidc_verifier_test.go` cover all six signal extractors, run-command leading tokens, EdgeSession heartbeat suppression/error audit, OIDC default/override/disabled plus real verifier signature/expiry/audience paths, OIDC subject principal mapping, quarantine/unknown fallback, six FP controls, data-minimization canaries, §10.1 typed CI fields, and observability. Focused package passed at `go test ./core/edge/shadow/github/... -count=3`.

#### EDGE-143.8 — `cordumctl edge doctor --shadow-cluster` / `--shadow-ci` preview flags (2026-05-17, task-0518f4b8)

- `cmd/cordumctl/edge_doctor_shadow.go` — adds the `--shadow-cluster=<kubeconfig-path>` and `--shadow-ci=<provider>:<token-or-config-path>` flags to the existing `cordumctl edge doctor` command. Both are **read-only previews**: they invoke the EDGE-143.1 Kubernetes / EDGE-143.2 GitHub Actions / EDGE-143.3 (GitLab|Jenkins|Buildkite|CircleCI) shadow detectors in dry-run mode against operator-supplied kubeconfig / CI tokens and print the would-emit findings to stdout. Findings are **never persisted** to the EDGE-141 store and **never mutate** the cluster or CI provider. The `dryRunStore` impl of `shadow.Store` records `CreateFinding` calls to an in-memory slice; every read method returns `ErrNotFound` or an empty page so no caller can mistake dry-run state for real EDGE-141 state.
- Kubernetes preview reuses `k8s.NewDetector(...)` from `core/edge/shadow/k8s` unchanged; the detector's `kubeReader` interface (`detector.go:115`) only declares `listPods` / `listNamespaces` / `listServices` / `getServiceAccount` / `listNetworkPolicies`, so no Create / Update / Patch / Delete verb is reachable from any code path in this command. Client built via `k8s.io/client-go/tools/clientcmd.NewNonInteractiveDeferredLoadingClientConfig` so the loader never prompts. Default config mirrors `k8s/detector_test.go:71-82` fixture defaults (KnownAgentImages, ImageRegistryAllowlist, MCPPortNames).
- CI preview wiring note: EDGE-143.8 originally shipped with provider-not-supported responses until EDGE-143.2/.3 detector modules landed. EDGE-143.2 now provides the GitHub Actions detector library contract; `cordumctl edge doctor --shadow-ci github:...` still needs a follow-up wiring step to call it, while GitLab/Jenkins/Buildkite/CircleCI remain gated on EDGE-143.3. The `edgeDoctorCIHTTPTransport http.RoundTripper` seam is in place for `TestEdgeDoctor_ShadowCI_ReadOnly` to assert no POST / PUT / PATCH / DELETE is ever issued once providers are wired. Unsupported providers (e.g. `azuredevops`) print `provider <X> not recognized; supported: github/gitlab/jenkins/buildkite/circleci`; malformed specs (missing colon) print `--shadow-ci value must be in <provider>:<token-or-config-path> format`.
- `--json` flag emits a machine-parsable envelope `{mode, dry_run, provider, findings}` where `findings` is always present as `[]shadow.ShadowAgentFinding` (empty slice when zero findings — never nil — so JSON consumers do not need a nil guard).
- Tests: `cmd/cordumctl/edge_doctor_shadow_test.go` — 9 tests + 11 subtests covering `--shadow-cluster` happy path / read-only invariant / JSON shape / finding emission / empty-path validation; `--shadow-ci` 5-provider unsupported case + unknown-provider case + malformed-spec case + 6-provider read-only HTTP invariant; flag-registration introspection. `go test ./cmd/cordumctl/ -count=3 -run 'TestEdgeDoctor_Shadow|TestEdgeDoctor_Flags_Registered'` → ok 0.226s (0 failures, 0 flakes). Full suite `go test ./cmd/cordumctl/... -count=3` → ok 58.781s. Adjacent `core/edge/shadow`, `core/edge/shadow/k8s`, `core/edge/shadow/network` all PASS at -count=3.
- Documentation: new file `docs/cordumctl/edge-doctor.md` covers usage syntax, value formats, what each flag invokes, the read-only invariant, JSON envelope shape, and partial-support note for providers gated on EDGE-143.2/.3.
- `go.mod`: +1 indirect `github.com/spf13/pflag v1.0.6` (transitively from `k8s.io/client-go/tools/clientcmd`). No direct dependencies added.

#### EDGE-143.4 — Network-signal aggregator for direct LLM provider traffic (observe-only) (2026-05-17, task-2b0edf73)

- `core/edge/shadow/network/` — new library package that reads operator-supplied egress / proxy logs (file path, UDP syslog endpoint, or stdin stream) and classifies direct LLM-provider traffic per the design doc §9.1 **lawful-metadata catalog**: persisted fields are limited to `hostname` (e.g. `api.anthropic.com`), `category` (`anthropic_api`/`openai_api`/`google_api`), `count_bucket` (1/10/100/1000/10000/100000+), workload identity (post-PII), and operator-supplied `endpoint_hash`. `enforceCatalog` strips anything outside the catalog at the ProcessRecord boundary (defense in depth — IPs, full URLs with query strings, bearer tokens, request/response bodies, and User-Agent strings can never reach a persisted finding even if a careless ingestor populates them on `LogRecord`).
- **NG7 contract — observe-only, no Cordum-side capture.** Cordum does NOT intercept network traffic; the detector reads what the operator has already produced. The package contains zero raw-socket / pcap / TLS-interception code; `TestNetworkDetector_Ingest_NoCaptureNG7` grep-asserts the absence of `pcap.*`, `gopacket`, `afpacket`, `net.ListenPacket`, `syscall.SOCK_RAW`, `crypto/tls.Server`/`NewListener`, and `x/sys/unix.SOCK_RAW` across the package source. Syslog ingest uses `net.ListenUDP` as a server-side bind (READ-only; the conn handle is never used to send bytes back).
- **Q2 PII handling per binding governor ruling** ([comment-a17f4f1c on task-de50a293](docs/edge/kubernetes-ci-shadow-detector-design.md)): `CORDUM_EDGE_SHADOW_PII_MODE=pseudonymize|hash|drop` env flag controls the `principal_id` transform (the value IS pseudonymous personal data per GDPR Art. 4(1) when sourced from `github.actor` / CI usernames). `pseudonymize` (default): first 3 chars of raw + first 8 hex chars of SHA-256(raw) → 11-char stable correlation handle. `hash`: first 16 hex chars of SHA-256(raw) only. `drop`: `"dropped"` sentinel. Invalid value fails-fast at `NewDetector` startup. Tests `TestNetworkDetector_PIIMode_{Pseudonymize,Hash,Drop}` cover all 3 modes with explicit SHA-256 round-trip assertions.
- **§9.3 risk classification** — `quarantine` tenant → `risk=high`; missing-attach (workload not in `Config.KnownAttachWorkloadIDs`) → `risk=medium`; stale heartbeat (last-attach older than `HeartbeatStaleThreshold`, default 5 min) → `risk=high`; fresh attach → `risk=low`. Tested via `TestNetworkDetector_RiskClassification_{NoAttach,StaleHeartbeat,QuarantineTenant}`.
- **§6.1 tenant + principal precedence** — `workload_identity` (Config.WorkloadTenantMap hit) → `oidc` (Config.OIDCTenantMap hit) → `quarantine`. Recorded in `finding.TenantSource` / `finding.PrincipalSource` via the typed-source enum constants `TenantSourceWorkloadIdentity` / `TenantSourceOIDC` / `TenantSourceQuarantine` (and Principal- equivalents). Tested via `TestNetworkDetector_TenantMapping_WorkloadOIDC` with 3 sub-cases.
- **EDGE-141 reuse** — findings persist via `shadow.Store.CreateFinding` with `SourceType=shadow.SourceTypeNetwork`, `SourceID="network:<Config.SourceID>"`, `Hostname=<provider host>`, `RedactedPath=shadow.RedactPath("network://<category>/<endpoint_hash>")`, `EvidenceType="network_direct_provider_traffic"`, `SignalSet=["direct_provider_traffic"]`, `RetentionClass=shadow.ShadowRetentionDefault`, `FirstSeen`/`LastSeen=now`. No parallel finding store, no parallel emit pipeline.
- **Observability** — `Observer` interface emits `RecordFindingEmit(signal, risk, ingestSource)`, `RecordPIIModeActive(mode)` (gauge, set once at `NewDetector`), `RecordLogRecord(ingestSource, result)` (per-record counter; results: `emitted`/`skipped_unknown_host`/`skipped_no_hostname`/`store_error`/`process_error`), and `EmitAudit(audit.SIEMEvent{Action:"shadow_agent.observed", Decision:"observed", Extra:{finding_id, source_type=network, signal, hostname, category, count_bucket, tenant_id, tenant_src, principal_src, risk}})`. Bounded labels only — tenant / workload / hostname / category are NEVER metric labels (high cardinality); they live on the finding + audit Extra payload. `NoopObserver` is the safe default when callers have not wired observability.
- **Tests** — 13 scenario tests covering 3 ingest sources, NG7 grep-walk, §9.1 catalog enforcement with adversarial bannedURL / bannedBearer / bannedIP record, all 3 PII modes, all 3 risk classes, all 3 tenant-mapping precedence tiers, full §10.1 typed-field assertion, and observability spy. `go test ./core/edge/shadow/network/ -count=3` → ok 1.245s, 0 failures, 0 flakes. `go vet ./core/edge/shadow/network/...` clean.
- **Documentation** — `docs/edge/shadow-scanner.md` §9.3 extended with the operator-facing summary; `docs/edge/managed-settings-deploy.md` §11 adds the **GDPR / UK-DPA processing-record template** per Q2 (data categories, lawful basis, retention, controller / processor split, DSAR contact). No new top-level doc, no audit.md update, no dashboard surface — strictly an additive library landing.

#### EDGE-104 — cordumctl mcp attach/preview/rollback for Claude Code, Codex, and Cursor (2026-05-16, task-9351f243)

- `cmd/cordumctl/mcp_attach.go` + `mcp.go` — new `cordumctl mcp <preview|attach|rollback>` verbs alongside existing `pending|approve|reject|tools|keygen|upstream`. `attach` requires `--apply` to write; without it falls through to a preview run so operators see exactly what would change.
- `cmd/cordumctl/mcp_attach_common.go` — shared `AttachAdapter` interface + lifecycle helpers (`PreviewAttach`, `ApplyAttach`, `RollbackAttach`). Backup-on-modify via `<path>.bak.<unix_ms>` with deterministic newest-first restore. Atomic writes via tempfile + `os.Rename` (cross-fs fallback to copy+remove). Mode `0600` on written files. Secret redaction in preview output masks `sk-*`, `ghp_*`/`gho_*`, `Bearer <token>` patterns before any stdout write.
- `cmd/cordumctl/mcp_adapter_claude_code.go` — targets `~/.claude.json`, user-scope `mcpServers` map. HTTP/SSE entries render as `{type, url}`; stdio as `{command, args}`. Preserves all sibling keys (project list, history, theme) verbatim via `map[string]any` round-trip + stable-sorted re-serialize.
- `cmd/cordumctl/mcp_adapter_codex.go` — targets `~/.codex/config.toml`. Hand-rolled byte-level splicer rather than adding a TOML library dep: locates `[mcp_servers.<id>]` blocks, replaces in place for an existing gateway entry, appends with a blank-line separator for a new one. Operator-authored comments + whitespace in non-mcp_servers sections are byte-preserved. HTTP gateways render as a stdio invocation of `cordumctl mcp proxy --endpoint <URL>` since Codex's documented MCP transport is stdio-only.
- `cmd/cordumctl/mcp_adapter_cursor.go` — targets `~/.cursor/mcp.json`. Same JSON-merge primitive as Claude Code; only the stdio entry shape differs (Cursor docs require explicit `type: "stdio"`).
- Schema provenance constants on every adapter (`<Client>SchemaURL` + `<Client>SchemaDate`, fetched 2026-05-16 from current docs). Exposed via `AttachSchemaProvenance(client)` for audit scripts.
- Tests: `cmd/cordumctl/mcp_attach_test.go` — 11 test functions × 3 clients (`claude_code`, `codex`, `cursor`) covering preview missing/existing/malformed, apply creates-new/backs-up-existing, rollback restores/missing-backup-fails, secret redaction, idempotency, per-platform default path resolution (Linux + Windows home shapes), and dispatcher-level `attach` without `--apply` writes nothing.
- Attach is the convenience/adoption path; for enterprise enforcement use the managed-settings flow (`cordumctl edge managed-settings export`, EDGE-150). The canonical cordum-gateway upstream config comes from the EDGE-101 registry (`core/edge/mcp_upstream_registry.go`).
- Docs: `docs/mcp-server.md` § "Attach Commands (EDGE-104)" covers subcommand surface, per-client paths, backup semantics, rollback, secret redaction guarantees, and schema-version tracking.

#### EDGE-103 reopen #1 — approval-required payload + Edge mint dual-write (2026-05-16, task-968d6646)

- `core/mcp/registry.go` — `ApprovalRequired` struct extended with
  `ApprovalRef`, `ArgsHash`, `ExpiresAt`, `PolicySnapshot`, `RetryHint`
  (all `omitempty`). Resume authority is now `ApprovalRef`; `ApprovalID`
  stays for backward-compat SIEM correlation only. Doc comment makes the
  contract explicit so client SDKs branch on the right handle.
- `core/mcp/approval_hold.go` — new exported `BuildMCPApprovalBinding(tenant, server, params, policySnapshot) (actionHash, inputHash)` centralises the hash tuple that mint + consume MUST agree on. Both sides call this helper so a refactor cannot accidentally drift one path's hashing and surface `args_mismatch` on every legitimate retry. `ProcessApprovalClaim` rewired to use the helper.
- `core/controlplane/gateway/mcp_gate.go` — `gatewayApprovalGate` gains `edgeStore` / `policySnapshot` / `serverName` fields wired via new `WithEdgeApprovalMint`. `gate.Check` now populates the full `ApprovalRequired` contract and dual-writes an `EdgeApproval` alongside the legacy `MCPApprovalStore` record when `mcp.CallMetadata` carries `SessionID`/`ExecutionID` — the Edge ref becomes the resume handle. Falls back to legacy-only (approval_ref == approval_id, resumable via retry-with-same-args) when Edge metadata is absent so HTTP MCP transit without an `EdgeSession` keeps working.
- `core/controlplane/gateway/handlers_mcp.go` — `wireMCPApprovalGate` calls `gate.WithEdgeApprovalMint(s.edgeStore, s.mcpPolicySnapshotFunc(), mcpPolicyServerName)` when `s.edgeStore` is non-nil so production boot exercises the dual-write path automatically.
- Tests: `core/controlplane/gateway/mcp_gate_test.go:TestGate_ApprovalRequiredCarriesResumeMetadata` (new field assertions), `core/mcp/approval_hold_test.go:TestBuildApprovalClaimRequest_MintAndConsumeProduceMatchingHashes` + `TestBuildMCPApprovalBinding_StripsApprovalRef` (helper determinism + `_approval_ref` strip), `core/mcp/approval_hold_test.go:TestProcessApprovalClaim_TypedConflictKind` extended with `consumed`/`tuple_mismatch`/`cross_tenant`/`rejected` subtests (all 7 production `ApprovalConflictKind` values), `core/controlplane/gateway/mcp_policy_boot_test.go:TestMCPProdBoot_ApprovalHoldWiredWhenFlagOn` (HasApprovalHold==true regression guard for QA's prior dead-path issue), and `core/mcp/server_approval_hold_e2e_test.go` (4 new JSON-RPC E2E tests: -32099 envelope contract, -32096 args_mismatch lifecycle, consume-once + args-strip dispatch, gateway-misconfigured on missing CallMetadata).

#### EDGE-101 - MCP upstream server registry (2026-05-16, task-fb11aa72)

- New `/api/v1/edge/mcp/upstreams` registry API plus `cordumctl mcp upstream`
  subcommand for managing approved upstream MCP servers. Entries store
  name/transport/endpoint-or-command/tenant/auth-secret-ref/labels/risk/enabled
  metadata and keep disabled records visible to admins by default.
- Validation rejects raw secrets (`secret://` refs only), unsafe strict-mode
  local endpoints, shell-metacharacter `stdio` commands, tenant/name key escapes,
  and enterprise-strict entries that are not on the MCP allowlist.
- Updates write a 30-day backup of the previous registry record before overwrite,
  with collision-resistant backup keys for rapid consecutive updates.
- Builds on the EDGE-100 MCP gateway skeleton; EDGE-104 attach/preview commands
  and EDGE-105 dashboard surfaces consume this registry. Structured gateway logs
  emit `mcp-upstream-<op>` outcomes without secret refs or values.

#### REQUIRE_HUMAN threshold routing in safety kernel (2026-05-16, task-96f931fe reopen #1)

- Supersedes the rejected `cf40ce81` (deleted in `75ed120d`, 1138 LOC
  removed). Rejected predecessor placed 1350 LOC in
  `core/policy/actiongates/*` (forbidden by governor amendment
  `comment-e58c8328`) and used a 3-output model with an
  EducationalContext carrier that does not exist in the architecture
  (carved out by architect amendment `comment-79a9e609`). This entry
  describes the replacement implementation.
- New `core/infra/config/safety_policy.go` `RequireHumanThreshold`
  struct (`MinSeverityForDeny string`, `MinConfidenceForDeny float32`,
  `DowngradeWhenPromptOnly bool`) wired as `SafetyPolicy.RequireHuman`.
  Zero value preserves legacy DENY-on-match behavior; operators opt in
  per-tenant via YAML.
- Safety-kernel input-rule dispatch in
  `core/controlplane/safetykernel/kernel.go` now consults the threshold
  inside the matched-rule loop. A `deny`-authored rule downgrades to
  `pb.DecisionType_DECISION_TYPE_REQUIRE_HUMAN` when any of three
  conditions hold (logical OR): finding severity below the floor,
  finding confidence below the floor, or
  `DowngradeWhenPromptOnly && input.Action == nil`. Action-bound
  high-severity high-confidence DENYs are unchanged — the
  "unchanged from today" branch the architect amendment carved out.
- 2-output model only. No new `pb.DecisionType` value, no
  EducationalContext field, no `input_text`-derived trust source.
  Audit / dashboard / approval-store paths consume the downgraded
  decisions through the existing `REQUIRE_HUMAN` surface.
- `core/controlplane/safetykernel/input_policy.go` carries the
  `shouldDowngradeDenyToRequireHuman` helper + `severityRank` ordinal
  mapping. 9 GREEN unit tests in
  `core/controlplane/safetykernel/decision_threshold_test.go`:
  5 FP scenarios (defensive `/etc/passwd`, `rm -rf` mention,
  API-key rotation, approval-token logging, metadata-service
  education) assert `DENY → REQUIRE_HUMAN`, plus action-bound
  stays-DENY guard, zero-threshold legacy guard, rule-tier severity
  floor precedence, and severityRank mapping. `-count=3` flake check
  clean.
- Structured log `input rule matched` now records the resolved
  `outputDecision` field so operators see at a glance when a
  `deny`-authored rule routed to `require_human` instead.
- Docs: `docs/safety/decision-thresholds.md` rewritten end-to-end to
  reflect the 2-output dial, the routing table, the 5 FP scenarios,
  the anti-patterns (no session-metadata carrier, no `input_text`
  trust), and the implementation references.
- DoD #6 (AgentShield holdout regression) is **deferred**:
  `agentshield-benchmark` is not our repo per
  `[[feedback_dont_touch_agentshield_benchmark]]`; verifying real
  numeric over-refusal reduction requires running the AgentShield
  regression against a gateway built from this commit which is a
  separate operational task. Functional correctness is verified by the
  9 unit tests above + the full `safetykernel` suite passing
  (`go test ./core/controlplane/safetykernel/... -count=1`).

#### EDGE-102 follow-up — Wire MCPServer.WithPolicyGate at gateway boot (2026-05-16, task-e9d9a37d, bundles task-3d5c4f37)

- Gateway boot path (`core/controlplane/gateway/handlers_mcp.go`
  `startMCPRuntimeFromConfig`) now calls `MCPServer.WithPolicyGate` +
  `WithApprovalHold` against real backing stores when the new
  `mcp.policy_gate_enabled` config flag is true. Default false per
  `feedback_dont_change_deployment_defaults` — operators opt in
  explicitly per deploy; missing config key leaves the gate off.
- New `core/controlplane/gateway/mcp_policy_boot.go` introduces two
  small production adapters that the EDGE-102 surface previously
  routed through noop fallbacks:
  - `edgeStoreEventEmitter` adapts the existing `*edgecore.RedisStore`
    (the same instance `s.edgeStore` Edge events already land on) to
    `mcp.EventEmitter` — `mcp.tool.pre` / `mcp.tool.post` /
    `mcp.tool.failed` events now persist alongside hook + LLM events
    on one canonical stream.
  - `productionArtifactStore` adapts the existing `artifacts.Store`
    (the Redis-backed pointer store the export bundler reads) to
    `mcp.ArtifactStore` — oversized redacted MCP-request/response
    payloads land in artifact storage with content-addressed SHA-256
    pointers carrying tenant/session/execution/event labels for the
    dashboard's evidence-export pivot.
- Approval-hold consume path (`_approval_ref` arg, EDGE-103) now
  resolves claims through `edge.RedisStore.ClaimApproval` with a
  `PolicySnapshot` closure sourced from `loadPolicyBundles` so the
  consume-side snapshot matches mint-side (closes the c530c1c0
  ServerName + snapshot guard from PR #276).
- Bundled scope from task-3d5c4f37: ALLOW_WITH_CONSTRAINTS gate
  decisions now propagate the `_constraints` map through to the
  emitted pre + post + failed events. `AgentActionEvent.Constraints`
  field added (omitempty so legacy ALLOW events keep their wire
  shape); `newPostEvent` derives `Decision` via
  `mapPolicyDecisionToEdge` so an AWC verdict records
  `Decision=constrain` rather than degrading to `allow` on the post
  event. Shape mirrors `core/edge/agentd EvaluateResponse.Constraints`
  per the "No parallel subsystems" epic rail.
- Operator-facing boot log:
  `slog.Info("mcp.policy_gate wired", server_name=cordum.builtin, policy_gate_active, approval_hold_active, emitter, artifact_store)`
  when the flag is on; `slog.Info("mcp.policy_gate skipped", reason)`
  when off. One greppable line per acceptance criterion #4.
- `logToolCallDecision` now records `slog.Int("constraint_count", ...)`
  so AWC bursts are greppable from the live log stream; constraint
  VALUES are never logged (CLAUDE.md security rail).
- New `MCPServer` accessors `HasPolicyGate() / PolicyServerName() /
  PolicyEventEmitter() / PolicyArtifactStore() / HasApprovalHold()`
  double as boot-log inputs and stable surfaces for boot-wiring
  tests / future dashboard health probes.

#### EDGE-140 — Local shadow-agent scanner observe mode (2026-05-16, task-74ac5153)

- New `core/edge/shadow/` package implements an opt-in P3 local scanner
  that detects likely-unmanaged Claude Code / Codex / Cursor MCP
  configurations, known agent process names, and known agent-credential
  env-var names. Observe-mode only: zero enforcement actions, zero
  filesystem mutation, zero subprocess invocation. The static-source
  TestScannerRefusesEnforcement guard greps the package for
  `os.Remove` / `os.WriteFile` / `os.Rename` / `os.RemoveAll` /
  `exec.Command` / `"os/exec"` and fails the build if any appears in a
  non-test file (task rail #2 'no enforcement').
- Privacy boundary: the scanner reads only structural JSON / TOML
  fields (`mcpServers` keys + transport + endpoint hostname) — never
  command-lines, env-var values, prompt content, or any field outside
  the recognised schema. Defence-in-depth `RedactConfigSummary`
  regex-strips 8 secret-shape patterns (`sk-`, `sk-ant-`, `ghp_`,
  `gho_`, `xoxb-`, `Bearer`, `BEGIN PRIVATE KEY`, `BEGIN CERTIFICATE`)
  and bounds output to ≤2048 bytes.
- Managed-config skip: configs carrying the EDGE-150
  `CORDUM_EDGE_MANAGED_POLICY_MODE=enterprise-strict` invariant emit
  `Finding{Status:"managed_skip"}` rather than a shadow flag, so
  enterprise-managed fleets are not drowned in false-positive alerts
  (DoD #4 'managed config not flagged').
- New `cordumctl shadow scan` subcommand wires the scanner with three
  CLI flags: `--enable-shadow-scan` (opt-in), `--output <path>` (mode
  0600 JSONL output; default stdout), `--tenant` / `--principal`
  (override attribution fields). The env-var
  `CORDUM_EDGE_SHADOW_SCAN_ENABLED=true|1|yes` is honoured as an
  equivalent opt-in. Default invocation (no flag, no env) prints a
  polite no-op message and exits 0 so CI pipelines can include the
  command unconditionally.
- Cross-platform process enumeration via
  `github.com/shirou/gopsutil/v3 v3.24.5` (plus 7 indirect transitives
  including go-ole, plan9stats, perfstat, m1cpu, go-sysconf, numcpus,
  wmi); test seam `WithProcessLister` injects a mock so unit tests are
  OS-independent. Symlink-attack hardening via `os.Lstat` (refuses to
  follow); large-config OOM hardening via `io.LimitReader` at 1 MiB
  cap with `Status:"partial"` reporting.
- Threat model + operator runbook: `docs/edge/shadow-scanner.md`
  documents the trust boundary, opt-in gate, detection sources, finding
  schema, managed-config skip semantics, and operational guidance.
  Explicitly NO dashboard surface in this task (task rail #3 'Shadow
  Agents were cut from P0'); future EDGE-141 adds the server-side
  finding store, EDGE-142 the remediation-hint generator, EDGE-143 the
  P3 dashboard design.

#### EDGE-100 — P1 MCP Gateway service skeleton (2026-05-16, task-0ffcac35)

- New `core/mcp/gateway_skeleton.go` exposes `RegisterGatewayRoutes(mux, deps)` +
  `NewGateway(deps)` and four `*Gateway` handlers (HandleHealth, HandleConfig,
  HandleUpstream, HandleClientConnect) for the per-tenant
  `/api/v1/mcp/gateway/*` route family. Reuses `edge.Store` for evidence
  persistence (no parallel store) and surfaces tenant resolution +
  gateway-enable lookup as injectable function fields on `GatewayDeps` so the
  API gateway can plug in its existing `resolveTenant` /
  `requireTenantAccess` / `auth.FromRequest` helpers without inventing
  wrapper types.
- `core/infra/config/mcp.go` now owns `MCPPolicy`, including
  `GatewayEnabled bool`, `UpstreamServers []UpstreamServerConfig`, and
  `AllowedUpstreams []string`. Default `false` ships fail-closed per DoD #1;
  EDGE-101 will populate the runtime upstream registry and wire per-tenant
  enable lookup from the config snapshot. Existing single-server MCP
  endpoints preserved; gateway-mode is strictly additive.
- `core/controlplane/gateway/gateway.go` adds `mcpGatewayHandlers(s)` helper
  that constructs the gateway against `s.edgeStore` (or substitutes a
  503 `gateway_unavailable` stub when the store is unavailable) and
  registers all four routes through the existing `s.registerRoute` +
  `s.instrumented` pipeline. Route table + OpenAPI coverage tests both
  pass.
- Event kinds `mcp.server.connected` + `mcp.server.failed` (pre-existing
  at `core/edge/event.go:51-52`) are now emitted only through
  store-supported EdgeSession + AgentExecution evidence roots with the
  resolved tenant + principal — never from body claims (task rail #3).
  Connect-success creates EdgeSession + AgentExecution + connected event.
  The P1 failed-event case is GatewayEnabled=true with no upstream
  configured; bootstrap/store failures before an AgentExecution exists are
  logged structurally instead of being claimed as orphan events.
- New OpenAPI operations: `getMcpGatewayHealth`, `getMcpGatewayConfig`,
  `postMcpGatewayUpstream`, `postMcpGatewayClientsConnect`.
- New tests: `core/mcp/gateway_skeleton_test.go` and
  `core/mcp/gateway_skeleton_redis_test.go` cover health,
  config-redaction, disabled-default zero records, no-upstream failed-event
  persistence via real RedisStore, tenant attribution, missing tenant,
  append-failure handling, and no orphan failure events; plus
  `core/edge/event_mcp_server_test.go` (2 wire-string constants).
- Dashboard surfacing of gateway events deferred to EDGE-105
  (task-a04699dc) — no dashboard files touched in this task.
- EDGE-101 (upstream registry) + EDGE-104 (real client attach) + EDGE-105
  (dashboard surface) build on this contract.

#### EDGE-152 — cordum-agentd keychain + service bootstrap hardening (2026-05-15, task-00320a80)

- New `core/edge/keychain` package wraps the host OS-native credential
  store (macOS Keychain, Linux Secret Service / libsecret, Windows
  Credential Manager) behind a small `Keyring` interface with a mock
  for tests and a `LoadSecret` helper that selects between strict and
  dev bootstrap policies. Backed by `github.com/zalando/go-keyring
  v0.2.8`.
- `cmd/cordum-agentd` now sources `CORDUM_AGENTD_NONCE` +
  `CORDUM_API_KEY` from the OS keychain at startup before `LoadConfig`
  consumes the env map. Strict mode
  (`CORDUM_AGENTD_STRICT=true` or `CORDUM_EDGE_POLICY_MODE=enterprise-strict`)
  fails closed with a `BOOTSTRAP-FAIL:` diagnostic when the keychain
  is unavailable or unprovisioned; dev mode emits a structured warn
  and falls back to the env value (redacted in logs). The pre-existing
  `redactForStderr` / strict-mode codepath is unchanged. Closes the
  EDGE-031 P0 tradeoff where same-user `ps -E`, `/proc/<pid>/environ`,
  and shell history could expose runtime credentials.
- Service-manager templates: `tools/scripts/launchd/com.cordum.agentd.plist`
  (user-mode launchd), `tools/scripts/systemd/cordum-agentd.service`
  (systemd `--user`, hardened with `NoNewPrivileges` /
  `ProtectSystem=strict` / `SystemCallFilter`), and
  `tools/scripts/windows/cordum-agentd-service.xml` (WinSW). All three
  carry only `CORDUM_AGENTD_STRICT=true` + log level — **no
  secret-bearing env entries**. Provisioning helpers
  `tools/scripts/agentd-install/install.sh` (macOS / Linux) and
  `install.ps1` (Windows) read secret values through sealed prompts
  (`stty -echo` / `Read-Host -AsSecureString`) so values never appear
  on the operator's command line or in shell history.
- Adversarial fixture
  `tools/scripts/agentd-install/synthetic-test/run.sh` provisions
  synthetic test-only secrets, starts cordum-agentd in strict mode,
  and `grep -F`s stdout / stderr / journald / committed unit files for
  the verbatim synthetic bytes. Non-zero exit on any leak.
- Threat model + ops runbook: `docs/security/agentd-keychain.md`
  documents the per-platform mapping, strict/dev mode matrix, trust
  boundary (PREVENTS env-table exposure, shell history, settings.json
  carrying secrets; DOES NOT PREVENT root keychain dump, memory dump,
  social engineering), key-rotation ritual, and structured-log audit
  schema (`keychain.load`, `keychain.env_fallback`,
  `keychain.load.miss`, `keychain.load.unavailable`).
- Dashboard surface for agentd bootstrap status is deferred to a
  sibling task; this work touches no `cordum/dashboard/` files. Sibling
  enterprise-hardening series: EDGE-150 (managed-settings, this
  Unreleased section) and EDGE-151 (binary signing/notarization).

#### EDGE-151 — Hook and agentd binary signing/notarization (2026-05-15, task-909be4cb)

- New `tools/sign/` Go package implements release-time binary integrity:
  pure-Go OpenPGP detached-signature verification over a cosign-compatible
  `SHA256SUMS` manifest, per-binary SHA-256 recomputation in constant time
  via `crypto/subtle`, manifest-path-traversal rejection, and a build-time
  pinned `PinnedReleaseFingerprint` (`-ldflags '-X
  github.com/cordum/cordum/tools/sign.PinnedReleaseFingerprint=<hex>'`)
  that defeats single-file `cordum-release.pub.asc` substitution.
- Release CI (`.github/workflows/release.yml`) ships a two-tier scheme on
  every `v*` tag: Tier 1 always-on GPG-signed `SHA256SUMS` manifest
  produced via `tools/sign/cmd/manifest-cli`, and Tier 2 OS-native code
  signing (Apple Developer ID `codesign --options runtime --timestamp
  --deep --strict` + `xcrun notarytool submit --wait` for darwin
  amd64/arm64; Windows Authenticode `signtool sign /tr digicert /td
  sha256 /fd sha256` for windows amd64) gated on
  `github.repository == 'cordum-io/cordum'` and the relevant secrets.
  Forks without OS-native secrets degrade to Tier 1 with a `::warning::`
  banner and an unsigned-but-hashed manifest. The 5-platform × 3-binary
  matrix (linux/amd64, linux/arm64, darwin/amd64, darwin/arm64,
  windows/amd64 × cordum-hook, cordum-agentd, cordum-claude) is
  cross-compiled on `ubuntu-latest` with `CGO_ENABLED=0`.
- PR-level validation (`.github/workflows/binaries-pr-validation.yml`)
  runs `tools/sign` unit tests + `make release-local` + synthetic
  tampered / unsigned scenarios via `tools/scripts/install_test.sh`,
  plus a key-extension grep guard that fails on any private-key block
  outside `tools/test-keys/TEST-ONLY-*`. The PEM pattern is constructed
  at runtime so the workflow file does not self-match.
- Pre-activation gate in `tools/scripts/install.{sh,ps1}` curls or
  reads the release-dir, imports the trusted pubkey into an ephemeral
  GNUPGHOME, refuses on `unsigned manifest` / `gpg signature invalid` /
  `hash mismatch <name>` / `release pubkey fingerprint <got> does not
  match pinned <want>` / `manifest path traversal` / `post-activation
  hash mismatch` / `codesign verify failed`. Atomic same-fs `mv` with
  cross-fs `cp+rename` fallback, SHA-256 recomputed AFTER move
  (defence-in-depth against sig-then-swap race), `chmod +x`. Dev mode
  via `--dev-allow-unsigned` (`-DevAllowUnsigned` on PowerShell)
  accepts only `tools/test-keys/TEST-ONLY-*` material whose UID carries
  the literal `TEST-ONLY` marker and whose fingerprint is not equal to
  the production pin. Audit-event JSON line per outcome emitted to
  stderr: `{event, hash, path, sig_scheme, fingerprint, reason,
  exit_code}` — no secrets, no full paths.
- `make release-local` (alias `tools/scripts/release-local.sh`) produces
  a host-local dev release in `bin/release-local/` signed by the
  committed TEST-ONLY key under `tools/test-keys/TEST-ONLY-release.*`.
  The TEST-ONLY keypair is regenerable via `tools/test-keys/gen.sh
  [--deterministic]`. Existing hook/agentd fail-closed runtime path
  unchanged — EDGE-151 is release-time integrity only and does not
  modify any file under `cmd/cordum-hook/` or `cmd/cordum-agentd/`
  (task rail #1).
- Threat model + operator runbook: `docs/security/binary-signing.md`
  enumerates what the gate prevents (transit tampering, non-root local
  substitution, accidental corruption) and what it does NOT prevent
  (full-root coordinated swap, GitHub Actions secret compromise,
  Developer ID / Authenticode `.pfx` leak, downgrade attack — OUT OF
  SCOPE per sibling `EDGE-151-DOWNGRADE`, build-environment supply
  chain). Documents pubkey pinning via `-ldflags`, the dual-sign
  rotation procedure, and the BINARY-VERIFY-FAIL triage table.
- Production pubkey provisioning is deferred until Yaron lands the GPG
  release secret triple (`GPG_RELEASE_KEY_PRIVATE`,
  `GPG_RELEASE_KEY_PASSPHRASE`, `RELEASE_FINGERPRINT`); until then the
  install path operates in dev mode only. Dashboard surfacing of
  binary-verify outcomes is deferred to sibling `EDGE-151-DASHBOARD`;
  this work touches no `cordum/dashboard/` files.

#### EDGE-150 — Enterprise managed-settings deployment automation (2026-05-15, task-ebed169a)

- New `cordumctl edge managed-settings <export|verify|rollback-template>`
  subcommand renders `managed-settings.json` + `managed-mcp.json` payloads
  for managed Claude Code workstations, validates a deployed file against
  the 14 enterprise invariants, and re-renders the template atomically for
  synthetic-test rollback. The CLI is operator/MDM-script invoked;
  Cordum never calls Jamf, Intune, or any other MDM API directly.
  (`cmd/cordumctl/edge_managed_settings.go`,
  `cmd/cordumctl/edge_managed_settings_test.go`).
- `core/edge/claude/managed_settings_verify.go` exposes
  `VerifyManagedSettings`/`VerifyManagedSettingsFromPath`, a pure-function
  drift detector that enforces every invariant baked into the template
  generator (`allowManagedHooksOnly`, `disableBypassPermissionsMode`,
  the six required hook families, the three managed-mode env vars,
  `CORDUM_AGENTD_URL` shape, and a serialised-form scan that rejects
  nonce/API-key markers). Bounded by an `io.LimitReader` cap to prevent
  OOM on hostile input.
- `cordumctl edge doctor` adds a `managed_settings_compliance` check
  driven by `--managed-settings-path` /
  `CORDUM_EDGE_MANAGED_SETTINGS_PATH`. Empty path → `skip` so
  non-enterprise hosts do not see a spurious failure; missing file,
  parse error, or any drift → `fail` with a redacted detail line.
- New end-to-end deployment runbook
  `docs/edge/managed-settings-deploy.md` covering the macOS/Jamf
  worked example, Windows/Intune (Settings Catalog + OMA-URI + file),
  Linux/WSL Ansible, post-deploy verification, drift-detection
  cadences, MDM-orchestrated rollback (with the explicit "synthetic
  test fixture only" disclaimer for the CLI rollback path), upgrade
  flow, and operator troubleshooting. Cross-linked from
  `docs/edge/README.md`, `docs/edge/managed-settings-template.md`,
  `docs/edge/cordumctl-edge-doctor.md`, and `docs/edge/cli.md`.

### Fixed

#### core/controlplane — Fail-closed output policy + scheduler retry caps on Redis read errors (2026-05-20, task-8b4077ba)

- Output policy now fails closed when a result-pointer Redis `Get` returns a non-`redis.Nil` error: it emits a WARN with the pointer key and quarantines the output with a `pointer_unreadable` finding instead of scanning empty bytes and allowing by default.
- Scheduler dispatch now preserves retry caps when `JobStore.GetAttempts` is unreadable: max-scheduling and policy `max_retries` gates log WARN context and pessimistically treat the unknown attempt count as the cap, preventing poison-pill redis-timeout retry loops.
#### Audit Log dashboard surfaces the full SIEM feed (2026-05-15, task-00b82b90)

- The Audit Log page was sourcing only `/policy/audit` (policy-bundle subset:
  rule edits, bundle deployments, signature events) and silently omitting
  every other SIEM-chained event family: MCP tool invocations and approvals,
  Edge action attempts and approvals, worker handshakes and trust changes,
  output policy decisions, delegation lineage, auth events. Operators using
  the dashboard could not see the actions they most needed to audit.
- New `GET /api/v1/audit/events` (`handlers_audit_events.go::handleListAuditEvents`,
  route registered at `gateway.go` § 2.7.2) walks the per-tenant Redis Stream
  populated from NATS `sys.audit.export` via `audit.Chainer`. Cursor
  pagination (opaque Redis Stream IDs), default page 100, hard cap
  `MaxAuditEventsLimit = 200`. Filters: `event_type`, `severity`, `from`/`to`
  (RFC3339), `search` (lowercase substring across action / event_type /
  agent_id / job_id / identity / reason). `auth.PermAuditRead` permission gate.
  Strict tenant scoping via `resolveTenant` + `requireTenantAccess`. 503
  `audit_chainer_not_installed` when the chainer is absent. Defense-in-depth
  `redactExtraSecrets` strips keys matching `(?i)secret|token|password|api[_-]?key|private[_-]?key`
  before serialization. Every successful read emits an `audit.read.events`
  meta-event to the same tenant's stream, closing the audit-of-audit loop.
- OpenAPI spec extended with `getAuditEvents` operation + `AuditEvent` /
  `AuditEventsEnvelope` schemas (`docs/api/openapi/cordum-api.yaml`); orval
  regenerated `useGetAuditEvents` (`dashboard/src/api/generated/audit-export/`).
- Dashboard rewired: `AuditLogPage.tsx` now calls `useGetAuditEvents`,
  with a new `mapEvent` translating the SIEM shape (`identity || agent_id`
  → actor, event_type prefix → resource family, `extra.resource_id` chain
  → resourceId, `reason` → detail, `seq` direct from the chained event) to
  the existing on-screen `AuditEvent` row shape. Event-type filter dropdown
  expanded to include Safety / Policy / MCP / Edge / Worker / Topic / Auth /
  Delegation / License / Action-gates families.
- `useAuditEvents` hook in `src/hooks/useAuditEvents.ts` translates 503 →
  human-readable banner ("Audit chain not installed — contact your
  operator"). The pre-existing `useAudit` hook remains in use for the
  policy-bundle drilldown, correlation, and export paths.
- New reference doc: `docs/audit/list-api.md` (contract, tenant scoping,
  cursor stability under concurrent appends, 503 condition, redaction
  defense-in-depth, distinction from `/audit/verify` and `/policy/audit`).
- Tests: 10 backend subtests in `handlers_audit_events_test.go` covering
  permission gating, tenant scoping, cursor pagination stability,
  event_type/time-range filters, 503 condition, secret redaction with a
  full-body regex assertion, bounded limit clamp, empty-stream
  empty-response, and meta-audit emission. Plus
  `TestHandleAuditEvents_HeavyFilterPagesForward` regression for the
  heavy-filter cursor-forward gap (adversarial-review finding).
  Dashboard suite extended with `useAuditEvents.test.ts` (9 cases now
  including two infinite-pagination regressions), `transform.test.ts`
  `mapAuditEvent` describe block (5 cases), and
  `AuditLogPage.siem.test.tsx` (render-level SIEM coverage with
  NuqsTestingAdapter + MSW).
- Reopen #1 fix (QA finding): Audit Log page now consumes
  `useInfiniteAuditEvents` (new TanStack `useInfiniteQuery` variant in
  `src/hooks/useAuditEvents.ts`) so tenants with >200 SIEM events can
  reach older records via the server's `next_cursor`. A "Load more"
  button below the table fetches the next page; the running-count line
  shows "Showing N events · more available" when the cursor is
  non-empty. The page bundles all loaded pages into a single
  client-side flat list for filter + render. Trailing-whitespace lint
  on `docs/audit.md` (CRLF line endings from a pre-existing block plus
  the new cross-link) resolved by normalising the file to LF.

### Added

#### EDGE-103 — MCP approval hold and resume (2026-05-15, task-968d6646)

- `core/mcp/approval_hold.go` (NEW) — `ProcessApprovalClaim` helper that inspects `tools/call` arguments for a server-reserved `_approval_ref` field, atomically consumes the stored approval via `edge.RedisStore.ClaimApproval`, and returns a typed `ApprovalClaimOutcome` carrying `*edge.ApprovalConflictError` on a fail-closed lifecycle conflict. The `_approval_ref` field is stripped BEFORE the upstream tool handler ever sees the payload; the input hash is bound to the stripped form so a caller-side mutation between hold and resume produces an `args_mismatch` denial.
- `core/mcp/server.go` — new JSON-RPC code `-32096` (`approval_lifecycle_error`) distinct from `-32099` (initial `approval_required`). `handleToolsCall` now calls `ProcessApprovalClaim` BEFORE invokeTool when `WithApprovalHold(deps)` is wired. On any `*edge.ApprovalConflictError` the server returns `-32096` with `error.data {kind, approval_ref, reason}`. The snake_case `kind` enum (`not_found / rejected / expired / consumed / args_mismatch / policy_mismatch / tuple_mismatch / self_approval / cross_tenant`) matches the Go `edge.ApprovalConflictKind` so the wire format and the typed error never drift.
- `core/edge/approval_store.go` — new `ApprovalConflictKind` enum + `ApprovalConflictError{Kind, Reason}` wrapping `ErrApprovalConflict` (existing `errors.Is(err, ErrApprovalConflict)` callers keep working). New `ApprovalClaimRequest.CallerAgentID` field for store-level self-approval defense in depth (refused when matching `approval.Requester` OR `approval.ResolverID`).
- `core/edge/store_redis.go` — new `RedisStore.approvalMaxTTL` field + `WithApprovalMaxTTL(d time.Duration) StoreOption`. EnqueueApproval clips a caller-supplied `ExpiresAt` longer than `(createdAt + max)` to that ceiling so a malicious or buggy caller cannot park an approval indefinitely. Non-positive value disables clipping (legacy behaviour preserved).
- `core/edge/approval_store_redis.go` — replaced `approvalClaimMatches` with `classifyApprovalClaimMismatch` returning typed `ApprovalConflictKind`. Self-approval check evaluated FIRST (attacker-surface priority) so a self-approval attempt cannot be masked by simultaneously mutating a benign field. `ClaimApproval` uses `newApprovalConflict(Kind, reason)` so the JSON-RPC layer can dispatch on `errors.As(*ApprovalConflictError)`.
- New documentation: `docs/edge/mcp-approval-hold.md` (protocol overview, JSON-RPC error catalogue + `kind` enum, args canonicalization, policy-snapshot binding, TTL bounds, consume-once, self-approval defense-in-depth at 3 layers, cross-tenant rationale, audit-event schemas).

#### EDGE-102 — MCP tool-call policy gate (2026-05-15, task-032e01fa)

- MCP `tools/call` requests now route through the Edge action-policy pipeline before upstream forwarding. New entry point `core/mcp.InvokeToolWithPolicy` wires `EvaluateToolCall` → `actiongates.Pipeline` (tenant → file → url → mcp → mutation → provenance) → upstream tool handler, with retry dedupe keyed on `<server>|<tool>|<event_id>`. The MCP server activates the policy path via `MCPServer.WithPolicyGate(server, deps)`; un-wired servers fall through to legacy direct dispatch for dev/test.
- New events on `edge.LayerMCP`: `mcp.tool.pre`, `mcp.tool.post`, `mcp.tool.failed`. Each carries `session_id` / `execution_id` / `tenant_id` / `principal_id` from `CallMetadata`, the redacted argument set, and an `artifact_pointer` when the redacted payload exceeds 64 KiB OR contains a high-severity credential family.
- `core/mcp/argument_redactor.go`: redaction regex set extended with `sk-` (Anthropic-style API keys) and `gh[opusr]_` (GitHub PAT/oauth/user/server/refresh tokens). Existing AKIA / sk_live_ / JWT / PEM coverage preserved. Field-name list (password / api_key / token / secret / private_key / authorization / etc.) unchanged.
- New defense-in-depth completeness check `verifyRedactionCompleteness`: after the configured redactor runs, the output is re-scanned for the high-severity sentinel set; if any pattern survives (rule misconfig, partial match, hostile stub), `EvaluateToolCall` returns `redaction_failed` and emits no event. Contract: no raw credential ever lands in a Redis-persisted audit row even when the upstream rule set is incomplete.
- New `core/mcp.CanonicalActionHash(tenant, server, tool, target_path) string` — exported SHA-256 over the normalized tuple that identifies an MCP tool call for approval-lifecycle binding. `BuildActionDescriptorFromToolCall` now extracts the first matching `path` / `file_path` / `target_path` / `filepath` arg and normalizes backslash → forward slash before setting `descriptor.TargetPath`, so Windows and POSIX callers operating on the same logical file converge on a single approval key.
- `core/mcp.MaxToolCallArgsBytes = 1 MiB` hard cap on serialized args; enforced on `json.Marshal` byte length (multibyte UTF-8 cannot smuggle past via lower rune count). Inline event budget is `edge.MaxInputRedactedBytes` = 64 KiB; oversized redacted payloads are written to `edge.ArtifactStore` with a 4 KiB inline summary plus pointer; small payloads with a high-severity finding also get an artifact pointer so forensics retain the full redacted context.
- `REQUIRE_HUMAN` decisions route through the existing `gatewayApprovalGate` with precedence: MCP invariants (always wins) > preapproval lookup > `MCPApprovalStore.ClaimPreApproved` > `EnqueueMCPApproval`. The bridge's pre event carries `decision = require_approval` so the audit trail records the gating point even when resolution is async.
- New documentation: `docs/edge/mcp-tool-policy.md` (gate inputs, verb classification, request flow, decision semantics, redaction field list, artifact-pointer thresholds, tenant isolation contract).

#### Dashboard Phase 5e — per-route error boundaries with route-scoped fallback (2026-05-09, task-adc04293)

- `dashboard/src/components/RouteErrorFallback.tsx`: route-scoped error UI composed from existing `ErrorBanner` primitive plus a Bug-icon mailto "Report bug" link. The mailto body URL-encodes the route name, error message, full stack, and user-agent so the bug report is actionable on first read.
- `dashboard/src/components/RouteBoundary.tsx`: thin wrapper that pairs `ErrorBoundary` with `RouteErrorFallback`, using `useLocation().pathname` as the boundary's `resetKey` so the user navigating away from a broken route auto-clears the boundary state.
- `dashboard/src/components/ErrorBoundary.tsx`: extended with an optional `fallback?: (props: { error, reset }) => ReactNode` render prop. When supplied, the boundary defers to the consumer's UI instead of rendering its built-in "Something went wrong" full-page card. Public type `ErrorBoundaryFallbackProps` is exported for downstream typings.
- `dashboard/src/App.tsx`: every leaf-page route is now wrapped in `<RouteBoundary name="…">`, surfacing a route-specific error UI instead of the generic fallback. Pure-redirect routes (`<Navigate>`-returning components) are not wrapped — they don't render UI. The outermost `ErrorBoundaryWrapper` is retained as the last-resort safety net for AppShell-/Suspense-level render failures that bypass any specific Route.
- Tests: 12 new tests added (5 covering the ErrorBoundary primitive's fallback + reset behavior; 3 integration tests exercising RouteBoundary for throw/navigate-clears/Retry semantics; 4 covering RouteErrorFallback's title + Retry + mailto + generic-message fallback). One pre-existing `App.copilot-session-route.test.tsx` registration-guard regex was loosened from `/element=\{<CopilotSessionPage\b/` to `/<CopilotSessionPage\b/` so the per-route boundary wrap doesn't break a future-friendly drift check.
- DoD #1 (designed empty states across 9 list pages) was fully met by existing code per the inventory in step-1: AgentsPage / JobsPage / ApprovalsPage / AuditLogPage / EdgeSessionsPage / TopicsPage / SchemasPage / PacksPage / govern/QuarantinePage all already render `<EmptyState icon=… title=… description=… action=…>` from `components/ui/EmptyState`. No page redesign needed; the audit table is captured in the task's complete_step note for step-2.

#### Dashboard 5 — Bundles surface: list + detail-with-tabs (2026-05-09, task-220d263a)

- `dashboard/src/pages/policies/BundlesPage.tsx`: filter bar + DataTable list at `/policies/bundles` with scope/search nuqs URL state, status dot, "+ New bundle" CTA. Row-click navigates to detail page. (Step 3, by worker-6b22 commit `22da3212`.)
- `dashboard/src/pages/policies/BundleDetailPage.tsx`: detail page at `/policies/bundles/:id` with the unified `Tabs` primitive and 4 panels — Rules / Versions / Deployments / Diff. Active tab in URL via nuqs (`?tab=rules|versions|deployments|diff`). Each tab is a separate lazy-loaded chunk. Per-tab status badge + back link in PageHeader. (Step 4, worker-6b22 `f064a55b`.)
- `BundleRulesTab.tsx`: rules-in-bundle list reusing the Rules surface row format; "Add rule…" + "+ New rule in this bundle" affordances. (Step 5, worker-6b22 `f064a55b`.)
- `BundleVersionsTab.tsx`: vertical timeline of versions newest-first with author + commit hash + rule-count delta; per-row "Compare with…" picker that sets `?tab=diff&from=...&to=...`. (Step 6, worker-6b22 `f064a55b`.)
- `BundleDeploymentsTab.tsx`: scope×version matrix consuming Backend 2's `GetActiveDeployment` grouping. Click-to-Promote (empty cells) / click-to-Rollback (active cells) gated by `ConfirmDialog`. New `useDeployBundle` + `useRollbackBundle` mutations call Backend 2's `POST /policy/bundles/:id/deploy` + `/rollback`. a11y: row/columnheader scoping + per-cell aria-labels naming the action verb + scope. (Step 7 by worker-c1cf, commit `fa13f3ad`.)
- `BundleDiffTab.tsx`: read-only Monaco DiffEditor side-by-side comparison of two version snapshots' YAML-serialized rule sets, with a summary row "X added · Y removed · Z modified" computed from id-keyed comparison. nuqs URL state `?from=&to=` for deep-link compatibility with the Versions-tab "Compare with…" picker; pickers when unset. DiffEditor lazy-loaded so monaco-editor only ships when the Diff tab is activated. (Step 8 by worker-c1cf, commit `6e3d5a72`.)
- New `dashboard/src/hooks/useBundle.ts` exporting `useBundle/useBundleVersions/useBundleDeployments`; `dashboard/src/hooks/useBundleVersion.ts` (single-version fetch); `useDeployBundle.ts` + `useRollbackBundle.ts` (mutations with cache-invalidation + toast wiring).
- New MSW defaults in `dashboard/src/test-utils/handlers.ts` for every Backend 2 endpoint the new tabs consume (`/policy/bundles`, `/:id`, `/:id/versions`, `/:id/versions/:version`, `/:id/deployments`, `/:id/deploy`, `/:id/rollback`).
- Page tests covering DoD #5: `BundlesPage.test.tsx` (list + filter URL), `BundleDetailPage.test.tsx` (tab navigation), `BundleDeploymentsTab.test.tsx` (matrix + ConfirmDialog wiring), `BundleDiffTab.test.tsx` (Monaco props + summary). DASHBOARD VERIFICATION RAIL: tsc 0 / vitest 238 files / 2052 tests / build 0.
- Note: deployment-timeline Gantt visualization is task Dashboard 6 (`task-7b2862f8`); the matrix is the v1 view.

#### Dashboard verification rail finalization (2026-05-09, task-347388c0 reopen #1)

- Updated `dashboard/docs/process/rail-vitest-green-verification.md` with the approved-rail excerpts post Yaron 2026-05-09 sign-off. Three rails now live in `project.globalRails.customRules` (verbatim text in the doc): DASHBOARD VERIFICATION RAIL (prop-8cc95268), DASHBOARD QA REJECTION FORMAT (prop-5a162a16), and PRE-SUBMIT DOD CHECKLIST (Yaron-2026-05-09). PENDING block annotated with the resolution; original placeholder retained as audit trail. Field-correction note added: rails live in `project.globalRails.customRules`, NOT `allRails.global` (the latter is empty in fetched contexts; the prior reopen mistakenly cited that field).
- Closes the task-347388c0 reopen #1 from QA: DoD #1 (rail exists) + #3 (visible to architects via moe.get_context) verified directly by architect-697e (chat msg-223382a3).

#### Dashboard 1 — Policy Studio foundation routes + type adapters (2026-05-09, task-5d354964)

- Three new lazy-loaded routes wire up the Policy Studio v3 IA per epic-d9a6c0a1 spec: `/policies` (PoliciesPage — Rules surface), `/policies/bundles` (BundlesPage), `/policies/decisions` (DecisionsPage). Each shell renders only `PageHeader` + `EmptyState` from existing primitives — Dashboards 2/5/8 fill the bodies.
- `/govern/overview` becomes a redirect handler (`GovernOverviewRedirect` inline in App.tsx). Reads `?tab=` + `?mode=` and navigates to the new IA: input/output/velocity → `/policies?type=…`; bundles → `/policies/bundles`; scope → `/policies/bundles?view=scope`; evaluation → `/policies/decisions` (preserves `mode`); unknown/missing → `/policies` (Rules default). The existing `/govern/<tab>` PolicyTabRedirect chains through here, so all legacy bookmarks stay valid.
- New `src/lib/policy-studio/` package adds 4 type adapters used across the unified shapes: `ruleTypeLabel` + `ruleTypeIcon` (lucide), `decisionTypeLabel`, `decisionTone` (5-tone palette), `edgeModeLabel`. Co-located test exhaustively iterates every `Object.values(Enum)` variant so missing enum values fail at test time.
- Stale `GovernPolicyOverviewPage` lazy import dropped (TS6133); component file retained on disk for Dashboard 11 cut-over deletion.
- No new shared primitives. No new colors. Routing remains on `react-router-dom` per v2.5 rail.

#### Phase 5d — bundle-size visualizer + soft CI gate (2026-05-09, task-50bbfd7d)

- Installed `rollup-plugin-visualizer@7.0.1` and wired it into `dashboard/vite.config.ts` so every `pnpm run build` emits `dist/stats.html` (treemap, raw + gzip + brotli). `emitFile: true` keeps the file inside `dist/`.
- New `dashboard/scripts/parse-bundle-stats.mjs` reads `dist/assets/*.js` and prints a per-chunk markdown table (raw + gzip + brotli) with totals and the initial-chunk highlight. Soft thresholds (warn-only; always exits 0): initial ≤ 400 KB raw / 120 KB gzip, total ≤ 3100 KB raw / 950 KB gzip — sized ~25-30% above the 2026-05-09 baseline (initial 305 KB / 92 KB gzip; total 2533 KB / 759 KB gzip captured in `dashboard/docs/code-hygiene-sweep.md`).
- `.github/workflows/ci.yml` `dashboard-test` job now: (a) declares `pull-requests: write` permission, (b) runs `pnpm run build` after vitest, (c) computes the bundle-size markdown via the parser, (d) uploads `dist/stats.html` + the markdown as the `dashboard-bundle-stats` artifact (14-day retention), (e) on `pull_request` events posts the markdown via `peter-evans/create-or-update-comment@v4` with `body-includes: "<!-- bundle-size-report -->"` so subsequent pushes update the same comment instead of appending. Main pushes still build + parse but skip the comment step.
- `dashboard/CLAUDE.md` "Bundle size (Phase 5d)" section documents the threshold values, how to read `dist/stats.html` locally, and where to find the baseline.

#### Backend 1.5 — policy-studio yaml additions on dashboard branch + regenerated dashboard TS (2026-05-09, task-e38d99a5)

- `docs/api/openapi/cordum-api.yaml`: surgically extracted Backend 1's 14 unified Rule/Decision/Bundle schemas (lines 10989–11256 of `origin/policy-studio-backend`) and appended them to dashboard branch's yaml so the orval pipeline can regenerate dashboard TS for downstream Dashboard 1+ tasks. Bumped `info.version` `2026-05-09.2` → `2026-05-09.3` (next-after worker-dac4's /policy/audit enrichment .2). worker-dac4's existing /policy/audit edits at lines 1, 3266, 9876, 9883 untouched (disjoint regions).
- `dashboard/src/api/generated/`: regenerated via `pnpm run generate-api`. 17 new TS files surface the unified shapes — `model/{rule,ruleType,ruleStatus,ruleScope,ruleScopeKind,decision,decisionType,decisionSource,bundle,bundleVersion,bundleMetadata,edgeMode,auditMetadata,traceStep}.ts` plus 3 sub-schemas (`ruleMatch`, `ruleDecide`, `traceStepConstraints`). 502 existing files received only the `OpenAPI spec version` comment bump (no semantic changes).
- Bridges Backend 1 (`origin/policy-studio-backend` PR) → Dashboard 1+ track. Per Yaron 2026-05-09 directive (commit/push, no merge until full epic done), the PR opens against `dashboard` and stays in REVIEW; the regenerated types live as commits on dashboard branch and are consumable immediately by parallel Dashboard tasks.

#### Phase 5c command palette recent jobs/agents (2026-05-09, task-095927f8)

- `dashboard/src/components/CommandPalette.tsx` now appends two dynamic groups to the `cmd+k` palette: **Recent Jobs** (top 50, label `${topic} · ${id-prefix}`, deep-link `/jobs/:id`, keywords include id/topic/status/capabilities) and **Recent Agents** (top 50, label `name||id`, deep-link `/agents/:id`, keywords include id/name/pool/status/capabilities). Data sourced from existing `useJobs({ limit: 50 })` and `useWorkers()` React Query hooks; cache-aware so palette open shows last-known recent without an extra fetch.
- Existing static commands (Navigate / Govern / Settings) render unchanged; new sections render below them.
- Fuzzy keyword match is now case-insensitive (`k.toLowerCase().includes(q)`) so mixed-case dynamic keywords (job ids, names) match consistently with the lowercase static keywords.
- `?` keybind to open `KeyboardShortcutsHelp` modal already wired via `dashboard/src/hooks/useKeyboardShortcuts.ts:102-108` with `isEditableTarget` guard at L77-83 (skips when target is INPUT/TEXTAREA/SELECT/contentEditable). Confirmed during inventory; no code change needed for that DoD item.
- New tests: 3 render-based cases in `CommandPalette.recent.test.tsx` covering the two dynamic groups + the empty-state path.

#### Phase 4 drift sweep follow-up #2 closure (2026-05-09, task-82593815)

- `dashboard/src/pages/DesignSystemConvergence.test.ts` extended with a comprehensive sweep test using `import.meta.glob('./**/*.tsx', { query: '?raw', import: 'default', eager: true })` (test files excluded at the glob level). Asserts `RAW_CONTROL_RE` (/<(input|select|textarea)\b/) does not match across `src/pages/**/*.tsx` outside the documented carve-out set. Forward-compatible — catches new pages that introduce raw native form controls without manual list maintenance.
- Companion regression detector: `carve-out pages still hold raw controls` test asserts `LoginPage` + `RunDetailPage` continue to contain raw controls; if a future migration accidentally rewrites them, this test fails forcing a coordinated docs + carve-out-set update rather than silent drift.
- Carve-outs documented inline (linking to `mem-df8a90aa` and `dashboard/docs/design-system-audit.md`): `LoginPage` (native HTML form for browser autofill / password manager interop on auth surface) + `RunDetailPage` (workflow-run console exempted, DoD-3 register).
- DoD #1 (23 pages migrated) confirmed by re-grep at HEAD: zero pages outside the carve-outs contain raw controls — the migration completed via parallel-worker activity (commits prior to claim). No code changes required for batch migration steps.

#### Phase 5a a11y test gate (2026-05-09, task-bf55ddbd; reopen #1 fix)

- `renderWithProviders` (`dashboard/src/test-utils/render.tsx`) accepts an opt-in `runAxe: true` option that returns a `Promise<RenderWithProvidersResult>` and asserts **zero WCAG 2 A/AA violations of any impact** on the rendered container. Strict gate per DoD: only `color-contrast` is disabled (jsdom can't composite backdrop-filter; Lighthouse CI / Phase 5b owns color-contrast). Existing callers without `runAxe` stay synchronous and unchanged. Optional `axeMode: "light" | "dark"` selects the theme axe runs against.
- New `dashboard/src/pages/NotFoundPage.test.tsx` page test opts in via `runAxe: true` to demonstrate the strict gate at the page level — NotFoundPage renders fully synchronously (no async data) so the post-render axe pass exercises the actual customer DOM, not a loading skeleton.
- `dashboard/src/components/UserMenu.test.tsx` first test also opted in (additional component-level coverage; UserMenu's idle render is axe-clean).
- New `dashboard/eslint.a11y.config.mjs` — narrow flat config that escalates the gate-relevant jsx-a11y rules (alt-text, ARIA correctness, heading-has-content, anchor-has-content, iframe-has-title) to `error`. `pnpm run lint:a11y` rewritten to point at this config; cross-platform safe (replaces the broken JSON-arg form that failed under PowerShell shell-quoting).
- `dashboard/src/components/ui/Card.tsx` `CardTitle` refactored to render `<h3>{children}</h3>` (was self-closing with spread props) so `jsx-a11y/heading-has-content` can statically verify content. No behavior change.

#### Workflow governance overlay fields (2026-05-08, task-913b6c6c)

- `WorkflowStep.policy_gate?: "allow" | "deny" | "require_approval"` — optional design-time policy hint surfaced on the WorkflowStudio governance overlay before any run. Validated at workflow-save time; unset means "no hint" (overlay defers to runtime safety decision).
- `WorkflowRunStep.audit_hash?: string` — optional 64-char hex audit-chain event hash for the step's job. Populated by run-record builders that join `StepRun.JobID → SIEMEvent.JobID → SIEMEvent.EventHash`. Populate-strategy left to producers; unset for skipped/upstream-failed steps.
- OpenAPI: `info.version` bumped `2026-04-21.2` → `2026-05-08.2` (reopen #1: `2026-05-08.1` shipped only `WorkflowStep.policy_gate`; `2026-05-08.2` adds `RunStepStatus.audit_hash` so the dashboard governance overlay's audit-hash chip data path is fully contracted). `WorkflowStep.policy_gate` enum + description added under `components/schemas/WorkflowStep`. `RunStepStatus.audit_hash` (nullable string, audit-chain event hash) added under `components/schemas/RunStepStatus`.

#### Runtime WorkflowRunStep.AuditHash population (2026-05-08, task-a45b8eb1)

- New `audit.StepHashSink` interface + `audit.WithStepHashSink` ConsumerOption: optional dependency the audit consumer uses to back-fill `StepRun.AuditHash` after a successful `chainer.Append`. Architectural choice per Option A scope-split (eventual-consistency write-back from the audit-consumer goroutine; the workflow engine cannot synchronously compute the chain hash because `PrevHash` depends on the chain head held by the chainer).
- Post-Append hook in `core/audit/consumer.go handle()`: when chain Append succeeds AND a sink is wired AND the SIEMEvent has both `EventHash` and `JobID`, the consumer calls `sink.UpdateAuditHash(ctx, jobID, eventHash)`. Sink errors are non-fatal (logged + swallowed) — the audit chain entry is durable; the workflow store can be back-filled offline if the sink misses transiently.
- `workflow.RedisStore` now implements the sink: run writes maintain a `StepRun.JobID → run/step` Redis lookup, `UpdateAuditHash` idempotently persists the first audit-chain hash on matching top-level and nested step records, and pending hashes are applied on the next run write if the audit event arrives before the step's JobID index.
- Gateway audit pipeline wiring passes the workflow store into both NATS consumer mode (`audit.WithStepHashSink`) and direct/chain-only senders, so new workflow runs populate the dashboard governance overlay's audit-hash chip as soon as their SIEMEvent is appended to the chain. Skipped/upstream-failed/no-entry steps remain unset.

### Fixed

#### core/controlplane — Fail-closed output policy + scheduler retry caps on Redis read errors (2026-05-20, task-8b4077ba)

- Output policy now fails closed when a result-pointer Redis `Get` returns a non-`redis.Nil` error: it emits a WARN with the pointer key and quarantines the output with a `pointer_unreadable` finding instead of scanning empty bytes and allowing by default.
- Scheduler dispatch now preserves retry caps when `JobStore.GetAttempts` is unreadable: max-scheduling and policy `max_retries` gates log WARN context and pessimistically treat the unknown attempt count as the cap, preventing poison-pill redis-timeout retry loops.
#### UpdateRun lost-update race for concurrent AuditHash writes (2026-05-09, task-a45b8eb1 reopen #2)

- `core/workflow/store_redis.go`: replaced the legacy two-phase Lua-then-Go-merge `UpdateRun` body with an atomic Lua script that performs GET-merge-SET as a single Redis command. The script walks the persisted run's StepRuns (recursively, including `children`) and forwards any populated `audit_hash` into the new payload's StepRuns whose `audit_hash` is empty for the same `job_id`, then SETs the merged payload. This closes the lost-update race the previous reopen left open: a stale UpdateRun whose caller marshaled before a concurrent `UpdateAuditHash` succeeded would otherwise have erased the just-written hash on its SET. With merge baked into the Lua, the GET inside the script always sees the current persisted state, so the race window collapses to zero. Index updates remain in a separate idempotent pipeline (cluster-safe, eventual-consistency tolerant). Removed the now-redundant Go-side `mergePersistedAuditHashes` helper and its tree-walk subroutines; pending-hash recovery (via `wf:run:pending_audit_hash:<jobID>` keys) still runs Go-side for the case where the audit event lands before the run/step is persisted at all.
- `core/workflow/store_redis_test.go`: added two regressions. `TestRedisStoreUpdateRunPreservesAuditHashAcrossInFlightRace` reproduces the exact race state — the audit consumer wrote the hash atomically while the caller's UpdateRun payload was built without it — and asserts that the SET preserves the hash and lands the caller's status mutation. `TestRedisStoreUpdateRunPreservesAuditHashUnderConcurrentInFlightAuditWrite` exercises 200 iterations of concurrent `UpdateRun + UpdateAuditHash` goroutines on the same run/job and asserts the hash survives in every iteration regardless of goroutine ordering. Both tests fail deterministically on a Lua-merge-disabled control implementation, proving they catch the lost-update path.

#### Backend 6 — pack `metadata.aliases` + safety-policy `constraints` extensions (2026-05-10, task-e4e9489c)

- **Pack manifest**: `metadata.aliases: []string` is now optional and additive. When set, topic / pools-patch / timeouts-patch namespace checks accept `job.<id>.*` AND `job.<alias>.*` for each declared alias. Regex `^[a-z][a-z0-9_-]{1,30}$`, max 8 entries, duplicates rejected. Unblocks the CordClaw pack owning `job.openclaw.*` topics under `metadata.id: cordclaw` (task-1e446868). Existing packs without aliases keep validating under the strict prefix rule. See `docs/operations/pack-aliases.md`.
- **Safety-policy `constraints`** schema (`core/infra/config/schema/safety_policy.schema.json`) now permits three additional fields under `rule.constraints`:
  - `max_output_bytes` (integer, 0–16 777 216 / 16 MiB upper bound enforced to prevent OOM via misconfigured large outputs).
  - `allowed_destinations` ([]string — write-target allowlist).
  - `redact_patterns` ([]string — regex patterns redacted before downstream emission).
  Schema retains `additionalProperties: false`; typos still fail. Existing policy fragments without these fields validate unchanged. See `docs/operations/safetykernel-constraints.md`.
- Both changes are additive only — no schema-version bump on either surface. CLI + gateway validators (`cmd/cordumctl/pack.go`, `core/controlplane/gateway/packs/validate.go`) are mirror-updated; pools-patch and timeouts-patch validators thread aliases through. Sibling invariants (pack-id regex, schema-id prefix, workflow-id prefix, pool-name prefix) are unchanged — only the topic namespace check honors aliases. Tests cover alias regex, count cap, duplicates, back-compat, and the new constraint bounds.

#### Cordum Edge P0 (2026-04-30)

EDGE epic shipped 32 P0 tasks for the Compliance Firewall surface — local
hook + agentd + Gateway Edge APIs + Safety Kernel evaluate + approvals +
artifact pointers + dashboard Edge Sessions. P0 final acceptance signed off
under EDGE-032 on 2026-04-30; product, API, CLI, and demo docs are at
[docs/edge/README.md](docs/edge/README.md) with the new-engineer
30-minute walkthrough at [docs/quickstart-edge.md](docs/quickstart-edge.md).

- EDGE-001: P0 architecture decisions and acceptance gate lock
- EDGE-002: Edge data model contracts and JSON schemas
- EDGE-003: Redis Edge store for sessions, executions, events, and indexes
- EDGE-004: Edge redaction and stable input hashing helpers
- EDGE-005: Gateway Edge session and execution APIs
- EDGE-006: Gateway Edge event write, batch, and read APIs
- EDGE-007: edge.event WebSocket stream envelope
- EDGE-008: Deterministic edge action classifier and policy input mapper
- EDGE-008.5: Post-review hardening from PR #243 senior review
- EDGE-008.6: Classifier shell allowlist inversion and adversarial safety tests
- EDGE-008.7: Edge API error shape, event idempotency, and OpenAPI contract
- EDGE-008.7.1: atomic event append + idempotency completion
- EDGE-008.7.2: action_hash determinism — sort RiskTags + add InputHash to approval CAS match
- EDGE-008.8: ADR-010 agentd transport reconciliation
- EDGE-009: Gateway edge evaluate API with Safety Kernel integration
- EDGE-010: Edge policy templates and simulation fixtures
- EDGE-011: Edge approval lifecycle store and Gateway APIs
- EDGE-012: Approval retry and optional inline wait contract
- EDGE-012.1: bind /api/v1/edge/approvals/{ref}/wait to original requester principal
- EDGE-012.2: bind /api/v1/edge/approvals list results to requester principal
- EDGE-013: Edge artifact pointers and evidence export bundle
- EDGE-014: Edge audit events, metrics, and structured logging
- EDGE-015: cordum-hook binary core contract
- EDGE-015.1: cordum-hook DefaultHookTimeout (10s) exceeds Claude's documented 5s deadline
- EDGE-016: Claude Code hook input/output mapper
- EDGE-017: cordum-agentd session manager, heartbeat, and local socket
- EDGE-017.1: cordum-agentd nonce externalization for trusted launchers
- EDGE-017.2: heartbeat OnStatus persists detached from shutdown — final state can be overwritten
- EDGE-017.3: hook receipt event split from decision event on shutdown — half-written audit record
- EDGE-017.4: agentd loopback nonce written to settings.json plaintext — same-user impersonation
- EDGE-017.4.1: Remove deprecated agentd ?nonce= query-param accept after one release
- EDGE-017.5: agentd state-store Windows ACL hardening
- EDGE-018: agentd evaluate client, caching, approvals, and fail modes
- EDGE-018.1: agentd evaluator request coalescing for concurrent identical hooks
- EDGE-019: cordumctl edge claude launch wrapper
- EDGE-020: Claude settings and enterprise managed-settings generators
- EDGE-021: cordumctl edge doctor and local diagnostics
- EDGE-022: Dashboard Edge API types, hooks, and stream invalidation
- EDGE-023: Dashboard Edge Sessions list page
- EDGE-024: Dashboard Edge Session detail timeline and event inspector
- EDGE-025: Dashboard Edge approvals drawer and artifacts panel
- EDGE-026: Dashboard Agent Executions panels on Job and Workflow Run detail
- EDGE-027: Local fake-hook E2E for P0 acceptance
- EDGE-028: Backend integration tests and regression suite
- EDGE-029: Edge docs — product, API, config, CLI, and demo
- EDGE-030: Demo polish and operator runbook
- EDGE-031: Security review and threat-model closure for P0
- EDGE-032: P0 final acceptance, demo signoff, and release readiness

#### Lighthouse CI gate for /login (epic-252d2c07 Phase 5b)

CI now runs Lighthouse against the unauth `/login` surface on every PR
and posts performance / accessibility / best-practices / SEO scores as a
PR comment.

- **`@lhci/cli` 0.15.1** added to `dashboard/devDependencies`.
- **`dashboard/lighthouserc.json`** — desktop preset, 3 runs averaged,
  `temporary-public-storage` upload target. All assertions `warn`-mode
  (perf ≥ 0.7, a11y ≥ 0.9, best-practices ≥ 0.85, SEO off) — no
  PR-blocking yet.
- **`.github/workflows/ci.yml` new `lhci-login` job** — PR-only,
  `continue-on-error: true`, `pull-requests: write` permission for
  comment posting. Reads `.lighthouseci/manifest.json` to format a
  markdown score table via `actions/github-script@v7`.
- **Local run**: `pnpm run lhci` from `dashboard/` (uses
  `start-server-and-test` to boot `vite preview` and tear it down
  cleanly after `lhci autorun`).

Authenticated-surface lhci (HomePage / JobsPage / AuditLogPage / etc.)
deferred to follow-up task **task-63603c2e** (cookie-bridge + test
credentials required).

#### OpenAPI /policy/audit enrichment (epic-252d2c07 follow-up to task-55f813b3)

Closes the spec drift between the gateway handler and the OpenAPI spec for
`GET /api/v1/policy/audit`:

- 9 query params declared (`limit`, `offset`, `action`, `agent_id`,
  `after`, `before`, `search`, `rule_id`, `type`) matching the
  gateway handler at
  `core/controlplane/gateway/handlers_policy_bundles.go:805`.
- Response shape changed from bare `PolicyAuditEntry[]` to a typed
  `PolicyAuditEnvelope` (`{items, total, has_more, offset}`) matching
  the actual handler payload.
- `PolicyAuditEntry` schema enriched from 7 fields to 25 fields
  (existing 7 stay; 4 of them now `deprecated: true` since the backend
  doesn't populate them; 18 backend-only fields added — `resource_*`,
  `actor_id`, `role`, `auth_source` (new `AuthSource` enum),
  `agent_*`, `bundle_ids` plural, `reason`, `decision`,
  `matched_rule`, `policy_version`, `extra`, `snapshot_before` /
  `snapshot_after`, `created_at`).
- `info.version` bumped to `2026-05-09.2`.

Dashboard: `dashboard/src/pages/AuditLogPage.tsx` swapped from a manual
`get<AuditResponse>('/policy/audit?...')` call to the regenerated
`useGetPolicyAudit` hook. The previous `PolicyAuditEntry &
Record<string, unknown>` bridge intersection (added in task-55f813b3
step-7) is removed; the page now consumes the typed shape directly.

#### Cordum Edge P0 cleanup (2026-05-03)

Post-acceptance cleanup batch on top of P0 ship — Docker stack reproducibility,
PRD/roadmap freshness, docs visibility split (public + private subtrees),
PR #243 reviewer follow-ups, fanout bounds, typed-error refactor, hook output
parser alignment, dashboard inspector visibility, gateway approval auto-consume,
and a Windows-specific settings rendering bug.

- EDGE-029.1: PRD.md and PRD_ROADMAP.md freshness sweep for post-2026-04-30 P0 progress
- EDGE-033: Full Docker stack build + end-to-end validation + user-facing run instructions
- EDGE-034: Fix all PR #243 workflow failures (feature/cordum-edge-p0)
- EDGE-035: Address all open reviewer comments on PR #243
- EDGE-036: Split cordum/docs into public + private subtrees with explicit visibility policy
- EDGE-037: Bound Edge execution fanout and large-session deletion cleanup
- EDGE-038: Replace Edge gateway string-matched validation errors with typed errors
- EDGE-039: cordum-hook output parser alignment + EDGE-033 fake-hook E2E continuation to 5/5 PASS
- EDGE-040: Edge session shows 0 events in dashboard timeline despite running status — investigate hook→agentd→Gateway event write-back gap
- EDGE-041: user_prompt_submit + PreToolUse content invisible in dashboard inspector — align hook mapper output with dashboard `_redacted` suffix convention
- EDGE-042: Gateway evaluate does not match freshly-approved approval to new evaluate request — consume retry returns DENY+approval_ref instead of ALLOW
- EDGE-043: EDGE-042 design gaps — rejected/expired approvals silently re-enqueue, 4-page scan limit, no auto-consume unit test
- EDGE-044: EDGE-041 _redacted suffix rename broke Safety Kernel policy matching — every PreToolUse defaults to DENY post-rename
- EDGE-045: cordumctl edge claude renders hook command path with stripped backslashes on Windows — settings.json gets `.bincordum-hook` instead of `./bin/cordum-hook.exe`
- EDGE-046: redactHookBoundaryString over-redacts any prompt containing the substring "secret" — wipes whole value to literal "<redacted>" instead of preserving content
- EDGE-047: cordumctl edge claude UX — 9-flag invocation defeats "drop in front of Claude Code" product story; ship `cordumctl edge init` scaffold + `./cordum.yaml`/`~/.cordum/config.yaml` config auto-discovery + `cordum-claude` standalone shortcut + `--print-config` diagnostic
- BUG-001: TestCollectCopilotSessionDecisionsPaginatesPastUnrelatedTenantDecisions returns len(decisions)=0 want 1 — pre-existing fail in core/controlplane/gateway from PR #233

#### Docs visibility split (EDGE-036)
- Split `cordum/docs/` into PUBLIC (root) + PRIVATE (`docs/internal/`)
  subtrees per `docs/visibility-policy.md`. 26 internal-only audit /
  threat-model / SEC-issue-draft / cleanup-sweep / decision-log /
  acceptance-evidence files moved under `docs/internal/` via `git mv`
  (history preserved). PUBLIC docs cite only PUBLIC docs; verification
  gates documented in `docs/visibility-policy.md`. Banner at
  `docs/internal/INTERNAL.md`.

#### Cordum Edge P0 documentation and Claude Code launcher
- Added Edge product, API, configuration, CLI, and demo documentation for the P0
  Compliance Firewall surface (`docs/edge.md`, `docs/edge-claude-code.md`,
  `docs/demo-edge-claude.md`, and `docs/edge/`).
- Documented `cordumctl edge claude`, local `cordum-hook`/`cordum-agentd`
  behavior, generated settings, approval retry UX, fail modes, token tradeoffs,
  and the developer-wrapper vs enterprise-managed-settings boundary.

#### Control Plane Boundary Hardening
- **Topic registry** (`GET/POST/DELETE /api/v1/topics`) — canonical source of truth for registered topics with pool, schema, pack, and status metadata
- **Submit-time topic validation** — unknown topics rejected with 400 at both gateway and scheduler boundaries; known topics with zero workers stay valid (degraded, `ErrNoWorkers` retry)
- **Submit-time schema enforcement** — job payloads validated against topic's input schema via JSON Schema draft-07. Modes: `SCHEMA_ENFORCEMENT=enforce|warn|off` (default `warn`)
- **Worker credential store** (`GET/POST/DELETE /api/v1/workers/credentials`) — hashed tokens (argon2id) for worker attestation. Modes: `WORKER_ATTESTATION=enforce|warn|off` (default `off`)
- **Worker readiness handshake** — scheduler filters on `ready == true` when `WORKER_READINESS_REQUIRED=true`. Workers must send handshake with `ready_topics` before receiving jobs. Unknown workers allowed (absence ≠ not ready).
- **Dashboard TopicsPage** — unified view of topics with pool, schema, pack, active workers, and degraded indicators
- **cordumctl topic** subcommands: `list`, `create`, `delete`
- **cordumctl worker credential** subcommands: `create`, `list`, `revoke`
- **SDK client methods** — `ListTopics`, `CreateTopic`, `DeleteTopic`, `ListWorkerCredentials`, `CreateWorkerCredential`, `RevokeWorkerCredential`
- **ADR-009** — Architecture Decision Record for canonical `TopicRegistration`, `WorkerCredential`, `WorkerSnapshot` types
- **Pack manifest schema bindings** — `inputSchema`/`outputSchema` fields on pack topic declarations, validated at install time

#### CAP v2.9.0 Integration
- Upgraded CAP dependency from v2.8.6 to v2.9.0
- `Agent.Start()` now publishes handshake automatically in Go, Python, and Node SDKs — all 36+ workers get handshake at startup with zero code changes
- `Heartbeat.auth_token` (field 18) for worker attestation
- `Handshake.ready_topics` (field 6) for readiness declaration
- `publishHandshake()` added to Python and Node SDKs (previously Go-only)
- Migrated all deprecated `SystemAlert` fields (`Level`, `Component`, `Code`) to structured replacements (`Severity`, `SourceComponent`, `ErrorCodeEnum`)

#### Output Policy System
- Two-phase output safety scanning: fast sync metadata checks on scheduler hot path + deeper async content checks over dereferenced result payloads
- gRPC `OutputPolicyService.CheckOutput` contract in `core/protocol/proto/v1/output_policy.proto`
- Output decisions: `ALLOW`, `QUARANTINE`, `REDACT` with typed findings (`secret_leak`, `pii`, `injection`)
- Scanner framework (`core/controlplane/safetykernel/scanners.go`) with configurable output scanners via `config/output_scanners.yaml`
- `OUTPUT_QUARANTINED` job terminal state in scheduler engine
- Output quarantine UX in dashboard: quarantine badge, remediation drawer, artifact panel
- `output_rules` section in safety policy YAML for topic/capability/content-pattern matching

#### MCP Server
- `cmd/cordum-mcp/` — MCP server binary with stdio and HTTP/SSE transport modes
- MCP gateway bridge (`core/controlplane/gateway/gateway_mcp.go`) for tool execution and resource resolution
- MCP data bridge for context/result blob resolution
- MCP tools reference documentation (`docs/mcp-tools-reference.md`)
- MCP resources reference documentation (`docs/mcp-resources-reference.md`)
- MCP server setup guide (`docs/mcp-server.md`) with Claude integration instructions

#### Workflow Engine — New Step Types
- **Switch step**: conditional branching with match expressions and default fallthrough
- **Parallel step**: concurrent execution with configurable max concurrency and failure strategy
- **Loop step**: iterate over arrays/ranges with break conditions
- **Transform step**: JSONPath/template-based data transformation between steps
- **Storage step**: read/write workflow-scoped key-value storage
- **Sub-workflow step**: invoke nested workflows with input/output mapping

#### Dashboard — Complete Rebuild (215 tasks across 12 epics)
- **Foundation**: AppShell layout, sidebar navigation (9+1 items), route system, theme, Zustand state management
- **Command Center** (`/`): Overview page with system metrics, active jobs, agent status, recent activity
- **Agent Fleet** (`/agents`): Worker pool management, heartbeat monitoring, capacity visualization
- **Jobs** (`/jobs`): Job list with filters/search, job detail page, state machine visualization, job submission drawer, artifact panel, memory panel
- **Workflows** (`/workflows`): Workflow list, DAG builder with visual canvas, node config panel, run visualization with real-time overlay, step detail panel
- **Safety Policies** (`/policies`): Policy Studio with visual rule builder, condition group builder, policy simulator with explain results, policy history timeline, bundle editor
- **Approvals** (`/approvals`): Approval cards inbox with urgency indicators, detail panel, bulk approve/reject actions, badge count in sidebar
- **Audit Trail** (`/audit`): Event stream with real-time updates, advanced filters, timeline visualization, PDF/CSV export, audit reports
- **Dead Letter Queue** (`/dlq`): DLQ message list, detail view, retry/purge actions, badge count in sidebar
- **Packs** (`/packs`): Marketplace catalog browser, pack detail view, install/uninstall from UI
- **Settings** (`/settings`): Sub-route layout (config, health, keys, users, MCP), system health tab, users tab with password management, effective config panel, locks panel, setup checklist
- **Schemas**: Schema list, detail view, JSON schema editor
- Cmd+K command palette for quick navigation
- WebSocket streaming (`/api/v1/stream`) for real-time job/workflow updates
- Cross-tab sync for auth state via `useCrossTabSync` hook
- URL-based filter persistence via `useUrlFilters` hook

#### Dashboard — Feature Gaps
- Job submit drawer with topic/prompt/labels form
- Memory panel for job context inspection
- Output quarantine UX with remediation drawer
- Workflow builder sidebar with node palette
- Parallel node and loop node visual components
- Run visualization with real-time step status overlay
- Settings MCP page for MCP server configuration
- Change password section in settings
- Effective config panel showing merged configuration
- Locks panel for distributed lock inspection
- Setup checklist for initial platform configuration

#### SIEM Audit Export
- Buffered audit event exporter with async batching and retry
- Webhook exporter with HMAC-SHA256 signatures and custom headers
- Syslog exporter with RFC 5424 formatting over TCP/UDP
- Datadog log intake exporter (v2 API) with site mapping
- CloudWatch Logs exporter with AWS Signature V4
- `NewExporterFromEnv()` factory for env-var-based backend selection
- Env vars: `CORDUM_AUDIT_EXPORT_TYPE`, `CORDUM_AUDIT_EXPORT_WEBHOOK_URL`, `CORDUM_AUDIT_EXPORT_SYSLOG_ADDR`, `CORDUM_AUDIT_EXPORT_DD_API_KEY`, `CORDUM_AUDIT_EXPORT_DD_SITE`

#### Auth Endpoints
- User/password authentication system separate from API keys
  - `CORDUM_USER_AUTH_ENABLED` to enable user store (Redis-backed with bcrypt)
  - `CORDUM_ADMIN_USERNAME`, `CORDUM_ADMIN_PASSWORD`, `CORDUM_ADMIN_EMAIL` for bootstrap
  - `POST /api/v1/users` endpoint for user creation (admin only)
  - `POST /api/v1/auth/password` endpoint for password changes
- `POST /api/v1/auth/login` — unified login for API keys and user credentials
- `POST /api/v1/auth/logout` — session termination
- Unified login page in dashboard with single card layout
- Enterprise badge for SSO features
- User auth settings in docker-compose.yml and Helm chart

#### Documentation
- `docs/output-policy.md` — Output safety scanning operator guide
- `docs/workflow-step-types.md` — All 12 step types with YAML examples
- `docs/api-reference.md` — Comprehensive REST endpoint reference (105+ endpoints)
- `docs/safety-kernel.md` — Deep reference for input policy, MCP filters, overlays, cache, signatures
- `docs/scheduler-internals.md` — State machine, output policy integration, reconciler, saga, routing
- `docs/dashboard-guide.md` — All dashboard pages, workflows, keyboard shortcuts
- `docs/configuration-reference.md` — Complete config schema, overlay system, env vars master table
- `docs/mcp-server.md` — MCP server modes and Claude integration
- `docs/mcp-tools-reference.md` — MCP tool catalog with schemas and examples
- `docs/mcp-resources-reference.md` — MCP resource catalog with URI templates
- `docs/websocket-streaming.md` — WebSocket protocol, auth, events, reconnection
- `docs/grpc-services.md` — gRPC service reference
- `docs/sdk-reference.md` — SDK reference for gateway client, worker runtime, testing
- `docs/k8s-deployment.md` — Kubernetes deployment guide
- `docs/troubleshooting.md` — Common issues and debug commands
- `docs/production-gate.md` — Production readiness gate script
- `docs/pack.md` — Expanded with development workflow, testing, marketplace publishing, worker registration
- ADR: Output policy architecture decision (`docs/adr/005-output-policy-architecture.md`)
- Tutorials: `docs/tutorials/langchain-guard.md`

#### Packs & Marketplace
- Pack development workflow documentation (create → develop → test → build → verify → publish)
- Pack policy simulation tests (`cordumctl pack verify`)
- Marketplace catalog browser in dashboard
- Pack install/uninstall from dashboard UI

#### Infrastructure
- `.goreleaser.yml` for release builds
- `tools/scripts/production_gate.sh` — pre-deploy verification script
- OpenAPI/Swagger UI in `docs/api/openapi/`
- `cordum-rest.yaml` OpenAPI spec

### Fixed

#### core/controlplane — Fail-closed output policy + scheduler retry caps on Redis read errors (2026-05-20, task-8b4077ba)

- Output policy now fails closed when a result-pointer Redis `Get` returns a non-`redis.Nil` error: it emits a WARN with the pointer key and quarantines the output with a `pointer_unreadable` finding instead of scanning empty bytes and allowing by default.
- Scheduler dispatch now preserves retry caps when `JobStore.GetAttempts` is unreadable: max-scheduling and policy `max_retries` gates log WARN context and pessimistically treat the unknown attempt count as the cap, preventing poison-pill redis-timeout retry loops.
- **edge (EDGE-041)** — cordum-hook mapper now renames every Claude `tool_input` field with a `_redacted` suffix on the wire so the dashboard inspector renders action context. `command` → `command_redacted`, `file_path` → `file_path_redacted`, `old_string` → `old_string_redacted`, `tool_response` → `tool_response_redacted`, etc. Unknown / version-drifted Claude fields fall through to a `tool_input_redacted` bucket so evidence never silently drops content. Builds on c951048d (UserPromptSubmit `prompt_redacted`); classifier accepts both the new and bare keys via multi-alias `inputStringAny` for historical-event compatibility. The dashboard sanitizer (`dashboard/src/api/transform.ts isUnsafeEdgeKey`) trusts only `_redacted`-suffixed keys as defense-in-depth — bare names were silently stripped, leaving `Redacted summary {}` empty in the EdgeEventInspector.
- **edge (EDGE-039)** — agentd evidence event now uses a fresh `agentd-` prefixed event_id instead of reusing the gateway-written `hook.policy_decision` event_id; the old behavior collided in `loadEventByIDInTx` and rejected the events/batch flush with 409 → 503 to hook → empty stdout. Cache-hit path already cleared resp.EventID; fresh-success path was the gap.
- **edge (EDGE-042)** — gateway `/api/v1/edge/evaluate` auto-consumes a reusable approval at the REQUIRE_APPROVAL branch when the request has no explicit `approval_ref`. cordum-hook cannot carry approval_ref across Claude tool retries; without auto-consume the approval-flow gate's "consume" call returned a fresh REQUIRE_APPROVAL with a new approval_ref instead of ALLOW. Lookup paginates the principal-status index (tuple index is SRem'd on consume) and routes through `consumeEdgeEvaluateApproval`.
- **edge (EDGE-044)** — restored the live Edge fake-hook E2E to 5/5 PASS after the EDGE-041 `_redacted`-suffix rename caused fresh-binary-vs-stale-image divergence. Source code at HEAD (post-EDGE-041) classifies renamed keys correctly via existing `inputStringAny` multi-alias coverage; live regression came from the `cordum/api-gateway:dev` Docker image being built before EDGE-041 landed and still using the pre-rename classifier — fresh `cordum-hook`/`cordum-agentd` binaries produced `file_path_redacted`/`command_redacted` keys that the stale gateway image read as missing, falling through to default-deny. Fix is operational: new `make edge-rebuild-e2e` target rebuilds local Edge binaries AND the api-gateway image in lockstep before strict-mode E2E runs; `docs/LOCAL_E2E.md` flags the rebuild as MANDATORY before `CORDUM_INTEGRATION=1`. Five new classifier regression tests in `core/edge/classifier_test.go` lock the renamed-key contract at the unit layer so any future alias gap surfaces in the focused suite, not in the live e2e.
- **scheduler (task-625b2ed1)** — fixed a latent nil-deref in `buildCompensationRequest` (saga.go). The inline `proto.Clone(base).(*pb.JobRequest)` lacked the ok-check every sibling clone site had; on a proto.Clone type-assertion failure the next line would dereference nil and panic the scheduler mid-compensation. Migration to the new `core/protocol/protoutil.CloneJobRequest` helper enforces the ok-check at every call site. Operator impact: none in the happy path; the failure path now returns a wrapped error instead of crashing.
- **audit (task-8db173c5)** — `SyslogExporter.Close` now logs at Warn when the underlying `net.Conn.Close` returns an error (fields: `network`, `address`, `error`). Previously the error was returned opaquely to the `BufferedExporter` close cascade where it could be absorbed silently, masking half-open sockets and TCP-stack fsync failures. Returned-error contract is unchanged.
- **gateway (task-1d4e6b4c bug #2)** — WebSocket `SetReadDeadline` errors at connection setup (`handleStream`, `handleJobStream`) are now propagated: on failure the handler logs at Warn, sets the disconnect state, closes the ws, and returns. Previously the error was discarded and the read loop ran with no deadline, so the server waited indefinitely for a frame that never arrived.
- **gateway (task-1d4e6b4c bug #3)** — `revalidateWSAuthWithRetry` now surfaces the last transient error after 3 exhausted retries instead of returning nil. A NATS/Redis outage during revalidation previously kept a potentially-revoked session alive for the full 2-minute revalidation window; callers already branch on `err != nil` and will close the connection, letting the dashboard auto-reconnect. `ctx.Done()` still returns nil — caller-initiated shutdown is not a failure.
- **safety-kernel (task-681f83cd)** — `shadowTimeout` now actually bounds the per-submission shadow evaluation loop. The `context.WithTimeout` return was previously discarded; captured + plumbed through `evalShadowSafely` with a `ctx.Err()` check at bundle-iteration top.

#### Critical
- **NATS reconnect** — Safety kernel and scheduler re-subscribe to `sys.config.changed` on NATS reconnect. Previously degraded silently to 30s polling on network partition.
- **Config scope corruption** — `SetWithRetry` now deep-merges config updates, preserving existing keys. Policy bundles no longer silently wiped by pools config pushes. Startup migration moves stale bundles to correct scope.
- **E2E TLS job dispatch** (`task-73bc2227`) — fixed `tools/scripts/e2e_test.sh` Phase 4 on TLS compose stacks. The script now auto-detects `./certs/ca/ca.crt`, uses `tls://` / `rediss://`, passes `NATS_TLS_CA` / `NATS_TLS_CERT` / `NATS_TLS_KEY` plus `REDIS_TLS_CA` / `REDIS_TLS_CERT` / `REDIS_TLS_KEY` to `examples/hello-worker-go`, installs `./examples/hello-worker-go/pack/pack.yaml` so `job.hello-pack.echo` is registered before submit, treats missing Phase 4 readiness/completion as hard failures while parsing the canonical `/api/v1/workers` `items` response, and the gateway `unknown_topic` response now includes tenant-filtered `registered_topics` (capped at 20) plus `topics_endpoint`.
- **cordumctl topic registration** — `pack install` now registers topics in topic registry; `pack uninstall` removes them. Fixes #171.
- **cordumctl lock release** — `runPackInstall` and `runPackUninstall` return errors instead of `os.Exit(1)`, ensuring deferred lock release fires on all error paths.
- **Safety Kernel NATS subscription** — subscribes to `sys.config.changed` for immediate policy reload (was poll-only with 30s delay).
- **cordumctl JSON tags** — `packTests` structs now have `json:"..."` tags matching YAML tags, fixing silent registry data corruption.

#### High
- **Panic recovery** — all NATS subscription callbacks wrapped with `defer recover()` + stack trace logging
- **Readiness filter** — unknown workers allowed (absence ≠ not ready), preventing new worker traffic starvation
- **Credential cache** — async refresh in NATS handler (prevents scheduler throughput collapse), merge-on-failure (prevents stale cache)
- **Rollback reporting** — cordumctl rollback errors tracked and returned, non-zero exit on partial rollback
- **Approval stale_request false negative** — single-step approval workflows no longer get auto-invalidated as `stale_request` immediately after `POST /approve`. The gateway approve endpoint now locks the current `HashJobRequest(req)` into `SafetyDecisionRecord.JobHash`, and `scheduler.checkSafetyDecision` preserves a prior `JobHash` from gateway submit instead of clobbering it with a post-effective-config mutation hash; hash-fence store read failures retry without publishing instead of falling through the input fail-open path. This is a bug fix, not an API contract change; clients that only observed the spurious `invalidate_stale_request` path should now see the benign approval succeed again. Follow-up to commit `297937c7` and guard task `task-035cdc8e`.
- **Dashboard memory leaks** — duplicate WebSocket, IntersectionObserver, CSV blob URL timing
- **Dashboard error handling** — LoginPage 4xx, RunDetailPage chat error, PackDetailPage null state
- **Dashboard a11y** — focus traps on modals, aria-labels on stats, localStorage try-catch
- **Security logging** — `slog.Info`/`slog.Warn` for credential and topic operations
- **Input validation** — array length limits (max 100 items, 128 chars), URL encoding on dynamic links
- **lodash** — CVE-2026-4800, CVE-2026-2950 fixed upstream in 4.18.0; bumped to 4.18.1 as the latest safe release.

#### System Audit Bug Fixes (25 tasks)
- Gateway: Fixed SSRF in marketplace URL validation — added private IP filtering for RFC 1918/loopback/link-local addresses
- Gateway: Hardened public path matching to prevent auth bypass on path variations
- Gateway: Rate limit middleware now runs after API key authentication (was running before, allowing bypass)
- Gateway: Error responses sanitized to prevent internal stack trace leakage
- Scheduler: Fixed per-run mutex for concurrent engine execution
- Scheduler: Fixed reconciler race conditions in timeout handling
- Scheduler: Fixed pending replayer edge cases
- Workflow engine: Fixed stale closure bugs using `useRef` pattern
- Workflow engine: Fixed dependency array triggers in hooks
- Config: Fixed safety policy schema validation
- Memory store: Fixed job store edge cases in concurrent access
- Metrics: Fixed metric registration and labeling
- `bufio.Scanner.Err()` checked after scan loops across codebase

#### Dashboard-to-Backend Integration Bug Fixes
- Transform layer handles API contract mismatches between backend `{scope, data}` wrapper and frontend flat expectations
- Policy bundle detail mapping: parse rules from YAML content instead of hardcoding `rules: []`
- Visual rule builder: use shared `usePolicyBundle()` hook instead of local bypass
- `resolvePublishTargets()`: fixed `secops/` prefix requirement so pack bundles can publish

### Changed

- **core: extracted Unix-timestamp → RFC3339 formatter into `core/infra/timeutil` (task-e396a874)** — 5 inline formatters migrated: `FormatUnixAuto` (handlers_chat.go magnitude cascade) + typed `FromSeconds`/`FromMillis`/`FromMicros`/`FromNanos` for compile-time-known units. Byte-for-byte identical output; empty string on `ts<=0` preserved per site.
- **core: extracted `proto.Clone((*pb.JobRequest))` guard-pattern into `core/protocol/protoutil.CloneJobRequest` (task-625b2ed1)** — 4 inline call sites migrated to one helper with typed ok-check + nil guard. See the paired `Fixed` entry for the latent saga.go:322 nil-deref this closed. JobMetadata clone sites in saga.go not migrated (different type, separate follow-up if drift emerges).
- **gateway: removed packs_compat.go + policy_compat.go (task-a828e179)** — 233 lines of pure-alias shims deleted. Every caller (~40 files) now imports `core/controlplane/gateway/packs` or `core/controlplane/gateway/policybundles` directly and uses the fully-qualified `packs.PascalCase` / `policybundles.PascalCase` shape. `resolveAgentForAudit` moved to `handlers_agents.go`. Internal refactor; no public API change.
- **core: extracted Redis CAS retry loop into `core/infra/redisutil/Retry`** — 4 production call sites (gateway keystore_redis RevokeKey + mcp_approvals Consume/Resolve/SweepExpired) now share a single retry primitive with `WithMaxAttempts`/`WithKeys` options and an `ErrMaxAttemptsExceeded` sentinel. Behavior byte-equivalent. Closes task-c7e419d8.
- **core: unified JobRequest canonicalisation into `core/protocol/reqhash`** — single `Canonical` + `Hash` helper shared by scheduler, gateway, and store; five bare `protojson.Unmarshal` sites in `core/infra/store/job_store.go` now pass `DiscardUnknown: true`. See release notes for the Redis WATCH/MULTI atomic-store decision. Closes task-090ab6af.
- Auth: Login endpoint supports both user credentials and API keys
- Auth: AuthConfig includes `user_auth_enabled` and `saml_enterprise` fields
- Scheduler: Output policy integration in dispatch pipeline
- Workflow engine: Support for 6 new step types alongside existing job/fan-out/condition/delay/approval/notify
- Dashboard: Sidebar navigation consolidated to 9+1 items (removed /context, /pools, /system, /trace, /tools)
- Dashboard: Routes reorganized under new page structure
- Safety kernel: Policy fragments from config service merged with file/URL policy on load/reload

#### CAP v2.5.2 Protocol Integration
- Upgraded CAP protocol dependency from v2.0.19 to v2.5.2 (both `go.mod` and `sdk/go.mod`)
- All NATS-connected services publish `Handshake` on `sys.handshake` at startup for capability discovery (gateway, scheduler, workflow-engine; workers via SDK runtime)
- `SystemAlert` now includes `severity` enum, `error_code_enum`, `source_component`, `details` map, and `trace_id` (deprecated string fields still populated)
- `JobResult` error codes use structured `ErrorCode` enum alongside string `error_code` for backward compatibility
- Bus-layer validation rejects malformed `JobRequest`/`JobResult` messages using CAP SDK helpers (`validation_rejections_total` metric)
- Scheduler handles `BusPacket{Handshake}` in its message switch, updating the worker registry with component capabilities
- Dashboard displays structured error code badges on job detail page and enhanced alert severity in audit log
- Added conformance test fixtures for all 8 CAP packet types with signature verification
- SDK runtime exposes `ValidateJobRequest`, `ValidateJobResult`, `Handshake`, `ComponentRole`, `ErrorCode`, `AlertSeverity` types

### Removed

- Retired the `cordum-enterprise` repo — all enterprise features (SSO/SAML, SCIM, advanced RBAC, SIEM export, legal hold, velocity rules, agent identity) now ship in cordum core behind license entitlements; separate repo archived on GitHub. Closes task-b7c6c2f1. See release notes for full surface list.
- Removed the legacy OpenAPI sidecars `docs/api/openapi/cordum-rest.yaml`
  and `docs/api/openapi/cordum.swagger.json`. `docs/api/openapi/cordum-api.yaml`
  is now the single canonical OpenAPI 3 spec, `make openapi` is a pure
  Redocly validation pass, and the local/public Swagger UI wrappers now load
  only that canonical spec. Also removed the legacy prefixed MCP transport
  aliases `/api/v1/mcp/{sse,message,status}`; MCP transport is now exposed
  only at `/mcp/{sse,message,status}` while MCP governance REST endpoints
  remain under `/api/v1/mcp/*`. The internal OpenAPI legacy audit
  (`Audit re-verification 2026-04-23`) holds the ground-truth timeline
  (Cordum engineering).

### Security
- **WebSocket quarantine-redaction fail-closed (task-1d4e6b4c bug #1)** — the filter that strips `ResultPtr` + `ArtifactPtrs` from DENIED `JobResult` packets before broadcasting to WebSocket subscribers previously FAILED OPEN on `proto.Clone` type-assertion failure AND on the defensive `cloned.GetJobResult() == nil` branch, returning the original unredacted packet. Redis-stored result payloads may contain PII, user prompts, secrets, or model outputs; the filter now fails CLOSED: returns nil on any failure, `enqueueBusPacket` drops the broadcast, `cordum_gateway_ws_quarantine_redaction_drops_total` increments, and an error is logged with `job_id` + `trace_id`. The next state-change event arrives in the normal stream cadence.
- Session tokens: Replaced timestamp-based tokens with `crypto/rand` (was only 53 bits entropy)
- HSTS: Added `Strict-Transport-Security` headers
- Brute-force protection: Added login attempt rate limiting
- Password policy: Enforced minimum complexity requirements
- Docker healthchecks: Added health endpoints to all container services
- Kubernetes: Fixed dashboard deployment manifest
- Kubernetes: Added egress network policies
- Redis: Configured persistence for production durability
- Gosec findings mitigated across codebase (G117 suppressions for intentional secret/password fields)
- OIDC host validation fix

### Tests
- Added test coverage for `core/audit/` package: config, datadog, exporter, syslog (4 new test files)
- Added workflow engine tests: loop, parallel, storage, sub-workflow, switch, transform step types
- Added output policy tests: engine output, safety client, protobuf
- Added dashboard component tests: Badge, CollapsibleSection, ComboboxInput, ConfirmDialog, Drawer, HighlightText, TagInput
- Added dashboard hook tests: useApprovals, useAudit, useAuth, useAuthConfig, useCrossTabSync, useDLQ, useJobs, useKeyboardShortcuts, useMemory, useOutputPolicy, useOutputRules, usePacks, usePageTitle, usePermission, usePolicies, useRunStream, useSchemas, useSettings, useSetupStatus, useStatus, useToast, useUrlFilters, useWorkers, useWorkflows
- Added dashboard lib tests: api, audit-filters, audit-report, export, format, logger, pdfExport, policy-yaml, runtime-config, settingsSchemas, status, utils
- Added dashboard state tests: config, toast, ui
- Added dashboard page tests: DLQPage, SettingsLayout, SetupChecklist, SystemHealthTab, UsersTab
- Added API client and transform layer tests

### Dashboard UI Polish Wave (2026-04-25)
- **Soft UI Evolution** — Button/Card/Tabs primitives migrated to `rounded-xl` + `duration-[var(--duration-soft)]` (250ms); `--shadow-soft`, `--shadow-soft-hover`, `--radius: 0.75rem` design tokens consumed at call sites; regression-pinned by `dashboard/src/components/ui/SoftUiEvolution.test.ts`
- **Per-row motion stagger** on Jobs / Audit / Agents tables via `motion.tbody` + `motion.tr` with `staggerChildren: 0.04` and `useReducedMotion`-honoring item variants
- **Staggered motion entry** on PolicyOverviewPage + SimulatorPage matching `HomePage.tsx:317-350` idiom
- **MotionConfig** — global `<MotionConfig reducedMotion="user">` wrapper at `App.tsx:201` so all `motion.*` descendants honor `prefers-reduced-motion`
- **RunDetailPage step-list a11y** — `role="listbox"` parent + `role="option"` items with `tabIndex=0`, `aria-selected`, `aria-label`, `onKeyDown` (Enter + Space, `preventDefault`), focus-visible ring
- **axe-core a11y gate** — automated accessibility test suite (`*.a11y.test.tsx`) covering HomePage, PolicyOverviewPage, SettingsHubPage in light and dark modes; `aria-pressed` added to toggle-state buttons (live-mode, etc.)
- **`useAdminLocks` role gate** — `enabled: useIsAdmin()` short-circuits the 5s `/admin/locks` poll for non-admin users (was emitting 720 `403`s/hour and a silent blank LockInspector card); LockInspector now renders an `EmptyState` admin-required card on `!isAdmin`
- **`useDelegations` test fix** — race-prone unhandled rejection silenced via no-op `mutation.catch(() => {})` immediately after `mutateAsync`; rollback path now asserts `setQueryData(allKey/agentKey, seeded)` explicitly
- **`mapJobRecord` origin refs** — `BackendJobRecord` interface declares `workflow_run_id`, `labels`, and `metadata` as optional fields; `mapJobRecord` forwards them onto the returned `Job` so the JobsPage list `OriginPill` correctly renders Run/Session pills (was always falling through to Direct because the list-mapper stripped the fields that `mapJobDetail` adds back)
- **`backdrop-filter` `@supports` fallback** — Safari `<14` and iOS Safari `<14` now render `.glass-panel` / `.glass-sidebar` / `.glass-header` with opaque `var(--card)` background; PostCSS/Tailwind autoprefixer auto-extended the rule to cover `-webkit-backdrop-filter`
- **GovernanceVerificationPage** at `/govern/verification` (admin-gated via `RequireRole`); routing guard test added so missing `<Route>` registrations fail tsc + vitest
- **`instrument-card` sweep** — 5 Policy Studio routes + ApprovalDetailPage / SettingsMcpPage / RunDetailPage internal info blocks adopted the shared instrument-card primitive
- **Dashboard 12-col Bento Grid** — BundleDetailPage + JobDetailPage + AgentDetailPage refactored to `grid-cols-1 lg:grid-cols-12` with framer-motion staggered tile entry; RunDetailPage explicitly *exempted* (full-viewport 3-pane console shell is non-bento by design — see `dashboard/docs/design-system-audit.md` § DoD-3 exemptions)
- **Brand identity** — favicons + logo refresh

### Strategic Decisions (2026-04-25)
- **Dashboard i18n DEFERRED post-Visa** (task-530874ea) — zero `useTranslation`/`i18next`/`FormattedMessage`/`t(` adoption today; ~1500-key migration cost weighed against zero current external-customer demand and the project_strategic_direction "governance depth over breadth" rail. Follow-up `task-8c4cdcaf` filed in BACKLOG for post-Visa revisit.
- **LLM epic backlogged** (epic-ac495830) — same logic: not the right priority pre-Visa.

### Process Rails (proposed; pending human approval)
- `prop-8cc95268` — DASHBOARD VERIFICATION RAIL: tasks touching `cordum/dashboard/` MUST run `tsc --noEmit` + `npx vitest run` + `npm run build` and paste each summary line into the final `complete_step` note before `complete_task`. Docker-build-success is NOT a substitute (Vite bundles through type errors; the rail closes that loophole).
- `prop-5a162a16` — DASHBOARD QA REJECTION FORMAT: QA must cite the first failing gate and, for vitest failures, the first new failing test as `<describe> > <it> (<path>:<line>)`.

## [v0.3.0] - 2026-01-31
- Protocol/SDK: bump CAP to v2.0.19 across core + SDK modules.
- SDK: `sdk/runtime` now wraps CAP runtime (typed handlers + pointer hydration).
- SDK: add CAP bus helpers for progress/cancel/heartbeats + direct worker subjects.
- Examples: migrate workers to CAP runtime + direct-subject subscriptions.
- Breaking: legacy `sdk/runtime` worker API removed; use `runtime.Agent` + CAP worker helpers.

## [v0.2.0] - 2026-01-26
- Scheduler: add durable saga/compensation handling with reverse-stack rollback for fatal failures.
- Scheduler: add compensation idempotency keys and saga rollback metrics.
- Protocol: align job status handling with CAP v2.0.16 (FAILED_FATAL/FAILED_RETRYABLE).
- Workflow engine: treat FAILED_FATAL as terminal and FAILED_RETRYABLE as retryable.
- Security/docs: updated control-plane docs/wiki for saga semantics and CAP changes.
- Tests: added coverage for saga manager, safety kernel cache/URL validation, protobuf + grpc stubs, and Redis idempotency flows.

## [v0.1.4] - 2026-01-25
- Security: remove default API keys; deployments must supply `CORDUM_API_KEY`.
- Security: fail-closed API auth; enforce `X-Tenant-ID`; require policy signatures when enforcement is enabled.
