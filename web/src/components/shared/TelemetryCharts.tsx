import {
  Area,
  AreaChart,
  CartesianGrid,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { HistoryPoint, HistoryRange } from "../../types";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";

const RANGE_ITEMS: TabItem<HistoryRange>[] = [
  { value: "1h", label: "1H" },
  { value: "6h", label: "6H" },
  { value: "24h", label: "24H" },
  { value: "7d", label: "7D" },
];

const TOOLTIP_STYLE = {
  backgroundColor: "var(--surface)",
  borderColor: "var(--border)",
  borderRadius: 10,
  fontSize: 12,
  fontFamily: "var(--font-mono)",
};

const AXIS_TICK = {
  fill: "var(--fg-muted)",
  fontSize: 11,
  fontFamily: "var(--font-mono)",
};

export function RangeSelector({
  value,
  onChange,
}: {
  value: HistoryRange;
  onChange: (r: HistoryRange) => void;
}) {
  return (
    <AnimatedTabs
      items={RANGE_ITEMS}
      value={value}
      onChange={onChange}
      variant="pill"
      size="sm"
      ariaLabel="Telemetry time range"
    />
  );
}

export function CpuMemoryChart({
  data,
  height = 200,
  showMemory = true,
}: {
  data: HistoryPoint[];
  height?: number;
  showMemory?: boolean;
}) {
  if (data.length === 0) {
    return (
      <div
        style={{ height }}
        className="flex items-center justify-center rounded-lg border border-dashed border-[var(--border)] text-xs text-[var(--fg-muted)]"
      >
        Waiting for telemetry samples...
      </div>
    );
  }
  return (
    <div style={{ height }} className="w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 6, right: 8, left: -18, bottom: 0 }}>
          <defs>
            <linearGradient id="lanternCpuFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="#60a5fa" stopOpacity={0.28} />
              <stop offset="95%" stopColor="#60a5fa" stopOpacity={0} />
            </linearGradient>
            <linearGradient id="lanternMemFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="#10b981" stopOpacity={0.22} />
              <stop offset="95%" stopColor="#10b981" stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
          <XAxis dataKey="time" tick={AXIS_TICK} tickLine={false} axisLine={false} minTickGap={28} />
          <YAxis domain={[0, 100]} tick={AXIS_TICK} tickLine={false} axisLine={false} />
          <Tooltip contentStyle={TOOLTIP_STYLE} />
          <Area
            type="monotone"
            dataKey="cpu_percent"
            name="CPU %"
            stroke="#60a5fa"
            strokeWidth={2}
            fill="url(#lanternCpuFill)"
            isAnimationActive={false}
          />
          {showMemory && (
            <Area
              type="monotone"
              dataKey="mem_percent"
              name="RAM %"
              stroke="#10b981"
              strokeWidth={2}
              fill="url(#lanternMemFill)"
              isAnimationActive={false}
            />
          )}
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function MemoryOnlyChart({
  data,
  height = 200,
}: {
  data: HistoryPoint[];
  height?: number;
}) {
  if (data.length === 0) {
    return (
      <div
        style={{ height }}
        className="flex items-center justify-center rounded-lg border border-dashed border-[var(--border)] text-xs text-[var(--fg-muted)]"
      >
        Waiting for memory telemetry...
      </div>
    );
  }
  return (
    <div style={{ height }} className="w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 6, right: 8, left: -18, bottom: 0 }}>
          <defs>
            <linearGradient id="lanternRamOnly" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="#10b981" stopOpacity={0.26} />
              <stop offset="95%" stopColor="#10b981" stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
          <XAxis dataKey="time" tick={AXIS_TICK} tickLine={false} axisLine={false} minTickGap={28} />
          <YAxis domain={[0, 100]} tick={AXIS_TICK} tickLine={false} axisLine={false} />
          <Tooltip contentStyle={TOOLTIP_STYLE} />
          <Area
            type="monotone"
            dataKey="mem_percent"
            name="RAM %"
            stroke="#10b981"
            strokeWidth={2}
            fill="url(#lanternRamOnly)"
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function ThermalChart({
  data,
  thresholdC,
  height = 200,
}: {
  data: HistoryPoint[];
  thresholdC?: number;
  height?: number;
}) {
  if (data.length === 0) {
    return (
      <div
        style={{ height }}
        className="flex items-center justify-center rounded-lg border border-dashed border-[var(--border)] text-xs text-[var(--fg-muted)]"
      >
        Waiting for thermal telemetry...
      </div>
    );
  }
  return (
    <div style={{ height }} className="w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 6, right: 8, left: -18, bottom: 0 }}>
          <defs>
            <linearGradient id="lanternSocFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="#f59e0b" stopOpacity={0.25} />
              <stop offset="95%" stopColor="#f59e0b" stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
          <XAxis dataKey="time" tick={AXIS_TICK} tickLine={false} axisLine={false} minTickGap={28} />
          <YAxis domain={[20, 85]} tick={AXIS_TICK} tickLine={false} axisLine={false} />
          <Tooltip contentStyle={TOOLTIP_STYLE} />
          {thresholdC !== undefined && thresholdC > 0 && (
            <ReferenceLine y={thresholdC} stroke="#f59e0b" strokeDasharray="4 4" strokeOpacity={0.7} />
          )}
          <Area
            type="monotone"
            dataKey="soc_temp_c"
            name="SoC °C"
            stroke="#f59e0b"
            strokeWidth={2}
            fill="url(#lanternSocFill)"
            isAnimationActive={false}
          />
          <Area
            type="monotone"
            dataKey="hdd_temp_c"
            name="HDD °C"
            stroke="#10b981"
            strokeWidth={1.75}
            fillOpacity={0.08}
            fill="#10b981"
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function NetworkChart({
  data,
  height = 200,
}: {
  data: HistoryPoint[];
  height?: number;
}) {
  if (data.length === 0) {
    return (
      <div
        style={{ height }}
        className="flex items-center justify-center rounded-lg border border-dashed border-[var(--border)] text-xs text-[var(--fg-muted)]"
      >
        Waiting for network telemetry...
      </div>
    );
  }
  return (
    <div style={{ height }} className="w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 6, right: 8, left: -12, bottom: 0 }}>
          <defs>
            <linearGradient id="lanternNetRx" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="#60a5fa" stopOpacity={0.25} />
              <stop offset="95%" stopColor="#60a5fa" stopOpacity={0} />
            </linearGradient>
            <linearGradient id="lanternNetTx" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="#10b981" stopOpacity={0.2} />
              <stop offset="95%" stopColor="#10b981" stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
          <XAxis dataKey="time" tick={AXIS_TICK} tickLine={false} axisLine={false} minTickGap={28} />
          <YAxis tick={AXIS_TICK} tickLine={false} axisLine={false} />
          <Tooltip contentStyle={TOOLTIP_STYLE} />
          <Area
            type="monotone"
            dataKey="net_rx_kbps"
            name="Ingress KB/s"
            stroke="#60a5fa"
            strokeWidth={2}
            fill="url(#lanternNetRx)"
            isAnimationActive={false}
          />
          <Area
            type="monotone"
            dataKey="net_tx_kbps"
            name="Egress KB/s"
            stroke="#10b981"
            strokeWidth={2}
            fill="url(#lanternNetTx)"
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function DiskIOChart({
  data,
  height = 190,
}: {
  data: HistoryPoint[];
  height?: number;
}) {
  if (data.length === 0) {
    return (
      <div
        style={{ height }}
        className="flex items-center justify-center rounded-lg border border-dashed border-[var(--border)] text-xs text-[var(--fg-muted)]"
      >
        Waiting for disk I/O telemetry...
      </div>
    );
  }
  return (
    <div style={{ height }} className="w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 6, right: 8, left: -12, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
          <XAxis dataKey="time" tick={AXIS_TICK} tickLine={false} axisLine={false} minTickGap={28} />
          <YAxis tick={AXIS_TICK} tickLine={false} axisLine={false} />
          <Tooltip contentStyle={TOOLTIP_STYLE} />
          <Area
            type="monotone"
            dataKey="disk_read_kbps"
            name="Read KB/s"
            stroke="#60a5fa"
            strokeWidth={2}
            fillOpacity={0.14}
            fill="#60a5fa"
            isAnimationActive={false}
          />
          <Area
            type="monotone"
            dataKey="disk_write_kbps"
            name="Write KB/s"
            stroke="#f59e0b"
            strokeWidth={2}
            fillOpacity={0.14}
            fill="#f59e0b"
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function PerCoreBars({
  cores,
  coreLabel,
  layout = "grid",
}: {
  cores?: number[];
  coreLabel?: string;
  layout?: "grid" | "stack";
}) {
  if (!cores || cores.length === 0) {
    return (
      <p className="text-xs text-[var(--fg-muted)]">
        Per-core utilization will appear after the next collector sample (requires agent v2.1+).
      </p>
    );
  }
  if (layout === "stack") {
    return (
      <div className="space-y-3">
        {cores.map((pct, idx) => (
          <div key={idx} className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="font-mono text-[var(--fg-muted)]">
                Core {idx}
                {coreLabel ? ` (${coreLabel})` : ""}
              </span>
              <span className="font-mono font-medium text-[var(--fg)] tabular-nums">
                {pct.toFixed(1)}%
              </span>
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
              <div
                className={`h-full rounded-full transition-[width] duration-200 ${
                  pct >= 85 ? "bg-red-500" : pct >= 65 ? "bg-amber-500" : "bg-[var(--accent)]"
                }`}
                style={{ width: `${Math.min(Math.max(pct, 2), 100)}%` }}
              />
            </div>
          </div>
        ))}
      </div>
    );
  }

  return (
    <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
      {cores.map((pct, idx) => (
        <div key={idx} className="space-y-1">
          <div className="flex items-center justify-between font-mono text-[11px] tabular-nums">
            <span className="text-[var(--fg-muted)]">Core {idx}</span>
            <span className="font-medium text-[var(--fg)]">{pct.toFixed(0)}%</span>
          </div>
          <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
            <div
              className={`h-full rounded-full ${
                pct >= 85 ? "bg-red-500" : pct >= 65 ? "bg-amber-500" : "bg-[var(--accent)]"
              }`}
              style={{ width: `${Math.min(Math.max(pct, 2), 100)}%` }}
            />
          </div>
        </div>
      ))}
    </div>
  );
}
