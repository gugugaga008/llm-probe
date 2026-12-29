import React, { useMemo, useState } from 'react';
import type { AuditRecord, Channel } from '../types';
import { PROTO_INFO } from '../types';
import { formatTps, healthSummary, verdictLabel } from '../utils/audit';
import { getAuthPct, tierBarCol, tierTextCls, tpsTier, ttftTier } from '../utils/smartPaste';
import { BrandIcon, FingerprintMosaicCanvas, normalizeSvgForDisplay } from '../components/Icons';
import { LightboxModal } from '../components/LightboxModal';

interface CompareViewProps {
  channels: Channel[];
  records: AuditRecord[];
  onOpenReport: (r: AuditRecord) => void;
  onBatchRetest: (chIds: string[]) => void;
}

function cacheSummary(record: AuditRecord) {
  const cache = record.healthChecks?.find((item) => item.key === 'cache');
  const { cacheHitPct, cacheSpeedupPct } = record;
  if (cache?.status === 'skipped') return '未检测';
  if (cacheHitPct == null || cacheHitPct < 0) return cache ? '未返回缓存数据' : '未检测';
  if (cacheHitPct === 0) return '未命中 (0%)';
  const hit = `命中 ${cacheHitPct}%`;
  return cacheSpeedupPct != null && cacheSpeedupPct > 0 ? `${hit} · 快 ${cacheSpeedupPct}%` : hit;
}

export function CompareView({ channels, records, onOpenReport, onBatchRetest }: CompareViewProps) {
  const [selectedIds, setSelectedIds] = useState<string[]>(() => channels.slice(0, 4).map((c) => c.id));
  const [galMode, setGalMode] = useState<'2d' | '3d'>('2d');
  const [lb, setLb] = useState<{ rec: AuditRecord; kind: '2d' | '3d'; mode: 'single' | 'curtain' } | null>(null);

  const toggle = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const rows = useMemo(() => {
    const activeSet = selectedIds.length ? selectedIds : channels.map((c) => c.id);
    const out: AuditRecord[] = [];
    for (const id of activeSet) {
      const latest = records.find((r) => r.channelId === id);
      if (latest) out.push(latest);
    }
    return out;
  }, [channels, records, selectedIds]);

  const maxTot = Math.max(...rows.map((r) => r.totalSec), 5);
  const baseRecord = rows[0];

  return (
    <div className="view-fade">
      <div className="sec-bar" style={{ paddingBottom: 14, borderBottom: '1px solid var(--line)' }}>
        <div>
          <div style={{ fontSize: '1.05rem', fontWeight: 700 }}>多中转站横向对比</div>
          <div style={{ fontSize: '0.8rem', color: 'var(--ink-3)', marginTop: 2 }}>
            对比各中转站最近一次的检测结果
          </div>
        </div>
        <button
          className="btn-cta"
          disabled={selectedIds.length === 0}
          onClick={() => onBatchRetest(selectedIds)}
        >
          重测首个已选站
        </button>
      </div>

      <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', padding: '14px 0', borderBottom: '1px solid var(--line)' }}>
        <span style={{ fontSize: '0.77rem', color: 'var(--ink-3)', marginRight: 4 }}>勾选参与对比的站点：</span>
        {channels.map((c) => {
          const on = selectedIds.includes(c.id);
          return (
            <button key={c.id} className={`ch-chip ${on ? 'active' : ''}`} onClick={() => toggle(c.id)}>
              <BrandIcon brand={c.brand || c.models[0] || c.name} size={15} />
              <span className="truncate" title={c.name}>{c.name}</span>
            </button>
          );
        })}
      </div>

      {rows.length === 0 ? (
        <div className="empty-state" style={{ marginTop: 24 }}>
          选中的中转站暂无检测记录。请先回到「首页」完成至少 1 次检测。
        </div>
      ) : (
        <>
          <div className="sec-block" style={{ marginTop: 22 }}>
            <div className="sec-bar">
              <div className="sec-title">
                <span>速度、模型指纹与基础能力对比</span>
              </div>
              <div style={{ fontSize: '0.75rem', color: 'var(--ink-3)' }}>点击任意行可进入该站的独立完整报告</div>
            </div>
            <div className="bench-wrap compare-scroll" role="region" aria-label="中转站检测结果对比" tabIndex={0}>
              <table className="bench-table">
                <thead>
                  <tr>
                    <th>中转站与宣称模型</th>
                    <th>首字与三段耗时瀑布</th>
                    <th>吐字速度与流式节拍</th>
                    <th>模型指纹置信度</th>
                    <th>基础能力体检</th>
                    <th>重复内容加速</th>
                    <th>绘图耗时</th>
                    <th>检测结论</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => {
                    const p1 = Math.max(5, Math.round((r.ttftText / maxTot) * 100));
                    const p2 = r.thinkDur ? Math.max(4, Math.round((r.thinkDur / maxTot) * 100)) : 0;
                    const p3 = Math.max(10, Math.min(100 - p1 - p2, Math.round((r.outDur / maxTot) * 100)));
                    const tTtft = ttftTier(r.ttftText);
                    const tTps = tpsTier(r.tps);
                    const auth = getAuthPct(r);

                    return (
                      <tr key={r.id} className="b-row" onClick={() => onOpenReport(r)}>
                        <td>
                          <div style={{ display: 'flex', alignItems: 'center', gap: 9 }}>
                            <BrandIcon
                              model={r.expectedModel || r.declaredModel}
                              family={r.fpMatchFamily}
                              brand={r.brand}
                              size={16}
                            />
                            <div>
                              <div style={{ fontWeight: 600 }}>
                                {r.channelName} <span className="tag-m">{PROTO_INFO[r.proto].label}</span>
                              </div>
                              <div className="mono" style={{ fontSize: '0.74rem', color: 'var(--ink-3)' }}>
                                {r.declaredModel}
                              </div>
                            </div>
                          </div>
                        </td>
                        <td>
                          <div className="wf-wrap">
                            <div className="wf-nums mono">
                              <span className={`${tierTextCls(tTtft)} nowrap`}>
                                <strong>{r.ttftText.toFixed(2)}s</strong> 首字
                              </span>
                              <span className="nowrap" style={{ color: 'var(--ink-3)', fontSize: '0.73rem' }}>
                                总 {r.totalSec.toFixed(1)}s
                              </span>
                            </div>
                            <div className="wf-bar">
                              <div className="wf-p1" style={{ width: `${p1}%`, background: tierBarCol(tTtft), opacity: 0.42 }} />
                              <div className="wf-p2" style={{ width: `${p2}%` }} />
                              <div className="wf-p3" style={{ width: `${p3}%`, background: tierBarCol(tTps) }} />
                            </div>
                          </div>
                        </td>
                        <td>
                          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                            <span className={`mono nowrap ${tierTextCls(tTps)}`} style={{ fontWeight: 700, minWidth: 62 }}>
                              {formatTps(r)}
                            </span>
                            <span className="spark">
                              {(r.cadence || []).map((h, i) => (
                                <span
                                  key={i}
                                  className="sp-b"
                                  style={{
                                    height: Math.max(2, h),
                                    background: !r.streamSmooth
                                      ? h >= 12
                                        ? 'var(--bad-bar)'
                                        : 'var(--warn-bar)'
                                      : tierBarCol(tTps),
                                  }}
                                />
                              ))}
                            </span>
                            <span className="nowrap" style={{ fontSize: '0.74rem', color: r.streamSmooth ? 'var(--ok)' : 'var(--bad)' }}>
                              {r.streamSmooth ? '真流式' : '假流式'}
                            </span>
                          </div>
                        </td>
                        <td>
                          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 9 }}>
                            <FingerprintMosaicCanvas seed={r.fpSeed || r.id} isBad={r.fpStatus === 'bad'} size={24} className="fp-mini-mosaic" />
                            <span className={`mono ${r.fpStatus === 'ok' ? 'sp-fast' : r.fpStatus === 'bad' ? 'sp-slow' : ''}`} style={{ fontWeight: 700 }}>
                              {r.fpStatus === 'warn' ? '待校准'
                                : (r.fpStatus === 'ok' || r.fpStatus === 'bad') && Number.isFinite(auth)
                                  ? `${auth.toFixed(1)}%` : '—'}
                            </span>
                          </div>
                        </td>
                        <td className="nowrap cand-fam">{healthSummary(r.healthChecks)}</td>
                        <td className="nowrap cand-fam">{cacheSummary(r)}</td>
                        <td className="mono nowrap" style={{ fontSize: '0.8rem', color: 'var(--ink-2)' }}>
                          2D {r.pelican2dTime.toFixed(1)}s · 3D {r.pelican3dTime.toFixed(1)}s
                        </td>
                        <td>
                          <span className={`status-dual ${r.fpStatus}`}>
                            <span className="s-dot" />
                            {verdictLabel(r)}
                          </span>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>

          <div className="sec-block" style={{ marginTop: 36 }}>
            <div className="sec-bar">
              <div className="sec-title">
                <span>绘图效果对比（支持卷帘对比）</span>
              </div>
              <div className="seg">
                <button className={`seg-b ${galMode === '2d' ? 'active' : ''}`} onClick={() => setGalMode('2d')}>
                  2D 矢量
                </button>
                <button className={`seg-b ${galMode === '3d' ? 'active' : ''}`} onClick={() => setGalMode('3d')}>
                  3D 立体
                </button>
              </div>
            </div>
            <div className="gallery">
              {rows.map((r) => (
                <article key={r.id} className="exhibit">
                  <div className="mat">
                    {galMode === '2d' ? (
                      r.pelican2dSvg ? (
                        <button
                          className="mat-svg-wrap"
                          aria-label={`放大 ${r.channelName} 的 2D 绘图`}
                          style={{ cursor: 'zoom-in' }}
                          onClick={() => setLb({ rec: r, kind: '2d', mode: 'single' })}
                          dangerouslySetInnerHTML={{ __html: normalizeSvgForDisplay(r.pelican2dSvg) }}
                        />
                      ) : (
                        <span style={{ color: 'var(--ink-3)', fontSize: '0.82rem' }}>未生成 2D</span>
                      )
                    ) : r.pelican3dHtml ? (
                      <iframe title={`cmp3d-${r.id}`} sandbox="allow-scripts" srcDoc={r.pelican3dHtml} />
                    ) : (
                      <span style={{ color: 'var(--ink-3)', fontSize: '0.82rem' }}>未生成 3D</span>
                    )}
                    <span className="mat-corner">
                      {galMode === '2d' ? `2D · ${r.pelican2dTime.toFixed(1)}s` : `3D · ${r.pelican3dTime.toFixed(1)}s`}
                    </span>
                    <div className="mat-tools">
                      {galMode === '2d' && r.pelican2dSvg && baseRecord && r.id !== baseRecord.id && baseRecord.pelican2dSvg && (
                        <button
                          className="mat-btn"
                          onClick={() => setLb({ rec: r, kind: '2d', mode: 'curtain' })}
                          data-tip="与首个站点卷帘重叠对比"
                        >
                          卷帘
                        </button>
                      )}
                      <button className="mat-btn" onClick={() => setLb({ rec: r, kind: galMode, mode: 'single' })}>
                        ⤢
                      </button>
                    </div>
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: '0.86rem' }}>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontWeight: 600 }}>
                      <BrandIcon
                        model={r.expectedModel || r.declaredModel}
                        family={r.fpMatchFamily}
                        brand={r.brand}
                        size={15}
                      />
                      {r.channelName}
                    </span>
                    <span className="mono" style={{ fontSize: '0.76rem', color: 'var(--ink-3)' }}>
                      {r.declaredModel}
                    </span>
                  </div>
                </article>
              ))}
            </div>
          </div>
        </>
      )}

      {lb && (
        <LightboxModal
          record={lb.rec}
          baseRecord={baseRecord}
          kind={lb.kind}
          initialMode={lb.mode}
          onClose={() => setLb(null)}
        />
      )}
    </div>
  );
}
