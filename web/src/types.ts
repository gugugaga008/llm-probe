export type Proto = 'openai' | 'responses' | 'anthropic';
export type Effort = 'default' | 'off' | 'low' | 'medium' | 'high' | 'xhigh';
export type PelicanMode = '2d' | '3d' | 'both' | 'off';
export type DrawPromptMode = 'random' | 'pelican';
export type ViewName = 'home' | 'compare' | 'history' | 'channels' | 'settings' | 'report' | 'advanced' | 'schedules' | 'principles';
export type AdvancedTestKey = 'tokenizer' | 'multi_needle' | 'ifbench' | 'multi_if' | 'knowledge_cutoff' | 'native_audio';
export const CONTEXT_LENGTHS = ['4k', '16k', '32k', '64k', '128k', '256k', '512k', '1m'] as const;
export type ContextLenOption = typeof CONTEXT_LENGTHS[number];

export interface AdvancedSubCheck {
  label: string;
  passed: boolean;
  detail?: string;
  question?: string;
  expected?: string;
  actual?: string;
}

export interface AdvancedTestItem {
  key: AdvancedTestKey;
  name: string;
  status: 'ok' | 'warn' | 'bad' | 'skipped';
  scorePct: number;
  secondaryMetric?: string;
  summary: string;
  detail: string;
  raw: string;
  subChecks?: AdvancedSubCheck[];
  audioDataURI?: string;
  latencyMs: number;
  inputTokens: number;
  outputTokens: number;
}

export interface AdvancedRun {
  id: string;
  channelId: string;
  channelName: string;
  brand: string;
  proto: Proto;
  model: string;
  effort: Effort;
  contextLen: string;
  selectedTests: string[];
  items: AdvancedTestItem[];
  totalInputTokens: number;
  totalOutputTokens: number;
  createdAt: string;
}

export interface ScheduleTarget {
  channelId: string;
  channelName: string;
  model: string;
  expectedModel: string;
}

export interface AlertConfig {
  enabled: boolean;
  onDrift: boolean;
  onError: boolean;
  onBadHealth: boolean;
  consecutiveFailures: number;
  channel: 'webhook' | 'feishu' | 'telegram' | 'bark';
  url: string;
  secret: string;
  botToken: string;
  chatId: string;
}

export interface ScheduleRule {
  scheduleMode: 'interval' | 'daily' | 'cron';
  intervalMinutes: number;
  dailyTimes: string[];
  cronExpr: string;
}

export interface ScheduleInput extends ScheduleRule {
  name: string;
  targets: ScheduleTarget[];
  effort: Effort;
  maxRuns: number;
  fpRounds: number;
  fpForceLow: boolean;
  tokenizer: boolean;
  checkHealth: boolean;
  checkTools: boolean;
  advancedTests: AdvancedTestKey[];
  contextLength: ContextLenOption;
  alertConfig: AlertConfig;
  enabled: boolean;
}

export interface Schedule extends ScheduleInput {
  id: string;
  channelId: string;
  channelName: string;
  brand: string;
  model: string;
  completedRuns: number;
  nextRunAt: string;
  lastRunAt: string;
  lastStatus: string;
  lastSummary: string;
  createdAt: string;
  updatedAt: string;
}

export interface ScheduleRun {
  targetChannelName: string;
  targetModel: string;
  expectedModel: string;
  advancedSummary: string;
  drift: boolean;
  baseline: string;
  alertSent: boolean;
  alertError: string;
  id: string;
  scheduleId: string;
  recordId: string;
  status: 'ok' | 'warn' | 'bad' | 'error';
  ttftText: number;
  tps: number;
  fpStatus: string;
  fpMatchModel: string;
  fpConfidence: number;
  healthOk: number;
  healthWarn: number;
  healthBad: number;
  error?: string;
  createdAt: string;
}
export type ThemeMode = 'light' | 'dark' | 'warm';
export type TextureMode = 'clean' | 'dots' | 'paper';
export type DensityMode = 'compact' | 'comfortable' | 'spacious';
export type ScaleMode = '90' | '100' | '110';

export interface Channel {
  id: string;
  name: string;
  brand: string;
  customIcon: string;
  proto: Proto;
  baseUrl: string;
  apiKey: string;
  keyAlias: string;
  models: string[];
  authMode: 'x-api-key' | 'bearer';
  timeoutSec: number;
  customHeaders: Record<string, string>;
  modelsPath: string;
  chatPath: string;
  createdAt: string;
  updatedAt: string;
}

export interface FingerprintSample {
  index: number;
  prompt: string;
  reply: string;
  count: number;
  expected: number;
  lang: string;
}

export interface FingerprintCandidate {
  name: string;
  family: string;
  pct: number;
}

export type AuditStage = 'started' | 'speed' | 'checks' | 'drawing';

export interface HealthCheckDetail {
  label: string;
  value: string;
  expected?: string;
  status?: HealthCheckItem['status'];
}

export interface HealthCheckItem {
  key: 'protocol' | 'params' | 'hierarchy' | 'cache' | 'tools' | string;
  name: string;
  status: 'ok' | 'warn' | 'bad' | 'skipped';
  summary: string;
  detail: string;
  details?: HealthCheckDetail[];
  raw: string;
  latencyMs?: number;
}

export interface PelicanProgress {
  kind: '2d' | '3d';
  httpStatus: number;
  textChars: number;
  thinkChars: number;
  elapsedSec: number;
  idleSec: number;
  preview: string;
}

export type DrawingProgress = Partial<Record<PelicanProgress['kind'], PelicanProgress>>;

export interface AuditRecord {
  id: string;
  scheduleId?: string;
  channelId: string;
  channelName: string;
  brand: string;
  customIcon: string;
  proto: Proto;
  baseUrl: string;
  declaredModel: string;
  expectedModel?: string;
  returnedModel: string;
  effortUsed: Effort;
  ttftText: number;
  ttftThink: number | null;
  thinkDur: number;
  outDur: number;
  totalSec: number;
  tps: number;
  streamSmooth: boolean;
  cadence: number[];
  fpStatus: 'ok' | 'bad' | 'warn' | 'skipped';
  fpConfidence: number;
  fpDeclaredPct: number;
  fpMatchModel: string;
  fpMatchFamily: string;
  fpSprite: string;
  fpSeed: string;
  tokenizerOk: boolean;
  fpVerdict: string;
  samples: FingerprintSample[];
  candidates: FingerprintCandidate[];
  healthChecks?: HealthCheckItem[];
  totalInputTokens?: number;
  totalOutputTokens?: number;
  totalCachedTokens?: number;
  cacheHitPct?: number;
  cacheSpeedupPct?: number;
  pelicanMode?: PelicanMode;
  drawPromptMode?: DrawPromptMode | '' | null;
  drawPromptTitle?: string;
  pelican2dSvg: string;
  pelican2dTime: number;
  pelican2dNodes: number;
  pelican2dError?: string;
  pelican3dHtml: string;
  pelican3dTime: number;
  pelican3dError?: string;
  advancedTests?: AdvancedTestItem[];
  contextLength?: string;
  createdAt: string;
}

export interface RecordSummary extends Pick<AuditRecord,
  'id' | 'createdAt' | 'scheduleId' | 'channelId' | 'channelName' | 'brand' | 'proto' | 'declaredModel' |
  'expectedModel' | 'returnedModel' | 'effortUsed' | 'ttftText' | 'ttftThink' | 'thinkDur' | 'outDur' |
  'totalSec' | 'tps' | 'streamSmooth' | 'cadence' | 'fpStatus' | 'fpConfidence' | 'fpDeclaredPct' |
  'fpMatchModel' | 'fpMatchFamily' | 'fpSeed' | 'fpVerdict' | 'totalInputTokens' | 'totalOutputTokens' |
  'totalCachedTokens' | 'cacheHitPct' | 'cacheSpeedupPct' | 'pelican2dTime' | 'pelican3dTime'> {
  source: 'manual' | 'schedule';
  healthChecks: Pick<HealthCheckItem, 'key' | 'status'>[];
  healthOk: number;
  healthWarn: number;
  healthBad: number;
  toolsStatus: HealthCheckItem['status'];
  advancedTests: Pick<AdvancedTestItem, 'key' | 'status' | 'scorePct'>[];
  pelican2dStatus: 'ok' | 'bad' | 'skipped';
  pelican3dStatus: 'ok' | 'bad' | 'skipped';
}

export interface AuditEventPayloads {
  adv_item_start: { key: AdvancedTestKey; name: string };
  stage: { stage: AuditStage; message?: string };
  health_item: HealthCheckItem;
  pelican_progress: PelicanProgress;
  pelican: { kind?: PelicanProgress['kind']; state?: string; time?: number; ok?: boolean; error?: string };
  core_ready: { record: AuditRecord; pendingPelican?: PelicanProgress['kind'][] | null };
  pelican_update: { record?: AuditRecord; kind: PelicanProgress['kind']; state?: string; ok?: boolean; error?: string };
  completed: AuditRecord;
  error: { error?: string };
}

export interface ProtocolProbeResult {
  proto: Proto;
  ok: boolean;
  statusCode: number;
  latencyMs: number;
  endpoint: string;
  error?: string;
}

export interface ModelTestResult {
  model: string;
  ok: boolean;
  latencyMs: number;
  returnedModel?: string;
  error?: string;
}

export interface DBStats {
  path: string;
  sizeBytes: number;
  todayRuns: number;
  totalRuns: number;
  channels: number;
}

export interface LibraryInfo {
  modelCount: number;
  version: string;
  source: string;
  ready: boolean;
  cachePath?: string;
  error?: string;
}

export interface ProxyCandidate {
  url: string;
  label: string;
  source: 'env' | 'port';
  port?: number;
  reachable: boolean;
}

export interface ProxyConfig {
  mode: 'auto' | 'on' | 'custom' | 'off';
  url: string;
  effectiveEnabled: boolean;
  effectiveUrl: string;
  detected: ProxyCandidate[];
}

export interface SettingsPayload {
  settings: Record<string, string>;
  stats: DBStats;
  isolatedDir: string;
  library: LibraryInfo;
  proxy: ProxyConfig;
}

export interface DrawPool {
  subjects: string[];
  actions: string[];
  scenes: string[];
}

export interface AuditOptions {
  channelId: string;
  model: string;
  expectedModel?: string;
  effort: Effort;
  speedRounds: number;
  fpRounds: number;
  fpForceLow: boolean;
  tokenizer: boolean;
  checkHealth: boolean;
  checkTools: boolean;
  pelicanMode: PelicanMode;
  drawPromptMode: DrawPromptMode;
  drawPromptTitle?: string;
  advancedTests: AdvancedTestKey[];
  contextLength: ContextLenOption;
}

export interface RefModel {
  id: string;
  displayName: string;
  family: string;
  familyName: string;
}

export interface LogEntry {
  id: number;
  time: string;
  level: 'INFO' | 'WARN' | 'ERROR';
  category: string;
  message: string;
  meta?: Record<string, unknown>;
}

export interface LogsResponse {
  entries: LogEntry[];
  categories: string[];
  logDir: string;
  currentFile: string;
}

export const PROTO_INFO: Record<Proto, { label: string; path: string }> = {
  openai: { label: 'OpenAI 兼容', path: '/v1/chat/completions' },
  responses: { label: 'OpenAI Responses', path: '/v1/responses' },
  anthropic: { label: 'Anthropic 兼容', path: '/v1/messages' },
};

export const EFFORT_LABELS: Record<Effort, string> = {
  default: '默认',
  off: '关',
  low: '低',
  medium: '中',
  high: '高',
  xhigh: '极高',
};
