import { useMemo, useState } from "react";
import {
  Clock,
  Cpu,
  ListOrdered,
  MemoryStick,
  Pencil,
  Plus,
  ShieldAlert,
  ShieldCheck,
  Thermometer,
  Trash2,
} from "lucide-react";
import type {
  FleetNode,
  HistoryPoint,
  HistoryRange,
  NavTab,
  NodeSummary,
  SmartReport,
} from "../../types";
import { formatBytes, formatRate, formatUptime } from "../../types";
import { Button } from "../ui/Button";
import { Select } from "../ui/Select";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";
import { MetricCard } from "../shared/MetricCard";
import { AddNodeDialog, DeleteNodeDialog, EditNodeDialog, WaitingNodeCard } from "../shared/NodeDialogs";
import { StatusBadge } from "../shared/StatusBadge";
import { PerCoreBars, RangeSelector, ThermalChart } from "../shared/TelemetryCharts";

type ProcSort = "cpu" | "mem";

const PROC_SORT_TABS: TabItem<ProcSort>[] = [
  { value: "cpu", label: "CPU" },
  { value: "mem", label: "Memory" },
];

interface Props {
  fleet: FleetNode[];
  selectedNode: string;
  onSelectNode: (id: string) => void;
  onNavigate: (tab: NavTab, nodeId?: string) => void;
  history: HistoryPoint[];
  smart?: SmartReport;
  range: HistoryRange;
  socThreshold: number;
  onRangeChange: (r: HistoryRange) => void;
  issuedTokens: Record<string, string>;
  onTokenIssued: (nodeId: string, token: string) => void;
  onNodesChanged: () => void;
}

export function StbMonitoringView({
  fleet,
  selectedNode,
  onSelectNode,
  onNavigate,
  history,
  smart,
  range,
  socThreshold,
  onRangeChange,
  issuedTokens,
  onTokenIssued,
  onNodesChanged,
}: Props) {
  const [procSort, setProcSort] = useState<ProcSort>("cpu");
  const [addOpen, setAddOpen] = useState(false);
  const [editNode, setEditNode] = useState<NodeSummary | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<NodeSummary | null>(null);

  const stbNodes = useMemo(
    () => fleet.filter((n) => (n.summary.role ?? (n.summary.is_local ? "stb" : "vps")) === "stb"),
    [fleet]
  );

  const activeSTB =
    stbNodes.find((n) => n.summary.id === selectedNode) ?? stbNodes[0] ?? null;
  const overview = activeSTB?.overview;

  const sortedProcesses = useMemo(() => {
    const list = [...(overview?.top_processes ?? [])];
    if (procSort === "mem") {
      list.sort((a, b) => b.mem_rss_b - a.mem_rss_b);
    } else {
      list.sort((a, b) => b.cpu_percent - a.cpu_percent);
    }
    return list;
  }, [overview?.top_processes, procSort]);

  if (!activeSTB) {
    return (
      <div className="space-y-4">
        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-6 text-center">
          <div className="mx-auto mb-3 flex h-11 w-11 items-center justify-center rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)] text-[var(--accent)]">
            <Cpu aria-hidden="true" className="h-5 w-5" />
          </div>
          <h2 className="text-base font-semibold text-[var(--fg)]">No STB / ARM64 Nodes Registered</h2>
          <p className="mx-auto mt-1.5 max-w-md text-xs leading-relaxed text-[var(--fg-muted)]">
            Register an STB or ARM64 board to monitor SoC temperature, per-core load, zram memory, and local workloads. You can also change an existing node&apos;s category to STB from Servers.
          </p>
          <div className="mt-4">
            <Button variant="primary" size="md" onClick={() => setAddOpen(true)}>
              <Plus aria-hidden="true" className="h-4 w-4" />
              Register STB Node
            </Button>
          </div>
        </div>

        <AddNodeDialog
          open={addOpen}
          defaultRole="stb"
          onOpenChange={setAddOpen}
          onCreated={(id, tok, createdRole) => {
            onTokenIssued(id, tok);
            onNavigate(createdRole === "stb" ? "stb" : "vps", id);
            onNodesChanged();
          }}
        />
      </div>
    );
  }

  const isLocal = activeSTB.summary.is_local;
  const primaryIP =
    overview?.network_info?.ips?.find((i) => i.kind === "tailscale")?.ip ??
    overview?.network_info?.ips?.[0]?.ip;

  return (
    <div className="space-y-5">
      {/* STB Node Context Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-2.5">
        <div className="flex flex-wrap items-center gap-2.5">
          <span className="text-xs font-medium text-[var(--fg-muted)]">STB Node</span>
          {stbNodes.length > 1 ? (
            <Select
              ariaLabel="Select STB node"
              value={activeSTB.summary.id}
              onValueChange={onSelectNode}
              options={stbNodes.map((n) => ({
                value: n.summary.id,
                label: `${n.summary.name} (${n.summary.status})`,
              }))}
              className="min-w-[190px]"
            />
          ) : (
            <span className="text-sm font-semibold text-[var(--fg)]">{activeSTB.summary.name}</span>
          )}
          <StatusBadge label={activeSTB.summary.status} />
          {primaryIP && (
            <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">{primaryIP}</span>
          )}
        </div>
        <div className="flex items-center gap-1.5">
          <Button variant="secondary" size="sm" onClick={() => setEditNode(activeSTB.summary)}>
            <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
            Edit
          </Button>
          {!activeSTB.summary.is_local && (
            <Button
              variant="danger"
              size="sm"
              onClick={() => setDeleteTarget(activeSTB.summary)}
              className="border border-red-500/30 bg-red-500/10 text-red-600 dark:text-red-400"
            >
              <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
              Remove
            </Button>
          )}
          <Button variant="secondary" size="sm" onClick={() => setAddOpen(true)}>
            <Plus aria-hidden="true" className="h-3.5 w-3.5" />
            Add STB Node
          </Button>
        </div>
      </div>

      {!overview ? (
        <WaitingNodeCard
          nodeId={activeSTB.summary.id}
          issuedToken={issuedTokens[activeSTB.summary.id]}
          onTokenIssued={onTokenIssued}
          onRotated={onNodesChanged}
        />
      ) : (
        (() => {
          const memPct = overview.mem_total_b > 0 ? (overview.mem_used_b / overview.mem_total_b) * 100 : 0;
          const swapPct = overview.swap_total_b > 0 ? (overview.swap_used_b / overview.swap_total_b) * 100 : 0;
          const isWarm = overview.soc_temp_c >= socThreshold;
          const wd = overview.usb_watchdog;
          const usbHealthy = wd.reset_count === 0 && wd.error_count === 0;

          return (
            <>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
                <MetricCard
                  label="SoC Temperature"
                  value={overview.soc_temp_c > 0 ? `${overview.soc_temp_c.toFixed(1)}°C` : "—"}
                  icon={<Thermometer aria-hidden="true" className="h-4 w-4 text-amber-500" />}
                  badge={
                    <StatusBadge
                      label={isWarm ? "Warning" : "Nominal"}
                      tone={isWarm ? "warning" : "healthy"}
                    />
                  }
                  percent={overview.soc_temp_c > 0 ? Math.min(overview.soc_temp_c, 100) : undefined}
                  tone={isWarm ? "warning" : "healthy"}
                  sub={`Threshold ${socThreshold}°C · ${isLocal && smart ? `HDD ${smart.temp_c}°C` : "Passive cooling"}`}
                />
                <MetricCard
                  label="ARM64 CPU Load"
                  value={`${overview.cpu_percent.toFixed(1)}%`}
                  icon={<Cpu aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
                  badge={
                    overview.cpu_freq_mhz > 0 ? (
                      <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                        {(overview.cpu_freq_mhz / 1000).toFixed(2)} GHz
                      </span>
                    ) : undefined
                  }
                  percent={overview.cpu_percent}
                  sub={overview.cpu_model || `${overview.cpu_cores} cores · ${overview.arch}`}
                />
                <MetricCard
                  label="RAM & zram"
                  value={formatBytes(overview.mem_used_b)}
                  icon={<MemoryStick aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
                  badge={
                    <span className="font-mono text-xs text-amber-600 tabular-nums dark:text-amber-400">
                      {memPct.toFixed(1)}%
                    </span>
                  }
                  percent={memPct}
                  sub={`of ${formatBytes(overview.mem_total_b)} RAM · zram ${swapPct.toFixed(0)}%`}
                />
                <MetricCard
                  label="Node Uptime"
                  value={formatUptime(overview.uptime_sec)}
                  icon={<Clock aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
                  badge={<span className="font-mono text-[11px] text-emerald-600 dark:text-emerald-400">{overview.arch}</span>}
                  sub={`${overview.os} · ${overview.kernel}`}
                />
              </div>

              <section className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-sm font-semibold text-[var(--fg)]">
                      {activeSTB.summary.name} Telemetry
                    </h2>
                    <span className="font-mono text-xs text-[var(--fg-muted)]">
                      {overview.kernel} · {overview.arch}
                    </span>
                  </div>
                  <RangeSelector value={range} onChange={onRangeChange} />
                </div>

                <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                  <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                    <div className="mb-3 flex items-center justify-between gap-2">
                      <div>
                        <h3 className="text-sm font-semibold text-[var(--fg)]">SoC &amp; Thermal Trend</h3>
                        <p className="text-xs text-[var(--fg-muted)]">
                          Warning threshold {socThreshold}°C · thermal_zone sensors
                        </p>
                      </div>
                      <span
                        className={`font-mono text-xs font-semibold tabular-nums ${
                          isWarm ? "text-amber-600 dark:text-amber-400" : "text-emerald-600 dark:text-emerald-400"
                        }`}
                      >
                        Now {overview.soc_temp_c.toFixed(1)}°C
                      </span>
                    </div>
                    <ThermalChart data={history} thresholdC={socThreshold} height={205} />
                    <dl className="mt-3 grid grid-cols-3 gap-3 border-t border-[var(--border)] pt-3 font-mono text-xs tabular-nums">
                      <div>
                        <dt className="font-sans text-[11px] text-[var(--fg-muted)]">SoC Thermal</dt>
                        <dd className="mt-0.5 font-semibold text-amber-600 dark:text-amber-400">
                          {overview.soc_temp_c.toFixed(1)}°C
                        </dd>
                      </div>
                      <div>
                        <dt className="font-sans text-[11px] text-[var(--fg-muted)]">HDD Drive</dt>
                        <dd className="mt-0.5 font-semibold text-[var(--fg)]">
                          {isLocal && smart ? `${smart.temp_c}°C` : "—"}
                        </dd>
                      </div>
                      <div>
                        <dt className="font-sans text-[11px] text-[var(--fg-muted)]">Warning Limit</dt>
                        <dd className="mt-0.5 font-semibold text-[var(--fg)]">{socThreshold}.0°C</dd>
                      </div>
                    </dl>
                  </div>

                  <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                    <div className="mb-4 flex items-center justify-between gap-2">
                      <div>
                        <h3 className="text-sm font-semibold text-[var(--fg)]">ARM64 Per-Core Utilization</h3>
                        <p className="text-xs text-[var(--fg-muted)]">
                          {overview.cpu_cores} cores
                          {overview.cpu_freq_mhz > 0 ? ` · ${overview.cpu_freq_mhz} MHz` : ""} · Load{" "}
                          {overview.load_avg.map((v) => v.toFixed(2)).join(" / ")}
                        </p>
                      </div>
                      <span className="font-mono text-xs text-[var(--accent)] tabular-nums">
                        {overview.cpu_percent.toFixed(1)}% Avg
                      </span>
                    </div>
                    <PerCoreBars
                      cores={overview.cpu_per_core}
                      coreLabel={overview.arch === "arm64" ? "ARM64" : undefined}
                      layout="stack"
                    />
                  </div>
                </div>
              </section>

              {isLocal && (
                <>
                  <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-3 text-xs">
                    <div className="flex flex-wrap items-center gap-2.5">
                      {usbHealthy ? (
                        <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 font-medium text-emerald-700 dark:text-emerald-300">
                          <ShieldCheck aria-hidden="true" className="h-3.5 w-3.5" />
                          USB Watchdog: 0 resets · 0 I/O errors
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1.5 rounded-full border border-red-500/30 bg-red-500/10 px-2.5 py-0.5 font-medium text-red-700 dark:text-red-300">
                          <ShieldAlert aria-hidden="true" className="h-3.5 w-3.5" />
                          USB Watchdog: {wd.reset_count} resets · {wd.error_count} I/O errors
                        </span>
                      )}
                      <span className="font-mono text-[var(--fg-muted)]">
                        Driver: {overview.usb_driver} · Mount: {overview.hdd_mounted ? overview.hdd_mount_mode || "rw" : "unmounted"}
                      </span>
                    </div>
                    <span className="font-mono text-[var(--fg-muted)] tabular-nums">
                      HDD I/O: ↓ {formatRate(overview.disk_read_bps)} · ↑ {formatRate(overview.disk_write_bps)}
                    </span>
                  </div>

                  {!usbHealthy && (wd.last_events ?? []).length > 0 && (
                    <div className="rounded-xl border border-red-500/35 bg-red-500/5 p-3">
                      <div className="mb-1 text-xs font-semibold text-red-700 dark:text-red-300">
                        Recent USB / Kernel Events (dmesg)
                      </div>
                      <pre className="max-h-36 overflow-auto font-mono text-[11px] text-[var(--fg-muted)]">
                        {wd.last_events.join("\n")}
                      </pre>
                    </div>
                  )}
                </>
              )}

              <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <ListOrdered aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                    <h2 className="text-sm font-semibold text-[var(--fg)]">STB Workloads &amp; Processes</h2>
                    <span className="font-mono text-xs text-[var(--fg-muted)]">
                      zram {formatBytes(overview.swap_used_b)} / {formatBytes(overview.swap_total_b)}
                    </span>
                  </div>
                  <AnimatedTabs
                    items={PROC_SORT_TABS}
                    value={procSort}
                    onChange={setProcSort}
                    variant="pill"
                    size="sm"
                    ariaLabel="Sort STB processes"
                  />
                </div>

                {sortedProcesses.length === 0 ? (
                  <p className="py-4 text-xs text-[var(--fg-muted)]">No process snapshot available yet.</p>
                ) : (
                  <div tabIndex={0} role="region" aria-label="STB processes table" className="overflow-x-auto">
                    <table className="w-full min-w-[540px] border-collapse text-left text-xs">
                      <thead>
                        <tr className="border-b border-[var(--border)] text-[11px] text-[var(--fg-muted)]">
                          <th scope="col" className="py-2 pr-3 font-medium">PID</th>
                          <th scope="col" className="py-2 pr-3 font-medium">Process / Workload</th>
                          <th scope="col" className="py-2 pr-3 font-medium">User</th>
                          <th scope="col" className="py-2 pr-3 text-right font-medium">CPU %</th>
                          <th scope="col" className="py-2 pr-3 text-right font-medium">RAM %</th>
                          <th scope="col" className="py-2 text-right font-medium">RSS</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-[var(--border)] font-mono tabular-nums">
                        {sortedProcesses.slice(0, 12).map((p) => (
                          <tr key={p.pid} className="transition-colors hover:bg-[var(--surface-elevated)]/40">
                            <td className="py-2 pr-3 text-[var(--fg-muted)]">{p.pid}</td>
                            <td className="py-2 pr-3 font-medium text-[var(--fg)]">{p.command}</td>
                            <td className="py-2 pr-3 font-sans text-[var(--fg-muted)]">{p.user}</td>
                            <td className="py-2 pr-3 text-right text-[var(--fg)]">{p.cpu_percent.toFixed(1)}%</td>
                            <td className="py-2 pr-3 text-right text-[var(--fg-muted)]">{p.mem_percent.toFixed(1)}%</td>
                            <td className="py-2 text-right text-[var(--fg-muted)]">{formatBytes(p.mem_rss_b)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </section>
            </>
          );
        })()
      )}

      <AddNodeDialog
        open={addOpen}
        defaultRole="stb"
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
        onDeleted={(deletedId) => {
          const nextSTB = stbNodes.find((n) => n.summary.id !== deletedId);
          if (nextSTB) {
            onSelectNode(nextSTB.summary.id);
          } else {
            onNavigate("overview", "local");
          }
          onNodesChanged();
        }}
      />
    </div>
  );
}
