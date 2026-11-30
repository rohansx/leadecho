// Runs the product tour with driver.js (steps in tour-steps.ts). Shown once
// per browser after onboarding; the account menu replays it.
import { driver } from "driver.js";
import { visibleSteps } from "./tour-steps";

// The "tour seen" flag, per browser. Bump the version to show a changed tour again.
const SEEN_KEY = "leadecho.tourSeen.v1";

export function tourSeen(): boolean {
  try {
    return localStorage.getItem(SEEN_KEY) === "1";
  } catch {
    return true; // storage blocked (private window, preview): never nag
  }
}

function markTourSeen() {
  try {
    localStorage.setItem(SEEN_KEY, "1");
  } catch {
    /* see tourSeen */
  }
}

/** On screen: present, has a size, and starts inside the viewport (the phone drawer sits off to the left). */
function isShown(target: string): boolean {
  const el = document.querySelector(`[data-tour="${target}"]`);
  if (!el) return false;
  const r = el.getBoundingClientRect();
  return r.width > 0 && r.height > 0 && r.right > 0 && r.left < window.innerWidth;
}

export function startTour() {
  const steps = visibleSteps(isShown).map((s, i) => ({
    element: s.target ? `[data-tour="${s.target}"]` : undefined,
    popover: {
      title: s.title,
      description: s.body,
      side: s.side,
      align: "start" as const,
      // Nothing to go back to on the first card.
      ...(i === 0 ? { showButtons: ["next" as const, "close" as const] } : {}),
    },
  }));
  const tour = driver({
    steps,
    showProgress: true,
    progressText: "{{current}} of {{total}}",
    nextBtnText: "Next",
    prevBtnText: "Back",
    doneBtnText: "Done",
    popoverClass: "le-tour",
    stagePadding: 6,
    stageRadius: 10,
    overlayOpacity: 0.6,
    smoothScroll: true,
    skipMissingElement: true,
    // Closing early (✕, Esc, a click outside) counts as seen: it never comes back by itself.
    onDestroyed: () => markTourSeen(),
  });
  tour.drive();
}
