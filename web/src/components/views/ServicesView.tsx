import { useMemo } from "react";
import { Activity, CheckCircle2, Globe, Server } from "lucide-react";
import type { BackupReport, FleetNode } from "../../types";
import { MetricCard } from "../shared/MetricCard";
import { WaitingNodeCard } from "../features/NodeDialogs";
import { ServicesPanel } from "../features/ServicesPanel";
import { StatusBadge } from "../shared/StatusBadge";

interface Props {
  activeNode: FleetNode;
  backups?: BackupReport;
  authEnabled: boolean;
  onRefresh: () => void;
  onOpenSettings: () => void;
  issuedTokens: Record<string, string>;
  onTokenIssued: (nodeId: string, token: string) => void;
  onNodesChanged: () => void;
}

export function ServicesView({
  activeNode,
  backups,
  authEnabled,
  onRefresh,
  onOpenSettings,
  issuedTokens,
  onTokenIssued,
  onNodesChanged,
}: Props) {
  const s = activeNode.summary;
  const ov = activeNode.overview;

  const stats = useMemo(() => {
    const units = ov?.services ?? [];
    const totalUnits = units.length;
    const activeUnits = units.filter((u) => u.state === "active").length;
    const internetOK = Boolean(ov?.network_info?.internet_ok);
    const pingMs = internetOK ? ov?.network_info?.ping_ms : undefined;
    return {
      totalUnits,
      activeUnits,
      activePct: totalUnits > 0 ? (activeUnits / totalUnits) * 100 : 100,
      pingMs,
      internetOK,
    };
  }, [ov]);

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

  const vps = s.is_local ? backups?.vps_check : undefined;

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          label="Monitored Units"
          value={String(stats.totalUnits)}
          icon={<Activity aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          badge={
            <StatusBadge
              label={`${stats.activeUnits}/${stats.totalUnits} Up`}
              tone={stats.activeUnits === stats.totalUnits ? "healthy" : "warning"}
            />
          }
          sub={`systemd units on ${s.name}`}
        />
        <MetricCard
          label="Availability"
          value={`${stats.activePct.toFixed(1)}%`}
          icon={<CheckCircle2 aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
          badge={
            <StatusBadge
              label={stats.activeUnits === stats.totalUnits ? "Normal" : "Degraded"}
              tone={stats.activeUnits === stats.totalUnits ? "healthy" : "warning"}
              dot={false}
            />
          }
          sub="Live systemctl active ratio"
        />
        <MetricCard
          label="Uplink Latency"
          value={stats.pingMs !== undefined ? `${stats.pingMs.toFixed(1)} ms` : "—"}
          icon={<Globe aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          sub={
            vps && vps.host && vps.host !== ":"
              ? `VPS ${vps.reachable ? `${vps.latency_ms} ms` : "unreachable"}`
              : "ICMP check (1.1.1.1)"
          }
        />
        <MetricCard
          label="Control Mode"
          value={s.is_local ? "Interactive" : "Read-Only"}
          icon={<Server aria-hidden="true" className="h-4 w-4" />}
          sub={s.is_local ? "Probe, Logs & Restart enabled" : "Remote agent telemetry"}
        />
      </div>

      <ServicesPanel
        fleet={[activeNode]}
        vpsCheck={vps}
        authEnabled={authEnabled}
        onRefresh={onRefresh}
        onOpenSettings={s.is_local ? onOpenSettings : undefined}
      />
    </div>
  );
}
