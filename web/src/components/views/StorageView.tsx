import { useMemo } from "react";
import { ArrowUpRight, Database, Disc3, HardDrive, ShieldCheck } from "lucide-react";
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
import { WaitingNodeCard } from "../shared/NodeDialogs";
import { StatusBadge } from "../shared/StatusBadge";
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

  const disks = useMemo(() => {
    if (!ov) return [];
    return (ov.disks ?? []).map((d) => ({
      id: `${s.id}:${d.mount_point}`,
      label: d.label,
      device: d.device,
      mountPoint: d.mount_point,
      fsType: d.fs_type || "",
      totalB: d.total_b,
      usedB: d.used_b,
      freeB: d.free_b,
      percent: d.percent,
      mountMode: s.is_local && d.mount_point === "/mnt/storage" ? ov.hdd_mount_mode : "rw",
    }));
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

  const total = disks.reduce((acc, d) => acc + d.totalB, 0);
  const used = disks.reduce((acc, d) => acc + d.usedB, 0);
  const free = disks.reduce((acc, d) => acc + d.freeB, 0);
  const pct = total > 0 ? (used / total) * 100 : 0;
  const usbErrors = s.is_local ? (ov.usb_watchdog.reset_count ?? 0) + (ov.usb_watchdog.error_count ?? 0) : 0;

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          label={`${s.name} Capacity`}
          value={formatBytes(total)}
          icon={<HardDrive aria-hidden="true" className="h-4 w-4" />}
          badge={<span className="font-mono text-xs text-[var(--fg-muted)]">{disks.length} Volume(s)</span>}
          sub="Mounted filesystems on active node"
        />
        <MetricCard
          label="Used Space"
          value={formatBytes(used)}
          icon={<HardDrive aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          badge={<span className="font-mono text-xs text-[var(--accent)] tabular-nums">{pct.toFixed(1)}%</span>}
          percent={pct}
          sub={`${formatBytes(free)} available`}
        />
        <MetricCard
          label="Drive & FS Health"
          value={s.is_local && smart ? (smart.passed ? "SMART OK" : "SMART FAIL") : "Mounted"}
          icon={<ShieldCheck aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
          badge={
            <StatusBadge
              label={
                s.is_local
                  ? usbErrors === 0 && (!smart || smart.passed)
                    ? "0 Errors"
                    : "Check Drive"
                  : pct >= 85
                  ? "High Usage"
                  : "Nominal"
              }
              tone={
                s.is_local
                  ? usbErrors === 0 && (!smart || smart.passed)
                    ? "healthy"
                    : "critical"
                  : pct >= 85
                  ? "warning"
                  : "healthy"
              }
            />
          }
          sub={
            s.is_local && smart
              ? `${smart.device} · ${smart.temp_c}°C · ${smart.power_on_hrs.toLocaleString()} hrs`
              : `${disks.length} mounted block volume(s)`
          }
        />
        <MetricCard
          label="Disk I/O Rate"
          value={formatRate(ov.disk_read_bps + ov.disk_write_bps)}
          icon={<Disc3 aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          sub={`↓ ${formatRate(ov.disk_read_bps)} · ↑ ${formatRate(ov.disk_write_bps)}`}
        />
      </div>

      {/* Filesystems & Block Devices Table */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold text-[var(--fg)]">
              Filesystems &amp; Block Devices · {s.name}
            </h2>
            <span className="font-mono text-xs text-[var(--fg-muted)]">{disks.length} mount(s)</span>
          </div>
        </div>

        <div tabIndex={0} role="region" aria-label="Filesystems and block devices table" className="overflow-x-auto">
          <table className="w-full min-w-[600px] border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[var(--border)] text-[11px] text-[var(--fg-muted)]">
                <th scope="col" className="py-2 pr-3 font-medium">Device</th>
                <th scope="col" className="py-2 pr-3 font-medium">Mount &amp; Type</th>
                <th scope="col" className="py-2 pr-3 font-medium">Health</th>
                <th scope="col" className="py-2 pr-3 text-right font-medium">Used / Total</th>
                <th scope="col" className="py-2 text-right font-medium">Utilization</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {disks.map((d) => {
                const isRO = d.mountMode === "ro";
                const healthLabel = isRO
                  ? "Read-Only"
                  : d.percent >= 85
                  ? "Critical"
                  : d.percent >= 70
                  ? "Warning"
                  : "Healthy";
                return (
                  <tr key={d.id} className="transition-colors hover:bg-[var(--surface-elevated)]/40">
                    <td className="py-2.5 pr-3">
                      <div className="font-mono font-medium text-[var(--fg)]">{d.device}</div>
                      <div className="text-[11px] text-[var(--fg-muted)]">{d.label}</div>
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-[var(--fg-muted)]">
                      {d.fsType ? `${d.mountPoint} · ${d.fsType}` : d.mountPoint}
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge
                        label={healthLabel}
                        tone={isRO || d.percent >= 85 ? "critical" : d.percent >= 70 ? "warning" : "healthy"}
                      />
                    </td>
                    <td className="py-2.5 pr-3 text-right font-mono tabular-nums text-[var(--fg)]">
                      {formatBytes(d.usedB)} / {formatBytes(d.totalB)}
                    </td>
                    <td className="py-2.5 text-right font-mono font-semibold tabular-nums text-[var(--accent)]">
                      {d.percent.toFixed(1)}%
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>

      {/* Volume I/O Throughput + Local Hub SMART & Backup Summaries */}
      <div className={`grid grid-cols-1 gap-4 ${s.is_local ? "lg:grid-cols-2" : ""}`}>
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold text-[var(--fg)]">Volume I/O Throughput · {s.name}</h3>
              <p className="font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                ↓ {formatRate(ov.disk_read_bps)} · ↑ {formatRate(ov.disk_write_bps)}
              </p>
            </div>
            <RangeSelector value={range} onChange={onRangeChange} />
          </div>
          <DiskIOChart data={history} height={195} />
        </section>

        {s.is_local && (
          <div className="grid grid-cols-1 gap-4">
            <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
                    <Disc3 aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                    SMART Drive Health
                  </h3>
                  <p className="mt-1 font-mono text-xs text-[var(--fg-muted)]">
                    {smart ? `${smart.model || smart.device} · ${smart.temp_c}°C · ${smart.error_count} errors` : "Loading SMART diagnostics..."}
                  </p>
                </div>
                <Button variant="secondary" size="sm" onClick={() => onNavigate("smart")}>
                  Open SMART
                  <ArrowUpRight aria-hidden="true" className="h-3.5 w-3.5" />
                </Button>
              </div>
            </section>

            <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
              <div className="flex items-start justify-between gap-2">
                <div>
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
            </section>
          </div>
        )}
      </div>
    </div>
  );
}
