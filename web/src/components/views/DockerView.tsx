import { useMemo } from "react";
import { AlertCircle, Container, Cpu, MemoryStick } from "lucide-react";
import type { FleetNode } from "../../types";
import { formatBytes } from "../../types";
import { DockerFleetPanel } from "../features/DockerFleetPanel";
import { MetricCard } from "../shared/MetricCard";
import { WaitingNodeCard } from "../features/NodeDialogs";
import { StatusBadge } from "../shared/StatusBadge";

function parseMemToBytes(raw?: string): number {
  if (!raw) return 0;
  const first = raw.split("/")[0]?.trim() ?? "";
  const match = first.match(/^([\d.]+)\s*([KMGT]?i?B)$/i);
  if (!match) return 0;
  const val = parseFloat(match[1]);
  const unit = match[2].toUpperCase();
  const mult: Record<string, number> = {
    B: 1,
    KB: 1e3,
    KIB: 1024,
    MB: 1e6,
    MIB: 1024 ** 2,
    GB: 1e9,
    GIB: 1024 ** 3,
    TB: 1e12,
    TIB: 1024 ** 4,
  };
  return val * (mult[unit] ?? 1);
}

interface Props {
  activeNode: FleetNode;
  authEnabled: boolean;
  onRefresh: () => void;
  issuedTokens: Record<string, string>;
  onTokenIssued: (nodeId: string, token: string) => void;
  onNodesChanged: () => void;
}

export function DockerView({
  activeNode,
  authEnabled,
  onRefresh,
  issuedTokens,
  onTokenIssued,
  onNodesChanged,
}: Props) {
  const s = activeNode.summary;
  const ov = activeNode.overview;

  const summary = useMemo(() => {
    const list = ov?.containers ?? [];
    let running = 0;
    let stopped = 0;
    let cpuSum = 0;
    let memSumB = 0;
    for (const c of list) {
      if (c.state === "running") running++;
      else stopped++;
      if (c.cpu_perc) {
        const v = parseFloat(c.cpu_perc.replace("%", ""));
        if (!Number.isNaN(v)) cpuSum += v;
      }
      memSumB += parseMemToBytes(c.mem_usage);
    }
    return { total: list.length, running, stopped, cpuSum, memSumB };
  }, [ov?.containers]);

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

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          label="Running Containers"
          value={String(summary.running)}
          icon={<Container aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />}
          badge={
            <StatusBadge
              label={`${summary.running}/${summary.total} Active`}
              tone={summary.stopped === 0 ? "healthy" : "warning"}
            />
          }
          sub={`Node: ${s.name}`}
        />
        <MetricCard
          label="Container CPU"
          value={`${summary.cpuSum.toFixed(1)}%`}
          icon={<Cpu aria-hidden="true" className="h-4 w-4" />}
          badge={
            <StatusBadge
              label={summary.cpuSum < 80 ? "Normal" : "Elevated"}
              tone={summary.cpuSum < 80 ? "healthy" : "warning"}
              dot={false}
            />
          }
          sub="docker stats snapshot"
        />
        <MetricCard
          label="Container Memory"
          value={summary.memSumB > 0 ? formatBytes(summary.memSumB) : "—"}
          icon={<MemoryStick aria-hidden="true" className="h-4 w-4" />}
          sub={`of ${formatBytes(ov.mem_total_b)} host RAM`}
        />
        <MetricCard
          label="Stopped / Inactive"
          value={String(summary.stopped)}
          icon={<AlertCircle aria-hidden="true" className="h-4 w-4 text-amber-500" />}
          badge={
            <StatusBadge
              label={summary.stopped === 0 ? "Healthy" : "Attention"}
              tone={summary.stopped === 0 ? "healthy" : "warning"}
            />
          }
          sub={summary.stopped === 0 ? "All containers running" : "Inspect logs or start containers"}
        />
      </div>

      <DockerFleetPanel fleet={[activeNode]} authEnabled={authEnabled} onRefresh={onRefresh} />
    </div>
  );
}
