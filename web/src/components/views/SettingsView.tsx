import { useEffect, useState } from "react";
import {
  Bell,
  ExternalLink,
  Eye,
  EyeOff,
  KeyRound,
  LogOut,
  Moon,
  Pencil,
  Plus,
  RotateCcw,
  Send,
  Shield,
  SlidersHorizontal,
  Sun,
  Trash2,
  Wrench,
} from "lucide-react";
import { toast } from "sonner";
import type {
  AuthSettings,
  NotificationSettings,
  ServicesConfig,
  TelegramConfigStatus,
} from "../../types";
import { Button } from "../ui/Button";
import { Input } from "../ui/Input";
import { LanternLogo } from "../ui/LanternLogo";
import { Select } from "../ui/Select";
import { Switch } from "../ui/Switch";
import { Dialog, DialogContent } from "../ui/Dialog";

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
  remote_cpu_alert: true,
  remote_cpu_threshold: 90,
  remote_mem_alert: true,
  remote_mem_threshold: 90,
  remote_disk_alert: true,
  remote_disk_threshold: 85,
  recovery_alerts: true,
  daily_digest_enabled: false,
  daily_digest_hour: 8,
};

interface Props {
  authSettings?: AuthSettings;
  notifSettings?: NotificationSettings;
  telegramConfig?: TelegramConfigStatus;
  servicesConfig?: ServicesConfig;
  dark: boolean;
  refreshMs: RefreshMs;
  onToggleDark: (dark: boolean) => void;
  onRefreshMsChange: (ms: RefreshMs) => void;
  onAuthChanged: () => void;
  onNotifChanged: () => void;
  onServicesChanged: () => void;
  onResetNodeCache: () => void;
  onRequestLogout: () => void;
}

export function SettingsView({
  authSettings,
  notifSettings,
  telegramConfig,
  servicesConfig,
  dark,
  refreshMs,
  onToggleDark,
  onRefreshMsChange,
  onAuthChanged,
  onNotifChanged,
  onServicesChanged,
  onResetNodeCache,
  onRequestLogout,
}: Props) {
  const authEnabled = Boolean(authSettings?.auth_enabled);
  const hasPassword = Boolean(authSettings?.has_password);

  // Notification settings state
  const [ns, setNs] = useState<NotificationSettings>(notifSettings ?? DEFAULT_NOTIF);
  const [savingNotif, setSavingNotif] = useState(false);
  const [sendingTest, setSendingTest] = useState(false);
  const [sendingDigest, setSendingDigest] = useState(false);

  // Telegram credentials state
  const [tgToken, setTgToken] = useState("");
  const [tgChatId, setTgChatId] = useState("");
  const [tgPassword, setTgPassword] = useState("");
  const [showTgToken, setShowTgToken] = useState(false);
  const [savingTg, setSavingTg] = useState(false);
  const [editTgOpen, setEditTgOpen] = useState(false);

  // Core services config state
  const [units, setUnits] = useState<string[]>(servicesConfig?.units ?? []);
  const [newUnit, setNewUnit] = useState("");
  const [savingUnits, setSavingUnits] = useState(false);
  const [unitToDelete, setUnitToDelete] = useState<string | null>(null);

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
    if (notifSettings) setNs({ ...DEFAULT_NOTIF, ...notifSettings });
  }, [notifSettings]);

  useEffect(() => {
    if (servicesConfig?.units) setUnits(servicesConfig.units);
  }, [servicesConfig]);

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

  const sendDigestNow = async () => {
    setSendingDigest(true);
    try {
      const res = await fetch("/api/notifications/digest", { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to send digest");
      toast.success("Daily digest sent to Telegram.");
      onNotifChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSendingDigest(false);
    }
  };

  const handleSaveTelegram = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingTg(true);
    try {
      const res = await fetch("/api/notifications/telegram", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          bot_token: tgToken.trim(),
          chat_id: tgChatId.trim(),
          password: tgPassword,
        }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to save Telegram credentials");
      setTgToken("");
      setTgChatId("");
      setTgPassword("");
      setShowTgToken(false);
      setEditTgOpen(false);
      toast.success("Telegram credentials updated.");
      onNotifChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSavingTg(false);
    }
  };

  const persistUnits = async (nextUnits: string[]) => {
    setSavingUnits(true);
    try {
      const res = await fetch("/api/services/config", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ units: nextUnits }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to save services");
      setUnits(body.units ?? nextUnits);
      toast.success("Monitored services updated.");
      onServicesChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSavingUnits(false);
    }
  };

  const handleAddUnit = (e: React.FormEvent) => {
    e.preventDefault();
    const cleaned = newUnit.trim();
    if (!cleaned) return;
    if (units.includes(cleaned)) {
      toast.error("Unit is already in the list.");
      return;
    }
    setNewUnit("");
    void persistUnits([...units, cleaned]);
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
      {/* Left column: Security, Preferences, Core Services */}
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
                  ? "Enabled. Sessions use PBKDF2 hashing and persist across restarts."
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
              <label className="block space-y-1.5">
                <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Current Password / PIN</span>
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
              <label className="block space-y-1.5">
                <span className="block text-[11px] font-medium text-[var(--fg-muted)]">New Password / PIN</span>
                <div className="relative">
                  <Input
                    type={showNew ? "text" : "password"}
                    value={newPw}
                    onChange={(e) => setNewPw(e.target.value)}
                    placeholder="Recommend 12+ chars (min. 4)"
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

              <label className="block space-y-1.5">
                <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Confirm New</span>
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
                <p className="text-[11px] text-[var(--fg-muted)]">Saved automatically in this browser.</p>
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

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex items-center gap-2">
            <Wrench aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-sm font-semibold">Monitored Core Services</h2>
          </div>
          <p className="mb-3 text-[11px] text-[var(--fg-muted)]">
            Customize the <code>systemd</code> units tracked on the Overview tab (<code>.service</code> or <code>.timer</code>).
          </p>
          <div className="mb-3 space-y-1.5 text-xs">
            {units.map((u) => (
              <div key={u} className="flex items-center justify-between gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-muted)]/60 px-2.5 py-1.5">
                <span className="truncate font-mono">{u}</span>
                <Button
                  variant="danger"
                  size="sm"
                  disabled={savingUnits || units.length <= 1}
                  onClick={() => setUnitToDelete(u)}
                  aria-label={`Remove ${u}`}
                >
                  <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                </Button>
              </div>
            ))}
          </div>
          <form onSubmit={handleAddUnit} className="flex gap-2">
            <Input
              value={newUnit}
              onChange={(e) => setNewUnit(e.target.value)}
              placeholder="nginx.service"
              className="font-mono text-xs"
            />
            <Button type="submit" variant="secondary" size="sm" disabled={savingUnits || !newUnit.trim()}>
              <Plus aria-hidden="true" className="h-3.5 w-3.5" />
              Add
            </Button>
          </form>
        </section>
      </div>

      {/* Right column: Telegram Bot Credentials & Alert Rules */}
      <div className="space-y-4">
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Send aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              <h2 className="text-sm font-semibold">Telegram Credentials</h2>
            </div>
            <span
              className={`rounded px-2 py-0.5 text-[10px] font-semibold uppercase ${
                telegramConfig?.configured
                  ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                  : "bg-amber-500/15 text-amber-800 dark:text-amber-300"
              }`}
            >
              {telegramConfig?.configured ? `Configured (${telegramConfig.source})` : "Not set"}
            </span>
          </div>
          {telegramConfig?.configured ? (
            <div className="space-y-3 text-xs">
              <div className="space-y-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/60 p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-[var(--fg-muted)]">Bot Token</span>
                  <span className="truncate font-mono text-[11px] text-[var(--fg)]">
                    {telegramConfig.token_masked}
                  </span>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-[var(--fg-muted)]">Chat ID</span>
                  <span className="truncate font-mono text-[11px] text-[var(--fg)]">
                    {telegramConfig.chat_id_masked}
                  </span>
                </div>
              </div>
              <div className="flex justify-end">
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    setTgToken("");
                    setTgChatId("");
                    setTgPassword("");
                    setShowTgToken(false);
                    setEditTgOpen(true);
                  }}
                >
                  <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
                  Edit Credentials
                </Button>
              </div>
            </div>
          ) : (
            <form onSubmit={handleSaveTelegram} className="space-y-3 text-xs">
              <label className="block space-y-1.5">
                <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Bot Token</span>
                <div className="relative">
                  <Input
                    type={showTgToken ? "text" : "password"}
                    value={tgToken}
                    onChange={(e) => setTgToken(e.target.value)}
                    placeholder="123456:ABC-..."
                    required
                    className="pr-9 font-mono"
                  />
                  <button
                    type="button"
                    onClick={() => setShowTgToken((v) => !v)}
                    aria-label={showTgToken ? "Hide bot token" : "Show bot token"}
                    className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--fg-muted)] hover:text-[var(--fg)]"
                  >
                    {showTgToken ? <Eye aria-hidden="true" className="h-3.5 w-3.5" /> : <EyeOff aria-hidden="true" className="h-3.5 w-3.5" />}
                  </button>
                </div>
              </label>
              <label className="block space-y-1.5">
                <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Chat ID</span>
                <Input
                  value={tgChatId}
                  onChange={(e) => setTgChatId(e.target.value)}
                  placeholder="987654321"
                  required
                  className="font-mono"
                />
              </label>
              {authEnabled && (
                <label className="block space-y-1.5">
                  <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Confirm Password / PIN</span>
                  <Input
                    type="password"
                    value={tgPassword}
                    onChange={(e) => setTgPassword(e.target.value)}
                    placeholder="Enter password / PIN"
                    required
                  />
                </label>
              )}
              <div className="flex justify-end">
                <Button type="submit" variant="primary" size="sm" disabled={savingTg || !tgToken.trim() || !tgChatId.trim() || (authEnabled && !tgPassword)}>
                  {savingTg ? "Saving..." : "Save Credentials"}
                </Button>
              </div>
            </form>
          )}
        </section>

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Bell aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              <h2 className="text-sm font-semibold">Manage Alerts (Telegram)</h2>
            </div>
            <div className="flex items-center gap-1.5">
              <Button variant="secondary" size="sm" disabled={sendingDigest} onClick={sendDigestNow}>
                {sendingDigest ? "Sending..." : "Send Digest"}
              </Button>
              <Button variant="secondary" size="sm" disabled={sendingTest} onClick={sendTestTelegram}>
                <Send aria-hidden="true" className="h-3.5 w-3.5" />
                {sendingTest ? "Sending..." : "Test"}
              </Button>
            </div>
          </div>

          <p className="mb-3 text-[11px] text-[var(--fg-muted)]">
            Watchdog checks run every 5 minutes with a 1-hour cooldown per alert key. Changes save automatically.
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
            <div className="border-t border-[var(--border)] pt-2.5">
              <NotifRow
                label="Remote node offline (>5 min)"
                checked={ns.node_offline_alert}
                disabled={savingNotif}
                onChange={(v) => saveNotifSettings({ ...ns, node_offline_alert: v })}
              />
            </div>
            <NotifRow
              label="Remote node CPU alert (%)"
              checked={ns.remote_cpu_alert}
              disabled={savingNotif}
              threshold={ns.remote_cpu_threshold}
              onThresholdChange={(val) => setNs({ ...ns, remote_cpu_threshold: val })}
              onThresholdBlur={() => saveNotifSettings(ns)}
              onChange={(v) => saveNotifSettings({ ...ns, remote_cpu_alert: v })}
            />
            <NotifRow
              label="Remote node memory alert (%)"
              checked={ns.remote_mem_alert}
              disabled={savingNotif}
              threshold={ns.remote_mem_threshold}
              onThresholdChange={(val) => setNs({ ...ns, remote_mem_threshold: val })}
              onThresholdBlur={() => saveNotifSettings(ns)}
              onChange={(v) => saveNotifSettings({ ...ns, remote_mem_alert: v })}
            />
            <NotifRow
              label="Remote node disk alert (%)"
              checked={ns.remote_disk_alert}
              disabled={savingNotif}
              threshold={ns.remote_disk_threshold}
              onThresholdChange={(val) => setNs({ ...ns, remote_disk_threshold: val })}
              onThresholdBlur={() => saveNotifSettings(ns)}
              onChange={(v) => saveNotifSettings({ ...ns, remote_disk_alert: v })}
            />
            <div className="border-t border-[var(--border)] pt-2.5">
              <NotifRow
                label="Send recovery alerts when resolved"
                checked={ns.recovery_alerts}
                disabled={savingNotif}
                onChange={(v) => saveNotifSettings({ ...ns, recovery_alerts: v })}
              />
            </div>
            <NotifRow
              label="Daily digest summary (hour 0–23)"
              checked={ns.daily_digest_enabled}
              disabled={savingNotif}
              threshold={ns.daily_digest_hour}
              onThresholdChange={(val) => setNs({ ...ns, daily_digest_hour: val })}
              onThresholdBlur={() => saveNotifSettings(ns)}
              onChange={(v) => saveNotifSettings({ ...ns, daily_digest_enabled: v })}
            />
          </div>
        </section>
      </div>

      {/* About lantern */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 lg:col-span-2">
        <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-3">
            <LanternLogo className="h-8 w-8 shrink-0 text-[var(--accent)]" />
            <div>
              <h2
                style={{ fontFamily: '"Bahnschrift", "Inter", system-ui, sans-serif' }}
                className="text-lg font-semibold leading-tight tracking-[0.04em] text-[var(--fg)]"
              >
                lantern<span className="text-[var(--accent)]">.</span>
              </h2>
              <p className="mt-1 max-w-2xl text-xs text-[var(--fg-muted)]">
                Lightweight single-binary home server and multi-server monitoring dashboard built for Armbian / Linux hosts. Tracks system metrics, processes, Docker, systemd, SMART health, PostgreSQL backups, and Telegram alerts with a minimal footprint.
              </p>
            </div>
          </div>
          <a
            href="https://github.com/wildanrizkii/lantern"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex min-h-[34px] shrink-0 items-center justify-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] px-3 text-xs font-medium text-[var(--fg)] hover:border-[var(--accent)]"
          >
            GitHub
            <ExternalLink aria-hidden="true" className="h-3.5 w-3.5 text-[var(--fg-muted)]" />
          </a>
        </div>

        <dl className="mt-4 grid grid-cols-2 gap-3 border-t border-[var(--border)] pt-4 text-xs sm:grid-cols-4">
          <div>
            <dt className="text-[11px] text-[var(--fg-muted)]">Version</dt>
            <dd className="mt-0.5 font-mono font-semibold text-[var(--fg)]">v2.1.0</dd>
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
            <dd className="mt-0.5 font-medium text-[var(--fg)]">MIT</dd>
          </div>
        </dl>
      </section>

      <Dialog open={editTgOpen} onOpenChange={(o) => !o && setEditTgOpen(false)}>
        <DialogContent title="Update Telegram Credentials" className="max-w-sm">
          <form onSubmit={handleSaveTelegram} className="space-y-3.5 p-4 text-xs">
            <p className="text-[var(--fg-muted)]">
              Enter a new Bot Token and Chat ID to replace the currently configured credentials.
            </p>
            <label className="block space-y-1.5">
              <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Bot Token</span>
              <div className="relative">
                <Input
                  type={showTgToken ? "text" : "password"}
                  value={tgToken}
                  onChange={(e) => setTgToken(e.target.value)}
                  placeholder="123456:ABC-..."
                  required
                  className="pr-9 font-mono"
                />
                <button
                  type="button"
                  onClick={() => setShowTgToken((v) => !v)}
                  aria-label={showTgToken ? "Hide bot token" : "Show bot token"}
                  className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--fg-muted)] hover:text-[var(--fg)]"
                >
                  {showTgToken ? <Eye aria-hidden="true" className="h-3.5 w-3.5" /> : <EyeOff aria-hidden="true" className="h-3.5 w-3.5" />}
                </button>
              </div>
            </label>
            <label className="block space-y-1.5">
              <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Chat ID</span>
              <Input
                value={tgChatId}
                onChange={(e) => setTgChatId(e.target.value)}
                placeholder="987654321"
                required
                className="font-mono"
              />
            </label>
            {authEnabled && (
              <label className="block space-y-1.5">
                <span className="block text-[11px] font-medium text-[var(--fg-muted)]">Confirm Password / PIN</span>
                <Input
                  type="password"
                  value={tgPassword}
                  onChange={(e) => setTgPassword(e.target.value)}
                  placeholder="Enter password / PIN"
                  required
                />
              </label>
            )}
            <div className="flex justify-end gap-2 pt-1">
              <Button type="button" variant="secondary" size="sm" onClick={() => setEditTgOpen(false)}>
                Cancel
              </Button>
              <Button
                type="submit"
                variant="primary"
                size="sm"
                disabled={savingTg || !tgToken.trim() || !tgChatId.trim() || (authEnabled && !tgPassword)}
              >
                {savingTg ? "Saving..." : "Save Credentials"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={unitToDelete !== null} onOpenChange={(o) => !o && setUnitToDelete(null)}>
        <DialogContent title="Remove monitored service?" className="max-w-sm">
          <div className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
            <p>
              Stop monitoring <span className="font-mono text-[var(--fg)]">{unitToDelete}</span> on the Services and Overview views? The unit itself will not be stopped or removed from systemd.
            </p>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" size="sm" onClick={() => setUnitToDelete(null)}>
                Cancel
              </Button>
              <Button
                variant="danger"
                size="sm"
                disabled={savingUnits || !unitToDelete}
                onClick={async () => {
                  if (!unitToDelete) return;
                  const target = unitToDelete;
                  setUnitToDelete(null);
                  await persistUnits(units.filter((item) => item !== target));
                }}
              >
                <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                Remove
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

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
            className="min-h-[30px] w-16 px-2 text-right font-mono tabular-nums"
          />
        )}
        <Switch checked={checked} onCheckedChange={onChange} ariaLabel={label} disabled={disabled} />
      </div>
    </div>
  );
}
