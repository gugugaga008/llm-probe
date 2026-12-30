import assert from 'node:assert/strict';
import test from 'node:test';
import { ASTRA, OTHER_MODEL, matchTargetModel, resolveTarget, targetCards, targetOptions, targetTests } from '../src/utils/targetModel.ts';

test('Astra defaults only on entry; other targets strip stale selections', () => {
  const all = ['ifbench', 'knowledge_cutoff', 'native_audio'];
  assert.deepEqual(targetTests(['ifbench'], ASTRA, true), all);
  assert.deepEqual(targetTests(['native_audio'], ASTRA, false), ['native_audio']);
  assert.deepEqual(targetTests(all, ASTRA, true), all);
  for (const id of [OTHER_MODEL, '', 'gpt-6.2-astra', 'claude-opus-5-6', 'gemini-helium', 'deepseek']) {
    assert.deepEqual(targetTests(all, id, false), ['ifbench']);
  }
});

const ref = (id, displayName = id) => ({ id, displayName, family: '', familyName: '' });
const bank = [
  ref('gpt-6.3-astra'), ref('claude-opus-5-6'), ref('gemini-helium'),
  ref('kimi-k3.2-flash'), ref('gpt-6.2-sol'), ref('gpt-6.2-sol-high'),
  ref('Vendor/Sonnet-V', 'Claude Sonnet 5.6'), ref('claude-fable-5.2'),
  ref('gpt-6.2-astra'), ref('claude-opus-5.5'),
];

for (const [input, expected] of [
  ['com-magpie/f-api-2/group/gpt-6.3-astra-high', 'gpt-6.3-astra'],
  ['proxy-a/openai/gpt-6.3-astra-2026-05-01', 'gpt-6.3-astra'],
  ['team/anthropic/claude-opus-5.6-thinking', 'claude-opus-5-6'],
  [' team/group/AUTO-CLAUDE_OPUS_5.6-20260501-low:free ', 'claude-opus-5-6'],
  ['gateway:openai:gpt-6-3-astra@latest', 'gpt-6.3-astra'],
  ['foo/auto-kimi-k3-2-flash:free', 'kimi-k3.2-flash'],
  ['foo/Gemini-Helium-xhigh', 'gemini-helium'],
  ['proxy/gpt-6.2-sol-high:free', 'gpt-6.2-sol-high'],
  ['proxy/gpt-6.2-sol-medium', 'gpt-6.2-sol'],
  ['team/gpt-6.2-sol-no-thinking', 'gpt-6.2-sol'],
  ['proxy/claude-sonnet-5-6-thinking', 'Vendor/Sonnet-V'],
  ['vendor/sonnet-v', 'Vendor/Sonnet-V'],
]) {
  test(`resolves ${input} to the bank ID`, () => assert.equal(matchTargetModel(input, bank), expected));
}

test('does not guess from a namespace, substring, version, or unknown variant', () => {
  for (const input of ['', ' ', 'my-alias-01', 'route-fast', 'gpt-6.3-astra/route-fast', 'gpt-6.3-astra/',
    'notgpt-6.3-astra', 'claude-opus-5.60', 'gpt-6.3-astra-mini', 'gpt-6.3-astra-2026', '__other__']) {
    assert.equal(matchTargetModel(input, bank), '', input);
  }
  assert.equal(matchTargetModel('gpt-6.3-astra', []), '');
});

test('ambiguous normalized IDs require a choice; an exact ID wins', () => {
  const variants = [ref('vendor-a/model-1.0'), ref('vendor-b/model-1.0')];
  assert.equal(matchTargetModel('route/model-1-0', variants), '');
  assert.equal(matchTargetModel('vendor-b/model-1.0', variants), 'vendor-b/model-1.0');
  assert.equal(matchTargetModel('team/model-1-0', [ref('model-1.0'), ref('legacy', 'Model 1.0')]), 'model-1.0');
});

test('only valid overrides survive a bank refresh', () => {
  const gateway = 'route/gemini-helium';
  assert.deepEqual(resolveTarget(gateway, bank), { id: 'gemini-helium', automatic: true });
  assert.deepEqual(resolveTarget(gateway, bank, 'gpt-6.3-astra'), { id: 'gpt-6.3-astra', automatic: false });
  assert.deepEqual(resolveTarget('alias', bank, 'stale'), { id: '', automatic: false });
  assert.deepEqual(resolveTarget('alias', [], OTHER_MODEL), { id: OTHER_MODEL, automatic: false });
});

test('missing targets block launch and unlisted targets disable fingerprint fallback', () => {
  assert.equal(targetOptions('', 3), null);
  assert.deepEqual(targetOptions(OTHER_MODEL, 3), { expectedModel: '', fpRounds: 0 });
  assert.deepEqual(targetOptions('Vendor/Sonnet-V', 2), { expectedModel: 'Vendor/Sonnet-V', fpRounds: 2 });
});

test('card order and badges use actual bank entries, including sparse banks', () => {
  const cards = targetCards(bank);
  assert.deepEqual(cards.map((card) => card.model.id), [
    'gpt-6.3-astra', 'gpt-6.2-astra', 'gpt-6.2-sol', 'claude-opus-5-6',
    'claude-opus-5.5', 'Vendor/Sonnet-V', 'claude-fable-5.2', 'gemini-helium',
  ]);
  assert.deepEqual(cards.filter((card) => card.latest).map((card) => card.name),
    ['GPT 6.3 Astra', 'Opus 5.6', 'Sonnet 5.6', 'Gemini Helium']);
  assert.deepEqual(targetCards([]), []);
  assert.deepEqual(targetCards([bank[3], bank[0], bank[3]]).map((card) => card.model), [bank[0], bank[3]]);
});
