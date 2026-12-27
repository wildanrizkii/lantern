import { useEffect, useState } from "react";
import {
  Bell,
  ExternalLink,
  Eye,
  EyeOff,
  KeyRound,
  LogOut,
  Moon,
  RotateCcw,
  Send,
  Shield,
  SlidersHorizontal,
  Sun,
} from "lucide-react";
import { toast } from "sonner";
import type { AuthSettings, NotificationSettings } from "../types";
import { Button } from "./ui/Button";
import { Input } from "./ui/Input";
import { LanternLogo } from "./ui/LanternLogo";
import { Select } from "./ui/Select";
import { Switch } from "./ui/Switch";
import { Dialog, DialogContent } from "./ui/Dialog";

type RefreshMs = 0 | 5000 | 15000 | 30000;

const REFRESH_OPTIONS = [
  { value: "0", label: "Paused" },
  { value: "5000", label: "5 seconds" },
  { value: "15000", label: "15 seconds" },
  { value: "30000", label: "30 seconds" },
];

const DEFAULT_NOTIF: NotificationSettings = {
  backup_success: true,
  backup_failure: true,
  soc_temp_alert: true,
  soc_temp_threshold: 70,
  hdd_temp_alert: true,
  hdd_temp_threshold: 45,
  emmc_disk_alert: true,
  emmc_threshold: 85,
  hdd_unmounted_alert: true,
  usb_reset_alert: true,
  smart_error_alert: true,
  vps_unreachable_alert: true,
  node_offline_alert: true,
};

interface Props {
  authSettings?: AuthSettings;
  notifSettings?: NotificationSettings;
  dark: boolean;
  refreshMs: RefreshMs;
  onToggleDark: (dark: boolean) => void;
  onRefreshMsChange: (ms: RefreshMs) => void;
  onAuthChanged: () => void;
  onNotifChanged: () => void;
  onResetNodeCache: () => void;
  onRequestLogout: () => void;
}

export function SettingsTab({
  authSettings,
  notifSettings,
  dark,
  refreshMs,
  onToggleDark,
  onRefreshMsChange,
  onAuthChanged,
  onNotifChanged,
  onResetNodeCache,
  onRequestLogout,
}: Props) {
  const authEnabled = Boolean(authSettings?.auth_enabled);
  const hasPassword = Boolean(authSettings?.has_password);

  // Notification settings state
  const [ns, setNs] = useState<NotificationSettings>(notifSettings ?? DEFAULT_NOTIF);
  const [savingNotif, setSavingNotif] = useState(false);
  const [sendingTest, setSendingTest] = useState(false);

  // Change password state
  const [currentPw, setCurrentPw] = useState("");
  const [newPw, setNewPw] = useState("");
  const [confirmPw, setConfirmPw] = useState("");
  const [showCurrent, setShowCurrent] = useState(false);
  const [showNew, setShowNew] = useState(false);
  const [savingPw, setSavingPw] = useState(false);

  // Toggle auth dialog state
  const [toggleDialog, setToggleDialog] = useState<"disable" | "enable_new" | null>(null);
  const [togglePw, setTogglePw] = useState("");
  const [showTogglePw, setShowTogglePw] = useState(false);
  const [togglingAuth, setTogglingAuth] = useState(false);

  useEffect(() => {
    if (notifSettings) setNs(notifSettings);
  }, [notifSettings]);

  const saveNotifSettings = async (next: NotificationSettings) => {
    setNs(next);
    setSavingNotif(true);
    try {
      const res = await fetch("/api/notifications/settings", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(next),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to save notification settings");
      toast.success("Notification settings saved.");
      onNotifChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSavingNotif(false);
    }
  };

  const sendTestTelegram = async () => {
    setSendingTest(true);
    try {
      const res = await fetch("/api/notifications/test", { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to send test message");
      toast.success("Test notification sent to Telegram.");
      onNotifChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSendingTest(false);
    }
  };

  const handlePasswordSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (newPw.trim().length < 4) {
      toast.error("New password/PIN must be at least 4 characters.");
      return;
    }
    if (newPw !== confirmPw) {
      toast.error("New password and confirmation do not match.");
      return;
    }
    setSavingPw(true);
    try {
      const res = await fetch("/api/auth/password", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ current_password: currentPw, new_password: newPw }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to update password/PIN");
      setCurrentPw("");
      setNewPw("");
      setConfirmPw("");
      toast.success("Password/PIN updated.");
      onAuthChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSavingPw(false);
    }
  };

  const handleAuthToggleRequest = async (next: boolean) => {
    if (!next) {
      if (authEnabled) {
        setTogglePw("");
        setShowTogglePw(false);
        setToggleDialog("disable");
      }
      return;
    }
    if (!hasPassword) {
      setTogglePw("");
      setShowTogglePw(false);
      setToggleDialog("enable_new");
      return;
    }
    setTogglingAuth(true);
    try {
      const res = await fetch("/api/auth/toggle", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enabled: true }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to enable protection");
      toast.success("Password/PIN protection enabled.");
      onAuthChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setTogglingAuth(false);
    }
  };

  const confirmToggleDialog = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!toggleDialog) return;
    if (toggleDialog === "enable_new" && togglePw.trim().length < 4) {
      toast.error("Password/PIN must be at least 4 characters.");
      return;
    }
    setTogglingAuth(true);
    try {
      const payload =
        toggleDialog === "disable"
          ? { enabled: false, current_password: togglePw }
          : { enabled: true, new_password: togglePw };
      const res = await fetch("/api/auth/toggle", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to update protection status");
      setToggleDialog(null);
      setTogglePw("");
      toast.success(
        toggleDialog === "disable"
          ? "Password/PIN protection disabled."
          : "Password/PIN protection enabled."
      );
      onAuthChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setTogglingAuth(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      {/* Left column: Account & Security + Preferences */}
      <div className="space-y-4">
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex items-center gap-2">
            <Shield aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-sm font-semibold">Security &amp; Account</h2>
          </div>

          <div className="flex items-center justify-between gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-muted)]/60 p-3">
            <div className="min-w-0">
              <div className="text-xs font-semibold text-[var(--fg)]">Require Password / PIN</div>
              <p className="mt-0.5 text-[11px] text-[var(--fg-muted)]">
                {authEnabled
                  ? "Enabled. Visitors must sign in with an HttpOnly session."
                  : "Disabled. Anyone on your LAN or Tailnet can access this panel."}
              </p>
            </div>
            <Switch
              checked={authEnabled}
              disabled={togglingAuth}
              ariaLabel="Require Password / PIN"
              onCheckedChange={handleAuthToggleRequest}
            />
          </div>

          <form onSubmit={handlePasswordSubmit} className="mt-4 space-y-3 border-t border-[var(--border)] pt-4">
            <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--fg)]">
              <KeyRound aria-hidden="true" className="h-3.5 w-3.5 text-[var(--accent)]" />
              {hasPassword ? "Change Password / PIN" : "Set Password / PIN"}
            </div>

            {authEnabled && (
              <label className="block space-y-1">
                <span className="text-[11px] font-medium text-[var(--fg-muted)]">Current Password / PIN</span>
                <div className="relative">
                  <Input
                    type={showCurrent ? "text" : "password"}
                    value={currentPw}
                    onChange={(e) => setCurrentPw(e.target.value)}
                    placeholder="Enter current password"
                    required
                    className="pr-9"
                  />
                  <button
                    type="button"
                    onClick={() => setShowCurrent((v) => !v)}
                    aria-label={showCurrent ? "Hide current password" : "Show current password"}
                    className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--fg-muted)] hover:text-[var(--fg)]"
                  >
                    {showCurrent ? <Eye aria-hidden="true" className="h-3.5 w-3.5" /> : <EyeOff aria-hidden="true" className="h-3.5 w-3.5" />}
                  </button>
                </div>
              </label>
            )}

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label className="block space-y-1">
                <span className="text-[11px] font-medium text-[var(--fg-muted)]">New Password / PIN</span>
                <div className="relative">
                  <Input
                    type={showNew ? "text" : "password"}
                    value={newPw}
                    onChange={(e) => setNewPw(e.target.value)}
                    placeholder="Min. 4 characters"
                    required
                    minLength={4}
                    className="pr-9"
                  />
                  <button
                    type="button"
                    onClick={() => setShowNew((v) => !v)}
                    aria-label={showNew ? "Hide new password" : "Show new password"}
                    className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--fg-muted)] hover:text-[var(--fg)]"
                  >
                    {showNew ? <Eye aria-hidden="true" className="h-3.5 w-3.5" /> : <EyeOff aria-hidden="true" className="h-3.5 w-3.5" />}
                  </button>
                </div>
              </label>

              <label className="block space-y-1">
                <span className="text-[11px] font-medium text-[var(--fg-muted)]">Confirm New</span>
                <Input
                  type={showNew ? "text" : "password"}
                  value={confirmPw}
                  onChange={(e) => setConfirmPw(e.target.value)}
                  placeholder="Repeat new password"
                  required
                  minLength={4}
                />
              </label>
            </div>

            <div className="flex justify-end">
              <Button type="submit" variant="primary" size="sm" disabled={savingPw || !newPw || !confirmPw}>
                {savingPw ? "Saving..." : hasPassword ? "Update Password / PIN" : "Save & Enable"}
              </Button>
            </div>
          </form>
        </section>

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex items-center gap-2">
            <SlidersHorizontal aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-sm font-semibold">Preferences</h2>
          </div>

          <div className="space-y-3 text-xs">
            <div className="flex items-center justify-between gap-3">
              <div>
                <div className="font-medium text-[var(--fg)]">Dark Mode</div>
                <p className="text-[11px] text-[var(--fg-muted)]">Switch between dark and light appearance.</p>
              </div>
              <Button variant="secondary" size="sm" onClick={() => onToggleDark(!dark)}>
                {dark ? <Sun aria-hidden="true" className="h-3.5 w-3.5" /> : <Moon aria-hidden="true" className="h-3.5 w-3.5" />}
                {dark ? "Light" : "Dark"}
              </Button>
            </div>

            <div className="flex items-center justify-between gap-3 border-t border-[var(--border)] pt-3">
              <div>
                <div className="font-medium text-[var(--fg)]">Auto-Refresh Interval</div>
                <p className="text-[11px] text-[var(--fg-muted)]">Polling rate for overview and history metrics.</p>
              </div>
              <Select
                ariaLabel="Default auto-refresh interval"
                value={String(refreshMs)}
                options={REFRESH_OPTIONS}
                onValueChange={(v) => onRefreshMsChange(Number(v) as RefreshMs)}
              />
            </div>

            <div className="flex items-center justify-between gap-3 border-t border-[var(--border)] pt-3">
              <div>
                <div className="font-medium text-[var(--fg)]">Node Name Cache</div>
                <p className="text-[11px] text-[var(--fg-muted)]">Clear cached node labels stored in this browser.</p>
              </div>
              <Button variant="secondary" size="sm" onClick={onResetNodeCache}>
                <RotateCcw aria-hidden="true" className="h-3.5 w-3.5" />
                Reset
              </Button>
            </div>

            {authEnabled && (
              <div className="flex items-center justify-between gap-3 border-t border-[var(--border)] pt-3">
                <div>
                  <div className="font-medium text-[var(--fg)]">Current Session</div>
                  <p className="text-[11px] text-[var(--fg-muted)]">Sign out and clear your session cookie.</p>
                </div>
                <Button variant="danger" size="sm" onClick={onRequestLogout}>
                  <LogOut aria-hidden="true" className="h-3.5 w-3.5" />
                  Sign Out
                </Button>
              </div>
            )}
          </div>
        </section>
      </div>

      {/* Right column: Telegram Notification Rules */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Bell aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-sm font-semibold">Manage Alerts (Telegram)</h2>
          </div>
          <Button variant="secondary" size="sm" disabled={sendingTest} onClick={sendTestTelegram}>
            <Send aria-hidden="true" className="h-3.5 w-3.5" />
            {sendingTest ? "Sending..." : "Send Test"}
          </Button>
        </div>

        <p className="mb-3 text-[11px] text-[var(--fg-muted)]">
          Watchdog checks run every 5 minutes with a 1-hour cooldown per alert type. Changes save automatically.
        </p>

        <div className="space-y-2.5 text-xs">
          <NotifRow
            label="Backup succeeded"
            checked={ns.backup_success}
            disabled={savingNotif}
            onChange={(v) => saveNotifSettings({ ...ns, backup_success: v })}
          />
          <NotifRow
            label="Backup failed / aborted"
            checked={ns.backup_failure}
            disabled={savingNotif}
            onChange={(v) => saveNotifSettings({ ...ns, backup_failure: v })}
          />
          <div className="border-t border-[var(--border)] pt-2.5">
            <NotifRow
              label="SoC temperature alert (°C)"
              checked={ns.soc_temp_alert}
              disabled={savingNotif}
              threshold={ns.soc_temp_threshold}
              onThresholdChange={(val) => setNs({ ...ns, soc_temp_threshold: val })}
              onThresholdBlur={() => saveNotifSettings(ns)}
              onChange={(v) => saveNotifSettings({ ...ns, soc_temp_alert: v })}
            />
          </div>
          <NotifRow
            label="HDD temperature alert (°C)"
            checked={ns.hdd_temp_alert}
            disabled={savingNotif}
            threshold={ns.hdd_temp_threshold}
            onThresholdChange={(val) => setNs({ ...ns, hdd_temp_threshold: val })}
            onThresholdBlur={() => saveNotifSettings(ns)}
            onChange={(v) => saveNotifSettings({ ...ns, hdd_temp_alert: v })}
          />
          <NotifRow
            label="eMMC usage alert (%)"
            checked={ns.emmc_disk_alert}
            disabled={savingNotif}
            threshold={ns.emmc_threshold}
            onThresholdChange={(val) => setNs({ ...ns, emmc_threshold: val })}
            onThresholdBlur={() => saveNotifSettings(ns)}
            onChange={(v) => saveNotifSettings({ ...ns, emmc_disk_alert: v })}
          />
          <div className="border-t border-[var(--border)] pt-2.5">
            <NotifRow
              label="/mnt/storage unmounted or read-only"
              checked={ns.hdd_unmounted_alert}
              disabled={savingNotif}
              onChange={(v) => saveNotifSettings({ ...ns, hdd_unmounted_alert: v })}
            />
          </div>
          <NotifRow
            label="USB reset / I/O error detected"
            checked={ns.usb_reset_alert}
            disabled={savingNotif}
            onChange={(v) => saveNotifSettings({ ...ns, usb_reset_alert: v })}
          />
          <NotifRow
            label="SMART bad-sector counter > 0"
            checked={ns.smart_error_alert}
            disabled={savingNotif}
            onChange={(v) => saveNotifSettings({ ...ns, smart_error_alert: v })}
          />
          <NotifRow
            label="VPS unreachable"
            checked={ns.vps_unreachable_alert}
            disabled={savingNotif}
            onChange={(v) => saveNotifSettings({ ...ns, vps_unreachable_alert: v })}
          />
          <NotifRow
            label="Remote node offline (>3 min)"
            checked={ns.node_offline_alert}
            disabled={savingNotif}
            onChange={(v) => saveNotifSettings({ ...ns, node_offline_alert: v })}
          />
        </div>
      </section>

      {/* About lantern */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 lg:col-span-2">
        <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-3">
            <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-teal-500/12 text-[var(--accent)] ring-1 ring-[var(--accent)]/20">
              <LanternLogo className="h-6 w-6" />
            </div>
            <div>
              <h2
                style={{ fontFamily: '"Bahnschrift", "Avenir Next", "Segoe UI", system-ui, sans-serif' }}
                className="text-lg font-semibold leading-tight tracking-[0.05em] text-[var(--fg)]"
              >
                lantern<span className="text-amber-500">.</span>
              </h2>
              <p className="mt-1 max-w-2xl text-xs text-[var(--fg-muted)]">
                Lightweight single-binary home server and multi-server monitoring dashboard built for Armbian / Linux hosts. Tracks system metrics, Docker, systemd, SMART health, PostgreSQL backups, and Telegram alerts with a minimal footprint.
              </p>
            </div>
          </div>
          <a
            href="https://github.com/wildanrizkii/lantern"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex min-h-[34px] shrink-0 items-center justify-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] px-3 text-xs font-medium text-[var(--fg)] transition-colors hover:border-[var(--accent)]"
          >
            GitHub
            <ExternalLink aria-hidden="true" className="h-3.5 w-3.5 text-[var(--fg-muted)]" />
          </a>
        </div>

        <dl className="mt-4 grid grid-cols-2 gap-3 border-t border-[var(--border)] pt-4 text-xs sm:grid-cols-4">
          <div>
            <dt className="text-[11px] text-[var(--fg-muted)]">Version</dt>
            <dd className="mt-0.5 font-mono font-semibold text-[var(--fg)]">v2.0</dd>
          </div>
          <div>
            <dt className="text-[11px] text-[var(--fg-muted)]">Architecture</dt>
            <dd className="mt-0.5 font-medium text-[var(--fg)]">Hub + Agent</dd>
          </div>
          <div>
            <dt className="text-[11px] text-[var(--fg-muted)]">Stack</dt>
            <dd className="mt-0.5 font-medium text-[var(--fg)]">Go · React 19 · Vite</dd>
          </div>
          <div>
            <dt className="text-[11px] text-[var(--fg-muted)]">License</dt>
            <dd className="mt-0.5 font-medium text-[var(--fg)]">Open Source</dd>
          </div>
        </dl>
      </section>

      <Dialog open={toggleDialog !== null} onOpenChange={(o) => !o && setToggleDialog(null)}>
        <DialogContent
          title={toggleDialog === "disable" ? "Disable password protection?" : "Set a password / PIN"}
          className="max-w-sm"
        >
          <form onSubmit={confirmToggleDialog} className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
            <p>
              {toggleDialog === "disable"
                ? "Enter your current password or PIN to confirm disabling authentication. Anyone on your network will be able to access this dashboard."
                : "Create a password or PIN (at least 4 characters) to protect this dashboard."}
            </p>
            <div className="relative">
              <Input
                type={showTogglePw ? "text" : "password"}
                value={togglePw}
                onChange={(e) => setTogglePw(e.target.value)}
                placeholder={toggleDialog === "disable" ? "Current password / PIN" : "New password / PIN"}
                required
                className="pr-9"
              />
              <button
                type="button"
                onClick={() => setShowTogglePw((v) => !v)}
                aria-label={showTogglePw ? "Hide password" : "Show password"}
                className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--fg-muted)] hover:text-[var(--fg)]"
              >
                {showTogglePw ? <Eye aria-hidden="true" className="h-3.5 w-3.5" /> : <EyeOff aria-hidden="true" className="h-3.5 w-3.5" />}
              </button>
            </div>
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" size="sm" onClick={() => setToggleDialog(null)}>
                Cancel
              </Button>
              <Button type="submit" variant={toggleDialog === "disable" ? "danger" : "primary"} size="sm" disabled={togglingAuth || !togglePw}>
                {togglingAuth ? "Saving..." : toggleDialog === "disable" ? "Disable" : "Enable"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function NotifRow({
  label,
  checked,
  disabled,
  threshold,
  onThresholdChange,
  onThresholdBlur,
  onChange,
}: {
  label: string;
  checked: boolean;
  disabled?: boolean;
  threshold?: number;
  onThresholdChange?: (val: number) => void;
  onThresholdBlur?: () => void;
  onChange: (checked: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-3 py-0.5">
      <span className="text-[var(--fg)]">{label}</span>
      <div className="flex items-center gap-2">
        {threshold !== undefined && onThresholdChange && (
          <Input
            type="number"
            value={threshold}
            onChange={(e) => onThresholdChange(Number(e.target.value))}
            onBlur={onThresholdBlur}
            aria-label={label}
            className="min-h-[30px] w-16 px-2 text-right"
          />
        )}
        <Switch checked={checked} onCheckedChange={onChange} ariaLabel={label} disabled={disabled} />
      </div>
    </div>
  );
}
