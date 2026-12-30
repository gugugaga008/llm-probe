import React, { useState } from 'react';
import type { AuditRecord, AuditStage, DrawingProgress, Effort, HealthCheckItem, ThemeMode } from '../types';
import { EFFORT_LABELS, PROTO_INFO } from '../types';
import { checkName, checkStatus, formatTps, healthSummary, mergeChecks, verdictLabel } from '../utils/audit';
import { formatTimeShort, getAuthPct, tierBarCol, tierTextCls, tpsTier, ttftTier } from '../utils/smartPaste';
import { BrandIcon, FingerprintMosaicCanvas, PixelBrandCanvas, inferModelBrand, normalizeSvgForDisplay } from '../components/Icons';
import { DrawingWaitStage } from '../components/DrawingWaitStage';
import { AuditProgress } from '../components/AuditProgress';
import { PrincipleShortcut } from '../components/PrincipleShortcut';
import { chapters, isPrincipleTopic } from '../components/principles/types';
import { principleTopicMap } from '../components/principles/registry';
import { ASTRA, astraTests } from '../utils/targetModel';
import { LightboxModal } from '../components/LightboxModal';

interface ReportViewProps {
  record: AuditRecord;
  theme: ThemeMode;
  pending2d?: boolean;
  pending3d?: boolean;
  stage?: AuditStage;
  liveHealthChecks?: HealthCheckItem[];
  pelicanProgress?: DrawingProgress;
  timeoutSec?: number;
  retrying?: { d2?: boolean; d3?: boolean };
  onBack: () => void;
  onRetest: (chId: string, model: string) => void;
  onRetryPelican?: (recordId: string, kind: '2d' | '3d', effort?: Effort, reroll?: boolean) => void;
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
}

function HealthRow({ item }: { item: HealthCheckItem }) {
  const [open, setOpen] = useState(false);
  const [showRaw, setShowRaw] = useState(false);
  return (
    <div className="health-item">
      <div className="principle-result-row">
        <button
          type="button"
          className="cand-row health-row"
          aria-expanded={open}
          onClick={() => {
            setOpen(!open);
            setShowRaw(false);
          }}
        >
          <strong>{checkName(item)}</strong>
          <span className="health-summary" title={item.summary}>{item.summary}</span>
          <span className={`status-dual ${item.status}`}>
            <span className="s-dot" />{checkStatus[item.status]}
          </span>
          <span className="cand-idx" aria-hidden="true">{open ? '▴' : '▾'}</span>
        </button>
        {isPrincipleTopic(item.key) && <PrincipleShortcut topic={item.key} />}
      </div>
      {open && (
        <div className="health-detail">
          <div>{item.detail || item.summary}</div>
          {!!item.details?.length && (
            <dl className="health-measures">
              {item.details.map(({ label, value, expected, status }) => (
                <div key={label}>
                  <dt>{label}</dt>
                  <dd>
                    <span>{value}</span>
                    {expected && <small>预期：{expected}</small>}
                    {status && <span className={`status-dual ${status}`}>{checkStatus[status]}</span>}
                  </dd>
                </div>
              ))}
            </dl>
          )}
          {item.raw && (
            <>
              <button className="btn-quiet" aria-expanded={showRaw} onClick={() => setShowRaw(!showRaw)}>
                {showRaw ? '收起技术记录' : '查看技术记录'}
              </button>
              {showRaw && <pre className="mono audit-output">{item.raw}</pre>}
            </>
          )}
        </div>
      )}
    </div>
  );
}

function AdvancedRow({ item }: { item: NonNullable<AuditRecord['advancedTests']>[number] }) {
  const exclusive = astraTests.includes(item.key);
  const [open, setOpen] = useState(exclusive);
  return <div className="health-item">
    <div className="principle-result-row">
      <button type="button" className="cand-row health-row" aria-expanded={open} onClick={() => setOpen(!open)}>
        <strong>{item.name}{exclusive && <small className="astra-badge">6.3 Astra 专属</small>}</strong><span className="health-summary" title={item.summary}>{item.summary}</span>
        <span className={`status-dual ${item.status}`}><span className="s-dot" />{item.scorePct >= 0 ? `${item.scorePct}%` : checkStatus[item.status]}</span>
        <span className="cand-idx">{open ? '⌃' : '⌄'}</span>
      </button>
      {isPrincipleTopic(item.key) && <PrincipleShortcut topic={item.key} />}
    </div>
    {open && <div className="health-detail">
      <div>{item.detail}</div>
      {item.audioDataURI && <audio className="probe-player" controls preload="metadata" aria-label="回放本次提示音" src={item.audioDataURI} />}
      {!!item.subChecks?.length && (item.key === 'knowledge_cutoff' ? (
        <div className="timeline-table">
          <table className="cutoff-table">
            <caption>知识时效时间轴明细表</caption>
            <thead><tr>{['日期', '问题', '预期', '实际回复', '状态'].map(title => <th key={title}>{title}</th>)}</tr></thead>
            <tbody>{item.subChecks.map(check => <tr key={check.label}>
              <th scope="row" className="mono">{check.label}</th><td>{check.question}</td><td>{check.expected}</td><td>{check.actual || '未回答'}</td>
              <td><span className={`advanced-pill ${check.passed ? 'pass' : 'fail'}`}>{check.passed ? '通过' : '未通过'}</span></td>
            </tr>)}</tbody>
          </table>
        </div>
      ) : <div className="advanced-subchecks">{item.subChecks.map(check => (
        <span key={check.label} className={`advanced-pill ${check.passed ? 'pass' : 'fail'}`}>{check.passed ? '✓' : '×'} {check.label}{check.detail ? ` · ${check.detail}` : ''}</span>
      ))}</div>)}
      {item.raw && <details><summary>原始回复</summary><pre className="mono audit-output">{item.raw}</pre></details>}
    </div>}
  </div>;
}

export function ReportView({
  record,
  theme,
  pending2d: waiting2d,
  pending3d: waiting3d,
  retrying,
  stage,
  liveHealthChecks,
  pelicanProgress,
  timeoutSec,
  onBack,
  onRetest,
  onRetryPelican,
  notify,
}: ReportViewProps) {
  const [openSampleIdx, setOpenSampleIdx] = useState<number | null>(null);
  const [showAllCands, setShowAllCands] = useState(false);
  const [lb, setLb] = useState<{ kind: '2d' | '3d'; mode: 'single' | 'code' } | null>(null);
  const [animKey, setAnimKey] = useState(0);
  const [view2dMode, setView2dMode] = useState<'preview' | 'code'>('preview');

  const pending2d = waiting2d || retrying?.d2;
  const pending3d = waiting3d || retrying?.d3;
  const checks = mergeChecks(record.healthChecks ?? [], liveHealthChecks);
  const summary = healthSummary(checks);
  const tokenCounts = [
    record.totalInputTokens != null && `输入 ${record.totalInputTokens.toLocaleString()}`,
    record.totalOutputTokens != null && `输出 ${record.totalOutputTokens.toLocaleString()}`,
    record.totalCachedTokens != null && `缓存 ${record.totalCachedTokens.toLocaleString()}`,
  ].filter(Boolean).join(' · ');

  const isSpoof = record.fpStatus === 'bad';
  const authPct = getAuthPct(record);
  const tTtft = ttftTier(record.ttftText);
  const tTps = tpsTier(record.tps);
  const cands = showAllCands ? record.candidates : record.candidates.slice(0, 8);
  const isPartialRank = record.fpStatus === 'warn' && record.fpConfidence === 0 && record.candidates.length > 0;
  const validSamples = record.samples.filter((s) => s.count >= Math.floor((s.expected || 300) * 0.6)).length;

  const handleExport = () => {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([JSON.stringify(record, null, 2)], { type: 'application/json' }));
    a.download = `modellens-${record.channelName}-${record.declaredModel}.json`;
    a.click();
    notify('已导出单站报告 JSON', 'ok');
  };

  return (
    <div className="view-fade report-view">
      <div className="report-crumb">
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
          <button className="btn-line" style={{ height: 30 }} onClick={onBack}>
            ← 返回
          </button>
          <BrandIcon
            model={record.expectedModel || record.declaredModel}
            family={record.fpMatchFamily}
            brand={record.brand}
            size={18}
          />
          <strong style={{ fontSize: '1.08rem' }}>{record.channelName}</strong>
          <span className="tag-m">{PROTO_INFO[record.proto].label}</span>
          <span className="mono" style={{ fontSize: '0.82rem', color: 'var(--ink-3)' }}>
            {record.declaredModel}
          </span>
          {record.expectedModel && record.expectedModel !== record.declaredModel && (
            <span className="tag-m" style={{ color: 'var(--blue)' }} data-tip="本次指定的 Dubias 指纹比对基准模型">
              基准: {record.expectedModel}
            </span>
          )}
          <span style={{ fontSize: '0.78rem', color: 'var(--ink-4)' }}>
            <time dateTime={record.createdAt}>{formatTimeShort(record.createdAt)}</time> · 思考:{EFFORT_LABELS[record.effortUsed] || record.effortUsed}
          </span>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <button className="btn-quiet" onClick={handleExport}>
            导出报告
          </button>
          <button
            className="btn-cta"
            style={{ height: 32, padding: '0 16px', fontSize: '0.82rem' }}
            onClick={() => onRetest(record.channelId, record.declaredModel)}
          >
            ↻ 重新检测此站
          </button>
        </div>
      </div>

      {/* 4-Column Speed & Verdict Strip */}
      <div className="report-meta-strip">
        <div className="rm-cell">
          <div className="rm-lbl">正文首字延迟 (TTFT) <PrincipleShortcut topic="speed" /></div>
          <div className={`rm-val ${tierTextCls(tTtft)}`}>{record.ttftText.toFixed(2)}s</div>
          <div className="rm-sub">
            {record.ttftThink !== null
              ? `思考首字 ${record.ttftThink.toFixed(2)}s · 总 ${record.totalSec.toFixed(1)}s`
              : `无思考块 · 总 ${record.totalSec.toFixed(1)}s`}
          </div>
        </div>
        <div className="rm-cell">
          <div className="rm-lbl">吐字吞吐与流式</div>
          <div className={`rm-val ${tierTextCls(tTps)}`}>{formatTps(record)}</div>
          <div className="rm-sub">
            <span className="spark">
              {(record.cadence || []).map((h, i) => (
                <span
                  key={i}
                  className="sp-b"
                  style={{
                    height: Math.max(2, h),
                    background: !record.streamSmooth
                      ? h >= 12
                        ? 'var(--bad-bar)'
                        : 'var(--warn-bar)'
                      : tierBarCol(tTps),
                  }}
                />
              ))}
            </span>
            <span style={{ color: record.streamSmooth ? 'var(--ok)' : 'var(--bad)' }}>
              {record.streamSmooth ? '真流式' : '疑似假流式'}
            </span>
          </div>
        </div>
        <div className="rm-cell">
          <div className="rm-lbl">宣称模型保真度</div>
          <div className={`rm-val ${isSpoof ? 'sp-slow' : record.fpStatus === 'ok' ? 'sp-fast' : ''}`}>
            {record.fpStatus === 'skipped' ? '未测' : isPartialRank ? '—' : `${authPct.toFixed(1)}%`}
          </div>
          <div className="rm-sub">
            {isPartialRank
              ? `部分样本 (${validSamples}/3) · 需 3 轮校准`
              : record.tokenizerOk
                ? '分词器计数正常'
                : '分词器计数偏移'}
            {!isPartialRank && <PrincipleShortcut topic="tokenizer" />}
          </div>
        </div>
        <div className="rm-cell">
          <div className="rm-lbl">检测结论</div>
          <div className="rm-val" style={{ fontSize: '1.25rem', marginTop: 10 }}>
            <span className={`status-dual ${record.fpStatus}`}>
              <span className="s-dot" />
              {verdictLabel(record)}
            </span>
          </div>
          {checks.length ? (
            <div className="rm-sub">基础体检 {summary}</div>
          ) : (
            <div className="rm-sub mono">实返: {record.returnedModel || record.declaredModel}</div>
          )}
        </div>
      </div>

      {/* Dubias Fingerprint Section (ONLY this station!) */}
      {record.fpStatus !== 'skipped' && (
        <div className="sec-block">
          <div className="sec-bar">
            <div className="sec-title">
              <span>01 · 模型指纹判定（Dubias）</span>
              <PrincipleShortcut topic="fingerprint" />
            </div>
            <span className="mono" style={{ fontSize: '0.76rem', color: 'var(--ink-3)' }}>
              {record.baseUrl} / {record.declaredModel}
            </span>
          </div>

          {record.samples.length > 0 && (
            <>
              <div className="sample-pills-row">
                {record.samples.map((s) => (
                  <button
                    key={s.index}
                    className={`sample-pill-btn ${openSampleIdx === s.index ? 'open' : ''}`}
                    onClick={() => setOpenSampleIdx(openSampleIdx === s.index ? null : s.index)}
                  >
                    <span>
                      <strong>样本 {s.index + 1}</strong> · <span className="mono">{s.count}</span> 个数字
                    </span>
                    <span style={{ color: 'var(--ink-3)' }}>{openSampleIdx === s.index ? '▴' : '▾'}</span>
                  </button>
                ))}
              </div>
              {openSampleIdx !== null && record.samples[openSampleIdx] && (
                <div className="sample-expand-drawer">
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 6 }}>
                    <strong>
                      样本 {openSampleIdx + 1}（采集 {record.samples[openSampleIdx].count} / 目标{' '}
                      {record.samples[openSampleIdx].expected}）
                    </strong>
                    <button className="btn-quiet" style={{ height: 24, fontSize: '0.74rem' }} onClick={() => setOpenSampleIdx(null)}>
                      收起
                    </button>
                  </div>
                  <div style={{ color: 'var(--ink-3)', marginBottom: 8 }}>{record.samples[openSampleIdx].prompt}</div>
                  <div
                    className="mono"
                    style={{
                      padding: '8px 10px',
                      borderRadius: 7,
                      background: 'var(--bg)',
                      border: '1px solid var(--line)',
                      fontSize: '0.75rem',
                      color: 'var(--ink-2)',
                      maxHeight: 160,
                      overflow: 'auto',
                    }}
                  >
                    {record.samples[openSampleIdx].reply || '（空回复）'}
                  </div>
                </div>
              )}
            </>
          )}

          <div className={`dubias-hero ${isSpoof ? 'spoof' : ''}`}>
            <div>
              <div className="dh-label">
                <span>排名第一的库内候选</span>
                {isSpoof ? (
                  <span className="status-dual bad" style={{ fontSize: '0.74rem' }}>
                    <span className="s-dot" />模型不匹配
                  </span>
                ) : record.fpStatus === 'ok' ? (
                  <span className="status-dual ok" style={{ fontSize: '0.74rem' }}>
                    <span className="s-dot" />与宣称一致
                  </span>
                ) : null}
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 18 }}>
                <div>
                  <div className="dh-model mono">{record.fpMatchModel || record.declaredModel}</div>
                  <div className="dh-family">{record.fpMatchFamily || 'Dubias 闭集比对'}</div>
                </div>
                <PixelBrandCanvas
                  sprite={inferModelBrand(
                    record.fpMatchModel || record.expectedModel || record.declaredModel,
                    record.fpMatchFamily,
                    record.fpSprite
                  )}
                  size={56}
                  theme={theme}
                />
              </div>
            </div>
            <div className="dh-right">
              <FingerprintMosaicCanvas
                seed={record.fpSeed || record.id}
                isBad={isSpoof}
                size={72}
                tip="由本次指纹向量生成的唯一 8×8 视觉指纹图腾"
              />
              <div>
                <div className={`dh-pct ${isSpoof ? 'sp-slow' : ''}`}>
                  {record.fpConfidence > 0 ? `${record.fpConfidence.toFixed(1)}%` : '—'}
                </div>
                <div className="dh-pct-sub">
                  {isPartialRank
                    ? `部分样本 (${validSamples}/3) · 需 3 轮有效样本校准`
                    : `置信度 · ${record.samples.length} 轮采样`}
                </div>
              </div>
            </div>
          </div>

          {record.candidates.length > 0 && (
            <div className="cand-board">
              {cands.map((c, ci) => (
                <div key={c.name} className={`cand-row candidate ${ci === 0 ? 'top1' : ''}`}>
                  <span className="cand-idx">{ci + 1}</span>
                  <span className="cand-name">{c.name}</span>
                  <span className="cand-fam">{c.family}</span>
                  <div className="cand-bar-track">
                    <div
                      className={`cand-bar-fill ${ci === 0 && isSpoof ? 'bad' : ''}`}
                      style={{ width: `${Math.max(c.pct > 0 ? 1.5 : 0, c.pct)}%` }}
                    />
                  </div>
                  <span className="cand-pct" style={isPartialRank && c.pct === 0 ? { color: 'var(--ink-4)', fontWeight: 400 } : undefined}>
                    {isPartialRank && c.pct === 0 ? '仅排序' : `${c.pct.toFixed(1)}%`}
                  </span>
                </div>
              ))}
              <div className="cand-more-row">
                {record.candidates.length > 8 ? (
                  <button className="btn-quiet" style={{ color: 'var(--blue)', padding: 0 }} onClick={() => setShowAllCands((v) => !v)}>
                    {showAllCands ? '收起候选列表' : `显示全部 ${record.candidates.length} 项候选`}
                  </button>
                ) : (
                  <span style={{ color: 'var(--ink-3)' }}>共 {record.candidates.length} 项候选</span>
                )}
                <span style={{ fontSize: '0.74rem', color: 'var(--ink-3)' }}>置信度为参考库闭集相对概率，合计 100%</span>
              </div>
            </div>
          )}
        </div>
      )}

      {checks.length > 0 && (
        <section className="sec-block">
          <div className="sec-bar">
            <div className="sec-title">02 · 基础能力体检</div>
          </div>
          <div className="cand-board">
            <div className="cand-more-row health-head">
              <span>{summary}</span>
              {tokenCounts && <span className="mono">{tokenCounts} Token</span>}
            </div>
            {checks.map((item) => <HealthRow key={item.key} item={item} />)}
          </div>
        </section>
      )}

      {!!record.advancedTests?.length && (
        <section className="sec-block">
          <div className="sec-bar"><div className="sec-title">03 · 高级专项</div>{record.advancedTests.some(item => item.key === 'multi_needle') && <span className="mono">{record.contextLength}</span>}</div>
          <div className="cand-board">{record.advancedTests.map((item) => <AdvancedRow key={item.key} item={item} />)}</div>
        </section>
      )}

      <nav className="report-principles" aria-label="高级测试原理">
        <strong>高级测试原理</strong>
        {(['tokenizer', ...chapters.高级压测] as const).map(id => astraTests.includes(id) && record.expectedModel !== ASTRA ? null : (
          <span key={id}>{principleTopicMap[id].title} <PrincipleShortcut topic={id} /></span>
        ))}
      </nav>

      {/* Single-Station 2D & 3D Pelican Visuals */}
      {(pending2d ||
        pending3d ||
        record.pelican2dSvg ||
        record.pelican3dHtml ||
        record.pelican2dError ||
        record.pelican3dError ||
        (record.pelicanMode && record.pelicanMode !== 'off')) && (() => {
        const show2d =
          pending2d ||
          Boolean(record.pelican2dSvg || record.pelican2dError) ||
          record.pelicanMode === '2d' ||
          record.pelicanMode === 'both' ||
          (!record.pelicanMode && Boolean(record.pelican3dHtml));
        const show3d =
          pending3d ||
          Boolean(record.pelican3dHtml || record.pelican3dError) ||
          record.pelicanMode === '3d' ||
          record.pelicanMode === 'both' ||
          (!record.pelicanMode && Boolean(record.pelican2dSvg));
        const isSingle = (show2d && !show3d) || (!show2d && show3d);

        return (
          <div className="sec-block" style={{ marginTop: 38 }}>
            <div className="sec-bar">
              <div className="sec-title" style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
                <span>{checks.length ? '03' : '02'} · {record.drawPromptMode === 'pelican' ? '鹈鹕骑车实测画面' : '随机动态绘图实测'}</span>
                {record.drawPromptTitle && (
                  <span className="tag-m" style={{ fontWeight: 500, fontSize: '0.76rem' }}>
                    {record.drawPromptMode === 'random' ? '🎲 ' : ''}
                    {record.drawPromptTitle}
                  </span>
                )}
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                {onRetryPelican && !pending2d && !pending3d && (
                  <button
                    className="btn-quiet"
                    style={{ height: 26, fontSize: '0.75rem' }}
                    onClick={() => onRetryPelican(record.id, show2d ? '2d' : '3d', undefined, true)}
                    data-tip="随机抽取一个全新主题重新绘制（防中转站缓存）"
                  >
                    🎲 换题重画
                  </button>
                )}
                <span style={{ fontSize: '0.77rem', color: 'var(--ink-3)' }}>
                  {pending2d || pending3d ? '正在后台绘图…' : '点击画面可全屏放大、看源码或下载'}
                </span>
              </div>
            </div>
            {stage && <AuditProgress stage={stage} checksLabel={checks.length ? '指纹与基础体检' : '指纹核验'} />}
            <div
              className="pelican-duo"
              style={isSingle ? { gridTemplateColumns: 'minmax(0, 680px)' } : undefined}
            >
              {show2d && (
                <div className="exhibit">
                  <div
                    className="mat"
                    style={{ cursor: record.pelican2dSvg && !pending2d && view2dMode === 'preview' ? 'zoom-in' : 'default' }}
                    onClick={() => record.pelican2dSvg && !pending2d && view2dMode === 'preview' && setLb({ kind: '2d', mode: 'single' })}
                  >
                    {pending2d ? (
                      <DrawingWaitStage
                        key={retrying?.d2 ? 'retry' : 'initial'}
                        kind="2d"
                        title={record.drawPromptTitle}
                        progress={retrying?.d2 ? null : pelicanProgress?.['2d']}
                        timeoutSec={timeoutSec}
                        onRetryLow={onRetryPelican && !retrying?.d2 ? () => onRetryPelican(record.id, '2d', 'low') : undefined}
                      />
                    ) : record.pelican2dSvg ? (
                      view2dMode === 'code' ? (
                        <pre
                          className="mono"
                          style={{
                            width: '100%',
                            height: '100%',
                            margin: 0,
                            padding: '14px 16px 38px',
                            overflow: 'auto',
                            fontSize: '0.71rem',
                            lineHeight: 1.5,
                            textAlign: 'left',
                            color: 'var(--ink-2)',
                            background: 'var(--bg-subtle)',
                            whiteSpace: 'pre-wrap',
                            wordBreak: 'break-all',
                          }}
                          onClick={(e) => e.stopPropagation()}
                        >
                          {record.pelican2dSvg}
                        </pre>
                      ) : (
                        <button
                          key={animKey}
                          className="mat-svg-wrap"
                          aria-label="放大 2D 绘图"
                          style={{ cursor: 'zoom-in' }}
                          dangerouslySetInnerHTML={{ __html: normalizeSvgForDisplay(record.pelican2dSvg) }}
                        />
                      )
                    ) : record.pelican2dError ? (
                      <div style={{ padding: '18px 24px', textAlign: 'center', maxWidth: 440 }}>
                        <div style={{ fontSize: '0.88rem', fontWeight: 600, color: 'var(--bad)', marginBottom: 6 }}>
                          2D 绘图生成失败
                        </div>
                        <div style={{ fontSize: '0.78rem', color: 'var(--ink-3)', lineHeight: 1.55, wordBreak: 'break-word', marginBottom: 14 }}>
                          {record.pelican2dError}
                        </div>
                        {onRetryPelican && (
                          <div style={{ display: 'inline-flex', gap: 8, flexWrap: 'wrap', justifyContent: 'center' }}>
                            <button className="btn-line" style={{ height: 30 }} onClick={() => onRetryPelican(record.id, '2d')}>
                              同题重试
                            </button>
                            <button className="btn-line" style={{ height: 30 }} onClick={() => onRetryPelican(record.id, '2d', undefined, true)}>
                              🎲 换题重画
                            </button>
                            <button className="btn-cta" style={{ height: 30, padding: '0 14px', fontSize: '0.78rem' }} onClick={() => onRetryPelican(record.id, '2d', 'low')}>
                              低思考重试（更快）
                            </button>
                          </div>
                        )}
                      </div>
                    ) : (
                      <span style={{ color: 'var(--ink-3)', fontSize: '0.84rem' }}>本次未生成 2D 矢量图</span>
                    )}
                    <span className="mat-corner">
                      2D SVG{pending2d ? ' · 生成中…' : `${record.pelican2dNodes > 0 ? ` · ${record.pelican2dNodes} 节点` : ''}${record.pelican2dTime > 0 ? ` · ${record.pelican2dTime.toFixed(1)}s` : ''}`}
                    </span>
                    {record.pelican2dSvg && !pending2d && (
                      <div className="mat-tools" onClick={(e) => e.stopPropagation()}>
                        <button
                          className="mat-btn"
                          style={view2dMode === 'preview' ? { fontWeight: 700 } : undefined}
                          onClick={() => setView2dMode(view2dMode === 'preview' ? 'code' : 'preview')}
                          data-tip="在动画预览与 SVG 源码之间切换"
                        >
                          {view2dMode === 'preview' ? 'SVG 源码' : '动画预览'}
                        </button>
                        {view2dMode === 'preview' && (
                          <button
                            className="mat-btn"
                            onClick={() => setAnimKey((k) => k + 1)}
                            data-tip="从第 0 秒重新播放 SVG CSS/SMIL 动画"
                          >
                            ↻ 重播
                          </button>
                        )}
                        {onRetryPelican && (
                          <button className="mat-btn" onClick={() => onRetryPelican(record.id, '2d', undefined, true)} data-tip="换一个随机题目重新绘制 2D SVG">
                            换题
                          </button>
                        )}
                        <button className="mat-btn" onClick={() => setLb({ kind: '2d', mode: 'single' })}>
                          ⤢
                        </button>
                      </div>
                    )}
                  </div>
                </div>
              )}

              {show3d && (
                <div className="exhibit">
                  <div className="mat">
                    {pending3d ? (
                      <DrawingWaitStage
                        key={retrying?.d3 ? 'retry' : 'initial'}
                        kind="3d"
                        title={record.drawPromptTitle}
                        progress={retrying?.d3 ? null : pelicanProgress?.['3d']}
                        timeoutSec={timeoutSec}
                        onRetryLow={onRetryPelican && !retrying?.d3 ? () => onRetryPelican(record.id, '3d', 'low') : undefined}
                      />
                    ) : record.pelican3dHtml ? (
                      <iframe
                        title="pelican-3d-preview"
                        sandbox="allow-scripts"
                        srcDoc={record.pelican3dHtml}
                      />
                    ) : record.pelican3dError ? (
                      <div style={{ padding: '18px 24px', textAlign: 'center', maxWidth: 440 }}>
                        <div style={{ fontSize: '0.88rem', fontWeight: 600, color: 'var(--bad)', marginBottom: 6 }}>
                          3D 绘图生成失败
                        </div>
                        <div style={{ fontSize: '0.78rem', color: 'var(--ink-3)', lineHeight: 1.55, wordBreak: 'break-word', marginBottom: 14 }}>
                          {record.pelican3dError}
                        </div>
                        {onRetryPelican && (
                          <div style={{ display: 'inline-flex', gap: 8, flexWrap: 'wrap', justifyContent: 'center' }}>
                            <button className="btn-line" style={{ height: 30 }} onClick={() => onRetryPelican(record.id, '3d')}>
                              同题重试
                            </button>
                            <button className="btn-line" style={{ height: 30 }} onClick={() => onRetryPelican(record.id, '3d', undefined, true)}>
                              🎲 换题重画
                            </button>
                            <button className="btn-cta" style={{ height: 30, padding: '0 14px', fontSize: '0.78rem' }} onClick={() => onRetryPelican(record.id, '3d', 'low')}>
                              低思考重试（更快）
                            </button>
                          </div>
                        )}
                      </div>
                    ) : (
                      <span style={{ color: 'var(--ink-3)', fontSize: '0.84rem' }}>本次未生成 3D 交互场景</span>
                    )}
                    <span className="mat-corner">
                      3D 立体 · 沙箱预览{pending3d ? ' · 生成中…' : record.pelican3dTime > 0 ? ` · ${record.pelican3dTime.toFixed(1)}s` : ''}
                    </span>
                    {record.pelican3dHtml && !pending3d && (
                      <div className="mat-tools">
                        {onRetryPelican && (
                          <button className="mat-btn" onClick={() => onRetryPelican(record.id, '3d', undefined, true)} data-tip="换一个随机题目重新绘制 3D 场景">
                            换题
                          </button>
                        )}
                        <button className="mat-btn" onClick={() => setLb({ kind: '3d', mode: 'code' })}>
                          源码
                        </button>
                        <button className="mat-btn" onClick={() => setLb({ kind: '3d', mode: 'single' })}>
                          ⤢
                        </button>
                      </div>
                    )}
                  </div>
                </div>
              )}
            </div>
          </div>
        );
      })()}

      {lb && <LightboxModal record={record} kind={lb.kind} initialMode={lb.mode} onClose={() => setLb(null)} />}
    </div>
  );
}
