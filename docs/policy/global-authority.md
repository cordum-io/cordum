# Global Policy Authority

EDGE-052 unifies the policy authority that all four Cordum policy
evaluators consult into a single Global view. This document explains
the model, the bundle-to-section mapping, the Invariants security
floor, and the wire surface (`/api/v1/policy/global`).

## The four evaluators and what each section feeds

```
                ┌──────────────────────────────────────────────┐
                │  Global Policy Authority (single source)     │
                │   InputRules                                 │
                │   OutputRules                                │
                │   EdgeActionRules                            │
                │   MCPToolRules                               │
                │   Invariants  (DENY-first security floor)    │
                └──────────────────────────────────────────────┘
                                     │
        ┌────────────────────────────┼────────────────────────────────┐
        ▼                ▼            ▼                                ▼
  Cordum job       Edge action   MCP tool call                    Output scan
  evaluator        evaluator     evaluator                        (post-job)
  (Safety Kernel   (Edge GW →    (Gateway MCP                     (Safety Kernel
   input rules)     Safety        gate)                            output rules)
                    Kernel)
```

| Section            | Read by evaluator     | Code path                                                                         |
|--------------------|-----------------------|-----------------------------------------------------------------------------------|
| `input_rules`      | Cordum job evaluator  | `core/controlplane/safetykernel/kernel.go evaluate()` iterates `s.policy.Rules`   |
| `output_rules`     | Output scanner        | `core/controlplane/safetykernel/output_policy.go EvaluateOutput / CheckOutput`    |
| `edge_action_rules`| Edge action evaluator | `core/controlplane/gateway/handlers_edge_evaluate.go evaluateEdgeSafety` → kernel |
| `mcp_tool_rules`   | MCP tool gate         | `core/controlplane/gateway/mcp_gate_invariants.go gatewayApprovalGate.CheckInvariants` (every gateway tools/call, built-in or fronted upstream) and `mcp_gate.go Check` |
| `invariants`       | ALL FOUR              | `applyKernelInvariants` (kernel) + `MCPInvariantLookup` wired via `s.wireMCPApprovalGate` (gateway, see `handlers_mcp.go`) |

Implementation entry points:

- `safetykernel.GlobalPolicy` (`core/controlplane/safetykernel/global_policy.go`)
  is the typed cross-evaluator view. Its `RulesForInput` /
  `RulesForOutput` / `RulesForEdgeAction` / `RulesForMCPTool` accessors
  prepend Invariants so a first-match evaluator hits the security floor
  before any base ALLOW.
- `safetykernel.applyKernelInvariants`
  (`core/controlplane/safetykernel/kernel_invariants.go`) and
  `policybundles.ApplyInvariants`
  (`core/controlplane/gateway/policybundles/invariants.go`) are the two
  package-local mirrors that bake invariant DENYs at the front of
  `merged.Rules` and ALLOWs at the back.

## Invariants — the security floor

Invariants are rules authored ONCE in the dedicated
`secops/invariants` bundle and applied to ALL FOUR evaluators with
SECURITY-FLOOR precedence:

1. **Invariant DENY rules come first.** Every invariant whose
   decision is not allow-class (`deny` and its alias `block`,
   `require_approval` and its aliases, `throttle`) is prepended to
   `merged.Rules` so a first-match evaluator returns DENY before
   reaching any pack-contributed ALLOW that targets the same input.
   `config.IsAllowClassDecision`, which reads decisions through the
   same normalizer as rule evaluation, draws this line for the kernel,
   the policy-bundle merger and the MCP gate.
2. **Invariant ALLOW rules are a default fallback.** Invariants with
   `allow` (or `permit`) and `allow_with_constraints` are appended to
   `merged.Rules` so any explicit DENY (pack, studio
   global, file-loader) earlier in the slice still wins. Without this
   rule, pack-contributed safety DENYs authored before an invariant
   ALLOW default would become unenforceable.
3. **Invariant `output_rules` quarantine/redact at the front.** They
   are prepended to `merged.OutputRules` so an allow-mode pack output
   rule comes after any content-pattern invariant in that list.

These three placements are CLM-084 in the [claims register](../contract/claims.yaml),
status supported: they set rule order inside the four evaluators. The
[invariant catalog](../contract/invariants.yaml) records I03 and I10 as not holding,
so the floor is not qualified across all entry points.

Authoring example (a single Invariants bundle YAML):

```yaml
# secops/invariants — SecOps security floor
rules:
  - id: inv-deny-secret-paths
    match:
      labels:
        path.class: secret
    decision: deny
    reason: Secret-path access is uniformly forbidden across all surfaces
  - id: inv-deny-mcp-fs-read
    match:
      mcp:
        deny_tools: [fs.read]
    decision: deny
    reason: MCP tool fs.read is forbidden
output_rules:
  - id: inv-quarantine-secret-output
    severity: critical
    decision: quarantine
    match:
      content_patterns:
        - 'OPENAI_API_KEY=[A-Za-z0-9]+'
        - 'AKIA[A-Z0-9]{16}'
```

The Safety Kernel and the gateway MCP gate read `match.mcp` the same way
(`config.MCPRuleMatch`). The lists apply only to MCP tool calls: the kernel
sees one as `mcp.server` / `mcp.tool` labels, and a rule with `match.mcp`
lists never matches a job without them. On a deny-class rule (`deny` or
`block`, `require_approval`, `throttle`), `deny_tools` and `deny_servers` list what the
rule blocks, and a non-empty `allow_tools` or `allow_servers` blocks every
value not in it. So `inv-deny-mcp-fs-read` above denies `fs.read` and nothing
else, in both evaluators. On an `allow` or `allow_with_constraints` rule the
lists select the calls they permit. The MCP gate reads only `match.tenants` and `match.mcp`, and uses
`tool.ApprovalScope` as the server (see Known limitations).

The cross-evaluator integration test
(`core/controlplane/safetykernel/global_invariants_integration_test.go`,
build-tagged `//go:build integration`, so only integration runs execute
it) covers this ordering with subtests sharing ONE SnapshotHash.

## Bundle layout

The unified Global authority is expressed via the existing policy
bundle map (configsvc scope=`system`, id=`policy`, key=`bundles`):

| Bundle key                  | Authored by   | Section it feeds            | Pack-uninstall safe (not measured) |
|-----------------------------|---------------|-----------------------------|---------------------|
| `secops/global-input`       | Studio (PUT)  | `input_rules`               | Yes                 |
| `secops/global-output`      | Studio (PUT)  | `output_rules`              | Yes                 |
| `secops/global-edge-action` | Studio (PUT)  | `edge_action_rules`         | Yes                 |
| `secops/global-mcp-tool`    | Studio (PUT)  | `mcp_tool_rules`            | Yes                 |
| `secops/invariants`         | Studio (PUT)  | `invariants` (security floor) | Yes               |
| `pack/<pack-id>/<fragment>` | Pack install  | merges into all sections    | Removed on uninstall|

**Pack uninstall is deterministic.** `handlers_packs.go
removePolicyOverlay` deletes by the pack overlay's FragmentID. The
invariants bundle has its own key, listed in the table above. The unit
test `pack_uninstall_removes_pack_rules_test.go
TestPackUninstallDoesNotTouchInvariantsBundleKey` deletes the
pack-sourced keys from a test bundle map and checks that the invariant
rule stays; it does not run `removePolicyOverlay`. Whether pack
uninstall keeps the security floor in place is not measured.

## Snapshot / cache invalidation

The kernel computes its own snapshot in `policyIdentityWithDerivers`
(`core/controlplane/safetykernel/kernel.go`). Its format is
`<file snapshot>|cfg:<sha256>`, or `cfg:<sha256>` without a policy file.
The `cfg:` part is SHA-256 over the effective policy: rules merged in
install order, tier defaults, invariants, installed output-scanner
definitions and tag derivers. Bundle comments and `installed_at` edits
that preserve merge order do not change this identity.

- The kernel records this identity on `s.snapshot` at
  `setPolicyWithInvariants` time and returns it as
  `PolicyCheckResponse.PolicySnapshot` for `Evaluate` and as
  `OutputEvaluateResponse.PolicySnapshot` for `EvaluateOutput`.
- The agentd safe-allow cache (EDGE-018) keys on this kernel snapshot;
  a changed identity causes a cache miss.
- The dashboard `/api/v1/policy/global` GET response instead surfaces
  the gateway's `policybundles.BuildPolicyFromBundles` hash of raw
  bundle content as `snapshot_version` and `snapshot_hash` (currently
  identical). This is a different value from the kernel snapshot;
  dashboard editors can pass it back on PUT for optimistic concurrency.

Kernel evidence: `TestPolicyIdentityCoversEffectiveSemantics` covers
install order, defaults, nonsemantic edits, scanners and tag derivers;
`TestPolicyIdentityStableForIdenticalInputs` checks identical inputs
across two kernel instances and reloads; `TestPolicyIdentityFollowsInstallOrder`
checks changed rule/default precedence and the resulting decision.
These tests are in `core/controlplane/safetykernel/`. They do not
qualify the full I04 contract invariant.

Gateway evidence: `TestInvariantSnapshotChangeBumpsCfgHash` (in
`core/controlplane/gateway/policybundles/invariants_test.go`) checks that
adding the invariants bundle changes the gateway hash, and identical
bundles produce identical gateway hashes.

## Wire surface — `/api/v1/policy/global`

GET returns the unified five-section view:

```json
{
  "snapshot_version": "cfg:<sha>",
  "snapshot_hash":    "cfg:<sha>",
  "updated_at":       "2026-05-03T20:00:00Z",
  "sections": {
    "input_rules":       { "bundle_id": "secops/global-input",       "content": "...", "sha256": "...", "enabled": true },
    "output_rules":      { "bundle_id": "secops/global-output",      "content": "...", "sha256": "...", "enabled": true },
    "edge_action_rules": { "bundle_id": "secops/global-edge-action", "content": "...", "sha256": "...", "enabled": true },
    "mcp_tool_rules":    { "bundle_id": "secops/global-mcp-tool",    "content": "...", "sha256": "...", "enabled": true },
    "invariants":        { "bundle_id": "secops/invariants",         "content": "...", "sha256": "...", "enabled": true }
  }
}
```

PUT atomically writes any subset of sections:

```json
{
  "snapshot_version": "cfg:<sha>",   // optional optimistic concurrency token
  "author":           "alice@cordum",
  "message":          "Add deny-secret-paths invariant",
  "sections": {
    "invariants":   { "content": "rules:\n  - id: inv-deny-secret-paths\n    ..." },
    "input_rules":  { "content": "rules:\n  - id: studio-allow-test\n    ..." }
  }
}
```

- Sections not present in the request body are left untouched.
- A section with empty `content` deletes its bundle (writers can clear
  a section by PUTting `"content": ""`).
- `snapshot_version` non-empty AND != current snapshot returns 409
  Conflict.
- Unknown section names return 400 with the bad name in the message.
- Malformed YAML returns 400 with the bad section name in the message.

### Backward compatibility

The legacy `/api/v1/policy/bundles` GET / `/api/v1/policy/bundles/{id}`
GET / PUT / DELETE endpoints continue to work as backward-compat
aliases — they read/write individual bundle entries directly from the
same `system/policy/bundles` configsvc doc. Existing dashboard wiring
that targets the legacy surface is unaffected. Operators authoring
through the legacy `secops/global` key (a SafetyPolicy YAML containing
`rules` + `output_rules` + `output_policy` + `default_decision`) keep
that bundle entry; the unified GET projects it as part of the
`input_rules` section by convention. The new five-section bundle keys
(`secops/global-input` etc.) are an addition, not a replacement.

## Known limitations

- **Concurrent writer race on PUT /global.** The handler does
  read-modify-write of the configsvc doc; the snapshot_version check
  is best-effort optimistic concurrency, not a CAS. A pack install
  landing between the snapshot check and the `configsvc.Set` could be
  silently overwritten. Both code paths are admin-only; collisions are
  rare. A future pass can plumb a configsvc CAS API.
- **Section split is by primary topic.** A `PolicyRule` whose
  `Match.Topics` includes both `job.edge.action` and a Cordum-job topic
  (e.g. `job.deploy`) lands in the `edge_action_rules` bucket per
  `isEdgeActionRule` (any-topic-matches). The Cordum-job aspect is
  preserved in the kernel's first-match evaluation against
  `s.policy.Rules`, but the dashboard's typed view shows the rule in
  one bucket only. Authoring a rule with multiple topic intents is
  uncommon; if needed, duplicate the rule per intended bucket.
- **MCP server-scope matching depends on the call path.** With
  `mcp.policy_gate_enabled`, invariant `deny_servers` matches both the serving
  registry's effective `ApprovalScope` (including runtime `mcp_policy`
  overrides) and the MCP server name (`cordum.builtin` or a fronted upstream's
  name), at approval mint, `_approval_ref` resume and every ALLOW. The
  invariant floor matches the effective `ApprovalScope` on every built-in
  tools/call, with the policy gate on or off; a built-in tool with no
  `ApprovalScope` matches as an empty server name, so a non-empty
  `allow_servers` list blocks it. Use a consistent `ApprovalScope` per
  logical server for registry-gate-only deployments. The gate has no resource
  or action, so a non-empty `allow_resources` or `allow_actions` list blocks
  every tool call.
- **The MCP invariant floor covers every gateway tools/call.**
  `ToolRegistry.Call` runs the gate's `CheckInvariants` on every
  built-in tools/call, approval-gated or not, after the scope filter
  and before approval gating (`core/mcp/registry.go`). When the gateway
  fronts a registered remote upstream (EDGE-101 fronting), tools/call
  goes to that upstream instead of the registry, and
  `invariantFlooredTools` runs the same check before each call is
  forwarded, with or without `mcp.policy_gate_enabled`
  (`core/controlplane/gateway/mcp_upstream_serving.go`). For fronted
  calls the server that `deny_servers` / `allow_servers` match is the
  upstream's name, e.g. `cordum.monday`. With the policy gate on, the
  action gates run first, and a call they deny never reaches the floor.
  A floor deny is answered like an action-gate DENY: an `isError` tool
  result with the invariant's reason and ID, not a JSON-RPC error, and
  `decision=deny` in the audit records (see
  [MCP tool policy](../edge/mcp-tool-policy.md#decision-semantics)).
- **Decision values are checked at upload.** The policy schema accepts
  only known decisions, so `config.ParseSafetyPolicy` rejects a typo
  such as `dney`. A rule with no `decision` is evaluated as deny, and as
  an invariant it is prepended like one: `config.IsAllowClassDecision`
  treats every decision that does not normalize to `allow` or
  `allow_with_constraints` as deny-class.

## Cross-references

- `core/controlplane/safetykernel/global_policy.go` — typed view +
  constructor + section accessors
- `core/controlplane/safetykernel/kernel_invariants.go` — kernel-side
  precedence helpers + `currentGlobalPolicy()` accessor
- `core/controlplane/gateway/policybundles/invariants.go` — gateway-side
  precedence helpers + `SplitInvariantsFromBundles`
- `core/controlplane/gateway/handlers_policy_global.go` — wire surface
  handlers
- `core/controlplane/gateway/mcp_gate_invariants.go` — MCP gate hook
  (`MCPInvariantLookup` + `ErrMCPInvariantDeny`)
- `dashboard/src/lib/policy-studio/globalPolicy.ts` — dashboard
  parser/serializer round-tripping all 5 sections
- `docs/api/openapi/cordum-api.yaml` — OpenAPI spec for the new
  endpoint
