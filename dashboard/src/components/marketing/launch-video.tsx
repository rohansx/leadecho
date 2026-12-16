import { useRef, useState } from "react";
import { motion, useReducedMotion, useScroll, useTransform } from "motion/react";
import { cn } from "@/lib/utils";
import { track } from "@/lib/analytics";
import { BOOK_CALL_URL } from "@/lib/constants";
import { btnSecondary, container } from "./buttons";

/**
 * The launch video in a desktop window. It starts tilted back and settles flat
 * as it scrolls to the middle of the screen, while the rest of the page blurs.
 * The 16 MB file is fetched only after the visitor presses play.
 */
export function LaunchVideo() {
  const [playing, setPlaying] = useState(false);
  const reduce = useReducedMotion();
  const ref = useRef<HTMLDivElement>(null);
  const watched = useRef(0); // furthest quarter reported: 25, 50, 75, 100

  // 0 as the window enters from the bottom, 1 once it is centred.
  const { scrollYProgress: arrive } = useScroll({ target: ref, offset: ["start end", "center center"] });
  const rotateX = useTransform(arrive, [0, 1], [24, 0]);
  const scale = useTransform(arrive, [0, 1], [0.86, 1]);
  // 0 → 1 across the whole pass; the page blurs only around the middle of it.
  const { scrollYProgress: pass } = useScroll({ target: ref, offset: ["start end", "end start"] });
  const veil = useTransform(pass, [0.3, 0.45, 0.6, 0.78], [0, 1, 1, 0]);

  return (
    <div className={cn(container, "pb-16")}>
      {!reduce && (
        <motion.div
          aria-hidden="true"
          style={{ opacity: veil }}
          className="pointer-events-none fixed inset-0 z-30 bg-background/45 backdrop-blur-[6px]"
        />
      )}
      <div ref={ref} className="relative z-[35] [perspective:1600px]">
        <motion.figure
          style={reduce ? undefined : { rotateX, scale, transformOrigin: "50% 100%" }}
          className="overflow-hidden rounded-[16px] border border-border bg-[#1b1b1d] shadow-[inset_0_1px_0_rgba(255,255,255,0.14),0_2px_4px_rgba(0,0,0,0.25),0_24px_48px_-12px_rgba(0,0,0,0.45),0_60px_120px_-30px_rgba(0,0,0,0.55)]"
        >
          <div className="flex h-9 items-center gap-2 bg-gradient-to-b from-white/[0.09] to-transparent px-4" aria-hidden="true">
            <span className="size-3 rounded-full bg-[#ff5f57] shadow-[inset_0_-1px_1px_rgba(0,0,0,0.25)]" />
            <span className="size-3 rounded-full bg-[#febc2e] shadow-[inset_0_-1px_1px_rgba(0,0,0,0.25)]" />
            <span className="size-3 rounded-full bg-[#28c840] shadow-[inset_0_-1px_1px_rgba(0,0,0,0.25)]" />
          </div>
          <div className="relative aspect-video bg-[#0b0b0c]">
            {playing ? (
              <video
                className="absolute inset-0 size-full"
                src="/launch.mp4"
                poster="/launch-poster.jpg?v=2"
                controls
                autoPlay
                playsInline
                aria-label="LeadEcho launch video"
                onTimeUpdate={(e) => {
                  const v = e.currentTarget;
                  const quarter = Math.floor((v.currentTime / v.duration) * 4) * 25;
                  if (quarter > watched.current) {
                    watched.current = quarter;
                    track("launch_video_progress", { percent: quarter });
                  }
                }}
              />
            ) : (
              <button
                type="button"
                onClick={() => {
                  setPlaying(true);
                  track("launch_video_played");
                }}
                aria-label="Play the LeadEcho launch video"
                className="group absolute inset-0 size-full cursor-pointer"
              >
                <img src="/launch-poster.jpg?v=2" alt="" width={1920} height={1080} loading="lazy" className="size-full object-cover" />
                <span className="absolute inset-0 bg-black/20 transition-colors group-hover:bg-black/10" aria-hidden="true" />
                <span
                  className="absolute top-1/2 left-1/2 flex size-20 -translate-1/2 items-center justify-center rounded-full border border-white/30 bg-white/15 backdrop-blur-md transition-transform group-hover:scale-105 group-focus-visible:outline-2 group-focus-visible:outline-offset-4 group-focus-visible:outline-white"
                  aria-hidden="true"
                >
                  <svg viewBox="0 0 24 24" className="ml-1 size-8 fill-white">
                    <path d="M8 5.14v13.72a1 1 0 0 0 1.52.85l11.2-6.86a1 1 0 0 0 0-1.7L9.52 4.29A1 1 0 0 0 8 5.14Z" />
                  </svg>
                </span>
              </button>
            )}
          </div>
        </motion.figure>
      </div>
      <p className="relative z-[35] mt-8 flex flex-wrap items-center justify-center gap-x-4 gap-y-3 text-[15px] text-foreground-soft">
        Want to see it on your own product?
        <a href={BOOK_CALL_URL} target="_blank" rel="noreferrer" className={btnSecondary}>
          Book a call with Rohan
        </a>
      </p>
    </div>
  );
}
