// Pure helpers for the Person360 tab.

/** The first `visible` caveats stay on screen; the rest fold behind "Show all". */
export function splitCaveats(caveats: readonly string[] | null | undefined, visible = 2): { shown: string[]; hidden: string[] } {
  const clean = (caveats ?? []).map((c) => c.replace(/^\s*⚠\s*/, "").trim()).filter(Boolean);
  return { shown: clean.slice(0, visible), hidden: clean.slice(visible) };
}

/** One letter for the avatar: the first letter or digit of the name, else "?". */
export function initialOf(name: string | null | undefined): string {
  const m = (name ?? "").match(/[\p{L}\p{N}]/u);
  return m ? m[0].toUpperCase() : "?";
}

/** A percentage 0..100 from a 0..1 fraction, clamped. */
export const pct = (v: number | null | undefined): number => Math.round(Math.min(1, Math.max(0, v ?? 0)) * 100);
