import { useEffect, useMemo, useState } from "react";
import {
  AlertTriangle,
  Bell,
  CalendarClock,
  CheckCircle2,
  Database,
  Download,
  HardDrive,
  Play,
  Search,
  Send,
  Settings2,
  ShieldCheck,
  Terminal,
  Trash2,
  TrendingUp,
} from "lucide-react";
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { toast } from "sonner";
import type { BackupFile, BackupReport, PaginatedResult, TelegramLogEntry } from "../types";
import { formatBytes } from "../types";
import { AnimatedTabs, type TabItem } from "./ui/Tabs";
import { Button } from "./ui/Button";
import { Dialog, DialogContent } from "./ui/Dialog";
import { Input } from "./ui/Input";
import { Pagination } from "./ui/Pagination";
import { TableSkeleton } from "./ui/Skeleton";

type TierFilter = "all" | "daily" | "weekly";

const TIER_ITEMS: TabItem<TierFilter>[] = [
  { value: "all", label: "All" },
  { value: "daily", label: "Daily" },
  { value: "weekly", label: "Weekly" },
];

interface Props {
  backups: BackupReport;
  notifications?: PaginatedResult<TelegramLogEntry>;
  notifLoading?: boolean;
  notifFetching?: boolean;
  authEnabled?: boolean;
  onNotifPageChange: (page: number) => void;
  hddFreeBytes: number;
  isTriggering: boolean;
  onRunNow: () => void;
  onOpenSettings: () => void;
  onConfigSaved: () => void;
}

const PRESETS = [
  { label: "1× daily (02:00)", value: "*-*-* 02:00:00" },
  { label: "2× daily (02:00, 14:00)", value: "*-*-* 02,14:00:00" },
  { label: "3× daily (00:00, 12:00, 18:00)", value: "*-*-* 00,12,18:00:00" },
  { label: "Every 6 hours", value: "*-*-* 00/6:00:00" },
];

export function BackupsTab({
  backups,
  notifications,
  notifLoading,
  notifFetching,
  authEnabled = false,
  onNotifPageChange,
  hddFreeBytes,
  isTriggering,
  onRunNow,
  onOpenSettings,
  onConfigSaved,
}: Props) {
  const notifItems = notifications?.items ?? [];
  const [tier, setTier] = useState<TierFilter>("all");
  const [search, setSearch] = useState("");
  const [showConfig, setShowConfig] = useState(false);
  const [onCalendar, setOnCalendar] = useState(backups.on_calendar || "*-*-* 00,12,18:00:00");
  const [dailyKeep, setDailyKeep] = useState(backups.daily_keep_days || 30);
  const [weeklyKeep, setWeeklyKeep] = useState(backups.weekly_keep_days || 84);
  const [configPw, setConfigPw] = useState("");
  const [saving, setSaving] = useState(false);
  const [sendingTest, setSendingTest] = useState(false);
  const [verifyingKey, setVerifyingKey] = useState<string | null>(null);
  const [confirmRunOpen, setConfirmRunOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<BackupFile | null>(null);
  const [deletePw, setDeletePw] = useState("");
  const [deleting, setDeleting] = useState(false);

  const sendTestTelegram = async () => {
    setSendingTest(true);
    try {
      const res = await fetch("/api/notifications/test", { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to send test message");
      toast.success("Test notification sent to Telegram.");
      onConfigSaved();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSendingTest(false);
    }
  };

  useEffect(() => {
    setOnCalendar(backups.on_calendar || "*-*-* 00,12,18:00:00");
    setDailyKeep(backups.daily_keep_days || 30);
    setWeeklyKeep(backups.weekly_keep_days || 84);
  }, [backups.on_calendar, backups.daily_keep_days, backups.weekly_keep_days]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return backups.files.filter((f) => {
      if (tier !== "all" && f.tier !== tier) return false;
      if (!q) return true;
      return f.name.toLowerCase().includes(q) || f.tier.toLowerCase().includes(q);
    });
  }, [backups.files, tier, search]);

  const runway = useMemo(() => {
    if (backups.files.length === 0 || hddFreeBytes <= 0) {
      return { avgBytes: 0, perDayBytes: 0, daysLeft: 0 };
    }
    const avgBytes = backups.total_size_b / backups.files.length;
    const runsPerDay =
      backups.on_calendar.includes("00,12,18")
        ? 3
        : backups.on_calendar.includes("00/6")
        ? 4
        : backups.on_calendar.includes(",")
        ? backups.on_calendar.split(",").length
        : 1;
    const perDayBytes = avgBytes * runsPerDay;
    const daysLeft = perDayBytes > 0 ? Math.floor(hddFreeBytes / perDayBytes) : 0;
    return { avgBytes, perDayBytes, daysLeft };
  }, [backups.files.length, backups.total_size_b, backups.on_calendar, hddFreeBytes]);

  const saveConfig = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const res = await fetch("/api/backups/config", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          on_calendar: onCalendar,
          daily_keep_days: Number(dailyKeep),
          weekly_keep_days: Number(weeklyKeep),
          password: configPw,
        }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to save configuration");
      toast.success("Backup schedule and retention updated.");
      setConfigPw("");
      setShowConfig(false);
      onConfigSaved();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const verifyFile = async (fTier: "daily" | "weekly", fName: string) => {
    const key = `${fTier}:${fName}`;
    setVerifyingKey(key);
    try {
      const res = await fetch("/api/backups/verify", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ tier: fTier, file: fName }),
      });
      const body = await res.json();
      if (!res.ok || !body.ok) {
        toast.error(body.message || "Integrity check failed");
      } else {
        toast.success(body.message || "Archive is valid.");
      }
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setVerifyingKey(null);
    }
  };

  const confirmDelete = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      const res = await fetch("/api/backups/file", {
        method: "DELETE",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          tier: deleteTarget.tier,
          file: deleteTarget.name,
          password: deletePw,
        }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to delete backup archive");
      toast.success(`Deleted ${deleteTarget.name}.`);
      setDeleteTarget(null);
      setDeletePw("");
      onConfigSaved();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setDeleting(false);
    }
  };

  const ageLabel =
    backups.last_backup_age_hours >= 0 ? `${backups.last_backup_age_hours}h ago` : "none";

  return (
    <div className="space-y-4">
      {backups.backup_stale && (
        <div className="flex items-center gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-xs text-amber-800 dark:text-amber-200">
          <AlertTriangle aria-hidden="true" className="h-4 w-4 shrink-0" />
          <span>
            {backups.last_backup_age_hours < 0
              ? "No daily backup archive was found yet."
              : `Latest daily backup is ${backups.last_backup_age_hours}h old (>26h threshold). Check the backup timer and VPS connectivity.`}
          </span>
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <Database aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-base font-semibold">
              PostgreSQL Backup <span className="font-mono text-[var(--fg-muted)]">{backups.db_name}</span>
            </h2>
            <span
              className={`rounded-md px-2 py-0.5 text-xs font-semibold ${
                backups.timer_active
                  ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                  : "bg-amber-500/15 text-amber-800 dark:text-amber-300"
              }`}
            >
              Timer {backups.timer_active ? "Active" : "Inactive"}
            </span>
            <span
              className={`rounded-md px-2 py-0.5 text-xs font-semibold tabular-nums ${
                backups.backup_stale
                  ? "bg-amber-500/15 text-amber-800 dark:text-amber-300"
                  : "bg-teal-500/15 text-teal-700 dark:text-teal-300"
              }`}
            >
              Last: {ageLabel}
            </span>
            {backups.vps_check && (
              <span
                className={`rounded-md px-2 py-0.5 text-xs font-semibold tabular-nums ${
                  backups.vps_check.reachable
                    ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                    : "bg-rose-500/15 text-rose-700 dark:text-rose-300"
                }`}
                title={backups.vps_check.error || backups.vps_check.host}
              >
                {backups.vps_check.reachable
                  ? `VPS OK · ${backups.vps_check.latency_ms} ms`
                  : "VPS Unreachable"}
              </span>
            )}
          </div>
          <p className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-[var(--fg-muted)]">
            <span className="inline-flex items-center gap-1">
              <CalendarClock aria-hidden="true" className="h-3.5 w-3.5" />
              Schedule: {backups.schedule_label}
            </span>
            <span>Next run: {backups.next_run || "-"}</span>
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button variant="secondary" onClick={() => setShowConfig((v) => !v)}>
            <Settings2 aria-hidden="true" className="h-4 w-4" />
            Edit Schedule
          </Button>
          <Button variant="primary" onClick={() => setConfirmRunOpen(true)} disabled={isTriggering || !backups.hdd_mounted}>
            <Play aria-hidden="true" className="h-4 w-4" />
            {isTriggering ? "Starting..." : "Run Backup"}
          </Button>
        </div>
      </div>

      {showConfig && (
        <form onSubmit={saveConfig} className="space-y-3 rounded-xl border border-[var(--accent)]/40 bg-[var(--surface)] p-4">
          <h3 className="text-sm font-semibold">Timer Schedule &amp; Retention</h3>
          <div className="flex flex-wrap gap-1.5">
            {PRESETS.map((p) => (
              <Button
                key={p.value}
                variant={onCalendar === p.value ? "secondary" : "ghost"}
                size="sm"
                onClick={() => setOnCalendar(p.value)}
                className={
                  onCalendar === p.value
                    ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]"
                    : "border border-[var(--border)]"
                }
              >
                {p.label}
              </Button>
            ))}
          </div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <label className="block text-xs">
              <span className="mb-1 block text-[var(--fg-muted)]">OnCalendar</span>
              <Input
                type="text"
                value={onCalendar}
                onChange={(e) => setOnCalendar(e.target.value)}
                className="font-mono"
              />
            </label>
            <label className="block text-xs">
              <span className="mb-1 block text-[var(--fg-muted)]">Daily Retention (days)</span>
              <Input
                type="number"
                min={1}
                max={365}
                value={dailyKeep}
                onChange={(e) => setDailyKeep(Number(e.target.value))}
              />
            </label>
            <label className="block text-xs">
              <span className="mb-1 block text-[var(--fg-muted)]">Weekly Retention (days)</span>
              <Input
                type="number"
                min={1}
                max={365}
                value={weeklyKeep}
                onChange={(e) => setWeeklyKeep(Number(e.target.value))}
              />
            </label>
          </div>
          {authEnabled && (
            <label className="block max-w-xs text-xs">
              <span className="mb-1 block text-[var(--fg-muted)]">Confirm Password / PIN</span>
              <Input
                type="password"
                value={configPw}
                onChange={(e) => setConfigPw(e.target.value)}
                placeholder="Enter password / PIN"
                required
              />
            </label>
          )}
          <div className="flex justify-end gap-2">
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setConfigPw("");
                setShowConfig(false);
              }}
            >
              Cancel
            </Button>
            <Button type="submit" variant="primary" size="sm" disabled={saving || (authEnabled && !configPw)}>
              {saving ? "Saving..." : "Save & Apply"}
            </Button>
          </div>
        </form>
      )}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <SummaryTile label="Total Size" value={formatBytes(backups.total_size_b)} note={`Avg ${formatBytes(runway.avgBytes)}/file`} />
        <SummaryTile label="Daily Files" value={`${backups.daily_count}`} note={`${backups.daily_keep_days} days retention`} />
        <SummaryTile label="Weekly Files" value={`${backups.weekly_count}`} note={`${backups.weekly_keep_days} days retention`} />
        <SummaryTile
          label="Estimated Disk Runway"
          value={
            runway.daysLeft > 730
              ? `>${Math.floor(runway.daysLeft / 365)} yr`
              : runway.daysLeft > 0
              ? `${runway.daysLeft} days`
              : "-"
          }
          note={`~${formatBytes(runway.perDayBytes)}/day · free ${formatBytes(hddFreeBytes)}`}
          icon={<HardDrive aria-hidden="true" className="h-3.5 w-3.5 text-[var(--accent)]" />}
        />
      </div>

      {(backups.trend ?? []).length > 0 && (
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <h3 className="mb-3 flex items-center gap-2 text-sm font-semibold">
            <TrendingUp aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            Backup Size Trend <span className="font-mono text-xs text-[var(--fg-muted)]">({backups.db_name}, MB)</span>
          </h3>
          <div className="h-48 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={backups.trend} margin={{ top: 6, right: 12, left: -16, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
                <XAxis dataKey="time" tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <YAxis domain={["auto", "auto"]} tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <Tooltip contentStyle={{ backgroundColor: "var(--surface)", borderColor: "var(--border)", borderRadius: 8, fontSize: 12 }} />
                <Line
                  type="monotone"
                  dataKey="size_mb"
                  name="Size (MB)"
                  stroke="#60a5fa"
                  strokeWidth={2}
                  dot={{ r: 3.5, fill: "#60a5fa" }}
                  activeDot={{ r: 5 }}
                />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </section>
      )}

      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold">
            Backup Archives <span className="font-normal text-[var(--fg-muted)]">({filtered.length})</span>
          </h3>
          <div className="flex flex-wrap items-center gap-2">
            <div className="w-52">
              <Input
                type="search"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Search date or filename..."
                icon={<Search className="h-3.5 w-3.5" />}
              />
            </div>
            <AnimatedTabs
              items={TIER_ITEMS}
              value={tier}
              onChange={setTier}
              variant="pill"
              size="sm"
              ariaLabel="Backup tier filter"
            />
          </div>
        </div>

        {filtered.length === 0 ? (
          <p className="py-6 text-center text-sm text-[var(--fg-muted)]">
            {search ? "No backup files match your search." : "No backup files in this tier yet."}
          </p>
        ) : (
          <div tabIndex={0} role="region" aria-label="Backup archives table" className="overflow-x-auto">
            <table className="w-full min-w-[680px] border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border)] text-[var(--fg-muted)]">
                  <th className="py-2 pr-3 font-medium">Filename</th>
                  <th className="py-2 pr-3 font-medium">Tier</th>
                  <th className="py-2 pr-3 font-medium">Size</th>
                  <th className="py-2 pr-3 font-medium">Created</th>
                  <th className="py-2 text-right font-medium">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {filtered.map((f) => {
                  const vKey = `${f.tier}:${f.name}`;
                  return (
                    <tr key={vKey}>
                      <td className="py-2.5 pr-3 font-mono font-medium">{f.name}</td>
                      <td className="py-2.5 pr-3">
                        <span
                          className={`rounded px-1.5 py-0.5 text-[11px] font-medium ${
                            f.tier === "weekly"
                              ? "bg-blue-500/15 text-blue-700 dark:text-blue-300"
                              : "bg-teal-500/15 text-teal-700 dark:text-teal-300"
                          }`}
                        >
                          {f.tier}
                        </span>
                      </td>
                      <td className="py-2.5 pr-3 tabular-nums">{formatBytes(f.size_b)}</td>
                      <td className="py-2.5 pr-3 text-[var(--fg-muted)] tabular-nums">
                        {new Date(f.mod_time).toLocaleString("en-GB")}
                      </td>
                      <td className="py-2.5 text-right">
                        <div className="inline-flex items-center gap-1.5">
                          <Button
                            variant="secondary"
                            size="sm"
                            disabled={verifyingKey === vKey}
                            onClick={() => verifyFile(f.tier, f.name)}
                          >
                            <ShieldCheck aria-hidden="true" className="h-3.5 w-3.5" />
                            {verifyingKey === vKey ? "Checking..." : "Verify"}
                          </Button>
                          <Button asChild variant="secondary" size="sm">
                            <a
                              href={`/api/backups/download?tier=${encodeURIComponent(f.tier)}&file=${encodeURIComponent(f.name)}`}
                            >
                              <Download aria-hidden="true" className="h-3.5 w-3.5" />
                              Download
                            </a>
                          </Button>
                          <Button
                            variant="danger"
                            size="sm"
                            onClick={() => {
                              setDeletePw("");
                              setDeleteTarget(f);
                            }}
                          >
                            <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                            Delete
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 className="flex items-center gap-2 text-sm font-semibold">
              <Send aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              Telegram Notification Log
            </h3>
            <div className="flex flex-wrap items-center gap-1.5">
              <Button asChild variant="secondary" size="sm">
                <a href="/api/notifications/export?format=csv">
                  <Download aria-hidden="true" className="h-3.5 w-3.5" />
                  CSV
                </a>
              </Button>
              <Button variant="secondary" size="sm" onClick={onOpenSettings}>
                <Bell aria-hidden="true" className="h-3.5 w-3.5" />
                Alerts
              </Button>
              <Button variant="secondary" size="sm" disabled={sendingTest} onClick={sendTestTelegram}>
                <Send aria-hidden="true" className="h-3.5 w-3.5" />
                {sendingTest ? "Sending..." : "Test"}
              </Button>
            </div>
          </div>

          {notifLoading ? (
            <TableSkeleton rows={4} />
          ) : notifItems.length === 0 ? (
            <p className="text-xs text-[var(--fg-muted)]">
              No notifications logged yet in <code>/mnt/storage/backups/logs/telegram.log</code>.
            </p>
          ) : (
            <div className={`max-h-72 space-y-2 overflow-auto transition-opacity ${notifFetching ? "opacity-75" : "opacity-100"}`}>
              {notifItems.map((n, i) => (
                <div key={`${n.time}-${i}`} className="rounded-lg border border-[var(--border)] bg-[var(--surface-muted)]/60 p-2.5 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1 font-medium text-emerald-700 dark:text-emerald-300">
                      <CheckCircle2 aria-hidden="true" className="h-3.5 w-3.5" />
                      {n.type} · {n.status.toUpperCase()}
                    </span>
                    <span className="font-mono text-[11px] text-[var(--fg-muted)]">{n.time}</span>
                  </div>
                  <div className="mt-1 text-[var(--fg)]">{n.message}</div>
                </div>
              ))}
            </div>
          )}
          {notifications && (
            <Pagination
              page={notifications.page}
              totalPages={notifications.total_pages}
              total={notifications.total}
              isFetching={notifFetching}
              onPageChange={onNotifPageChange}
            />
          )}
        </section>

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 className="flex items-center gap-2 text-sm font-semibold">
              <Terminal aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              Recent Backup Log
            </h3>
            <div className="flex items-center gap-1.5">
              <Button asChild variant="secondary" size="sm">
                <a href="/api/backups/logs/export?format=txt">
                  <Download aria-hidden="true" className="h-3.5 w-3.5" />
                  TXT
                </a>
              </Button>
              <Button asChild variant="secondary" size="sm">
                <a href="/api/backups/logs/export?format=json">
                  <Download aria-hidden="true" className="h-3.5 w-3.5" />
                  JSON
                </a>
              </Button>
            </div>
          </div>
          <pre className="max-h-56 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] p-3 font-mono text-xs leading-relaxed text-[var(--fg)]">
            {backups.logs.length > 0 ? backups.logs.join("\n") : "No backup logs recorded yet."}
          </pre>
        </section>
      </div>

      {/* Confirm Manual Backup */}
      <Dialog open={confirmRunOpen} onOpenChange={setConfirmRunOpen}>
        <DialogContent title="Run manual backup now?" className="max-w-sm">
          <div className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
            <p>
              This triggers the backup service for <span className="font-mono text-[var(--fg)]">{backups.db_name}</span> in the background.
            </p>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" size="sm" onClick={() => setConfirmRunOpen(false)}>
                Cancel
              </Button>
              <Button
                variant="primary"
                size="sm"
                onClick={() => {
                  setConfirmRunOpen(false);
                  onRunNow();
                }}
              >
                Start Backup
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      {/* Confirm Delete Archive */}
      <Dialog open={deleteTarget !== null} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <DialogContent title="Delete backup archive?" className="max-w-sm">
          <form onSubmit={confirmDelete} className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
            <p>
              Permanently remove <span className="font-mono text-[var(--fg)]">{deleteTarget?.name}</span> ({deleteTarget?.tier}) from disk. This cannot be undone.
            </p>
            {authEnabled && (
              <label className="block space-y-1.5">
                <span className="block font-medium text-[var(--fg)]">Confirm with password / PIN</span>
                <Input
                  type="password"
                  value={deletePw}
                  onChange={(e) => setDeletePw(e.target.value)}
                  placeholder="Enter password / PIN"
                  required
                  autoFocus
                />
              </label>
            )}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" size="sm" onClick={() => setDeleteTarget(null)}>
                Cancel
              </Button>
              <Button type="submit" variant="danger" size="sm" disabled={deleting || (authEnabled && !deletePw)}>
                {deleting ? "Deleting..." : "Delete Archive"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function SummaryTile({
  label,
  value,
  note,
  icon,
}: {
  label: string;
  value: string;
  note?: string;
  icon?: React.ReactNode;
}) {
  return (
    <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 transition-colors hover:border-[var(--border-strong)]">
      <div className="flex items-center justify-between gap-1 text-xs font-medium text-[var(--fg-muted)]">
        <span>{label}</span>
        {icon}
      </div>
      <div className="mt-1.5 font-mono text-2xl font-semibold tracking-tight tabular-nums">{value}</div>
      {note && <div className="mt-1.5 truncate text-xs text-[var(--fg-muted)] tabular-nums">{note}</div>}
    </div>
  );
}
