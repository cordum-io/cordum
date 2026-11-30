# Audit Chain Architecture

> Hash-linked audit logging for events appended through Cordum's Chainer.

## Overview

Cordum's audit chain links events appended through `core/audit.Chainer`.
The supported mechanism is scoped to those events, not a completeness or
deployment-wide integrity guarantee ([CLM-057](contract/claims.yaml)). It combines:

1. **SHA-256 hash chaining** — each event's hash includes its predecessor's
   hash; verification checks hashes and links in the scanned range.
2. **HMAC-SHA256 authentication** (optional) — each event is signed with a
   configured shared secret when appended through the Chainer.
3. **Redis Streams** as the event storage layer, with a CAS-guarded
   head pointer for concurrent safety.

`core/audit/soc2.go` maps event types to SOC2 trust criteria, including
CC7.2 and CC7.3. This is a supported classification mapping, not an
attestation or a statement that those criteria are satisfied
([CLM-058](contract/claims.yaml)).

## Data Model

### Redis Keyspace

| Key Pattern | Type | Purpose |
|---|---|---|
| `audit:chain:<tenant>` | Stream | Ordered event log, one entry per event |
| `audit:chain:head:<tenant>` | String | `"<seq>:<event_hash>"` — current chain tip |

### Event Schema (`SIEMEvent`)

| Field | Type | Description |
|---|---|---|
| `timestamp` | RFC 3339 | When the event occurred |
| `event_type` | string | e.g. `safety.decision`, `system.auth` |
| `severity` | string | `CRITICAL` / `HIGH` / `MEDIUM` / `LOW` / `INFO` |
| `tenant_id` | string | Tenant scope (chain is per-tenant) |
| `seq` | int64 | Monotonic per-tenant sequence number (1-based) |
| `event_hash` | hex string | SHA-256 of canonical payload (see below) |
| `prev_hash` | hex string | `event_hash` of the previous event (empty for genesis) |
| `hmac` | hex string | HMAC-SHA256 of canonical payload (optional, see below) |

## Hash Chain Mechanics

### Canonical Hashing

The event hash is SHA-256 of the JSON encoding with these fields **zeroed
before hashing**: `seq`, `event_hash`, `hmac`. Critically, `prev_hash` is
**included** in the hashed bytes:

```text
event_hash = SHA-256(canonical_json(event with seq=0, event_hash="", hmac=""))
```

Verification recomputes the canonical event hashes and checks predecessor
links in the scanned range. This does not establish that all control-plane
events reached the chain; see the CLM-057 boundary above.

### CAS Append (Lua Script)

Appending is protected by a Compare-and-Set Lua script that atomically:

1. Reads the current head pointer
2. Compares it to the caller's expected value
3. If they match: `XADD` the event, `SET` the new head
4. If they don't: returns 0 (CAS miss → Go retries with jitter)

This prevents two concurrent producers from both seeing the same head and
both committing at the same sequence number.

```text
┌─────────┐    ┌──────────┐    ┌───────────┐
│ Go CAS  │───▶│ Lua      │───▶│ Redis     │
│ Retry   │    │ Script   │    │ Stream    │
│ Loop    │◀───│ (atomic) │    │ + Head    │
└─────────┘    └──────────┘    └───────────┘
  (1024 max      (single-
  retries)        threaded)
```

### Anti-Head-Poison Guard

If an attacker `DEL`s the head key while the stream still has entries, a
naive CAS check would allow seq=1 to be reused. The Lua script guards
against this: when the caller claims genesis (empty head), it additionally
checks `XLEN == 0`.

## HMAC Authentication

### Threat Model

Hash and keyed authentication tag checks apply to the events and keys
supplied to chain verification. Tagging depends on a configured signing key; this
mechanism is supported, not a universal forgery or tamper-resistance
assurance ([CLM-057](contract/claims.yaml)).

### Configuration

Set the `CORDUM_AUDIT_HMAC_KEY` environment variable (mandatory in
production unless `CORDUM_AUDIT_HMAC_OPTIONAL=true`) to a **hex-encoded**
key of at least 32 bytes (256 bits). Hex is consistent with `event_hash`
encoding elsewhere in the audit chain:

```bash
# Generate a 256-bit key (64 hex chars = 32 bytes)
openssl rand -hex 32

# Set it
export CORDUM_AUDIT_HMAC_KEY="<hex-encoded-key>"
```

When not set, the process neither signs nor checks HMAC tags, and a chain
that has not activated HMAC (see below) operates with SHA-256 linkage only.
In production (`CORDUM_ENV=production`), the gateway refuses to boot in
this state unless `CORDUM_AUDIT_HMAC_OPTIONAL=true` is set as an explicit
escape hatch (which logs a loud warning and weakens ProvenanceGate's
`audit_chain_compromised` defense). Removing the key does not return an
activated chain to SHA-256 only.

### HMAC Activation

A tenant chain activates HMAC at its first signed append. Before that event
is appended, the Chainer records its sequence in the Redis hash
`audit:chain-meta:hmac-activation`, one field per tenant stream key, written
once. From that sequence on, every event must carry a valid HMAC tag:

- An unsigned event at or after activation is an `hmac_missing` gap, and
  verification reports `compromised`.
- Events before activation are unauthenticated history. They are counted in
  `unauthenticated_events` (and in `hmac_skipped` when a key is supplied)
  and are not failures.
- Verifying activated history without the key reports `partial` with an
  `hmac_unverified` gap, which approval action gates treat as compromised.

Once `CORDUM_AUDIT_HMAC_KEY` is set, keep it configured on every audit
writer. The activation key sits outside `audit:chain:*`. A writer with an
HMAC key needs write access to it, and an HMAC-keyed append fails closed
when the marker cannot be written. `VerifyChain` reads it, so every verifier
needs read access. In Cordum the gateway is both the writer and the
verifier; see [Redis security](redis-security.md).

Evidence: `TestChainSigningRequiresEveryLaterHMAC`
(`core/audit/chain_unsigned_after_activation_test.go`),
`TestHMACActivationMarker`, `TestHMACActivationVerification`,
`TestHMACActivationWriteFailurePreventsAppend` and
`TestHMACActivationInvalidMarkerFailsClosed` in `core/audit`, and
`TestAuditVerifyHMACActivation` and `TestAuditApprovalHMACActivation` in
`core/controlplane/gateway`.

### Key Rotation

HMAC key rotation is a two-phase process:

1. **Deploy new key**: Update `CORDUM_AUDIT_HMAC_KEY` on all gateway replicas
   and restart them. New events are signed with the new key.

2. **Understand verification semantics during rotation**:
   - **Events with no `hmac` tag**: before the chain's HMAC activation
     (pre-HMAC era), reported as `hmac_skipped` and counted in
     `unauthenticated_events`; these are not failures. At or after
     activation, each one is also an `hmac_missing` gap and verification
     reports `compromised`.
   - **Events signed with the old key**: when verified with the new key, they
     will show `hmac_mismatch` — this is expected during rotation. Operators
     should note the `first_seq` / `last_seq` boundary where the key changed.
   - **Events signed with the new key**: will verify as `hmac_verified`.

> **Security note**: The HMAC key is sourced from the `CORDUM_AUDIT_HMAC_KEY`
> environment variable at gateway boot and is NOT accepted as a query parameter.
> URLs are routinely logged, cached by proxies, and stored in browser history,
> making them unsafe for secret material.

## Verification

### Verify Endpoint

`GET /api/v1/audit/verify?tenant=<tenant_id>`

Optional parameters:
- `since` — unix millisecond timestamp (inclusive lower bound on stream IDs)
- `until` — unix millisecond timestamp (inclusive upper bound on stream IDs)
- `limit` — max events to scan (default: 10,000; max: 100,000)

### Verify Result

```json
{
  "status": "ok",
  "total_events": 150,
  "verified_events": 150,
  "gaps": [],
  "retention_boundary_seq": 1,
  "first_seq": 1,
  "last_seq": 150,
  "hmac_verified": 130,
  "hmac_skipped": 20,
  "hmac_activated_seq": 21,
  "unauthenticated_events": 20,
  "integrity": "authenticated"
}
```

`hmac_activated_seq` is the first sequence that must carry an HMAC tag (`0`
when the chain has not activated). `unauthenticated_events` counts events in
the range before activation. `integrity` is `authenticated` only when the
status is `ok`, a key was supplied, and the range includes activated events.
Otherwise it is `hash_chain_only`, which is not signature evidence.

### Status Values

| Status | Meaning |
|---|---|
| `ok` | Hash and linkage verified for every event in the range, and every HMAC tag checked when a key is supplied; `integrity` says whether the activated portion was authenticated |
| `compromised` | At least one event failed verification, including an `hmac_mismatch` or `hmac_missing` gap |
| `partial` | Verification could not conclude: every gap is `retention_trimmed`, the predecessor of a mid-chain window could not be linkage-checked, or activated history was read without the HMAC key (`hmac_unverified`); the verify endpoint also reports `partial` when HMAC-tagged events are read without a key |

Approval action gates treat a result with any `hmac_unverified` gap, or with
HMAC-tagged events read without a key, as compromised
(`core/controlplane/gateway/actiongate_chain_verifier.go`).

### Gap Types

| Gap Type | Meaning |
|---|---|
| `missing` | Seq absent from stream (after retention boundary) |
| `out_of_order` | Seq appeared before its predecessor |
| `hash_mismatch` | Event hash or prev_hash linkage failed |
| `hmac_mismatch` | HMAC-SHA256 tag verification failed |
| `hmac_missing` | Event at or after HMAC activation carries no tag (status `compromised`) |
| `hmac_unverified` | Activated history read without the HMAC key, reported once at the first activated seq in range (status `partial`) |
| `retention_trimmed` | Expected gap due to log retention policy |

### Edge approval provenance

Cordum Edge uses the same verifier for destructive action provenance. After the
approval store says an `EdgeApproval` is approved, the Gateway verifies the
tenant's audit chain over the approval window and requires one resolved approval
event:

- `event_type` is `EventEdgeApprovalResolved` / `edge.approval_resolved`;
- `decision` is `approved` or `approve`;
- `tenant_id`, `extra.approval_ref`, and `extra.action_hash` exactly match the
  stored approval.

`EventEdgeApprovalRequested` / `edge.approval_requested` is intentionally not
accepted as approval provenance by itself: it only proves a review was requested.
Wrong tenant/ref/hash, malformed event JSON, rejected/expired outcomes, missing
Redis/chainer/verifier dependencies, or compromised hash/HMAC/linkage fail
closed. The check uses the same bounded verification parameters (`since`,
`until`, and max scan limit) and never depends on raw tool payloads, prompts,
transcripts, or approval secrets being stored in the chain.

## Pipeline Architecture

```text
┌──────────────┐      ┌──────────┐      ┌──────────────┐      ┌──────────┐
│ Gateway      │─────▶│ NATS Bus │─────▶│ Consumer     │─────▶│ SIEM     │
│ Handler      │      │          │      │ (chain then  │      │ Exporter │
│              │      │          │      │  export)     │      │          │
└──────────────┘      └──────────┘      └──────────────┘      └──────────┘
  emit SIEMEvent       sys.audit.        1. Chainer.Append     webhook/
                       export            2. Export              syslog/
                                                                dd/cw
```

The consumer owns chain ordering — it runs as a single NATS queue-group
replica per tenant, so concurrent producers across gateway replicas don't
race on sequence numbers.

## Failure Modes

Controlled by `CORDUM_AUDIT_CHAIN_FAIL`:

| Mode | Behavior on chain failure |
|---|---|
| `strict` (default) | Drop event, ack NATS message |
| `permissive` | Log warning, export without chain fields |

## Retention

Audit retention is entitlement-gated (`AuditRetentionDays` in
`core/licensing/tiers.go`):

| Plan | Retention |
|---|---|
| Community | 7 days |
| Team | 90 days |
| Enterprise | Unlimited + legal hold |

The verify endpoint distinguishes retention-trimmed gaps from tampering
so operators don't get false positives on long-running chains.
