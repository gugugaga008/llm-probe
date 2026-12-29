import React, { useEffect, useRef, useState } from 'react';
import type { PelicanProgress } from '../types';

interface DrawingWaitStageProps {
  kind: '2d' | '3d';
  title?: string;
  progress?: PelicanProgress | null;
  timeoutSec?: number;
  onRetryLow?: () => void;
}

interface Palette {
  ink: string;
  ink2: string;
  ink3: string;
  ink4: string;
  line: string;
  blue: string;
  bgStage: string;
  rainPx: string;
}

function readThemePalette(): Palette {
  const cs = getComputedStyle(document.documentElement);
  return {
    ink: cs.getPropertyValue('--ink').trim() || '#09090B',
    ink2: cs.getPropertyValue('--ink-2').trim() || '#3F3F46',
    ink3: cs.getPropertyValue('--ink-3').trim() || '#71717A',
    ink4: cs.getPropertyValue('--ink-4').trim() || '#A1A1AA',
    line: cs.getPropertyValue('--line').trim() || '#E8E8EE',
    blue: cs.getPropertyValue('--blue').trim() || '#2563EB',
    bgStage: cs.getPropertyValue('--bg-stage').trim() || '#F4F5F7',
    rainPx: cs.getPropertyValue('--rain-px').trim() || '15, 23, 42',
  };
}

export function DrawingWaitStage({ kind, title, progress, timeoutSec = 600, onRetryLow }: DrawingWaitStageProps) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [elapsedMs, setElapsedMs] = useState(0);
  const [previewOpen, setPreviewOpen] = useState(false);
  const ledHead = Math.floor(elapsedMs * 0.012) % 22;
  const elapsedSec = Math.floor(progress?.elapsedSec ?? elapsedMs / 1000);
  const received = progress ? progress.textChars + progress.thinkChars : 0;
  const idleSec = Math.floor(progress?.idleSec ?? 0);
  const silentSec = received === 0 ? Math.max(idleSec, elapsedSec) : idleSec;
  const stalled = !!progress && silentSec >= 35;
  let progressHint = '';
  if (progress && progress.httpStatus >= 400) {
    progressHint = '接口返回异常，正在处理';
  } else if (progress?.httpStatus === 200 && received === 0) {
    progressHint = '连接已建立，等待首字输出';
  } else if (!stalled) {
    progressHint = idleSec > 0 ? `已静默 ${idleSec}s` : received > 0 ? '刚刚仍在输出' : '等待输出';
  }

  useEffect(() => {
    const start = performance.now();
    const id = window.setInterval(() => setElapsedMs(performance.now() - start), 100);
    return () => window.clearInterval(id);
  }, [kind]);

  // Blueprint Canvas Plotter Animation
  useEffect(() => {
    const host = hostRef.current;
    const canvas = canvasRef.current;
    if (!host || !canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
    let reducedMotion = motionQuery.matches;
    let pal = readThemePalette();

    const sizeState = { w: 480, h: 270, dpr: Math.min(window.devicePixelRatio || 1, 2) };
    const syncSize = () => {
      const rect = host.getBoundingClientRect();
      sizeState.w = Math.max(240, Math.floor(rect.width));
      sizeState.h = Math.max(180, Math.floor(rect.height));
      sizeState.dpr = Math.min(window.devicePixelRatio || 1, 2);
      canvas.width = Math.floor(sizeState.w * sizeState.dpr);
      canvas.height = Math.floor(sizeState.h * sizeState.dpr);
    };
    syncSize();

    const ro = new ResizeObserver(syncSize);
    ro.observe(host);

    const mo = new MutationObserver(() => {
      pal = readThemePalette();
    });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });

    const pxStep = 8;
    const tileCols = 52;
    const tileRows = 28;
    const tiles = Array.from({ length: tileCols * tileRows }, (_, idx) => ({
      phase: ((idx * 37) % 97) / 97,
      speed: 0.4 + ((idx * 13) % 19) * 0.05,
      accent: idx % 17 === 0,
    }));

    const start = performance.now();
    let raf = 0;

    const drawFrame = (now: number) => {
      const { w, h, dpr } = sizeState;
      const t = reducedMotion ? 1.25 : (now - start) / 1000;

      ctx.save();
      ctx.scale(dpr, dpr);
      ctx.clearRect(0, 0, w, h);

      // 1. Blueprint Coordinate Grid
      const minor = 24;
      const major = 96;
      ctx.lineWidth = 1;
      ctx.strokeStyle = `rgba(${pal.rainPx}, 0.055)`;
      ctx.beginPath();
      for (let x = minor; x < w; x += minor) {
        ctx.moveTo(x + 0.5, 0);
        ctx.lineTo(x + 0.5, h);
      }
      for (let y = minor; y < h; y += minor) {
        ctx.moveTo(0, y + 0.5);
        ctx.lineTo(w, y + 0.5);
      }
      ctx.stroke();

      ctx.strokeStyle = `rgba(${pal.rainPx}, 0.11)`;
      ctx.beginPath();
      for (let x = major; x < w; x += major) {
        ctx.moveTo(x + 0.5, 0);
        ctx.lineTo(x + 0.5, h);
      }
      for (let y = major; y < h; y += major) {
        ctx.moveTo(0, y + 0.5);
        ctx.lineTo(w, y + 0.5);
      }
      ctx.stroke();

      // 2. Dubias Pixel Crystallization Tiles
      const cols = Math.min(tileCols, Math.ceil(w / pxStep));
      const rows = Math.min(tileRows, Math.ceil(h / pxStep));
      for (let r = 0; r < rows; r++) {
        for (let c = 0; c < cols; c++) {
          const tile = tiles[(r * tileCols + c) % tiles.length];
          const pulse = Math.sin(t * tile.speed + tile.phase * Math.PI * 2);
          if (pulse > 0.72) {
            const alpha = ((pulse - 0.72) / 0.28) * (tile.accent ? 0.22 : 0.12);
            ctx.fillStyle = tile.accent ? pal.blue : `rgba(${pal.rainPx}, ${alpha.toFixed(3)})`;
            if (tile.accent) ctx.globalAlpha = alpha;
            ctx.fillRect(c * pxStep + 1, r * pxStep + 1, pxStep - 2, pxStep - 2);
            ctx.globalAlpha = 1;
          }
        }
      }

      const cx = w * 0.5;
      const cy = h * 0.5;
      const scale = Math.min(w, h) * 0.34;

      if (kind === '2d') {
        // 3a. Procedural 2D Pen-Plotter Vector Drafts (concentric arcs + bezier curves + crosshairs)
        ctx.strokeStyle = `rgba(${pal.rainPx}, 0.16)`;
        ctx.lineWidth = 1;
        ctx.setLineDash([4, 4]);
        ctx.beginPath();
        ctx.arc(cx, cy, scale * 0.96, 0, Math.PI * 2);
        ctx.stroke();
        ctx.setLineDash([]);

        // Animated sweeping plotter arc
        const arcStart = t * 0.85;
        const arcSpan = 1.45 + Math.sin(t * 1.1) * 0.55;
        ctx.strokeStyle = pal.blue;
        ctx.globalAlpha = 0.48;
        ctx.lineWidth = 1.5;
        ctx.beginPath();
        ctx.arc(cx, cy, scale * 0.72, arcStart, arcStart + arcSpan);
        ctx.stroke();
        ctx.globalAlpha = 1;

        // Tracing Bezier draft spline
        const p0x = cx - scale * 1.05;
        const p0y = cy + Math.sin(t * 0.8) * scale * 0.28;
        const c1x = cx - scale * 0.35;
        const c1y = cy - Math.cos(t * 1.1) * scale * 0.85;
        const c2x = cx + scale * 0.35;
        const c2y = cy + Math.cos(t * 0.95) * scale * 0.85;
        const p3x = cx + scale * 1.05;
        const p3y = cy - Math.sin(t * 0.8) * scale * 0.28;

        ctx.strokeStyle = `rgba(${pal.rainPx}, 0.28)`;
        ctx.lineWidth = 1.35;
        ctx.beginPath();
        ctx.moveTo(p0x, p0y);
        ctx.bezierCurveTo(c1x, c1y, c2x, c2y, p3x, p3y);
        ctx.stroke();

        // Tangent control handles
        ctx.strokeStyle = `rgba(${pal.rainPx}, 0.14)`;
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(p0x, p0y);
        ctx.lineTo(c1x, c1y);
        ctx.moveTo(p3x, p3y);
        ctx.lineTo(c2x, c2y);
        ctx.stroke();

        // Moving pen-plotter head node along cubic bezier
        const u = (Math.sin(t * 1.15) + 1) * 0.5;
        const iu = 1 - u;
        const hx =
          iu * iu * iu * p0x +
          3 * iu * iu * u * c1x +
          3 * iu * u * u * c2x +
          u * u * u * p3x;
        const hy =
          iu * iu * iu * p0y +
          3 * iu * iu * u * c1y +
          3 * iu * u * u * c2y +
          u * u * u * p3y;

        ctx.strokeStyle = pal.blue;
        ctx.globalAlpha = 0.45;
        ctx.beginPath();
        ctx.moveTo(hx - 10, hy);
        ctx.lineTo(hx + 10, hy);
        ctx.moveTo(hx, hy - 10);
        ctx.lineTo(hx, hy + 10);
        ctx.stroke();
        ctx.fillStyle = pal.blue;
        ctx.globalAlpha = 0.85;
        ctx.fillRect(hx - 2.5, hy - 2.5, 5, 5);
        ctx.globalAlpha = 1;
      } else {
        // 3b. Procedural 3D Wireframe Orbit & Mesh Projection
        const rotY = t * 0.72;
        const rotX = 0.48 + Math.sin(t * 0.45) * 0.22;
        const cosY = Math.cos(rotY);
        const sinY = Math.sin(rotY);
        const cosX = Math.cos(rotX);
        const sinX = Math.sin(rotX);

        const verts: Array<[number, number, number]> = [
          [-1, -1, -1],
          [1, -1, -1],
          [1, 1, -1],
          [-1, 1, -1],
          [-1, -1, 1],
          [1, -1, 1],
          [1, 1, 1],
          [-1, 1, 1],
          [0, 1.55, 0],
          [0, -1.55, 0],
        ];
        const edges: Array<[number, number]> = [
          [0, 1], [1, 2], [2, 3], [3, 0],
          [4, 5], [5, 6], [6, 7], [7, 4],
          [0, 4], [1, 5], [2, 6], [3, 7],
          [8, 2], [8, 3], [8, 6], [8, 7],
          [9, 0], [9, 1], [9, 4], [9, 5],
        ];

        const proj = verts.map(([vx, vy, vz]) => {
          const x1 = vx * cosY - vz * sinY;
          const z1 = vx * sinY + vz * cosY;
          const y2 = vy * cosX - z1 * sinX;
          const z2 = vy * sinX + z1 * cosX;
          const persp = 3.2 / (3.2 - z2 * 0.55);
          return [cx + x1 * scale * 0.56 * persp, cy + y2 * scale * 0.56 * persp] as [number, number];
        });

        // Equatorial orbital ring
        ctx.strokeStyle = `rgba(${pal.rainPx}, 0.14)`;
        ctx.setLineDash([3, 4]);
        ctx.beginPath();
        ctx.ellipse(cx, cy, scale * 1.05, scale * 0.36, -0.18, 0, Math.PI * 2);
        ctx.stroke();
        ctx.setLineDash([]);

        ctx.strokeStyle = `rgba(${pal.rainPx}, 0.25)`;
        ctx.lineWidth = 1.15;
        ctx.beginPath();
        for (const [a, b] of edges) {
          ctx.moveTo(proj[a][0], proj[a][1]);
          ctx.lineTo(proj[b][0], proj[b][1]);
        }
        ctx.stroke();

        ctx.fillStyle = pal.blue;
        ctx.globalAlpha = 0.72;
        for (const [px, py] of proj) {
          ctx.fillRect(px - 2, py - 2, 4, 4);
        }
        ctx.globalAlpha = 1;
      }

      // 4. Sweeping Vertical & Horizontal Laser Scanline
      if (!reducedMotion) {
        const scanX = ((t * 95) % (w + 120)) - 60;
        const grad = ctx.createLinearGradient(scanX - 48, 0, scanX + 2, 0);
        grad.addColorStop(0, `rgba(${pal.rainPx}, 0)`);
        grad.addColorStop(1, `rgba(${pal.rainPx}, 0.08)`);
        ctx.fillStyle = grad;
        ctx.fillRect(scanX - 48, 0, 50, h);

        ctx.strokeStyle = pal.blue;
        ctx.globalAlpha = 0.32;
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(scanX + 0.5, 0);
        ctx.lineTo(scanX + 0.5, h);
        ctx.stroke();
        ctx.globalAlpha = 1;
      }

      ctx.restore();
      if (!reducedMotion) {
        raf = requestAnimationFrame(drawFrame);
      }
    };

    const onMotionChange = (ev: MediaQueryListEvent) => {
      reducedMotion = ev.matches;
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(drawFrame);
    };
    motionQuery.addEventListener?.('change', onMotionChange);

    raf = requestAnimationFrame(drawFrame);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
      mo.disconnect();
      motionQuery.removeEventListener?.('change', onMotionChange);
    };
  }, [kind]);

  return (
    <div ref={hostRef} className="dws-stage">
      <canvas ref={canvasRef} className="dws-canvas" />

      <div className="dws-card">
        <div className="dws-card-head">
          <span className="dws-ring" aria-hidden="true">
            <span className="dws-ring-core" />
          </span>
          <span className="dws-heading" role="status">
            正在生成 {(progress?.kind ?? kind).toUpperCase()} 画面
          </span>
        </div>

        {title && !previewOpen && (
          <div className="dws-topic" title={title}>
            <span>🎲</span>
            <span>{title}</span>
          </div>
        )}

        <div className="dws-progress mono">
          {received > 0 && `已收到 ${received} 字 · `}
          {progressHint && `${progressHint} · `}
          {elapsedSec}s / {timeoutSec}s
        </div>
        {stalled && (
          <div className="dws-stall">
            <span role="status">已静默 {silentSec}s，暂未收到新内容（仍在等待）</span>
            {onRetryLow && <button className="btn-line" onClick={onRetryLow}>低思考重试（更快）</button>}
          </div>
        )}
        {progress && (
          <>
            <button className="btn-quiet" aria-expanded={previewOpen} onClick={() => setPreviewOpen(!previewOpen)}>
              {previewOpen ? '收起实时输出' : '查看实时输出'}
            </button>
            {previewOpen && <pre className="mono audit-output">{progress.preview || '暂无输出'}</pre>}
          </>
        )}
        <div className="dws-led-bar" aria-hidden="true">
          {Array.from({ length: 22 }, (_, i) => {
            const dist = (i - ledHead + 22) % 22;
            const cls =
              dist === 0
                ? 'dws-led-seg head'
                : dist > 16
                  ? 'dws-led-seg lit'
                  : 'dws-led-seg';
            return <span key={i} className={cls} />;
          })}
        </div>
      </div>
    </div>
  );
}
