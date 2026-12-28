import { useMemo, useState } from "react";
import {
  AlertTriangle,
  ArrowUpRight,
  Bell,
  CheckCircle2,
  Download,
  History,
  Send,
  Settings,
  Shield,
} from "lucide-react";
import { toast } from "sonner";
import type {
  AlertsReport,
  AuditEntry,
  NavTab,
  PaginatedResult,
  TelegramConfigStatus,
  TelegramLogEntry,
} from "../../types";
import { Button } from "../ui/Button";
import { Pagination } from "../ui/Pagination";
import { TableSkeleton } from "../ui/Skeleton";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";
import { MetricCard } from "../shared/MetricCard";
import { StatusBadge } from "../shared/StatusBadge";

type EventFilter = "all" | "firing" | "warning" | "resolved";
type AlertScope = "node" | "all";

const FILTER_TABS: TabItem<EventFilter>[] = [
  { value: "all", label: "All" },
  { value: "firing", label: "Firing" },
  { value: "warning", label: "Warning" },
  { value: "resolved", label: "History" },
];

const SCOPE_TABS: TabItem<AlertScope>[] = [
  { value: "node", label: "Active Node" },
  { value: "all", label: "All Nodes" },
];

interface Props {
  activeNodeId: string;
  activeNodeName: string;
  alerts?: AlertsReport;
  notifications?: PaginatedResult<TelegramLogEntry>;
  notifLoading?: boolean;
  notifFetching?: boolean;
  onNotifPageChange: (page: number) => void;
  audit?: PaginatedResult<AuditEntry>;
  telegramConfig?: TelegramConfigStatus;
  onAckAlert: (key: string, ack: boolean) => void;
  onRefresh: () => void;
  onNavigate: (tab: NavTab) => void;
}

export function AlertsView({
  activeNodeId,
  activeNodeName,
  alerts,
  notifications,
  notifLoading,
  notifFetching,
  onNotifPageChange,
  audit,
  telegramConfig,
  onAckAlert,
  onRefresh,
  onNavigate,
}: Props) {
  const [filter, setFilter] = useState<EventFilter>("all");
  const [scope, setScope] = useState<AlertScope>("node");
  const [sendingTest, setSendingTest] = useState(false);

  const allActiveAlerts = alerts?.active ?? [];
  const activeAlerts = useMemo(
    () =>
      scope === "all"
        ? allActiveAlerts
        : allActiveAlerts.filter((a) => !a.node_id || a.node_id === activeNodeId),
    [allActiveAlerts, scope, activeNodeId]
  );
  const rules = alerts?.rules ?? [];
  const notifItems = notifications?.items ?? [];
  const auditItems = audit?.items ?? [];
  const scopedUnacked = activeAlerts.filter((a) => !a.acknowledged).length;
  const scopedCritical = activeAlerts.filter((a) => a.severity === "critical").length;

  const filteredActive = useMemo(() => {
    if (filter === "resolved") return [];
    if (filter === "warning") return activeAlerts.filter((a) => a.severity === "warning" || a.severity === "critical");
    return activeAlerts;
  }, [activeAlerts, filter]);

  const filteredNotifs = useMemo(() => {
    if (filter === "firing") return [];
    if (filter === "warning") {
      return notifItems.filter((n) => n.type === "alert" || n.status !== "ok");
    }
    return notifItems;
  }, [notifItems, filter]);

  const sendTestTelegram = async () => {
    setSendingTest(true);
    try {
      const res = await fetch("/api/notifications/test", { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to send test alert");
      toast.success("Test notification sent to Telegram.");
      onRefresh();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSendingTest(false);
    }
  };

  const enabledRulesCount = rules.filter((r) => r.enabled).length;

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          label="Active Alerts"
          value={String(scopedUnacked)}
          icon={<AlertTriangle aria-hidden="true" className="h-4 w-4 text-amber-500" />}
          badge={
            <StatusBadge
              label={scopedUnacked > 0 ? "Action Needed" : "All Clear"}
              tone={scopedUnacked > 0 ? "warning" : "healthy"}
            />
          }
          sub={`${scope === "node" ? activeNodeName : "All nodes"} · ${activeAlerts.length} firing`}
        />
        <MetricCard
          label="Critical Incidents"
          value={String(scopedCritical)}
          icon={<CheckCircle2 aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
          badge={
            <StatusBadge
              label={scopedCritical === 0 ? "Nominal" : "Critical"}
              tone={scopedCritical === 0 ? "healthy" : "critical"}
              dot={false}
            />
          }
          sub="Mounts, SMART sectors & offline nodes"
        />
        <MetricCard
          label="Logged Events"
          value={String((notifications?.total ?? 0) + (audit?.total ?? 0))}
          icon={<History aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          sub={`${notifications?.total ?? 0} notifications · ${audit?.total ?? 0} audit records`}
        />
        <MetricCard
          label="Routing Channel"
          value={telegramConfig?.configured ? "Telegram" : "Local Only"}
          icon={<Bell aria-hidden="true" className="h-4 w-4" />}
          badge={
            <StatusBadge
              label={telegramConfig?.configured ? "Active" : "Not Set"}
              tone={telegramConfig?.configured ? "healthy" : "warning"}
            />
          }
          sub={`${enabledRulesCount} watchdog rules enabled`}
        />
      </div>

      {/* Event & Alert Timeline */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold text-[var(--fg)]">Event &amp; Alert Timeline</h2>
            <span className="font-mono text-xs text-[var(--fg-muted)]">Watchdog &amp; Telegram Log</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <AnimatedTabs
              items={SCOPE_TABS}
              value={scope}
              onChange={setScope}
              variant="pill"
              size="sm"
              ariaLabel="Filter alerts scope"
            />
            <AnimatedTabs
              items={FILTER_TABS}
              value={filter}
              onChange={setFilter}
              variant="pill"
              size="sm"
              ariaLabel="Filter alerts and events"
            />
            <Button asChild variant="secondary" size="sm">
              <a href="/api/notifications/export?format=csv">
                <Download aria-hidden="true" className="h-3.5 w-3.5" />
                CSV
              </a>
            </Button>
            <Button variant="secondary" size="sm" disabled={sendingTest} onClick={sendTestTelegram}>
              <Send aria-hidden="true" className="h-3.5 w-3.5" />
              {sendingTest ? "Sending..." : "Test"}
            </Button>
          </div>
        </div>

        <div className="space-y-2.5">
          {filteredActive.map((a) => (
            <div
              key={a.key}
              className={`flex flex-wrap items-center justify-between gap-3 rounded-xl border p-3.5 ${
                a.acknowledged
                  ? "border-[var(--border)] bg-[var(--surface-elevated)]/40 opacity-80"
                  : a.severity === "critical"
                  ? "border-red-500/35 bg-red-500/8"
                  : "border-amber-500/35 bg-amber-500/8"
              }`}
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <StatusBadge
                    label={a.acknowledged ? "Acknowledged" : a.severity}
                    tone={a.acknowledged ? "offline" : a.severity === "critical" ? "critical" : "warning"}
                  />
                  <span className="text-xs font-semibold text-[var(--fg)]">{a.title}</span>
                  <span className="font-mono text-[11px] text-[var(--fg-muted)]">{a.source}</span>
                </div>
                <p className="mt-1 text-xs text-[var(--fg-muted)]">{a.message}</p>
              </div>
              <div className="flex shrink-0 items-center gap-2.5">
                <span className="font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                  {new Date(a.triggered_at).toLocaleTimeString("en-GB")}
                </span>
                <Button
                  variant={a.acknowledged ? "ghost" : "secondary"}
                  size="sm"
                  onClick={() => onAckAlert(a.key, !a.acknowledged)}
                >
                  {a.acknowledged ? "Unacknowledge" : "Acknowledge"}
                </Button>
              </div>
            </div>
          ))}

          {notifLoading ? (
            <TableSkeleton rows={4} />
          ) : (
            <div className={`space-y-2 transition-opacity ${notifFetching ? "opacity-75" : "opacity-100"}`}>
              {filteredNotifs.map((n, i) => (
                <div
                  key={`${n.time}-${i}`}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)]/50 px-3.5 py-2.5 text-xs"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <StatusBadge
                        label={n.type === "recovery" ? "Resolved" : n.type}
                        tone={
                          n.type === "recovery" || n.status === "ok"
                            ? "healthy"
                            : n.status === "warn"
                            ? "warning"
                            : "critical"
                        }
                      />
                      <span className="text-[var(--fg)]">{n.message}</span>
                    </div>
                  </div>
                  <span className="shrink-0 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                    {n.time}
                  </span>
                </div>
              ))}
            </div>
          )}

          {filteredActive.length === 0 && filteredNotifs.length === 0 && !notifLoading && (
            <p className="py-6 text-center text-xs text-[var(--fg-muted)]">
              No matching alerts or notification events for this filter.
            </p>
          )}
        </div>

        {notifications && filter !== "firing" && (
          <Pagination
            page={notifications.page}
            totalPages={notifications.total_pages}
            total={notifications.total}
            isFetching={notifFetching}
            onPageChange={onNotifPageChange}
          />
        )}
      </section>

      {/* Active Alert Rules */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold text-[var(--fg)]">Active Alert Rules</h2>
            <span className="font-mono text-xs text-[var(--fg-muted)]">
              {enabledRulesCount} of {rules.length} enabled
            </span>
          </div>
          <Button variant="secondary" size="sm" onClick={() => onNavigate("settings")}>
            <Settings aria-hidden="true" className="h-3.5 w-3.5" />
            Tune Thresholds
          </Button>
        </div>
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
          {rules.map((r) => (
            <div
              key={r.key}
              className="flex items-center justify-between gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/50 px-3 py-2.5"
            >
              <div className="min-w-0">
                <div className="truncate text-xs font-medium text-[var(--fg)]">{r.name}</div>
                <div className="truncate font-mono text-[11px] text-[var(--fg-muted)]">{r.condition}</div>
              </div>
              <StatusBadge
                label={!r.enabled ? "Off" : r.firing ? "Firing" : "Normal"}
                tone={!r.enabled ? "offline" : r.firing ? "warning" : "healthy"}
                dot={r.firing}
              />
            </div>
          ))}
        </div>
      </section>

      {/* Security Audit Preview */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex items-center justify-between gap-2">
          <h2 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
            <Shield aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            Recent Security Audit Events
          </h2>
          <Button variant="secondary" size="sm" onClick={() => onNavigate("audit")}>
            Full Audit Log
            <ArrowUpRight aria-hidden="true" className="h-3.5 w-3.5" />
          </Button>
        </div>
        {auditItems.length === 0 ? (
          <p className="text-xs text-[var(--fg-muted)]">No sensitive actions recorded yet.</p>
        ) : (
          <div className="divide-y divide-[var(--border)] text-xs">
            {auditItems.slice(0, 4).map((e, i) => (
              <div key={`${e.time}-${i}`} className="flex flex-wrap items-center justify-between gap-2 py-2 first:pt-0 last:pb-0">
                <div className="flex items-center gap-2">
                  <StatusBadge label={e.status} tone={e.status === "ok" ? "healthy" : e.status === "warn" ? "warning" : "critical"} dot={false} />
                  <span className="font-mono font-medium text-[var(--fg)]">{e.action}</span>
                  <span className="text-[var(--fg-muted)]">{e.details}</span>
                </div>
                <span className="font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                  {e.time} · {e.ip}
                </span>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
