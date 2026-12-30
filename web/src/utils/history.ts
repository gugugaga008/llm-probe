import type { RecordSummary } from '../types';
import { EFFORT_LABELS } from '../types.ts';
import { checkStatus } from './audit.ts';
import { getAuthPct } from './smartPaste.ts';
import { astraTests } from './targetModel.ts';

export const sources = { manual: '手动', schedule: '计划' };
export const sortLabels = { createdAt: '检测时间', ttftText: '首字延迟', tps: '吞吐', confidence: '指纹置信度' };
export type SortKey = keyof typeof sortLabels;
export const emptyFilters = { search: '', channel: '', target: '', status: '', source: '' };

const marks = { ok: '✓', warn: '!', bad: '✕', skipped: '—' };

export function historyRow(record: RecordSummary) {
  const { healthOk, healthWarn, healthBad, fpStatus, advancedTests, pelican2dStatus, pelican3dStatus } = record;
  const statuses = [fpStatus, ...record.healthChecks.map((item) => item.status),
    ...advancedTests.map((item) => item.status), pelican2dStatus, pelican3dStatus];
  const status = statuses.includes('bad') ? 'bad' : statuses.includes('warn') || !statuses.includes('ok') ? 'warn' : 'ok';
  const confidence = fpStatus === 'skipped' || (fpStatus === 'warn' && !record.fpConfidence) ? null : getAuthPct(record);
  const total = healthOk + healthWarn + healthBad;
  const health = !total ? '—' : total === healthOk ? `${healthOk}/${total}` : `${healthOk}/${healthWarn}/${healthBad}`;
  const cache = record.cacheHitPct == null || record.cacheHitPct < 0 ||
    record.healthChecks.some((item) => item.key === 'cache' && item.status === 'skipped') ? '—' : `${record.cacheHitPct}%`;
  const exclusive = astraTests.flatMap((key) => {
    const test = advancedTests.find((item) => item.key === key);
    return test ? [`${key === 'native_audio' ? '音频' : '知识'} ${marks[test.status]}`] : [];
  }).join(' · ') || '—';
  const general = advancedTests.filter((item) => !astraTests.includes(item.key) && item.status !== 'skipped');
  const advanced = general.length ? `${general.filter((item) => item.status === 'ok').length}/${general.length} 通过` : '—';
  const drawing = pelican2dStatus === 'skipped' && pelican3dStatus === 'skipped' ? '—'
    : `2D ${marks[pelican2dStatus]} / 3D ${marks[pelican3dStatus]}`;
  const tools = record.toolsStatus === 'skipped' ? '—' : checkStatus[record.toolsStatus];
  const tokens = (record.totalInputTokens ?? 0) + (record.totalOutputTokens ?? 0);
  return { record, status, confidence, health, cache, tools, exclusive, advanced, drawing, tokens } as const;
}

export type HistoryRow = ReturnType<typeof historyRow>;

export function filterRows(rows: HistoryRow[], filters: typeof emptyFilters, sort: SortKey, descending: boolean) {
  const query = filters.search.trim().toLowerCase();
  const sortValue = ({ record, confidence }: HistoryRow) => {
    if (sort === 'confidence') return confidence;
    if (sort === 'createdAt') return Date.parse(record.createdAt);
    return record[sort] || null;
  };
  return rows.filter(({ record, status }) =>
    (!filters.channel || record.channelId === filters.channel) &&
    (!filters.target || record.expectedModel === filters.target) &&
    (!filters.source || record.source === filters.source) &&
    (!filters.status || status === filters.status) &&
    (!query || [record.channelName, record.declaredModel, record.expectedModel].some((text) => text?.toLowerCase().includes(query)))
  ).sort((left, right) => {
    const first = sortValue(left);
    const second = sortValue(right);
    if (first == null || second == null) return Number(first == null) - Number(second == null);
    return descending ? second - first : first - second;
  });
}

function csvCell(value: string | number | null | undefined) {
  const text = String(value ?? '').replaceAll('"', '""');
  const prefix = typeof value === 'string' && /^\s*[=+@-]/.test(text) ? "'" : '';
  return `"${prefix}${text}"`;
}

export function exportContent(rows: HistoryRow[], format: 'csv' | 'json') {
  if (format === 'json') return JSON.stringify(rows.map(({ record, status }) => ({ ...record, status })), null, 2);
  const headers = ['记录 ID', '检测时间', '来源', '计划 ID', '中转站', '协议', '宣称模型', '目标模型', '首字延迟 (s)', '吞吐 (t/s)',
    '指纹置信度 (%)', '体检正常', '体检留意', '体检异常', '缓存命中率', '插件与格式', '6.3 专属', '高级专项', '绘图',
    '耗时 (s)', '输入 tokens', '输出 tokens', '总 tokens', '思考强度', '检测结论'];
  const values = rows.map(({ record, status, confidence, cache, tools, exclusive, advanced, drawing, tokens }) => [
    record.id, record.createdAt, sources[record.source], record.scheduleId, record.channelName, record.proto,
    record.declaredModel, record.expectedModel, record.ttftText, record.tps, confidence, record.healthOk, record.healthWarn,
    record.healthBad, cache, tools, exclusive, advanced, drawing, record.totalSec, record.totalInputTokens, record.totalOutputTokens,
    tokens, EFFORT_LABELS[record.effortUsed], checkStatus[status],
  ]);
  return '\uFEFF' + [headers, ...values].map((row) => row.map(csvCell).join(',')).join('\r\n');
}
