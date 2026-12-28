import type { ReactNode } from "react";
import { cn } from "../../lib/utils";
import type { StatusTone } from "./StatusBadge";

interface Props {
  label: string;
  value: string;
  sub?: ReactNode;
  icon?: ReactNode;
  badge?: ReactNode;
  percent?: number;
  tone?: StatusTone;
  className?: string;
}

export function MetricCard({
  label,
  value,
  sub,
  icon,
  badge,
  percent,
  tone,
  className,
}: Props) {
  const barColor =
    tone === "critical" || (percent !== undefined && percent >= 85)
      ? "bg-red-500"
      : tone === "warning" || (percent !== undefined && percent >= 70)
      ? "bg-amber-500"
      : tone === "healthy"
      ? "bg-emerald-500"
      : "bg-[var(--accent)]";

  return (
    <div
      className={cn(
        "rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 transition-colors duration-120 hover:border-[var(--border-strong)]",
        className
      )}
    >
      <div className="flex items-center justify-between gap-2 text-xs font-medium text-[var(--fg-muted)]">
        <span className="truncate">{label}</span>
        {icon && <span className="shrink-0 text-[var(--fg-muted)]">{icon}</span>}
      </div>

      <div className="mt-2 flex flex-wrap items-baseline justify-between gap-2">
        <div className="font-mono text-2xl font-semibold tracking-tight text-[var(--fg)] tabular-nums">
          {value}
        </div>
        {badge}
      </div>

      {percent !== undefined && (
        <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
          <div
            className={cn("h-full rounded-full transition-[width] duration-200", barColor)}
            style={{ width: `${Math.min(Math.max(percent, 2), 100)}%` }}
          />
        </div>
      )}

      {sub && (
        <div className="mt-2 truncate text-xs text-[var(--fg-muted)] tabular-nums">{sub}</div>
      )}
    </div>
  );
}
