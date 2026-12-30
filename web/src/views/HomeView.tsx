import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { AdvancedTestKey, AuditOptions, RecordSummary, AuditStage, Channel, ContextLenOption, DrawPool, DrawPromptMode, Effort, HealthCheckItem, LibraryInfo, PelicanMode, ProxyConfig, RefModel } from '../types';
import { formatTps, verdictLabel } from '../utils/audit';
import { AuditProgress } from '../components/AuditProgress';
import { TargetModelPicker } from '../components/TargetModelPicker';
import { ASTRA, astraTests, OTHER_MODEL } from '../utils/targetModel';
import { PrincipleShortcut } from '../components/PrincipleShortcut';
import { PROTO_INFO } from '../types';
import {
  calcComposite,
  formatTimeShort,
  getAuthPct,
  tierBarCol,
  tierTextCls,
  tpsTier,
  ttftTier,
} from '../utils/smartPaste';
import { BrandIcon, HeroAmbientCanvas, PixelRainCanvas } from '../components/Icons';

export interface LiveSampleState {
  index: number;
  state: string;
  prompt: string;
  text: string;
  count: number;
  expected: number;
  error?: string;
}

interface HomeViewProps {
  channels: Channel[];
  records: RecordSummary[];
  selectedChannelId: string;
  selectedModel: string;
  target: { id: string; automatic: boolean };
  opts: AuditOptions;
  isRunning: boolean;
  elapsedSec: number;
  liveSamples: LiveSampleState[];
  stage: AuditStage;
  liveHealthChecks: HealthCheckItem[];
  liveStatusText: string;
  library: LibraryInfo;
  proxy: ProxyConfig;
  refModels: RefModel[];
  drawPool: DrawPool;
  onSelectChannel: (id: string) => void;
  onSelectModel: (model: string) => void;
  onSelectTarget: (id: string) => void;
  onChangeOpts: (patch: Partial<AuditOptions>) => void;
  onStartAudit: () => void;
  onCancelAudit: () => void;
  onOpenReport: (rec: RecordSummary) => void;
  onQuickRetest: (chId: string, model: string) => void;
  onOpenAddSupplier: () => void;
  onOpenSettings: () => void;
}

interface ReelState {
  track: string[];
  index: number;
  spinning: boolean;
  settled: boolean;
  instant: boolean;
}

function pickDifferent(pool: string[], current?: string): string {
  if (!pool.length) return '';
  if (pool.length === 1) return pool[0];
  for (let i = 0; i < 6; i++) {
    const pick = pool[Math.floor(Math.random() * pool.length)];
    if (pick !== current) return pick;
  }
  const idx = pool.indexOf(current || '');
  return pool[(idx + 1) % pool.length];
}

function buildReelTrack(pool: string[], startItem: string, targetItem: string, steps: number): string[] {
  const track: string[] = [startItem || targetItem];
  for (let i = 1; i < steps; i++) {
    track.push(pickDifferent(pool, track[i - 1]));
  }
  track.push(targetItem);
  return track;
}

function splitPromptTitle(title: string | undefined, pool: DrawPool): [string, string, string] | null {
  if (!title) return null;
  const commaIdx = title.lastIndexOf('，');
  if (commaIdx <= 0) return null;
  const left = title.slice(0, commaIdx);
  const scn = title.slice(commaIdx + 1);
  if (!scn) return null;
  for (const sub of pool.subjects) {
    if (left.startsWith(sub) && left.length > sub.length) {
      return [sub, left.slice(sub.length), scn];
    }
  }
  return null;
}

export function HomeView({
  channels,
  records,
  selectedChannelId,
  selectedModel,
  target,
  opts,
  isRunning,
  elapsedSec,
  liveSamples,
  stage,
  liveHealthChecks,
  liveStatusText,
  library,
  proxy,
  refModels,
  drawPool,
  onSelectChannel,
  onSelectModel,
  onSelectTarget,
  onChangeOpts,
  onStartAudit,
  onCancelAudit,
  onOpenReport,
  onQuickRetest,
  onOpenAddSupplier,
  onOpenSettings,
}: HomeViewProps) {
  const [rankDim, setRankDim] = useState<'composite' | 'fp' | 'ttft' | 'tps'>('composite');

  const initialTuple = useMemo<[string, string, string]>(() => {
    const parsed = splitPromptTitle(opts.drawPromptTitle, drawPool);
    if (parsed) return parsed;
    return [
      drawPool.subjects[0] || '小狐狸',
      drawPool.actions[0] || '骑恐龙',
      drawPool.scenes[0] || '晨雾山谷',
    ];
  }, []); // initial only

  const [reels, setReels] = useState<[ReelState, ReelState, ReelState]>(() => [
    { track: [initialTuple[0]], index: 0, spinning: false, settled: false, instant: true },
    { track: [initialTuple[1]], index: 0, spinning: false, settled: false, instant: true },
    { track: [initialTuple[2]], index: 0, spinning: false, settled: false, instant: true },
  ]);
  const rollCleanupRef = useRef<() => void>(() => {});

  const clearRollTimers = useCallback(() => {
    rollCleanupRef.current();
    rollCleanupRef.current = () => {};
  }, []);

  useEffect(() => clearRollTimers, [clearRollTimers]);

  const triggerRoll = useCallback(
    (forceMode = true) => {
      const subjects = drawPool.subjects.length ? drawPool.subjects : ['小狐狸', '水豚', '黑猫'];
      const actions = drawPool.actions.length ? drawPool.actions : ['骑恐龙', '乘热气球', '划独木舟'];
      const scenes = drawPool.scenes.length ? drawPool.scenes : ['晨雾山谷', '日出湖面', '星海云端'];

      clearRollTimers();

      let curVals: [string, string, string] = [subjects[0], actions[0], scenes[0]];
      setReels((prev) => {
        curVals = [
          prev[0].track[prev[0].index] || prev[0].track[0] || subjects[0],
          prev[1].track[prev[1].index] || prev[1].track[0] || actions[0],
          prev[2].track[prev[2].index] || prev[2].track[0] || scenes[0],
        ];
        return prev;
      });

      const nextSub = pickDifferent(subjects, curVals[0]);
      const nextAct = pickDifferent(actions, curVals[1]);
      const nextScn = pickDifferent(scenes, curVals[2]);
      const nextTitle = `${nextSub}${nextAct}，${nextScn}`;

      onChangeOpts({
        ...(forceMode ? { drawPromptMode: 'random' as DrawPromptMode } : {}),
        drawPromptTitle: nextTitle,
      });

      const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
      if (reduced) {
        setReels([
          { track: [nextSub], index: 0, spinning: false, settled: true, instant: true },
          { track: [nextAct], index: 0, spinning: false, settled: true, instant: true },
          { track: [nextScn], index: 0, spinning: false, settled: true, instant: true },
        ]);
        const t = window.setTimeout(() => {
          setReels([
            { track: [nextSub], index: 0, spinning: false, settled: false, instant: true },
            { track: [nextAct], index: 0, spinning: false, settled: false, instant: true },
            { track: [nextScn], index: 0, spinning: false, settled: false, instant: true },
          ]);
        }, 420);
        rollCleanupRef.current = () => window.clearTimeout(t);
        return;
      }

      const tracks: [string[], string[], string[]] = [
        buildReelTrack(subjects, curVals[0], nextSub, 6),
        buildReelTrack(actions, curVals[1], nextAct, 8),
        buildReelTrack(scenes, curVals[2], nextScn, 10),
      ];

      setReels([
        { track: tracks[0], index: 0, spinning: false, settled: false, instant: true },
        { track: tracks[1], index: 0, spinning: false, settled: false, instant: true },
        { track: tracks[2], index: 0, spinning: false, settled: false, instant: true },
      ]);

      let raf1 = 0;
      let raf2 = 0;
      let tickId = 0;
      const timeouts: number[] = [];

      raf1 = requestAnimationFrame(() => {
        raf2 = requestAnimationFrame(() => {
          setReels([
            { track: tracks[0], index: 1, spinning: true, settled: false, instant: false },
            { track: tracks[1], index: 1, spinning: true, settled: false, instant: false },
            { track: tracks[2], index: 1, spinning: true, settled: false, instant: false },
          ]);

          tickId = window.setInterval(() => {
            setReels((prev) =>
              prev.map((r) => {
                if (!r.spinning) return r;
                const nextIdx = Math.min(r.track.length - 2, r.index + 1);
                return nextIdx === r.index ? r : { ...r, index: nextIdx };
              }) as [ReelState, ReelState, ReelState]
            );
          }, 82);

          const lockDelays = [520, 740, 960];
          lockDelays.forEach((delay, reelIdx) => {
            timeouts.push(
              window.setTimeout(() => {
                setReels((prev) =>
                  prev.map((r, idx) =>
                    idx === reelIdx
                      ? { ...r, index: r.track.length - 1, spinning: false, settled: true, instant: false }
                      : r
                  ) as [ReelState, ReelState, ReelState]
                );
              }, delay)
            );
          });

          timeouts.push(
            window.setTimeout(() => {
              window.clearInterval(tickId);
              setReels([
                { track: [nextSub], index: 0, spinning: false, settled: false, instant: true },
                { track: [nextAct], index: 0, spinning: false, settled: false, instant: true },
                { track: [nextScn], index: 0, spinning: false, settled: false, instant: true },
              ]);
            }, 1420)
          );
        });
      });

      rollCleanupRef.current = () => {
        cancelAnimationFrame(raf1);
        cancelAnimationFrame(raf2);
        if (tickId) window.clearInterval(tickId);
        timeouts.forEach((id) => window.clearTimeout(id));
      };
    },
    [drawPool, onChangeOpts, clearRollTimers]
  );

  // Ensure random mode always has a visible rolled prompt ready before clicking「立即检测」
  useEffect(() => {
    if (opts.pelicanMode !== 'off' && opts.drawPromptMode === 'random' && !opts.drawPromptTitle) {
      triggerRoll(false);
    }
  }, [opts.pelicanMode, opts.drawPromptMode, opts.drawPromptTitle, triggerRoll]);

  // Keep reels synced if opts.drawPromptTitle is updated externally (e.g. pool load)
  useEffect(() => {
    if (!opts.drawPromptTitle) return;
    const parsed = splitPromptTitle(opts.drawPromptTitle, drawPool);
    if (!parsed) return;
    setReels((prev) => {
      if (prev.some((r) => r.spinning || r.settled)) return prev;
      if (
        prev[0].track[prev[0].index] === parsed[0] &&
        prev[1].track[prev[1].index] === parsed[1] &&
        prev[2].track[prev[2].index] === parsed[2]
      ) {
        return prev;
      }
      return [
        { track: [parsed[0]], index: 0, spinning: false, settled: false, instant: true },
        { track: [parsed[1]], index: 0, spinning: false, settled: false, instant: true },
        { track: [parsed[2]], index: 0, spinning: false, settled: false, instant: true },
      ];
    });
  }, [opts.drawPromptTitle, drawPool]);

  const curCh = channels.find((c) => c.id === selectedChannelId) || channels[0];
  const models = curCh?.models || [];
  const unlisted = target.id === OTHER_MODEL;
  const fpRounds = unlisted ? 0 : opts.fpRounds;

  const ranked = useMemo(() => {
    const seen = new Set<string>();
    const latest: RecordSummary[] = [];
    for (const r of records) {
      if (!seen.has(r.channelId)) {
        seen.add(r.channelId);
        latest.push(r);
      }
    }
    const items = latest.map((r) => ({ r, comp: calcComposite(r), auth: getAuthPct(r) }));
    if (rankDim === 'composite') items.sort((a, b) => b.comp - a.comp);
    else if (rankDim === 'fp') items.sort((a, b) => b.auth - a.auth);
    else if (rankDim === 'ttft') items.sort((a, b) => a.r.ttftText - b.r.ttftText);
    else items.sort((a, b) => b.r.tps - a.r.tps);
    return items;
  }, [records, rankDim]);

  const maxTps = Math.max(...ranked.map((x) => x.r.tps), 100);
  const maxTtft = Math.max(...ranked.map((x) => x.r.ttftText), 1.5);

  return (
    <div className="view-fade">
      <div className="launch-hero">
        <HeroAmbientCanvas />
        <div className="launch-kicker">
          <span className="live-dot" />
          <span>本地直连 · 无需公网暴露 · 零人机验证</span>
        </div>
        <h1 className="launch-h1">选定中转站，核验模型一致性与速度</h1>
        <div className="launch-sub">比对模型指纹，查看首字延迟、输出速度、基础能力与绘图表现。</div>

        <div className="launch-console">
          <div className="console-primary">
            <div className="picker-box" data-tip="选择要检测的已保存中转站">
              <span className="picker-label">中转站</span>
              {curCh && <BrandIcon brand={curCh.brand || curCh.models[0] || curCh.name} size={16} />}
              <select
                value={curCh?.id || ''}
                onChange={(e) => onSelectChannel(e.target.value)}
                disabled={!channels.length || isRunning}
              >
                {channels.length ? (
                  channels.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name} ({PROTO_INFO[c.proto].label})
                    </option>
                  ))
                ) : (
                  <option value="">请先添加中转站…</option>
                )}
              </select>
            </div>

            <div className="picker-box" data-tip="选择要实测的模型 ID">
              <span className="picker-label">模型</span>
              {curCh && (
                <BrandIcon
                  model={selectedModel}
                  brand={curCh.brand}
                  size={15}
                />
              )}
              <select
                className="mono"
                title={selectedModel}
                value={selectedModel}
                onChange={(e) => onSelectModel(e.target.value)}
                disabled={!channels.length || isRunning}
              >
                {!models.includes(selectedModel) && <option value={selectedModel}>{selectedModel || '请选择模型 ID'}</option>}
                {models.map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
            </div>

            <button
              className="btn-cta lg"
              disabled={isRunning || !channels.length || !selectedModel.trim() || !target.id}
              onClick={onStartAudit}
              data-tip="向选定中转站发起纯 HTTP 直连检测，完成后自动打开独立报告"
            >
              {isRunning ? (
                <>
                  <span className="spin-sm" /> 检测中…
                </>
              ) : (
                <>
                  立即检测
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
                    <line x1="5" y1="12" x2="19" y2="12" />
                    <polyline points="12 5 19 12 12 19" />
                  </svg>
                </>
              )}
            </button>
          </div>

          <TargetModelPicker
            key={`${selectedChannelId}/${selectedModel}`}
            models={refModels}
            target={target}
            disabled={isRunning || !selectedModel.trim()}
            hasGateway={!!selectedModel.trim()}
            onSelect={onSelectTarget}
          />

          <div className="console-params">
            <div className="param-group">
              <div style={{ display: 'inline-flex', alignItems: 'center' }}>
                <span className="micro-k">思考强度</span>
                <div className="seg">
                  {([
                    ['default', '默认'],
                    ['off', '关'],
                    ['low', '低'],
                    ['medium', '中'],
                    ['high', '高'],
                    ['xhigh', '极高'],
                  ] as Array<[Effort, string]>).map(([val, lbl]) => (
                    <button
                      key={val}
                      className={`seg-b ${opts.effort === val ? 'active' : ''}`}
                      onClick={() => onChangeOpts({ effort: val })}
                    >
                      {lbl}
                    </button>
                  ))}
                </div>
              </div>

              <div style={{ display: 'inline-flex', alignItems: 'center' }}>
                <span className="micro-k">指纹 <PrincipleShortcut topic="fingerprint" /></span>
                <div className="seg">
                  {[0, 1, 2, 3].map((n) => (
                    <button
                      key={n}
                      className={`seg-b ${fpRounds === n ? 'active' : ''}`}
                      disabled={unlisted}
                      onClick={() => onChangeOpts({ fpRounds: n })}
                      data-tip={n === 0 ? '跳过模型指纹检测' : n === 3 ? '推荐 3 轮校准置信度' : `${n} 轮部分排行`}
                    >
                      {n === 0 ? '关闭' : `${n}轮`}
                    </button>
                  ))}
                </div>
              </div>

              <div style={{ display: 'inline-flex', alignItems: 'center' }}>
                <span className="micro-k">绘图</span>
                <div className="seg">
                  {([
                    ['off', '关'],
                    ['2d', '2D 动画'],
                    ['3d', '3D'],
                    ['both', '2D+3D'],
                  ] as Array<[PelicanMode, string]>).map(([val, lbl]) => (
                    <button
                      key={val}
                      className={`seg-b ${opts.pelicanMode === val ? 'active' : ''}`}
                      onClick={() => onChangeOpts({ pelicanMode: val })}
                      data-tip={val === '2d' ? '生成精致的动态 SVG 插画（支持重播动画与看源码）' : val === '3d' ? '生成可拖拽旋转的 3D 交互场景' : val === 'both' ? '同时生成 2D 动画与 3D 场景' : '关闭绘图测试'}
                    >
                      {lbl}
                    </button>
                  ))}
                </div>
              </div>

              {opts.pelicanMode !== 'off' && (
                <div className="prompt-options">
                  <span className="micro-k">命题</span>
                  <div className="seg">
                    {([
                      ['random', '🎲 随机命题'],
                      ['pelican', '经典鹈鹕'],
                    ] as Array<[DrawPromptMode, string]>).map(([val, lbl]) => (
                      <button
                        key={val}
                        className={`seg-b ${opts.drawPromptMode === val ? 'active' : ''}`}
                        onClick={() => {
                          if (val === 'random') {
                            triggerRoll(true);
                          } else {
                            clearRollTimers();
                            onChangeOpts({ drawPromptMode: 'pelican', drawPromptTitle: '' });
                          }
                        }}
                        data-tip={val === 'random' ? '每次从 7,776 种「主角×载具×场景」组合随机出题，点击可再滚一题' : '固定使用经典「鹈鹕骑自行车」测试'}
                      >
                        {lbl}
                      </button>
                    ))}
                  </div>
                </div>
              )}
            </div>

            <div className="param-group">
              <label className="chk" data-tip="指纹采样默认固定低/关思考，避免高推理干扰第一反应分布">
                <input
                  type="checkbox"
                  checked={!unlisted && opts.fpForceLow}
                  disabled={unlisted}
                  onChange={(e) => onChangeOpts({ fpForceLow: e.target.checked })}
                />
                指纹低思考
              </label>
              <label className="chk" data-tip="发送一段短文本，核对计费字数是否正常">
                <input
                  type="checkbox"
                  checked={!unlisted && opts.tokenizer}
                  disabled={unlisted}
                  onChange={(e) => onChangeOpts({ tokenizer: e.target.checked })}
                />
                分词器核验
                <PrincipleShortcut topic="tokenizer" />
              </label>
              <label className="chk">
                <input
                  type="checkbox"
                  checked={opts.checkHealth}
                  disabled={isRunning}
                  onChange={(event) => onChangeOpts({ checkHealth: event.target.checked })}
                />
                基础体检（规范 / 参数 / 设定 / 重复加速）
                <PrincipleShortcut topic="protocol" />
              </label>
              <label className="chk">
                <input
                  type="checkbox"
                  checked={opts.checkTools}
                  disabled={isRunning}
                  onChange={(event) => onChangeOpts({ checkTools: event.target.checked })}
                />
                插件与格式能力
                <PrincipleShortcut topic="tools" />
              </label>
            </div>
          </div>

          <div className="advanced-inline-strip" aria-label="高级专项">
            {([
              ['tokenizer', '词表精准核验'],
              ['multi_needle', '长上下文多针推理'],
              ['ifbench', '精细多约束遵循'],
              ['multi_if', '多轮连续修改'],
              ['knowledge_cutoff', '知识时效阶梯核验'],
              ['native_audio', '原生音频输入核验'],
            ] satisfies Array<[AdvancedTestKey, string]>).map(([key, label]) => astraTests.includes(key) && target.id !== ASTRA ? null : (
              <label className="chk" key={key}>
                <input
                  type="checkbox"
                  checked={opts.advancedTests.includes(key)}
                  disabled={isRunning}
                  onChange={(e) => onChangeOpts({ advancedTests: e.target.checked ? [...opts.advancedTests, key] : opts.advancedTests.filter((item) => item !== key) })}
                />
                {label} {astraTests.includes(key) && <small className="astra-badge">6.3 Astra 专属</small>}
                <PrincipleShortcut topic={key} />
              </label>
            ))}
            {opts.advancedTests.includes('multi_needle') && (
              <div className="seg" aria-label="上下文长度">
                {(['4k', '16k', '32k', '64k', '128k', '256k', '512k', '1m'] as ContextLenOption[]).map((length) => (
                  <button key={length} className={`seg-b ${opts.contextLength === length ? 'active' : ''}`} onClick={() => onChangeOpts({ contextLength: length })}>{length.toUpperCase()}</button>
                ))}
              </div>
            )}
          </div>

          {opts.pelicanMode !== 'off' && opts.drawPromptMode === 'random' && (
            <div className="slot-roller-bar" aria-label="随机绘图命题转盘">
              <div className="slot-reels">
                {(['主角', '动作', '场景'] as const).map((lbl, idx) => {
                  const reel = reels[idx];
                  const cls = `slot-reel${reel.spinning ? ' spinning' : ''}${reel.settled ? ' settled' : ''}`;
                  return (
                    <React.Fragment key={lbl}>
                      {idx > 0 && <span className="slot-sep">{idx === 1 ? '×' : '·'}</span>}
                      <div className={cls}>
                        <span className="slot-reel-lbl">{lbl}</span>
                        <div className="slot-reel-window">
                          <div className="slot-reel-track">
                            {reel.track.map((item, itemIdx) => (
                              <div key={`${idx}-${itemIdx}-${item}`} className="slot-reel-item"
                                aria-hidden={itemIdx !== reel.index}
                                style={{
                                  transform: `translateY(${(itemIdx - reel.index) * 100}%)`,
                                  transition: reel.instant ? 'none' : undefined,
                                }}>
                                {item}
                              </div>
                            ))}
                          </div>
                        </div>
                      </div>
                    </React.Fragment>
                  );
                })}
              </div>
              <button
                type="button"
                className="slot-roll-btn"
                disabled={isRunning}
                onClick={() => triggerRoll(true)}
                data-tip="重新随机抽取主角、动作与场景组合"
              >
                🎲 滚一题
              </button>
            </div>
          )}
        </div>

        <div className="quick-relays">
          <span style={{ fontSize: '0.75rem', color: 'var(--ink-4)', marginRight: 2 }}>常用中转站：</span>
          {channels.map((c) => (
            <button
              key={c.id}
              className={`q-relay ${c.id === curCh?.id ? 'active' : ''}`}
              disabled={isRunning}
              onClick={() => onSelectChannel(c.id)}
              data-tip={`切换目标为 ${c.name}`}
            >
              <BrandIcon brand={c.brand || c.models[0] || c.name} size={14} />
              <span className="truncate">{c.name}</span>
            </button>
          ))}
          <button
            className="q-relay"
            style={{ borderStyle: 'dashed' }}
            onClick={onOpenAddSupplier}
            data-tip="粘贴文本或 Base64 快速添加新中转站"
          >
            + 粘贴新站
          </button>
        </div>

        {/* Live 3-column Pixel-Rain Sampling Deck */}
        {isRunning && (
          <div className="sampling-deck">
            <AuditProgress
              stage={stage}
              checks={liveHealthChecks}
              checksLabel={[
                fpRounds > 0 && '指纹',
                opts.checkHealth ? '基础体检' : opts.checkTools && '插件与格式',
              ].filter(Boolean).join('与') || '能力核验'}
              drawingOff={opts.pelicanMode === 'off'}
            />
            <div className="deck-bar">
              <div style={{ display: 'flex', alignItems: 'center', gap: 10 }} className="mono">
                <span className="req-pill">
                  <span className="spin-sm" /> {liveStatusText || '取样中…'}
                </span>
                {curCh && (
                  <span style={{ fontSize: '0.82rem' }}>
                    {curCh.baseUrl} / {selectedModel}
                  </span>
                )}
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                <span className="mono" style={{ fontSize: '0.8rem', color: 'var(--ink-3)' }}>
                  {elapsedSec.toFixed(1)}s
                </span>
                <button className="btn-line" style={{ height: 28, fontSize: '0.78rem' }} onClick={onCancelAudit}>
                  停止
                </button>
              </div>
            </div>

            {liveSamples.length > 0 && (stage === 'checks' || stage === 'drawing') && (
              <div className="sample-grid">
                {liveSamples.map((s) => {
                  const isDone = s.state === 'complete';
                  const isFail = s.state === 'failed';
                  const litCount = s.expected > 0 ? Math.min(22, Math.round((s.count / s.expected) * 22)) : 0;
                  return (
                    <div key={s.index} className={`sample-box ${isDone ? 'done' : ''}`}>
                      <div className="sample-head">
                        <span style={{ fontSize: '0.85rem', fontWeight: 600 }}>样本 {s.index + 1}</span>
                        <span className={`req-pill ${isDone ? 'done' : isFail ? 'bad' : ''}`}>
                          {!isDone && !isFail && <span className="spin-sm" />}
                          {isDone
                            ? `✓ ${s.count} 个数字`
                            : isFail
                              ? '失败'
                              : s.state === 'streaming'
                                ? '流式采集中'
                                : '请求中'}
                        </span>
                      </div>
                      <div className="led-bar">
                        {Array.from({ length: 22 }, (_, li) => (
                          <span
                            key={li}
                            className={`led-seg ${
                              isDone
                                ? 'ok'
                                : li < litCount - 1
                                  ? 'lit'
                                  : li === litCount - 1 && s.count > 0
                                    ? 'head'
                                    : ''
                            }`}
                          />
                        ))}
                      </div>
                      <div className="sample-prompt-box">{s.prompt || '正在生成多语言随机挑战…'}</div>
                      <div className="rain-viewport">
                        <PixelRainCanvas active={!isDone && !isFail} />
                        <div className="rain-overlay-text" style={{ color: s.text ? 'var(--ink-2)' : 'var(--ink-3)' }}>
                          {isFail ? s.error || '请求失败' : s.text || '等待首字响应…'}
                        </div>
                      </div>
                      <div className="rain-foot">
                        <span className="mono">
                          {s.count} / {s.expected} 个数字
                        </span>
                        <span style={{ color: 'var(--blue)', cursor: 'pointer' }} onClick={onCancelAudit}>
                          停止
                        </span>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Home Relay Leaderboard */}
      <section className="home-board">
        <div className="board-head">
          <div className="board-title">
            <strong>中转站实力榜</strong>
            <span>基于各站最近一次实测 · 点击看完整报告或一键重测</span>
          </div>
          <div className="seg">
            {([
              ['composite', '综合榜'],
              ['fp', '保真度'],
              ['ttft', '首字速度'],
              ['tps', '吐字吞吐'],
            ] as const).map(([key, lbl]) => (
              <button
                key={key}
                className={`seg-b ${rankDim === key ? 'active' : ''}`}
                onClick={() => setRankDim(key)}
              >
                {lbl}
              </button>
            ))}
          </div>
        </div>

        {ranked.length === 0 ? (
          <div className="empty-state">
            {channels.length
              ? '还没有检测记录。点击上方「立即检测」，跑完后这里会自动生成你的私有中转站实力榜。'
              : '还没有添加任何中转站。点击右上角「+ 添加中转站」，支持直接粘贴论坛分享文本或 Base64 密钥。'}
          </div>
        ) : (
          <div>
            {ranked.map(({ r, comp, auth }, ri) => {
              let barPct = 0;
              let barCol = 'var(--ok-bar)';
              let valText = '';
              let valCls = '';
              let subText = '';
              const fpText = r.fpStatus === 'warn' ? '待校准' : r.fpStatus === 'skipped' ? '未测' : `${auth.toFixed(1)}%`;

              if (rankDim === 'composite') {
                const t = comp >= 80 ? 'fast' : comp >= 55 ? 'mid' : 'slow';
                barPct = comp;
                barCol = tierBarCol(t);
                valText = `${comp} 分`;
                valCls = tierTextCls(t);
                const fidelity = r.fpStatus === 'warn' ? fpText : `保真 ${fpText}`;
                subText = `${r.ttftText.toFixed(2)}s · ${formatTps(r)} · ${fidelity}`;
              } else if (rankDim === 'fp') {
                const t = r.fpStatus === 'ok' ? 'fast' : r.fpStatus === 'bad' ? 'slow' : 'mid';
                barPct = Math.max(4, Math.round(auth));
                barCol = tierBarCol(t);
                valText = fpText;
                valCls = tierTextCls(t);
                subText = r.fpStatus === 'ok' && r.fpMatchModel ? `命中 ${r.fpMatchModel}` : verdictLabel(r);
              } else if (rankDim === 'ttft') {
                const t = ttftTier(r.ttftText);
                barPct = Math.max(12, Math.round((1 - r.ttftText / (maxTtft * 1.18)) * 100));
                barCol = tierBarCol(t);
                valText = `${r.ttftText.toFixed(2)}s`;
                valCls = tierTextCls(t);
                subText = r.ttftThink !== null ? `思考 ${r.ttftThink.toFixed(2)}s` : '无思考块';
              } else {
                const t = tpsTier(r.tps);
                barPct = Math.round((r.tps / maxTps) * 100);
                barCol = tierBarCol(t);
                valText = formatTps(r);
                valCls = tierTextCls(t);
                subText = r.streamSmooth ? '真流式' : '假流式抖动';
              }

              return (
                <div
                  key={r.id}
                  className={`rank-row ${ri === 0 ? 'r1' : ''}`}
                  onClick={() => onOpenReport(r)}
                  data-tip={`点击打开 ${r.channelName} 独立完整报告`}
                >
                  <div className="rank-num">{String(ri + 1).padStart(2, '0')}</div>
                  <div className="rank-who">
                    <BrandIcon
                      model={r.expectedModel || r.declaredModel}
                      family={r.fpMatchFamily}
                      brand={r.brand}
                      size={16}
                    />
                    <div className="rank-identity">
                      <div className="rank-name">{r.channelName}</div>
                      <div className="rank-meta mono">
                        <span title={r.declaredModel}>{r.declaredModel}</span>
                        <time dateTime={r.createdAt}>· {formatTimeShort(r.createdAt)}</time>
                      </div>
                    </div>
                  </div>
                  <div className="rank-bar-col">
                    <div className="rank-track">
                      <div className="rank-fill" style={{ width: `${barPct}%`, background: barCol }} />
                    </div>
                  </div>
                  <div className="rank-sub-col">{subText}</div>
                  <div className={`rank-score ${valCls}`}>{valText}</div>
                  <div className="rank-acts" onClick={(e) => e.stopPropagation()}>
                    <button className="btn-quiet" style={{ height: 27, fontSize: '0.77rem' }} onClick={() => onOpenReport(r)}>
                      报告
                    </button>
                    <button
                      className="btn-line"
                      style={{ height: 27, fontSize: '0.76rem', padding: '0 9px' }}
                      disabled={isRunning}
                      onClick={() => onQuickRetest(r.channelId, r.declaredModel)}
                    >
                      重测
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      <footer className="editorial-footer">
        <div className="live-pill">
          <span className="live-dot" />
          <span>
            本地引擎 · <span className="mono">{window.location.host || '127.0.0.1:8080'}</span>
          </span>
          <span style={{ color: 'var(--ink-4)' }}>·</span>
          <span>
            Dubias 指纹库 {library.ready ? `已就绪${library.modelCount ? ` (${library.modelCount} 模型)` : ''}` : '待首次同步'}
          </span>
          <span style={{ color: 'var(--ink-4)' }}>·</span>
          <button
            type="button"
            className="btn-quiet"
            style={{ height: 22, padding: '0 4px', fontSize: '0.75rem', color: proxy.effectiveEnabled ? 'var(--ok)' : 'var(--ink-3)' }}
            onClick={onOpenSettings}
            data-tip="点击前往「偏好」切换代理/直连或重新扫描本地端口"
          >
            {proxy.effectiveEnabled ? `代理 ${proxy.effectiveUrl.replace(/^[a-z0-9]+:\/\//i, '')}` : '直连模式'}
          </button>
        </div>
        <div>需要多站同台 PK？前往顶部 <strong>「对比」</strong> 独立页面</div>
      </footer>
    </div>
  );
}
