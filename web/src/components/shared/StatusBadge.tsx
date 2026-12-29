import { cn } from "../../lib/utils";

export type StatusTone = "healthy" | "warning" | "critical" | "offline" | "info";

const TONE_STYLES: Record<StatusTone, { pill: string; dot: string }> = {
  healthy: {
    pill: "border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
    dot: "bg-emerald-500",
  },
  warning: {
    pill: "border-amber-500/30 bg-amber-500/12 text-amber-800 dark:text-amber-300",
    dot: "bg-amber-500",
  },
  critical: {
    pill: "border-red-500/30 bg-red-500/12 text-red-700 dark:text-red-300",
    dot: "bg-red-500",
  },
  offline: {
    pill: "border-zinc-500/30 bg-zinc-500/12 text-zinc-700 dark:text-zinc-300",
    dot: "bg-zinc-500",
  },
  info: {
    pill: "border-blue-500/25 bg-blue-500/10 text-blue-700 dark:text-blue-300",
    dot: "bg-blue-500",
  },
};

export function toneFromState(state: string): StatusTone {
  const s = state.toLowerCase();
  if (["healthy", "online", "running", "active", "ok", "passed", "reachable", "resolved", "normal", "nominal"].includes(s)) {
    return "healthy";
  }
  if (["warning", "warn", "stale", "watch", "degraded", "restarting"].includes(s)) {
    return "warning";
  }
  if (["critical", "failed", "fail", "error", "unreachable", "exited", "dead"].includes(s)) {
    return "critical";
  }
  if (["info", "container", "backup", "system"].includes(s)) {
    return "info";
  }
  return "offline";
}

interface Props {
  label: string;
  tone?: StatusTone;
  dot?: boolean;
  className?: string;
}

export function StatusBadge({ label, tone, dot = true, className }: Props) {
  const resolved = tone ?? toneFromState(label);
  const style = TONE_STYLES[resolved];
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px] font-medium leading-tight",
        style.pill,
        className
      )}
    >
      {dot && <span className={cn("h-1.5 w-1.5 shrink-0 rounded-full", style.dot)} aria-hidden="true" />}
      <span>{label}</span>
    </span>
  );
}
