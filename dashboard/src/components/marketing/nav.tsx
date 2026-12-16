import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Github, Moon, Sun } from "lucide-react";
import { useTheme } from "@/providers/theme-provider";
import { cn } from "@/lib/utils";
import { Logo } from "./logo";
import { BOOK_CALL_URL, GITHUB_URL } from "@/lib/constants";
import { container } from "./buttons";

const links = [
  { href: "#product", label: "Product" },
  { href: "#pricing", label: "Pricing" },
  { href: "#self-host", label: "Self-host" },
  { href: "#faq", label: "FAQ" },
];

export function MarketingNav() {
  const { theme, toggleTheme } = useTheme();
  const [scrolled, setScrolled] = useState(false);

  useEffect(() => {
    const on = () => setScrolled(window.scrollY > 8);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);

  const link = "rounded-full px-3 py-1.5 text-[15px] text-foreground-soft transition-colors hover:bg-accent hover:text-foreground";
  const icon = "flex size-9 cursor-pointer items-center justify-center rounded-full text-foreground-soft transition-colors hover:bg-accent hover:text-foreground";

  return (
    <header className="sticky top-0 z-40 pt-3">
      <div className={container}>
        {/* Bare over the hero, a floating pane of glass once the page scrolls. */}
        <div
          className={cn(
            "mkt-nav -mx-3 flex h-14 items-center gap-4 rounded-full border px-3 transition-[background-color,border-color,box-shadow] duration-300 sm:-mx-4 sm:px-4",
            scrolled ? "is-scrolled shadow-[0_12px_32px_-16px_rgba(0,0,0,0.35)]" : "border-transparent",
          )}
        >
          <Logo />
          <nav className="hidden items-center md:flex">
            {links.map((l) => (
              <a key={l.href} href={l.href} className={link}>
                {l.label}
              </a>
            ))}
            <a href={BOOK_CALL_URL} target="_blank" rel="noreferrer" className={link}>
              Book a call
            </a>
          </nav>
          <div className="ml-auto flex items-center gap-1">
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noreferrer"
              aria-label="LeadEcho is open source: view it on GitHub"
              className="flex h-9 items-center gap-2 rounded-full border border-border px-2.5 text-[14px] text-foreground-soft transition-colors hover:bg-accent hover:text-foreground lg:px-3"
            >
              <Github className="size-[18px]" />
              <span className="hidden lg:inline">Open source</span>
            </a>
            <button
              onClick={toggleTheme}
              aria-label={theme === "dark" ? "Switch to light theme" : "Switch to dark theme"}
              className={icon}
            >
              {theme === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
            </button>
            <Link to="/login" className={cn(link, "hidden sm:inline-flex")}>
              Sign in
            </Link>
            <Link to="/register" className="ml-1 inline-flex h-9 items-center rounded-full bg-primary-bg px-4 text-[14px] font-semibold text-primary-fg transition-opacity hover:opacity-90">
              Start free trial
            </Link>
          </div>
        </div>
      </div>
    </header>
  );
}
