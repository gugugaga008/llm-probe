import type { AdvancedTestKey, RefModel } from '../types';

export const OTHER_MODEL = '__other__';
export const ASTRA = 'gpt-6.3-astra';
export const astraTests: AdvancedTestKey[] = ['knowledge_cutoff', 'native_audio'];

export function targetTests(tests: AdvancedTestKey[], target: string, changed: boolean) {
  if (target === ASTRA && !changed) return tests;
  const general = tests.filter(key => !astraTests.includes(key));
  return target === ASTRA ? [...general, ...astraTests] : general;
}

const flagships = [
  { id: ASTRA, name: 'GPT 6.3 Astra', latest: true },
  { id: 'gpt-6.2-astra', name: 'GPT 6.2 Astra' },
  { id: 'gpt-6.2-sol', name: 'GPT 6.2 Sol' },
  { id: 'claude-opus-5-6', name: 'Opus 5.6', latest: true },
  { id: 'claude-opus-5-5', name: 'Opus 5.5' },
  { id: 'claude-sonnet-5-6', name: 'Sonnet 5.6', latest: true },
  { id: 'claude-fable-5-2', name: 'Fable 5.2' },
  { id: 'gemini-helium', name: 'Gemini Helium', latest: true },
];

export function modelKey(value: string) {
  return value.trim().toLowerCase().replace(/[.\s_-]+/g, '-');
}

function leaf(value: string) {
  return value.slice(value.lastIndexOf('/') + 1).trim().toLowerCase();
}

const suffix = /[-_:@](?:20\d{2}-?\d{2}-?\d{2}|latest|free|online|nitro|(?:reasoning[-_]effort[-_])?(?:minimal|low|medium|high|xhigh|max)|(?:(?:non|no)[-_])?thinking)$/;

export function matchTargetModel(gatewayId: string, models: RefModel[]): string {
  const raw = gatewayId.trim().toLowerCase();
  if (!raw) return '';
  const exact = models.find((model) => model.id.toLowerCase() === raw);
  if (exact) return exact.id;

  const entries = models.map((model) => {
    const raw = leaf(model.id);
    return { id: model.id, raw, key: modelKey(raw), name: modelKey(model.displayName || '') };
  });
  let candidate = leaf(raw);
  while (candidate) {
    const key = modelKey(candidate);
    const direct = entries.filter((entry) => entry.raw === candidate);
    if (direct.length) return direct.length === 1 ? direct[0].id : '';
    const normalized = entries.filter((entry) => entry.key === key);
    if (normalized.length) return normalized.length === 1 ? normalized[0].id : '';
    const named = entries.filter((entry) => entry.name === key);
    if (named.length) return named.length === 1 ? named[0].id : '';

    const routed = entries.filter((entry) => entry.key && ['-', ':', '|'].some((sep) => key.endsWith(sep + entry.key)));
    if (routed.length) {
      routed.sort((left, right) => right.key.length - left.key.length);
      return routed[0].key.length === routed[1]?.key.length ? '' : routed[0].id;
    }
    const stripped = candidate.replace(suffix, '');
    if (stripped === candidate) break;
    candidate = stripped;
  }
  return '';
}

export function resolveTarget(gatewayId: string, models: RefModel[], manual = '') {
  if (manual === OTHER_MODEL || models.some((model) => model.id === manual)) {
    return { id: manual, automatic: false };
  }
  const id = matchTargetModel(gatewayId, models);
  return { id, automatic: !!id };
}

export function targetOptions(id: string, fpRounds: number) {
  if (!id) return null;
  return id === OTHER_MODEL ? { expectedModel: '', fpRounds: 0 } : { expectedModel: id, fpRounds };
}

export function targetCards(models: RefModel[]) {
  const cards = new Map<string, { model: RefModel; name: string; latest: boolean }>();
  for (const flagship of flagships) {
    const keys = [modelKey(flagship.id), modelKey(flagship.name)];
    const model = models.find((item) => keys.includes(modelKey(leaf(item.id))))
      ?? models.find((item) => keys.includes(modelKey(item.displayName || '')));
    if (model) cards.set(model.id, { model, name: flagship.name, latest: !!flagship.latest });
  }
  for (const model of models) {
    if (cards.size >= flagships.length) break;
    if (!cards.has(model.id)) {
      cards.set(model.id, { model, name: model.displayName || model.id, latest: false });
    }
  }
  return [...cards.values()];
}
