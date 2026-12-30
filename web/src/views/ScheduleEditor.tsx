import { useEffect, useState } from 'react';
import { api } from '../api/client';
import { CONTEXT_LENGTHS, EFFORT_LABELS } from '../types';
import type { AdvancedTestKey, AlertConfig, Channel, ContextLenOption, Effort, RefModel, Schedule, ScheduleInput, ScheduleTarget } from '../types';
import { ASTRA, astraTests, matchTargetModel } from '../utils/targetModel';

const peaks = ['09:00', '14:00', '21:00'];
const modes = { interval: '固定间隔', daily: '每日固定时段', cron: 'Cron 表达式' };
const presets = { '每小时': '0 * * * *', '工作日早九点': '0 9 * * 1-5', '早中晚高峰': '0 9,14,21 * * *' };
const destinations = { webhook: '通用 Webhook', feishu: '飞书机器人', telegram: 'Telegram', bark: 'Bark' };
const labels = { tokenizer: '词表', multi_needle: '长上下文多针', ifbench: '精细多约束', multi_if: '多轮修改', knowledge_cutoff: '知识时效', native_audio: '原生音频' };
const emptyTarget: ScheduleTarget = { channelId: '', channelName: '', model: '', expectedModel: '' };
const defaults: ScheduleInput = {
  name: '', targets: [emptyTarget], enabled: true, scheduleMode: 'interval', intervalMinutes: 30, maxRuns: 0, dailyTimes: peaks, cronExpr: presets['工作日早九点'],
  effort: 'medium', fpRounds: 1, fpForceLow: true, tokenizer: false, checkHealth: true, checkTools: false, advancedTests: [], contextLength: '256k',
  alertConfig: { enabled: false, onDrift: true, onError: true, onBadHealth: true, consecutiveFailures: 1, channel: 'webhook', url: '', secret: '', botToken: '', chatId: '' },
};

export function checksSummary(plan: Schedule) {
  return [`思考${EFFORT_LABELS[plan.effort]}`, plan.fpRounds > 0 && `指纹 ${plan.fpRounds} 轮${plan.fpForceLow ? '（低）' : ''}`,
    plan.fpRounds > 0 && plan.tokenizer && '分词器', plan.checkHealth && '基础体检', plan.checkTools && '插件与格式',
    ...(plan.advancedTests || []).map(key => key === 'multi_needle' ? `多针 ${plan.contextLength.toUpperCase()}` : labels[key])].filter(Boolean).join(' · ');
}

function Alerts({ value, name, change }: { value: AlertConfig; name: string; change: (config: AlertConfig) => void }) {
  const [testing, setTesting] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; message: string }>();
  function patch(fields: Partial<AlertConfig>) {
    setFeedback(undefined);
    change({ ...value, ...fields });
  }
  async function test() {
    setTesting(true);
    setFeedback(undefined);
    try { setFeedback(await api.testAlert(value, name)); }
    catch (error) { setFeedback({ ok: false, message: (error as Error).message }); }
    finally { setTesting(false); }
  }
  return <section>
    <h3>异常告警推送</h3>
    <label className="chk"><input type="checkbox" checked={value.enabled} onChange={event => patch({ enabled: event.target.checked })} />启用告警</label>
    {value.enabled && <fieldset disabled={testing}>
      <div className="plan-options">
        {([['onDrift', '模型漂移'], ['onError', '异常失败'], ['onBadHealth', '基础体检异常']] as const).map(([field, label]) =>
          <label key={field} className="chk"><input type="checkbox" checked={value[field]} onChange={event => patch({ [field]: event.target.checked })} />{label}</label>)}
        <label>连续失败阈值<input className="input" type="number" min={1} required value={value.consecutiveFailures || ''} onChange={event => patch({ consecutiveFailures: Number(event.target.value) })} /></label>
      </div>
      <div className="plan-fields">
        <label>推送渠道<select className="select" value={value.channel} onChange={event => patch({ channel: event.target.value as AlertConfig['channel'], url: '', secret: '', botToken: '', chatId: '' })}>
          {Object.entries(destinations).map(([key, text]) => <option key={key} value={key}>{text}</option>)}
        </select></label>
        {value.channel === 'telegram' ? <>
          <label>Bot Token<input className="input" type="password" autoComplete="off" required value={value.botToken} onChange={event => patch({ botToken: event.target.value.trim() })} /></label>
          <label>Chat ID<input className="input" required value={value.chatId} onChange={event => patch({ chatId: event.target.value.trim() })} /></label>
        </> : <>
          <label>推送 URL<input className="input" type="password" autoComplete="off" placeholder="https://…" required value={value.url} onChange={event => patch({ url: event.target.value.trim() })} /></label>
          {value.channel === 'feishu' && <label>签名密钥（可选）<input className="input" type="password" autoComplete="off" value={value.secret} onChange={event => patch({ secret: event.target.value })} /></label>}
        </>}
      </div>
      <div className="plan-options"><button type="button" className="btn-line" onClick={test}>{testing ? '发送中…' : '发送测试告警'}</button>
        {feedback && <span role="status" className={feedback.ok ? 'plan-success' : 'timeline-error'}>{feedback.message}</span>}
      </div>
    </fieldset>}
  </section>;
}

interface EditorProps {
  channels: Channel[];
  refModels: RefModel[];
  plan?: Schedule;
  onCancel: () => void;
  onSave: (plan: Schedule) => void;
}

export function ScheduleEditor({ channels, refModels, plan, onCancel, onSave }: EditorProps) {
  const references = refModels.some(item => item.id === ASTRA) ? refModels : [{ id: ASTRA, displayName: 'GPT 6.3 Astra', family: '', familyName: '' }, ...refModels];
  const [form, setForm] = useState<ScheduleInput>(() => plan ? {
    ...plan, scheduleMode: plan.scheduleMode || 'interval', intervalMinutes: plan.intervalMinutes || 30,
    dailyTimes: plan.dailyTimes?.length ? plan.dailyTimes : peaks, cronExpr: plan.cronExpr || defaults.cronExpr,
    advancedTests: plan.advancedTests || [], contextLength: plan.contextLength || '256k',
    alertConfig: plan.alertConfig?.channel ? plan.alertConfig : defaults.alertConfig,
    targets: plan.targets.map(target => ({ ...target, expectedModel: target.expectedModel || matchTargetModel(target.model, references) })),
  } : defaults);
  const [preview, setPreview] = useState<Awaited<ReturnType<typeof api.previewSchedule>>>();
  const [saving, setSaving] = useState(false);
  const [problem, setProblem] = useState('');
  const { scheduleMode, intervalMinutes, dailyTimes, cronExpr, targets, advancedTests } = form;
  const astra = targets.some(target => target.expectedModel === ASTRA);
  function patch(fields: Partial<ScheduleInput>) { setForm(current => ({ ...current, ...fields })); }
  useEffect(() => {
    let active = true;
    setPreview(undefined);
    const timer = window.setTimeout(async () => {
      try {
        const result = await api.previewSchedule({ scheduleMode, intervalMinutes, dailyTimes, cronExpr });
        if (active) setPreview(result);
      } catch (error) {
        if (active) setPreview({ valid: false, nextRuns: [], error: (error as Error).message });
      }
    }, 230);
    return () => { active = false; window.clearTimeout(timer); };
  }, [scheduleMode, intervalMinutes, dailyTimes, cronExpr]);
  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (saving || !preview?.valid) return;
    if (advancedTests.includes('multi_needle') && ['512k', '1m'].includes(form.contextLength) &&
      !window.confirm(`每次巡检将为每个目标发送约 ${form.contextLength.toUpperCase()} 词元的长上下文，可能产生较高费用。确认保存？`)) return;
    setSaving(true);
    setProblem('');
    const input = { ...form, advancedTests: advancedTests.filter(key => astra || !astraTests.includes(key)) };
    try { onSave(plan ? await api.updateSchedule(plan.id, input) : await api.createSchedule(input)); }
    catch (error) { setProblem((error as Error).message); setSaving(false); }
  }
  const testChoice = (key: AdvancedTestKey) => <label key={key} className="chk">
    <input type="checkbox" checked={advancedTests.includes(key)} onChange={event => patch({ advancedTests: event.target.checked ? [...advancedTests, key] : advancedTests.filter(item => item !== key) })} />{labels[key]}
  </label>;
  return <form className="schedule-form launch-console" onSubmit={submit}>
    <div className="sec-bar"><strong>{plan ? '编辑巡检计划' : '新建巡检计划'}</strong><button type="button" className="btn-quiet" onClick={onCancel}>关闭</button></div>
    <section>
      <h3>计划与巡检目标</h3>
      <label>计划名称<input autoFocus required className="input" placeholder="例如：生产池晚间巡检" value={form.name} onChange={event => patch({ name: event.target.value })} /></label>
      {targets.map((target, index) => {
        const models = channels.find(item => item.id === target.channelId)?.models || [];
        const update = (fields: Partial<ScheduleTarget>) => patch({ targets: targets.map((item, position) => position === index ? { ...item, ...fields } : item) });
        const auto = matchTargetModel(target.model, references);
        return <div className="plan-target plan-fields" key={index}>
          <label>中转站<select required className="select" value={target.channelId} onChange={event => {
            const channel = channels.find(item => item.id === event.target.value);
            const model = channel?.models?.[0] || '';
            update({ channelId: channel?.id || '', channelName: channel?.name || '', model, expectedModel: matchTargetModel(model, references) });
          }}><option value="">选择中转站</option>{channels.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
          <label>模型<select required className="select" value={target.model} onChange={event => update({ model: event.target.value, expectedModel: matchTargetModel(event.target.value, references) })}>
            <option value="">选择模型</option>{[...new Set([...models, target.model].filter(Boolean))].map(model => <option key={model}>{model}</option>)}
          </select></label>
          <label>目标模型<select className="select" value={target.expectedModel} onChange={event => update({ expectedModel: event.target.value })}>
            <option value="" disabled={!!auto}>按历史基线判断</option>
            {target.expectedModel && !references.some(item => item.id === target.expectedModel) && <option>{target.expectedModel}</option>}
            {references.map(item => <option key={item.id} value={item.id}>{item.displayName || item.id}{item.id === auto ? '（自动识别）' : ''}</option>)}
          </select></label>
          <button type="button" className="btn-danger-quiet" aria-label={`删除目标 ${index + 1}`} disabled={targets.length === 1} onClick={() => patch({ targets: targets.filter((_, position) => position !== index) })}>删除</button>
        </div>;
      })}
      <button type="button" className="btn-line" onClick={() => patch({ targets: [...targets, emptyTarget] })}>+ 添加目标</button>
    </section>
    <section>
      <h3>定时调度规则</h3>
      <div className="plan-segments">{(Object.keys(modes) as ScheduleInput['scheduleMode'][]).map(mode =>
        <button key={mode} type="button" className={`seg-b ${mode === scheduleMode ? 'active' : ''}`} aria-pressed={mode === scheduleMode} onClick={() => patch({ scheduleMode: mode })}>{modes[mode]}</button>)}</div>
      {scheduleMode === 'interval' ? <div className="plan-fields">
        <label>间隔（分钟）<input required type="number" className="input" min={1} max={1440} value={intervalMinutes || ''} onChange={event => patch({ intervalMinutes: Number(event.target.value) })} /></label>
        <label>总次数（0 为持续运行）<input required type="number" className="input" min={0} value={form.maxRuns} onChange={event => patch({ maxRuns: Number(event.target.value) })} /></label>
      </div> : scheduleMode === 'daily' ? <>
        <div className="plan-options">{dailyTimes.map((slot, index) => <span key={index} className="plan-slot">
          <input type="time" required aria-label={`执行时间 ${index + 1}`} className="input" value={slot} onChange={event => patch({ dailyTimes: dailyTimes.map((item, position) => position === index ? event.target.value : item) })} />
          <button type="button" className="btn-quiet" disabled={dailyTimes.length === 1} aria-label={`删除时间 ${index + 1}`} onClick={() => patch({ dailyTimes: dailyTimes.filter((_, position) => position !== index) })}>×</button>
        </span>)}<button type="button" className="btn-line" onClick={() => patch({ dailyTimes: [...dailyTimes, ''] })}>+ 添加时间</button></div>
        <button type="button" className="btn-quiet" onClick={() => patch({ dailyTimes: peaks })}>早中晚高峰 · 09:00 / 14:00 / 21:00</button>
      </> : <>
        <label>Cron（分 时 日 月 星期）<input required className="input mono" value={cronExpr} onChange={event => patch({ cronExpr: event.target.value })} /></label>
        <div className="schedule-presets">{Object.entries(presets).map(([name, rule]) => <button key={name} type="button" className="btn-line" aria-pressed={rule === cronExpr} onClick={() => patch({ cronExpr: rule })}>{name}</button>)}</div>
      </>}
      <div className="plan-preview plan-options" aria-live="polite"><strong>接下来 3 次执行时间</strong>
        {!preview ? '计算中…' : preview.error ? <span className="timeline-error">{preview.error}</span> : preview.nextRuns.map(at => <time className="mono" dateTime={at} key={at}>{at.slice(0, 16).replace('T', ' ')}</time>)}
        <small>服务器当地时间</small>
      </div>
    </section>
    <section>
      <h3>检测内容配置</h3>
      <div className="plan-fields">
        <label>思考强度<select className="select" value={form.effort} onChange={event => patch({ effort: event.target.value as Effort })}>{Object.entries(EFFORT_LABELS).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>
        <label>指纹轮数<select className="select" value={form.fpRounds} onChange={event => patch({ fpRounds: Number(event.target.value) })}>{[0, 1, 2, 3].map(value => <option value={value} key={value}>{value ? `${value} 轮` : '关'}</option>)}</select></label>
      </div>
      <div className="plan-options">{([['fpForceLow', '指纹低思考'], ['tokenizer', '分词器核验'], ['checkHealth', '基础体检'], ['checkTools', '插件与格式']] as const).map(([key, label]) =>
        <label className="chk" key={key}><input type="checkbox" disabled={!form.fpRounds && (key === 'fpForceLow' || key === 'tokenizer')} checked={form[key]} onChange={event => patch({ [key]: event.target.checked })} />{label}</label>)}</div>
      <div className="plan-options"><strong>高级专项</strong>{(Object.keys(labels) as AdvancedTestKey[]).filter(key => !astraTests.includes(key)).map(testChoice)}
        {advancedTests.includes('multi_needle') && <label>上下文长度<select className="select" value={form.contextLength} onChange={event => patch({ contextLength: event.target.value as ContextLenOption })}>{CONTEXT_LENGTHS.map(value => <option key={value} value={value}>{value.toUpperCase()}</option>)}</select></label>}
      </div>
      {astra && <div className="plan-options"><strong>6.3 Astra 专属</strong>{astraTests.map(testChoice)}</div>}
    </section>
    <Alerts value={form.alertConfig} change={alertConfig => patch({ alertConfig })} name={form.name} />
    <div className="modal-foot">{problem && <span role="alert" className="timeline-error">{problem}</span>}
      <label className="chk"><input type="checkbox" checked={form.enabled} onChange={event => patch({ enabled: event.target.checked })} />启用计划</label>
      <button type="button" className="btn-quiet" onClick={onCancel}>取消</button><button className="btn-cta" disabled={saving || !preview?.valid}>保存计划</button>
    </div>
  </form>;
}
