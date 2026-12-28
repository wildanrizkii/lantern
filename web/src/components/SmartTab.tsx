import { useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Eye,
  EyeOff,
  HardDrive,
  Lock,
  Play,
  RefreshCw,
  ShieldCheck,
  Square,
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
import type { SmartReport } from "../types";
import { formatBytes } from "../types";
import { Button } from "./ui/Button";
import { Dialog, DialogContent } from "./ui/Dialog";
import { Input } from "./ui/Input";

interface Props {
  smart: SmartReport;
  isFetching: boolean;
  authEnabled: boolean;
  onRefresh: () => void;
}

export function SmartTab({ smart, isFetching, authEnabled, onRefresh }: Props) {
  const [confirmKind, setConfirmKind] = useState<"short" | "long" | "abort" | null>(null);
  const [pin, setPin] = useState("");
  const [showPin, setShowPin] = useState(false);
  const [pinError, setPinError] = useState("");
  const [runningAction, setRunningAction] = useState(false);

  const criticalNames = new Set([
    "Reallocated_Sector_Ct",
    "Current_Pending_Sector",
    "Offline_Uncorrectable",
    "Spin_Retry_Count",
  ]);
  const criticalAttrs = (smart.attributes ?? []).filter((a) => criticalNames.has(a.name));
  const history = smart.history ?? [];
  const activeTest = smart.active_test?.running ? smart.active_test : null;

  const closeDialog = () => {
    setConfirmKind(null);
    setPin("");
    setShowPin(false);
    setPinError("");
  };

  const startTest = async (kind: "short" | "long") => {
    if (authEnabled && !pin.trim()) {
      setPinError("Please enter your password or PIN to continue.");
      return;
    }
    setPinError("");
    setRunningAction(true);
    try {
      const res = await fetch("/api/smart/test", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ type: kind, password: pin }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        if (res.status === 401 || res.status === 429) {
          setPinError(body.error || "Invalid password or PIN.");
          return;
        }
        throw new Error(body.error || "Failed to start SMART self-test");
      }
      toast.success(
        kind === "short"
          ? "Short self-test started (~2 min)."
          : "Extended self-test started (~103 min)."
      );
      closeDialog();
      onRefresh();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setRunningAction(false);
    }
  };

  const abortTest = async () => {
    if (authEnabled && !pin.trim()) {
      setPinError("Please enter your password or PIN to continue.");
      return;
    }
    setPinError("");
    setRunningAction(true);
    try {
      const res = await fetch("/api/smart/abort", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ password: pin }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        if (res.status === 401 || res.status === 429) {
          setPinError(body.error || "Invalid password or PIN.");
          return;
        }
        throw new Error(body.error || "Failed to abort self-test");
      }
      toast.success("SMART self-test aborted.");
      closeDialog();
      onRefresh();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setRunningAction(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="flex items-start gap-3">
          <div
            className={`mt-0.5 rounded-lg p-2.5 ${
              smart.passed
                ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                : "bg-rose-500/15 text-rose-700 dark:text-rose-300"
            }`}
          >
            {smart.passed ? <ShieldCheck aria-hidden="true" className="h-5 w-5" /> : <AlertTriangle aria-hidden="true" className="h-5 w-5" />}
          </div>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-base font-semibold">{smart.model || smart.device}</h2>
              <span
                className={`rounded-md px-2 py-0.5 text-xs font-semibold ${
                  smart.passed
                    ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                    : "bg-rose-500/15 text-rose-700 dark:text-rose-300"
                }`}
              >
                SMART {smart.passed ? "PASSED" : "FAILED"}
              </span>
            </div>
            <p className="mt-0.5 font-mono text-xs text-[var(--fg-muted)]">
              {smart.device} · SN: {smart.serial || "-"} · {formatBytes(smart.capacity_b)} ·{" "}
              {smart.rpm ? `${smart.rpm} RPM` : "HDD"}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {activeTest ? (
            <Button variant="danger" onClick={() => setConfirmKind("abort")} disabled={runningAction} className="border border-rose-500/40">
              <Square aria-hidden="true" className="h-3.5 w-3.5" />
              Abort Test
            </Button>
          ) : (
            <>
              <Button variant="secondary" onClick={() => setConfirmKind("short")} disabled={runningAction}>
                <Play aria-hidden="true" className="h-3.5 w-3.5" />
                Short Test
              </Button>
              <Button variant="secondary" onClick={() => setConfirmKind("long")} disabled={runningAction}>
                <Play aria-hidden="true" className="h-3.5 w-3.5" />
                Long Test
              </Button>
            </>
          )}
          <Button variant="secondary" onClick={onRefresh} disabled={isFetching}>
            <RefreshCw aria-hidden="true" className={`h-4 w-4 ${isFetching ? "animate-spin" : ""}`} />
            Re-check
          </Button>
        </div>
      </div>

      {activeTest && (
        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-800 dark:text-amber-200">
          <strong>Self-test in progress:</strong> {activeTest.status} ({activeTest.remaining}% remaining). Avoid heavy disk writes until it finishes.
        </div>
      )}

      {smart.error && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300">
          Failed to read SMART data: {smart.error}
        </div>
      )}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatTile label="Drive Temp" value={`${smart.temp_c}°C`} note={smart.temp_c < 42 ? "Healthy temperature" : "Check airflow"} />
        <StatTile label="Power-On Hours" value={`${smart.power_on_hrs.toLocaleString("en-US")} hrs`} note={`${Math.round(smart.power_on_hrs / 24)} days total`} />
        <StatTile label="Power Cycles" value={smart.power_cycles.toLocaleString("en-US")} note="Recorded spin cycles" />
        <StatTile label="SMART Error Log" value={String(smart.error_count)} note={smart.error_count === 0 ? "No errors logged" : "Errors detected"} />
      </div>

      {criticalAttrs.length > 0 && (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          {criticalAttrs.map((a) => (
            <div key={a.id} className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5">
              <div className="truncate font-mono text-xs text-[var(--fg-muted)]">{a.name}</div>
              <div className="mt-1 flex items-center justify-between">
                <span className="text-xl font-bold tabular-nums">{a.raw_value}</span>
                {a.raw_value === 0 ? (
                  <CheckCircle2 aria-hidden="true" className="h-4 w-4 text-emerald-500" />
                ) : (
                  <AlertTriangle aria-hidden="true" className="h-4 w-4 text-rose-500" />
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      {history.length > 0 && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
            <h3 className="mb-3 flex items-center gap-2 text-sm font-semibold">
              <TrendingUp aria-hidden="true" className="h-4 w-4 text-amber-500" />
              Load Cycle Count Trend
            </h3>
            <div className="h-48 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={history} margin={{ top: 6, right: 12, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
                  <XAxis dataKey="date" tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                  <YAxis domain={["auto", "auto"]} tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                  <Tooltip contentStyle={{ backgroundColor: "var(--surface)", borderColor: "var(--border)", borderRadius: 8, fontSize: 12 }} />
                  <Line type="monotone" dataKey="load_cycle_count" name="Load Cycle" stroke="#f59e0b" strokeWidth={2} dot={{ r: 3 }} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          </section>

          <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
            <h3 className="mb-3 flex items-center gap-2 text-sm font-semibold">
              <TrendingUp aria-hidden="true" className="h-4 w-4 text-emerald-500" />
              HDD Temperature (°C) &amp; Bad Sectors
            </h3>
            <div className="h-48 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={history} margin={{ top: 6, right: 12, left: -16, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
                  <XAxis dataKey="date" tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                  <YAxis tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                  <Tooltip contentStyle={{ backgroundColor: "var(--surface)", borderColor: "var(--border)", borderRadius: 8, fontSize: 12 }} />
                  <Line type="monotone" dataKey="temp_c" name="Temp °C" stroke="#10b981" strokeWidth={2} dot={{ r: 3 }} />
                  <Line type="monotone" dataKey="reallocated" name="Reallocated" stroke="#f43f5e" strokeWidth={2} dot={{ r: 2 }} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          </section>
        </div>
      )}

      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <h3 className="mb-3 flex items-center gap-2 text-sm font-semibold">
          <HardDrive aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
          SMART Attributes
        </h3>
        <div tabIndex={0} role="region" aria-label="SMART attributes table" className="overflow-x-auto">
          <table className="w-full min-w-[600px] border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[var(--border)] text-[var(--fg-muted)]">
                <th className="py-2 pr-3 font-medium">ID</th>
                <th className="py-2 pr-3 font-medium">Attribute</th>
                <th className="py-2 pr-3 font-medium">Raw</th>
                <th className="py-2 pr-3 font-medium">Val / Worst / Thr</th>
                <th className="py-2 font-medium">Status Note</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {(smart.attributes ?? []).map((a) => (
                <tr key={a.id}>
                  <td className="py-2 pr-3 font-mono text-[var(--fg-muted)] tabular-nums">{a.id}</td>
                  <td className="py-2 pr-3 font-mono font-medium">{a.name}</td>
                  <td className="py-2 pr-3 font-mono font-semibold tabular-nums">{a.raw_string || a.raw_value}</td>
                  <td className="py-2 pr-3 font-mono text-[var(--fg-muted)] tabular-nums">
                    {a.value} / {a.worst} / {a.threshold}
                  </td>
                  <td className="py-2">
                    <span
                      className={
                        a.severity === "warn"
                          ? "text-rose-700 dark:text-rose-300"
                          : a.severity === "watch"
                          ? "text-amber-800 dark:text-amber-300"
                          : "text-[var(--fg-muted)]"
                      }
                    >
                      {a.note || "OK"}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {(smart.self_tests ?? []).length > 0 && (
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <h3 className="mb-3 text-sm font-semibold">Self-Test History</h3>
          <div tabIndex={0} role="region" aria-label="SMART attributes table" className="overflow-x-auto">
            <table className="w-full min-w-[520px] border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border)] text-[var(--fg-muted)]">
                  <th className="py-2 pr-3 font-medium">#</th>
                  <th className="py-2 pr-3 font-medium">Type</th>
                  <th className="py-2 pr-3 font-medium">Status</th>
                  <th className="py-2 pr-3 font-medium">Remaining</th>
                  <th className="py-2 font-medium">Lifetime (hrs)</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {smart.self_tests.map((t) => (
                  <tr key={t.num}>
                    <td className="py-2 pr-3 font-mono tabular-nums">{t.num}</td>
                    <td className="py-2 pr-3">{t.description}</td>
                    <td className="py-2 pr-3">{t.status}</td>
                    <td className="py-2 pr-3 font-mono tabular-nums">{t.remaining}%</td>
                    <td className="py-2 font-mono tabular-nums">{t.lifetime_hrs}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      <Dialog open={confirmKind !== null} onOpenChange={(open) => !open && closeDialog()}>
        <DialogContent
          title={
            confirmKind === "abort"
              ? "Abort active SMART self-test?"
              : confirmKind === "long"
              ? "Start Extended (Long) SMART Test?"
              : "Start Short SMART Test?"
          }
          className="max-w-md"
        >
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (confirmKind === "abort") abortTest();
              else if (confirmKind) startTest(confirmKind);
            }}
            className="space-y-4 p-4 text-sm text-[var(--fg-muted)]"
          >
            {confirmKind === "abort" ? (
              <p>
                Stops the currently running SMART self-test on{" "}
                <code className="font-mono text-[var(--fg)]">{smart.device}</code>.
              </p>
            ) : confirmKind === "long" ? (
              <p>
                Scans the entire surface of <code className="font-mono text-[var(--fg)]">{smart.device}</code>.
                Estimated duration is about <strong>103 minutes</strong>. Best run when backups are not active.
              </p>
            ) : (
              <p>
                Runs a quick electrical and mechanical health check on{" "}
                <code className="font-mono text-[var(--fg)]">{smart.device}</code> (~<strong>2 minutes</strong>).
              </p>
            )}

            <label className="block">
              <span className="mb-1.5 flex items-center gap-1.5 text-xs font-medium text-[var(--fg)]">
                <Lock aria-hidden="true" className="h-3.5 w-3.5 text-[var(--accent)]" />
                {authEnabled ? "Confirm Password / PIN (required)" : "Confirm Password / PIN (active once PANEL_PASSWORD is set)"}
              </span>
              <div className="relative">
                <Input
                  type={showPin ? "text" : "password"}
                  value={pin}
                  onChange={(e) => {
                    setPin(e.target.value);
                    if (pinError) setPinError("");
                  }}
                  placeholder={authEnabled ? "Enter your password or PIN" : "Optional in demo mode"}
                  autoFocus
                  required={authEnabled}
                  className="min-h-[40px] pr-10"
                />
                <button
                  type="button"
                  onClick={() => setShowPin((v) => !v)}
                  aria-label={showPin ? "Hide PIN" : "Show PIN"}
                  className="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-1 text-[var(--fg-muted)] hover:text-[var(--fg)]"
                >
                  {showPin ? <EyeOff aria-hidden="true" className="h-4 w-4" /> : <Eye aria-hidden="true" className="h-4 w-4" />}
                </button>
              </div>
            </label>

            {pinError && (
              <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-700 dark:text-rose-300">
                {pinError}
              </div>
            )}

            <div className="flex justify-end gap-2">
              <Button variant="secondary" size="sm" onClick={closeDialog}>
                Cancel
              </Button>
              <Button
                type="submit"
                variant={confirmKind === "abort" ? "danger" : "primary"}
                size="sm"
                disabled={runningAction || (authEnabled && !pin.trim())}
              >
                {runningAction
                  ? confirmKind === "abort"
                    ? "Aborting..."
                    : "Starting..."
                  : confirmKind === "abort"
                  ? "Confirm & Abort"
                  : "Confirm & Start"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function StatTile({ label, value, note }: { label: string; value: string; note: string }) {
  return (
    <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 transition-colors hover:border-[var(--border-strong)]">
      <div className="text-xs font-medium text-[var(--fg-muted)]">{label}</div>
      <div className="mt-1.5 font-mono text-2xl font-semibold tracking-tight tabular-nums">{value}</div>
      <div className="mt-1.5 text-xs text-[var(--fg-muted)]">{note}</div>
    </div>
  );
}
