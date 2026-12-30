import assert from 'node:assert/strict';
import test from 'node:test';
import { emptyFilters, exportContent, filterRows, historyRow } from '../src/utils/history.ts';

const sample = {
  id: 'first', channelId: 'one', channelName: '测试站', createdAt: '2026-12-30T09:00:00Z',
  source: 'manual', proto: 'openai', expectedModel: 'target-A', declaredModel: 'vendor/chat',
  healthOk: 1, healthWarn: 0, healthBad: 0, healthChecks: [{ key: 'cache', status: 'ok' }],
  toolsStatus: 'skipped', advancedTests: [], cacheHitPct: 0, fpStatus: 'ok', fpConfidence: 99.2,
  pelican2dStatus: 'skipped', pelican3dStatus: 'skipped', totalInputTokens: 15, totalOutputTokens: 7,
  ttftText: 0.2, tps: 67, effortUsed: 'default',
};
const rows = [
  historyRow(sample),
  historyRow({ ...sample, id: 'second', channelId: 'two', channelName: 'North', createdAt: '2026-12-30T09:02:00Z',
    source: 'schedule', declaredModel: 'other', expectedModel: '', fpStatus: 'bad', fpDeclaredPct: 2, ttftText: 2, tps: 14 }),
  historyRow({ ...sample, id: 'third', createdAt: '2026-12-30T09:01:00Z', fpStatus: 'skipped',
    advancedTests: [{ key: 'native_audio', status: 'warn' }], tps: 25, ttftText: 1 }),
];
const ids = (filters, key = 'createdAt', desc = true) => filterRows(rows, { ...emptyFilters, ...filters }, key, desc).map(({ record }) => record.id);

test('history combines instant search with source, target, channel and status', () => {
  for (const search of ['测试', 'VENDOR', ' target-a ']) assert.deepEqual(ids({ search }), ['third', 'first']);
  assert.deepEqual(ids({ channel: 'one', target: 'target-A', status: 'warn', source: 'manual' }), ['third']);
  assert.deepEqual(ids({ search: 'north', source: 'schedule', status: 'bad' }), ['second']);
  assert.deepEqual(ids({ source: 'schedule', status: 'ok' }), []);
});

test('sorts metrics numerically in both directions and keeps missing confidence last', () => {
  assert.deepEqual(ids({}), ['second', 'third', 'first']);
  assert.deepEqual(ids({}, 'ttftText', false), ['first', 'third', 'second']);
  assert.deepEqual(ids({}, 'tps', false), ['second', 'third', 'first']);
  assert.deepEqual(ids({}, 'confidence'), ['first', 'second', 'third']);
  assert.deepEqual(ids({}, 'confidence', false), ['second', 'first', 'third']);
});

test('keeps zero cache hits distinct from unavailable data and separates Astra from general checks', () => {
  assert.equal(rows[0].cache, '0%');
  assert.equal(rows[0].tokens, 22);
  const row = historyRow({ ...sample, cacheHitPct: -1, pelican3dStatus: 'bad', advancedTests: [
    { key: 'native_audio', status: 'skipped' }, { key: 'knowledge_cutoff', status: 'ok' },
    { key: 'ifbench', status: 'ok' }, { key: 'multi_if', status: 'warn' },
  ] });
  assert.equal(row.cache, '—');
  assert.equal(row.exclusive, '知识 ✓ · 音频 —');
  assert.equal(row.advanced, '1/2 通过');
  assert.equal(row.status, 'bad');
});

test('exports just the supplied rows, quoting CSV fields and guarding spreadsheet formulas', () => {
  const selected = [historyRow({ ...sample, channelName: '中转,"站"', declaredModel: '=1+1' })];
  const csv = exportContent(selected, 'csv');
  assert.ok(csv.startsWith('\uFEFF'));
  assert.equal(csv.split('\r\n').length, 2);
  assert.ok(csv.includes('"中转,""站"""'));
  assert.ok(csv.includes(`"'=1+1"`));
  assert.deepEqual(JSON.parse(exportContent(selected, 'json')), [{ ...selected[0].record, status: 'ok' }]);
});
