import { lazy, Suspense, useEffect, useMemo, useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { LoginView } from "./components/views/LoginView";
import { AppShell, type RefreshMs } from "./components/layout/AppShell";
import { Button } from "./components/ui/Button";
import { Dialog, DialogContent } from "./components/ui/Dialog";
import { LanternLogo } from "./components/ui/LanternLogo";
import { DashboardSkeleton } from "./components/ui/Skeleton";
import { fetchJSON } from "./lib/api";
import type {
  AlertsReport,
  AuditEntry,
  AuthSettings,
  AuthStatus,
  BackupReport,
  FleetNode,
  FleetResponse,
  HistoryPoint,
  HistoryRange,
  NavTab,
  NodeRole,
  NodeSummary,
  NotificationSettings,
  PaginatedResult,
  ServicesConfig,
  SmartReport,
  SystemOverview,
  TelegramConfigStatus,
  TelegramLogEntry,
} from "./types";

const OverviewView = lazy(() =>
  import("./components/views/OverviewView").then((m) => ({ default: m.OverviewView }))
);
const ServersView = lazy(() =>
  import("./components/views/ServersView").then((m) => ({ default: m.ServersView }))
);
const VpsMonitoringView = lazy(() =>
  import("./components/views/VpsMonitoringView").then((m) => ({ default: m.VpsMonitoringView }))
);
const StbMonitoringView = lazy(() =>
  import("./components/views/StbMonitoringView").then((m) => ({ default: m.StbMonitoringView }))
);
const NetworkView = lazy(() =>
  import("./components/views/NetworkView").then((m) => ({ default: m.NetworkView }))
);
const StorageView = lazy(() =>
  import("./components/views/StorageView").then((m) => ({ default: m.StorageView }))
);
const DockerView = lazy(() =>
  import("./components/views/DockerView").then((m) => ({ default: m.DockerView }))
);
const ServicesView = lazy(() =>
  import("./components/views/ServicesView").then((m) => ({ default: m.ServicesView }))
);
const AlertsView = lazy(() =>
  import("./components/views/AlertsView").then((m) => ({ default: m.AlertsView }))
);
const SmartView = lazy(() =>
  import("./components/views/SmartView").then((m) => ({ default: m.SmartView }))
);
const BackupsView = lazy(() =>
  import("./components/views/BackupsView").then((m) => ({ default: m.BackupsView }))
);
const AuditView = lazy(() =>
  import("./components/views/AuditView").then((m) => ({ default: m.AuditView }))
);
const SettingsView = lazy(() =>
  import("./components/views/SettingsView").then((m) => ({ default: m.SettingsView }))
);

const VALID_TABS: readonly NavTab[] = [
  "overview",
  "servers",
  "vps",
  "stb",
  "network",
  "storage",
  "docker",
  "services",
  "alerts",
  "settings",
  "backups",
  "smart",
  "audit",
];

function getInitialTab(): NavTab {
  const seg = window.location.pathname.replace(/^\/+|\/+$/g, "").toLowerCase();
  if (VALID_TABS.includes(seg as NavTab)) {
    return seg as NavTab;
  }
  const param = new URLSearchParams(window.location.search).get("tab");
  return VALID_TABS.includes(param as NavTab) ? (param as NavTab) : "overview";
}

function getInitialNode(): string {
  const param = new URLSearchParams(window.location.search).get("node")?.trim();
  return param || "local";
}

function getInitialDark(): boolean {
  try {
    const raw = localStorage.getItem("lantern_theme");
    if (raw === "light") return false;
    if (raw === "dark") return true;
  } catch {
    // ignore storage errors
  }
  return true;
}

function getNodeRole(summary: NodeSummary): NodeRole {
  return summary.role ?? (summary.is_local ? "stb" : "vps");
}

export default function App() {
  const [tab, setTab] = useState<NavTab>(getInitialTab);
  const [selectedNode, setSelectedNode] = useState<string>(getInitialNode);
  const [sessionHint, setSessionHint] = useState<"in" | "out" | null>(() => {
    try {
      const raw = localStorage.getItem("lantern_session_hint");
      return raw === "in" || raw === "out" ? raw : null;
    } catch {
      return null;
    }
  });
  const [issuedTokens, setIssuedTokens] = useState<Record<string, string>>({});
  const [range, setRange] = useState<HistoryRange>("24h");
  const [refreshMs, setRefreshMs] = useState<RefreshMs>(5000);
  const [notifPage, setNotifPage] = useState(1);
  const [auditPage, setAuditPage] = useState(1);
  const [logoutOpen, setLogoutOpen] = useState(false);
  const [dark, setDark] = useState<boolean>(getInitialDark);
  const queryClient = useQueryClient();
  const smartReqIdRef = useRef(0);

  useEffect(() => {
    window.scrollTo(0, 0);
    document.documentElement.scrollTop = 0;
    document.body.scrollTop = 0;
  }, [tab]);

  useEffect(() => {
    const onPopState = () => {
      setTab(getInitialTab());
      setSelectedNode(getInitialNode());
    };
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  }, []);

  useEffect(() => {
    const scheme = dark ? "dark" : "light";
    document.documentElement.classList.toggle("dark", dark);
    const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
    if (meta) meta.content = scheme;
    try {
      localStorage.setItem("lantern_theme", scheme);
    } catch {
      // ignore storage errors
    }
  }, [dark]);

  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (e.key === "lantern_theme" && (e.newValue === "dark" || e.newValue === "light")) {
        setDark(e.newValue === "dark");
      }
    };
    window.addEventListener("storage", onStorage);
    return () => window.removeEventListener("storage", onStorage);
  }, []);

  const authQ = useQuery({
    queryKey: ["auth"],
    queryFn: ({ signal }) => fetchJSON<AuthStatus>("/api/auth/status", signal),
    staleTime: 10000,
  });

  useEffect(() => {
    if (!authQ.data) return;
    const next: "in" | "out" =
      !authQ.data.auth_enabled || authQ.data.authenticated ? "in" : "out";
    setSessionHint(next);
    try {
      localStorage.setItem("lantern_session_hint", next);
    } catch {
      // ignore storage errors
    }
  }, [authQ.data]);

  const canFetch = authQ.data?.authenticated === true;

  const fleetQ = useQuery({
    queryKey: ["fleet"],
    queryFn: ({ signal }) => fetchJSON<FleetResponse>("/api/fleet", signal),
    enabled: canFetch,
    refetchInterval: refreshMs || false,
  });

  const fleet: FleetNode[] = fleetQ.data?.nodes ?? [];

  const nodesList = useMemo<NodeSummary[]>(
    () => fleet.map((n) => n.summary),
    [fleet]
  );

  useEffect(() => {
    if (nodesList.length === 0) return;
    try {
      const cached: Record<string, string> = {};
      for (const n of nodesList) cached[n.id] = n.name;
      localStorage.setItem("lantern_node_names", JSON.stringify(cached));
    } catch {
      // ignore storage quota errors
    }
  }, [nodesList]);

  const resolvedNodeId = useMemo(() => {
    if (fleet.length === 0) return selectedNode;
    if (fleet.some((n) => n.summary.id === selectedNode)) return selectedNode;
    return fleet[0].summary.id;
  }, [fleet, selectedNode]);

  const activeNode = useMemo(
    () => fleet.find((n) => n.summary.id === resolvedNodeId) ?? fleet[0],
    [fleet, resolvedNodeId]
  );

  useEffect(() => {
    if ("scrollRestoration" in window.history) {
      window.history.scrollRestoration = "manual";
    }
  }, []);

  const pushNavState = (nextTab: NavTab, nextNode: string) => {
    if (nextTab === tab && nextNode === selectedNode) return;
    setTab(nextTab);
    setSelectedNode(nextNode);
    const url = new URL(window.location.href);
    url.pathname = nextTab === "overview" ? "/" : `/${nextTab}`;
    url.searchParams.delete("tab");
    if (nextNode === "local") {
      url.searchParams.delete("node");
    } else {
      url.searchParams.set("node", nextNode);
    }
    window.history.pushState({ tab: nextTab, node: nextNode }, "", url);
  };

  // Opsi 2A: Switching to STB/VPS Monitoring syncs active node to a matching role node.
  const handleTabChange = (nextTab: NavTab, explicitNodeId?: string) => {
    if (explicitNodeId !== undefined) {
      pushNavState(nextTab, explicitNodeId);
      return;
    }
    let nextNode = resolvedNodeId;
    if (nextTab === "stb" && fleet.length > 0) {
      const current = fleet.find((n) => n.summary.id === resolvedNodeId);
      if (!current || getNodeRole(current.summary) !== "stb") {
        const firstSTB = fleet.find((n) => getNodeRole(n.summary) === "stb");
        if (firstSTB) nextNode = firstSTB.summary.id;
      }
    } else if (nextTab === "vps" && fleet.length > 0) {
      const current = fleet.find((n) => n.summary.id === resolvedNodeId);
      if (!current || getNodeRole(current.summary) !== "vps") {
        const firstVPS = fleet.find((n) => getNodeRole(n.summary) === "vps");
        if (firstVPS) nextNode = firstVPS.summary.id;
      }
    }
    pushNavState(nextTab, nextNode);
  };

  // Opsi 2A: Changing global node switcher auto-syncs STB <-> VPS Monitoring views.
  const handleNodeChange = (nextNodeId: string) => {
    const target = fleet.find((n) => n.summary.id === nextNodeId);
    let nextTab = tab;
    if (target) {
      const targetRole = getNodeRole(target.summary);
      if (tab === "stb" && targetRole === "vps") {
        nextTab = "vps";
      } else if (tab === "vps" && targetRole === "stb") {
        nextTab = "stb";
      }
    }
    pushNavState(nextTab, nextNodeId);
  };

  const historyTargetNode = useMemo(() => {
    if (tab === "stb") {
      const match = fleet.find((n) => n.summary.id === resolvedNodeId && getNodeRole(n.summary) === "stb");
      return match?.summary.id ?? fleet.find((n) => getNodeRole(n.summary) === "stb")?.summary.id ?? resolvedNodeId;
    }
    if (tab === "vps") {
      const match = fleet.find((n) => n.summary.id === resolvedNodeId && getNodeRole(n.summary) === "vps");
      return match?.summary.id ?? fleet.find((n) => getNodeRole(n.summary) === "vps")?.summary.id ?? resolvedNodeId;
    }
    return resolvedNodeId;
  }, [tab, fleet, resolvedNodeId]);

  const historyQ = useQuery({
    queryKey: ["history", historyTargetNode, range],
    queryFn: ({ signal }) =>
      fetchJSON<HistoryPoint[]>(
        `/api/history?node=${encodeURIComponent(historyTargetNode)}&range=${range}`,
        signal
      ),
    enabled: canFetch,
    refetchInterval: refreshMs ? Math.max(refreshMs * 2, 15000) : false,
  });

  const alertsQ = useQuery({
    queryKey: ["alerts"],
    queryFn: ({ signal }) => fetchJSON<AlertsReport>("/api/alerts", signal),
    enabled: canFetch,
    refetchInterval: refreshMs ? Math.max(refreshMs * 2, 15000) : false,
  });

  const needsSmart = tab === "smart" || tab === "storage" || tab === "stb";
  const needsBackups =
    tab === "backups" ||
    tab === "overview" ||
    tab === "network" ||
    tab === "storage" ||
    tab === "services";
  const needsAudit = tab === "audit" || tab === "alerts";
  const needsNotifPanel = tab === "alerts" || tab === "backups";

  const smartQ = useQuery({
    queryKey: ["smart"],
    queryFn: ({ signal }) => fetchJSON<SmartReport>("/api/smart", signal),
    enabled: canFetch && needsSmart,
    refetchInterval: refreshMs ? 60000 : false,
  });

  const backupsQ = useQuery({
    queryKey: ["backups"],
    queryFn: ({ signal }) => fetchJSON<BackupReport>("/api/backups", signal),
    enabled: canFetch && needsBackups,
    refetchInterval: refreshMs ? 30000 : false,
  });

  const notifQ = useQuery({
    queryKey: ["notifications", notifPage],
    queryFn: ({ signal }) =>
      fetchJSON<PaginatedResult<TelegramLogEntry>>(`/api/notifications?page=${notifPage}&limit=8`, signal),
    enabled: canFetch,
    placeholderData: keepPreviousData,
    refetchInterval: refreshMs ? (needsNotifPanel ? 30000 : 60000) : false,
  });

  const notifSettingsQ = useQuery({
    queryKey: ["notification-settings"],
    queryFn: ({ signal }) => fetchJSON<NotificationSettings>("/api/notifications/settings", signal),
    enabled: canFetch,
    staleTime: 30000,
  });

  const telegramConfigQ = useQuery({
    queryKey: ["telegram-config"],
    queryFn: ({ signal }) => fetchJSON<TelegramConfigStatus>("/api/notifications/telegram", signal),
    enabled: canFetch && (tab === "settings" || tab === "alerts"),
    staleTime: 30000,
  });

  const servicesConfigQ = useQuery({
    queryKey: ["services-config"],
    queryFn: ({ signal }) => fetchJSON<ServicesConfig>("/api/services/config", signal),
    enabled: canFetch && tab === "settings",
    staleTime: 30000,
  });

  const authSettingsQ = useQuery({
    queryKey: ["auth-settings"],
    queryFn: ({ signal }) => fetchJSON<AuthSettings>("/api/auth/settings", signal),
    enabled: canFetch,
    staleTime: 30000,
  });

  const auditQ = useQuery({
    queryKey: ["audit", auditPage],
    queryFn: ({ signal }) =>
      fetchJSON<PaginatedResult<AuditEntry>>(`/api/audit?page=${auditPage}&limit=15`, signal),
    enabled: canFetch && needsAudit,
    placeholderData: keepPreviousData,
    refetchInterval: refreshMs ? 30000 : false,
  });

  const ackAlertMutation = useMutation({
    mutationFn: async ({ key, acknowledged }: { key: string; acknowledged: boolean }) => {
      const res = await fetch("/api/alerts/ack", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ key, acknowledged }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to update alert state");
      return body as AlertsReport;
    },
    onSuccess: (report, vars) => {
      queryClient.setQueryData(["alerts"], report);
      queryClient.invalidateQueries({ queryKey: ["audit"] });
      toast.success(vars.acknowledged ? "Alert acknowledged." : "Alert unacknowledged.");
    },
    onError: (err: Error) => {
      toast.error(err.message);
    },
  });

  const triggerMutation = useMutation({
    mutationFn: async () => {
      const res = await fetch("/api/backups/run", { method: "POST" });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || "Failed to start backup");
      }
      return res.json();
    },
    onSuccess: () => {
      toast.success("Manual backup started in background.");
      setTimeout(() => {
        queryClient.invalidateQueries({ queryKey: ["backups"] });
        queryClient.invalidateQueries({ queryKey: ["notifications"] });
        queryClient.invalidateQueries({ queryKey: ["audit"] });
      }, 3000);
    },
    onError: (err: Error) => {
      toast.error(err.message);
    },
  });

  const refreshSmart = async () => {
    const reqId = ++smartReqIdRef.current;
    try {
      const fresh = await fetchJSON<SmartReport>("/api/smart?refresh=1");
      if (reqId !== smartReqIdRef.current) return;
      queryClient.setQueryData(["smart"], fresh);
      toast.success("SMART data refreshed.");
    } catch (err) {
      if (reqId !== smartReqIdRef.current) return;
      toast.error((err as Error).message || "Failed to refresh SMART data.");
    }
  };

  const handleLogout = async () => {
    setLogoutOpen(false);
    setSessionHint("out");
    try {
      localStorage.setItem("lantern_session_hint", "out");
    } catch {
      // ignore storage errors
    }
    await fetch("/api/auth/logout", { method: "POST" });
    queryClient.clear();
    authQ.refetch();
  };

  const handleLoginSuccess = () => {
    setSessionHint("in");
    try {
      localStorage.setItem("lantern_session_hint", "in");
    } catch {
      // ignore storage errors
    }
    window.scrollTo(0, 0);
    queryClient.invalidateQueries({ queryKey: ["auth"] });
  };

  if (authQ.isLoading && sessionHint === "out") {
    return <LoginView onSuccess={handleLoginSuccess} />;
  }

  if (authQ.isLoading && sessionHint === null) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-[var(--bg)] text-[var(--accent)]">
        <LanternLogo className="h-9 w-9 animate-pulse" />
      </div>
    );
  }

  if (authQ.data?.auth_enabled && !authQ.data.authenticated) {
    return <LoginView onSuccess={handleLoginSuccess} />;
  }

  const isAuthLoading = authQ.isLoading;
  const authEnabled = Boolean(authQ.data?.auth_enabled);
  const localNode = fleet.find((n) => n.summary.is_local);
  const localOV: SystemOverview | undefined = localNode?.overview;
  const isDemo = Boolean(localOV?.demo_mode);
  const hddFreeBytes = localOV?.disks?.find((d) => d.mount_point === "/mnt/storage")?.free_b ?? 0;
  const socThreshold = notifSettingsQ.data?.soc_temp_threshold ?? 70;
  const onlineCount = nodesList.filter((n) => n.status === "online").length;
  const activeDisks = activeNode?.overview?.disks ?? [];
  const activeDiskTotal = activeDisks.reduce((acc, d) => acc + d.total_b, 0);
  const activeDiskUsed = activeDisks.reduce((acc, d) => acc + d.used_b, 0);
  const storageSummary =
    activeDiskTotal > 0
      ? {
          usedB: activeDiskUsed,
          totalB: activeDiskTotal,
          percent: (activeDiskUsed / activeDiskTotal) * 100,
        }
      : undefined;

  const lastUpdated = fleetQ.dataUpdatedAt
    ? new Date(fleetQ.dataUpdatedAt).toLocaleTimeString("en-GB", {
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
      })
    : "-";

  const refreshFleet = () => {
    queryClient.invalidateQueries({ queryKey: ["fleet"] });
    queryClient.invalidateQueries({ queryKey: ["alerts"] });
    queryClient.invalidateQueries({ queryKey: ["audit"] });
  };

  return (
    <>
      <AppShell
        activeTab={tab}
        onTabChange={(next) => handleTabChange(next)}
        nodes={nodesList}
        selectedNode={resolvedNodeId}
        onSelectNode={handleNodeChange}
        activeAlerts={alertsQ.data?.active ?? []}
        recentNotifs={notifQ.data?.items ?? []}
        alertsUnackedCount={alertsQ.data?.unacked_count ?? 0}
        onAckAlert={(key, acknowledged) => ackAlertMutation.mutate({ key, acknowledged })}
        storageSummary={storageSummary}
        lastUpdated={lastUpdated}
        isLoading={isAuthLoading || (fleetQ.isLoading && fleet.length === 0)}
        isFetching={fleetQ.isFetching}
        isDemo={isDemo}
        refreshMs={refreshMs}
        onRefreshMsChange={setRefreshMs}
        onRefreshNow={() => queryClient.invalidateQueries()}
        dark={dark}
        onToggleDark={() => setDark((d) => !d)}
        authEnabled={authEnabled}
        onRequestLogout={() => setLogoutOpen(true)}
      >
        {fleetQ.isError && (
          <div className="mb-4 rounded-xl border border-red-500/35 bg-red-500/10 px-4 py-3 text-xs text-red-700 dark:text-red-300">
            Connection lost. Retrying automatically. ({(fleetQ.error as Error).message})
          </div>
        )}

        {isAuthLoading || (fleetQ.isLoading && fleet.length === 0) ? (
          <DashboardSkeleton />
        ) : (
          <Suspense fallback={<DashboardSkeleton />}>
            <div key={tab} className="tab-panel-enter w-full">
              {tab === "overview" &&
                (activeNode ? (
                  <OverviewView
                    activeNode={activeNode}
                    totalNodes={nodesList.length}
                    onlineNodes={onlineCount}
                    history={historyQ.data ?? []}
                    range={range}
                    onRangeChange={setRange}
                    alerts={alertsQ.data}
                    recentNotifs={notifQ.data?.items}
                    notifSettings={notifSettingsQ.data}
                    backups={backupsQ.data}
                    issuedTokens={issuedTokens}
                    authEnabled={authEnabled}
                    dark={dark}
                    onToggleDark={setDark}
                    onAckAlert={(key, acknowledged) => ackAlertMutation.mutate({ key, acknowledged })}
                    onNavigate={handleTabChange}
                    onRefresh={refreshFleet}
                    onNodesChanged={refreshFleet}
                    onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                  />
                ) : (
                  <DashboardSkeleton />
                ))}

              {tab === "servers" && (
                <ServersView
                  fleet={fleet}
                  socThreshold={socThreshold}
                  issuedTokens={issuedTokens}
                  onSelectNode={handleNodeChange}
                  onNavigate={handleTabChange}
                  onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                  onNodesChanged={refreshFleet}
                />
              )}

              {tab === "vps" && (
                <VpsMonitoringView
                  fleet={fleet}
                  selectedNode={resolvedNodeId}
                  onSelectNode={handleNodeChange}
                  onNavigate={handleTabChange}
                  history={historyQ.data ?? []}
                  range={range}
                  onRangeChange={setRange}
                  issuedTokens={issuedTokens}
                  onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                  onNodesChanged={refreshFleet}
                />
              )}

              {tab === "stb" && (
                <StbMonitoringView
                  fleet={fleet}
                  selectedNode={resolvedNodeId}
                  onSelectNode={handleNodeChange}
                  onNavigate={handleTabChange}
                  history={historyQ.data ?? []}
                  smart={smartQ.data}
                  range={range}
                  socThreshold={socThreshold}
                  onRangeChange={setRange}
                  issuedTokens={issuedTokens}
                  onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                  onNodesChanged={refreshFleet}
                />
              )}

              {tab === "network" &&
                (activeNode ? (
                  <NetworkView
                    activeNode={activeNode}
                    history={historyQ.data ?? []}
                    range={range}
                    onRangeChange={setRange}
                    backups={backupsQ.data}
                    issuedTokens={issuedTokens}
                    onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                    onNodesChanged={refreshFleet}
                  />
                ) : (
                  <DashboardSkeleton />
                ))}

              {tab === "storage" &&
                (activeNode ? (
                  <StorageView
                    activeNode={activeNode}
                    history={historyQ.data ?? []}
                    range={range}
                    onRangeChange={setRange}
                    smart={smartQ.data}
                    backups={backupsQ.data}
                    onNavigate={(next) => handleTabChange(next)}
                    issuedTokens={issuedTokens}
                    onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                    onNodesChanged={refreshFleet}
                  />
                ) : (
                  <DashboardSkeleton />
                ))}

              {tab === "docker" &&
                (activeNode ? (
                  <DockerView
                    activeNode={activeNode}
                    authEnabled={authEnabled}
                    onRefresh={refreshFleet}
                    issuedTokens={issuedTokens}
                    onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                    onNodesChanged={refreshFleet}
                  />
                ) : (
                  <DashboardSkeleton />
                ))}

              {tab === "services" &&
                (activeNode ? (
                  <ServicesView
                    activeNode={activeNode}
                    backups={backupsQ.data}
                    authEnabled={authEnabled}
                    onRefresh={refreshFleet}
                    onOpenSettings={() => handleTabChange("settings")}
                    issuedTokens={issuedTokens}
                    onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                    onNodesChanged={refreshFleet}
                  />
                ) : (
                  <DashboardSkeleton />
                ))}

              {tab === "alerts" && (
                <AlertsView
                  activeNodeId={resolvedNodeId}
                  activeNodeName={activeNode?.summary.name ?? resolvedNodeId}
                  alerts={alertsQ.data}
                  notifications={notifQ.data}
                  notifLoading={notifQ.isLoading}
                  notifFetching={notifQ.isFetching}
                  onNotifPageChange={setNotifPage}
                  audit={auditQ.data}
                  telegramConfig={telegramConfigQ.data}
                  onAckAlert={(key, acknowledged) => ackAlertMutation.mutate({ key, acknowledged })}
                  onRefresh={() => {
                    queryClient.invalidateQueries({ queryKey: ["alerts"] });
                    queryClient.invalidateQueries({ queryKey: ["notifications"] });
                    queryClient.invalidateQueries({ queryKey: ["audit"] });
                  }}
                  onNavigate={(next) => handleTabChange(next)}
                />
              )}

              {tab === "smart" &&
                (smartQ.data ? (
                  <SmartView
                    smart={smartQ.data}
                    isFetching={smartQ.isFetching}
                    authEnabled={authEnabled}
                    onRefresh={refreshSmart}
                  />
                ) : (
                  <DashboardSkeleton />
                ))}

              {tab === "backups" &&
                (backupsQ.data ? (
                  <BackupsView
                    backups={backupsQ.data}
                    notifications={notifQ.data}
                    notifLoading={notifQ.isLoading}
                    notifFetching={notifQ.isFetching}
                    authEnabled={authEnabled}
                    onNotifPageChange={setNotifPage}
                    hddFreeBytes={hddFreeBytes}
                    isTriggering={triggerMutation.isPending}
                    onRunNow={() => triggerMutation.mutate()}
                    onOpenSettings={() => handleTabChange("settings")}
                    onConfigSaved={() => {
                      queryClient.invalidateQueries({ queryKey: ["backups"] });
                      queryClient.invalidateQueries({ queryKey: ["notification-settings"] });
                      queryClient.invalidateQueries({ queryKey: ["notifications"] });
                      queryClient.invalidateQueries({ queryKey: ["alerts"] });
                      queryClient.invalidateQueries({ queryKey: ["audit"] });
                    }}
                  />
                ) : (
                  <DashboardSkeleton />
                ))}

              {tab === "audit" && (
                <AuditView
                  data={auditQ.data}
                  authEnabled={authEnabled}
                  loading={auditQ.isLoading}
                  isFetching={auditQ.isFetching}
                  onPageChange={setAuditPage}
                />
              )}

              {tab === "settings" && (
                <SettingsView
                  authSettings={authSettingsQ.data}
                  notifSettings={notifSettingsQ.data}
                  telegramConfig={telegramConfigQ.data}
                  servicesConfig={servicesConfigQ.data}
                  dark={dark}
                  refreshMs={refreshMs}
                  onToggleDark={setDark}
                  onRefreshMsChange={setRefreshMs}
                  onAuthChanged={() => {
                    queryClient.invalidateQueries({ queryKey: ["auth"] });
                    queryClient.invalidateQueries({ queryKey: ["auth-settings"] });
                    queryClient.invalidateQueries({ queryKey: ["audit"] });
                  }}
                  onNotifChanged={() => {
                    queryClient.invalidateQueries({ queryKey: ["notification-settings"] });
                    queryClient.invalidateQueries({ queryKey: ["telegram-config"] });
                    queryClient.invalidateQueries({ queryKey: ["notifications"] });
                    queryClient.invalidateQueries({ queryKey: ["alerts"] });
                    queryClient.invalidateQueries({ queryKey: ["audit"] });
                  }}
                  onServicesChanged={() => {
                    queryClient.invalidateQueries({ queryKey: ["services-config"] });
                    queryClient.invalidateQueries({ queryKey: ["fleet"] });
                    queryClient.invalidateQueries({ queryKey: ["audit"] });
                  }}
                  onResetNodeCache={() => {
                    try {
                      localStorage.removeItem("lantern_node_names");
                    } catch {
                      // ignore
                    }
                    queryClient.invalidateQueries({ queryKey: ["fleet"] });
                    toast.success("Cached node names cleared.");
                  }}
                  onRequestLogout={() => setLogoutOpen(true)}
                />
              )}
            </div>
          </Suspense>
        )}
      </AppShell>

      <Dialog open={logoutOpen} onOpenChange={setLogoutOpen}>
        <DialogContent title="Sign out of lantern?" className="max-w-sm">
          <div className="space-y-4 p-4 text-sm text-[var(--fg-muted)]">
            <p>
              Your current session cookie will be cleared and you will need to enter your password or PIN again.
            </p>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" size="sm" onClick={() => setLogoutOpen(false)}>
                Cancel
              </Button>
              <Button variant="primary" size="sm" onClick={handleLogout}>
                Sign Out
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
