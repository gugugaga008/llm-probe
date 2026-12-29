import React, { useMemo, useState } from 'react';
import { api } from '../api/client';
import type { Channel, ModelTestResult, Proto, ProtocolProbeResult } from '../types';
import { PROTO_INFO } from '../types';
import { normEndpointPreview, parseSmartText, tryDecodeBase64Key } from '../utils/smartPaste';
import { BrandIcon, BUILTIN_BRANDS, inferModelBrand } from './Icons';

const BRAND_LABELS = new Map(BUILTIN_BRANDS);

interface SupplierModalProps {
  editing: Channel | null;
  onClose: () => void;
  onSaved: (ch: Channel, isNew: boolean) => void;
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
}

export function SupplierModal({ editing, onClose, onSaved, notify }: SupplierModalProps) {
  const [name, setName] = useState(editing?.name || '');
  const [proto, setProto] = useState<Proto>(editing?.proto || 'responses');
  const [baseUrl, setBaseUrl] = useState(editing?.baseUrl || '');
  const [apiKey, setApiKey] = useState(editing?.apiKey || '');
  const [showKey, setShowKey] = useState(false);
  const [keyAlias, setKeyAlias] = useState(editing?.keyAlias || '');
  const [modelsText, setModelsText] = useState(editing?.models.join(', ') || '');
  const [trialModel, setTrialModel] = useState('');
  const [timeoutSec, setTimeoutSec] = useState(String(editing?.timeoutSec || 60));
  const [authMode, setAuthMode] = useState<'x-api-key' | 'bearer'>(editing?.authMode || 'x-api-key');
  const [headersText, setHeadersText] = useState(
    editing?.customHeaders && Object.keys(editing.customHeaders).length
      ? JSON.stringify(editing.customHeaders)
      : ''
  );
  const [modelsPath, setModelsPath] = useState(editing?.modelsPath || '');
  const [chatPath, setChatPath] = useState(editing?.chatPath || '');

  const [smartText, setSmartText] = useState('');
  const [parsedBadges, setParsedBadges] = useState<string[] | null>(null);
  const [parseWarn, setParseWarn] = useState('');

  const [advOpen, setAdvOpen] = useState(false);
  const [epOpen, setEpOpen] = useState(false);

  const [fetchingModels, setFetchingModels] = useState(false);
  const [fetchedList, setFetchedList] = useState<string[] | null>(null);
  const [fetchedSearch, setFetchedSearch] = useState('');

  const [detecting, setDetecting] = useState(false);
  const [protoResults, setProtoResults] = useState<ProtocolProbeResult[] | null>(null);
  const [testingModels, setTestingModels] = useState(false);
  const [modelResults, setModelResults] = useState<ModelTestResult[] | null>(null);
  const [saving, setSaving] = useState(false);

  const inferredBrand = useMemo(() => {
    const firstModel =
      modelsText
        .split(',')
        .map((s) => s.trim())
        .find(Boolean) || trialModel.trim();
    if (firstModel) {
      const fromModel = inferModelBrand(firstModel, undefined, 'relay');
      if (fromModel !== 'relay') return fromModel;
    }
    return inferModelBrand(
      `${baseUrl} ${name}`,
      proto === 'anthropic' ? 'anthropic' : undefined,
      'relay'
    );
  }, [modelsText, trialModel, baseUrl, name, proto]);

  const parseHeaders = (): Record<string, string> => {
    if (!headersText.trim()) return {};
    try {
      const obj = JSON.parse(headersText);
      if (obj && typeof obj === 'object') return obj as Record<string, string>;
    } catch {
      // ignore invalid JSON until save
    }
    return {};
  };

  const applySmartParse = (raw: string) => {
    setSmartText(raw);
    if (!raw.trim()) {
      setParsedBadges(null);
      setParseWarn('');
      return;
    }
    const parsed = parseSmartText(raw);
    if (!parsed) {
      setParsedBadges(null);
      setParseWarn('未识别出有效的 Base URL 或 API 密钥');
      return;
    }
    setParseWarn('');
    const badges: string[] = [];
    if (parsed.baseUrl) {
      setBaseUrl(parsed.baseUrl);
      badges.push(`URL: ${parsed.baseUrl}`);
    }
    if (parsed.apiKey) {
      setApiKey(parsed.apiKey);
      badges.push(
        `密钥${parsed.base64Decoded ? ' (Base64已解码)' : ''}: ${parsed.apiKey.slice(0, 10)}…${parsed.apiKey.slice(-4)}`
      );
    }
    if (parsed.proto) {
      setProto(parsed.proto);
      badges.push(PROTO_INFO[parsed.proto].label);
    }
    if (parsed.suggestedName && !name.trim()) {
      setName(parsed.suggestedName);
    }
    setParsedBadges(badges);
  };

  const handleFieldSmartPaste = (e: React.ClipboardEvent<HTMLInputElement>) => {
    const pasted = e.clipboardData?.getData('text') || '';
    if (!pasted) return;
    if (
      pasted.includes('\n') ||
      (/https?:\/\//i.test(pasted) && /(sk-|AIza|cr_|gsk_|xai-)/i.test(pasted)) ||
      Boolean(tryDecodeBase64Key(pasted.trim()))
    ) {
      e.preventDefault();
      applySmartParse(pasted);
      notify('已自动分离 URL、密钥与协议类型', 'ok');
    }
  };

  const handleReadClipboard = async () => {
    try {
      const txt = await navigator.clipboard.readText();
      if (!txt.trim()) {
        notify('剪贴板为空', 'warn');
        return;
      }
      applySmartParse(txt);
      notify('已读取剪贴板并尝试解析', 'ok');
    } catch {
      notify('浏览器未授权剪贴板读取，请直接 Cmd+V 粘贴到上方框内', 'warn');
    }
  };

  const handleDetectProtocol = async () => {
    if (!baseUrl.trim()) {
      notify('请先填写 Base URL', 'warn');
      return;
    }
    setDetecting(true);
    setModelResults(null);
    try {
      const res = await api.detectProtocol({
        baseUrl,
        apiKey,
        proto,
        authMode,
        trialModel: trialModel.trim(),
        modelsPath,
        chatPath,
        customHeaders: parseHeaders(),
      });
      setProtoResults(res);
      const firstOk = res.find((r) => r.ok);
      if (firstOk) {
        setProto(firstOk.proto);
        notify(`检测到可用协议：${PROTO_INFO[firstOk.proto].label}`, 'ok');
      } else {
        notify('三种协议均未通过，请检查地址、密钥或试用模型名', 'warn');
      }
    } catch (err) {
      notify((err as Error).message, 'warn');
    } finally {
      setDetecting(false);
    }
  };

  const handleFetchModels = async () => {
    if (!baseUrl.trim()) {
      notify('请先填写 Base URL', 'warn');
      return;
    }
    setFetchingModels(true);
    try {
      const res = await api.fetchModels({
        baseUrl,
        apiKey,
        proto,
        authMode,
        modelsPath,
        customHeaders: parseHeaders(),
      });
      setFetchedList(res.models || []);
      setFetchedSearch('');
      notify(`已拉取 ${res.models?.length || 0} 个模型，请点击下方标签按需填入`, 'info');
    } catch (err) {
      notify(`拉取模型失败: ${(err as Error).message}`, 'warn');
    } finally {
      setFetchingModels(false);
    }
  };

  const handleTestModels = async (useTrialFirst: boolean) => {
    if (!baseUrl.trim()) {
      notify('请先填写 Base URL', 'warn');
      return;
    }
    const list =
      useTrialFirst && trialModel.trim()
        ? [trialModel.trim()]
        : modelsText
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean);
    if (!list.length) {
      notify('请先填入至少 1 个模型 ID 或试用模型', 'warn');
      return;
    }
    setTestingModels(true);
    setProtoResults(null);
    try {
      const res = await api.testModels({
        baseUrl,
        apiKey,
        proto,
        authMode,
        models: list,
        modelsPath,
        chatPath,
        customHeaders: parseHeaders(),
      });
      setModelResults(res);
      const okCnt = res.filter((r) => r.ok).length;
      notify(`检测完成：${okCnt}/${res.length} 个模型可用`, okCnt === res.length ? 'ok' : 'warn');
    } catch (err) {
      notify((err as Error).message, 'warn');
    } finally {
      setTestingModels(false);
    }
  };

  const currentModelSet = new Set(
    modelsText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
  );

  const toggleModelPick = (modelId: string) => {
    const list = modelsText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    const idx = list.indexOf(modelId);
    if (idx >= 0) list.splice(idx, 1);
    else list.push(modelId);
    setModelsText(list.join(', '));
  };

  const handleSave = async () => {
    if (!name.trim() || !baseUrl.trim()) {
      notify('请填写供应商名称和 Base URL', 'warn');
      return;
    }
    if (headersText.trim()) {
      try {
        JSON.parse(headersText);
      } catch {
        notify('自定义请求头不是合法 JSON', 'warn');
        return;
      }
    }
    const models = modelsText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    const payload: Partial<Channel> = {
      name: name.trim(),
      brand: inferredBrand,
      customIcon: '',
      proto,
      baseUrl: baseUrl.trim(),
      apiKey: apiKey.trim(),
      keyAlias: keyAlias.trim(),
      models: models.length ? models : ['gpt-5.4'],
      authMode,
      timeoutSec: Number(timeoutSec) || 60,
      customHeaders: parseHeaders(),
      modelsPath: modelsPath.trim(),
      chatPath: chatPath.trim(),
    };
    setSaving(true);
    try {
      const saved = editing
        ? await api.updateChannel(editing.id, payload)
        : await api.createChannel(payload);
      onSaved(saved, !editing);
    } catch (err) {
      notify((err as Error).message, 'warn');
    } finally {
      setSaving(false);
    }
  };

  const filteredFetched = (fetchedList || []).filter((m) =>
    m.toLowerCase().includes(fetchedSearch.trim().toLowerCase())
  );

  return (
    <div className="modal-mask" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="supplier-modal">
        <div className="sup-topbar">
          <div className="sup-crumb">
            <button className="sup-crumb-back" onClick={onClose} data-tip="返回">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                <polyline points="15 18 9 12 15 6" />
              </svg>
              <span>添加供应商</span>
            </button>
            <span style={{ color: 'var(--ink-4)' }}>/</span>
            <BrandIcon brand={inferredBrand} size={16} />
            <strong>{editing ? `编辑 · ${editing.name}` : '自定义供应商'}</strong>
          </div>
          <button className="btn-icon" onClick={onClose} data-tip="关闭 (Esc)">
            ✕
          </button>
        </div>

        {/* all-api-hub style Smart Paste / Clipboard / Base64 Decoder */}
        <div className="smart-paste-band">
          <div className="smart-paste-top">
            <span className="smart-paste-title">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                <path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2" />
                <rect x="8" y="2" width="8" height="4" rx="1" />
              </svg>
              智能文本 / 剪贴板解析（自动分离 URL · 密钥 · 协议 · Base64 解码）
            </span>
            <button
              type="button"
              className="btn-line"
              style={{ height: 26, fontSize: '0.75rem' }}
              onClick={handleReadClipboard}
              data-tip="直接读取系统剪贴板文本并自动拆分填入"
            >
              读取剪贴板
            </button>
          </div>
          <textarea
            className="smart-textarea"
            value={smartText}
            onChange={(e) => applySmartParse(e.target.value)}
            placeholder="粘贴一大段论坛分享、.env、curl、JSON 或 Base64 编码密钥…"
          />
          {parsedBadges && (
            <div className="parsed-pills">
              {parsedBadges.map((b, i) => (
                <span key={i} className="p-badge ok">
                  ✓ {b}
                </span>
              ))}
            </div>
          )}
          {parseWarn && (
            <div className="parsed-pills">
              <span className="p-badge warn">{parseWarn}</span>
            </div>
          )}
        </div>

        <div className="sup-body">
          <div className="form-row">
            <label className="form-lbl">名称</label>
            <div className="form-col">
              <div className="inline-bar">
                <input
                  className="input"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="例如 My GPT Relay"
                  style={{ flex: 1, minWidth: 180 }}
                />
                <span
                  className="sup-brand-badge"
                  data-tip="根据模型与地址自动匹配官方品牌图标"
                >
                  <BrandIcon brand={inferredBrand} size={14} />
                  <span>{BRAND_LABELS.get(inferredBrand) || inferredBrand}</span>
                </span>
              </div>
            </div>
          </div>

          <div className="form-row">
            <label className="form-lbl">Base URL</label>
            <div className="form-col">
              <div className="seg" style={{ alignSelf: 'flex-start' }}>
                {(['openai', 'responses', 'anthropic'] as Proto[]).map((p) => (
                  <button
                    key={p}
                    type="button"
                    className={`seg-b ${proto === p ? 'active' : ''}`}
                    onClick={() => setProto(p)}
                    data-tip={`协议终点 ${PROTO_INFO[p].path}`}
                  >
                    {PROTO_INFO[p].label}
                  </button>
                ))}
              </div>
              <input
                className="input mono"
                value={baseUrl}
                onChange={(e) => setBaseUrl(e.target.value)}
                onPaste={handleFieldSmartPaste}
                placeholder="https://.../v1"
              />
              {baseUrl.trim() && (
                <div className="mono" style={{ fontSize: '0.73rem', color: 'var(--ink-3)' }}>
                  直连终点 → {normEndpointPreview(baseUrl, proto)}
                </div>
              )}
              <div className="inline-bar">
                <button
                  type="button"
                  className="btn-line"
                  disabled={detecting}
                  onClick={handleDetectProtocol}
                  data-tip="并发试探三大协议终点，识别接口真实支持的协议"
                >
                  {detecting ? '检测中…' : '检测协议'}
                </button>
                <input
                  className="input mono"
                  value={trialModel}
                  onChange={(e) => setTrialModel(e.target.value)}
                  placeholder="试用的模型 · 留空则从供应商的模型列表中挑选"
                  style={{ flex: 1, minWidth: 180 }}
                />
                <button
                  type="button"
                  className="btn-line"
                  disabled={testingModels}
                  onClick={() => handleTestModels(false)}
                  data-tip="逐个探测已填模型的连通性与延迟"
                >
                  {testingModels ? '探测中…' : '逐个检测已选模型'}
                </button>
              </div>
              {protoResults && (
                <div className="probe-res-strip">
                  {protoResults.map((pr) => (
                    <span
                      key={pr.proto}
                      className={`p-badge ${pr.ok ? 'ok' : 'bad'}`}
                      data-tip={pr.error || pr.endpoint}
                    >
                      {pr.ok ? '✓' : '✕'} {PROTO_INFO[pr.proto].label}{' '}
                      {pr.ok ? `${pr.latencyMs}ms` : pr.statusCode ? `HTTP ${pr.statusCode}` : '失败'}
                    </span>
                  ))}
                </div>
              )}
              {modelResults && (
                <div className="probe-res-strip">
                  {modelResults.map((mr) => (
                    <span
                      key={mr.model}
                      className={`p-badge ${mr.ok ? 'ok' : 'bad'}`}
                      data-tip={mr.error || mr.returnedModel || 'OK'}
                    >
                      {mr.ok ? '✓' : '✕'} {mr.model} {mr.ok ? `· ${mr.latencyMs}ms` : '· 不可用'}
                    </span>
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="form-row">
            <label className="form-lbl">API 密钥</label>
            <div className="form-col">
              <div className="inline-bar">
                <input
                  className="input mono"
                  type={showKey ? 'text' : 'password'}
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  onPaste={handleFieldSmartPaste}
                  placeholder="粘贴 API 密钥（支持 Base64 自动解码）"
                  style={{ flex: 1 }}
                />
                <button
                  type="button"
                  className="btn-quiet"
                  onClick={() => setShowKey((s) => !s)}
                  data-tip={showKey ? '隐藏明文密钥' : '查看明文密钥'}
                >
                  {showKey ? '隐藏' : '显示'}
                </button>
              </div>
              <input
                className="input"
                value={keyAlias}
                onChange={(e) => setKeyAlias(e.target.value)}
                placeholder="名称（可选），例如 团队"
              />
            </div>
          </div>

          <div className="form-row">
            <label className="form-lbl">模型</label>
            <div className="form-col">
              <div className="inline-bar">
                <input
                  className="input mono"
                  value={modelsText}
                  onChange={(e) => setModelsText(e.target.value)}
                  placeholder="模型 ID，逗号分隔 · 例如 gpt-5.4, gpt-5.4-mini, o3"
                  style={{ flex: 1, minWidth: 200 }}
                />
                <button
                  type="button"
                  className="btn-line"
                  disabled={fetchingModels}
                  onClick={handleFetchModels}
                  data-tip="拉取 /models 到下方候选池，点击标签按需填入（绝不自动覆盖）"
                >
                  {fetchingModels ? '获取中…' : '获取模型'}
                </button>
                <button
                  type="button"
                  className="btn-line"
                  disabled={testingModels}
                  onClick={() => handleTestModels(true)}
                  data-tip="测试试用模型或已填模型的连通性"
                >
                  测试模型
                </button>
              </div>

              {fetchedList && (
                <div className="fetched-tray">
                  <div className="fetched-head">
                    <span style={{ fontSize: '0.78rem', fontWeight: 600, color: 'var(--ink-2)' }}>
                      已拉取 {fetchedList.length} 个模型（已选 {currentModelSet.size}）· 点击填入或移除
                    </span>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                      <input
                        className="input"
                        value={fetchedSearch}
                        onChange={(e) => setFetchedSearch(e.target.value)}
                        placeholder="筛选模型…"
                        style={{ height: 26, width: 150, fontSize: '0.76rem', padding: '0 8px' }}
                      />
                      <button
                        type="button"
                        className="btn-quiet"
                        style={{ height: 24, fontSize: '0.74rem' }}
                        onClick={() => setFetchedList(null)}
                      >
                        收起
                      </button>
                    </div>
                  </div>
                  <div className="fetched-chips">
                    {filteredFetched.length ? (
                      filteredFetched.map((m) => {
                        const on = currentModelSet.has(m);
                        return (
                          <button
                            key={m}
                            type="button"
                            className={`model-pick-chip ${on ? 'picked' : ''}`}
                            onClick={() => toggleModelPick(m)}
                            data-tip={on ? '点击移出' : '点击填入上方模型输入框'}
                          >
                            {on ? '✓ ' : '+ '}
                            {m}
                          </button>
                        );
                      })
                    ) : (
                      <span style={{ fontSize: '0.77rem', color: 'var(--ink-3)' }}>无匹配模型</span>
                    )}
                  </div>
                </div>
              )}

              <div style={{ marginTop: 4, display: 'flex', flexDirection: 'column', alignItems: 'flex-start', gap: 4 }}>
                <button
                  type="button"
                  className={`disclosure-btn ${advOpen ? 'open' : ''}`}
                  onClick={() => setAdvOpen((v) => !v)}
                >
                  <span>高级</span>
                  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <polyline points="9 18 15 12 9 6" />
                  </svg>
                </button>
                {advOpen && (
                  <div className="disclosure-body">
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                      <div>
                        <div style={{ fontSize: '0.75rem', color: 'var(--ink-3)', marginBottom: 4 }}>超时（秒）</div>
                        <input className="input mono" value={timeoutSec} onChange={(e) => setTimeoutSec(e.target.value)} style={{ height: 32 }} />
                      </div>
                      <div>
                        <div style={{ fontSize: '0.75rem', color: 'var(--ink-3)', marginBottom: 4 }}>Anthropic 鉴权头</div>
                        <select className="select" value={authMode} onChange={(e) => setAuthMode(e.target.value as 'x-api-key' | 'bearer')} style={{ height: 32 }}>
                          <option value="x-api-key">标准 x-api-key</option>
                          <option value="bearer">Authorization: Bearer</option>
                        </select>
                      </div>
                    </div>
                    <div>
                      <div style={{ fontSize: '0.75rem', color: 'var(--ink-3)', marginBottom: 4 }}>自定义请求头 (JSON)</div>
                      <input
                        className="input mono"
                        value={headersText}
                        onChange={(e) => setHeadersText(e.target.value)}
                        placeholder='{"X-Custom-Group":"vip"}'
                        style={{ height: 32 }}
                      />
                    </div>
                  </div>
                )}

                <button
                  type="button"
                  className={`disclosure-btn ${epOpen ? 'open' : ''}`}
                  onClick={() => setEpOpen((v) => !v)}
                >
                  <span>更多端点</span>
                  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <polyline points="9 18 15 12 9 6" />
                  </svg>
                </button>
                {epOpen && (
                  <div className="disclosure-body">
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                      <div>
                        <div style={{ fontSize: '0.75rem', color: 'var(--ink-3)', marginBottom: 4 }}>模型列表路径</div>
                        <input className="input mono" value={modelsPath} onChange={(e) => setModelsPath(e.target.value)} placeholder="/models" style={{ height: 32 }} />
                      </div>
                      <div>
                        <div style={{ fontSize: '0.75rem', color: 'var(--ink-3)', marginBottom: 4 }}>自定义对话路径</div>
                        <input className="input mono" value={chatPath} onChange={(e) => setChatPath(e.target.value)} placeholder="/responses" style={{ height: 32 }} />
                      </div>
                    </div>
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>

        <div className="sup-foot">
          <button className="btn-quiet" onClick={onClose}>
            取消
          </button>
          <button className="btn-cta" disabled={saving} onClick={handleSave}>
            {saving ? '保存中…' : editing ? '保存' : '添加'}
          </button>
        </div>
      </div>
    </div>
  );
}
