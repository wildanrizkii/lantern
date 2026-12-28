import { useMemo } from "react";
import { Activity, ArrowUpDown, Globe, Network, Shield } from "lucide-react";
import type { BackupReport, FleetNode, HistoryPoint, HistoryRange } from "../../types";
import { formatRate } from "../../types";
import { MetricCard } from "../shared/MetricCard";
import { WaitingNodeCard } from "../shared/NodeDialogs";
import { StatusBadge } from "../shared/StatusBadge";
import { NetworkChart, RangeSelector } from "../shared/TelemetryCharts";

interface Props {
  activeNode: FleetNode;
  history: HistoryPoint[];
  range: HistoryRange;
  onRangeChange: (r: HistoryRange) => void;
  backups?: BackupReport;
  issuedTokens: Record<string, string>;
  onTokenIssued: (nodeId: string, token: string) => void;
  onNodesChanged: () => void;
}

export function NetworkView({
  activeNode,
  history,
  range,
  onRangeChange,
  backups,
  issuedTokens,
  onTokenIssued,
  onNodesChanged,
}: Props) {
  const s = activeNode.summary;
  const ov = activeNode.overview;

  const rows = useMemo(() => {
    if (!ov) return [];
    return (ov.network_info?.ips ?? []).map((ip) => ({
      id: `${s.id}:${ip.iface}:${ip.ip}`,
      iface: ip.iface,
      host: s.name,
      kind: ip.kind,
      ip: ip.ip,
      rx: ov.net_rx_bps,
      tx: ov.net_tx_bps,
      online: s.status === "online",
    }));
  }, [ov, s.id, s.name, s.status]);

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

  const tailscaleCount = rows.filter((r) => r.kind === "tailscale").length;
  const internetOK = Boolean(ov.network_info?.internet_ok);
  const pingMs = ov.network_info?.ping_ms ?? 0;
  const peakKbps = history.reduce((m, pt) => Math.max(m, pt.net_rx_kbps + pt.net_tx_kbps), 0);
  const vps = s.is_local ? backups?.vps_check : undefined;

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          label={`${s.name} Bandwidth`}
          value={formatRate(ov.net_rx_bps + ov.net_tx_bps)}
          icon={<ArrowUpDown aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          badge={<StatusBadge label="Live" tone="healthy" />}
          sub={`↓ ${formatRate(ov.net_rx_bps)} · ↑ ${formatRate(ov.net_tx_bps)}`}
        />
        <MetricCard
          label="Tailscale Interface"
          value={tailscaleCount > 0 ? "Connected" : "None"}
          icon={<Shield aria-hidden="true" className="h-4 w-4 text-emerald-500" />}
          badge={
            <StatusBadge
              label={tailscaleCount > 0 ? "Mesh Active" : "Not Detected"}
              tone={tailscaleCount > 0 ? "healthy" : "offline"}
            />
          }
          sub={rows.find((r) => r.kind === "tailscale")?.ip ?? "WireGuard overlay (100.x)"}
        />
        <MetricCard
          label="Internet Uplink"
          value={internetOK ? `${pingMs.toFixed(1)} ms` : "Offline"}
          icon={<Globe aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          badge={
            <StatusBadge
              label={internetOK ? "Reachable" : "No Reply"}
              tone={internetOK ? "healthy" : "critical"}
            />
          }
          sub={
            vps && vps.host && vps.host !== ":"
              ? `VPS ${vps.reachable ? `${vps.latency_ms} ms` : "unreachable"} (${vps.host})`
              : "ICMP ping 1.1.1.1"
          }
        />
        <MetricCard
          label="Active Sockets"
          value={ov.active_sockets && ov.active_sockets > 0 ? String(ov.active_sockets) : "—"}
          icon={<Activity aria-hidden="true" className="h-4 w-4 text-[var(--fg-muted)]" />}
          badge={<span className="font-mono text-[11px] text-[var(--fg-muted)]">TCP/UDP</span>}
          sub="In-use sockets from /proc/net/sockstat"
        />
      </div>

      {/* Ingress & Egress Throughput Chart */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
          <div>
            <h2 className="flex items-center gap-2 text-sm font-semibold text-[var(--fg)]">
              <Network aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              Ingress &amp; Egress Throughput · {s.name}
            </h2>
            <p className="mt-0.5 font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
              Peak {peakKbps.toFixed(1)} KB/s · /proc/net/dev delta stream
            </p>
          </div>
          <RangeSelector value={range} onChange={onRangeChange} />
        </div>
        <NetworkChart data={history} height={220} />
      </section>

      {/* Interfaces & Tunnels Table */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-[var(--fg)]">
            Interfaces &amp; Tunnels · {s.name}
          </h2>
          <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
            {rows.length} active link(s)
          </span>
        </div>

        {rows.length === 0 ? (
          <p className="py-6 text-center text-xs text-[var(--fg-muted)]">
            No active IPv4 network interfaces detected for {s.name}.
          </p>
        ) : (
          <div tabIndex={0} role="region" aria-label="Network interfaces table" className="overflow-x-auto">
            <table className="w-full min-w-[600px] border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border)] text-[11px] text-[var(--fg-muted)]">
                  <th scope="col" className="py-2 pr-3 font-medium">Interface</th>
                  <th scope="col" className="py-2 pr-3 font-medium">Status</th>
                  <th scope="col" className="py-2 pr-3 font-medium">Address</th>
                  <th scope="col" className="py-2 pr-3 font-medium">Network Type</th>
                  <th scope="col" className="py-2 text-right font-medium">Host RX / TX</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {rows.map((r) => (
                  <tr key={r.id} className="transition-colors hover:bg-[var(--surface-elevated)]/40">
                    <td className="py-2.5 pr-3">
                      <div className="font-mono font-medium text-[var(--fg)]">{r.iface}</div>
                      <div className="text-[11px] text-[var(--fg-muted)]">
                        {r.kind === "tailscale" ? "WireGuard encrypted overlay" : "Local network interface"}
                      </div>
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge
                        label={r.online ? (r.kind === "tailscale" ? "Direct" : "Up") : "Offline"}
                        tone={r.online ? "healthy" : "offline"}
                      />
                    </td>
                    <td className="py-2.5 pr-3 font-mono font-medium text-[var(--fg)] tabular-nums">
                      {r.ip}
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge
                        label={r.kind === "tailscale" ? "Tailscale" : "LAN"}
                        tone={r.kind === "tailscale" ? "info" : "healthy"}
                        dot={false}
                      />
                    </td>
                    <td className="py-2.5 text-right font-mono text-[var(--fg-muted)] tabular-nums">
                      {formatRate(r.rx)} / {formatRate(r.tx)}
                    </td>
                  </tr>
                ))}
                {vps && vps.host && vps.host !== ":" && (
                  <tr className="transition-colors hover:bg-[var(--surface-elevated)]/40">
                    <td className="py-2.5 pr-3">
                      <div className="font-mono font-medium text-[var(--fg)]">vps-backup · TCP</div>
                      <div className="text-[11px] text-[var(--fg-muted)]">Scheduled PostgreSQL backup target</div>
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge label={vps.reachable ? "Reachable" : "Unreachable"} tone={vps.reachable ? "healthy" : "critical"} />
                    </td>
                    <td className="py-2.5 pr-3 font-mono font-medium text-[var(--fg)] tabular-nums">
                      {vps.host}
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge label="TCP/SSH" tone="info" dot={false} />
                    </td>
                    <td className="py-2.5 text-right font-mono text-[var(--fg-muted)] tabular-nums">
                      {vps.reachable ? `${vps.latency_ms} ms RTT` : vps.error || "failed"}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
