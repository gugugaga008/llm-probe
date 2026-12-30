import type { AuditRecord, HealthCheckItem } from '../types';

const verdictLabels: Record<AuditRecord['fpStatus'], string> = {
  ok: '与宣称一致',
  bad: '模型不匹配',
  warn: '暂无法判定',
  skipped: '未检测指纹',
};

export function verdictLabel({ fpVerdict, fpStatus }: Pick<AuditRecord, 'fpVerdict' | 'fpStatus'>) {
  if (/\u771f\u8eab\u4e00\u81f4/.test(fpVerdict)) return verdictLabels.ok;
  if (/\u7591\u4f3c\u5957\u58f3/.test(fpVerdict)) return verdictLabels.bad;
  if (fpVerdict === '有效样本不足，暂无法判定') return fpVerdict;
  if (/not enough valid samples/i.test(fpVerdict)) return '有效样本不足，暂无法判定';
  return verdictLabels[fpStatus];
}

export function formatTps({ tps, totalSec }: Pick<AuditRecord, 'tps' | 'totalSec'>) {
  return tps === 0 && totalSec > 0 ? '未测出' : `${Math.round(tps)} t/s`;
}

const checkNames = new Map([
  ['protocol', '接口规范'],
  ['params', '参数生效'],
  ['hierarchy', '系统设定'],
  ['cache', '重复加速'],
  ['tools', '插件与格式'],
]);

export function checkName(item: HealthCheckItem) {
  return checkNames.get(item.key) ?? item.name;
}

export const checkStatus = {
  ok: '正常',
  warn: '留意',
  bad: '异常',
  skipped: '已跳过',
};

export function mergeChecks(current: HealthCheckItem[] = [], updates: HealthCheckItem[] = []) {
  const items = new Map(current.map((item) => [item.key, item]));
  for (const item of updates) items.set(item.key, item);
  return Array.from(items.values());
}

export function healthSummary(items?: Pick<HealthCheckItem, 'status'>[]) {
  if (!items?.length) return '未检测';
  const counts = { ok: 0, warn: 0, bad: 0, skipped: 0 };
  for (const item of items) counts[item.status]++;
  return (Object.keys(counts) as HealthCheckItem['status'][])
    .filter((status) => counts[status])
    .map((status) => `${counts[status]} ${checkStatus[status]}`)
    .join(' · ');
}
