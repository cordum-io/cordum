import { useQuery } from "@tanstack/react-query";
import { get } from "../api/client";

import type { AuditVerifyGap } from "../api/generated/model/auditVerifyGap";
import type { AuditVerifyResult } from "../api/generated/model/auditVerifyResult";
export type { AuditVerifyGap, AuditVerifyResult };

export const AUDIT_GAP_LABEL: Record<AuditVerifyGap["type"], string> = {
  missing: "Missing",
  hash_mismatch: "Hash mismatch",
  out_of_order: "Out of order",
  retention_trimmed: "Retention trimmed",
  hmac_missing: "Required signature missing",
  hmac_mismatch: "Signature mismatch",
  hmac_unverified: "Authentication unavailable",
};

export function isAuditFailureGap(gap: AuditVerifyGap): boolean {
  return gap.type !== "retention_trimmed" && gap.type !== "hmac_unverified";
}

// Hash linkage is not authentication. Never upgrade a server failure, and
// fail closed on contradictory gaps or legacy payloads without HMAC evidence.
export function auditDisplayState(data: AuditVerifyResult) {
  const gaps = data.gaps ?? [];
  if (data.status === "compromised" || gaps.some(isAuditFailureGap)) return "compromised";
  if (gaps.some((g) => g.type === "hmac_unverified")) return "unavailable";
  if (gaps.some((g) => g.type === "retention_trimmed")) return "partial";
  if (data.status !== "ok") return "unavailable";
  return data.integrity === "authenticated" && data.hmac_activated_seq > 0 &&
    data.total_events > data.unauthenticated_events ? "ok" : "hash_only";
}

export function formatHmacActivation(seq: number | undefined): string {
  return seq === undefined ? "Unknown" : seq > 0 ? `seq ${seq}` : "None";
}

export interface UseAuditChainVerifyOptions {
  /**
   * When false, the query is parked — no fetch, no poll. Callers that
   * surface the chain state to non-admins (who get 403 from the
   * admin-only /audit/verify endpoint) MUST pass `enabled: false`.
   *
   * Default true preserves back-compat with `AuditChainCard` on the
   * Command Center, which is always mounted for admin users.
   */
  enabled?: boolean;
}

// useAuditChainVerify polls GET /api/v1/audit/verify for the current
// tenant. The 5-minute interval matches the plan's cadence — fast
// enough to surface fresh incidents on the Command Center, slow
// enough that the walk (up to 10k events) is not hammering the
// gateway.
//
// Background refetching is disabled (refetchOnWindowFocus=false) so
// that a user cycling tabs does not produce a burst of verify
// requests that would show up in the audit log itself as
// admin-triggered activity.
//
// When opts.enabled is false, the query stays parked but still reads
// from cache — so a previously-fetched result is rendered without a
// re-fetch (matches React Query semantics for disabled queries).
export function useAuditChainVerify(
  tenant: string,
  opts?: UseAuditChainVerifyOptions,
) {
  const enabled = opts?.enabled ?? true;
  return useQuery({
    queryKey: ["audit-chain-verify", tenant] as const,
    queryFn: async () => {
      const q = new URLSearchParams();
      if (tenant) q.set("tenant", tenant);
      const suffix = q.toString() ? `?${q.toString()}` : "";
      return get<AuditVerifyResult>(`/audit/verify${suffix}`);
    },
    enabled,
    refetchInterval: enabled ? 5 * 60 * 1000 : false,
    refetchOnWindowFocus: false,
    // Stale-while-revalidate: show prior result while next poll runs.
    staleTime: 4 * 60 * 1000,
  });
}
