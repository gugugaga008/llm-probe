import { useEffect, useState } from 'react';
import { api } from '../api/client';
import type { Channel, RefModel, Schedule, ScheduleRun } from '../types';
import { checksSummary, ScheduleEditor } from './ScheduleEditor';

interface SchedulesViewProps {
  channels: Channel[];
  refModels: RefModel[];
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
  onOpenRecord: (id: string) => void;
  schedules: Schedule[];
  setSchedules: React.Dispatch<React.SetStateAction<Schedule[]>>;
  loadSchedules: () => Promise<void>;
}

function rule(plan: Schedule) {
  if (plan.scheduleMode === 'daily') return `每日 ${plan.dailyTimes.join(' / ')}`;
  if (plan.scheduleMode === 'cron') return `Cron · ${plan.cronExpr}`;
  return `每 ${plan.intervalMinutes} 分钟`;
}

function Countdown({ at, running }: { at: string; running: boolean }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);
  const seconds = Math.max(0, Math.ceil((Date.parse(at) - now) * (running ? -1 : 1) / 1000));
  const duration = `${Math.floor(seconds / 3600)}:${String(Math.floor(seconds / 60) % 60).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;
  return <small title={new Date(at).toLocaleString()}>{running ? `采样中 · ${duration}` : seconds ? `下次执行 · ${duration}` : '即将执行'}</small>;
}

function Timeline({ plan, open }: { plan: Schedule; open: (id: string) => void }) {
  const [runs, setRuns] = useState<ScheduleRun[]>();
  const [problem, setProblem] = useState('');
  useEffect(() => {
    let current = true;
    setProblem('');
    api.listScheduleRuns(plan.id).then(items => { if (current) setRuns(items); })
      .catch(error => { if (current) setProblem(error.message); });
    return () => { current = false; };
  }, [plan.id, plan.completedRuns, plan.lastStatus, plan.lastRunAt]);
  return <div className="schedule-timeline">
    <div className="timeline-head"><strong>巡检时间线</strong><span>{runs ? `最近 ${runs.length} 条记录` : ''}</span></div>
    {problem ? <span className="timeline-error">{problem}</span> : !runs?.length ? <div className="empty-state">{runs ? '暂无执行记录' : '读取中…'}</div> :
      <div className="timeline-table" role="region" aria-label="巡检时间线" tabIndex={0}>
        <div className="timeline-row timeline-label">{['时间', '巡检目标', 'TTFT / TPS', '匹配模型', '体检 / 高级专项', '告警', '报告'].map(title => <span key={title}>{title}</span>)}</div>
        {runs.map(run => <div className={`timeline-row ${run.drift ? 'drift' : ''}`} key={run.id}>
          <time className="mono" dateTime={run.createdAt}>{new Date(run.createdAt).toLocaleString()}</time>
          <span>{run.targetChannelName || plan.channelName} · {run.targetModel || plan.model}</span>
          <span className="mono">{run.error ? '—' : `${run.ttftText.toFixed(2)}s / ${run.tps.toFixed(1)}`}</span>
          <span title={run.baseline || run.expectedModel}>{run.fpMatchModel || '—'} {run.drift && <em>漂移</em>}
            <small>{run.fpStatus === 'warn' ? '待校准' : run.fpConfidence > 0 ? `${Math.round(run.fpConfidence)}%` : ''}</small>
          </span>
          <span>{run.error ? <span className="timeline-error">{run.error}</span> : <>{run.healthOk + run.healthWarn + run.healthBad ? `${run.healthOk} 正常 · ${run.healthWarn} 提醒 · ${run.healthBad} 异常` : '—'}<small>{run.advancedSummary}</small></>}</span>
          <span>{run.alertSent ? <span className="plan-pill plan-success">已发送</span> : run.alertError ? <span className="timeline-error" title={run.alertError}>发送失败</span> : '—'}</span>
          <span>{run.recordId ? <button className="btn-quiet" onClick={() => open(run.recordId)}>看完整报告 →</button> : run.error ? '—' : '报告已删除'}</span>
        </div>)}
      </div>}
  </div>;
}

export function SchedulesView({ channels, refModels, notify, onOpenRecord, schedules, setSchedules, loadSchedules }: SchedulesViewProps) {
  const [editor, setEditor] = useState<Schedule | 'new'>();
  const [expanded, setExpanded] = useState('');
  const [submitting, setSubmitting] = useState<string[]>([]);
  const [confirmDelete, setConfirmDelete] = useState('');
  useEffect(() => {
    if (!confirmDelete) return;
    const timer = window.setTimeout(() => setConfirmDelete(''), 5000);
    return () => window.clearTimeout(timer);
  }, [confirmDelete]);
  function saved(plan: Schedule) {
    setSchedules(items => editor === 'new' ? [plan, ...items] : items.map(item => item.id === plan.id ? plan : item));
    setEditor(undefined);
    notify(editor === 'new' ? '巡检计划已创建' : '巡检计划已更新', 'ok');
  }
  async function perform(id: string, action: 'run' | 'toggle' | 'delete') {
    setSubmitting(current => [...current, id]);
    setConfirmDelete('');
    try {
      if (action === 'run') {
        await api.runScheduleNow(id);
        setExpanded(id);
        notify('已开始抽测', 'info');
      } else if (action === 'delete') {
        await api.deleteSchedule(id);
      } else await api.toggleSchedule(id);
      await loadSchedules();
    } catch (error) { notify((error as Error).message, 'warn'); }
    finally { setSubmitting(current => current.filter(item => item !== id)); }
  }
  return <div className="view-fade schedules-view">
    <div className="sec-bar schedules-heading">
      <div><h1 className="launch-h1">巡检计划</h1><div className="launch-sub">共 {schedules.length} 个计划 · {schedules.filter(item => item.enabled).length} 运行中 · {schedules.reduce((sum, plan) => sum + plan.targets.length, 0)} 个巡检目标</div></div>
      {!editor && <button className="btn-cta" onClick={() => setEditor('new')}>+ 新建巡检计划</button>}
    </div>
    {editor ? <ScheduleEditor channels={channels} refModels={refModels} plan={editor === 'new' ? undefined : editor} onCancel={() => setEditor(undefined)} onSave={saved} /> :
      !schedules.length ? <section className="schedule-empty"><h2>暂无巡检计划</h2><p>选择中转站和模型，按时记录响应速度、指纹与体检结果。</p></section> :
      <div className="schedule-list">{schedules.map(plan => {
        const running = plan.lastStatus === 'running';
        const busy = running || submitting.includes(plan.id);
        const done = plan.maxRuns > 0 && plan.completedRuns >= plan.maxRuns;
        const selected = expanded === plan.id;
        const last = ({ ok: '正常', warn: '需留意', bad: '异常', error: '失败' } as Record<string, string>)[plan.lastStatus];
        return <section className="schedule-card" key={plan.id}>
          <button className="schedule-summary" aria-expanded={selected} onClick={() => setExpanded(selected ? '' : plan.id)}>
            <span className="plan-details">
              <span className="plan-options"><span className={`schedule-status ${plan.enabled ? 'active' : done ? 'done' : 'paused'}`}><span className="s-dot" />{plan.enabled ? '运行中' : done ? '已完成' : '已暂停'}</span>
                <strong>{plan.name}</strong><span className="plan-pill">{rule(plan)}</span>
                {plan.alertConfig.enabled && <span className="plan-pill plan-success">告警 · {plan.alertConfig.channel}</span>}
              </span>
              <span className="plan-options">{plan.targets.length} 个目标{plan.targets.map((target, index) => <span className="plan-pill" key={index} title={target.expectedModel}>{target.channelName} · {target.model}</span>)}</span>
              <small>{checksSummary(plan)}</small>
            </span>
            <span className="schedule-progress">已运行 {plan.completedRuns}{plan.maxRuns ? ` / ${plan.maxRuns}` : ''} 次
              {(running || plan.nextRunAt) && <Countdown at={running ? plan.lastRunAt : plan.nextRunAt} running={running} />}
              {last && <small title={plan.lastSummary}>上次{last} · {plan.lastSummary}</small>}
            </span>
            <span className="schedule-chevron">{selected ? '⌃' : '⌄'}</span>
          </button>
          <div className="schedule-actions">
            <button className="btn-quiet" disabled={busy || done} onClick={() => perform(plan.id, 'run')}>{running ? '采样中…' : '立即抽测'}</button>
            <button className="btn-quiet" disabled={busy} onClick={() => setEditor(plan)}>编辑</button>
            {!done && <button className="btn-quiet" disabled={submitting.includes(plan.id)} onClick={() => perform(plan.id, 'toggle')}>{plan.enabled ? '暂停' : '恢复'}</button>}
            {confirmDelete === plan.id ? <><button className="btn-danger-quiet confirm-delete" disabled={busy} onClick={() => perform(plan.id, 'delete')}>确认删除</button><button className="btn-quiet" onClick={() => setConfirmDelete('')}>取消</button></> :
              <button className="btn-danger-quiet" disabled={busy} onClick={() => setConfirmDelete(plan.id)}>删除</button>}
          </div>
          {selected && <Timeline plan={plan} open={onOpenRecord} />}
        </section>;
      })}</div>}
  </div>;
}
