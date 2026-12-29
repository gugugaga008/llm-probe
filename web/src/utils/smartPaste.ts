import type { Proto } from '../types';

export interface ParsedCredential {
  baseUrl?: string;
  apiKey?: string;
  proto?: Proto;
  suggestedName?: string;
  base64Decoded: boolean;
}

export function tryDecodeBase64Key(token: string): string | null {
  if (!token || token.length < 20 || token.length > 320) return null;
  if (!/^[A-Za-z0-9+/=_-]+$/.test(token)) return null;
  try {
    const std = token.replace(/-/g, '+').replace(/_/g, '/');
    const pad = std.length % 4 === 0 ? std : std + '='.repeat(4 - (std.length % 4));
    const decoded = atob(pad).trim();
    if (/^(sk-[A-Za-z0-9_-]{12,}|AIza[0-9A-Za-z_-]{20,}|cr_[A-Za-z0-9_-]{12,}|gsk_[A-Za-z0-9_-]{12,}|xai-[A-Za-z0-9_-]{12,})/.test(decoded)) {
      return decoded;
    }
    if (/https?:\/\/[^\s]+/.test(decoded) && /(sk-|AIza|cr_|gsk_|xai-)/.test(decoded)) {
      return decoded;
    }
  } catch {
    // ignore invalid base64
  }
  return null;
}

/**
 * Extracts Base URL, API Key (including Base64-encoded keys), and inferred API protocol
 * from pasted multi-line forum shares, .env blocks, curl commands, or JSON snippets.
 */
export function parseSmartText(text: string): ParsedCredential | null {
  if (!text || !text.trim()) return null;
  let working = text;
  let base64Decoded = false;

  const namedKey = text.match(
    /\b(?:(?:openai_|anthropic_|x-)?api[_-]?key|access[_-]?token|auth[_-]?token|authorization)["'`]?\s*[:=]\s*["'`]?(?:Bearer\s+)?([^\s\p{C}"'`,;]{8,})/iu
  )?.[1];
  const tokens = new Set(text.split(/[\s"'`,;:{}()[\]]+/).filter(Boolean));
  if (namedKey) tokens.add(namedKey);
  for (const tk of tokens) {
    if (/^(sk-|AIza|https?:)/i.test(tk)) continue;
    const dec = tryDecodeBase64Key(tk);
    if (dec) {
      working += '\n' + dec;
      base64Decoded = true;
    }
  }

  let baseUrl: string | undefined;
  const keyedUrlMatch = working.match(
    /(?:baseURL|base_url|apiBase|api_base|endpoint|openai_base_url|anthropic_base_url)["']?\s*[:=]\s*["']?(https?:\/\/[A-Za-z0-9.-]+(?::\d+)?(?:\/[^\s"'`,;)}\]]*)?)/i
  );
  if (keyedUrlMatch) {
    baseUrl = keyedUrlMatch[1].replace(/[.,;:]+$/, '');
  } else {
    const allUrls: string[] = [];
    const lines = working.split(/\r?\n/);
    const filtered: string[] = [];
    for (const line of lines) {
      const matches = line.match(/https?:\/\/[A-Za-z0-9.-]+(?::\d+)?(?:\/[^\s"'`,;)}\]]*)?/gi);
      if (!matches) continue;
      const isSchemaLine = /\$schema/i.test(line);
      for (const raw of matches) {
        const cleaned = raw.replace(/[.,;:]+$/, '');
        allUrls.push(cleaned);
        if (isSchemaLine || /\.json(?:[?#]|$)/i.test(cleaned) || /\/schema(?:[/?#]|$)/i.test(cleaned)) {
          continue;
        }
        filtered.push(cleaned);
      }
    }
    baseUrl = filtered[0] || allUrls[0];
  }

  const keyMatch = working.match(
    /\b(sk-ant-[A-Za-z0-9_-]{12,}|sk-proj-[A-Za-z0-9_-]{12,}|sk-[A-Za-z0-9_-]{14,}|AIza[0-9A-Za-z_-]{20,}|cr_[A-Za-z0-9_-]{12,}|gsk_[A-Za-z0-9_-]{12,}|xai-[A-Za-z0-9_-]{12,})\b/
  );
  const apiKey = base64Decoded ? keyMatch?.[1] : namedKey || keyMatch?.[1];
  if (baseUrl && apiKey && (baseUrl.includes(apiKey) || (namedKey && baseUrl.includes(namedKey)))) {
    baseUrl = baseUrl.split(/[?#]/)[0];
    if (baseUrl.includes(apiKey) || (namedKey && baseUrl.includes(namedKey))) baseUrl = undefined;
  }

  if (!baseUrl && !apiKey) return null;

  let proto: Proto | undefined;
  if (
    (baseUrl && /\/messages\b/i.test(baseUrl)) ||
    /anthropic/i.test(working) ||
    (apiKey && /^sk-ant-/i.test(apiKey))
  ) {
    proto = 'anthropic';
  } else if ((baseUrl && /\/responses\b/i.test(baseUrl)) || /\/responses\b/i.test(working) || /responses\s*api/i.test(working)) {
    proto = 'responses';
  } else if (baseUrl || apiKey) {
    proto = 'openai';
  }

  if (baseUrl) {
    baseUrl = baseUrl.replace(/\/(chat\/completions|responses|messages)\/?$/i, '');
  }

  let suggestedName: string | undefined;
  if (baseUrl) {
    try {
      const host = new URL(baseUrl).hostname.replace(/^api\./, '');
      const first = host.split('.')[0];
      if (first) suggestedName = first.charAt(0).toUpperCase() + first.slice(1);
    } catch {
      // ignore invalid URL
    }
  }

  return { baseUrl, apiKey, proto, suggestedName, base64Decoded };
}

export function normEndpointPreview(raw: string, proto: Proto): string {
  let u = (raw || '').trim().replace(/\/+$/, '');
  if (!u) return '';
  if (!/^https?:\/\//i.test(u)) u = 'https://' + u;
  const sfx =
    proto === 'responses' ? '/v1/responses' : proto === 'anthropic' ? '/v1/messages' : '/v1/chat/completions';
  if (u.endsWith('/chat/completions') || u.endsWith('/responses') || u.endsWith('/messages')) return u;
  if (u.endsWith('/v1') || u.endsWith('/openai') || u.endsWith('/v1beta')) return u + sfx.replace('/v1', '');
  return u + sfx;
}

export function chunkKey(key: string, visible: boolean): string {
  if (!key) return '未填写';
  if (visible) return key.replace(/(.{4})/gu, '$1 ').trim();
  const chars = Array.from(key);
  if (chars.length <= 6) return '••••••••';
  if (chars.length <= 12) return `${chars.slice(0, 2).join('')}••••${chars.slice(-2).join('')}`;
  return `${chars.slice(0, 7).join('')} •••• •••• ${chars.slice(-4).join('')}`;
}

export function formatTimeShort(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const now = new Date();
  const sameDay =
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate();
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  if (sameDay) return `今天 ${hh}:${mm}`;
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${m}-${day} ${hh}:${mm}`;
}

export function ttftTier(sec: number): 'fast' | 'mid' | 'slow' {
  return sec <= 0.65 ? 'fast' : sec <= 1.25 ? 'mid' : 'slow';
}

export function tpsTier(tps: number): 'fast' | 'mid' | 'slow' {
  return tps >= 80 ? 'fast' : tps >= 45 ? 'mid' : 'slow';
}

export function tierBarCol(tier: 'fast' | 'mid' | 'slow'): string {
  return tier === 'fast' ? 'var(--ok-bar)' : tier === 'mid' ? 'var(--warn-bar)' : 'var(--bad-bar)';
}

export function tierTextCls(tier: 'fast' | 'mid' | 'slow'): string {
  return tier === 'fast' ? 'sp-fast' : tier === 'mid' ? 'sp-mid' : 'sp-slow';
}

export function getAuthPct(r: { fpStatus: string; fpConfidence: number; fpDeclaredPct: number }): number {
  if (r.fpStatus === 'skipped') return 0;
  return r.fpStatus === 'ok' ? r.fpConfidence : r.fpDeclaredPct;
}

export function calcComposite(r: { fpStatus: string; fpConfidence: number; fpDeclaredPct: number; ttftText: number; tps: number }): number {
  const auth = getAuthPct(r);
  const sp = Math.min(100, Math.round((Math.max(0, 2.2 - r.ttftText) / 2.2) * 50 + (Math.min(r.tps, 120) / 120) * 50));
  if (r.fpStatus === 'skipped') return sp;
  return Math.round(auth * 0.6 + sp * 0.4);
}
