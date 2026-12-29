import { AlertTriangle, CheckCircle2, Download, Lock, ShieldCheck } from "lucide-react";
import type { AuditEntry, PaginatedResult } from "../../types";
import { Button } from "../ui/Button";
import { Pagination } from "../ui/Pagination";
import { TableSkeleton } from "../ui/Skeleton";

interface Props {
  data?: PaginatedResult<AuditEntry>;
  authEnabled: boolean;
  loading?: boolean;
  isFetching?: boolean;
  onPageChange: (page: number) => void;
}

export function AuditView({ data, authEnabled, loading, isFetching, onPageChange }: Props) {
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
              : "Enable protection in Settings or set PANEL_PASSWORD."}
          </p>
        </div>

        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="flex items-center justify-between text-xs text-[var(--fg-muted)]">
            <span>Active Guards</span>
            <ShieldCheck aria-hidden="true" className="h-4 w-4 text-emerald-500" />
          </div>
          <div className="mt-1.5 text-base font-bold">PBKDF2 · Rate Limit · CSRF</div>
          <p className="mt-1 text-xs text-[var(--fg-muted)]">
            Persistent hashed sessions, 5-attempt lockout, Origin checks on all mutations.
          </p>
        </div>

        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="text-xs text-[var(--fg-muted)]">Audit Records</div>
          <div className="mt-1.5 font-mono text-2xl font-semibold tracking-tight tabular-nums">{total}</div>
          <p className="mt-1 text-xs text-[var(--fg-muted)]">
            Rolling log of the latest 200 sensitive actions.
          </p>
        </div>
      </div>

      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold">Sensitive Action Audit Log</h2>
          <div className="flex items-center gap-1.5">
            <Button asChild variant="secondary" size="sm">
              <a href="/api/audit/export?format=csv">
                <Download aria-hidden="true" className="h-3.5 w-3.5" />
                CSV
              </a>
            </Button>
            <Button asChild variant="secondary" size="sm">
              <a href="/api/audit/export?format=json">
                <Download aria-hidden="true" className="h-3.5 w-3.5" />
                JSON
              </a>
            </Button>
          </div>
        </div>

        {loading ? (
          <TableSkeleton rows={6} />
        ) : entries.length === 0 ? (
          <p className="py-6 text-center text-sm text-[var(--fg-muted)]">
            No audit events recorded yet (sign-in, manual backup, schedule edits, container restarts).
          </p>
        ) : (
          <div tabIndex={0} role="region" aria-label="Audit trail table" className={`overflow-x-auto transition-opacity ${isFetching ? "opacity-75" : "opacity-100"}`}>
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
