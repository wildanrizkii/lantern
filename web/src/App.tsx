import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  Copy,
  Database,
  HardDrive,
  KeyRound,
  LogOut,
  Moon,
  RefreshCw,
  Settings,
  Shield,
  Sun,
} from "lucide-react";
import { toast } from "sonner";
import { copyToClipboard } from "./lib/utils";
import { LoginScreen } from "./components/LoginScreen";
import { buildAgentSnippet, NodesBar } from "./components/NodesBar";
import { AnimatedTabs, type TabItem } from "./components/ui/Tabs";
import { Button } from "./components/ui/Button";
import { Select } from "./components/ui/Select";
import { LanternLogo } from "./components/ui/LanternLogo";
import { Dialog, DialogContent } from "./components/ui/Dialog";
import { DashboardSkeleton } from "./components/ui/Skeleton";
import type {
  AuditEntry,
  AuthSettings,
  AuthStatus,
  BackupReport,
  HistoryPoint,
  NodeSummary,
  NotificationSettings,
  PaginatedResult,
  ServicesConfig,
  SmartReport,
  SystemOverview,
  TelegramConfigStatus,
  TelegramLogEntry,
} from "./types";

const OverviewTab = lazy(() =>
  import("./components/OverviewTab").then((m) => ({ default: m.OverviewTab }))
);
const SmartTab = lazy(() =>
  import("./components/SmartTab").then((m) => ({ default: m.SmartTab }))
);
const BackupsTab = lazy(() =>
  import("./components/BackupsTab").then((m) => ({ default: m.BackupsTab }))
);
const AuditTab = lazy(() =>
  import("./components/AuditTab").then((m) => ({ default: m.AuditTab }))
);
const SettingsTab = lazy(() =>
  import("./components/SettingsTab").then((m) => ({ default: m.SettingsTab }))
);

type Tab = "overview" | "smart" | "backups" | "audit" | "settings";
type RefreshMs = 0 | 5000 | 15000 | 30000;

const VALID_TABS: readonly Tab[] = ["overview", "smart", "backups", "audit", "settings"];

function getInitialTab(): Tab {
  const param = new URLSearchParams(window.location.search).get("tab");
  return VALID_TABS.includes(param as Tab) ? (param as Tab) : "overview";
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

const NAV_ITEMS: TabItem<Tab>[] = [
  { value: "overview", label: "Overview", icon: <Activity aria-hidden="true" className="h-3.5 w-3.5" /> },
  { value: "smart", label: "SMART", icon: <HardDrive aria-hidden="true" className="h-3.5 w-3.5" /> },
  { value: "backups", label: "Backup", icon: <Database aria-hidden="true" className="h-3.5 w-3.5" /> },
  { value: "audit", label: "Audit", icon: <Shield aria-hidden="true" className="h-3.5 w-3.5" /> },
  { value: "settings", label: "Settings", icon: <Settings aria-hidden="true" className="h-3.5 w-3.5" /> },
];

const REFRESH_OPTIONS = [
  { value: "0", label: "Paused" },
  { value: "5000", label: "5s" },
  { value: "15000", label: "15s" },
  { value: "30000", label: "30s" },
];

async function fetchJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { signal });
  if (res.status === 401) {
    throw new Error("UNAUTHORIZED");
  }
  if (!res.ok) throw new Error(`${res.status} ${res.statusText}`);
  return res.json();
}

export default function App() {
  const [tab, setTab] = useState<Tab>(getInitialTab);
  const [selectedNode, setSelectedNode] = useState<string>(getInitialNode);
  const [cachedNames, setCachedNames] = useState<Record<string, string>>(() => {
    try {
      const raw = localStorage.getItem("lantern_node_names");
      return raw ? (JSON.parse(raw) as Record<string, string>) : {};
    } catch {
      return {};
    }
  });
  const [sessionHint, setSessionHint] = useState<"in" | "out" | null>(() => {
    try {
      const raw = localStorage.getItem("lantern_session_hint");
      return raw === "in" || raw === "out" ? raw : null;
    } catch {
      return null;
    }
  });
  const [issuedTokens, setIssuedTokens] = useState<Record<string, string>>({});
  const [rotatingPending, setRotatingPending] = useState(false);
  const [range, setRange] = useState<"1h" | "6h" | "24h">("24h");
  const [refreshMs, setRefreshMs] = useState<RefreshMs>(5000);
  const [notifPage, setNotifPage] = useState(1);
  const [auditPage, setAuditPage] = useState(1);
  const [logoutOpen, setLogoutOpen] = useState(false);
  const [dark, setDark] = useState<boolean>(getInitialDark);
  const queryClient = useQueryClient();
  const smartReqIdRef = useRef(0);

  const handleTabChange = (nextTab: Tab) => {
    if (nextTab === tab) return;
    setTab(nextTab);
    const url = new URL(window.location.href);
    url.searchParams.set("tab", nextTab);
    window.history.pushState({ tab: nextTab, node: selectedNode }, "", url);
  };

  const handleNodeChange = (nextNode: string) => {
    if (nextNode === selectedNode) return;
    setSelectedNode(nextNode);
    const url = new URL(window.location.href);
    if (nextNode === "local") {
      url.searchParams.delete("node");
    } else {
      url.searchParams.set("node", nextNode);
    }
    window.history.pushState({ tab, node: nextNode }, "", url);
  };

  useEffect(() => {
    if ("scrollRestoration" in window.history) {
      window.history.scrollRestoration = "manual";
    }
    window.scrollTo(0, 0);
  }, []);

  useEffect(() => {
    const onPopState = () => {
      setTab(getInitialTab());
      setSelectedNode(getInitialNode());
    };
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    try {
      localStorage.setItem("lantern_theme", dark ? "dark" : "light");
    } catch {
      // ignore storage errors
    }
  }, [dark]);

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

  const nodesQ = useQuery({
    queryKey: ["nodes"],
    queryFn: ({ signal }) => fetchJSON<NodeSummary[]>("/api/nodes", signal),
    enabled: canFetch,
    refetchInterval: refreshMs ? 15000 : false,
  });

  useEffect(() => {
    if (!nodesQ.data) return;
    setCachedNames((prev) => {
      const next = { ...prev };
      let changed = false;
      for (const n of nodesQ.data) {
        if (next[n.id] !== n.name) {
          next[n.id] = n.name;
          changed = true;
        }
      }
      if (changed) {
        try {
          localStorage.setItem("lantern_node_names", JSON.stringify(next));
        } catch {
          // ignore storage quota errors
        }
      }
      return changed ? next : prev;
    });
  }, [nodesQ.data]);

  const overviewQ = useQuery({
    queryKey: ["overview", selectedNode],
    queryFn: ({ signal }) => fetchJSON<SystemOverview>(`/api/overview?node=${encodeURIComponent(selectedNode)}`, signal),
    enabled: canFetch,
    refetchInterval: refreshMs || false,
  });

  const historyQ = useQuery({
    queryKey: ["history", selectedNode, range],
    queryFn: ({ signal }) => fetchJSON<HistoryPoint[]>(`/api/history?node=${encodeURIComponent(selectedNode)}&range=${range}`, signal),
    enabled: canFetch,
    refetchInterval: refreshMs ? Math.max(refreshMs * 2, 15000) : false,
  });

  const smartQ = useQuery({
    queryKey: ["smart"],
    queryFn: ({ signal }) => fetchJSON<SmartReport>("/api/smart", signal),
    enabled: canFetch,
    refetchInterval: refreshMs ? 60000 : false,
  });

  const backupsQ = useQuery({
    queryKey: ["backups"],
    queryFn: ({ signal }) => fetchJSON<BackupReport>("/api/backups", signal),
    enabled: canFetch,
    refetchInterval: refreshMs ? 30000 : false,
  });

  const notifQ = useQuery({
    queryKey: ["notifications", notifPage],
    queryFn: ({ signal }) =>
      fetchJSON<PaginatedResult<TelegramLogEntry>>(`/api/notifications?page=${notifPage}&limit=8`, signal),
    enabled: canFetch,
    placeholderData: keepPreviousData,
    refetchInterval: refreshMs ? 30000 : false,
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
    enabled: canFetch && tab === "settings",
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
    enabled: canFetch,
    placeholderData: keepPreviousData,
    refetchInterval: refreshMs ? 30000 : false,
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
    return <LoginScreen onSuccess={handleLoginSuccess} />;
  }

  if (authQ.isLoading && sessionHint === null) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-[var(--bg)] text-[var(--accent)]">
        <LanternLogo className="h-9 w-9 animate-pulse" />
      </div>
    );
  }

  if (authQ.data?.auth_enabled && !authQ.data.authenticated) {
    return <LoginScreen onSuccess={handleLoginSuccess} />;
  }

  const isAuthLoading = authQ.isLoading;
  const authEnabled = Boolean(authQ.data?.auth_enabled);

  const activeNodeObj = nodesQ.data?.find((n) => n.id === selectedNode);
  const headerTitle =
    activeNodeObj?.name ??
    cachedNames[selectedNode] ??
    (selectedNode === "local" ? overviewQ.data?.hostname ?? "b860h-server" : selectedNode);

  const isDemo = overviewQ.data?.demo_mode;
  const hddFreeBytes =
    overviewQ.data?.disks.find((d) => d.mount_point === "/mnt/storage")?.free_b ?? 0;

  const connStatus =
    activeNodeObj && !activeNodeObj.is_local
      ? activeNodeObj.status === "online"
        ? { label: "Online", dot: "bg-emerald-500", text: "text-emerald-700 dark:text-emerald-300" }
        : activeNodeObj.status === "stale"
        ? { label: "Stale", dot: "bg-amber-500", text: "text-amber-800 dark:text-amber-300" }
        : { label: "Offline", dot: "bg-rose-500", text: "text-rose-700 dark:text-rose-300" }
      : overviewQ.isError
      ? { label: "Offline", dot: "bg-rose-500", text: "text-rose-700 dark:text-rose-300" }
      : { label: "Online", dot: "bg-emerald-500", text: "text-emerald-700 dark:text-emerald-300" };

  const rotatePendingToken = async (nodeId: string) => {
    setRotatingPending(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/rotate`, { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to generate token");
      setIssuedTokens((prev) => ({ ...prev, [nodeId]: body.token }));
      queryClient.invalidateQueries({ queryKey: ["audit"] });
      toast.success("New token generated.");
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setRotatingPending(false);
    }
  };

  const copySnippet = async (label: string, text: string) => {
    const ok = await copyToClipboard(text);
    if (ok) {
      toast.success(`${label} copied.`);
    } else {
      toast.error("Failed to copy. Please select and copy manually.");
    }
  };

  const lastUpdated = overviewQ.dataUpdatedAt
    ? new Date(overviewQ.dataUpdatedAt).toLocaleTimeString("en-GB", {
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
      })
    : "-";

  return (
    <div className="flex min-h-dvh flex-col bg-[var(--bg)] text-[var(--fg)]">
      <header className="sticky top-0 z-20 border-b border-[var(--border)] bg-[var(--surface)]">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-3 px-4 lg:grid lg:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] lg:flex-nowrap">
          <div className="flex min-h-[56px] min-w-0 items-center gap-1.5">
            <LanternLogo className="h-5 w-5 shrink-0 text-[var(--accent)]" />
            <h1
              title={headerTitle}
              className="min-w-0 max-w-[160px] truncate text-sm font-semibold tracking-tight sm:max-w-[220px] lg:max-w-[180px]"
            >
              {headerTitle}
            </h1>
            <span
              className={`inline-flex shrink-0 items-center gap-1.5 text-[11px] font-medium xl:min-w-[64px] ${connStatus.text}`}
              title={`${connStatus.label}${overviewQ.data ? ` · Last updated ${lastUpdated}` : ""}`}
              aria-label={`Status: ${connStatus.label}`}
            >
              <span className={`h-2 w-2 shrink-0 rounded-full ${connStatus.dot}`} aria-hidden="true" />
              <span className="hidden xl:inline">{connStatus.label}</span>
            </span>
            {isDemo && (
              <span className="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-amber-800 dark:text-amber-300">
                DEMO
              </span>
            )}
          </div>

          <nav
            aria-label="Primary navigation"
            className="order-3 w-full border-t border-[var(--border)]/60 lg:order-2 lg:w-auto lg:justify-self-center lg:border-t-0"
          >
            <AnimatedTabs
              items={NAV_ITEMS}
              value={tab}
              onChange={handleTabChange}
              variant="underline"
              size="md"
              ariaLabel="Primary tabs"
            />
          </nav>

          <div className="order-2 flex min-h-[56px] shrink-0 items-center justify-end gap-1 lg:order-3 lg:justify-self-end">
            <Select
              ariaLabel="Auto-refresh interval"
              variant="ghost"
              value={String(refreshMs)}
              options={REFRESH_OPTIONS}
              onValueChange={(v) => setRefreshMs(Number(v) as RefreshMs)}
            />

            <Button
              variant="ghost"
              size="icon"
              onClick={() => queryClient.invalidateQueries()}
              aria-label={`Refresh data (last updated ${lastUpdated})`}
              title={`Last updated: ${lastUpdated}`}
            >
              <RefreshCw
                aria-hidden="true"
                className={`h-4 w-4 ${
                  overviewQ.isFetching ? "animate-spin text-[var(--accent)]" : ""
                }`}
              />
            </Button>

            <Button
              variant="ghost"
              size="icon"
              onClick={() => setDark((d) => !d)}
              aria-label="Toggle theme"
              title={dark ? "Switch to light mode" : "Switch to dark mode"}
            >
              {dark ? <Sun aria-hidden="true" className="h-4 w-4" /> : <Moon aria-hidden="true" className="h-4 w-4" />}
            </Button>

            {authEnabled && (
              <Button
                variant="danger"
                size="icon"
                onClick={() => setLogoutOpen(true)}
                aria-label="Sign out"
                title="Sign out"
              >
                <LogOut aria-hidden="true" className="h-4 w-4" />
              </Button>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-5">
        {overviewQ.isError && selectedNode === "local" && (
          <div className="mb-4 rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300">
            Connection lost. Retrying automatically. ({(overviewQ.error as Error).message})
          </div>
        )}

        {isAuthLoading ? (
          <DashboardSkeleton />
        ) : (
          <Suspense fallback={<DashboardSkeleton />}>
            <div key={tab} className="tab-panel-enter">
              {tab === "overview" && (
                <div className="space-y-4">
                  <NodesBar
                    nodes={nodesQ.data ?? [{ id: "local", name: headerTitle, is_local: true, status: "online", last_seen: "" }]}
                    selectedNode={selectedNode}
                    onSelectNode={handleNodeChange}
                    onTokenIssued={(id, tok) => setIssuedTokens((prev) => ({ ...prev, [id]: tok }))}
                    onNodesChanged={() => {
                      queryClient.invalidateQueries({ queryKey: ["nodes"] });
                      queryClient.invalidateQueries({ queryKey: ["audit"] });
                    }}
                  />
                  {overviewQ.data ? (
                    <OverviewTab
                      overview={overviewQ.data}
                      history={historyQ.data ?? []}
                      range={range}
                      authEnabled={authEnabled}
                      isLocalNode={selectedNode === "local"}
                      onRangeChange={setRange}
                      onRefresh={() => queryClient.invalidateQueries({ queryKey: ["overview", selectedNode] })}
                    />
                  ) : overviewQ.isLoading ? (
                    <DashboardSkeleton />
                  ) : overviewQ.isError && selectedNode !== "local" ? (
                    <div className="space-y-4 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-5 text-xs">
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <div>
                          <h2 className="text-sm font-semibold text-[var(--fg)]">
                            Waiting for the first heartbeat from <span className="font-mono">{selectedNode}</span>
                          </h2>
                          <p className="mt-1 text-[var(--fg-muted)]">
                            Install and start <code>lantern-agent</code> on your remote server using the setup command below.
                          </p>
                        </div>
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={rotatingPending}
                          onClick={() => rotatePendingToken(selectedNode)}
                        >
                          <KeyRound aria-hidden="true" className="h-3.5 w-3.5" />
                          {rotatingPending ? "Generating..." : issuedTokens[selectedNode] ? "Regenerate Token" : "Generate New Token"}
                        </Button>
                      </div>

                      <div>
                        <div className="mb-1 flex items-center justify-between">
                          <span className="font-medium text-[var(--fg-muted)]">
                            {issuedTokens[selectedNode]
                              ? "Ready-to-run systemd setup command"
                              : "Template command (click Generate New Token above if you lost the token)"}
                          </span>
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() =>
                              copySnippet(
                                "Command",
                                buildAgentSnippet(selectedNode, issuedTokens[selectedNode] || "<PASTE_TOKEN_HERE>")
                              )
                            }
                          >
                            <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                            Copy
                          </Button>
                        </div>
                        <pre className="max-h-64 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] p-3 font-mono text-[11px] leading-relaxed text-[var(--fg)]">
                          {buildAgentSnippet(selectedNode, issuedTokens[selectedNode] || "<PASTE_TOKEN_HERE>")}
                        </pre>
                      </div>
                    </div>
                  ) : null}
                </div>
              )}
              {tab === "smart" && (
                smartQ.data ? (
                  <SmartTab
                    smart={smartQ.data}
                    isFetching={smartQ.isFetching}
                    authEnabled={authEnabled}
                    onRefresh={refreshSmart}
                  />
                ) : (
                  <DashboardSkeleton />
                )
              )}
              {tab === "backups" && (
                backupsQ.data ? (
                  <BackupsTab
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
                      queryClient.invalidateQueries({ queryKey: ["audit"] });
                    }}
                  />
                ) : (
                  <DashboardSkeleton />
                )
              )}
              {tab === "audit" && (
                <AuditTab
                  data={auditQ.data}
                  authEnabled={authEnabled}
                  loading={auditQ.isLoading}
                  isFetching={auditQ.isFetching}
                  onPageChange={setAuditPage}
                />
              )}
              {tab === "settings" && (
                <SettingsTab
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
                    queryClient.invalidateQueries({ queryKey: ["audit"] });
                  }}
                  onServicesChanged={() => {
                    queryClient.invalidateQueries({ queryKey: ["services-config"] });
                    queryClient.invalidateQueries({ queryKey: ["overview"] });
                    queryClient.invalidateQueries({ queryKey: ["audit"] });
                  }}
                  onResetNodeCache={() => {
                    try {
                      localStorage.removeItem("lantern_node_names");
                    } catch {
                      // ignore
                    }
                    setCachedNames({});
                    queryClient.invalidateQueries({ queryKey: ["nodes"] });
                    toast.success("Cached node names cleared.");
                  }}
                  onRequestLogout={() => setLogoutOpen(true)}
                />
              )}
            </div>
          </Suspense>
        )}
      </main>

      <Dialog open={logoutOpen} onOpenChange={setLogoutOpen}>
        <DialogContent title="Sign out of lantern?" className="max-w-sm">
          <div className="space-y-4 p-4 text-sm text-[var(--fg-muted)]">
            <p>Your current session cookie will be cleared and you will need to enter your password or PIN again.</p>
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
    </div>
  );
}
