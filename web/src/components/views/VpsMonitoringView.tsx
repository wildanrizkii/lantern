import { useMemo, useState } from "react";
import {
  Activity,
  CheckCircle2,
  Cloud,
  Cpu,
  ListOrdered,
  MemoryStick,
  Network,
  Pencil,
  Plus,
  Trash2,
} from "lucide-react";
import type { FleetNode, HistoryPoint, HistoryRange, NavTab, NodeSummary } from "../../types";
import { formatBytes, formatRate, formatUptime } from "../../types";
import { Button } from "../ui/Button";
import { Select } from "../ui/Select";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";
import { MetricCard } from "../shared/MetricCard";
import { AddNodeDialog, DeleteNodeDialog, EditNodeDialog, WaitingNodeCard } from "../shared/NodeDialogs";
import { StatusBadge } from "../shared/StatusBadge";
import {
  CpuMemoryChart,
  MemoryOnlyChart,
  PerCoreBars,
  RangeSelector,
} from "../shared/TelemetryCharts";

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
  range: HistoryRange;
  onRangeChange: (r: HistoryRange) => void;
  issuedTokens: Record<string, string>;
  onTokenIssued: (nodeId: string, token: string) => void;
  onNodesChanged: () => void;
}

export function VpsMonitoringView({
  fleet,
  selectedNode,
  onSelectNode,
  onNavigate,
  history,
  range,
  onRangeChange,
  issuedTokens,
  onTokenIssued,
  onNodesChanged,
}: Props) {
  const [addOpen, setAddOpen] = useState(false);
  const [editNode, setEditNode] = useState<NodeSummary | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<NodeSummary | null>(null);
  const [procSort, setProcSort] = useState<ProcSort>("cpu");

  const remoteNodes = useMemo(
    () => fleet.filter((n) => (n.summary.role ?? (n.summary.is_local ? "stb" : "vps")) === "vps"),
    [fleet]
  );
  const activeRemote =
    remoteNodes.find((n) => n.summary.id === selectedNode) ?? remoteNodes[0] ?? null;
  const ov = activeRemote?.overview;

  const sortedProcesses = useMemo(() => {
    const list = [...(ov?.top_processes ?? [])];
    if (procSort === "mem") {
      list.sort((a, b) => b.mem_rss_b - a.mem_rss_b);
    } else {
      list.sort((a, b) => b.cpu_percent - a.cpu_percent);
    }
    return list;
  }, [ov?.top_processes, procSort]);

  if (remoteNodes.length === 0) {
    return (
      <div className="space-y-4">
        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-6 text-center">
          <div className="mx-auto mb-3 flex h-11 w-11 items-center justify-center rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)] text-[var(--accent)]">
            <Cloud aria-hidden="true" className="h-5 w-5" />
          </div>
          <h2 className="text-base font-semibold text-[var(--fg)]">No Remote VPS Nodes Registered</h2>
          <p className="mx-auto mt-1.5 max-w-md text-xs leading-relaxed text-[var(--fg-muted)]">
            Register a remote Linux VPS to stream vCPU, per-core load, memory, swap, systemd daemons, and process telemetry using lightweight <code>lantern --mode=agent</code> (~10 MB RAM, outbound push).
          </p>
          <div className="mt-4">
            <Button variant="primary" size="md" onClick={() => setAddOpen(true)}>
              <Plus aria-hidden="true" className="h-4 w-4" />
              Register VPS Node
            </Button>
          </div>
        </div>

        <AddNodeDialog
          open={addOpen}
          defaultRole="vps"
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

  const memPct = ov && ov.mem_total_b > 0 ? (ov.mem_used_b / ov.mem_total_b) * 100 : 0;
  const peakCpu = history.reduce((m, pt) => Math.max(m, pt.cpu_percent), ov?.cpu_percent ?? 0);
  const freeMemB = ov ? ov.mem_avail_b ?? Math.max(ov.mem_total_b - ov.mem_used_b, 0) : 0;
  const primaryIP =
    ov?.network_info?.ips?.find((i) => i.kind === "tailscale")?.ip ?? ov?.network_info?.ips?.[0]?.ip;

  return (
    <div className="space-y-5">
      {/* Node Switcher Header */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-2.5">
        <div className="flex flex-wrap items-center gap-2.5">
          <span className="text-xs font-medium text-[var(--fg-muted)]">Remote Node</span>
          <Select
            ariaLabel="Select remote VPS node"
            value={activeRemote.summary.id}
            onValueChange={onSelectNode}
            options={remoteNodes.map((n) => ({
              value: n.summary.id,
              label: `${n.summary.name} (${n.summary.status})`,
            }))}
            className="min-w-[200px]"
          />
          <StatusBadge label={activeRemote.summary.status} />
          {primaryIP && (
            <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">{primaryIP}</span>
          )}
        </div>
        <div className="flex items-center gap-1.5">
          <Button variant="secondary" size="sm" onClick={() => setEditNode(activeRemote.summary)}>
            <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
            Edit / Token
          </Button>
          {!activeRemote.summary.is_local && (
            <Button
              variant="danger"
              size="sm"
              onClick={() => setDeleteTarget(activeRemote.summary)}
              className="border border-red-500/30 bg-red-500/10 text-red-600 dark:text-red-400"
            >
              <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
              Remove
            </Button>
          )}
          <Button variant="secondary" size="sm" onClick={() => setAddOpen(true)}>
            <Plus aria-hidden="true" className="h-3.5 w-3.5" />
            Add VPS Node
          </Button>
        </div>
      </div>

      {!ov ? (
        <WaitingNodeCard
          nodeId={activeRemote.summary.id}
          issuedToken={issuedTokens[activeRemote.summary.id]}
          onTokenIssued={onTokenIssued}
          onRotated={onNodesChanged}
        />
      ) : (
        <>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <MetricCard
              label="vCPU Utilization"
              value={`${ov.cpu_percent.toFixed(1)}%`}
              icon={<Cpu aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
              badge={
                <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
                  Load {ov.load_avg[0].toFixed(2)}
                </span>
              }
              percent={ov.cpu_percent}
              sub={`${ov.cpu_cores} cores · ${ov.cpu_model || ov.arch}`}
            />
            <MetricCard
              label="Memory Footprint"
              value={formatBytes(ov.mem_used_b)}
              icon={<MemoryStick aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
              badge={<span className="font-mono text-xs text-[var(--accent)] tabular-nums">{memPct.toFixed(1)}%</span>}
              percent={memPct}
              sub={`of ${formatBytes(ov.mem_total_b)} RAM`}
            />
            <MetricCard
              label="Network Traffic"
              value={formatRate(ov.net_rx_bps + ov.net_tx_bps)}
              icon={<Network aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
              sub={`↓ ${formatRate(ov.net_rx_bps)} · ↑ ${formatRate(ov.net_tx_bps)}`}
            />
            <MetricCard
              label="Node Uptime"
              value={formatUptime(ov.uptime_sec)}
              icon={<CheckCircle2 aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
              badge={<StatusBadge label={activeRemote.summary.status} />}
              sub={ov.os}
            />
          </div>

          <section className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <h2 className="text-sm font-semibold text-[var(--fg)]">
                  {activeRemote.summary.name} Telemetry
                </h2>
                <span className="font-mono text-xs text-[var(--fg-muted)]">
                  {ov.kernel} · {ov.arch}
                </span>
              </div>
              <RangeSelector value={range} onChange={onRangeChange} />
            </div>

            <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                <div className="mb-3 flex items-center justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold text-[var(--fg)]">CPU Utilization &amp; Core Load</h3>
                    <p className="text-xs text-[var(--fg-muted)]">
                      Load avg {ov.load_avg.map((v) => v.toFixed(2)).join(" / ")}
                    </p>
                  </div>
                  <span className="font-mono text-xs text-[var(--accent)] tabular-nums">
                    Peak {peakCpu.toFixed(1)}%
                  </span>
                </div>
                <CpuMemoryChart data={history} height={195} showMemory={false} />
                <div className="mt-3 border-t border-[var(--border)] pt-3">
                  <PerCoreBars cores={ov.cpu_per_core} />
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
                <div className="mb-3 flex items-center justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold text-[var(--fg)]">Memory &amp; Swap Allocation</h3>
                    <p className="text-xs text-[var(--fg-muted)]">
                      {formatBytes(ov.mem_total_b)} total · Swap {formatBytes(ov.swap_used_b)} / {formatBytes(ov.swap_total_b)}
                    </p>
                  </div>
                  <span className="font-mono text-xs text-emerald-600 tabular-nums dark:text-emerald-400">
                    {formatBytes(freeMemB)} Free
                  </span>
                </div>
                <MemoryOnlyChart data={history} height={195} />
                <dl className="mt-3 grid grid-cols-2 gap-3 border-t border-[var(--border)] pt-3 font-mono text-xs tabular-nums sm:grid-cols-4">
                  <div>
                    <dt className="text-[11px] font-sans text-[var(--fg-muted)]">Active</dt>
                    <dd className="mt-0.5 font-semibold text-[var(--fg)]">{formatBytes(ov.mem_used_b)}</dd>
                  </div>
                  <div>
                    <dt className="text-[11px] font-sans text-[var(--fg-muted)]">Page Cache</dt>
                    <dd className="mt-0.5 font-semibold text-[var(--fg)]">
                      {ov.mem_cached_b ? formatBytes(ov.mem_cached_b) : "—"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] font-sans text-[var(--fg-muted)]">Available</dt>
                    <dd className="mt-0.5 font-semibold text-emerald-600 dark:text-emerald-400">
                      {formatBytes(freeMemB)}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] font-sans text-[var(--fg-muted)]">Swap Used</dt>
                    <dd className="mt-0.5 font-semibold text-[var(--fg)]">
                      {formatBytes(ov.swap_used_b)} / {formatBytes(ov.swap_total_b)}
                    </dd>
                  </div>
                </dl>
              </div>
            </div>
          </section>

          {/* Systemd Units & Top Processes */}
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
              <div className="mb-3 flex items-center justify-between gap-2">
                <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
                  <Activity aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                  Systemd Units &amp; Daemons
                </h3>
                <span className="font-mono text-xs text-[var(--fg-muted)]">
                  {(ov.services ?? []).length} tracked
                </span>
              </div>
              {(ov.services ?? []).length === 0 ? (
                <p className="text-xs text-[var(--fg-muted)]">No systemd units reported by agent.</p>
              ) : (
                <div tabIndex={0} role="region" aria-label="Remote systemd units" className="overflow-x-auto">
                  <table className="w-full min-w-[360px] border-collapse text-left text-xs">
                    <thead>
                      <tr className="border-b border-[var(--border)] text-[11px] text-[var(--fg-muted)]">
                        <th scope="col" className="py-2 pr-3 font-medium">Unit</th>
                        <th scope="col" className="py-2 text-right font-medium">State</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border)]">
                      {ov.services.map((s) => (
                        <tr key={s.name}>
                          <td className="py-2 pr-3 font-mono font-medium text-[var(--fg)]">{s.name}</td>
                          <td className="py-2 text-right">
                            <StatusBadge label={s.state} />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>

            <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
                  <ListOrdered aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
                  Top Processes
                </h3>
                <AnimatedTabs
                  items={PROC_SORT_TABS}
                  value={procSort}
                  onChange={setProcSort}
                  variant="pill"
                  size="sm"
                  ariaLabel="Sort remote processes"
                />
              </div>
              {sortedProcesses.length === 0 ? (
                <p className="text-xs text-[var(--fg-muted)]">No process snapshot reported yet.</p>
              ) : (
                <div tabIndex={0} role="region" aria-label="Remote processes table" className="overflow-x-auto">
                  <table className="w-full min-w-[420px] border-collapse text-left text-xs">
                    <thead>
                      <tr className="border-b border-[var(--border)] text-[11px] text-[var(--fg-muted)]">
                        <th scope="col" className="py-2 pr-3 font-medium">PID</th>
                        <th scope="col" className="py-2 pr-3 font-medium">Command</th>
                        <th scope="col" className="py-2 pr-3 text-right font-medium">CPU</th>
                        <th scope="col" className="py-2 text-right font-medium">RSS</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border)] font-mono tabular-nums">
                      {sortedProcesses.slice(0, 8).map((p) => (
                        <tr key={p.pid}>
                          <td className="py-2 pr-3 text-[var(--fg-muted)]">{p.pid}</td>
                          <td className="py-2 pr-3 font-medium text-[var(--fg)]">{p.command}</td>
                          <td className="py-2 pr-3 text-right text-[var(--fg)]">{p.cpu_percent.toFixed(1)}%</td>
                          <td className="py-2 text-right text-[var(--fg-muted)]">{formatBytes(p.mem_rss_b)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          </div>
        </>
      )}

      <AddNodeDialog
        open={addOpen}
        defaultRole="vps"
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
          const nextVPS = remoteNodes.find((n) => n.summary.id !== deletedId);
          if (nextVPS) {
            onSelectNode(nextVPS.summary.id);
          } else {
            onNavigate("overview", "local");
          }
          onNodesChanged();
        }}
      />
    </div>
  );
}
