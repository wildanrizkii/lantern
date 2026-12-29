import { useMemo } from "react";
import {
  AlertTriangle,
  ArrowUpRight,
  Database,
  Disc3,
  HardDrive,
  ShieldCheck,
} from "lucide-react";
import type {
  BackupReport,
  FleetNode,
  HistoryPoint,
  HistoryRange,
  NavTab,
  SmartReport,
} from "../../types";
import { formatBytes, formatRate } from "../../types";
import { Button } from "../ui/Button";
import { MetricCard } from "../shared/MetricCard";
import { WaitingNodeCard } from "../features/NodeDialogs";
import { StatusBadge, type StatusTone } from "../shared/StatusBadge";
import { DiskIOChart, RangeSelector } from "../shared/TelemetryCharts";

interface Props {
  activeNode: FleetNode;
  history: HistoryPoint[];
  range: HistoryRange;
  onRangeChange: (r: HistoryRange) => void;
  smart?: SmartReport;
  backups?: BackupReport;
  onNavigate: (tab: NavTab) => void;
  issuedTokens: Record<string, string>;
  onTokenIssued: (nodeId: string, token: string) => void;
  onNodesChanged: () => void;
}

interface StorageVolume {
  id: string;
  label: string;
  device: string;
  mountPoint: string;
  fsType: string;
  totalB: number;
  usedB: number;
  freeB: number;
  percent: number;
  mountMode: string;
}

function getVolumeHealth(vol: StorageVolume): { label: string; tone: StatusTone } {
  if (vol.mountMode === "ro") return { label: "Read-Only", tone: "critical" };
  if (vol.percent >= 85) return { label: "Critical", tone: "critical" };
  if (vol.percent >= 70) return { label: "Warning", tone: "warning" };
  return { label: "Healthy", tone: "healthy" };
}

function VolumeMetricGrid({
  volume,
  showModeBadge = false,
  modeNote,
}: {
  volume: StorageVolume;
  showModeBadge?: boolean;
  modeNote?: string;
}) {
  const health = getVolumeHealth(volume);
  const isRO = volume.mountMode === "ro";
  const mountSummary = volume.fsType
    ? `${volume.mountPoint} · ${volume.fsType}`
    : volume.mountPoint;

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 min-w-0">
          <span className="text-xs font-semibold text-[var(--fg)]">{volume.label}</span>
          <span className="font-mono text-xs text-[var(--fg-muted)] truncate">
            {volume.device}
          </span>
        </div>
        <div className="flex items-center gap-2">
          {showModeBadge && (
            <StatusBadge
              label={volume.mountMode.toUpperCase()}
              tone={isRO ? "critical" : "healthy"}
              dot={false}
            />
          )}
          <StatusBadge label={health.label} tone={health.tone} />
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <MetricCard
          label="Capacity"
          value={formatBytes(volume.totalB)}
          icon={<HardDrive aria-hidden="true" className="h-4 w-4" />}
          badge={
            volume.fsType ? (
              <span className="font-mono text-xs uppercase text-[var(--fg-muted)]">
                {volume.fsType}
              </span>
            ) : undefined
          }
          sub={`Mount ${mountSummary}`}
        />
        <MetricCard
          label="Used Space"
          value={formatBytes(volume.usedB)}
          icon={<HardDrive aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          badge={
            <span className="font-mono text-xs text-[var(--accent)] tabular-nums">
              {volume.percent.toFixed(1)}%
            </span>
          }
          percent={volume.percent}
          tone={health.tone === "healthy" ? undefined : health.tone}
          sub={`${formatBytes(volume.freeB)} available`}
        />
        <MetricCard
          label="Available"
          value={formatBytes(volume.freeB)}
          icon={
            health.tone === "healthy" ? (
              <ShieldCheck aria-hidden="true" className="h-4 w-4 text-emerald-500" />
            ) : (
              <AlertTriangle
                aria-hidden="true"
                className={
                  health.tone === "critical"
                    ? "h-4 w-4 text-red-500"
                    : "h-4 w-4 text-amber-500"
                }
              />
            )
          }
          sub={modeNote ?? `Device ${volume.device}`}
        />
      </div>
    </div>
  );
}

export function StorageView({
  activeNode,
  history,
  range,
  onRangeChange,
  smart,
  backups,
  onNavigate,
  issuedTokens,
  onTokenIssued,
  onNodesChanged,
}: Props) {
  const s = activeNode.summary;
  const ov = activeNode.overview;

  const { internalDisks, externalDisks } = useMemo(() => {
    if (!ov) return { internalDisks: [] as StorageVolume[], externalDisks: [] as StorageVolume[] };
    const mapped: StorageVolume[] = (ov.disks ?? []).map((d) => ({
      id: `${s.id}:${d.mount_point}`,
      label: d.label,
      device: d.device,
      mountPoint: d.mount_point,
      fsType: d.fs_type || "",
      totalB: d.total_b,
      usedB: d.used_b,
      freeB: d.free_b,
      percent: d.percent,
      mountMode:
        s.is_local && d.mount_point === "/mnt/storage"
          ? ov.hdd_mount_mode || "rw"
          : "rw",
    }));
    return {
      internalDisks: mapped.filter((d) => d.mountPoint === "/"),
      externalDisks: mapped.filter((d) => d.mountPoint !== "/"),
    };
  }, [ov, s.id, s.is_local]);

  if (!ov) {
    return (
      <WaitingNodeCard
        nodeId={s.id}
        issuedToken={issuedTokens[s.id]}
        onTokenIssued={onTokenIssued}
        onRotated={onNodesChanged}
      />
    );
  }

  const hddMounted = s.is_local ? ov.hdd_mounted && externalDisks.length > 0 : externalDisks.length > 0;
  const hddReadOnly = s.is_local && ov.hdd_mount_mode === "ro";
  const usbErrors = s.is_local
    ? (ov.usb_watchdog.reset_count ?? 0) + (ov.usb_watchdog.error_count ?? 0)
    : 0;
  const driveHealthy = usbErrors === 0 && (!smart || smart.passed) && !hddReadOnly;
  const showExternalSection = s.is_local || externalDisks.length > 0;
  const usbDriverLabel =
    ov.usb_driver && ov.usb_driver !== "unknown" ? ov.usb_driver : undefined;

  return (
    <div className="space-y-6">
      {internalDisks.length > 0 && (
        <section
          aria-labelledby="storage-internal-heading"
          className="space-y-4 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4"
        >
          <div className="flex flex-wrap items-start justify-between gap-2 border-b border-[var(--border)] pb-3">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <HardDrive aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                <h2
                  id="storage-internal-heading"
                  className="text-sm font-semibold text-[var(--fg)]"
                >
                  {s.is_local ? "Internal System (eMMC)" : "System Volume"}
                </h2>
                <StatusBadge
                  label={s.is_local ? "Internal" : "Root"}
                  tone="info"
                  dot={false}
                />
              </div>
              <p className="mt-1 text-xs text-[var(--fg-muted)]">
                OS and system files · {s.name}
              </p>
            </div>
            <span className="font-mono text-xs text-[var(--fg-muted)]">
              {internalDisks.length} volume{internalDisks.length === 1 ? "" : "s"}
            </span>
          </div>

          <div className="space-y-5">
            {internalDisks.map((disk) => (
              <VolumeMetricGrid key={disk.id} volume={disk} />
            ))}
          </div>
        </section>
      )}

      {showExternalSection && (
        <section
          aria-labelledby="storage-external-heading"
          className="space-y-4 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4"
        >
          <div className="flex flex-wrap items-start justify-between gap-2 border-b border-[var(--border)] pb-3">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <Disc3 aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                <h2
                  id="storage-external-heading"
                  className="text-sm font-semibold text-[var(--fg)]"
                >
                  {s.is_local ? "External Storage (HDD)" : "Additional Volumes"}
                </h2>
                {s.is_local && (
                  <StatusBadge
                    label={hddMounted ? (hddReadOnly ? "Read-Only" : "Mounted") : "Unmounted"}
                    tone={!hddMounted || hddReadOnly ? "critical" : "healthy"}
                  />
                )}
              </div>
              <p className="mt-1 text-xs text-[var(--fg-muted)]">
                {s.is_local
                  ? `USB drive, SMART, backups, and block I/O (sda) · ${s.name}`
                  : `Non-root mounted filesystems · ${s.name}`}
              </p>
            </div>
            <span className="font-mono text-xs text-[var(--fg-muted)]">
              {hddMounted
                ? `${externalDisks.length} volume${externalDisks.length === 1 ? "" : "s"}`
                : "Offline"}
            </span>
          </div>

          {s.is_local && !hddMounted && (
            <div
              role="alert"
              className="flex flex-wrap items-start justify-between gap-3 rounded-lg border border-red-500/30 bg-red-500/10 px-4 py-3 text-sm text-red-700 dark:text-red-300"
            >
              <div className="flex items-start gap-2.5">
                <AlertTriangle aria-hidden="true" className="mt-0.5 h-4 w-4 shrink-0" />
                <div>
                  <div className="font-semibold">External HDD is not mounted</div>
                  <p className="mt-0.5 text-xs opacity-90">
                    The expected external volume (<code className="font-mono">/mnt/storage</code>)
                    is currently unmounted on {s.name}. Check USB power, cable connection, or mount
                    state before relying on backups.
                  </p>
                </div>
              </div>
              <StatusBadge label="Unmounted" tone="critical" />
            </div>
          )}

          {externalDisks.length > 0 && (
            <div className="space-y-5">
              {externalDisks.map((disk) => (
                <VolumeMetricGrid
                  key={disk.id}
                  volume={disk}
                  showModeBadge
                  modeNote={
                    s.is_local && usbDriverLabel
                      ? `${disk.device} · ${usbDriverLabel}`
                      : undefined
                  }
                />
              ))}
            </div>
          )}

          {s.is_local && (
            <>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <MetricCard
                  label="Drive & USB Health"
                  value={smart ? (smart.passed ? "SMART OK" : "SMART FAIL") : hddMounted ? "Mounted" : "Offline"}
                  icon={
                    driveHealthy ? (
                      <ShieldCheck aria-hidden="true" className="h-4 w-4 text-emerald-500" />
                    ) : (
                      <AlertTriangle aria-hidden="true" className="h-4 w-4 text-red-500" />
                    )
                  }
                  badge={
                    <StatusBadge
                      label={
                        !hddMounted
                          ? "Unmounted"
                          : hddReadOnly
                          ? "Read-Only"
                          : smart && !smart.passed
                          ? "Check Drive"
                          : usbErrors > 0
                          ? `${usbErrors} USB Alert${usbErrors === 1 ? "" : "s"}`
                          : "0 USB Errors"
                      }
                      tone={hddMounted && driveHealthy ? "healthy" : "critical"}
                    />
                  }
                  sub={
                    smart
                      ? `${smart.device} · ${smart.temp_c}°C · ${smart.power_on_hrs.toLocaleString()} hrs${usbDriverLabel ? ` · ${usbDriverLabel}` : ""}`
                      : usbDriverLabel
                      ? `USB driver: ${usbDriverLabel}`
                      : "Waiting for SMART diagnostics"
                  }
                />
                <MetricCard
                  label="Disk I/O Rate (sda)"
                  value={formatRate(ov.disk_read_bps + ov.disk_write_bps)}
                  icon={<Disc3 aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
                  badge={
                    <span className="font-mono text-xs text-[var(--fg-muted)]">sda</span>
                  }
                  sub={`↓ ${formatRate(ov.disk_read_bps)} · ↑ ${formatRate(ov.disk_write_bps)}`}
                />
              </div>

              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-4">
                  <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <h3 className="text-sm font-semibold text-[var(--fg)]">
                        HDD I/O Throughput (sda)
                      </h3>
                      <p className="font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                        ↓ {formatRate(ov.disk_read_bps)} · ↑ {formatRate(ov.disk_write_bps)}
                      </p>
                    </div>
                    <RangeSelector value={range} onChange={onRangeChange} />
                  </div>
                  <DiskIOChart data={history} height={195} />
                </div>

                <div className="grid grid-cols-1 gap-4">
                  <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-4">
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div className="min-w-0">
                        <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
                          <Disc3 aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                          SMART Drive Health
                        </h3>
                        <p className="mt-1 font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                          {smart
                            ? `${smart.model || smart.device} · ${smart.temp_c}°C · ${smart.error_count} errors`
                            : "Loading SMART diagnostics..."}
                        </p>
                      </div>
                      <Button variant="secondary" size="sm" onClick={() => onNavigate("smart")}>
                        Open SMART
                        <ArrowUpRight aria-hidden="true" className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </div>

                  <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-4">
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div className="min-w-0">
                        <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
                          <Database aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                          PostgreSQL Backups &amp; Snapshots
                        </h3>
                        <p className="mt-1 font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                          {backups
                            ? `${backups.db_name} · ${backups.daily_count} daily / ${backups.weekly_count} weekly · ${formatBytes(backups.total_size_b)} · Last ${backups.last_backup_age_hours >= 0 ? `${backups.last_backup_age_hours}h ago` : "none"}`
                            : "Loading backup status..."}
                        </p>
                      </div>
                      <Button variant="secondary" size="sm" onClick={() => onNavigate("backups")}>
                        Open Backups
                        <ArrowUpRight aria-hidden="true" className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </div>
                </div>
              </div>
            </>
          )}
        </section>
      )}

      {!s.is_local && (
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold text-[var(--fg)]">
                Disk I/O Throughput · {s.name}
              </h3>
              <p className="font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                ↓ {formatRate(ov.disk_read_bps)} · ↑ {formatRate(ov.disk_write_bps)}
              </p>
            </div>
            <RangeSelector value={range} onChange={onRangeChange} />
          </div>
          <DiskIOChart data={history} height={195} />
        </section>
      )}
    </div>
  );
}
