import type {
  AuditOptions,
  AuditRecord,
  RecordSummary,
  Channel,
  DrawPool,
  LibraryInfo,
  LogsResponse,
  ModelTestResult,
  ProtocolProbeResult,
  ProxyConfig,
  RefModel,
  SettingsPayload,
  AdvancedRun,
  AdvancedTestItem,
  AdvancedTestKey,
  ContextLenOption,
  Effort,
  Schedule,
  ScheduleInput,
  ScheduleRule,
  AlertConfig,
  ScheduleRun,
} from '../types';

export interface AuthStatus {
  enabled: boolean;
  authenticated: boolean;
  username?: string;
  totpEnabled?: boolean;
  remainingRecoveryCodes?: number;
}

interface RecoveryResult {
  recoveryCodes: string[];
  remainingRecoveryCodes: number;
}

export function getBasePath() {
  return (window as Window & { __MODELLENS_BASE__?: string }).__MODELLENS_BASE__ || '';
}

export function apiUrl(path: string) {
  return getBasePath() + path;
}

function requireLogin() {
  window.dispatchEvent(new Event('modellens:unauthorized'));
}

async function request(url: string, init?: RequestInit) {
  const res = await fetch(apiUrl(url), {
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  });
  if (res.status === 401 && url !== '/api/auth/login' && url !== '/api/auth/totp/verify') requireLogin();
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error((data as { error?: string }).error || `HTTP ${res.status}`);
  }
  return res;
}

async function req<T>(url: string, init?: RequestInit): Promise<T> {
  return (await request(url, init)).json();
}

export function eventStream(path: string) {
  const source = new EventSource(apiUrl(path));
  source.addEventListener('error', (event) => {
    if (event instanceof MessageEvent) return;
    void api.authStatus().then((status) => {
      if (status.enabled && !status.authenticated) {
        source.close();
        requireLogin();
      }
    }).catch(() => {});
  });
  return source;
}

export const api = {
  authStatus: () => req<AuthStatus>('/api/auth/status'),
  login: (username: string, password: string, rememberDevice: boolean) =>
    req<{ requiresTotp?: boolean; challengeToken?: string }>('/api/auth/login', {
      method: 'POST', body: JSON.stringify({ username, password, rememberDevice }),
    }),
  verifyTotp: (challengeToken: string, code: string, isRecovery: boolean) =>
    req<{ usedRecoveryCode: boolean; remainingRecoveryCodes: number }>('/api/auth/totp/verify', {
      method: 'POST', body: JSON.stringify({ challengeToken, code, isRecovery }),
    }),
  setupTotp: () => req<{ secret: string; otpauthUrl: string }>('/api/auth/totp/setup', { method: 'POST' }),
  enableTotp: (code: string) => req<RecoveryResult>('/api/auth/totp/enable', { method: 'POST', body: JSON.stringify({ code }) }),
  disableTotp: (password: string, code: string) =>
    req<{ ok: boolean }>('/api/auth/totp/disable', { method: 'POST', body: JSON.stringify({ password, code }) }),
  regenerateCodes: (password: string, code: string) =>
    req<RecoveryResult>('/api/auth/totp/recovery-codes', { method: 'POST', body: JSON.stringify({ password, code }) }),
  logout: () => req<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),
  downloadLogs: () => request('/api/logs/download'),
  health: () => req<{ ok: boolean; library: LibraryInfo }>('/api/health'),

  listChannels: () => req<Channel[]>('/api/channels'),
  createChannel: (ch: Partial<Channel>) =>
    req<Channel>('/api/channels', { method: 'POST', body: JSON.stringify(ch) }),
  updateChannel: (id: string, ch: Partial<Channel>) =>
    req<Channel>(`/api/channels/${id}`, { method: 'PUT', body: JSON.stringify(ch) }),
  deleteChannel: (id: string) =>
    req<{ ok: boolean }>(`/api/channels/${id}`, { method: 'DELETE' }),

  detectProtocol: (payload: {
    baseUrl: string;
    apiKey: string;
    proto: string;
    authMode: string;
    trialModel: string;
    modelsPath?: string;
    chatPath?: string;
    customHeaders?: Record<string, string>;
  }) => req<ProtocolProbeResult[]>('/api/channels/detect-protocol', { method: 'POST', body: JSON.stringify(payload) }),

  fetchModels: (payload: {
    baseUrl: string;
    apiKey: string;
    proto: string;
    authMode: string;
    modelsPath?: string;
    customHeaders?: Record<string, string>;
  }) => req<{ models: string[] }>('/api/channels/fetch-models', { method: 'POST', body: JSON.stringify(payload) }),

  testModels: (payload: {
    baseUrl: string;
    apiKey: string;
    proto: string;
    authMode: string;
    models: string[];
    modelsPath?: string;
    chatPath?: string;
    customHeaders?: Record<string, string>;
  }) => req<ModelTestResult[]>('/api/channels/test-models', { method: 'POST', body: JSON.stringify(payload) }),

  startAudit: ({ checkHealth = true, checkTools = false, ...opts }: AuditOptions) =>
    req<{ runId: string }>('/api/audits', {
      method: 'POST',
      body: JSON.stringify({ ...opts, checkHealth, checkTools }),
    }),
  cancelAudit: (runId: string) =>
    req<{ ok: boolean }>(`/api/audits/${runId}/cancel`, { method: 'POST' }),

  listRecords: () => req<RecordSummary[]>('/api/records'),
  getRecord: (id: string) => req<AuditRecord>(`/api/records/${encodeURIComponent(id)}`),
  batchDeleteRecords: (ids: string[]) => req<{ ok: boolean; deleted: number }>('/api/records/batch-delete', {
    method: 'POST', body: JSON.stringify({ ids }),
  }),
  retryPelican: (recordId: string, kind: '2d' | '3d', effort?: string, reroll?: boolean, promptMode?: string) =>
    req<AuditRecord>(`/api/records/${recordId}/retry-pelican`, {
      method: 'POST',
      body: JSON.stringify({ kind, effort, reroll, promptMode }),
    }),
  deleteRecord: (id: string) =>
    req<{ ok: boolean }>(`/api/records/${id}`, { method: 'DELETE' }),
  clearRecords: () => req<{ ok: boolean }>('/api/records', { method: 'DELETE' }),

  getSettings: () => req<SettingsPayload>('/api/settings'),
  putSettings: (kv: Record<string, string>) =>
    req<SettingsPayload>('/api/settings', { method: 'PUT', body: JSON.stringify(kv) }),
  detectProxy: () =>
    req<ProxyConfig>('/api/settings/detect-proxy', { method: 'POST' }),
  backupDB: (rootDir: string) =>
    req<{ path: string; isolatedDir: string }>('/api/settings/backup', {
      method: 'POST',
      body: JSON.stringify({ rootDir }),
    }),
  listRefModels: () => req<RefModel[]>('/api/fingerprint/models'),
  syncFingerprint: () =>
    req<{ ok: boolean; library: LibraryInfo }>('/api/fingerprint/sync', { method: 'POST' }),
  getDrawPool: () => req<DrawPool>('/api/draw/pool'),
  getLogs: (params?: { level?: string; category?: string; q?: string; limit?: number }) => {
    const usp = new URLSearchParams();
    if (params?.level && params.level !== 'ALL') usp.set('level', params.level);
    if (params?.category && params.category !== 'all') usp.set('category', params.category);
    if (params?.q) usp.set('q', params.q);
    if (params?.limit) usp.set('limit', String(params.limit));
    const qs = usp.toString();
    return req<LogsResponse>(`/api/logs${qs ? `?${qs}` : ''}`);
  },
  clearLogs: (truncateFile = false) =>
    req<{ ok: boolean }>(`/api/logs${truncateFile ? '?file=1' : ''}`, { method: 'DELETE' }),

  startAdvancedTest: (payload: { channelId: string; model: string; effort: Effort; tests: AdvancedTestKey[]; contextLen: ContextLenOption }) =>
    req<{ runId: string }>('/api/advanced-tests', { method: 'POST', body: JSON.stringify(payload) }),
  cancelAdvancedTest: (id: string) => req<{ ok: boolean }>(`/api/advanced-tests/${id}/cancel`, { method: 'POST' }),
  listAdvancedRuns: () => req<AdvancedRun[]>('/api/advanced-tests'),
  getAdvancedRun: (id: string) => req<AdvancedRun>(`/api/advanced-tests/${id}`),
  deleteAdvancedRun: (id: string) => req<{ ok: boolean }>(`/api/advanced-tests/${id}`, { method: 'DELETE' }),
  subscribeAdvancedEvents: (id: string, handlers: {
    adv_stage?: (payload: { stage: string; message: string }) => void;
    adv_item_start?: (payload: { key: string; name: string }) => void;
    adv_item_done?: (payload: AdvancedTestItem) => void;
    adv_completed?: (payload: AdvancedRun) => void;
    error?: (payload: { error: string }) => void;
    cancelled?: (payload: { message: string }) => void;
  }) => {
    const source = eventStream(`/api/advanced-tests/${id}/events`);
    (['adv_stage', 'adv_item_start', 'adv_item_done', 'adv_completed', 'error', 'cancelled'] as const).forEach((event) => {
      source.addEventListener(event, (message) => {
        try { handlers[event]?.(JSON.parse((message as MessageEvent).data)); } catch { /* ignore malformed event */ }
      });
    });
    return source;
  },
  listSchedules: () => req<Schedule[]>('/api/schedules'),
  previewSchedule: (body: ScheduleRule) => req<{ valid: boolean; nextRuns: string[]; error?: string }>('/api/schedules/preview', { method: 'POST', body: JSON.stringify(body) }),
  testAlert: (config: AlertConfig, scheduleName: string) => req<{ ok: boolean; message: string }>('/api/schedules/test-alert', { method: 'POST', body: JSON.stringify({ ...config, scheduleName }) }),
  createSchedule: (body: ScheduleInput) =>
    req<Schedule>('/api/schedules', { method: 'POST', body: JSON.stringify(body) }),
  updateSchedule: (id: string, body: ScheduleInput) =>
    req<Schedule>(`/api/schedules/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteSchedule: (id: string) => req<{ ok: boolean }>(`/api/schedules/${id}`, { method: 'DELETE' }),
  toggleSchedule: (id: string) => req<Schedule>(`/api/schedules/${id}/toggle`, { method: 'POST' }),
  runScheduleNow: (id: string) => req<{ ok: boolean; message: string }>(`/api/schedules/${id}/run-now`, { method: 'POST' }),
  listScheduleRuns: (id: string) => req<ScheduleRun[]>(`/api/schedules/${id}/runs`),
};
