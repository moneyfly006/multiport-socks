export type PortState = 'online' | 'offline' | 'error'

export interface PortView {
  port: number
  nodeId: string
  name: string
  country: string
  countryCode: string
  flag: string
  protocol: string
  server: string
  exitIp: string
  exitCountry: string
  latencyMs: number
  probeMs?: number
  state: PortState
  err?: string
}

export interface Subscription {
  id: string
  name: string
  url: string
  ua: string
  lastFetch: number
  lastStatus: string
  userInfo: string
  intervalHours: number
  nodeCount: number
}

export interface Settings {
  basePort: number
  mode: string
  refreshHours: number
  enableProbe: boolean
  probeMinutes: number
  dnsMode: string
  startAtLogin: boolean
  minimizeToTray: boolean
}

export interface AppState {
  running: boolean
  kernelVersion: string
  nodeCount: number
  countryCount: number
  hiddenCount: number
  portCount: number
  probing: boolean
  probeAt: number
  ports: PortView[]
  subscriptions: Subscription[]
  settings: Settings
  lastError: string
}

export const defaultSettings: Settings = {
  basePort: 20000,
  mode: 'node',
  refreshHours: 6,
  enableProbe: true,
  probeMinutes: 10,
  dnsMode: 'fake-ip',
  startAtLogin: false,
  minimizeToTray: true,
}

export function emptyState(): AppState {
  return {
    running: false,
    kernelVersion: 'dev',
    nodeCount: 0,
    countryCount: 0,
    hiddenCount: 0,
    portCount: 0,
    probing: false,
    probeAt: 0,
    ports: [],
    subscriptions: [],
    settings: { ...defaultSettings },
    lastError: '',
  }
}

// —— 自动更新（与 Go 端 internal/version 的 JSON 字段保持一致） ——

export type UpdateState =
  | 'idle'
  | 'checking'
  | 'available'
  | 'latest'
  | 'downloading'
  | 'installing'
  | 'done'
  | 'error'
  | 'cancelled'

export interface UpdateAsset {
  name: string
  url: string
  size: number
  contentType: string
}

export interface UpdateCheckResult {
  current: string
  latest: string
  hasUpdate: boolean
  url: string
  notes: string
  publishedAt: string
  assets: UpdateAsset[]
  checkedAt: number
}

export interface UpdateStatus {
  state: UpdateState
  progress: number
  message: string
  downloaded: number
  total: number
  check?: UpdateCheckResult
  updatedAt: number
}

export function emptyUpdateStatus(): UpdateStatus {
  return {
    state: 'idle',
    progress: 0,
    message: '',
    downloaded: 0,
    total: 0,
    updatedAt: 0,
  }
}

export function formatVersion(v: string): string {
  const value = String(v || '').trim()
  if (!value) return 'v0.0.0'
  return value.startsWith('v') || value.startsWith('V') ? value : `v${value}`
}
