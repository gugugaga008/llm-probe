import { useState } from 'react';
import type { RefModel } from '../types';
import { modelKey, OTHER_MODEL, targetCards } from '../utils/targetModel';

interface TargetModelPickerProps {
  models: RefModel[];
  target: { id: string; automatic: boolean };
  disabled: boolean;
  hasGateway: boolean;
  onSelect: (id: string) => void;
}

const otherLabel = '其他 / 未收录模型（跳过专属与指纹基准）';

export function TargetModelPicker({ models, target, disabled, hasGateway, onSelect }: TargetModelPickerProps) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const needsSelection = hasGateway && !target.id;
  const selected = models.find((model) => model.id === target.id);
  const cards = targetCards(models);
  if (selected && !cards.some((card) => card.model.id === selected.id)) {
    cards[cards.length - 1] = { model: selected, name: selected.displayName || selected.id, latest: false };
  }
  const search = modelKey(query);
  const results = models.filter((model) => !search ||
    [model.id, model.displayName, model.family, model.familyName].some((field) => field && modelKey(field).includes(search)));

  const choose = (id: string) => {
    onSelect(id);
    setOpen(false);
    setQuery('');
  };

  return (
    <section className={`target-picker${needsSelection ? ' needs-selection' : ''}`} aria-label="目标模型">
      <div className="target-heading">
        <strong>目标模型</strong>
        <span role="status">
          {needsSelection ? '未能自动识别模型，请手动选择目标模型'
            : target.automatic ? '已自动识别'
            : target.id === OTHER_MODEL ? `✓ ${otherLabel}` : ''}
        </span>
        <button type="button" className="target-more" aria-expanded={open} aria-controls="target-drawer"
          disabled={disabled} onClick={() => setOpen(!open)}>
          更多模型 <span aria-hidden="true">⌄</span>
        </button>
      </div>
      {cards.length > 0 && (
        <div className="target-grid">
          {cards.map(({ model, name, latest }) => (
            <button type="button" className="target-card" key={model.id} title={`${name} · ${model.id}`}
              aria-pressed={target.id === model.id} disabled={disabled} onClick={() => choose(model.id)}>
              <span className="target-name">
                <span>{name}</span>
                {latest && <small>NEW</small>}
                {target.id === model.id && <b aria-hidden="true">✓</b>}
              </span>
              <span className="mono">{model.id}</span>
            </button>
          ))}
        </div>
      )}
      <div className="target-drawer" id="target-drawer" hidden={!open}>
        {open && (
          <>
            <input className="input" type="search" autoFocus placeholder="搜索模型名称、ID 或系列" aria-label="搜索目标模型"
              value={query} disabled={disabled} onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => { if (event.key === 'Escape') setOpen(false); }} />
            <div className="target-results">
              {results.map((model) => (
                <button type="button" key={model.id} disabled={disabled} aria-pressed={target.id === model.id}
                  onClick={() => choose(model.id)}>
                  <span>{target.id === model.id && '✓ '}{model.displayName || model.id}</span>
                  <span className="mono">{model.id}</span>
                </button>
              ))}
              {!results.length && <span>{models.length ? '未找到匹配的模型' : '参考库暂不可用，可在设置中同步。'}</span>}
            </div>
            <button type="button" className="target-other" disabled={disabled} aria-pressed={target.id === OTHER_MODEL}
              onClick={() => choose(OTHER_MODEL)}>
              {target.id === OTHER_MODEL && '✓ '}{otherLabel}
            </button>
          </>
        )}
      </div>
    </section>
  );
}
