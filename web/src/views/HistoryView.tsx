import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { RecordSummary } from '../types';
import { EFFORT_LABELS, PROTO_INFO } from '../types';
import { checkStatus, formatTps, healthSummary, verdictLabel } from '../utils/audit';
import { emptyFilters, exportContent, filterRows, historyRow, sortLabels, sources, type HistoryRow, type SortKey } from '../utils/history';
import { formatTimeShort, tierTextCls, tpsTier, ttftTier } from '../utils/smartPaste';
import { BrandIcon } from '../components/Icons';
import { ModalMask } from '../components/ModalMask';

interface HistoryViewProps {
  records: RecordSummary[];
  onOpenReport: (record: RecordSummary) => void;
  onCompare: (ids: string[]) => void;
  onDelete: (ids?: string[]) => Promise<boolean>;
}

const columns = {
  time: '检测时间', source: '来源', model: '中转站与模型', speed: '首字 / 吞吐', confidence: '指纹置信度',
  health: '基础体检', cache: '缓存命中率', tools: '插件与格式', exclusive: '6.3 专属', advanced: '高级专项',
  drawing: '绘图', usage: '耗时 / 用量', effort: '思考强度', status: '检测结论',
};
type Column = keyof typeof columns;
const columnKeys = Object.keys(columns) as Column[];
const columnStorage = 'modellens.history.columns';

function loadColumns() {
  try {
    const saved = JSON.parse(localStorage.getItem(columnStorage) ?? 'null');
    const visible = columnKeys.filter((key) => Array.isArray(saved) && saved.includes(key));
    return visible.length ? visible : columnKeys;
  } catch {
    return columnKeys;
  }
}

function ColumnPicker({ visible, onChange }: { visible: Column[]; onChange: (keys: Column[]) => void }) {
  const [open, setOpen] = useState(false);
  const picker = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const closeOutside = (event: PointerEvent) => {
      if (!picker.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener('pointerdown', closeOutside);
    return () => document.removeEventListener('pointerdown', closeOutside);
  }, [open]);
  return (
    <div className="history-picker" ref={picker} onKeyDown={(event) => {
      if (event.key === 'Escape') {
        setOpen(false);
        picker.current?.querySelector('button')?.focus();
      }
    }} onBlur={(event) => { if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) setOpen(false); }}>
      <button className="btn-line" aria-expanded={open} onClick={() => setOpen(!open)}>显示列 ⌄</button>
      {open && <div className="history-columns" role="group" aria-label="显示列">
        {columnKeys.map((key) => {
          const checked = visible.includes(key);
          return <label className="chk" key={key}>
            <input type="checkbox" checked={checked} disabled={checked && visible.length === 1}
              onChange={() => onChange(columnKeys.filter((item) => item === key ? !checked : visible.includes(item)))} />
            {columns[key]}
          </label>;
        })}
        <button className="btn-quiet" onClick={() => onChange(columnKeys)}>显示全部</button>
      </div>}
    </div>
  );
}

function renderCell(key: Column, row: HistoryRow) {
  const { record, status, confidence } = row;
  switch (key) {
    case 'time': return <time className="mono" dateTime={record.createdAt} title={new Date(record.createdAt).toLocaleString()}>{formatTimeShort(record.createdAt)}</time>;
    case 'source': return <span className={`tag-m ${record.source}`} title={record.scheduleId}>{sources[record.source]}</span>;
    case 'model': return <div className="history-model">
      <BrandIcon model={record.expectedModel || record.declaredModel} family={record.fpMatchFamily} brand={record.brand} size={17} />
      <div>
        <div><strong className="truncate" title={record.channelName}>{record.channelName}</strong> <span className="tag-m">{PROTO_INFO[record.proto]?.label ?? record.proto}</span></div>
        <div><span className="mono truncate" title={record.declaredModel}>{record.declaredModel}</span>
          {record.expectedModel && <span className="tag-m" title={record.expectedModel}>目标 {record.expectedModel}</span>}
        </div>
      </div>
    </div>;
    case 'speed': return <span className="mono history-speed">
      <span className={record.ttftText ? tierTextCls(ttftTier(record.ttftText)) : ''}>{record.ttftText ? `${record.ttftText.toFixed(2)}s` : '—'}</span>
      {' / '}<span className={record.tps ? tierTextCls(tpsTier(record.tps)) : ''}>{record.tps ? formatTps(record) : '—'}</span>
    </span>;
    case 'confidence': return <span className={`mono status-dual ${record.fpStatus}`} title={verdictLabel(record)}>
      {confidence == null ? '未测' : `${confidence.toFixed(1)}%`}
    </span>;
    case 'health': return <span className={`history-health mono ${record.healthBad ? 'bad' : record.healthWarn ? 'warn' : record.healthOk ? 'ok' : ''}`}
      title={healthSummary(record.healthChecks)}>{row.health}</span>;
    case 'cache': return <span className="mono">{row.cache}</span>;
    case 'tools': return <span className={`status-dual ${record.toolsStatus}`}>{row.tools}</span>;
    case 'exclusive': case 'advanced': case 'drawing': return row[key];
    case 'usage': return <span className="mono" title={`输入 ${record.totalInputTokens ?? 0} · 输出 ${record.totalOutputTokens ?? 0}`}>
      {record.totalSec.toFixed(1)}s / {row.tokens.toLocaleString()} tokens
    </span>;
    case 'effort': return <span className="tag-m">{EFFORT_LABELS[record.effortUsed] || record.effortUsed || '—'}</span>;
    case 'status': return <span className={`status-dual ${status}`}><span className="s-dot" />{checkStatus[status]}</span>;
  }
}

function download(rows: HistoryRow[], format: 'csv' | 'json') {
  const type = format === 'csv' ? 'text/csv;charset=utf-8' : 'application/json';
  const link = document.createElement('a');
  link.href = URL.createObjectURL(new Blob([exportContent(rows, format)], { type }));
  link.download = `records-${new Date().toISOString().slice(0, 10)}.${format}`;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

export function HistoryView({ records, onOpenReport, onCompare, onDelete }: HistoryViewProps) {
  const [visible, setVisible] = useState(loadColumns);
  const [filters, setFilters] = useState(emptyFilters);
  const [sort, setSort] = useState<SortKey>('createdAt');
  const [descending, setDescending] = useState(true);
  const [selected, setSelected] = useState(new Set<string>());
  const [confirm, setConfirm] = useState<'all' | string[] | null>(null);
  const [deleting, setDeleting] = useState(false);
  const rows = useMemo(() => records.map(historyRow), [records]);
  const filtered = useMemo(() => filterRows(rows, filters, sort, descending), [rows, filters, sort, descending]);
  const channels = new Map(records.map((record) => [record.channelId, record.channelName]));
  const targets = new Set(records.map((record) => record.expectedModel).filter(Boolean));
  const checked = filterRows(rows.filter(({ record }) => selected.has(record.id)), emptyFilters, sort, descending);
  const count = checked.length;
  const checkedIds = checked.map(({ record }) => record.id);
  const visibleChecked = filtered.filter(({ record }) => selected.has(record.id)).length;
  const allChecked = filtered.length > 0 && visibleChecked === filtered.length;
  const exportRows = count ? checked : filtered;
  const counts = { ok: 0, warn: 0, bad: 0 };
  for (const row of filtered) counts[row.status]++;

  const toggle = (items: HistoryRow[], checked: boolean) => {
    const next = new Set(selected);
    for (const { record } of items) {
      if (checked) next.add(record.id);
      else next.delete(record.id);
    }
    setSelected(next);
  };
  const filter = (key: keyof typeof filters, value: string) => setFilters({ ...filters, [key]: value });
  const confirmDelete = async () => {
    if (!confirm || deleting) return;
    setDeleting(true);
    if (await onDelete(confirm === 'all' ? undefined : confirm)) {
      setSelected(new Set());
      setConfirm(null);
      setFilters(emptyFilters);
    }
    setDeleting(false);
  };
  const closeModal = () => { if (!deleting) setConfirm(null); };
  const title = confirm === 'all' ? '清空所有检测记录' : '批量删除检测记录';

  return <div className="view-fade history-view">
    <div className="sec-bar history-heading">
      <div>
        <h2>检测记录</h2>
        <p>最近 200 条检测记录，点击任意一行查看完整报告。</p>
      </div>
      <div className="history-actions">
        <button className="btn-danger-quiet" disabled={!records.length} onClick={() => setConfirm('all')}>清空记录</button>
        <ColumnPicker visible={visible} onChange={(keys) => {
          setVisible(keys);
          try { localStorage.setItem(columnStorage, JSON.stringify(keys)); } catch { return; }
        }} />
      </div>
    </div>

    <div className="history-filters">
      <input className="input" type="search" aria-label="搜索检测记录" placeholder="搜索中转站、宣称模型或目标模型" value={filters.search} onChange={(event) => filter('search', event.target.value)} />
      <select className="select" aria-label="中转站" value={filters.channel} onChange={(event) => filter('channel', event.target.value)}>
        <option value="">全部中转站</option>
        {[...channels].map(([id, name]) => <option key={id} value={id}>{name}</option>)}
      </select>
      <select className="select" aria-label="目标模型" value={filters.target} onChange={(event) => filter('target', event.target.value)}>
        <option value="">全部目标模型</option>
        {[...targets].map((target) => <option key={target} value={target}>{target}</option>)}
      </select>
      <select className="select" aria-label="结论状态" value={filters.status} onChange={(event) => filter('status', event.target.value)}>
        <option value="">全部结论</option>
        <option value="ok">正常</option><option value="warn">留意</option><option value="bad">异常</option>
      </select>
      <select className="select" aria-label="来源" value={filters.source} onChange={(event) => filter('source', event.target.value)}>
        <option value="">全部来源</option>
        <option value="manual">手动</option><option value="schedule">计划</option>
      </select>
      <div className="history-sort">
        <select className="select" aria-label="排序依据" value={sort} onChange={(event) => setSort(event.target.value as SortKey)}>
          {Object.entries(sortLabels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
        </select>
        <button className="btn-line" onClick={() => setDescending(!descending)}>{descending ? '↓ 降序' : '↑ 升序'}</button>
      </div>
    </div>

    <div className="sec-bar history-bar">
      <div aria-live="polite" className="history-counts">
        共显示 {filtered.length} / {records.length} 条 · <span className="sp-fast">正常 {counts.ok}</span> · <span className="sp-mid">留意 {counts.warn}</span> · <span className="sp-slow">异常 {counts.bad}</span>
        {Object.values(filters).some(Boolean) && <button className="btn-quiet" onClick={() => setFilters(emptyFilters)}>重置筛选</button>}
      </div>
      <div className="history-actions">
        {count > 0 && <button className="btn-quiet" onClick={() => setSelected(new Set())}>取消选择{count > visibleChecked && `（含隐藏 ${count - visibleChecked} 条）`}</button>}
        <button className="btn-cta" disabled={count < 2} onClick={() => onCompare(checkedIds)}>对比所选 ({count})</button>
        {(['csv', 'json'] as const).map((format) => <button key={format} className="btn-line" disabled={!exportRows.length}
          title={`导出${count ? '选中' : '筛选后'}的 ${exportRows.length} 条记录`} onClick={() => download(exportRows, format)}>导出 {format.toUpperCase()}</button>)}
        <button className="btn-line history-delete" disabled={!count} onClick={() => setConfirm(checkedIds)}>批量删除 ({count})</button>
      </div>
    </div>

    {!filtered.length ? <div className="empty-state">{records.length ? '没有符合筛选条件的记录' : '暂无检测记录'}</div> :
      <div className="bench-wrap history-table" role="region" aria-label="检测记录" tabIndex={0}>
        <table className="bench-table">
          <thead><tr>
            <th><input type="checkbox" aria-label="全选筛选结果" checked={allChecked}
              ref={(input) => { if (input) input.indeterminate = visibleChecked > 0 && !allChecked; }}
              onChange={(event) => toggle(filtered, event.target.checked)} /></th>
            {visible.map((key) => <th key={key} scope="col">{columns[key]}</th>)}
          </tr></thead>
          <tbody>{filtered.map((row) => {
            const { record } = row;
            return <tr key={record.id} className="b-row" aria-selected={selected.has(record.id)} tabIndex={0}
              onClick={() => onOpenReport(record)}
              onKeyDown={(event) => { if (event.target === event.currentTarget && event.key === 'Enter') onOpenReport(record); }}>
              <td onClick={(event) => event.stopPropagation()}>
                <input type="checkbox" aria-label={`选择 ${record.channelName} ${record.createdAt}`} checked={selected.has(record.id)}
                  onChange={(event) => toggle([row], event.target.checked)} />
              </td>
              {visible.map((key) => <td key={key}>{renderCell(key, row)}</td>)}
            </tr>;
          })}</tbody>
        </table>
      </div>}

    {confirm && <ModalMask label={title} onClose={closeModal}>
      <div className="modal-panel history-confirm">
        <div className="modal-head"><h2>{title}</h2><button className="btn-icon" aria-label="关闭" onClick={closeModal}>✕</button></div>
        <p>{confirm === 'all' ? '将永久清空所有检测记录，包括筛选范围外和较早的记录。' : `将永久删除所选的 ${confirm.length} 条检测记录。`}此操作无法撤销。</p>
        <div className="modal-foot">
          <button className="btn-quiet" disabled={deleting} onClick={closeModal}>取消</button>
          <button className="btn-line history-delete" disabled={deleting} onClick={confirmDelete}>{confirm === 'all' ? '确认清空' : '确认删除'}</button>
        </div>
      </div>
    </ModalMask>}
  </div>;
}
