import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { AuditRecord } from '../types';
import { normalizeSvgForDisplay } from './Icons';
import { ModalMask, topModal } from './ModalMask';

const frameEscape = 'modellens:lightbox-escape';
const frameKeys = `<script>window.addEventListener('keydown', event => {
  if (event.isTrusted && event.key === 'Escape' && !event.isComposing && !event.repeat) {
    parent.postMessage('${frameEscape}', '*');
  }
}, true);</script>`;

interface LightboxModalProps {
  record: AuditRecord;
  baseRecord?: AuditRecord;
  kind: '2d' | '3d';
  initialMode?: 'single' | 'curtain' | 'code';
  onClose: () => void;
}

export function LightboxModal({ record, baseRecord, kind, initialMode = 'single', onClose }: LightboxModalProps) {
  const canCurtain = kind === '2d' && Boolean(baseRecord && baseRecord.id !== record.id && baseRecord.pelican2dSvg);
  const [mode, setMode] = useState<'single' | 'curtain' | 'code'>(
    initialMode === 'curtain' && canCurtain ? 'curtain' : initialMode === 'code' ? 'code' : 'single'
  );
  const [zoom, setZoom] = useState(1);
  const [checker, setChecker] = useState(false);
  const [splitPct, setSplitPct] = useState(50);
  const stageRef = useRef<HTMLDivElement | null>(null);
  const frameRef = useRef<HTMLIFrameElement>(null);
  const dragging = useRef(false);

  useEffect(() => {
    if (kind !== '3d' || mode !== 'single') return;
    const onMessage = (event: MessageEvent) => {
      const frame = frameRef.current;
      if (frame && event.source === frame.contentWindow && event.data === frameEscape &&
          document.activeElement === frame && topModal()?.contains(frame)) onClose();
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [kind, mode, onClose]);

  const normalizedSvg = useMemo(
    () => (record.pelican2dSvg ? normalizeSvgForDisplay(record.pelican2dSvg) : ''),
    [record.pelican2dSvg]
  );
  const normalizedBaseSvg = useMemo(
    () => (baseRecord?.pelican2dSvg ? normalizeSvgForDisplay(baseRecord.pelican2dSvg) : ''),
    [baseRecord?.pelican2dSvg]
  );

  const updateCurtain = (clientX: number) => {
    const el = stageRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const pct = Math.max(4, Math.min(96, ((clientX - rect.left) / rect.width) * 100));
    setSplitPct(pct);
  };

  const handleDownload = () => {
    const content = kind === '2d' ? record.pelican2dSvg : record.pelican3dHtml;
    const mime = kind === '2d' ? 'image/svg+xml' : 'text/html';
    const ext = kind === '2d' ? 'svg' : 'html';
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([content || ''], { type: mime }));
    a.download = `pelican-${record.declaredModel}.${ext}`;
    a.click();
  };

  const zoomPct = `${Math.round(zoom * 86)}%`;

  return (
    <ModalMask label={`${record.channelName} · ${record.declaredModel} 绘图预览`} onClose={onClose}>
      <div className="modal-panel wide">
        <div className="modal-head">
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <h2 style={{ fontSize: '1rem', fontWeight: 700, margin: 0 }}>
              {record.channelName} · {record.declaredModel}
            </h2>
            <span className="tag-m">
              {kind === '2d' ? `2D · ${record.pelican2dTime.toFixed(1)}s` : `3D · ${record.pelican3dTime.toFixed(1)}s`}
            </span>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <div className="seg">
              <button className={`seg-b ${mode === 'single' ? 'active' : ''}`} onClick={() => setMode('single')}>
                单图
              </button>
              {canCurtain && (
                <button className={`seg-b ${mode === 'curtain' ? 'active' : ''}`} onClick={() => setMode('curtain')}>
                  卷帘对比
                </button>
              )}
              <button className={`seg-b ${mode === 'code' ? 'active' : ''}`} onClick={() => setMode('code')}>
                源码
              </button>
            </div>
            <button className="btn-line" style={{ height: 28, fontSize: '0.76rem' }} onClick={() => setChecker((c) => !c)}>
              棋盘底
            </button>
            <button className="btn-line" style={{ height: 28, fontSize: '0.76rem' }} onClick={handleDownload}>
              下载
            </button>
            <button className="btn-icon" onClick={onClose} aria-label="关闭预览">
              ✕
            </button>
          </div>
        </div>

        {mode === 'code' ? (
          <div className="code-pre">{kind === '2d' ? record.pelican2dSvg || '（未生成 SVG）' : record.pelican3dHtml || '（未生成 3D HTML）'}</div>
        ) : (
          <>
            <div
              ref={stageRef}
              className={`lb-stage ${checker ? 'checker' : ''}`}
              onPointerMove={(e) => {
                if (mode === 'curtain' && dragging.current) updateCurtain(e.clientX);
              }}
              onPointerUp={() => {
                dragging.current = false;
              }}
              onClick={(e) => {
                if (mode === 'curtain') updateCurtain(e.clientX);
              }}
            >
              {mode === 'single' && kind === '2d' && (
                normalizedSvg ? (
                  <div className="lb-svg-viewport">
                    <div
                      className="lb-svg-wrap"
                      style={{ width: zoomPct, height: zoomPct }}
                      dangerouslySetInnerHTML={{ __html: normalizedSvg }}
                    />
                  </div>
                ) : (
                  <span style={{ color: 'var(--ink-3)' }}>暂无 2D SVG 输出</span>
                )
              )}

              {mode === 'single' && kind === '3d' && (
                record.pelican3dHtml ? (
                  <iframe
                    ref={frameRef}
                    title="pelican-3d"
                    sandbox="allow-scripts"
                    srcDoc={record.pelican3dHtml.replace(/^(?:\s*<!doctype[^>]*>)?/i, `$&${frameKeys}`)}
                    style={{ width: '100%', height: '100%', border: 0, background: '#fff' }}
                  />
                ) : (
                  <span style={{ color: 'var(--ink-3)' }}>暂无 3D 输出</span>
                )
              )}

              {mode === 'curtain' && canCurtain && baseRecord && (
                <>
                  <div
                    className="curtain-layer"
                    dangerouslySetInnerHTML={{ __html: normalizedSvg }}
                  />
                  <div
                    className="curtain-layer"
                    style={{
                      clipPath: `inset(0 ${100 - splitPct}% 0 0)`,
                      background: 'var(--bg-stage)',
                    }}
                    dangerouslySetInnerHTML={{ __html: normalizedBaseSvg }}
                  />
                  <div
                    className="curtain-handle"
                    style={{ left: `${splitPct}%` }}
                    onPointerDown={(e) => {
                      dragging.current = true;
                      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
                    }}
                  >
                    <div className="curtain-knob">◂▸</div>
                  </div>
                  <span className="mat-corner" style={{ left: 12 }}>
                    {baseRecord.channelName}
                  </span>
                  <span className="mat-corner" style={{ left: 'auto', right: 12 }}>
                    {record.channelName}
                  </span>
                </>
              )}
            </div>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: 12, fontSize: '0.79rem', color: 'var(--ink-3)' }}>
              <span>
                {mode === 'curtain' && baseRecord
                  ? `左：${baseRecord.channelName} · 右：${record.channelName}`
                  : kind === '2d'
                    ? '支持缩放至 260% 检视曲线'
                    : '沙箱独立渲染 3D 交互场景'}
              </span>
              {kind === '2d' && mode === 'single' && (
                <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <button className="btn-line" style={{ height: 27, width: 27, padding: 0, justifyContent: 'center' }} onClick={() => setZoom((z) => Math.max(0.6, +(z - 0.2).toFixed(2)))}>
                    −
                  </button>
                  <span className="mono" style={{ width: 42, textAlign: 'center' }}>
                    {Math.round(zoom * 100)}%
                  </span>
                  <button className="btn-line" style={{ height: 27, width: 27, padding: 0, justifyContent: 'center' }} onClick={() => setZoom((z) => Math.min(2.6, +(z + 0.2).toFixed(2)))}>
                    +
                  </button>
                  <button className="btn-quiet" style={{ height: 27 }} onClick={() => setZoom(1)}>
                    重置
                  </button>
                </div>
              )}
            </div>
          </>
        )}
      </div>
    </ModalMask>
  );
}
