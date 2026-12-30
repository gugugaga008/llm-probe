import React, { useEffect, useMemo, useState } from 'react';
import { api } from '../api/client';
import type { Channel, Effort, Schedule, ScheduleRun } from '../types';
import { EFFORT_LABELS } from '../types';

interface SchedulesViewProps {
  channels: Channel[];
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
  onOpenRecord: (id: string) => void;
  schedules: Schedule[];
  setSchedules: React.Dispatch<React.SetStateAction<Schedule[]>>;
  loadSchedules: () => Promise<void>;
}
type FormState = { name: string; channelId: string; model: string; effort: Effort; intervalMinutes: number; maxRuns: number; fpRounds: number; checkHealth: boolean; enabled: boolean };
const initialForm: FormState = { name: '', channelId: '', model: '', effort: 'medium', intervalMinutes: 30, maxRuns: 0, fpRounds: 1, checkHealth: true, enabled: true };
const presets = [
  { label: '每 30 分钟 · 共 6 次', intervalMinutes: 30, maxRuns: 6 },
  { label: '每小时 · 持续巡检', intervalMinutes: 60, maxRuns: 0 },
  { label: '每 15 分钟 · 共 12 次', intervalMinutes: 15, maxRuns: 12 },
];

function lastResult(schedule: Schedule) {
  switch (schedule.lastStatus) {
    case 'ok': return '上次正常';
    case 'warn': return '上次需留意';
    case 'bad': return '上次异常';
    case 'interrupted': return '上次中断';
    case 'error': return /中断|取消|interrupt|cancel/i.test(schedule.lastSummary) ? '上次中断' : '上次失败';
    case 'running': return '本次执行中';
    default: return schedule.lastSummary || (schedule.completedRuns ? '暂无结果' : '尚未执行');
  }
}

function confidenceLabel({ status, fpStatus, fpConfidence }: ScheduleRun) {
  if (status === 'error' || fpStatus === 'skipped') return '—';
  if (fpStatus === 'warn') return '待校准';
  return fpConfidence > 0 ? `${Math.round(fpConfidence)}%` : '—';
}

function SamplingTimer({ schedule }: { schedule: Schedule }) {
  const [start] = useState(() => schedule.lastStatus === 'running'
    ? Math.max(0, Date.parse(schedule.lastRunAt) || 0, Date.parse(schedule.updatedAt) || 0) || Date.now()
    : Date.now());
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);
  const seconds = Math.max(0, Math.floor((now - start) / 1000));
  return <div className="sampling-indicator">
    <span className="spin-sm" aria-hidden="true" />正在采样
    <span className="mono" role="timer">已用时 {Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, '0')}</span>
  </div>;
}

export function SchedulesView({ channels, notify, onOpenRecord, schedules, setSchedules, loadSchedules }: SchedulesViewProps) {
  const [form, setForm] = useState<FormState>(initialForm);
  const [formOpen, setFormOpen] = useState(false);
  const [expanded, setExpanded] = useState<string | null>(null);
  const [runs, setRuns] = useState<ScheduleRun[]>([]);
  const [submitting, setSubmitting] = useState<string[]>([]);
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);
  const [deleting, setDeleting] = useState<string | null>(null);

  useEffect(() => {
    if (!confirmDelete) return;
    const timer = window.setTimeout(() => setConfirmDelete(null), 5000);
    return () => window.clearTimeout(timer);
  }, [confirmDelete]);

  const active = schedules.find((item) => item.id === expanded);
  useEffect(() => {
    if (!expanded) return;
    let current = true;
    api.listScheduleRuns(expanded).then((items) => {
      if (current) setRuns(items);
    }).catch((error) => {
      if (current) notify((error as Error).message, 'warn');
    });
    return () => { current = false; };
  }, [expanded, active?.completedRuns, active?.lastRunAt, active?.lastStatus, notify]);

  const expand = (id: string | null) => {
    setRuns([]);
    setExpanded(id);
  };
  const selectedChannel = channels.find((channel) => channel.id === form.channelId);
  const openForm = (intervalMinutes = initialForm.intervalMinutes, maxRuns = initialForm.maxRuns) => {
    setForm({ ...initialForm, intervalMinutes, maxRuns });
    setFormOpen(true);
  };
  const save = async (event: React.FormEvent) => { event.preventDefault(); if (!form.name || !form.channelId || !form.model) return; try { const created = await api.createSchedule(form); setSchedules((prev) => [created, ...prev]); setForm(initialForm); setFormOpen(false); notify('巡检计划已创建', 'ok'); } catch (error) { notify((error as Error).message, 'warn'); } };
  const toggle = async (schedule: Schedule) => { try { const updated = await api.toggleSchedule(schedule.id); setSchedules((prev) => prev.map((item) => item.id === updated.id ? updated : item)); } catch (error) { notify((error as Error).message, 'warn'); } };
  const runNow = async (schedule: Schedule) => {
    if (schedule.lastStatus === 'running' || submitting.includes(schedule.id)) return;
    setSubmitting((prev) => [...prev, schedule.id]);
    if (expanded !== schedule.id) expand(schedule.id);
    try {
      const result = await api.runScheduleNow(schedule.id);
      notify(result.message || '已提交抽测', 'info');
      await loadSchedules();
    } catch (error) {
      notify((error as Error).message, 'warn');
    } finally {
      setSubmitting((prev) => prev.filter((id) => id !== schedule.id));
    }
  };
  const remove = async (id: string) => {
    if (confirmDelete !== id || deleting) return;
    setConfirmDelete(null);
    setDeleting(id);
    try {
      await api.deleteSchedule(id);
      setSchedules((prev) => prev.filter((item) => item.id !== id));
      setExpanded((current) => current === id ? null : current);
    } catch (error) {
      notify((error as Error).message, 'warn');
    } finally {
      setDeleting(null);
    }
  };
  const countdown = (at: string) => { if (!at) return '等待安排'; const ms = new Date(at).getTime() - Date.now(); if (ms <= 0) return '即将执行'; const minutes = Math.ceil(ms / 60000); return minutes < 60 ? `${minutes} 分钟后` : `${Math.ceil(minutes / 60)} 小时后`; };
  const statusText = (schedule: Schedule) => schedule.maxRuns > 0 && schedule.completedRuns >= schedule.maxRuns ? '已完成' : schedule.enabled ? '运行中' : '已暂停';
  const baseline = (items: ScheduleRun[]) => { const counts = new Map<string, number>(); items.forEach((item) => counts.set(item.fpMatchModel, (counts.get(item.fpMatchModel) || 0) + 1)); return [...counts.entries()].sort((a, b) => b[1] - a[1])[0]?.[0] || ''; };
  const formModels = useMemo(() => selectedChannel?.models || [], [selectedChannel]);
  return <div className="view-fade schedules-view">
    <div className="sec-bar schedules-heading">
      <div><h1 className="launch-h1">计划</h1><div className="launch-sub">定期抽测中转站，持续观察响应速度、指纹与基础体检。</div></div>
      {schedules.length > 0 && !formOpen && <button className="btn-cta" onClick={() => openForm()}>+ 新建巡检计划</button>}
    </div>
    {formOpen && <form className="schedule-form launch-console" onSubmit={(event) => void save(event)}>
      <div className="schedule-presets">
        <span className="micro-k">快速预设</span>
        {presets.map(({ label, intervalMinutes, maxRuns }) => (
          <button key={label} type="button" className="btn-line"
            aria-pressed={form.intervalMinutes === intervalMinutes && form.maxRuns === maxRuns}
            onClick={() => setForm({ ...form, intervalMinutes, maxRuns })}>{label}</button>
        ))}
      </div>
      <div className="schedule-form-grid">
        <label>计划名称<input className="input" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="例如：生产池晚间巡检" /></label>
        <label>中转站<select className="select" value={form.channelId} onChange={(e) => { const ch = channels.find((item) => item.id === e.target.value); setForm({ ...form, channelId: e.target.value, model: ch?.models[0] || '' }); }}><option value="">选择中转站</option>{channels.map((ch) => <option key={ch.id} value={ch.id}>{ch.name}</option>)}</select></label>
        <label>模型<select className="select" value={form.model} onChange={(e) => setForm({ ...form, model: e.target.value })}><option value="">选择模型</option>{formModels.map((model) => <option key={model} value={model}>{model}</option>)}</select></label>
        <label>思考强度<select className="select" value={form.effort} onChange={(e) => setForm({ ...form, effort: e.target.value as Effort })}>{(['off', 'low', 'medium', 'high'] as Effort[]).map((value) => <option key={value} value={value}>{EFFORT_LABELS[value] || value}</option>)}</select></label>
        <label>抽测间隔<select className="select" value={form.intervalMinutes} onChange={(e) => setForm({ ...form, intervalMinutes: Number(e.target.value) })}>{[5, 15, 30, 60, 180, 1440].map((value) => <option key={value} value={value}>{value} 分钟</option>)}</select></label>
        <label>总次数<select className="select" value={form.maxRuns} onChange={(e) => setForm({ ...form, maxRuns: Number(e.target.value) })}><option value={6}>6 次</option><option value={12}>12 次</option><option value={24}>24 次</option><option value={0}>持续运行</option></select></label>
        <label>指纹轮数<select className="select" value={form.fpRounds} onChange={(e) => setForm({ ...form, fpRounds: Number(e.target.value) })}><option value={1}>1 轮快检</option><option value={3}>3 轮精检</option></select></label>
        <label className="schedule-check"><input type="checkbox" checked={form.checkHealth} onChange={(e) => setForm({ ...form, checkHealth: e.target.checked })} /> 含基础体检</label>
      </div>
      <div className="modal-foot"><button type="button" className="btn-quiet" onClick={() => setFormOpen(false)}>取消</button><button className="btn-cta" disabled={!form.name || !form.channelId || !form.model}>保存计划</button></div>
    </form>}
    {schedules.length === 0 ? !formOpen && <section className="schedule-empty">
      <div className="schedule-empty-icon" aria-hidden="true">
        <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
          <rect x="3" y="5" width="18" height="16" rx="3" />
          <path d="M7 3v4m10-4v4M3 10h18M6 16h3l2-3 2 5 2-3h3" />
        </svg>
      </div>
      <h2>暂无巡检计划</h2>
      <p>定期自动抽测中转站，记录延迟与模型一致性时间线，识别混合号池</p>
      <button className="btn-cta" onClick={() => openForm()}>+ 创建巡检计划</button>
      <div className="schedule-presets">
        {presets.map(({ label, intervalMinutes, maxRuns }) => (
          <button key={label} className="btn-line" onClick={() => openForm(intervalMinutes, maxRuns)}>{label}</button>
        ))}
      </div>
    </section> : <div className="schedule-list">{schedules.map((schedule) => {
      const running = schedule.lastStatus === 'running';
      const busy = running || submitting.includes(schedule.id);
      const base = expanded === schedule.id ? baseline(runs) : '';
      const status = statusText(schedule);
      const result = lastResult(schedule);
      return <section className={`schedule-card ${expanded === schedule.id ? 'expanded' : ''}`} key={schedule.id}>
        <button className="schedule-summary" aria-expanded={expanded === schedule.id} onClick={() => expand(expanded === schedule.id ? null : schedule.id)}>
          <span className="schedule-state">
            <small>计划状态</small>
            <span className={`schedule-status ${status === '运行中' ? 'active' : status === '已完成' ? 'done' : 'paused'}`}><span className="s-dot" />{status}</span>
          </span>
          <span className="schedule-name"><strong>{schedule.name}</strong><span>{schedule.channelName} · {schedule.model}</span></span>
          <span className="schedule-progress">
            <span>{schedule.maxRuns ? `${schedule.completedRuns} / ${schedule.maxRuns} 次` : `已运行 ${schedule.completedRuns} 次 · 持续运行`}</span>
            {status === '运行中' && <small>下次：{countdown(schedule.nextRunAt)}</small>}
          </span>
          <span className="schedule-last" title={schedule.lastSummary}>
            <small>最近一次结果</small>
            <span>{result}{schedule.lastSummary && schedule.lastSummary !== result && ` · ${schedule.lastSummary}`}</span>
          </span>
          <span className="schedule-chevron">⌄</span>
        </button>
        <div className="schedule-actions">
          <button className="btn-quiet" disabled={busy} onClick={() => void runNow(schedule)}>
            {busy ? <><span className="spin-sm" aria-hidden="true" />采样中…</> : '立即抽测'}
          </button>
          {status !== '已完成' && <button className="btn-quiet" onClick={() => void toggle(schedule)}>{schedule.enabled ? '暂停' : '恢复'}</button>}
          {confirmDelete === schedule.id ? <>
            <button className="btn-danger-quiet confirm-delete" onClick={() => void remove(schedule.id)}>确认删除</button>
            <button className="btn-quiet" onClick={() => setConfirmDelete(null)}>取消</button>
          </> : (
            <button className="btn-danger-quiet" disabled={!!deleting} onClick={() => setConfirmDelete(schedule.id)}>
              {deleting === schedule.id ? '删除中…' : '删除'}
            </button>
          )}
        </div>
        {expanded === schedule.id && <div className="schedule-timeline">
          <div className="timeline-head"><strong>稳定性时间线</strong><span>{runs.length} 次记录</span></div>
          {busy && <SamplingTimer schedule={schedule} />}
          {!busy && !runs.length && <div className="empty-state">暂无执行记录</div>}
          {runs.length > 0 && <div className="timeline-table" role="region" aria-label="稳定性时间线" tabIndex={0}>
            <div className="timeline-row timeline-label"><span>时间</span><span>TTFT / TPS</span><span>匹配模型</span><span>体检</span><span>报告</span></div>
            {runs.map((item) => {
              const drift = Boolean(base && item.fpMatchModel && item.fpMatchModel !== base);
              return <div className={`timeline-row ${drift ? 'drift' : ''}`} key={item.id}>
                <time className="mono" dateTime={item.createdAt}>{new Date(item.createdAt).toLocaleString()}</time>
                <span className="mono">{item.ttftText.toFixed(2)}s / {Math.round(item.tps)} t/s</span>
                <span>{item.fpMatchModel} <small>{confidenceLabel(item)}</small>{drift && <em>漂移</em>}</span>
                <span className="mono"><b>{item.healthOk}</b> / <i>{item.healthWarn}</i> / <strong>{item.healthBad}</strong></span>
                <span>{item.error ? <span className="timeline-error">{item.error}</span> : item.recordId
                  ? <button className="btn-quiet" onClick={() => onOpenRecord(item.recordId)}>看完整报告 →</button>
                  : '报告已删除'}</span>
              </div>;
            })}
          </div>}
        </div>}
      </section>;
    })}</div>}
  </div>;
}
