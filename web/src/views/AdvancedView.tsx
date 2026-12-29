import React, { useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import type { AdvancedRun, AdvancedTestItem, AdvancedTestKey, Channel, ContextLenOption, Effort } from '../types';
import { EFFORT_LABELS } from '../types';

const TESTS: { key: AdvancedTestKey; name: string; description: string }[] = [
  { key: 'tokenizer', name: '词表精准核验', description: '检查多语种词表与计数一致性' },
  { key: 'multi_needle', name: '长上下文多针推理', description: '在长上下文中定位并组合多个线索' },
  { key: 'ifbench', name: '精细多约束遵循', description: '验证格式、边界和多项约束的遵循' },
  { key: 'multi_if', name: '多轮连续修改', description: '观察连续指令下的修改保持能力' },
];
const CONTEXTS: ContextLenOption[] = ['4k', '16k', '32k', '64k', '128k'];
const statusLabel: Record<string, string> = { waiting: '等待', running: '测试中', ok: '正常', warn: '留意', bad: '异常', skipped: '已跳过' };

function resultStatus(item: AdvancedTestItem) {
  if (item.scorePct < 0) return { status: 'bad', label: '请求失败' };
  return { status: item.status, label: statusLabel[item.status] };
}

interface AdvancedViewProps { channels: Channel[]; initialChannelId: string; initialModel: string; notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void; }

export function AdvancedView({ channels, initialChannelId, initialModel, notify }: AdvancedViewProps) {
  const [channelId, setChannelId] = useState(initialChannelId || channels[0]?.id || '');
  const selectedChannel = channels.find((channel) => channel.id === channelId);
  const [model, setModel] = useState(initialModel || selectedChannel?.models[0] || '');
  const [effort, setEffort] = useState<Effort>('medium');
  const [contextLen, setContextLen] = useState<ContextLenOption>('16k');
  const [selectedTests, setSelectedTests] = useState<AdvancedTestKey[]>(['tokenizer', 'multi_needle', 'ifbench', 'multi_if']);
  const [run, setRun] = useState<AdvancedRun | null>(null);
  const [history, setHistory] = useState<AdvancedRun[]>([]);
  const [activeRunId, setActiveRunId] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [stage, setStage] = useState('');
  const [liveItems, setLiveItems] = useState<Record<string, AdvancedTestItem | 'running' | 'waiting'>>({});
  const [expanded, setExpanded] = useState<string | null>(null);
  const [rawOpen, setRawOpen] = useState<Record<string, boolean>>({});
  const sourceRef = useRef<EventSource | null>(null);

  const loadHistory = async () => { try { setHistory(await api.listAdvancedRuns()); } catch { /* optional endpoint */ } };
  useEffect(() => { void loadHistory(); return () => sourceRef.current?.close(); }, []);
  useEffect(() => { if (selectedChannel && !selectedChannel.models.includes(model)) setModel(selectedChannel.models[0] || ''); }, [selectedChannel, model]);

  const toggleTest = (key: AdvancedTestKey) => setSelectedTests((prev) => prev.includes(key) ? prev.filter((x) => x !== key) : [...prev, key]);
  const start = async () => {
    if (!channelId || !model || selectedTests.length === 0) return;
    try {
      const { runId } = await api.startAdvancedTest({ channelId, model, effort, tests: selectedTests, contextLen });
      setActiveRunId(runId);
      setRunning(true); setStage('已提交专项测试'); setRun(null);
      setLiveItems(Object.fromEntries(selectedTests.map((key) => [key, 'waiting'])));
      sourceRef.current?.close();
      sourceRef.current = api.subscribeAdvancedEvents(runId, {
        adv_stage: (payload) => setStage(payload.message || payload.stage),
        adv_item_start: ({ key }) => setLiveItems((prev) => ({ ...prev, [key]: 'running' })),
        adv_item_done: (item) => setLiveItems((prev) => ({ ...prev, [item.key]: item })),
        adv_completed: (result) => { setRun(result); setActiveRunId(null); setRunning(false); setStage('专项测试完成'); setHistory((prev) => [result, ...prev.filter((x) => x.id !== result.id)]); },
        error: ({ error }) => { setActiveRunId(null); setRunning(false); notify(error || '专项测试失败', 'warn'); },
        cancelled: ({ message }) => { setActiveRunId(null); setRunning(false); setStage(message || '已取消'); },
      });
    } catch (error) { notify((error as Error).message, 'warn'); }
  };
  const cancel = async () => { if (!activeRunId) return; try { await api.cancelAdvancedTest(activeRunId); } catch { /* stream may already be closed */ } sourceRef.current?.close(); sourceRef.current = null; setActiveRunId(null); setRunning(false); setStage('已取消'); };
  const openPast = async (id: string) => { try { setRun(await api.getAdvancedRun(id)); setRunning(false); } catch (error) { notify((error as Error).message, 'warn'); } };
  const deletePast = async (id: string) => { try { await api.deleteAdvancedRun(id); setHistory((prev) => prev.filter((item) => item.id !== id)); if (run?.id === id) setRun(null); } catch (error) { notify((error as Error).message, 'warn'); } };
  const items = run?.items || selectedTests.map((key) => liveItems[key]).filter((item): item is AdvancedTestItem => Boolean(item && item !== 'running' && item !== 'waiting'));

  return <div className="view-fade advanced-view">
    <div className="sec-bar advanced-heading"><div><div className="advanced-kicker">专项能力检查</div><h1 className="launch-h1">高级测试</h1><div className="launch-sub">按需选择一到四项专项测试，结果会保留在本地历史中。</div></div><span className="tag-m">Phase B</span></div>
    <section className="launch-console">
      <div className="console-primary">
        <label className="picker-box"><span className="picker-label">中转站</span><select value={channelId} onChange={(e) => { setChannelId(e.target.value); const ch = channels.find((x) => x.id === e.target.value); setModel(ch?.models[0] || ''); }}><option value="">选择中转站</option>{channels.map((ch) => <option key={ch.id} value={ch.id}>{ch.name}</option>)}</select></label>
        <label className="picker-box"><span className="picker-label">模型</span><select value={model} onChange={(e) => setModel(e.target.value)}><option value="">选择模型</option>{(selectedChannel?.models || []).map((item) => <option key={item} value={item}>{item}</option>)}</select></label>
        <label className="picker-box"><span className="picker-label">思考强度</span><select value={effort} onChange={(e) => setEffort(e.target.value as Effort)}>{(['off', 'low', 'medium', 'high'] as Effort[]).map((value) => <option key={value} value={value}>{EFFORT_LABELS[value] || value}</option>)}</select></label>
      </div>
      <div className="advanced-tests-grid">{TESTS.map((test) => { const checked = selectedTests.includes(test.key); return <div key={test.key} className={`advanced-test-card ${checked ? 'selected' : ''}`}><button type="button" className="advanced-test-main" onClick={() => toggleTest(test.key)}><span className={`advanced-check ${checked ? 'checked' : ''}`}>{checked ? '✓' : ''}</span><span><strong>{test.name}</strong><small>{test.description}</small></span></button>{test.key === 'multi_needle' && <div className="advanced-context"><span>上下文</span><div className="seg">{CONTEXTS.map((value) => <button key={value} className={`seg-b ${contextLen === value ? 'active' : ''}`} onClick={() => setContextLen(value)}>{value.toUpperCase()}</button>)}</div></div>}</div>; })}</div>
      <div className="advanced-actions"><span className="advanced-selection">已选 {selectedTests.length} / 4 · {stage || '准备就绪'}</span><div><button className="btn-quiet" onClick={() => setSelectedTests([])} disabled={running}>清空选择</button>{running && <button className="btn-line" onClick={() => void cancel()}>取消</button>}<button className="btn-cta" disabled={running || !channelId || !model || selectedTests.length === 0} onClick={() => void start()}>开始专项测试 →</button></div></div>
    </section>
    {running && <div className="advanced-progress">{selectedTests.map((key) => {
      const item = liveItems[key] ?? 'waiting';
      const { status, label } = typeof item === 'string' ? { status: item, label: statusLabel[item] } : resultStatus(item);
      return <span key={key} className={`advanced-live ${status}`}><i className="s-dot" />{TESTS.find((test) => test.key === key)?.name} · {label}</span>;
    })}</div>}
    {items.length > 0 && <section className="advanced-results">
      <div className="board-head"><div className="board-title"><strong>专项结果</strong><span>{run ? new Date(run.createdAt).toLocaleString() : '实时结果'}</span></div></div>
      <div className="check-board">{items.map((item) => {
        const { status, label } = resultStatus(item);
        const open = expanded === item.key;
        return <div key={item.key} className={`advanced-result ${open ? 'open' : ''}`}>
          <button className="advanced-result-row" onClick={() => setExpanded(open ? null : item.key)}>
            <span className={`status-dual ${status}`}><span className="s-dot" />{label}</span>
            <strong>{item.name}</strong>
            <span className="advanced-summary">{item.summary}</span>
            <span className="mono advanced-score">{item.scorePct < 0 ? '--' : <>{item.scorePct}% {item.secondaryMetric}</>}</span>
            <span>⌄</span>
          </button>
          {open && <div className="advanced-detail">
            <p>{item.detail}</p>
            {item.subChecks && <div className="advanced-subchecks">{item.subChecks.map((check) => <span key={check.label} className={`advanced-pill ${check.passed ? 'pass' : 'fail'}`}>{check.passed ? '✓' : '×'} {check.label}{check.detail ? ` · ${check.detail}` : ''}</span>)}</div>}
            <button className={`disclosure-btn ${rawOpen[item.key] ? 'open' : ''}`} onClick={() => setRawOpen((prev) => ({ ...prev, [item.key]: !prev[item.key] }))}>查看技术记录</button>
            {rawOpen[item.key] && <pre className="code-pre">{item.raw}</pre>}
          </div>}
        </div>;
      })}</div>
    </section>}
    <section className="advanced-history"><div className="board-head"><div className="board-title"><strong>历史专项测试</strong><span>{history.length} 条</span></div></div>{history.length === 0 ? <div className="empty-state">暂无专项测试记录</div> : <div className="cand-board">{history.map((item) => <div className="cand-row advanced-history-row" key={item.id} onClick={() => void openPast(item.id)}><div><strong>{item.channelName}</strong><span className="tag-m">{item.model}</span></div><span>{item.items.length} 项 · {item.contextLen}</span><span className="mono">{new Date(item.createdAt).toLocaleString()}</span><button className="btn-danger-quiet" onClick={(event) => { event.stopPropagation(); void deletePast(item.id); }}>删除</button></div>)}</div>}</section>
  </div>;
}
