import { useMemo, useRef, useState } from "react";
import { Container, Play, RotateCw, Search, Square, Terminal } from "lucide-react";
import { toast } from "sonner";
import type { ContainerInfo, FleetNode } from "../../types";
import { Button } from "../ui/Button";
import { Dialog, DialogContent } from "../ui/Dialog";
import { Input } from "../ui/Input";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";
import { StatusBadge } from "./StatusBadge";

interface FlattenedContainer extends ContainerInfo {
  nodeId: string;
  nodeName: string;
  isLocal: boolean;
}

interface Props {
  fleet: FleetNode[];
  authEnabled: boolean;
  onRefresh: () => void;
  compact?: boolean;
  onViewAll?: () => void;
}

export function DockerFleetPanel({ fleet, authEnabled, onRefresh, compact = false, onViewAll }: Props) {
  const [hostFilter, setHostFilter] = useState<string>("all");
  const [search, setSearch] = useState("");
  const [busyContainer, setBusyContainer] = useState<string | null>(null);
  const [logModal, setLogModal] = useState<{ title: string; lines: string[]; loading: boolean } | null>(null);
  const [confirmAction, setConfirmAction] = useState<{ container: string; action: "stop" | "restart" } | null>(null);
  const [confirmPw, setConfirmPw] = useState("");
  const [confirmBusy, setConfirmBusy] = useState(false);
  const logAbortRef = useRef<AbortController | null>(null);

  const allContainers = useMemo<FlattenedContainer[]>(() => {
    const rows: FlattenedContainer[] = [];
    for (const node of fleet) {
      const list = node.overview?.containers ?? [];
      for (const c of list) {
        rows.push({
          ...c,
          nodeId: node.summary.id,
          nodeName: node.summary.name,
          isLocal: node.summary.is_local,
        });
      }
    }
    return rows;
  }, [fleet]);

  const hostTabs = useMemo<TabItem<string>[]>(() => {
    const items: TabItem<string>[] = [{ value: "all", label: "All" }];
    for (const node of fleet) {
      if (node.overview) {
        items.push({ value: node.summary.id, label: node.summary.name });
      }
    }
    return items;
  }, [fleet]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allContainers.filter((c) => {
      if (hostFilter !== "all" && c.nodeId !== hostFilter) return false;
      if (!q) return true;
      return (
        c.name.toLowerCase().includes(q) ||
        c.image.toLowerCase().includes(q) ||
        c.nodeName.toLowerCase().includes(q) ||
        c.state.toLowerCase().includes(q)
      );
    });
  }, [allContainers, hostFilter, search]);

  const visibleRows = compact ? filtered.slice(0, 6) : filtered;

  const openLogs = async (name: string) => {
    logAbortRef.current?.abort();
    const ctrl = new AbortController();
    logAbortRef.current = ctrl;
    setLogModal({ title: `Container Logs: ${name}`, lines: [], loading: true });
    try {
      const res = await fetch(`/api/docker/logs?container=${encodeURIComponent(name)}&tail=80`, {
        signal: ctrl.signal,
      });
      const body = await res.json();
      if (ctrl.signal.aborted) return;
      if (!res.ok) throw new Error(body.error || "Failed to load logs");
      setLogModal({ title: `Container Logs: ${name}`, lines: body.lines ?? [], loading: false });
    } catch (e) {
      if (ctrl.signal.aborted) return;
      toast.error((e as Error).message);
      setLogModal(null);
    }
  };

  const runStart = async (name: string) => {
    setBusyContainer(name);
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
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setBusyContainer(null);
    }
  };

  const submitConfirmed = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!confirmAction) return;
    setConfirmBusy(true);
    setBusyContainer(confirmAction.container);
    try {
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
      setConfirmAction(null);
      setConfirmPw("");
      onRefresh();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setConfirmBusy(false);
      setBusyContainer(null);
    }
  };

  const runningCount = allContainers.filter((c) => c.state === "running").length;

  return (
    <section className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex items-center gap-2">
          <Container aria-hidden="true" className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold tracking-tight text-[var(--fg)]">
            Docker Containers
          </h2>
          <span className="font-mono text-xs text-[var(--fg-muted)] tabular-nums">
            {runningCount}/{allContainers.length} Running
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {!compact && allContainers.length > 0 && (
            <div className="w-48">
              <Input
                type="search"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Filter container or image..."
                icon={<Search className="h-3.5 w-3.5" />}
                className="min-h-[32px] text-xs"
              />
            </div>
          )}
          {hostTabs.length > 2 && (
            <AnimatedTabs
              items={hostTabs}
              value={hostFilter}
              onChange={setHostFilter}
              variant="pill"
              size="sm"
              ariaLabel="Filter containers by host"
            />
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
          {search
            ? "No containers match the current search filter."
            : "No Docker containers reported by online nodes yet."}
        </p>
      ) : (
        <div
          tabIndex={0}
          role="region"
          aria-label="Docker containers table"
          className="overflow-x-auto"
        >
          <table className="w-full min-w-[640px] border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[var(--border)] text-[11px] font-medium text-[var(--fg-muted)]">
                <th scope="col" className="py-2 pr-3 font-medium">Container &amp; Image</th>
                <th scope="col" className="py-2 pr-3 font-medium">Host</th>
                <th scope="col" className="py-2 pr-3 font-medium">Status</th>
                <th scope="col" className="py-2 pr-3 text-right font-medium">CPU</th>
                <th scope="col" className="py-2 pr-3 text-right font-medium">Memory</th>
                <th scope="col" className="py-2 pr-3 font-medium">Uptime / State</th>
                <th scope="col" className="py-2 text-right font-medium">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {visibleRows.map((c) => {
                const running = c.state === "running";
                const isBusy = busyContainer === c.name;
                return (
                  <tr
                    key={`${c.nodeId}:${c.name}`}
                    className="transition-colors hover:bg-[var(--surface-elevated)]/40"
                  >
                    <td className="py-2.5 pr-3">
                      <div className="font-mono font-medium text-[var(--fg)]">{c.name}</div>
                      <div className="max-w-[220px] truncate font-mono text-[11px] text-[var(--fg-muted)]">
                        {c.image}
                      </div>
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-[11px] text-[var(--fg-muted)]">
                      {c.nodeName}
                    </td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge label={running ? "Running" : c.state} />
                    </td>
                    <td className="py-2.5 pr-3 text-right font-mono tabular-nums text-[var(--fg)]">
                      {c.cpu_perc || "-"}
                    </td>
                    <td className="py-2.5 pr-3 text-right font-mono tabular-nums text-[var(--fg-muted)]">
                      {c.mem_usage ? c.mem_usage.split("/")[0].trim() : "-"}
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-[11px] text-[var(--fg-muted)]">
                      {c.status}
                    </td>
                    <td className="py-2.5 text-right">
                      {c.isLocal ? (
                        <div className="inline-flex items-center gap-1">
                          <Button variant="secondary" size="sm" onClick={() => openLogs(c.name)}>
                            <Terminal aria-hidden="true" className="h-3.5 w-3.5" />
                            Logs
                          </Button>
                          {!running ? (
                            <Button
                              variant="secondary"
                              size="sm"
                              disabled={isBusy}
                              onClick={() => runStart(c.name)}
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
                                setConfirmAction({ container: c.name, action: "stop" });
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
                              setConfirmAction({ container: c.name, action: "restart" });
                            }}
                          >
                            <RotateCw aria-hidden="true" className={`h-3.5 w-3.5 ${isBusy ? "animate-spin" : ""}`} />
                            Restart
                          </Button>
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

      <Dialog open={confirmAction !== null} onOpenChange={(o) => !o && setConfirmAction(null)}>
        <DialogContent
          title={
            confirmAction
              ? `${confirmAction.action === "stop" ? "Stop" : "Restart"} container ${confirmAction.container}?`
              : "Confirm container action"
          }
          className="max-w-sm"
        >
          <form onSubmit={submitConfirmed} className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
            <p>
              This will {confirmAction?.action} the Docker container{" "}
              <span className="font-mono text-[var(--fg)]">{confirmAction?.container}</span>.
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
                variant={confirmAction?.action === "stop" ? "danger" : "primary"}
                size="sm"
                disabled={confirmBusy || (authEnabled && !confirmPw)}
              >
                {confirmBusy ? "Working..." : "Confirm"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </section>
  );
}
