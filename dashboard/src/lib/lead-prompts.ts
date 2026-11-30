// The questions the lead assistant offers on a post lead: only ones it can
// answer. Forum authors are usually anonymous, so "what does their company
// do?" got "LeadEcho doesn't hold a company for this lead" almost every time.

interface PostLead {
  person?: { company?: string } | null;
  platform_metadata?: Record<string, unknown> | null;
}

export function postPrompts(m: PostLead, hasVerdict: boolean): string[] {
  const out: string[] = [];
  if (!hasVerdict) out.push("Is this person a real buyer?"); // a verdict already answers it
  if (m.person?.company) out.push("What does their company do?");
  out.push("How should I reply?", "What should I avoid saying here?");
  return out;
}
