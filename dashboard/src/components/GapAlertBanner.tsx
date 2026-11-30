import { useMemo } from "react";
import { Link } from "react-router-dom";
import { AlertOctagon, ArrowRight, X } from "lucide-react";
import { cn } from "@/lib/utils";
import {
  useAuditVerify,
  type AuditVerifyGap,
} from "@/hooks/useAuditVerify";
import { useVerificationStore } from "@/state/verification";
import { summariseGaps, buildAuditDrillDownHref } from "./ChainIntegrityWidget";
import { auditDisplayState, AUDIT_GAP_LABEL } from "@/hooks/useAuditChainVerify";

// GapAlertBanner sits above the PolicyOverview page when the most
// recent chain verification reports a failure or unavailable authentication. It's
// session-dismissible via the Zustand verification slice so a
// compliance reviewer who has acknowledged the alert can keep working
// without the banner blocking their scroll depth, but the dismissal
// is NOT persisted to localStorage — on next login the banner
// re-appears until the underlying issue is resolved (verification
// status moves back to 'ok').

export interface GapAlertBannerProps {
  tenant: string;
  className?: string;
}

function firstIssueGap(gaps: AuditVerifyGap[]): AuditVerifyGap | null {
  for (const g of gaps) {
    if (g.type !== "retention_trimmed") {
      return g;
    }
  }
  return null;
}

export function GapAlertBanner({ tenant, className }: GapAlertBannerProps) {
  const query = useAuditVerify({ tenant });
  const dismissed = useVerificationStore(
    (s) => Boolean(s.dismissedGapBanners[tenant]),
  );
  const dismiss = useVerificationStore((s) => s.dismissGapBanner);

  const summary = useMemo(
    () => (query.data ? summariseGaps(query.data.gaps ?? []) : null),
    [query.data],
  );

  if (!query.data) return null;
  const state = auditDisplayState(query.data);
  if (state !== "compromised" && state !== "unavailable") return null;
  if (dismissed) return null;
  if (!summary || summary.tamperTotal + summary.hmacUnverified === 0) return null;

  const firstGap = firstIssueGap(query.data.gaps ?? []);
  const drillHref = buildAuditDrillDownHref(summary);
  const unavailable = state === "unavailable";

  return (
    <div
      role="alert"
      aria-live="assertive"
      data-testid="gap-alert-banner"
      className={cn(
        "relative overflow-hidden rounded-2xl border p-4 shadow-sm",
        unavailable ? "border-warning/30 bg-warning/10 text-warning" : "border-danger/30 bg-danger/10 text-danger",
        className,
      )}
    >
      {/* Scanning stripe — subtle animation cue that the system is
          flagging a live issue without being loud. */}
      <span
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-0 h-0.5 bg-current"
      />
      <div className="flex items-start gap-3">
        <span
          className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-current"
          aria-hidden="true"
        >
          <AlertOctagon className="h-4 w-4" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-display text-sm font-semibold">
            {unavailable ? "Authentication unavailable" : "Audit chain integrity issue detected"}
            {firstGap ? (
              <>
                {" "}
                at <span className="font-mono">seq #{firstGap.at_seq}</span>
                {" "}({AUDIT_GAP_LABEL[firstGap.type]})
              </>
            ) : null}
            .
          </p>
          <p className="mt-1 text-xs">
            {summary.tamperTotal > 0 && `${summary.tamperTotal} tamper signal${summary.tamperTotal === 1 ? "" : "s"} across the retained window. `}
            {summary.hmacUnverified > 0 && `${summary.hmacUnverified} authentication gap(s): required key unavailable. `}
            Investigate in the Audit Log before publishing new policy.
          </p>
          <div className="mt-3 flex flex-wrap items-center gap-3">
            <Link
              to={drillHref}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border border-current bg-background/60 px-3 py-1.5 text-xs font-semibold",
                "transition-colors hover:bg-muted",
                "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              )}
            >
              Open Audit Log
              <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Link>
            <Link
              to="/govern/verification"
              className="text-xs font-medium underline decoration-dotted underline-offset-2"
            >
              View verification dashboard
            </Link>
          </div>
        </div>
        <button
          type="button"
          onClick={() => dismiss(tenant)}
          aria-label="Dismiss audit chain integrity banner for this session"
          className={cn(
            "ml-2 inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full",
            "hover:bg-muted",
            "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          )}
        >
          <X className="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}
