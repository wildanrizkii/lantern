import { useMemo, useRef, useState } from "react";
import { Activity, Radio, RotateCw, Settings, Terminal } from "lucide-react";
import { toast } from "sonner";
import type { FleetNode, ProbeResult, VPSCheck } from "../../types";
import { Button } from "../ui/Button";
import { Dialog, DialogContent } from "../ui/Dialog";
import { Input } from "../ui/Input";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";
import { StatusBadge } from "./StatusBadge";

type ServiceCategory = "all" | "systemd" | "network";

const CATEGORY_TABS: TabItem<ServiceCategory>[] = [
  { value: "all", label: "All" },
  { value: "systemd", label: "Systemd Units" },
  { value: "network", label: "Connectivity" },
];

interface ServiceRow {
  id: string;
  name: string;
  host: string;
  isLocal: boolean;
  category: "systemd" | "network";
  state: string;
  detail: string;
  probeKind?: "systemd" | "tcp" | "ping";
  probeTarget?: string;
  initialLatencyMs?: number;
}

interface Props {
  fleet: FleetNode[];
  vpsCheck?: VPSCheck;
  authEnabled: boolean;
  onRefresh: () => void;
  onOpenSettings?: () => void;
  compact?: boolean;
  onViewAll?: () => void;
}

export function ServicesPanel({
  fleet,
  vpsCheck,
  authEnabled,
  onRefresh,
  onOpenSettings,
  compact = false,
  onViewAll,
}: Props) {
  const [category, setCategory] = useState<ServiceCategory>("all");
  const [probes, setProbes] = useState<Record<string, ProbeResult>>({});
  const [probingId, setProbingId] = useState<string | null>(null);
  const [busyService, setBusyService] = useState<string | null>(null);
  const [logModal, setLogModal] = useState<{ title: string; lines: string[]; loading: boolean } | null>(null);
  const [confirmUnit, setConfirmUnit] = useState<string | null>(null);
  const [confirmPw, setConfirmPw] = useState("");
  const [confirmBusy, setConfirmBusy] = useState(false);
  const logAbortRef = useRef<AbortController | null>(null);

  const rows = useMemo<ServiceRow[]>(() => {
    const out: ServiceRow[] = [];

    for (const node of fleet) {
      const ov = node.overview;
      if (!ov) continue;
      for (const s of ov.services ?? []) {
        out.push({
          id: `svc:${node.summary.id}:${s.name}`,
          name: s.name,
          host: node.summary.name,
          isLocal: node.summary.is_local,
          category: "systemd",
          state: s.state,
          detail: node.summary.is_local ? "Local systemd unit" : "Remote agent unit",
          probeKind: node.summary.is_local ? "systemd" : undefined,
          probeTarget: node.summary.is_local ? s.name : undefined,
        });
      }

      if (node.summary.is_local) {
        out.push({
          id: "net:internet",
          name: "Internet Uplink (1.1.1.1)",
          host: node.summary.name,
          isLocal: true,
          category: "network",
          state: ov.network_info?.internet_ok ? "active" : "failed",
          detail: "ICMP reachability check",
          probeKind: "ping",
          probeTarget: "1.1.1.1",
          initialLatencyMs: ov.network_info?.internet_ok ? Math.round(ov.network_info.ping_ms) : undefined,
        });

        const tsIP = ov.network_info?.ips?.find((i) => i.kind === "tailscale");
        if (tsIP) {
          out.push({
            id: "net:tailscale",
            name: "Tailscale Mesh",
            host: node.summary.name,
            isLocal: true,
            category: "network",
            state: "active",
            detail: `${tsIP.iface} · ${tsIP.ip}`,
            probeKind: "ping",
            probeTarget: tsIP.ip,
          });
        }
      }
    }

    if (vpsCheck && vpsCheck.host && vpsCheck.host !== ":") {
      out.push({
        id: "net:vps-tcp",
        name: "Backup VPS Endpoint",
        host: vpsCheck.host,
        isLocal: true,
        category: "network",
        state: vpsCheck.reachable ? "active" : "failed",
        detail: vpsCheck.error || "TCP/SSH backup target",
        probeKind: "tcp",
        probeTarget: "vps",
        initialLatencyMs: vpsCheck.reachable ? vpsCheck.latency_ms : undefined,
      });
    }

    return out;
  }, [fleet, vpsCheck]);

  const filtered = useMemo(() => {
    if (category === "all") return rows;
    return rows.filter((r) => r.category === category);
  }, [rows, category]);

  const visibleRows = compact ? filtered.slice(0, 6) : filtered;

  const runProbe = async (row: ServiceRow) => {
    if (!row.probeKind || !row.probeTarget) return;
    setProbingId(row.id);
    try {
      const res = await fetch("/api/services/probe", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ kind: row.probeKind, target: row.probeTarget }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Probe failed");
      setProbes((prev) => ({ ...prev, [row.id]: body as ProbeResult }));
      if (body.ok) {
        toast.success(`${row.name}: ${body.state} (${body.latency_ms} ms)`);
      } else {
        toast.warning(`${row.name}: ${body.state}${body.error ? ` — ${body.error}` : ""}`);
      }
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setProbingId(null);
    }
  };

  const openLogs = async (unit: string) => {
    logAbortRef.current?.abort();
    const ctrl = new AbortController();
    logAbortRef.current = ctrl;
    setLogModal({ title: `Service Logs: ${unit}`, lines: [], loading: true });
    try {
      const res = await fetch(`/api/services/logs?unit=${encodeURIComponent(unit)}&tail=80`, {
        signal: ctrl.signal,
      });
      const body = await res.json();
      if (ctrl.signal.aborted) return;
      if (!res.ok) throw new Error(body.error || "Failed to load service logs");
      setLogModal({ title: `Service Logs: ${unit}`, lines: body.lines ?? [], loading: false });
    } catch (e) {
      if (ctrl.signal.aborted) return;
      toast.error((e as Error).message);
      setLogModal(null);
    }
  };

  const submitRestart = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!confirmUnit) return;
    setConfirmBusy(true);
    setBusyService(confirmUnit);
    try {
      const res = await fetch("/api/services/restart", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ unit: confirmUnit, password: confirmPw }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to restart service");
      toast.success(`Service ${confirmUnit} restarted.`);
      setConfirmUnit(null);
      setConfirmPw("");
      onRefresh();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setConfirmBusy(false);
      setBusyService(null);
    }
  };

  const activeCount = rows.filter((r) => r.state === "active").length;

  return (
    <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex items-center gap-2">
          <Activity aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold tracking-tight text-[var(--fg)]">Core Services</h2>
          <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
            {activeCount}/{rows.length} Active
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {!compact && (
            <AnimatedTabs
              items={CATEGORY_TABS}
              value={category}
              onChange={setCategory}
              variant="pill"
              size="sm"
              ariaLabel="Filter services by category"
            />
          )}
          {onOpenSettings && !compact && (
            <Button variant="secondary" size="sm" onClick={onOpenSettings}>
              <Settings aria-hidden="true" className="h-3.5 w-3.5" />
              Edit Units
            </Button>
          )}
          {compact && onViewAll && (
            <Button variant="ghost" size="sm" onClick={onViewAll}>
              View all
            </Button>
          )}
        </div>
      </div>

      {visibleRows.length === 0 ? (
        <p className="py-6 text-center text-xs text-[var(--fg-muted)]">
          No monitored services available.
        </p>
      ) : (
        <div
          tabIndex={0}
          role="region"
          aria-label="Monitored services table"
          className="overflow-x-auto"
        >
          <table className="w-full min-w-[600px] border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[var(--border)] text-[11px] font-medium text-[var(--fg-muted)]">
                <th scope="col" className="py-2 pr-3 font-medium">Service</th>
                <th scope="col" className="py-2 pr-3 font-medium">Status</th>
                <th scope="col" className="py-2 pr-3 font-medium">Endpoint / Scope</th>
                <th scope="col" className="py-2 pr-3 text-right font-medium">Latency</th>
                <th scope="col" className="py-2 text-right font-medium">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {visibleRows.map((row) => {
                const probe = probes[row.id];
                const effectiveState = probe ? probe.state : row.state;
                const latency = probe ? probe.latency_ms : row.initialLatencyMs;
                const isProbing = probingId === row.id;
                const isRestarting = busyService === row.name;

                return (
                  <tr
                    key={row.id}
                    className="transition-colors hover:bg-[var(--surface-elevated)]/40"
                  >
                    <td className="py-2.5 pr-3">
                      <div className="font-mono font-medium text-[var(--fg)]">{row.name}</div>
                      <div className="text-[11px] text-[var(--fg-muted)]">{row.host}</div>
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge label={effectiveState} />
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-[11px] text-[var(--fg-muted)]">
                      {row.detail}
                    </td>
                    <td className="py-2.5 pr-3 text-right font-mono tabular-nums text-[var(--fg-muted)]">
                      {latency !== undefined ? `${latency} ms` : "—"}
                    </td>
                    <td className="py-2.5 text-right">
                      {row.isLocal ? (
                        <div className="inline-flex items-center gap-1">
                          {row.probeKind && (
                            <Button
                              variant="secondary"
                              size="sm"
                              disabled={isProbing}
                              onClick={() => runProbe(row)}
                            >
                              <Radio aria-hidden="true" className={`h-3.5 w-3.5 ${isProbing ? "animate-pulse text-[var(--accent)]" : ""}`} />
                              {isProbing ? "Probing..." : "Probe"}
                            </Button>
                          )}
                          {row.category === "systemd" && (
                            <>
                              <Button variant="secondary" size="sm" onClick={() => openLogs(row.name)}>
                                <Terminal aria-hidden="true" className="h-3.5 w-3.5" />
                                Logs
                              </Button>
                              <Button
                                variant="secondary"
                                size="sm"
                                disabled={isRestarting}
                                onClick={() => {
                                  setConfirmPw("");
                                  setConfirmUnit(row.name);
                                }}
                              >
                                <RotateCw aria-hidden="true" className={`h-3.5 w-3.5 ${isRestarting ? "animate-spin" : ""}`} />
                                Restart
                              </Button>
                            </>
                          )}
                        </div>
                      ) : (
                        <span className="font-mono text-[11px] text-[var(--fg-muted)]">Read-only</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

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

      <Dialog open={confirmUnit !== null} onOpenChange={(o) => !o && setConfirmUnit(null)}>
        <DialogContent title={`Restart service ${confirmUnit ?? ""}?`} className="max-w-sm">
          <form onSubmit={submitRestart} className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
            <p>
              This will run <code className="font-mono text-[var(--fg)]">systemctl restart {confirmUnit}</code>.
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
              <Button type="button" variant="secondary" size="sm" onClick={() => setConfirmUnit(null)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" size="sm" disabled={confirmBusy || (authEnabled && !confirmPw)}>
                {confirmBusy ? "Working..." : "Confirm"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </section>
  );
}
