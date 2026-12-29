import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  Activity,
  ArrowUpRight,
  Bell,
  Check,
  Cloud,
  Container,
  Cpu,
  Database,
  Disc3,
  HardDrive,
  LayoutGrid,
  LogOut,
  Menu,
  Moon,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Server,
  Settings,
  Shield,
  Sun,
  X,
} from "lucide-react";
import { formatBytes, type AlertItem, type NavTab, type NodeSummary, type TelegramLogEntry } from "../../types";
import { StatusBadge } from "../shared/StatusBadge";
import { Button } from "../ui/Button";
import { LanternLogo } from "../ui/LanternLogo";
import { Select } from "../ui/Select";
import { Skeleton } from "../ui/Skeleton";

export type RefreshMs = 0 | 5000 | 15000 | 30000;

type NavGroup = "Infrastructure" | "Resources" | "Data & Health" | "System";

interface NavDef {
  id: NavTab;
  label: string;
  group: NavGroup;
  icon: typeof LayoutGrid;
}

const NAV_GROUPS: readonly NavGroup[] = [
  "Infrastructure",
  "Resources",
  "Data & Health",
  "System",
];

export const SIDEBAR_NAV: readonly NavDef[] = [
  { id: "overview", label: "Overview", group: "Infrastructure", icon: LayoutGrid },
  { id: "servers", label: "Servers", group: "Infrastructure", icon: Server },
  { id: "vps", label: "VPS Monitoring", group: "Infrastructure", icon: Cloud },
  { id: "stb", label: "STB Monitoring", group: "Infrastructure", icon: Cpu },
  { id: "network", label: "Network", group: "Resources", icon: Network },
  { id: "storage", label: "Storage", group: "Resources", icon: HardDrive },
  { id: "docker", label: "Docker Containers", group: "Resources", icon: Container },
  { id: "services", label: "Services", group: "Resources", icon: Activity },
  { id: "backups", label: "Backups", group: "Data & Health", icon: Database },
  { id: "smart", label: "SMART Health", group: "Data & Health", icon: Disc3 },
  { id: "alerts", label: "Alerts & Events", group: "System", icon: Bell },
  { id: "audit", label: "Audit Log", group: "System", icon: Shield },
  { id: "settings", label: "Settings", group: "System", icon: Settings },
];

const REFRESH_OPTIONS = [
  { value: "0", label: "Paused" },
  { value: "5000", label: "5s" },
  { value: "15000", label: "15s" },
  { value: "30000", label: "30s" },
];

interface Props {
  activeTab: NavTab;
  onTabChange: (tab: NavTab) => void;
  nodes: NodeSummary[];
  selectedNode: string;
  onSelectNode: (nodeId: string) => void;
  activeAlerts: AlertItem[];
  recentNotifs: TelegramLogEntry[];
  alertsUnackedCount: number;
  onAckAlert: (key: string, acknowledged: boolean) => void;
  storageSummary?: { usedB: number; totalB: number; percent: number };
  lastUpdated: string;
  isLoading?: boolean;
  isFetching: boolean;
  isDemo: boolean;
  refreshMs: RefreshMs;
  onRefreshMsChange: (ms: RefreshMs) => void;
  onRefreshNow: () => void;
  dark: boolean;
  onToggleDark: () => void;
  authEnabled: boolean;
  onRequestLogout: () => void;
  children: ReactNode;
}

function getInitialCollapsed(): boolean {
  try {
    return localStorage.getItem("lantern_sidebar_collapsed") === "1";
  } catch {
    return false;
  }
}

export function AppShell({
  activeTab,
  onTabChange,
  nodes,
  selectedNode,
  onSelectNode,
  activeAlerts,
  recentNotifs,
  alertsUnackedCount,
  onAckAlert,
  storageSummary,
  lastUpdated,
  isLoading = false,
  isFetching,
  isDemo,
  refreshMs,
  onRefreshMsChange,
  onRefreshNow,
  dark,
  onToggleDark,
  authEnabled,
  onRequestLogout,
  children,
}: Props) {
  const [collapsed, setCollapsed] = useState<boolean>(getInitialCollapsed);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [notifOpen, setNotifOpen] = useState(false);
  const notifContainerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    try {
      localStorage.setItem("lantern_sidebar_collapsed", collapsed ? "1" : "0");
    } catch {
      // ignore storage errors
    }
  }, [collapsed]);

  useEffect(() => {
    if (!mobileOpen && !notifOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setMobileOpen(false);
        setNotifOpen(false);
      }
    };
    const onPointerDown = (e: MouseEvent) => {
      if (
        notifOpen &&
        notifContainerRef.current &&
        !notifContainerRef.current.contains(e.target as Node)
      ) {
        setNotifOpen(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("mousedown", onPointerDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("mousedown", onPointerDown);
    };
  }, [mobileOpen, notifOpen]);

  const currentNav = SIDEBAR_NAV.find((n) => n.id === activeTab) ?? SIDEBAR_NAV[0];
  const onlineCount = nodes.filter((n) => n.status === "online").length;
  const totalNodes = Math.max(nodes.length, 1);
  const allOnline = onlineCount === totalNodes;
  const activeNodeObj = nodes.find((n) => n.id === selectedNode) ?? nodes[0];

  const handleSelect = (tab: NavTab) => {
    onTabChange(tab);
    setMobileOpen(false);
    setNotifOpen(false);
  };

  const nodeOptions = nodes.map((n) => {
    const isVPS = (n.role ?? (n.is_local ? "stb" : "vps")) === "vps";
    return {
      value: n.id,
      label: n.name,
      icon: isVPS ? (
        <Cloud aria-hidden="true" className="h-3.5 w-3.5 shrink-0 text-[var(--fg-muted)]" />
      ) : (
        <Cpu aria-hidden="true" className="h-3.5 w-3.5 shrink-0 text-[var(--fg-muted)]" />
      ),
    };
  });

  const renderNavList = (items: readonly NavDef[], isCompact: boolean) => (
    <ul className="space-y-0.5">
      {items.map((item) => {
        const Icon = item.icon;
        const active = item.id === activeTab;
        const showAlertBadge = item.id === "alerts" && alertsUnackedCount > 0;
        return (
          <li key={item.id}>
            <button
              type="button"
              onClick={() => handleSelect(item.id)}
              title={isCompact ? item.label : undefined}
              aria-label={
                isCompact
                  ? showAlertBadge
                    ? `${item.label} (${alertsUnackedCount} active alerts)`
                    : item.label
                  : undefined
              }
              aria-current={active ? "page" : undefined}
              className={`group relative flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-[13px] ${
                isCompact ? "justify-center px-0" : ""
              } ${
                active
                  ? "bg-[var(--accent)] font-medium text-[var(--accent-fg)]"
                  : "font-medium text-[var(--fg-muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--fg)]"
              }`}
            >
              <Icon
                aria-hidden="true"
                className={`h-4 w-4 shrink-0 ${
                  active ? "text-[var(--accent-fg)]" : "text-[var(--fg-muted)] group-hover:text-[var(--fg)]"
                }`}
              />
              {!isCompact && <span className="min-w-0 flex-1 truncate text-left">{item.label}</span>}
              {showAlertBadge &&
                (isCompact ? (
                  <span
                    aria-hidden="true"
                    className={`absolute right-1.5 top-1.5 h-2 w-2 rounded-full ${
                      active ? "bg-[var(--accent-fg)]" : "bg-amber-500"
                    }`}
                  />
                ) : (
                  <span
                    className={`inline-flex h-5 min-w-[20px] items-center justify-center rounded-full px-1.5 font-mono text-[11px] font-semibold tabular-nums ${
                      active
                        ? "bg-white/20 text-[var(--accent-fg)]"
                        : "bg-amber-500/20 text-amber-600 dark:text-amber-400"
                    }`}
                  >
                    {alertsUnackedCount}
                  </span>
                ))}
            </button>
          </li>
        );
      })}
    </ul>
  );

  const sidebarContent = (isCompact: boolean, isMobile = false) => (
    <div className="flex h-full flex-col bg-[var(--surface)]">
      <div
        className={`flex h-[60px] shrink-0 items-center border-b border-[var(--border)] ${
          isCompact ? "justify-center px-2" : "justify-between px-3.5"
        }`}
      >
        <button
          type="button"
          onClick={() => handleSelect("overview")}
          className="flex min-w-0 items-center gap-1.5 text-left"
          aria-label="Go to Overview"
        >
          <LanternLogo className="h-6 w-6 shrink-0 text-[var(--accent)]" />
          {!isCompact && (
            <div className="min-w-0">
              <div className="truncate text-sm font-semibold leading-tight tracking-tight text-[var(--fg)]">
                lantern
              </div>
              <div className="truncate text-[11px] leading-tight text-[var(--fg-muted)]">
                Infrastructure Monitor
              </div>
            </div>
          )}
        </button>

        {isMobile ? (
          <Button
            variant="ghost"
            size="icon"
            onClick={() => setMobileOpen(false)}
            aria-label="Close navigation menu"
          >
            <X aria-hidden="true" className="h-4 w-4" />
          </Button>
        ) : (
          !isCompact && (
            <Button
              variant="ghost"
              size="icon"
              onClick={() => setCollapsed(true)}
              aria-label="Collapse sidebar"
              title="Collapse sidebar"
              className="h-8 w-8"
            >
              <PanelLeftClose aria-hidden="true" className="h-4 w-4" />
            </Button>
          )
        )}
      </div>

      <nav aria-label="Sidebar navigation" className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-2.5 py-3">
        {NAV_GROUPS.map((group, idx) => {
          const items = SIDEBAR_NAV.filter((n) => n.group === group);
          return (
            <div key={group} className={idx > 0 ? "mt-4" : undefined}>
              {!isCompact && (
                <div className="mb-1.5 px-2.5 text-[11px] font-medium text-[var(--fg-muted)]">
                  {group}
                </div>
              )}
              {renderNavList(items, isCompact)}
            </div>
          );
        })}
      </nav>

      <div className="shrink-0 p-2.5">
        {isCompact ? (
          <div className="flex flex-col items-center gap-2">
            <Button
              variant="ghost"
              size="icon"
              onClick={() => setCollapsed(false)}
              aria-label="Expand sidebar"
              title="Expand sidebar"
              className="h-8 w-8"
            >
              <PanelLeftOpen aria-hidden="true" className="h-4 w-4" />
            </Button>
          </div>
        ) : isLoading ? (
          <div className="block w-full px-2.5 py-2" aria-busy="true" aria-label="Loading storage">
            <div className="flex h-4 items-center justify-between gap-2">
              <Skeleton className="h-3 w-16" />
              <Skeleton className="h-3 w-10" />
            </div>
            <Skeleton className="mt-2 h-1.5 w-full rounded-full" />
            <div className="mt-1.5 flex h-4 items-center">
              <Skeleton className="h-3 w-28" />
            </div>
          </div>
        ) : (
          <button
            type="button"
            onClick={() => handleSelect("storage")}
            className="block w-full rounded-lg px-2.5 py-2 text-left hover:bg-[var(--surface-elevated)]/60"
            title="Open Storage"
          >
            <div className="flex h-4 items-center justify-between gap-2 text-xs leading-4">
              <span className="inline-flex items-center gap-1.5 font-medium text-[var(--fg)]">
                <HardDrive aria-hidden="true" className="h-3.5 w-3.5 text-[var(--accent)]" />
                Storage
              </span>
              <span
                className={`font-mono text-[11px] font-semibold tabular-nums ${
                  (storageSummary?.percent ?? 0) >= 85
                    ? "text-red-600 dark:text-red-400"
                    : (storageSummary?.percent ?? 0) >= 70
                    ? "text-amber-600 dark:text-amber-400"
                    : "text-[var(--fg)]"
                }`}
              >
                {storageSummary && storageSummary.totalB > 0
                  ? `${storageSummary.percent.toFixed(1)}%`
                  : "—"}
              </span>
            </div>
            <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
              <div
                className={`h-full rounded-full transition-[width] duration-200 ${
                  (storageSummary?.percent ?? 0) >= 85
                    ? "bg-red-500"
                    : (storageSummary?.percent ?? 0) >= 70
                    ? "bg-amber-500"
                    : "bg-[var(--accent)]"
                }`}
                style={{
                  width: `${
                    storageSummary && storageSummary.totalB > 0
                      ? Math.min(Math.max(storageSummary.percent, 2), 100)
                      : 0
                  }%`,
                }}
              />
            </div>
            <div className="mt-1.5 h-4 truncate font-mono text-[11px] leading-4 text-[var(--fg-muted)] tabular-nums">
              {storageSummary && storageSummary.totalB > 0
                ? `${formatBytes(storageSummary.usedB)} / ${formatBytes(storageSummary.totalB)}`
                : "No storage data yet"}
            </div>
          </button>
        )}
      </div>
    </div>
  );

  return (
    <div className="flex min-h-dvh w-full bg-[var(--bg)] text-[var(--fg)]">
      {/* Desktop persistent sidebar */}
      <aside
        className={`hidden shrink-0 transition-[width] duration-200 ease-out lg:block ${
          collapsed ? "w-[68px]" : "w-[240px]"
        }`}
      >
        <div
          className={`fixed inset-y-0 left-0 z-30 flex flex-col border-r border-[var(--border)] bg-[var(--surface)] transition-[width] duration-200 ease-out ${
            collapsed ? "w-[68px]" : "w-[240px]"
          }`}
        >
          {sidebarContent(collapsed)}
        </div>
      </aside>

      {/* Mobile slide-over drawer */}
      {mobileOpen && (
        <div className="fixed inset-0 z-40 flex lg:hidden" role="dialog" aria-modal="true" aria-label="Navigation menu">
          <div
            className="fixed inset-0 bg-black/70 backdrop-blur-[2px]"
            onClick={() => setMobileOpen(false)}
          />
          <div className="relative z-10 h-dvh w-[260px] max-w-[85vw] border-r border-[var(--border)] shadow-2xl">
            {sidebarContent(false, true)}
          </div>
        </div>
      )}

      {/* Right column: sticky top header + full-width page content */}
      <div className="flex w-full min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-[60px] shrink-0 items-center justify-between gap-2.5 border-b border-[var(--border)] bg-[var(--surface)]/95 px-4 backdrop-blur-xs lg:px-6">
          <div className="flex min-w-0 items-center gap-2.5">
            <Button
              variant="ghost"
              size="icon"
              onClick={() => setMobileOpen(true)}
              aria-label="Open navigation menu"
              className="lg:hidden"
            >
              <Menu aria-hidden="true" className="h-4 w-4" />
            </Button>

            <nav aria-label="Breadcrumb" className="hidden min-w-0 items-center gap-1.5 text-[13px] sm:flex">
              <span className="hidden text-[var(--fg-muted)] sm:inline">{currentNav.group}</span>
              <span className="hidden text-[var(--fg-muted)]/60 sm:inline" aria-hidden="true">
                /
              </span>
              <h1 className="truncate font-semibold tracking-tight text-[var(--fg)]">
                {currentNav.label}
              </h1>
            </nav>
          </div>

          <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
            {/* Centralized Global Node Switcher */}
            {isLoading ? (
              <Skeleton className="h-8 w-[140px] rounded-md sm:w-[180px]" />
            ) : (
              nodeOptions.length > 0 && (
                <Select
                  ariaLabel="Active monitored node"
                  variant="bordered"
                  value={activeNodeObj?.id ?? selectedNode}
                  options={nodeOptions}
                  onValueChange={onSelectNode}
                  className="h-8 min-h-[32px] max-w-[165px] font-mono sm:max-w-[210px]"
                />
              )
            )}

            {isLoading ? (
              <Skeleton className="hidden h-5 w-20 rounded-md xl:block" />
            ) : (
              <button
                type="button"
                onClick={() => onTabChange("servers")}
                className="hidden items-center gap-1.5 rounded-md px-2 py-1 font-mono text-[11px] font-medium text-[var(--fg-muted)] tabular-nums hover:bg-[var(--surface-elevated)] hover:text-[var(--fg)] xl:inline-flex"
                title="Open Server Inventory"
              >
                <span
                  className={`h-1.5 w-1.5 shrink-0 rounded-full ${allOnline ? "bg-emerald-500" : "bg-amber-500"}`}
                  aria-hidden="true"
                />
                <span>{onlineCount}/{totalNodes} online</span>
              </button>
            )}

            {isLoading ? (
              <Skeleton className="hidden h-3.5 w-28 2xl:block" />
            ) : (
              <span className="hidden font-mono text-[11px] text-[var(--fg-muted)] tabular-nums 2xl:inline">
                Updated {lastUpdated}
              </span>
            )}

            <Select
              ariaLabel="Auto-refresh interval"
              variant="bordered"
              value={String(refreshMs)}
              options={REFRESH_OPTIONS}
              onValueChange={(v) => onRefreshMsChange(Number(v) as RefreshMs)}
              className="hidden min-h-[32px] font-mono text-[11px] md:inline-flex"
            />

            <Button
              variant="secondary"
              size="icon"
              onClick={onRefreshNow}
              aria-label={`Refresh data (last updated ${lastUpdated})`}
              title={`Last updated: ${lastUpdated}`}
              className="h-8 w-8"
            >
              <RefreshCw
                aria-hidden="true"
                className={`h-3.5 w-3.5 ${isFetching ? "animate-spin text-[var(--accent)]" : ""}`}
              />
            </Button>

            {/* Interactive Notifications Popover */}
            <div ref={notifContainerRef} className="relative">
              <Button
                variant="secondary"
                size="icon"
                onClick={() => setNotifOpen((o) => !o)}
                aria-expanded={notifOpen}
                aria-haspopup="dialog"
                aria-label={
                  alertsUnackedCount > 0
                    ? `Notifications (${alertsUnackedCount} unacknowledged alerts)`
                    : "Notifications"
                }
                title="Notifications"
                className="relative h-8 w-8"
              >
                <Bell aria-hidden="true" className="h-3.5 w-3.5" />
                {alertsUnackedCount > 0 && (
                  <span className="absolute -right-1 -top-1 inline-flex h-4 min-w-[16px] items-center justify-center rounded-full bg-amber-500 px-1 font-mono text-[10px] font-bold leading-none text-zinc-950 ring-2 ring-[var(--surface)] tabular-nums">
                    {alertsUnackedCount > 9 ? "9+" : alertsUnackedCount}
                  </span>
                )}
              </Button>

              {notifOpen && (
                <div
                  role="dialog"
                  aria-label="Notifications panel"
                  className="fixed right-3 top-[66px] z-50 w-[min(380px,calc(100vw-1.5rem))] overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)] shadow-2xl sm:absolute sm:right-0 sm:top-full sm:mt-2"
                >
                  <div className="flex items-center justify-between border-b border-[var(--border)] px-3.5 py-2.5">
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-semibold text-[var(--fg)]">Notifications</span>
                      {alertsUnackedCount > 0 ? (
                        <StatusBadge label={`${alertsUnackedCount} active`} tone="warning" />
                      ) : (
                        <StatusBadge label="All clear" tone="healthy" dot={false} />
                      )}
                    </div>
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={() => setNotifOpen(false)}
                      aria-label="Close notifications"
                      className="h-7 w-7"
                    >
                      <X aria-hidden="true" className="h-3.5 w-3.5" />
                    </Button>
                  </div>

                  <div className="max-h-[420px] divide-y divide-[var(--border)] overflow-y-auto">
                    {/* Active Alerts Section */}
                    <div className="p-3">
                      <div className="mb-2 text-[11px] font-medium text-[var(--fg-muted)]">
                        Active Alerts ({activeAlerts.length})
                      </div>
                      {activeAlerts.length === 0 ? (
                        <div className="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/50 px-3 py-2.5 text-xs text-[var(--fg-muted)]">
                          No active threshold warnings across your nodes.
                        </div>
                      ) : (
                        <div className="space-y-2">
                          {activeAlerts.slice(0, 5).map((a) => (
                            <div
                              key={a.key}
                              className={`rounded-lg border p-2.5 text-xs ${
                                a.acknowledged
                                  ? "border-[var(--border)] bg-[var(--surface-elevated)]/40 opacity-80"
                                  : a.severity === "critical"
                                  ? "border-red-500/35 bg-red-500/8"
                                  : "border-amber-500/35 bg-amber-500/8"
                              }`}
                            >
                              <div className="flex items-start justify-between gap-2">
                                <div className="min-w-0">
                                  <div className="flex flex-wrap items-center gap-1.5">
                                    <StatusBadge
                                      label={a.acknowledged ? "Acked" : a.severity}
                                      tone={
                                        a.acknowledged
                                          ? "offline"
                                          : a.severity === "critical"
                                          ? "critical"
                                          : "warning"
                                      }
                                    />
                                    <span className="truncate font-semibold text-[var(--fg)]">
                                      {a.title}
                                    </span>
                                  </div>
                                  <div className="mt-1 font-mono text-[11px] text-[var(--fg-muted)]">
                                    {a.source} · {new Date(a.triggered_at).toLocaleTimeString("en-GB")}
                                  </div>
                                  <p className="mt-1 text-[11px] text-[var(--fg-muted)]">
                                    {a.message}
                                  </p>
                                </div>
                                <Button
                                  variant="secondary"
                                  size="sm"
                                  onClick={() => onAckAlert(a.key, !a.acknowledged)}
                                  className="h-7 shrink-0 px-2 text-[11px]"
                                  title={a.acknowledged ? "Unacknowledge" : "Acknowledge alert"}
                                >
                                  <Check aria-hidden="true" className="h-3 w-3" />
                                  {a.acknowledged ? "Undo" : "Ack"}
                                </Button>
                              </div>
                            </div>
                          ))}
                        </div>
                      )}
                    </div>

                    {/* Recent Notification Log */}
                    <div className="p-3">
                      <div className="mb-2 text-[11px] font-medium text-[var(--fg-muted)]">
                        Recent Delivery Log
                      </div>
                      {recentNotifs.length === 0 ? (
                        <p className="text-xs text-[var(--fg-muted)]">
                          No recent notification log entries yet.
                        </p>
                      ) : (
                        <div className="space-y-1.5">
                          {recentNotifs.slice(0, 5).map((n, idx) => (
                            <div
                              key={`${n.time}-${idx}`}
                              className="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 px-2.5 py-2 text-xs"
                            >
                              <div className="flex items-center justify-between gap-2">
                                <StatusBadge
                                  label={n.type === "recovery" ? "Resolved" : n.type}
                                  tone={n.status === "ok" ? "healthy" : n.status === "warn" ? "warning" : "critical"}
                                  dot={false}
                                />
                                <span className="font-mono text-[10px] text-[var(--fg-muted)] tabular-nums">
                                  {n.time}
                                </span>
                              </div>
                              <p className="mt-1 line-clamp-2 text-[11px] text-[var(--fg)]">
                                {n.message}
                              </p>
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="flex items-center justify-between border-t border-[var(--border)] bg-[var(--surface-elevated)]/40 px-3 py-2">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => handleSelect("settings")}
                      className="text-xs"
                    >
                      Alert Rules
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => handleSelect("alerts")}
                      className="text-xs"
                    >
                      View all Alerts
                      <ArrowUpRight aria-hidden="true" className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              )}
            </div>

            <Button
              variant="secondary"
              size="icon"
              onClick={onToggleDark}
              aria-label={dark ? "Switch to light mode" : "Switch to dark mode"}
              title={dark ? "Switch to light mode" : "Switch to dark mode"}
              className="h-8 w-8"
            >
              {dark ? (
                <Sun aria-hidden="true" className="h-3.5 w-3.5" />
              ) : (
                <Moon aria-hidden="true" className="h-3.5 w-3.5" />
              )}
            </Button>

            {authEnabled && (
              <Button
                variant="danger"
                size="icon"
                onClick={onRequestLogout}
                aria-label="Sign out"
                title="Sign out"
                className="h-8 w-8"
              >
                <LogOut aria-hidden="true" className="h-3.5 w-3.5" />
              </Button>
            )}
          </div>
        </header>

        <main className="w-full max-w-none flex-1 px-4 py-5 lg:px-6">{children}</main>
      </div>
    </div>
  );
}
