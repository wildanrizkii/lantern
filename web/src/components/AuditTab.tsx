import { AlertTriangle, CheckCircle2, Lock, ShieldCheck } from "lucide-react";
import type { AuditEntry, PaginatedResult } from "../types";
import { Pagination } from "./ui/Pagination";
import { TableSkeleton } from "./ui/Skeleton";

interface Props {
  data?: PaginatedResult<AuditEntry>;
  authEnabled: boolean;
  loading?: boolean;
  isFetching?: boolean;
  onPageChange: (page: number) => void;
}

export function AuditTab({ data, authEnabled, loading, isFetching, onPageChange }: Props) {
  const entries = data?.items ?? [];
  const total = data?.total ?? 0;

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="flex items-center justify-between text-xs text-[var(--fg-muted)]">
            <span>Panel Authentication</span>
            <Lock aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="mt-1.5 text-base font-bold">
            {authEnabled ? "Enabled (Password/PIN)" : "Disabled (LAN Only)"}
          </div>
          <p className="mt-1 text-xs text-[var(--fg-muted)]">
            {authEnabled
              ? "All /api/* endpoints require an HttpOnly session cookie."
              : "Set PANEL_PASSWORD in the systemd environment file to enable sign-in."}
          </p>
        </div>

        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="flex items-center justify-between text-xs text-[var(--fg-muted)]">
            <span>Active Guards</span>
            <ShieldCheck aria-hidden="true" className="h-4 w-4 text-emerald-500" />
          </div>
          <div className="mt-1.5 text-base font-bold">Rate Limit · CSRF · CSP</div>
          <p className="mt-1 text-xs text-[var(--fg-muted)]">
            5 failed attempts / 5 min lockout, Origin check, path &amp; container validation.
          </p>
        </div>

        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="text-xs text-[var(--fg-muted)]">Audit Records</div>
          <div className="mt-1.5 text-2xl font-bold tabular-nums">{total}</div>
          <p className="mt-1 text-xs text-[var(--fg-muted)]">
            Rolling log of the latest 200 sensitive actions.
          </p>
        </div>
      </div>

      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <h2 className="mb-3 text-sm font-semibold">Sensitive Action Audit Log</h2>
        {loading ? (
          <TableSkeleton rows={6} />
        ) : entries.length === 0 ? (
          <p className="py-6 text-center text-sm text-[var(--fg-muted)]">
            No audit events recorded yet (sign-in, manual backup, schedule edits, container restarts).
          </p>
        ) : (
          <div className={`overflow-x-auto transition-opacity ${isFetching ? "opacity-75" : "opacity-100"}`}>
            <table className="w-full min-w-[600px] border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border)] text-[var(--fg-muted)]">
                  <th className="py-2 pr-3 font-medium">Timestamp</th>
                  <th className="py-2 pr-3 font-medium">Action</th>
                  <th className="py-2 pr-3 font-medium">Status</th>
                  <th className="py-2 pr-3 font-medium">Client IP</th>
                  <th className="py-2 font-medium">Details</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {entries.map((e, idx) => (
                  <tr key={`${e.time}-${e.action}-${idx}`}>
                    <td className="py-2 pr-3 font-mono text-[var(--fg-muted)] tabular-nums">{e.time}</td>
                    <td className="py-2 pr-3 font-mono font-medium">{e.action}</td>
                    <td className="py-2 pr-3">
                      <span
                        className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium uppercase ${
                          e.status === "ok"
                            ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                            : e.status === "warn"
                            ? "bg-amber-500/15 text-amber-800 dark:text-amber-300"
                            : "bg-rose-500/15 text-rose-700 dark:text-rose-300"
                        }`}
                      >
                        {e.status === "ok" ? <CheckCircle2 aria-hidden="true" className="h-3 w-3" /> : <AlertTriangle aria-hidden="true" className="h-3 w-3" />}
                        {e.status}
                      </span>
                    </td>
                    <td className="py-2 pr-3 font-mono tabular-nums">{e.ip}</td>
                    <td className="py-2 text-[var(--fg-muted)]">{e.details}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {data && (
          <Pagination
            page={data.page}
            totalPages={data.total_pages}
            total={data.total}
            isFetching={isFetching}
            onPageChange={onPageChange}
          />
        )}
      </section>
    </div>
  );
}
