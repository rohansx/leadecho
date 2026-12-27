import { Github } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { Relay } from "@lucasmarkes/hairline/react";
import { cn } from "@/lib/utils";
import { Logo } from "./logo";
import { BOOK_CALL_URL, CONTACT_EMAIL, GITHUB_URL } from "@/lib/constants";
import { btnPrimary, btnSecondary, container } from "./buttons";
import { Reveal } from "./fx";

export function FinalCta() {
  return (
    <section className="border-t border-border">
      <div className={cn(container, "grid gap-10 py-16 sm:py-20 lg:grid-cols-[1.1fr_1fr] lg:items-center lg:gap-16 [&>*]:min-w-0")}>
        <Reveal>
          <h2 className="text-[clamp(2.5rem,5.4vw,4.2rem)] leading-[1.04] font-medium tracking-[-0.035em] text-balance">
            Someone is describing your problem in public right now.
          </h2>
          <p className="mt-6 max-w-md text-[18px] text-foreground-soft">
            Somebody will answer them today. With the right context and the right reply, it can be you.
          </p>
          <div className="mt-9 flex flex-wrap gap-3">
            <Link to="/register" className={btnPrimary}>
              Try Pro free for 7 days
            </Link>
            <a href={GITHUB_URL} target="_blank" rel="noreferrer" aria-label="Self-host from GitHub" className={btnSecondary}>
              <Github className="size-[18px]" aria-hidden="true" />
              Self-host
            </a>
          </div>
        </Reveal>
        <Reveal delay={0.1}>
          <Relay className="on-page mx-auto max-w-[440px]" play intensity={0.6} label="A path lighting up hop by hop toward one node" />
        </Reveal>
      </div>
    </section>
  );
}

const columns = [
  {
    title: "Product",
    links: [
      { label: "How it works", href: "#product" },
      { label: "Pricing", href: "#pricing" },
      { label: "Self-host", href: "#self-host" },
    ],
  },
  {
    title: "Resources",
    links: [
      { label: "Setup guide", href: `${GITHUB_URL}#readme`, external: true },
      { label: "Discussions", href: `${GITHUB_URL}/discussions`, external: true },
      { label: "FAQ", href: "#faq" },
    ],
  },
  {
    title: "Company",
    links: [
      { label: "GitHub", href: GITHUB_URL, external: true },
      { label: "Book a call", href: BOOK_CALL_URL, external: true },
      { label: "Contact", href: `mailto:${CONTACT_EMAIL}` },
      { label: "X", href: "https://x.com/rohansxd", external: true },
      { label: "LinkedIn", href: "https://www.linkedin.com/in/rohansx", external: true },
    ],
  },
];

export function MarketingFooter() {
  return (
    <footer className="mkt-veil border-t border-border">
      <div className={cn(container, "py-10")}>
        <div className="grid gap-10 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr_1fr]">
          <div>
            <Logo />
            <p className="mt-3 max-w-[16rem] text-[15px] text-muted-foreground">
              Find the people asking for what you sell, across the communities where they talk.
            </p>
          </div>
          {columns.map((c) => (
            <div key={c.title}>
              <h3 className="text-[14px] font-semibold">{c.title}</h3>
              <ul className="mt-3 space-y-2 text-[15px]">
                {c.links.map((l) => (
                  <li key={l.label}>
                    <a
                      href={l.href}
                      {...(l.external ? { target: "_blank", rel: "noreferrer" } : {})}
                      className="text-foreground-soft transition-colors hover:text-foreground"
                    >
                      {l.label}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
        <div className="mt-12 flex flex-wrap justify-between gap-4 border-t border-border pt-6 text-[13px] text-muted-foreground">
          <span>
            © 2026 LeadEcho. Released under the AGPL-3.0 license. Built by{" "}
            <a href="https://rohan.sh" className="underline hover:text-foreground">
              Rohan Sharma
            </a>
            .
          </span>
          <span className="flex gap-4">
            <Link to="/terms" className="hover:text-foreground">
              Terms
            </Link>
            <Link to="/privacy" className="hover:text-foreground">
              Privacy
            </Link>
          </span>
        </div>
      </div>
    </footer>
  );
}
