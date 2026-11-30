// The "worth replying?" verdict a strong lead arrives with
// (platform_metadata.verdict, written by the backend for leads scored 7+).

export type VerdictCall = "buyer" | "maybe" | "not_buyer";

export interface LeadVerdict {
  call: VerdictCall;
  headline: string;
  reasons: string[];
}

export const VERDICT_LABEL: Record<VerdictCall, string> = {
  buyer: "Reply now",
  maybe: "Check first",
  not_buyer: "Skip",
};

const CALLS = new Set<string>(["buyer", "maybe", "not_buyer"]);

/** The lead's verdict, or null when it has none (under 7, or judged before verdicts existed). */
export function leadVerdict(m: { platform_metadata?: Record<string, unknown> | null }): LeadVerdict | null {
  const v = m.platform_metadata?.verdict as { call?: unknown; headline?: unknown; reasons?: unknown } | undefined;
  if (!v || typeof v.call !== "string" || !CALLS.has(v.call) || typeof v.headline !== "string" || !v.headline) return null;
  const reasons = Array.isArray(v.reasons) ? v.reasons.filter((r): r is string => typeof r === "string" && r !== "") : [];
  return { call: v.call as VerdictCall, headline: v.headline, reasons };
}

/** Without a verdict, the scorer's own one-line reason stands in for it. */
export function scorerReason(m: { scoring_metadata?: Record<string, unknown> | null }): string {
  const r = m.scoring_metadata?.reasoning;
  return typeof r === "string" ? r : "";
}
