import React, { useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import { ModalMask } from '../components/ModalMask';
import type { AdvancedRun, AdvancedTestItem, AdvancedTestKey, Channel, ContextLenOption, Effort } from '../types';
import { CONTEXT_LENGTHS, EFFORT_LABELS } from '../types';
import { PrincipleShortcut } from '../components/PrincipleShortcut';

const TESTS: { key: AdvancedTestKey; name: string; description: string; meta?: string }[] = [
  { key: 'tokenizer', name: '词表精准核验', description: '检查多语种词表与计数一致性', meta: '离线主流词表对照 · 无需官方 Key' },
  { key: 'multi_needle', name: '长上下文多针推理', description: '在长上下文中定位并组合多个线索' },
  { key: 'ifbench', name: '精细多约束遵循', description: '验证格式、边界和多项约束的遵循', meta: '3 道动态题 · 全自动逐条校验' },
  { key: 'multi_if', name: '多轮连续修改', description: '观察连续指令下的修改保持能力', meta: '3 轮连续对话 · 核验局部防误改' },
];
function highContext(value: ContextLenOption) {
  return value === '512k' || value === '1m';
}

interface PendingContext {
  length: ContextLenOption;
  retry?: { tests: AdvancedTestKey[]; run: AdvancedRun };
}
const statusLabel: Record<string, string> = { waiting: '等待', running: '测试中', ok: '正常', warn: '留意', bad: '异常', skipped: '已跳过' };

function resultStatus(item: AdvancedTestItem) {
  if (item.scorePct < 0) return { status: 'bad', label: '请求失败' };
  return { status: item.status, label: statusLabel[item.status] };
}

function HistoryOutcome({ items }: { items: AdvancedTestItem[] }) {
  const statuses = items.map((item) => resultStatus(item).status);
  const status = ['bad', 'warn', 'skipped'].find((value) => statuses.includes(value)) ?? 'ok';
  const count = statuses.filter((value) => value === status).length;
  if (!items.length) return <span className="status-dual skipped">暂无结果</span>;
  return <span className={`status-dual advanced-outcome ${status}`}>
    <span className="s-dot" />{status === 'ok' ? `${count}/${items.length}` : count} {statusLabel[status]}
  </span>;
}

function ElapsedTime() {
  const [seconds, setSeconds] = useState(0);
  useEffect(() => {
    const started = performance.now();
    const timer = window.setInterval(() => setSeconds(Math.floor((performance.now() - started) / 1000)), 1000);
    return () => window.clearInterval(timer);
  }, []);
  return <span>已用时 {seconds}s</span>;
}

interface AdvancedViewProps { channels: Channel[]; initialChannelId: string; initialModel: string; initialContextLen: ContextLenOption; notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void; }

export function AdvancedView({ channels, initialChannelId, initialModel, initialContextLen, notify }: AdvancedViewProps) {
  const [channelId, setChannelId] = useState(initialChannelId || channels[0]?.id || '');
  const selectedChannel = channels.find((channel) => channel.id === channelId);
  const [model, setModel] = useState(initialModel || selectedChannel?.models[0] || '');
  const [effort, setEffort] = useState<Effort>('medium');
  const [contextLen, setContextLen] = useState(initialContextLen);
  const [pendingContext, setPendingContext] = useState<PendingContext | null>(null);
  const [selectedTests, setSelectedTests] = useState<AdvancedTestKey[]>(() => TESTS.map((test) => test.key));
  const [run, setRun] = useState<AdvancedRun | null>(null);
  const [history, setHistory] = useState<AdvancedRun[]>([]);
  const [activeRunId, setActiveRunId] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [stage, setStage] = useState('');
  const [liveItems, setLiveItems] = useState<Record<string, AdvancedTestItem | 'running' | 'waiting'>>({});
  const [expanded, setExpanded] = useState<string | null>(null);
  const [rawOpen, setRawOpen] = useState<Record<string, boolean>>({});
  const sourceRef = useRef<EventSource | null>(null);
  const pendingHistoryId = useRef<string | null>(null);

  const loadHistory = async () => { try { setHistory(await api.listAdvancedRuns()); } catch { /* optional endpoint */ } };
  useEffect(() => { void loadHistory(); return () => sourceRef.current?.close(); }, []);
  useEffect(() => { if (selectedChannel && !selectedChannel.models.includes(model)) setModel(selectedChannel.models[0] || ''); }, [selectedChannel, model]);

  const toggleTest = (key: AdvancedTestKey) => setSelectedTests((prev) => prev.includes(key) ? prev.filter((x) => x !== key) : [...prev, key]);
  const finish = (message: string) => {
    sourceRef.current?.close();
    sourceRef.current = null;
    setActiveRunId(null);
    setRunning(false);
    setCancelling(false);
    setStage(message);
  };
  const start = async (tests = selectedTests, retryRun?: AdvancedRun | null, confirmed = false) => {
    if (running || !tests.length) return;
    const target = retryRun ? {
      channelId: retryRun.channelId,
      model: retryRun.model,
      effort: retryRun.effort,
      contextLen: tests.includes('multi_needle')
        ? CONTEXT_LENGTHS.find((value) => value === retryRun.contextLen) ?? initialContextLen
        : contextLen,
    } : { channelId, model, effort, contextLen };
    if (!channels.some((channel) => channel.id === target.channelId && channel.models.includes(target.model))) {
      notify('中转站或模型不可用，请重新选择', 'warn');
      return;
    }
    if (retryRun && tests.includes('multi_needle') && highContext(target.contextLen) && !confirmed) {
      setPendingContext({ length: target.contextLen, retry: { tests, run: retryRun } });
      return;
    }
    pendingHistoryId.current = null;
    setChannelId(target.channelId);
    setModel(target.model);
    setEffort(target.effort);
    setContextLen(target.contextLen);
    setSelectedTests(tests);
    setRunning(true);
    setStage('正在提交专项测试');
    setRun(null);
    setExpanded(null);
    setRawOpen({});
    setLiveItems({});
    try {
      const { runId } = await api.startAdvancedTest({ ...target, tests });
      setActiveRunId(runId);
      setStage('已提交专项测试');
      sourceRef.current = api.subscribeAdvancedEvents(runId, {
        adv_stage: (payload) => setStage(payload.message || payload.stage),
        adv_item_start: ({ key }) => {
          setStage('');
          setLiveItems((prev) => ({ ...prev, [key]: 'running' }));
        },
        adv_item_done: (item) => {
          setStage(`${item.name}已结束`);
          setLiveItems((prev) => ({ ...prev, [item.key]: item }));
        },
        adv_completed: (result) => {
          const statuses = result.items
            .filter(({ status }) => status === 'ok' || status === 'warn' || status === 'bad')
            .map((item) => resultStatus(item).status);
          const badCount = statuses.filter((status) => status === 'bad').length;
          const warnCount = statuses.filter((status) => status === 'warn').length;
          const message = !statuses.length ? '测试未产生有效结果'
            : badCount ? `测试结束 · ${badCount} 项失败`
            : warnCount ? `测试结束 · ${warnCount} 项留意` : '专项测试完成';
          finish(message);
          notify(message, !statuses.length || badCount || warnCount ? 'warn' : 'ok');
          setRun(result);
          setHistory((prev) => [result, ...prev.filter((item) => item.id !== result.id)]);
        },
        error: ({ error }) => { finish('专项测试失败'); notify(error || '专项测试失败', 'warn'); },
        cancelled: () => finish('测试已停止'),
      });
    } catch (error) { finish('专项测试失败'); notify((error as Error).message, 'warn'); }
  };
  const cancel = async () => {
    if (!activeRunId || cancelling) return;
    const source = sourceRef.current;
    setCancelling(true);
    try {
      const result = await api.cancelAdvancedTest(activeRunId);
      if (result.ok !== true) throw new Error('未能取消本次测试');
      if (sourceRef.current === source) finish('已取消');
    } catch (error) {
      notify(`取消失败：${(error as Error).message}`, 'warn');
      if (sourceRef.current === source) setCancelling(false);
    }
  };
  const openPast = async (id: string) => {
    pendingHistoryId.current = id;
    try {
      const past = await api.getAdvancedRun(id);
      if (pendingHistoryId.current !== id) return;
      setRun(past);
      setExpanded(null);
      setRawOpen({});
      setLiveItems({});
    } catch (error) {
      if (pendingHistoryId.current === id) notify((error as Error).message, 'warn');
    }
  };
  const deletePast = async (id: string) => {
    try {
      await api.deleteAdvancedRun(id);
      if (pendingHistoryId.current === id) pendingHistoryId.current = null;
      setHistory((prev) => prev.filter((item) => item.id !== id));
      setRun((prev) => prev?.id === id ? null : prev);
    } catch (error) { notify((error as Error).message, 'warn'); }
  };
  const items = run?.items || selectedTests.map((key) => liveItems[key]).filter((item): item is AdvancedTestItem => Boolean(item && item !== 'running' && item !== 'waiting'));
  const failedTests = items.filter((item) => resultStatus(item).status === 'bad').map((item) => item.key);
  const currentTest = TESTS.find((test) => liveItems[test.key] === 'running');
  const progress = items.length + (currentTest ? 1 : 0);
  const latest = history[0];
  const viewingPast = run && latest && run.id !== latest.id;

  return <div className="view-fade advanced-view">
    <div className="sec-bar advanced-heading"><div><div className="advanced-kicker">专项能力检查</div><h1 className="launch-h1">高级测试</h1><div className="launch-sub">按需选择一到四项专项测试，结果会保留在本地历史中。</div></div></div>
    <section className="launch-console">
      <fieldset className="console-primary" disabled={running}>
        <label className="picker-box"><span className="picker-label">中转站</span><select value={channelId} onChange={(e) => { setChannelId(e.target.value); const ch = channels.find((x) => x.id === e.target.value); setModel(ch?.models[0] || ''); }}><option value="">选择中转站</option>{channels.map((ch) => <option key={ch.id} value={ch.id}>{ch.name}</option>)}</select></label>
        <label className="picker-box"><span className="picker-label">模型</span><select value={model} onChange={(e) => setModel(e.target.value)}><option value="">选择模型</option>{(selectedChannel?.models || []).map((item) => <option key={item} value={item}>{item}</option>)}</select></label>
        <label className="picker-box"><span className="picker-label">思考强度</span><select value={effort} onChange={(e) => setEffort(e.target.value as Effort)}>{(['off', 'low', 'medium', 'high'] as Effort[]).map((value) => <option key={value} value={value}>{EFFORT_LABELS[value] || value}</option>)}</select></label>
      </fieldset>
      <div className="advanced-tests-grid">{TESTS.map((test) => {
        const checked = selectedTests.includes(test.key);
        return <div key={test.key} className={`advanced-test-card ${checked ? 'selected' : ''}`}>
          <button type="button" className="advanced-test-main" aria-pressed={checked} disabled={running} onClick={() => toggleTest(test.key)}>
            <span className={`advanced-check ${checked ? 'checked' : ''}`} aria-hidden="true">{checked ? '✓' : ''}</span>
            <span><strong>{test.name}</strong><small>{test.description}</small></span>
          </button>
          <PrincipleShortcut topic={test.key} />
          <div className="advanced-context">
            {test.key === 'multi_needle' ? <>
              <span>上下文</span>
              <div className="context-pills" role="group" aria-label="上下文长度">
                {CONTEXT_LENGTHS.map((value) => (
                  <button key={value} type="button" disabled={running} aria-pressed={contextLen === value}
                    className={`seg-b ${contextLen === value ? 'active' : ''}`}
                    onClick={() => highContext(value) ? setPendingContext({ length: value }) : setContextLen(value)}>
                    {value.toUpperCase()}
                  </button>
                ))}
              </div>
              {highContext(contextLen) && <span role="status" className="context-warning">{contextLen.toUpperCase()} 输入费用较高，预填充可能需要几分钟。</span>}
            </> : test.meta}
          </div>
        </div>;
      })}</div>
      <div className="advanced-actions">
        {running ? <span className="advanced-running">
          <span className="spin-sm" aria-hidden="true" />
          <span role="status">
            <strong>{currentTest ? `正在测试：${currentTest.name}` : stage}</strong>
            {currentTest && stage && <span className="advanced-stage">{stage}</span>}
          </span>
          <span className="nowrap">· {progress}/{selectedTests.length} · <ElapsedTime /></span>
        </span> : <span className="advanced-selection">已选 {selectedTests.length} / {TESTS.length} · {stage || '准备就绪'}</span>}
        <div>
          <button className="btn-quiet" onClick={() => setSelectedTests([])} disabled={running}>清空选择</button>
          {activeRunId && <button className="btn-line" disabled={cancelling} onClick={() => void cancel()}>{cancelling ? '取消中…' : '取消'}</button>}
          <button className="btn-cta" disabled={running || !channelId || !model || selectedTests.length === 0} onClick={() => void start()}>开始专项测试 →</button>
        </div>
      </div>
    </section>
    {pendingContext && (
      <ModalMask label="确认长上下文测试" onClose={() => setPendingContext(null)}>
        <section className="modal-panel context-confirm">
          <div className="modal-head"><strong>使用 {pendingContext.length.toUpperCase()} 上下文？</strong></div>
          <p>本次多针测试将发送约 {pendingContext.length.toUpperCase()} 个输入 Token，费用较高。预填充可能需要几分钟，期间不会收到回复。</p>
          <p>请确认模型的上下文窗口能容纳输入和输出，否则请求可能被拒绝或截断。</p>
          <div className="modal-foot">
            <button className="btn-line" onClick={() => setPendingContext(null)}>取消</button>
            <button className="btn-cta" onClick={() => {
              const { length, retry } = pendingContext;
              setPendingContext(null);
              if (retry) void start(retry.tests, retry.run, true);
              else setContextLen(length);
            }}>{pendingContext.retry ? '确认并重试' : `确认使用 ${pendingContext.length.toUpperCase()}`}</button>
          </div>
        </section>
      </ModalMask>
    )}
    {running && <div className="advanced-progress">{selectedTests.map((key) => {
      const item = liveItems[key] ?? 'waiting';
      const { status, label } = typeof item === 'string' ? { status: item, label: statusLabel[item] } : resultStatus(item);
      return <span key={key} className={`advanced-live ${status}`}><i className="s-dot" />{TESTS.find((test) => test.key === key)?.name} · {label}</span>;
    })}</div>}
    {viewingPast && <div className="history-notice">
      <span>正在查看历史记录 · <time dateTime={run.createdAt}>{new Date(run.createdAt).toLocaleString()}</time></span>
      <button className="btn-quiet" onClick={() => void openPast(latest.id)}>回到最新</button>
    </div>}
    {items.length > 0 && <section className="advanced-results">
      <div className="board-head">
        <div className="board-title"><strong>专项结果</strong>{!viewingPast && <span>{run ? <time dateTime={run.createdAt}>{new Date(run.createdAt).toLocaleString()}</time> : '实时结果'}</span>}</div>
        {failedTests.length > 0 && <button className="btn-line" disabled={running} onClick={() => void start(failedTests, run)}>重试失败项</button>}
      </div>
      <div className="check-board">{items.map((item) => {
        const { status, label } = resultStatus(item);
        const open = expanded === item.key;
        return <div key={item.key} className={`advanced-result ${open ? 'open' : ''}`}>
          <div className="principle-result-row">
            <button className="chk-row advanced-result-row" aria-expanded={open} onClick={() => setExpanded(open ? null : item.key)}>
              <span className={`status-dual ${status}`}><span className="s-dot" />{label}</span>
              <strong>{item.name}</strong>
              <span className="advanced-summary">{item.summary}</span>
              <span className="mono advanced-score">{item.scorePct < 0 ? '--' : <>{item.scorePct}%
                {item.secondaryMetric && <span className="advanced-pill">{item.secondaryMetric}</span>}
              </>}</span>
              <span className="advanced-chevron" aria-hidden="true">⌄</span>
            </button>
            <PrincipleShortcut topic={item.key} />
          </div>
          {open && <div className="advanced-detail">
            <p>{item.detail}</p>
            {item.subChecks && <div className="advanced-subchecks">{item.subChecks.map((check) => <span key={check.label} className={`advanced-pill ${check.passed ? 'pass' : 'fail'}`}>{check.passed ? '✓' : '×'} {check.label}{check.detail ? ` · ${check.detail}` : ''}</span>)}</div>}
            <button className={`disclosure-btn ${rawOpen[item.key] ? 'open' : ''}`} onClick={() => setRawOpen((prev) => ({ ...prev, [item.key]: !prev[item.key] }))}>查看技术记录</button>
            {rawOpen[item.key] && <pre className="code-pre">{item.raw}</pre>}
          </div>}
        </div>;
      })}</div>
    </section>}
    <section className="advanced-history">
      <div className="board-head"><div className="board-title"><strong>历史专项测试</strong><span>{history.length} 条</span></div></div>
      {history.length === 0 ? <div className="empty-state">暂无专项测试记录</div> : <div className="cand-board">{history.map((item) => {
        const active = run?.id === item.id;
        return <div className={`cand-row advanced-history-row ${active ? 'active' : ''}`} key={item.id}>
          <button className="advanced-history-main" aria-current={active} disabled={running} onClick={() => void openPast(item.id)}>
            <span className="advanced-target"><strong title={item.channelName}>{item.channelName}</strong><span className="tag-m" title={item.model}>{item.model}</span></span>
            <HistoryOutcome items={item.items} />
            <span className="advanced-config">{item.items.length} 项{item.selectedTests?.includes('multi_needle') && item.contextLen && ` · ${item.contextLen}`}</span>
            <time className="mono" dateTime={item.createdAt}>{new Date(item.createdAt).toLocaleString()}</time>
          </button>
          <button className="btn-danger-quiet" onClick={() => void deletePast(item.id)}>删除</button>
        </div>;
      })}</div>}
    </section>
  </div>;
}
