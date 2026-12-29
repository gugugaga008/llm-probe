import type {
  AuditOptions,
  AuditRecord,
  Channel,
  DrawPool,
  LibraryInfo,
  LogsResponse,
  ModelTestResult,
  ProtocolProbeResult,
  ProxyConfig,
  RefModel,
  SettingsPayload,
} from '../types';

async function req<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || `HTTP ${res.status}`);
  }
  return data as T;
}

export const api = {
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

  listRecords: () => req<AuditRecord[]>('/api/records'),
  getRecord: (id: string) => req<AuditRecord>(`/api/records/${id}`),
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
};
