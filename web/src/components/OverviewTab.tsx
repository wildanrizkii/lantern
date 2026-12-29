import { useMemo, useRef, useState } from "react";
import {
  Activity,
  Clock,
  Container,
  Cpu,
  HardDrive,
  ListOrdered,
  MemoryStick,
  Network,
  Play,
  RotateCw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Square,
  Terminal,
  Thermometer,
} from "lucide-react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { toast } from "sonner";
import type { HistoryPoint, SystemOverview } from "../types";
import { formatBytes, formatUptime } from "../types";
import { AnimatedTabs, type TabItem } from "./ui/Tabs";
import { Button } from "./ui/Button";
import { Dialog, DialogContent } from "./ui/Dialog";
import { Input } from "./ui/Input";

type RangeValue = "1h" | "6h" | "24h";
type ProcSort = "cpu" | "mem";

const RANGE_ITEMS: TabItem<RangeValue>[] = [
  { value: "1h", label: "1h" },
  { value: "6h", label: "6h" },
  { value: "24h", label: "24h" },
];

const PROC_SORT_ITEMS: TabItem<ProcSort>[] = [
  { value: "cpu", label: "CPU" },
  { value: "mem", label: "Memory" },
];

interface Props {
  overview: SystemOverview;
  history: HistoryPoint[];
  range: RangeValue;
  authEnabled?: boolean;
  isLocalNode?: boolean;
  onRangeChange: (r: RangeValue) => void;
  onRefresh: () => void;
}

type ConfirmAction =
  | { kind: "docker"; container: string; action: "stop" | "restart" }
  | { kind: "service"; unit: string };

export function OverviewTab({
  overview,
  history,
  range,
  authEnabled = false,
  isLocalNode = true,
  onRangeChange,
  onRefresh,
}: Props) {
  const [logModal, setLogModal] = useState<{ title: string; lines: string[]; loading: boolean } | null>(null);
  const [dockerSearch, setDockerSearch] = useState("");
  const [busyDocker, setBusyDocker] = useState<string | null>(null);
  const [busyService, setBusyService] = useState<string | null>(null);
  const [procSort, setProcSort] = useState<ProcSort>("cpu");
  const [confirmAction, setConfirmAction] = useState<ConfirmAction | null>(null);
  const [confirmPw, setConfirmPw] = useState("");
  const [confirmBusy, setConfirmBusy] = useState(false);
  const logAbortRef = useRef<AbortController | null>(null);

  const memPct =
    overview.mem_total_b > 0
      ? (overview.mem_used_b / overview.mem_total_b) * 100
      : 0;
  const swapPct =
    overview.swap_total_b > 0
      ? (overview.swap_used_b / overview.swap_total_b) * 100
      : 0;

  const wd = overview.usb_watchdog;
  const usbHealthy = wd.reset_count === 0 && wd.error_count === 0;

  const filteredContainers = useMemo(() => {
    const q = dockerSearch.trim().toLowerCase();
    if (!q) return overview.containers;
    return overview.containers.filter(
      (c) =>
        c.name.toLowerCase().includes(q) ||
        c.image.toLowerCase().includes(q) ||
        c.state.toLowerCase().includes(q)
    );
  }, [overview.containers, dockerSearch]);

  const sortedProcesses = useMemo(() => {
    const list = [...(overview.top_processes ?? [])];
    if (procSort === "mem") {
      list.sort((a, b) => b.mem_rss_b - a.mem_rss_b);
    } else {
      list.sort((a, b) => b.cpu_percent - a.cpu_percent);
    }
    return list;
  }, [overview.top_processes, procSort]);

  const openLogs = async (url: string, title: string) => {
    logAbortRef.current?.abort();
    const ctrl = new AbortController();
    logAbortRef.current = ctrl;
    setLogModal({ title, lines: [], loading: true });
    try {
      const res = await fetch(url, { signal: ctrl.signal });
      const body = await res.json();
      if (ctrl.signal.aborted) return;
      if (!res.ok) throw new Error(body.error || "Failed to load logs");
      setLogModal({ title, lines: body.lines ?? [], loading: false });
    } catch (e) {
      if (ctrl.signal.aborted) return;
      toast.error((e as Error).message);
      setLogModal(null);
    }
  };

  const runDockerStart = async (name: string) => {
    setBusyDocker(name);
    try {
      const res = await fetch("/api/docker/action", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ container: name, action: "start" }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to start container");
      toast.success(`Container ${name} started.`);
      onRefresh();
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusyDocker(null);
    }
  };

  const submitConfirmedAction = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!confirmAction) return;
    setConfirmBusy(true);
    try {
      if (confirmAction.kind === "docker") {
        setBusyDocker(confirmAction.container);
        const res = await fetch("/api/docker/action", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            container: confirmAction.container,
            action: confirmAction.action,
            password: confirmPw,
          }),
        });
        const body = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(body.error || "Container action failed");
        toast.success(`Container ${confirmAction.container}: ${confirmAction.action} sent.`);
      } else {
        setBusyService(confirmAction.unit);
        const res = await fetch("/api/services/restart", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ unit: confirmAction.unit, password: confirmPw }),
        });
        const body = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(body.error || "Failed to restart service");
        toast.success(`Service ${confirmAction.unit} restarted.`);
      }
      setConfirmAction(null);
      setConfirmPw("");
      onRefresh();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setConfirmBusy(false);
      setBusyDocker(null);
      setBusyService(null);
    }
  };

  return (
    <div className="space-y-4">
      {overview.lazy_init_running && (
        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-800 dark:text-amber-200">
          <strong>ext4lazyinit is still running</strong> in the background to initialize inode tables on the HDD. Extra drive noise during this one-time pass is normal.
        </div>
      )}

      {!overview.hdd_mounted && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-800 dark:text-rose-200">
          <strong>/mnt/storage is not mounted.</strong> Check the USB HDD connection before the next scheduled backup.
        </div>
      )}

      {overview.hdd_mounted && overview.hdd_mount_mode === "ro" && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-800 dark:text-rose-200">
          <strong>/mnt/storage is mounted read-only (ro).</strong> Inspect <code>dmesg</code> and run <code>fsck.ext4</code> on <code>/dev/sda1</code>.
        </div>
      )}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <KpiCard
          icon={<Cpu aria-hidden="true" className="h-4 w-4" />}
          label="CPU"
          value={`${overview.cpu_percent.toFixed(1)}%`}
          sub={`${overview.cpu_freq_mhz > 0 ? `${overview.cpu_freq_mhz} MHz · ` : ""}${overview.cpu_cores} cores · ${overview.load_avg.map((v) => v.toFixed(2)).join(" / ")}`}
          percent={overview.cpu_percent}
        />
        <KpiCard
          icon={<MemoryStick aria-hidden="true" className="h-4 w-4" />}
          label="Memory"
          value={`${memPct.toFixed(1)}%`}
          sub={`${formatBytes(overview.mem_used_b)} / ${formatBytes(overview.mem_total_b)} · zram ${swapPct.toFixed(0)}%`}
          percent={memPct}
        />
        <KpiCard
          icon={<Thermometer aria-hidden="true" className="h-4 w-4" />}
          label="SoC Temp"
          value={`${overview.soc_temp_c.toFixed(1)}°C`}
          sub={overview.soc_temp_c >= 70 ? "High: check cooling" : overview.soc_temp_c >= 60 ? "Warm but safe" : "Cool & stable"}
          percent={Math.min(overview.soc_temp_c, 100)}
          warn={overview.soc_temp_c >= 70}
        />
        <KpiCard
          icon={<Clock aria-hidden="true" className="h-4 w-4" />}
          label="Uptime"
          value={formatUptime(overview.uptime_sec)}
          sub={`USB: ${overview.usb_driver} · ${overview.arch}`}
        />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-2.5">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          {usbHealthy ? (
            <span className="inline-flex items-center gap-1.5 rounded-md bg-emerald-500/15 px-2.5 py-1 font-medium text-emerald-700 dark:text-emerald-300">
              <ShieldCheck aria-hidden="true" className="h-3.5 w-3.5" />
              USB Watchdog: 0 resets · 0 I/O errors
            </span>
          ) : (
            <span className="inline-flex items-center gap-1.5 rounded-md bg-rose-500/15 px-2.5 py-1 font-medium text-rose-700 dark:text-rose-300">
              <ShieldAlert aria-hidden="true" className="h-3.5 w-3.5" />
              USB Watchdog: {wd.reset_count} resets · {wd.error_count} I/O errors
            </span>
          )}
          <span className="text-[var(--fg-muted)] tabular-nums">
            HDD I/O: ↓ {formatBytes(overview.disk_read_bps)}/s · ↑ {formatBytes(overview.disk_write_bps)}/s
          </span>
        </div>

        <AnimatedTabs
          items={RANGE_ITEMS}
          value={range}
          onChange={onRangeChange}
          variant="pill"
          size="sm"
          ariaLabel="Chart time range"
        />
      </div>

      {!usbHealthy && wd.last_events.length > 0 && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/5 p-3">
          <div className="mb-1 text-xs font-semibold text-rose-700 dark:text-rose-300">
            Recent USB / Kernel Events
          </div>
          <pre className="max-h-32 overflow-auto font-mono text-[11px] text-[var(--fg-muted)]">
            {wd.last_events.join("\n")}
          </pre>
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="flex items-center gap-2 text-sm font-semibold">
              <Activity aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              CPU &amp; Memory (%)
            </h2>
            <span className="text-xs text-[var(--fg-muted)]">{history.length} samples</span>
          </div>
          <div className="h-52 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={history} margin={{ top: 6, right: 8, left: -18, bottom: 0 }}>
                <defs>
                  <linearGradient id="cpuFill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#14b8a6" stopOpacity={0.3} />
                    <stop offset="95%" stopColor="#14b8a6" stopOpacity={0} />
                  </linearGradient>
                  <linearGradient id="memFill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#3b82f6" stopOpacity={0.25} />
                    <stop offset="95%" stopColor="#3b82f6" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
                <XAxis dataKey="time" tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <YAxis domain={[0, 100]} tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <Tooltip contentStyle={{ backgroundColor: "var(--surface)", borderColor: "var(--border)", borderRadius: 8, fontSize: 12 }} />
                <Area type="monotone" dataKey="cpu_percent" name="CPU %" stroke="#14b8a6" strokeWidth={2} fill="url(#cpuFill)" />
                <Area type="monotone" dataKey="mem_percent" name="RAM %" stroke="#3b82f6" strokeWidth={2} fill="url(#memFill)" />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </section>

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="flex items-center gap-2 text-sm font-semibold">
              <Thermometer aria-hidden="true" className="h-4 w-4 text-amber-500" />
              SoC &amp; HDD Temperature (°C)
            </h2>
            <span className="text-xs text-[var(--fg-muted)] tabular-nums">
              SoC {overview.soc_temp_c.toFixed(1)}°C
            </span>
          </div>
          <div className="h-52 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={history} margin={{ top: 6, right: 8, left: -18, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
                <XAxis dataKey="time" tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <YAxis domain={[20, 80]} tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <Tooltip contentStyle={{ backgroundColor: "var(--surface)", borderColor: "var(--border)", borderRadius: 8, fontSize: 12 }} />
                <Area type="monotone" dataKey="soc_temp_c" name="SoC °C" stroke="#f59e0b" strokeWidth={2} fillOpacity={0.12} fill="#f59e0b" />
                <Area type="monotone" dataKey="hdd_temp_c" name="HDD °C" stroke="#10b981" strokeWidth={2} fillOpacity={0.1} fill="#10b981" />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </section>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h2 className="flex items-center gap-2 text-sm font-semibold">
              <HardDrive aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              Disk I/O <span className="font-mono text-xs text-[var(--fg-muted)]">/dev/sda (KB/s)</span>
            </h2>
            <span className="text-xs text-[var(--fg-muted)] tabular-nums">
              ↓ {formatBytes(overview.disk_read_bps)}/s · ↑ {formatBytes(overview.disk_write_bps)}/s
            </span>
          </div>
          <div className="h-48 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={history} margin={{ top: 6, right: 8, left: -12, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
                <XAxis dataKey="time" tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <YAxis tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <Tooltip contentStyle={{ backgroundColor: "var(--surface)", borderColor: "var(--border)", borderRadius: 8, fontSize: 12 }} />
                <Area type="monotone" dataKey="disk_read_kbps" name="Read KB/s" stroke="#38bdf8" strokeWidth={2} fillOpacity={0.15} fill="#38bdf8" />
                <Area type="monotone" dataKey="disk_write_kbps" name="Write KB/s" stroke="#f97316" strokeWidth={2} fillOpacity={0.15} fill="#f97316" />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </section>

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h2 className="flex items-center gap-2 text-sm font-semibold">
              <Network aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              Network Traffic <span className="font-mono text-xs text-[var(--fg-muted)]">(KB/s)</span>
            </h2>
            <span className="text-xs text-[var(--fg-muted)] tabular-nums">
              ↓ {formatBytes(overview.net_rx_bps)}/s · ↑ {formatBytes(overview.net_tx_bps)}/s
            </span>
          </div>
          <div className="h-48 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={history} margin={{ top: 6, right: 8, left: -12, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
                <XAxis dataKey="time" tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <YAxis tick={{ fill: "var(--fg-muted)", fontSize: 11 }} tickLine={false} axisLine={false} />
                <Tooltip contentStyle={{ backgroundColor: "var(--surface)", borderColor: "var(--border)", borderRadius: 8, fontSize: 12 }} />
                <Area type="monotone" dataKey="net_rx_kbps" name="RX KB/s" stroke="#10b981" strokeWidth={2} fillOpacity={0.15} fill="#10b981" />
                <Area type="monotone" dataKey="net_tx_kbps" name="TX KB/s" stroke="#a855f7" strokeWidth={2} fillOpacity={0.12} fill="#a855f7" />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </section>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold">
            <HardDrive aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            Storage
          </h2>
          <div className="space-y-3">
            {overview.disks.map((d) => (
              <div key={d.mount_point} className="rounded-lg border border-[var(--border)] bg-[var(--surface-muted)]/60 p-3">
                <div className="mb-1.5 flex items-baseline justify-between gap-2">
                  <div>
                    <span className="text-sm font-medium">{d.label}</span>
                    <span className="ml-2 font-mono text-xs text-[var(--fg-muted)]">
                      {d.mount_point} ({d.device})
                    </span>
                  </div>
                  <span className="text-sm font-semibold tabular-nums">{d.percent.toFixed(1)}%</span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--border)]">
                  <div
                    className={`h-full rounded-full transition-[width] ${
                      d.percent >= 85 ? "bg-rose-500" : d.percent >= 70 ? "bg-amber-500" : "bg-teal-500"
                    }`}
                    style={{ width: `${Math.min(Math.max(d.percent, 1), 100)}%` }}
                  />
                </div>
                <div className="mt-1.5 flex justify-between text-xs text-[var(--fg-muted)] tabular-nums">
                  <span>Used: {formatBytes(d.used_b)}</span>
                  <span>Free: {formatBytes(d.free_b)} / {formatBytes(d.total_b)}</span>
                </div>
              </div>
            ))}
          </div>
        </section>

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h2 className="flex items-center gap-2 text-sm font-semibold">
              <Container aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              Docker Containers ({filteredContainers.length})
            </h2>
            {overview.containers.length > 0 && (
              <div className="w-44">
                <Input
                  type="search"
                  value={dockerSearch}
                  onChange={(e) => setDockerSearch(e.target.value)}
                  placeholder="Filter container..."
                  icon={<Search className="h-3.5 w-3.5" />}
                  className="min-h-[30px] text-xs"
                />
              </div>
            )}
          </div>
          {filteredContainers.length === 0 ? (
            <p className="text-sm text-[var(--fg-muted)]">
              {dockerSearch ? "No containers match your filter." : "No containers detected."}
            </p>
          ) : (
            <div className="divide-y divide-[var(--border)]">
              {filteredContainers.map((c) => {
                const running = c.state === "running";
                const isBusy = busyDocker === c.name;
                return (
                  <div key={c.name} className="flex flex-wrap items-center justify-between gap-2 py-2.5 first:pt-0 last:pb-0">
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-sm font-medium">{c.name}</span>
                        <span
                          className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${
                            running
                              ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                              : "bg-rose-500/15 text-rose-700 dark:text-rose-300"
                          }`}
                        >
                          {c.state}
                        </span>
                      </div>
                      <div className="truncate font-mono text-[11px] text-[var(--fg-muted)] tabular-nums">
                        {c.cpu_perc || c.mem_usage
                          ? `${c.cpu_perc ?? "-"} CPU · ${c.mem_usage ?? "-"}`
                          : `${c.image} · ${c.status}`}
                      </div>
                    </div>
                    {isLocalNode && (
                      <div className="flex shrink-0 items-center gap-1">
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() =>
                            openLogs(
                              `/api/docker/logs?container=${encodeURIComponent(c.name)}&tail=80`,
                              `Container Logs: ${c.name}`
                            )
                          }
                        >
                          <Terminal aria-hidden="true" className="h-3.5 w-3.5" />
                          Logs
                        </Button>
                        {!running ? (
                          <Button
                            variant="secondary"
                            size="sm"
                            disabled={isBusy}
                            onClick={() => runDockerStart(c.name)}
                          >
                            <Play aria-hidden="true" className="h-3.5 w-3.5" />
                            Start
                          </Button>
                        ) : (
                          <Button
                            variant="secondary"
                            size="sm"
                            disabled={isBusy}
                            onClick={() => {
                              setConfirmPw("");
                              setConfirmAction({ kind: "docker", container: c.name, action: "stop" });
                            }}
                          >
                            <Square aria-hidden="true" className="h-3.5 w-3.5" />
                            Stop
                          </Button>
                        )}
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={isBusy}
                          onClick={() => {
                            setConfirmPw("");
                            setConfirmAction({ kind: "docker", container: c.name, action: "restart" });
                          }}
                        >
                          <RotateCw aria-hidden="true" className={`h-3.5 w-3.5 ${isBusy ? "animate-spin" : ""}`} />
                          Restart
                        </Button>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </section>
      </div>

      {/* Top Processes Viewer */}
      <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h2 className="flex items-center gap-2 text-sm font-semibold">
            <ListOrdered aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            Top Processes ({sortedProcesses.length})
          </h2>
          <AnimatedTabs
            items={PROC_SORT_ITEMS}
            value={procSort}
            onChange={setProcSort}
            variant="pill"
            size="sm"
            ariaLabel="Sort processes by"
          />
        </div>
        {sortedProcesses.length === 0 ? (
          <p className="text-xs text-[var(--fg-muted)]">No process snapshot available for this node yet.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[520px] border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border)] text-[var(--fg-muted)]">
                  <th className="py-2 pr-3 font-medium">PID</th>
                  <th className="py-2 pr-3 font-medium">User</th>
                  <th className="py-2 pr-3 font-medium">Command</th>
                  <th className="py-2 pr-3 text-right font-medium">CPU %</th>
                  <th className="py-2 pr-3 text-right font-medium">RAM %</th>
                  <th className="py-2 text-right font-medium">RSS</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)] tabular-nums">
                {sortedProcesses.slice(0, 10).map((p) => (
                  <tr key={p.pid}>
                    <td className="py-2 pr-3 font-mono text-[var(--fg-muted)]">{p.pid}</td>
                    <td className="py-2 pr-3 text-[var(--fg-muted)]">{p.user}</td>
                    <td className="py-2 pr-3 font-mono font-medium">{p.command}</td>
                    <td className="py-2 pr-3 text-right">{p.cpu_percent.toFixed(1)}%</td>
                    <td className="py-2 pr-3 text-right">{p.mem_percent.toFixed(1)}%</td>
                    <td className="py-2 text-right text-[var(--fg-muted)]">{formatBytes(p.mem_rss_b)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* Network IPs + Ping & Core systemd Services */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h2 className="flex items-center gap-2 text-sm font-semibold">
              <Network aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              Network &amp; Connectivity
            </h2>
            {overview.network_info?.internet_ok ? (
              <span className="rounded-md bg-emerald-500/15 px-2 py-0.5 text-xs font-medium text-emerald-700 dark:text-emerald-300 tabular-nums">
                Internet {overview.network_info.ping_ms.toFixed(1)} ms
              </span>
            ) : (
              <span className="rounded-md bg-rose-500/15 px-2 py-0.5 text-xs font-medium text-rose-700 dark:text-rose-300">
                No Ping Reply
              </span>
            )}
          </div>
          {(overview.network_info?.ips ?? []).length === 0 ? (
            <p className="text-xs text-[var(--fg-muted)]">No active IPv4 interfaces detected.</p>
          ) : (
            <div className="divide-y divide-[var(--border)] text-xs">
              {overview.network_info.ips.map((item) => (
                <div key={`${item.iface}-${item.ip}`} className="flex items-center justify-between py-2 first:pt-0 last:pb-0">
                  <span className="font-mono text-[var(--fg-muted)]">{item.iface}</span>
                  <div className="flex items-center gap-2">
                    <span className="font-mono font-medium tabular-nums">{item.ip}</span>
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${
                        item.kind === "tailscale"
                          ? "bg-blue-500/15 text-blue-700 dark:text-blue-300"
                          : "bg-teal-500/15 text-teal-700 dark:text-teal-300"
                      }`}
                    >
                      {item.kind}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold">
            <ShieldCheck aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
            Core Services (systemd)
          </h2>
          {(overview.services ?? []).length === 0 ? (
            <p className="text-xs text-[var(--fg-muted)]">No service status available.</p>
          ) : (
            <div className="divide-y divide-[var(--border)] text-xs">
              {overview.services.map((s) => (
                <div key={s.name} className="flex flex-wrap items-center justify-between gap-2 py-2 first:pt-0 last:pb-0">
                  <div className="flex items-center gap-2">
                    <span className="font-mono font-medium">{s.name}</span>
                    <span
                      className={`rounded px-1.5 py-0.5 text-[11px] font-medium ${
                        s.state === "active"
                          ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                          : s.state === "failed"
                          ? "bg-rose-500/15 text-rose-700 dark:text-rose-300"
                          : "bg-amber-500/15 text-amber-800 dark:text-amber-300"
                      }`}
                    >
                      {s.state}
                    </span>
                  </div>
                  {isLocalNode && (
                    <div className="flex items-center gap-1">
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() =>
                          openLogs(
                            `/api/services/logs?unit=${encodeURIComponent(s.name)}&tail=80`,
                            `Service Logs: ${s.name}`
                          )
                        }
                      >
                        <Terminal aria-hidden="true" className="h-3.5 w-3.5" />
                        Logs
                      </Button>
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled={busyService === s.name}
                        onClick={() => {
                          setConfirmPw("");
                          setConfirmAction({ kind: "service", unit: s.name });
                        }}
                      >
                        <RotateCw aria-hidden="true" className={`h-3.5 w-3.5 ${busyService === s.name ? "animate-spin" : ""}`} />
                        Restart
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </section>
      </div>

      {/* Log Viewer Dialog */}
      <Dialog
        open={Boolean(logModal)}
        onOpenChange={(open) => {
          if (!open) {
            logAbortRef.current?.abort();
            setLogModal(null);
          }
        }}
      >
        <DialogContent
          title={
            <>
              <Terminal aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
              <span className="font-mono text-xs sm:text-sm">{logModal?.title}</span>
            </>
          }
        >
          <pre className="flex-1 overflow-auto p-4 font-mono text-xs leading-relaxed text-[var(--fg)]">
            {logModal?.loading ? "Loading logs..." : logModal?.lines.join("\n") || "(empty)"}
          </pre>
        </DialogContent>
      </Dialog>

      {/* Action Confirmation / Re-auth Dialog */}
      <Dialog open={confirmAction !== null} onOpenChange={(o) => !o && setConfirmAction(null)}>
        <DialogContent
          title={
            confirmAction?.kind === "docker"
              ? `${confirmAction.action === "stop" ? "Stop" : "Restart"} container ${confirmAction.container}?`
              : `Restart service ${confirmAction?.unit ?? ""}?`
          }
          className="max-w-sm"
        >
          <form onSubmit={submitConfirmedAction} className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
            <p>
              {confirmAction?.kind === "docker"
                ? `This will ${confirmAction.action} the Docker container "${confirmAction.container}".`
                : `This will run systemctl restart ${confirmAction?.unit}.`}
            </p>
            {authEnabled && (
              <label className="block space-y-1.5">
                <span className="block font-medium text-[var(--fg)]">Confirm with password / PIN</span>
                <Input
                  type="password"
                  value={confirmPw}
                  onChange={(e) => setConfirmPw(e.target.value)}
                  placeholder="Enter password / PIN"
                  required
                  autoFocus
                />
              </label>
            )}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" size="sm" onClick={() => setConfirmAction(null)}>
                Cancel
              </Button>
              <Button
                type="submit"
                variant={confirmAction?.kind === "docker" && confirmAction.action === "stop" ? "danger" : "primary"}
                size="sm"
                disabled={confirmBusy || (authEnabled && !confirmPw)}
              >
                {confirmBusy ? "Working..." : "Confirm"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function KpiCard({
  icon,
  label,
  value,
  sub,
  percent,
  warn,
}: {
  icon: React.ReactNode;
  label: string;
  value: string;
  sub: string;
  percent?: number;
  warn?: boolean;
}) {
  return (
    <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
      <div className="flex items-center justify-between text-xs font-medium text-[var(--fg-muted)]">
        <span>{label}</span>
        <span className="text-[var(--accent)]">{icon}</span>
      </div>
      <div className="mt-1.5 text-2xl font-bold tracking-tight tabular-nums">{value}</div>
      {percent !== undefined && (
        <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--border)]">
          <div
            className={`h-full rounded-full ${
              warn || percent >= 85 ? "bg-rose-500" : percent >= 70 ? "bg-amber-500" : "bg-teal-500"
            }`}
            style={{ width: `${Math.min(Math.max(percent, 2), 100)}%` }}
          />
        </div>
      )}
      <div className="mt-2 truncate text-xs text-[var(--fg-muted)] tabular-nums">{sub}</div>
    </div>
  );
}
