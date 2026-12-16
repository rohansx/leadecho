import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronsUpDown, Compass, LogOut, Moon, Settings, Sun, UserRound } from "lucide-react";
import { startTour } from "@/lib/tour";
import { useAuth } from "@/lib/auth";
import { useTheme } from "@/providers/theme-provider";
import { cn } from "@/lib/utils";

function initialsOf(name: string | undefined): string {
  const parts = (name ?? "").trim().split(/\s+/).filter(Boolean);
  return parts.length ? parts.map((w) => w[0]).join("").toUpperCase().slice(0, 2) : "U";
}

const itemClass =
  "flex h-8 w-full cursor-pointer items-center gap-2 rounded-md px-2 text-[13px] text-foreground-soft hover:bg-accent hover:text-foreground";

/** Bottom of the sidebar: who is signed in, and the account actions. */
export function AccountMenu({ onNavigate }: { onNavigate?: () => void }) {
  const { user, logout } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent) {
        if (e.key !== "Escape") return;
        setOpen(false);
        trigger.current?.focus(); // back to the button that opened it
      } else if (!ref.current?.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
    };
  }, [open]);

  const go = () => {
    setOpen(false);
    onNavigate?.();
  };

  return (
    <div ref={ref} className="relative border-t border-border p-2.5">
      {open && (
        <div id="account-menu" className="absolute inset-x-2.5 bottom-full z-20 mb-1 rounded-lg border border-border bg-card p-1 shadow-lg">
          <Link to="/settings" search={{ tab: "account" }} onClick={go} className={itemClass}>
            <UserRound className="h-4 w-4" /> Account
          </Link>
          <Link to="/settings" onClick={go} className={itemClass}>
            <Settings className="h-4 w-4" /> Settings
          </Link>
          <button
            type="button"
            onClick={() => {
              go();
              // After the menu closes, so the tour can spotlight the sidebar.
              setTimeout(startTour, 150);
            }}
            className={itemClass}
          >
            <Compass className="h-4 w-4" /> Take the tour
          </button>
          <button type="button" onClick={toggleTheme} className={itemClass}>
            {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            {theme === "dark" ? "Light mode" : "Dark mode"}
          </button>
          <div className="my-1 h-px bg-border" />
          <button type="button" onClick={() => void logout()} className={itemClass}>
            <LogOut className="h-4 w-4" /> Log out
          </button>
        </div>
      )}
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        ref={trigger}
        data-tour="account"
        aria-expanded={open}
        aria-controls="account-menu"
        className={cn("flex w-full cursor-pointer items-center gap-2.5 rounded-md p-1.5 text-left hover:bg-accent", open && "bg-accent")}
      >
        <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-accent-soft text-[11px] font-medium text-primary-ink">
          {initialsOf(user?.name)}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[13px] font-medium">{user?.name || "Account"}</span>
          <span className="block truncate text-[11px] text-muted-foreground">{user?.email}</span>
        </span>
        <ChevronsUpDown className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
      </button>
    </div>
  );
}
