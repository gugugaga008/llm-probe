import React, { useEffect, useRef } from 'react';

export const BUILTIN_BRANDS: Array<[string, string]> = [
  ['openai', 'OpenAI / GPT'],
  ['anthropic', 'Anthropic / Claude'],
  ['gemini', 'Google / Gemini'],
  ['kimi', 'Moonshot / Kimi'],
  ['deepseek', 'DeepSeek'],
  ['qwen', 'Qwen / 通义'],
  ['glm', 'Zhipu / GLM'],
  ['grok', 'xAI / Grok'],
  ['mistral', 'Mistral'],
  ['minimax', 'MiniMax'],
  ['step', 'StepFun / 阶跃'],
  ['seed', 'Doubao / Seed'],
  ['hunyuan', 'Tencent / 混元'],
  ['llama', 'Meta / Llama'],
  ['relay', '通用中转站'],
];

const KNOWN_BRANDS = new Set(BUILTIN_BRANDS.map(([k]) => k));

/**
 * Bespoke ModelLens 镜测 mark: Monochrome Editorial × Optical Instrument.
 * Rounded-square optical aperture frame + inner precision lens ring + 2x2 pixel-prism reticle.
 */
export function ModelLensLogo({ size = 22 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      style={{ flexShrink: 0, display: 'block' }}
      aria-hidden="true"
    >
      <rect x="2.25" y="2.25" width="19.5" height="19.5" rx="5" stroke="currentColor" strokeWidth="1.65" />
      <circle cx="12" cy="12" r="5.6" stroke="currentColor" strokeWidth="1.5" />
      <path
        d="M12 4.1V6.15M12 17.85V19.9M4.1 12H6.15M17.85 12H19.9"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
      />
      <rect x="9.9" y="9.9" width="1.8" height="1.8" rx="0.35" fill="currentColor" />
      <rect x="12.3" y="9.9" width="1.8" height="1.8" rx="0.35" fill="currentColor" fillOpacity="0.42" />
      <rect x="9.9" y="12.3" width="1.8" height="1.8" rx="0.35" fill="currentColor" fillOpacity="0.42" />
      <rect x="12.3" y="12.3" width="1.8" height="1.8" rx="0.35" fill="currentColor" />
    </svg>
  );
}

/**
 * Infer canonical brand key from model ID and/or family name, stripping leading routing namespaces.
 */
export function inferModelBrand(model?: string, family?: string, fallback?: string): string {
  const rawModel = (model || '').trim();
  // Strip one or more leading routing namespaces like auto/, group/, openai/, com-magpie/auto/, etc.
  const strippedModel = rawModel.replace(/^(?:[a-z0-9_.-]+\/)+/i, '');
  const haystack = `${strippedModel} ${family || ''}`.toLowerCase();

  if (/(kimi|moonshot)/.test(haystack)) return 'kimi';
  if (/deepseek/.test(haystack)) return 'deepseek';
  if (/(claude|anthropic)/.test(haystack)) return 'anthropic';
  if (/(gemini|google|gemma|helium|hydrogen|neon|carbon)/.test(haystack)) return 'gemini';
  if (/(qwen|tongyi|qwq)/.test(haystack)) return 'qwen';
  if (/(glm|zhipu|chatglm)/.test(haystack)) return 'glm';
  if (/(grok|xai)/.test(haystack)) return 'grok';
  if (/(mistral|mixtral|codestral)/.test(haystack)) return 'mistral';
  if (/(minimax|abab)/.test(haystack)) return 'minimax';
  if (/step/.test(haystack)) return 'step';
  if (/(doubao|seed)/.test(haystack)) return 'seed';
  if (/hunyuan/.test(haystack)) return 'hunyuan';
  if (/(llama|meta)/.test(haystack)) return 'llama';
  if (/(gpt|openai|astra|sol|luna|terra|\bo1\b|\bo3\b|\bo4\b)/.test(haystack)) return 'openai';

  const fb = (fallback || '').trim().toLowerCase();
  if (fb && KNOWN_BRANDS.has(fb)) return fb;
  return 'relay';
}

/**
 * Normalize an untrusted/generated SVG string so it scales cleanly inside responsive exhibit & lightbox containers.
 */
export function normalizeSvgForDisplay(svg: string): string {
  if (!svg || typeof svg !== 'string') return '';
  const trimmed = svg.trim();
  if (!trimmed) return '';

  return trimmed.replace(/<svg\b([^>]*)>/i, (_full, rawAttrs: string) => {
    let attrs = rawAttrs || '';
    const viewBoxMatch = attrs.match(/\bviewBox\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/i);
    const existingViewBox = (viewBoxMatch?.[1] ?? viewBoxMatch?.[2] ?? viewBoxMatch?.[3] ?? '').trim();

    const widthMatch = attrs.match(/(?:^|\s)width\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/i);
    const heightMatch = attrs.match(/(?:^|\s)height\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/i);
    const rawW = (widthMatch?.[1] ?? widthMatch?.[2] ?? widthMatch?.[3] ?? '').trim();
    const rawH = (heightMatch?.[1] ?? heightMatch?.[2] ?? heightMatch?.[3] ?? '').trim();

    // Strip fixed root width/height & existing preserveAspectRatio without touching stroke-width
    attrs = attrs
      .replace(/(?:^|\s)(?:width|height)\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, '')
      .replace(/(?:^|\s)preserveAspectRatio\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, '')
      .trim();

    if (!existingViewBox) {
      const parseDim = (v: string): number => {
        if (!v || v.includes('%')) return NaN;
        const n = parseFloat(v.replace(/[a-z]+$/i, ''));
        return Number.isFinite(n) && n > 0 ? n : NaN;
      };
      const w = parseDim(rawW);
      const h = parseDim(rawH);
      const vb = Number.isFinite(w) && Number.isFinite(h) ? `0 0 ${w} ${h}` : '0 0 800 500';
      attrs = `${attrs} viewBox="${vb}"`.trim();
    }

    attrs = `${attrs} preserveAspectRatio="xMidYMid meet"`.trim();
    return `<svg ${attrs}>`;
  });
}

export function BrandIcon({
  brand,
  model,
  family,
  customIcon,
  size = 16,
}: {
  brand?: string;
  model?: string;
  family?: string;
  customIcon?: string;
  size?: number;
}) {
  if (customIcon) {
    return (
      <img
        src={customIcon}
        alt=""
        style={{ width: size, height: size, borderRadius: 3, objectFit: 'contain', flexShrink: 0 }}
      />
    );
  }

  const normalizedBrand = (brand || '').trim().toLowerCase();
  const resolved =
    model || family
      ? inferModelBrand(model, family, normalizedBrand)
      : KNOWN_BRANDS.has(normalizedBrand)
        ? normalizedBrand
        : inferModelBrand(brand, undefined, 'relay');

  const commonSvgProps = {
    width: size,
    height: size,
    viewBox: '0 0 24 24',
    style: { flexShrink: 0, display: 'block' } as React.CSSProperties,
    'aria-hidden': true as const,
  };

  switch (resolved) {
    case 'openai':
      return (
        <svg {...commonSvgProps} fill="currentColor">
          <path d="M22.282 9.821a5.985 5.985 0 0 0-.516-4.91 6.046 6.046 0 0 0-6.51-2.9A6.065 6.065 0 0 0 4.981 4.18a5.985 5.985 0 0 0-3.998 2.9 6.046 6.046 0 0 0 .743 7.097 5.98 5.98 0 0 0 .51 4.911 6.051 6.051 0 0 0 6.515 2.9A5.985 5.985 0 0 0 13.26 24a6.056 6.056 0 0 0 5.772-4.206 5.99 5.99 0 0 0 3.997-2.9 6.056 6.056 0 0 0-.747-7.073zM13.26 22.43a4.476 4.476 0 0 1-2.876-1.04l.141-.081 4.779-2.758a.795.795 0 0 0 .392-.681v-6.737l2.02 1.168a.071.071 0 0 1 .038.052v5.583a4.504 4.504 0 0 1-4.494 4.494zM3.6 18.304a4.47 4.47 0 0 1-.535-3.014l.142.085 4.783 2.759a.771.771 0 0 0 .78 0l5.843-3.369v2.332a.08.08 0 0 1-.033.062L9.74 19.95a4.5 4.5 0 0 1-6.14-1.646zM2.34 7.896a4.485 4.485 0 0 1 2.366-1.973V11.6a.766.766 0 0 0 .388.676l5.815 3.355-2.02 1.168a.076.076 0 0 1-.071 0l-4.83-2.786A4.504 4.504 0 0 1 2.34 7.872zm16.597 3.855l-5.833-3.387L15.119 7.2a.076.076 0 0 1 .071 0l4.83 2.791a4.494 4.494 0 0 1-.676 8.105v-5.678a.79.79 0 0 0-.407-.667zm2.01-3.023l-.141-.085-4.774-2.782a.776.776 0 0 0-.785 0L9.409 9.23V6.897a.066.066 0 0 1 .028-.061l4.83-2.787a4.5 4.5 0 0 1 6.68 4.66zm-12.64 4.135l-2.02-1.164a.08.08 0 0 1-.038-.057V6.075a4.5 4.5 0 0 1 7.375-3.453l-.142.08L8.704 5.46a.795.795 0 0 0-.393.681zm1.097-2.365l2.602-1.5 2.607 1.5v2.999l-2.597 1.5-2.607-1.5z" />
        </svg>
      );
    case 'anthropic':
      return (
        <svg {...commonSvgProps} fill="currentColor">
          <path d="M13.827 3.52h3.603L24 20.48h-3.603l-6.57-16.96zm-7.258 0h3.767L16.906 20.48h-3.674l-1.343-3.461H5.017l-1.344 3.46H0L6.57 3.522zm1.04 10.228h3.112L9.165 9.72 7.61 13.748z" />
        </svg>
      );
    case 'gemini':
      return (
        <svg {...commonSvgProps} fill="currentColor">
          <path d="M12 2C12.8 7.6 16.4 11.2 22 12C16.4 12.8 12.8 16.4 12 22C11.2 16.4 7.6 12.8 2 12C7.6 11.2 11.2 7.6 12 2Z" />
        </svg>
      );
    case 'kimi':
      // Moonshot crescent + orbital K spark
      return (
        <svg {...commonSvgProps} fill="none">
          <path
            d="M15.8 4.4A8.2 8.2 0 1 0 19.6 15.8A6.6 6.6 0 1 1 15.8 4.4Z"
            fill="currentColor"
          />
          <path
            d="M15.2 6.8V14.4M15.2 10.6L19.8 6.8M16.8 9.4L20.2 14.4"
            stroke="currentColor"
            strokeWidth="1.9"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          <circle cx="19.5" cy="4.3" r="1.15" fill="currentColor" />
        </svg>
      );
    case 'deepseek':
      // Stylized whale silhouette with dorsal fin & eye
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">
          <path d="M4.2 13.4C4.2 8.8 8.3 6.2 13.2 6.6C16.8 6.9 19.5 9.1 20.6 12.4C19.3 15.4 16 17.5 11.5 17.5C7.9 17.5 5.4 16 4.2 13.4Z" />
          <path d="M4.3 13.4C2.7 12.6 1.8 11.1 2 9.3C3 10.2 4 10.8 5.2 10.8" />
          <path d="M11.6 6.6C11.9 4.9 13 3.7 14.4 3.4C14.3 4.8 14.7 5.8 15.5 6.8" />
          <circle cx="16.2" cy="11.2" r="1" fill="currentColor" stroke="none" />
        </svg>
      );
    case 'qwen':
      // Hexagonal Q / spark
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
          <polygon points="12 2.4 20.4 7.2 20.4 16.8 12 21.6 3.6 16.8 3.6 7.2" />
          <circle cx="11.6" cy="11.6" r="3.4" />
          <path d="M14.1 14.1L17.4 17.4" />
        </svg>
      );
    case 'glm':
      // Zhipu geometric Z / crystal prism
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="1.85" strokeLinecap="round" strokeLinejoin="round">
          <polygon points="12 2.5 21 7.6 21 16.4 12 21.5 3 16.4 3 7.6" />
          <path d="M8 8.3H16L8 15.7H16" />
        </svg>
      );
    case 'grok':
      // xAI orbital ring + diagonal slash
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <ellipse cx="12" cy="12" rx="9.2" ry="4.4" transform="rotate(-35 12 12)" />
          <path d="M7.2 18.8L16.8 5.2" />
        </svg>
      );
    case 'mistral':
      // Distinctive pixel M bars
      return (
        <svg {...commonSvgProps} fill="currentColor">
          <rect x="3" y="4" width="3.2" height="3.2" />
          <rect x="17.8" y="4" width="3.2" height="3.2" />
          <rect x="3" y="7.2" width="6.4" height="3.2" />
          <rect x="14.6" y="7.2" width="6.4" height="3.2" />
          <rect x="3" y="10.4" width="18" height="3.2" />
          <rect x="3" y="13.6" width="3.2" height="3.2" />
          <rect x="10.4" y="13.6" width="3.2" height="3.2" />
          <rect x="17.8" y="13.6" width="3.2" height="3.2" />
          <rect x="2.2" y="16.8" width="4.8" height="3.2" />
          <rect x="17" y="16.8" width="4.8" height="3.2" />
        </svg>
      );
    case 'minimax':
      // Clean waveform M
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M2.5 16.5V9.5C2.5 7.5 4.9 6.7 6 8.3L8.8 12.6C9.5 13.7 11.1 13.7 11.8 12.6L12.2 12C12.9 10.9 14.5 10.9 15.2 12L18 16.2C19.1 17.8 21.5 17 21.5 15V7.5" />
          <circle cx="12" cy="5.2" r="1.2" fill="currentColor" stroke="none" />
        </svg>
      );
    case 'step':
      // StepFun stepped geometric star
      return (
        <svg {...commonSvgProps} fill="currentColor">
          <path d="M11 2H13V6H16V8H18V11H22V13H18V16H16V18H13V22H11V18H8V16H6V13H2V11H6V8H8V6H11V2ZM9.5 9.5V14.5H14.5V9.5H9.5Z" />
        </svg>
      );
    case 'seed':
      // Doubao / Seed petal-circle rosette
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <circle cx="12" cy="12" r="9" />
          <path d="M12 3.4C14.2 6.2 14.2 9.8 12 12C9.8 9.8 9.8 6.2 12 3.4Z" />
          <path d="M12 20.6C9.8 17.8 9.8 14.2 12 12C14.2 14.2 14.2 17.8 12 20.6Z" />
          <path d="M3.4 12C6.2 9.8 9.8 9.8 12 12C9.8 14.2 6.2 14.2 3.4 12Z" />
          <path d="M20.6 12C17.8 14.2 14.2 14.2 12 12C14.2 9.8 17.8 9.8 20.6 12Z" />
        </svg>
      );
    case 'hunyuan':
      // Tencent double-swirl
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
          <path d="M12 3.2A8.8 8.8 0 0 1 20.4 14.5A4.6 4.6 0 0 1 12 12A4.6 4.6 0 0 0 3.6 9.5A8.8 8.8 0 0 1 12 3.2Z" />
          <path d="M12 20.8A8.8 8.8 0 0 1 3.6 9.5A4.6 4.6 0 0 1 12 12A4.6 4.6 0 0 0 20.4 14.5A8.8 8.8 0 0 1 12 20.8Z" />
          <circle cx="8.2" cy="9.2" r="1.1" fill="currentColor" stroke="none" />
          <circle cx="15.8" cy="14.8" r="1.1" fill="currentColor" stroke="none" />
        </svg>
      );
    case 'llama':
      // Meta infinity loop
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M7.2 16.8C4.4 16.8 2.6 14.5 2.6 11.8C2.6 8.8 4.8 6.8 7.5 6.8C10.1 6.8 11.5 9.3 12.6 11.5C13.7 13.7 15.1 16.8 17.5 16.8C20 16.8 21.4 14.6 21.4 12C21.4 9.1 19.6 6.8 16.9 6.8C14.7 6.8 13.3 8.5 12.3 10.3" />
        </svg>
      );
    default:
      // Clean isometric cube fallback ('relay')
      return (
        <svg {...commonSvgProps} fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
          <path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z" />
          <polyline points="3.27 6.96 12 12.01 20.73 6.96" />
          <line x1="12" y1="22.08" x2="12" y2="12" />
        </svg>
      );
  }
}

export function EyeIcon({ open }: { open: boolean }) {
  return open ? (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9">
      <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24" />
      <line x1="1" y1="1" x2="23" y2="23" />
    </svg>
  ) : (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9">
      <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
      <circle cx="12" cy="12" r="3" />
    </svg>
  );
}

const PIXEL_SPRITES: Record<string, string[]> = {
  openai: [
    '....XXXXXX......', '..XX......XX....', '.X...XXXX...X...', '.X..X....X..XX..',
    'X..X..XX..X...X.', 'X..X.X..X.X...X.', 'X...XX..XX..X.X.', '.XX....X....X.X.',
    '.X.X....X....XX.', '.X.X..XX..XX...X', '.X...X.X..X.X..X', '.X...X..XX..X..X',
    '..XX..X....X..X.', '...X...XXXX...X.', '....XX......XX..', '......XXXXXX....',
  ],
  anthropic: [
    '................', '.....XX...XX....', '.....XX...XX....', '....XXX...XXX...',
    '....XXXX...XX...', '...XX.XX...XXX..', '...XX..XX...XX..', '..XX...XX...XXX.',
    '..XXXXXXXX...XX.', '.XX.....XX...XXX', '.XX.....XXX...XX', 'XX.......XX...XX',
    'XX.......XX...XX', '................', '................', '................',
  ],
  qwen: [
    '.....XXXXXX.....', '...XX......XX...', '..X..XXXXXX..X..', '.X..X......X..X.',
    '.X.X..XXXX..X.X.', 'X..X.X....X.X..X', 'X..X.X.XX.X.X..X', 'X..X.X.XX.X.X..X',
    'X..X.X....X.X..X', '.X.X..XXXX..X.X.', '.X..X....XX...X.', '..X..XXXX..XX...',
    '...XX......XXX..', '.....XXXXXX..XX.', '.............XX.', '................',
  ],
  gemini: [
    '.......XX.......', '.......XX.......', '......XXXX......', '......XXXX......',
    '.....XXXXXX.....', '....XXXXXXXX....', '..XXXXXXXXXXXX..', 'XXXXXXXXXXXXXXXX',
    'XXXXXXXXXXXXXXXX', '..XXXXXXXXXXXX..', '....XXXXXXXX....', '.....XXXXXX.....',
    '......XXXX......', '......XXXX......', '.......XX.......', '.......XX.......',
  ],
  kimi: [
    '.....XXXXX..XX..', '...XXXXXXX..XX..', '..XXXX..........', '.XXXX.....XX.XX.',
    '.XXXX.....XXXX..', 'XXXX......XXX...', 'XXXX......XXXX..', 'XXXX......XX.XX.',
    'XXXX......XX..XX', 'XXXX............', '.XXXX...........', '.XXXX...........',
    '..XXXX....XX....', '...XXXXXXXX.....', '.....XXXXX......', '................',
  ],
  deepseek: [
    '........XXX.....', '.......XX.XX....', '.....XXXXXXXX...', '.X..XXXXXXXXXX..',
    'XX.XXXXXXXXXXXX.', 'XXXXXXXXXXX..XXX', '.XXXXXXXXXXXXXXX', '..XXXXXXXXXXXXXX',
    '...XXXXXXXXXXXX.', '....XXXXXXXXXX..', '.....XXXXXXXX...', '.......XXXX.....',
    '................', '................', '................', '................',
  ],
  glm: [
    '.....XXXXXX.....', '...XX......XX...', '..X..XXXXXX..X..', '.X...XXXXXX...X.',
    'X........XX....X', 'X.......XX.....X', 'X......XX......X', 'X.....XX.......X',
    'X....XX........X', 'X...XX.........X', 'X..XXXXXXXXXX..X', '.X.XXXXXXXXXX.X.',
    '..X..........X..', '...XX......XX...', '.....XXXXXX.....', '................',
  ],
  grok: [
    '...........XXXX.', '.........XXXXX..', '.......XXXXX....', '.....XXXXX..XX..',
    '...XXXXX.....XX.', '..XXXX........XX', '.XXX..........XX', 'XXX..........XXX',
    'XX.........XXXX.', 'XX.......XXXXX..', 'XX.....XXXXX....', '.XX..XXXXX......',
    '..XXXXXX........', 'XXXX............', '................', '................',
  ],
  mistral: [
    '................', '..XX........XX..', '..XX........XX..', '..XXXX....XXXX..',
    '..XXXX....XXXX..', '..XXXXXXXXXXXX..', '..XXXXXXXXXXXX..', '..XX...XX...XX..',
    '..XX...XX...XX..', '.XXXX......XXXX.', '.XXXX......XXXX.', '................',
    '................', '................', '................', '................',
  ],
  minimax: [
    '.......XX.......', '................', '..XXX......XXX..', '.XXXXX....XXXXX.',
    '.XX.XX....XX.XX.', 'XX...XX..XX...XX', 'XX...XX..XX...XX', 'XX....XXXX....XX',
    'XX.....XX.....XX', 'XX............XX', 'XX............XX', 'XX............XX',
    '................', '................', '................', '................',
  ],
  step: [
    '......XXXX......', '......XXXX......', '....XXXXXXXX....', '....XXXXXXXX....',
    '..XXXX....XXXX..', '..XXXX....XXXX..', 'XXXX........XXXX', 'XXXX........XXXX',
    'XXXX........XXXX', 'XXXX........XXXX', '..XXXX....XXXX..', '..XXXX....XXXX..',
    '....XXXXXXXX....', '....XXXXXXXX....', '......XXXX......', '......XXXX......',
  ],
};

export function PixelBrandCanvas({ sprite, size = 56, theme }: { sprite: string; size?: number; theme?: string }) {
  const ref = useRef<HTMLCanvasElement | null>(null);
  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    const key = PIXEL_SPRITES[sprite] ? sprite : inferModelBrand(sprite, undefined, 'openai');
    const sp = PIXEL_SPRITES[key] || PIXEL_SPRITES.openai;
    const activeTheme = theme ?? document.documentElement.dataset.theme;
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    const cell = canvas.width / 16;
    ctx.fillStyle = activeTheme === 'dark' ? '#F4F4F6' : activeTheme === 'warm' ? '#181613' : '#09090B';
    sp.forEach((row, y) => {
      for (let x = 0; x < 16; x++) {
        if (row[x] === 'X') ctx.fillRect(Math.floor(x * cell), Math.floor(y * cell), Math.ceil(cell), Math.ceil(cell));
      }
    });
  }, [sprite, theme, size]);

  return <canvas ref={ref} className="pixel-brand-canvas" width={size} height={size} style={{ width: size, height: size }} />;
}

export function FingerprintMosaicCanvas({
  seed,
  isBad = false,
  size = 72,
  className = 'fp-mosaic-canvas',
  tip,
}: {
  seed: string;
  isBad?: boolean;
  size?: number;
  className?: string;
  tip?: string;
}) {
  const ref = useRef<HTMLCanvasElement | null>(null);
  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    let h = 2166136261;
    const str = seed || 'modellens-fp';
    for (let i = 0; i < str.length; i++) {
      h ^= str.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    const rng = () => {
      h ^= h << 13;
      h ^= h >>> 17;
      h ^= h << 5;
      return ((h >>> 0) % 1000) / 1000;
    };
    const pal = isBad
      ? ['#F43F5E', '#FB7185', '#F97316', '#FB923C', '#FDA4AF', '#E11D48', '#FBBF24', '#9F1239']
      : ['#8B5CF6', '#A78BFA', '#60A5FA', '#38BDF8', '#F472B6', '#FB923C', '#34D399', '#C084FC', '#E879F9', '#FBBF24'];
    const g = 8;
    const cell = canvas.width / g;
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    for (let y = 0; y < g; y++) {
      for (let x = 0; x < g; x++) {
        ctx.fillStyle = pal[Math.floor(rng() * pal.length)];
        ctx.fillRect(Math.floor(x * cell), Math.floor(y * cell), Math.ceil(cell) + 1, Math.ceil(cell) + 1);
      }
    }
  }, [seed, isBad]);

  return (
    <canvas
      ref={ref}
      className={className}
      width={size}
      height={size}
      style={{ width: size, height: size }}
      data-tip={tip}
    />
  );
}

export function PixelRainCanvas({ width = 360, height = 148, active = true }: { width?: number; height?: number; active?: boolean }) {
  const ref = useRef<HTMLCanvasElement | null>(null);
  useEffect(() => {
    if (!active) return;
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    const px = 6;
    const cols = Math.floor(width / px);
    const drops = Array.from({ length: cols }, () => ({
      y: Math.random() * height,
      sp: 0.45 + Math.random() * 1.15,
      len: 3 + Math.floor(Math.random() * 6),
      a: 0.08 + Math.random() * 0.22,
    }));
    let raf = 0;
    const tick = () => {
      const rgb = getComputedStyle(document.documentElement).getPropertyValue('--rain-px').trim() || '15,23,42';
      ctx.clearRect(0, 0, width, height);
      for (let i = 0; i < cols; i++) {
        const d = drops[i];
        if (i % 2 === 0 || d.a > 0.14) {
          for (let t = 0; t < d.len; t++) {
            const yy = d.y - t * (px + 1);
            if (yy >= -px && yy <= height) {
              ctx.fillStyle = `rgba(${rgb},${((1 - t / d.len) * d.a).toFixed(3)})`;
              ctx.fillRect(i * px, Math.floor(yy / px) * px, px - 1, px - 1);
            }
          }
        }
        d.y += d.sp;
        if (d.y - d.len * px > height) {
          d.y = -Math.random() * 40;
          d.sp = 0.45 + Math.random() * 1.15;
        }
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [width, height, active]);

  return <canvas ref={ref} width={width} height={height} />;
}

export function HeroAmbientCanvas() {
  const ref = useRef<HTMLCanvasElement | null>(null);
  useEffect(() => {
    const c = ref.current;
    if (!c) return;
    const ctx = c.getContext('2d');
    if (!ctx) return;
    const px = 7;
    const cols = Math.floor(c.width / px);
    const drops = Array.from({ length: cols }, () => ({
      y: Math.random() * c.height,
      sp: 0.25 + Math.random() * 0.45,
      a: 0.04 + Math.random() * 0.1,
    }));
    let raf = 0;
    const tick = () => {
      const rgb = getComputedStyle(document.documentElement).getPropertyValue('--rain-px').trim() || '15,23,42';
      ctx.clearRect(0, 0, c.width, c.height);
      drops.forEach((d, i) => {
        if (i % 3 === 0) {
          for (let t = 0; t < 4; t++) {
            const yy = d.y - t * (px + 2);
            if (yy >= 0 && yy < c.height) {
              ctx.fillStyle = `rgba(${rgb},${((1 - t / 4) * d.a).toFixed(3)})`;
              ctx.fillRect(i * px, Math.floor(yy / px) * px, px - 2, px - 2);
            }
          }
          d.y += d.sp;
          if (d.y - 36 > c.height) d.y = -12;
        }
      });
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, []);

  return <canvas ref={ref} className="hero-ambient" width={340} height={150} />;
}
