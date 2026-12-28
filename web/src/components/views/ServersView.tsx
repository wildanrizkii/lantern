import { useMemo, useState } from "react";
import {
  ArrowUpRight,
  CheckCircle2,
  Network,
  Pencil,
  Plus,
  Server,
  Thermometer,
  Trash2,
} from "lucide-react";
import type { FleetNode, NavTab, NodeSummary } from "../../types";
import { formatBytes, formatUptime } from "../../types";
import { Button } from "../ui/Button";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";
import { MetricCard } from "../shared/MetricCard";
import { AddNodeDialog, DeleteNodeDialog, EditNodeDialog, WaitingNodeCard } from "../shared/NodeDialogs";
import { StatusBadge } from "../shared/StatusBadge";

type ArchFilter = "all" | "x86_64" | "arm64";
type RoleFilter = "all" | "stb" | "vps";

const ARCH_TABS: TabItem<ArchFilter>[] = [
  { value: "all", label: "All Arch" },
  { value: "x86_64", label: "x86_64" },
  { value: "arm64", label: "ARM64" },
];

const ROLE_FILTER_TABS: TabItem<RoleFilter>[] = [
  { value: "all", label: "All Types" },
  { value: "vps", label: "VPS" },
  { value: "stb", label: "STB" },
];

function matchesArch(arch: string | undefined, filter: ArchFilter): boolean {
  if (filter === "all") return true;
  const a = (arch ?? "").toLowerCase();
  if (filter === "x86_64") return a === "amd64" || a === "x86_64";
  return a === "arm64" || a === "aarch64";
}

function formatArchDisplay(arch?: string): string {
  if (!arch) return "unknown";
  if (arch.toLowerCase() === "amd64") return "x86_64";
  if (arch.toLowerCase() === "arm64") return "ARM64";
  return arch;
}

interface Props {
  fleet: FleetNode[];
  socThreshold: number;
  issuedTokens: Record<string, string>;
  onSelectNode: (id: string) => void;
  onNavigate: (tab: NavTab, nodeId?: string) => void;
  onTokenIssued: (nodeId: string, token: string) => void;
  onNodesChanged: () => void;
}

export function ServersView({
  fleet,
  socThreshold,
  issuedTokens,
  onSelectNode,
  onNavigate,
  onTokenIssued,
  onNodesChanged,
}: Props) {
  const [archFilter, setArchFilter] = useState<ArchFilter>("all");
  const [roleFilter, setRoleFilter] = useState<RoleFilter>("all");
  const [addOpen, setAddOpen] = useState(false);
  const [editNode, setEditNode] = useState<NodeSummary | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<NodeSummary | null>(null);

  const filtered = useMemo(
    () =>
      fleet.filter((n) => {
        const nodeRole = n.summary.role ?? (n.summary.is_local ? "stb" : "vps");
        if (roleFilter !== "all" && nodeRole !== roleFilter) return false;
        return matchesArch(n.summary.arch, archFilter);
      }),
    [fleet, archFilter, roleFilter]
  );

  const metrics = useMemo(() => {
    let totalCores = 0;
    let totalRam = 0;
    let healthyCount = 0;
    let thermalWarnings = 0;
    let maxTemp = 0;
    let pingMs: number | undefined;

    for (const node of fleet) {
      const s = node.summary;
      const ov = node.overview;
      if (s.status === "online" && (s.temp_c ?? 0) < socThreshold) healthyCount++;
      if ((s.temp_c ?? 0) >= socThreshold) {
        thermalWarnings++;
        if ((s.temp_c ?? 0) > maxTemp) maxTemp = s.temp_c ?? 0;
      }
      if (ov) {
        totalCores += ov.cpu_cores;
        totalRam += ov.mem_total_b;
        if (s.is_local && ov.network_info?.internet_ok) {
          pingMs = ov.network_info.ping_ms;
        }
      }
    }
    return { totalCores, totalRam, healthyCount, thermalWarnings, maxTemp, pingMs };
  }, [fleet, socThreshold]);

  const pendingNodes = fleet.filter((n) => !n.summary.is_local && !n.overview);

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          label="Managed Nodes"
          value={String(fleet.length)}
          icon={<Server aria-hidden="true" className="h-4 w-4" />}
          sub={`${metrics.totalCores} vCPU/cores · ${formatBytes(metrics.totalRam)} total RAM`}
        />
        <MetricCard
          label="Healthy Nodes"
          value={String(metrics.healthyCount)}
          icon={<CheckCircle2 aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
          badge={
            <StatusBadge
              label={metrics.healthyCount === fleet.length ? "All Nominal" : `${metrics.healthyCount}/${fleet.length}`}
              tone={metrics.healthyCount === fleet.length ? "healthy" : "warning"}
            />
          }
          sub="Active hub & remote agents"
        />
        <MetricCard
          label="Thermal Warnings"
          value={String(metrics.thermalWarnings)}
          icon={<Thermometer aria-hidden="true" className="h-4 w-4 text-amber-500" />}
          badge={
            metrics.thermalWarnings > 0 ? (
              <StatusBadge label={`${metrics.maxTemp.toFixed(1)}°C`} tone="warning" />
            ) : (
              <StatusBadge label="Nominal" tone="healthy" />
            )
          }
          sub={`Threshold ${socThreshold}°C`}
        />
        <MetricCard
          label="Uplink Latency"
          value={metrics.pingMs !== undefined ? `${metrics.pingMs.toFixed(1)} ms` : "—"}
          icon={<Network aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          sub="Hub ICMP probe to 1.1.1.1"
        />
      </div>

      {/* Server Inventory Table */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold tracking-tight text-[var(--fg)]">Server Inventory</h2>
            <span className="font-mono text-xs text-[var(--fg-muted)]">{filtered.length} node(s)</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <AnimatedTabs
              items={ROLE_FILTER_TABS}
              value={roleFilter}
              onChange={setRoleFilter}
              variant="pill"
              size="sm"
              ariaLabel="Filter servers by type"
            />
            <AnimatedTabs
              items={ARCH_TABS}
              value={archFilter}
              onChange={setArchFilter}
              variant="pill"
              size="sm"
              ariaLabel="Filter servers by architecture"
            />
            <Button variant="primary" size="sm" onClick={() => setAddOpen(true)}>
              <Plus aria-hidden="true" className="h-3.5 w-3.5" />
              Add Node
            </Button>
          </div>
        </div>

        <div tabIndex={0} role="region" aria-label="Server inventory table" className="overflow-x-auto">
          <table className="w-full min-w-[700px] border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[var(--border)] text-[11px] text-[var(--fg-muted)]">
                <th scope="col" className="py-2 pr-3 font-medium">Node</th>
                <th scope="col" className="py-2 pr-3 font-medium">Status</th>
                <th scope="col" className="py-2 pr-3 font-medium">OS &amp; Arch</th>
                <th scope="col" className="py-2 pr-3 text-right font-medium">CPU</th>
                <th scope="col" className="py-2 pr-3 text-right font-medium">RAM</th>
                <th scope="col" className="py-2 pr-3 text-right font-medium">Uptime</th>
                <th scope="col" className="py-2 text-right font-medium">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {filtered.map((node) => {
                const s = node.summary;
                const ov = node.overview;
                const ip =
                  ov?.network_info?.ips?.find((i) => i.kind === "tailscale")?.ip ??
                  ov?.network_info?.ips?.[0]?.ip ??
                  s.id;
                const isWarm = (s.temp_c ?? 0) >= socThreshold;
                const nodeRole = s.role ?? (s.is_local ? "stb" : "vps");

                return (
                  <tr key={s.id} className="transition-colors hover:bg-[var(--surface-elevated)]/40">
                    <td className="py-2.5 pr-3">
                      <div className="flex items-center gap-1.5">
                        <span className="font-semibold text-[var(--fg)]">{s.name}</span>
                        <StatusBadge label={nodeRole.toUpperCase()} tone="info" dot={false} />
                      </div>
                      <div className="font-mono text-[11px] text-[var(--fg-muted)]">
                        {ip} · {s.is_local ? "hub" : s.agent_version ? `agent v${s.agent_version}` : "agent"}
                      </div>
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge
                        label={s.status === "online" && isWarm ? "Warning" : s.status}
                        tone={s.status === "offline" ? "offline" : isWarm || s.status === "stale" ? "warning" : "healthy"}
                      />
                    </td>
                    <td className="py-2.5 pr-3">
                      <div className="text-[var(--fg)]">{s.os || "Awaiting agent report"}</div>
                      <div className="font-mono text-[11px] text-[var(--fg-muted)]">
                        {formatArchDisplay(s.arch)}
                        {ov?.kernel ? ` · Kernel ${ov.kernel}` : ""}
                      </div>
                    </td>
                    <td className="py-2.5 pr-3 text-right font-mono tabular-nums text-[var(--fg)]">
                      {ov ? `${ov.cpu_percent.toFixed(1)}%` : "—"}
                    </td>
                    <td className="py-2.5 pr-3 text-right font-mono tabular-nums text-[var(--fg-muted)]">
                      {ov ? `${formatBytes(ov.mem_used_b)} / ${formatBytes(ov.mem_total_b)}` : "—"}
                    </td>
                    <td className="py-2.5 pr-3 text-right font-mono tabular-nums text-[var(--fg-muted)]">
                      {s.uptime_sec ? formatUptime(s.uptime_sec) : "—"}
                    </td>
                    <td className="py-2.5 text-right">
                      <div className="inline-flex items-center gap-1">
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() => onNavigate(nodeRole === "stb" ? "stb" : "vps", s.id)}
                        >
                          Inspect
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
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>

      {/* Hardware Profile Cards */}
      <div className={`grid grid-cols-1 gap-4 ${filtered.length > 1 ? "lg:grid-cols-2" : ""}`}>
        {filtered.map((node) => {
          const s = node.summary;
          const ov = node.overview;
          const primaryDisk = ov?.disks?.[0];
          const ifaces = (ov?.network_info?.ips ?? []).map((i) => `${i.iface} (${i.ip})`).join(" · ");

          return (
            <section
              key={`hw:${s.id}`}
              className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4"
            >
              <div className="mb-3 flex items-start justify-between gap-2">
                <div>
                  <h3 className="text-sm font-semibold text-[var(--fg)]">
                    {s.name} · Hardware Profile
                  </h3>
                  <p className="mt-0.5 font-mono text-[11px] text-[var(--fg-muted)]">
                    {s.is_local ? "Local Hub Node" : `Remote Agent (${s.id})`} · {formatArchDisplay(s.arch)}
                  </p>
                </div>
                {ov && (
                  <span className="font-mono text-xs font-medium text-[var(--fg-muted)] tabular-nums">
                    {ov.soc_temp_c > 0 ? `SoC ${ov.soc_temp_c.toFixed(1)}°C` : `Load ${ov.load_avg[0].toFixed(2)}`}
                  </span>
                )}
              </div>

              {!ov ? (
                <p className="text-xs text-[var(--fg-muted)]">
                  Hardware profile will populate once the remote agent pushes its first heartbeat.
                </p>
              ) : (
                <dl className="grid grid-cols-1 gap-3 border-t border-[var(--border)] pt-3 text-xs sm:grid-cols-2">
                  <div>
                    <dt className="text-[11px] text-[var(--fg-muted)]">Processor</dt>
                    <dd className="mt-0.5 font-mono font-medium text-[var(--fg)]">
                      {ov.cpu_model || `${ov.cpu_cores}x ${formatArchDisplay(ov.arch)} CPU`}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] text-[var(--fg-muted)]">Memory &amp; Swap</dt>
                    <dd className="mt-0.5 font-mono font-medium text-[var(--fg)] tabular-nums">
                      {formatBytes(ov.mem_total_b)} RAM
                      {ov.swap_total_b > 0 ? ` + ${formatBytes(ov.swap_total_b)} swap` : ""}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] text-[var(--fg-muted)]">Primary Disk</dt>
                    <dd className="mt-0.5 font-mono font-medium text-[var(--fg)] tabular-nums">
                      {primaryDisk
                        ? `${formatBytes(primaryDisk.total_b)} (${primaryDisk.device}${primaryDisk.fs_type ? ` · ${primaryDisk.fs_type}` : ""})`
                        : "—"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] text-[var(--fg-muted)]">Network Interfaces</dt>
                    <dd className="mt-0.5 truncate font-mono font-medium text-[var(--fg)]" title={ifaces}>
                      {ifaces || "—"}
                    </dd>
                  </div>
                </dl>
              )}
            </section>
          );
        })}
      </div>

      {/* Pending Remote Agent Setup Cards */}
      {pendingNodes.map((n) => (
        <WaitingNodeCard
          key={`wait:${n.summary.id}`}
          nodeId={n.summary.id}
          issuedToken={issuedTokens[n.summary.id]}
          onTokenIssued={onTokenIssued}
          onRotated={onNodesChanged}
        />
      ))}

      <AddNodeDialog
        open={addOpen}
        defaultRole={roleFilter === "stb" ? "stb" : "vps"}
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
          onSelectNode("local");
          onNodesChanged();
        }}
      />
    </div>
  );
}
