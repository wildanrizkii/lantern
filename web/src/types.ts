export type NavTab =
  | "overview"
  | "servers"
  | "vps"
  | "stb"
  | "network"
  | "storage"
  | "docker"
  | "services"
  | "alerts"
  | "settings"
  | "backups"
  | "smart"
  | "audit";

export type HistoryRange = "1h" | "6h" | "24h" | "7d";

export interface AuthStatus {
  auth_enabled: boolean;
  authenticated: boolean;
}

export interface AuthSettings {
  auth_enabled: boolean;
  has_password: boolean;
}

export interface AuditEntry {
  time: string;
  action: string;
  status: "ok" | "fail" | "warn";
  ip: string;
  details: string;
}

export interface DiskInfo {
  label: string;
  mount_point: string;
  device: string;
  fs_type?: string;
  total_b: number;
  used_b: number;
  free_b: number;
  percent: number;
}

export interface ContainerInfo {
  name: string;
  image: string;
  status: string;
  state: string;
  cpu_perc?: string;
  mem_usage?: string;
}

export interface ProcessInfo {
  pid: number;
  user: string;
  cpu_percent: number;
  mem_percent: number;
  mem_rss_b: number;
  command: string;
}

export interface ServiceStatus {
  name: string;
  state: string;
}

export interface NetworkIP {
  iface: string;
  ip: string;
  kind: "lan" | "tailscale";
}

export interface NetworkInfo {
  ips: NetworkIP[];
  internet_ok: boolean;
  ping_ms: number;
}

export interface VPSCheck {
  reachable: boolean;
  latency_ms: number;
  host: string;
  checked_at: string;
  error?: string;
}

export interface USBWatchdog {
  checked_at: string;
  reset_count: number;
  error_count: number;
  last_events: string[];
}

export interface SystemOverview {
  demo_mode: boolean;
  timestamp: string;
  hostname: string;
  os: string;
  kernel: string;
  arch: string;
  agent_version?: string;
  uptime_sec: number;
  cpu_percent: number;
  cpu_cores: number;
  cpu_freq_mhz: number;
  cpu_per_core?: number[];
  cpu_model?: string;
  load_avg: [number, number, number];
  soc_temp_c: number;
  mem_total_b: number;
  mem_used_b: number;
  mem_avail_b?: number;
  mem_cached_b?: number;
  swap_total_b: number;
  swap_used_b: number;
  disks: DiskInfo[];
  net_rx_bps: number;
  net_tx_bps: number;
  active_sockets?: number;
  disk_read_bps: number;
  disk_write_bps: number;
  containers: ContainerInfo[];
  services: ServiceStatus[];
  top_processes?: ProcessInfo[];
  network_info: NetworkInfo;
  lazy_init_running: boolean;
  hdd_mounted: boolean;
  hdd_mount_mode: string;
  usb_driver: string;
  usb_watchdog: USBWatchdog;
}

export interface HistoryPoint {
  time: string;
  ts: number;
  cpu_percent: number;
  mem_percent: number;
  soc_temp_c: number;
  hdd_temp_c: number;
  net_rx_kbps: number;
  net_tx_kbps: number;
  disk_read_kbps: number;
  disk_write_kbps: number;
}

export interface SmartHistoryPoint {
  date: string;
  temp_c: number;
  load_cycle_count: number;
  start_stop_count: number;
  reallocated: number;
  pending: number;
}

export interface SmartAttribute {
  id: number;
  name: string;
  value: number;
  worst: number;
  threshold: number;
  raw_value: number;
  raw_string: string;
  severity: "ok" | "watch" | "warn";
  note?: string;
}

export interface SelfTestEntry {
  num: number;
  description: string;
  status: string;
  remaining: number;
  lifetime_hrs: number;
}

export interface SmartActiveTest {
  running: boolean;
  status: string;
  remaining: number;
}

export interface SmartReport {
  demo_mode: boolean;
  checked_at: string;
  device: string;
  model: string;
  serial: string;
  capacity_b: number;
  rpm: number;
  passed: boolean;
  temp_c: number;
  power_on_hrs: number;
  power_cycles: number;
  error_count: number;
  attributes: SmartAttribute[];
  self_tests: SelfTestEntry[];
  history: SmartHistoryPoint[];
  active_test?: SmartActiveTest;
  error?: string;
}

export interface BackupFile {
  name: string;
  tier: "daily" | "weekly";
  size_b: number;
  mod_time: string;
}

export interface BackupTrendPoint {
  time: string;
  name: string;
  size_mb: number;
  tier: string;
}

export interface BackupReport {
  demo_mode: boolean;
  checked_at: string;
  db_name: string;
  hdd_mounted: boolean;
  timer_active: boolean;
  schedule_label: string;
  on_calendar: string;
  next_run: string;
  last_run: string;
  daily_keep_days: number;
  weekly_keep_days: number;
  total_size_b: number;
  daily_count: number;
  weekly_count: number;
  last_backup_age_hours: number;
  backup_stale: boolean;
  files: BackupFile[];
  trend: BackupTrendPoint[];
  logs: string[];
  vps_check: VPSCheck;
}

export interface TelegramLogEntry {
  time: string;
  type: string;
  status: string;
  message: string;
}

export interface TelegramConfigStatus {
  configured: boolean;
  token_masked: string;
  chat_id_masked: string;
  source: "ui" | "env" | "none";
}

export interface ServicesConfig {
  units: string[];
}

export interface PaginatedResult<T> {
  items: T[];
  total: number;
  page: number;
  limit: number;
  total_pages: number;
}

export type NodeRole = "stb" | "vps";

export interface NodeSummary {
  id: string;
  name: string;
  role?: NodeRole;
  is_local: boolean;
  status: "online" | "stale" | "offline";
  last_seen: string;
  os?: string;
  arch?: string;
  agent_version?: string;
  uptime_sec?: number;
  cpu_percent?: number;
  mem_percent?: number;
  disk_percent?: number;
  temp_c?: number;
}

export interface FleetNode {
  summary: NodeSummary;
  overview?: SystemOverview;
}

export interface FleetResponse {
  nodes: FleetNode[];
}

export interface AlertItem {
  id: string;
  key: string;
  node_id?: string;
  severity: "warning" | "critical" | "info";
  source: string;
  title: string;
  message: string;
  metric_value?: string;
  threshold?: string;
  triggered_at: string;
  acknowledged: boolean;
}

export interface AlertRuleStatus {
  key: string;
  name: string;
  condition: string;
  enabled: boolean;
  firing: boolean;
}

export interface AlertsReport {
  active_count: number;
  unacked_count: number;
  critical_count: number;
  active: AlertItem[];
  rules: AlertRuleStatus[];
  acknowledged_keys: string[];
}

export interface ProbeResult {
  target: string;
  kind: "systemd" | "tcp" | "ping";
  ok: boolean;
  state: string;
  latency_ms: number;
  checked_at: string;
  error?: string;
}

export interface NotificationSettings {
  backup_success: boolean;
  backup_failure: boolean;
  soc_temp_alert: boolean;
  soc_temp_threshold: number;
  hdd_temp_alert: boolean;
  hdd_temp_threshold: number;
  emmc_disk_alert: boolean;
  emmc_threshold: number;
  hdd_unmounted_alert: boolean;
  usb_reset_alert: boolean;
  smart_error_alert: boolean;
  vps_unreachable_alert: boolean;
  node_offline_alert: boolean;
  remote_cpu_alert: boolean;
  remote_cpu_threshold: number;
  remote_mem_alert: boolean;
  remote_mem_threshold: number;
  remote_disk_alert: boolean;
  remote_disk_threshold: number;
  recovery_alerts: boolean;
  daily_digest_enabled: boolean;
  daily_digest_hour: number;
}

export interface QuickLink {
  label: string;
  url: string;
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const idx = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const val = bytes / Math.pow(1024, idx);
  return `${val >= 100 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

export function formatRate(bytesPerSec: number): string {
  if (!bytesPerSec || bytesPerSec <= 0) return "0 B/s";
  return `${formatBytes(bytesPerSec)}/s`;
}

export function formatUptime(sec: number): string {
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}
