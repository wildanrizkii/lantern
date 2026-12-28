import { useMemo, useState } from "react";
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  Bell,
  Clock,
  Cpu,
  HardDrive,
  MemoryStick,
  Network,
  Pencil,
  Plus,
  Server,
  Settings,
  Thermometer,
  Trash2,
} from "lucide-react";
import type {
  AlertsReport,
  BackupReport,
  FleetNode,
  HistoryPoint,
  HistoryRange,
  NavTab,
  NodeRole,
  NodeSummary,
  NotificationSettings,
  TelegramLogEntry,
} from "../../types";
import { formatBytes, formatRate, formatUptime } from "../../types";
import { Button } from "../ui/Button";
import { Switch } from "../ui/Switch";
import { DockerFleetPanel } from "../shared/DockerFleetPanel";
import { MetricCard } from "../shared/MetricCard";
import { AddNodeDialog, DeleteNodeDialog, EditNodeDialog, WaitingNodeCard } from "../shared/NodeDialogs";
import { ServicesPanel } from "../shared/ServicesPanel";
import { StatusBadge } from "../shared/StatusBadge";
import {
  CpuMemoryChart,
  MemoryOnlyChart,
  NetworkChart,
  PerCoreBars,
  RangeSelector,
} from "../shared/TelemetryCharts";

interface Props {
  activeNode: FleetNode;
  totalNodes: number;
  onlineNodes: number;
  history: HistoryPoint[];
  range: HistoryRange;
  onRangeChange: (r: HistoryRange) => void;
  alerts?: AlertsReport;
  recentNotifs?: TelegramLogEntry[];
  notifSettings?: NotificationSettings;
  backups?: BackupReport;
  issuedTokens: Record<string, string>;
  authEnabled: boolean;
  dark: boolean;
  onToggleDark: (dark: boolean) => void;
  onAckAlert: (key: string, ack: boolean) => void;
  onNavigate: (tab: NavTab, nodeId?: string) => void;
  onRefresh: () => void;
  onNodesChanged: () => void;
  onTokenIssued: (nodeId: string, token: string) => void;
}

export function OverviewView({
  activeNode,
  totalNodes,
  onlineNodes,
  history,
  range,
  onRangeChange,
  alerts,
  recentNotifs = [],
  notifSettings,
  backups,
  issuedTokens,
  authEnabled,
  dark,
  onToggleDark,
  onAckAlert,
  onNavigate,
  onRefresh,
  onNodesChanged,
  onTokenIssued,
}: Props) {
  const [addOpen, setAddOpen] = useState(false);
  const [editNode, setEditNode] = useState<NodeSummary | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<NodeSummary | null>(null);

  const s = activeNode.summary;
  const ov = activeNode.overview;
  const role: NodeRole = s.role ?? (s.is_local ? "stb" : "vps");
  const socThreshold = notifSettings?.soc_temp_threshold ?? 70;

  const nodeAlerts = useMemo(
    () => (alerts?.active ?? []).filter((a) => !a.node_id || a.node_id === s.id),
    [alerts, s.id]
  );
  const unackedNodeAlerts = nodeAlerts.filter((a) => !a.acknowledged).length;

  const memPct = ov && ov.mem_total_b > 0 ? (ov.mem_used_b / ov.mem_total_b) * 100 : 0;
  const swapPct = ov && ov.swap_total_b > 0 ? (ov.swap_used_b / ov.swap_total_b) * 100 : 0;

  const diskSummary = useMemo(() => {
    const disks = ov?.disks ?? [];
    const total = disks.reduce((acc, d) => acc + d.total_b, 0);
    const used = disks.reduce((acc, d) => acc + d.used_b, 0);
    return {
      disks,
      total,
      used,
      free: Math.max(total - used, 0),
      pct: total > 0 ? (used / total) * 100 : 0,
    };
  }, [ov?.disks]);

  const primaryIP =
    ov?.network_info?.ips?.find((i) => i.kind === "tailscale")?.ip ??
    ov?.network_info?.ips?.[0]?.ip;

  const runningContainers = (ov?.containers ?? []).filter((c) => c.state === "running").length;
  const activeServices = (ov?.services ?? []).filter((svc) => svc.state === "active").length;

  return (
    <div className="space-y-5">
      {/* Active Node Context Strip */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge label={role.toUpperCase()} tone="info" dot={false} />
            <h2 className="truncate text-sm font-semibold text-[var(--fg)]">{s.name}</h2>
            <StatusBadge label={s.status} />
            {primaryIP && (
              <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                {primaryIP}
              </span>
            )}
          </div>
          <p className="mt-0.5 truncate font-mono text-[11px] text-[var(--fg-muted)]">
            {ov
              ? `${ov.os} · Kernel ${ov.kernel} · ${ov.arch} · ${ov.cpu_cores} cores · ${formatBytes(ov.mem_total_b)} RAM`
              : `${s.is_local ? "Local Hub" : `Remote Agent (${s.id})`} · Awaiting telemetry`}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <Button variant="secondary" size="sm" onClick={() => onNavigate(role === "stb" ? "stb" : "vps", s.id)}>
            {role === "stb" ? "STB Details" : "VPS Details"}
            <ArrowUpRight aria-hidden="true" className="h-3.5 w-3.5" />
          </Button>
          <Button variant="secondary" size="sm" onClick={() => setEditNode(s)}>
            <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
            Edit
          </Button>
          {!s.is_local && (
            <Button
              variant="danger"
              size="sm"
              onClick={() => setDeleteTarget(s)}
              className="border border-red-500/30 bg-red-500/10 text-red-600 dark:text-red-400"
            >
              <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
              Remove
            </Button>
          )}
          <Button variant="secondary" size="sm" onClick={() => setAddOpen(true)}>
            <Plus aria-hidden="true" className="h-3.5 w-3.5" />
            Add Node
          </Button>
          <Button variant="ghost" size="sm" onClick={() => onNavigate("servers")}>
            <Server aria-hidden="true" className="h-3.5 w-3.5" />
            All Servers ({onlineNodes}/{totalNodes})
          </Button>
        </div>
      </div>

      {/* Preserved local health banners (only when viewing local hub node) */}
      {s.is_local && ov?.lazy_init_running && (
        <div className="rounded-xl border border-amber-500/35 bg-amber-500/10 px-4 py-3 text-xs text-amber-800 dark:text-amber-200">
          <strong>ext4lazyinit is still running</strong> in the background to initialize inode tables on the HDD. Extra drive noise during this one-time pass is normal.
        </div>
      )}
      {s.is_local && ov && !ov.hdd_mounted && (
        <div className="rounded-xl border border-red-500/35 bg-red-500/10 px-4 py-3 text-xs text-red-700 dark:text-red-300">
          <strong>/mnt/storage is not mounted.</strong> Check the USB HDD connection before the next scheduled backup.
        </div>
      )}
      {s.is_local && ov?.hdd_mounted && ov.hdd_mount_mode === "ro" && (
        <div className="rounded-xl border border-red-500/35 bg-red-500/10 px-4 py-3 text-xs text-red-700 dark:text-red-300">
          <strong>/mnt/storage is mounted read-only (ro).</strong> Inspect <code>dmesg</code> and run <code>fsck.ext4</code> on <code>/dev/sda1</code>.
        </div>
      )}

      {!ov ? (
        <WaitingNodeCard
          nodeId={s.id}
          issuedToken={issuedTokens[s.id]}
          onTokenIssued={onTokenIssued}
          onRotated={onNodesChanged}
        />
      ) : (
        <>
          {/* 4 Per-Node KPI Cards */}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <MetricCard
              label="CPU Utilization"
              value={`${ov.cpu_percent.toFixed(1)}%`}
              icon={<Cpu aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
              badge={
                <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                  Load {ov.load_avg[0].toFixed(2)}
                </span>
              }
              percent={ov.cpu_percent}
              sub={`${ov.cpu_freq_mhz > 0 ? `${ov.cpu_freq_mhz} MHz · ` : ""}${ov.cpu_cores} cores · ${ov.arch}`}
            />
            <MetricCard
              label="Memory"
              value={`${memPct.toFixed(1)}%`}
              icon={<MemoryStick aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
              badge={
                <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                  {formatBytes(ov.mem_used_b)}
                </span>
              }
              percent={memPct}
              sub={`of ${formatBytes(ov.mem_total_b)} · swap ${swapPct.toFixed(0)}%`}
            />
            {ov.soc_temp_c > 0 ? (
              <MetricCard
                label="SoC Temperature"
                value={`${ov.soc_temp_c.toFixed(1)}°C`}
                icon={<Thermometer aria-hidden="true" className="h-4 w-4 text-amber-500" />}
                badge={
                  <StatusBadge
                    label={ov.soc_temp_c >= socThreshold ? "Warning" : "Nominal"}
                    tone={ov.soc_temp_c >= socThreshold ? "warning" : "healthy"}
                  />
                }
                percent={Math.min(ov.soc_temp_c, 100)}
                tone={ov.soc_temp_c >= socThreshold ? "warning" : "healthy"}
                sub={`Threshold ${socThreshold}°C · ${runningContainers} containers · ${activeServices} units`}
              />
            ) : (
              <MetricCard
                label="Active Workloads"
                value={String(runningContainers + activeServices)}
                icon={<Activity aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
                badge={
                  <StatusBadge
                    label={unackedNodeAlerts > 0 ? `${unackedNodeAlerts} alert` : "Nominal"}
                    tone={unackedNodeAlerts > 0 ? "warning" : "healthy"}
                  />
                }
                sub={`${runningContainers} containers · ${activeServices} systemd units`}
              />
            )}
            <MetricCard
              label="Uptime"
              value={formatUptime(ov.uptime_sec)}
              icon={<Clock aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
              badge={
                unackedNodeAlerts > 0 ? (
                  <StatusBadge label={`${unackedNodeAlerts} alert`} tone="warning" />
                ) : (
                  <StatusBadge label="Healthy" tone="healthy" />
                )
              }
              sub={
                ov.network_info?.internet_ok
                  ? `Ping ${ov.network_info.ping_ms.toFixed(1)} ms · ↓ ${formatRate(ov.net_rx_bps)}`
                  : `↓ ${formatRate(ov.net_rx_bps)} · ↑ ${formatRate(ov.net_tx_bps)}`
              }
            />
          </div>

          {/* Performance Metrics Charts (Single Node Only) */}
          <section className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <h2 className="text-sm font-semibold tracking-tight text-[var(--fg)]">
                  Performance Telemetry
                </h2>
                <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                  {s.name} · {history.length} samples
                </span>
              </div>
              <RangeSelector value={range} onChange={onRangeChange} />
            </div>

            <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h3 className="flex items-center gap-1.5 text-sm font-semibold text-[var(--fg)]">
                      <Cpu aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                      CPU &amp; Memory Utilization
                    </h3>
                    <p className="mt-0.5 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                      CPU {ov.cpu_percent.toFixed(1)}% · RAM {memPct.toFixed(1)}%
                      {ov.soc_temp_c > 0 ? ` · SoC ${ov.soc_temp_c.toFixed(1)}°C` : ""}
                    </p>
                  </div>
                  {ov.cpu_freq_mhz > 0 && (
                    <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                      {ov.cpu_freq_mhz} MHz
                    </span>
                  )}
                </div>
                <CpuMemoryChart data={history} height={200} />
                {ov.cpu_per_core && ov.cpu_per_core.length > 0 && (
                  <div className="mt-3 border-t border-[var(--border)] pt-3">
                    <PerCoreBars cores={ov.cpu_per_core} />
                  </div>
                )}
              </div>

              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h3 className="flex items-center gap-1.5 text-sm font-semibold text-[var(--fg)]">
                      <MemoryStick aria-hidden="true" className="h-4 w-4 text-emerald-500" />
                      Memory Allocation
                    </h3>
                    <p className="mt-0.5 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                      {formatBytes(ov.mem_used_b)} used · {formatBytes(Math.max(ov.mem_total_b - ov.mem_used_b, 0))} free ({formatBytes(ov.mem_total_b)})
                    </p>
                  </div>
                  <span className="font-mono text-sm font-semibold text-[var(--fg)] tabular-nums">
                    {memPct.toFixed(1)}%
                  </span>
                </div>
                <MemoryOnlyChart data={history} height={200} />
                <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border)] pt-3 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                  <span>
                    Cached: <strong className="text-[var(--fg)]">{ov.mem_cached_b ? formatBytes(ov.mem_cached_b) : "—"}</strong>
                  </span>
                  <span>
                    Swap: <strong className="text-[var(--fg)]">{formatBytes(ov.swap_used_b)} / {formatBytes(ov.swap_total_b)}</strong>
                  </span>
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                <div className="mb-3 flex items-center justify-between gap-2">
                  <div>
                    <h3 className="flex items-center gap-1.5 text-sm font-semibold text-[var(--fg)]">
                      <HardDrive aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                      Storage &amp; Filesystems
                    </h3>
                    <p className="mt-0.5 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                      {formatBytes(diskSummary.used)} used · {formatBytes(diskSummary.free)} available of {formatBytes(diskSummary.total)}
                    </p>
                  </div>
                  <Button variant="ghost" size="sm" onClick={() => onNavigate("storage")}>
                    Details
                  </Button>
                </div>
                <div className="mb-3">
                  <div className="mb-1 flex justify-between font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                    <span>{s.name} Volumes</span>
                    <span className="text-[var(--fg)]">{diskSummary.pct.toFixed(1)}%</span>
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
                    <div
                      className={`h-full rounded-full ${
                        diskSummary.pct >= 85 ? "bg-red-500" : diskSummary.pct >= 70 ? "bg-amber-500" : "bg-[var(--accent)]"
                      }`}
                      style={{ width: `${Math.min(Math.max(diskSummary.pct, 2), 100)}%` }}
                    />
                  </div>
                </div>
                <div className="space-y-2 border-t border-[var(--border)] pt-3">
                  {diskSummary.disks.map((d) => (
                    <div key={d.mount_point} className="flex items-center justify-between gap-2 text-xs">
                      <div className="min-w-0">
                        <span className="font-mono font-medium text-[var(--fg)]">{d.device}</span>
                        <span className="ml-2 text-[11px] text-[var(--fg-muted)]">
                          {d.label} · {d.mount_point}
                        </span>
                      </div>
                      <span className="shrink-0 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                        {formatBytes(d.used_b)} / {formatBytes(d.total_b)} ({d.percent.toFixed(1)}%)
                      </span>
                    </div>
                  ))}
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h3 className="flex items-center gap-1.5 text-sm font-semibold text-[var(--fg)]">
                      <Network aria-hidden="true" className="h-4 w-4 text-emerald-500" />
                      Network Throughput
                    </h3>
                    <p className="mt-0.5 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                      ↓ {formatRate(ov.net_rx_bps)} · ↑ {formatRate(ov.net_tx_bps)}
                    </p>
                  </div>
                  <Button variant="ghost" size="sm" onClick={() => onNavigate("network")}>
                    Interfaces
                  </Button>
                </div>
                <NetworkChart data={history} height={185} />
              </div>
            </div>
          </section>

          {/* Workloads strictly for activeNode */}
          <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
            <DockerFleetPanel
              fleet={[activeNode]}
              authEnabled={authEnabled}
              onRefresh={onRefresh}
              compact
              onViewAll={() => onNavigate("docker")}
            />
            <ServicesPanel
              fleet={[activeNode]}
              vpsCheck={s.is_local ? backups?.vps_check : undefined}
              authEnabled={authEnabled}
              onRefresh={onRefresh}
              compact
              onViewAll={() => onNavigate("services")}
            />
          </div>

          {/* Alerts Preview & Quick Preferences */}
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 lg:col-span-2">
              <div className="mb-3 flex items-center justify-between gap-2">
                <h2 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
                  <Bell aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                  Node Alerts &amp; Recent Events
                </h2>
                <Button variant="ghost" size="sm" onClick={() => onNavigate("alerts")}>
                  Open timeline
                </Button>
              </div>

              {nodeAlerts.length === 0 && (!s.is_local || recentNotifs.length === 0) ? (
                <p className="py-4 text-xs text-[var(--fg-muted)]">
                  No active threshold warnings for {s.name}.
                </p>
              ) : (
                <div className="divide-y divide-[var(--border)]">
                  {nodeAlerts.slice(0, 3).map((a) => (
                    <div key={a.key} className="flex flex-wrap items-center justify-between gap-2 py-2.5 first:pt-0">
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <StatusBadge label={a.severity} tone={a.severity === "critical" ? "critical" : "warning"} />
                          <span className="text-xs font-medium text-[var(--fg)]">{a.title}</span>
                        </div>
                        <p className="mt-0.5 text-xs text-[var(--fg-muted)]">{a.message}</p>
                      </div>
                      <Button variant="secondary" size="sm" onClick={() => onAckAlert(a.key, !a.acknowledged)}>
                        {a.acknowledged ? "Acknowledged" : "Acknowledge"}
                      </Button>
                    </div>
                  ))}
                  {s.is_local &&
                    recentNotifs.slice(0, 3).map((n, idx) => (
                      <div key={`${n.time}-${idx}`} className="flex flex-wrap items-center justify-between gap-2 py-2.5 last:pb-0 text-xs">
                        <div className="flex min-w-0 flex-1 items-center gap-2">
                          <StatusBadge label={n.type} tone={n.status === "ok" ? "healthy" : "warning"} />
                          <span className="truncate text-[var(--fg)]">{n.message}</span>
                        </div>
                        <span className="shrink-0 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                          {n.time}
                        </span>
                      </div>
                    ))}
                </div>
              )}
            </section>

            <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
              <div className="mb-3 flex items-center justify-between gap-2">
                <h2 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
                  <Settings aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                  Quick Preferences
                </h2>
                <Button variant="ghost" size="sm" onClick={() => onNavigate("settings")}>
                  Configure
                </Button>
              </div>
              <div className="space-y-3 text-xs">
                <div className="flex items-center justify-between gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/60 px-3 py-2.5">
                  <div>
                    <div className="font-medium text-[var(--fg)]">Dark Mode Interface</div>
                    <div className="text-[11px] text-[var(--fg-muted)]">High-contrast charcoal surfaces</div>
                  </div>
                  <Switch checked={dark} onCheckedChange={onToggleDark} ariaLabel="Toggle dark mode" />
                </div>
                <div className="flex items-center justify-between gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/60 px-3 py-2.5">
                  <div className="flex items-center gap-2">
                    <AlertTriangle aria-hidden="true" className="h-4 w-4 text-amber-500" />
                    <div>
                      <div className="font-medium text-[var(--fg)]">SoC Thermal Limit</div>
                      <div className="text-[11px] text-[var(--fg-muted)]">Watchdog warning trigger</div>
                    </div>
                  </div>
                  <span className="font-mono font-semibold text-[var(--fg)] tabular-nums">{socThreshold}°C</span>
                </div>
                <div className="flex flex-wrap gap-1.5 pt-1">
                  <Button variant="secondary" size="sm" onClick={() => onNavigate("backups")}>
                    Backups
                  </Button>
                  <Button variant="secondary" size="sm" onClick={() => onNavigate("smart")}>
                    SMART Health
                  </Button>
                  <Button variant="secondary" size="sm" onClick={() => onNavigate("audit")}>
                    Audit Log
                  </Button>
                </div>
              </div>
            </section>
          </div>
        </>
      )}

      <AddNodeDialog
        open={addOpen}
        defaultRole={role}
        onOpenChange={setAddOpen}
        onCreated={(id, tok, createdRole) => {
          onTokenIssued(id, tok);
          onNavigate(createdRole === "stb" ? "stb" : "vps", id);
          onNodesChanged();
        }}
      />

      <EditNodeDialog
        node={editNode}
        onClose={() => setEditNode(null)}
        onChanged={onNodesChanged}
        onTokenIssued={onTokenIssued}
        onRequestDelete={(n) => setDeleteTarget(n)}
      />

      <DeleteNodeDialog
        node={deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onDeleted={() => {
          onNavigate("overview", "local");
          onNodesChanged();
        }}
      />
    </div>
  );
}
