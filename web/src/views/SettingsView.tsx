import React, { useEffect, useState } from 'react';
import { api } from '../api/client';
import { RefreshButton } from '../components/RefreshButton';
import { TotpSettings } from '../components/TotpSettings';
import type { DBStats, DensityMode, LibraryInfo, ProxyConfig, ScaleMode, TextureMode, ThemeMode } from '../types';

interface SettingsViewProps {
  authEnabled: boolean;
  theme: ThemeMode;
  texture: TextureMode;
  density: DensityMode;
  scale: ScaleMode;
  backupDir: string;
  isolatedDir: string;
  drawTimeoutSec: number;
  stats: DBStats;
  library: LibraryInfo;
  proxy: ProxyConfig;
  onTheme: (t: ThemeMode) => void;
  onTexture: (t: TextureMode) => void;
  onDensity: (d: DensityMode) => void;
  onScale: (s: ScaleMode) => void;
  onBackupDirSave: (dir: string) => Promise<boolean>;
  onDrawTimeoutSave: (sec: number) => Promise<void>;
  onLibraryUpdate: (lib: LibraryInfo) => void;
  onProxySave: (mode: ProxyConfig['mode'], url: string) => Promise<void>;
  onProxyUpdate: (p: ProxyConfig) => void;
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
}

function validateDirLocal(val: string): { ok: boolean; resolved: string; msg: string } {
  const path = val.trim();
  if (!path) return { ok: true, resolved: '', msg: '' };

  const drive = /^[a-z]:[\\/]/i.test(path);
  const unc = /^\\\\[^\\/]+[\\/][^\\/]+/.test(path);
  const parts = path.split(/[\\/]+/).filter((part) => part && part !== '.');
  const systemRoots = ['system', 'etc', 'usr', 'bin', 'sbin', 'var', 'dev', 'proc', 'sys', 'library'];
  const allowedUnix = path.startsWith('/') && parts.length > 0 && !systemRoots.includes(parts[0].toLowerCase());
  if ((!drive && !unc && !allowedUnix) || parts.includes('..')) {
    return { ok: false, resolved: '', msg: '请填写非系统目录的绝对路径，不含「..」，或留空使用默认目录。' };
  }
  const separator = unc || (drive && path[2] === '\\') ? '\\' : '/';
  if (parts.at(-1) !== 'ModelLens-Data') parts.push('ModelLens-Data');
  return { ok: true, resolved: (unc ? '\\\\' : drive ? '' : '/') + parts.join(separator), msg: '' };
}

export function SettingsView({
  authEnabled,
  theme,
  texture,
  density,
  scale,
  backupDir,
  isolatedDir,
  drawTimeoutSec,
  stats,
  library,
  proxy,
  onTheme,
  onTexture,
  onDensity,
  onScale,
  onBackupDirSave,
  onDrawTimeoutSave,
  onLibraryUpdate,
  onProxySave,
  onProxyUpdate,
  notify,
}: SettingsViewProps) {
  const [syncing, setSyncing] = useState(false);
  const [backingUp, setBackingUp] = useState(false);
  const [scanningProxy, setScanningProxy] = useState(false);
  const [savingDrawTimeout, setSavingDrawTimeout] = useState(false);
  const [proxyUrlInput, setProxyUrlInput] = useState(proxy.url || '');
  const effectiveDrawSec = drawTimeoutSec >= 60 && drawTimeoutSec <= 3600 ? drawTimeoutSec : 600;
  const effectiveDrawMin = Math.round((effectiveDrawSec / 60) * 10) / 10;
  const [drawMinutesInput, setDrawMinutesInput] = useState(String(Math.max(1, Math.round(effectiveDrawSec / 60))));
  const [dirDraft, setDirDraft] = useState<string | null>(null);
  const [savingDir, setSavingDir] = useState(false);
  const customDir = (dirDraft ?? backupDir).trim();
  const dirCheck = validateDirLocal(customDir);
  const canSaveDir = !savingDir && customDir !== backupDir && dirCheck.ok;

  const saveDir = async () => {
    if (!canSaveDir) return;
    setSavingDir(true);
    try {
      if (await onBackupDirSave(customDir)) setDirDraft(null);
    } finally {
      setSavingDir(false);
    }
  };

  useEffect(() => {
    setProxyUrlInput(proxy.url || '');
  }, [proxy.url]);

  useEffect(() => {
    setDrawMinutesInput(String(Math.max(1, Math.round(effectiveDrawSec / 60))));
  }, [effectiveDrawSec]);

  const parsedCustomMin = Number(drawMinutesInput.trim());
  const isCustomMinValid =
    drawMinutesInput.trim() !== '' &&
    Number.isInteger(parsedCustomMin) &&
    parsedCustomMin >= 1 &&
    parsedCustomMin <= 60;

  const handleSaveDrawTimeout = async (sec: number) => {
    setSavingDrawTimeout(true);
    try {
      await onDrawTimeoutSave(sec);
    } finally {
      setSavingDrawTimeout(false);
    }
  };

  const handleApplyCustomDrawMinutes = async () => {
    if (!isCustomMinValid) {
      notify('请输入 1~60 之间的整数分钟', 'warn');
      return;
    }
    await handleSaveDrawTimeout(parsedCustomMin * 60);
  };

  const handleScanProxy = async () => {
    setScanningProxy(true);
    try {
      const res = await api.detectProxy();
      onProxyUpdate(res);
      notify(
        res.detected.length > 0
          ? `检测到 ${res.detected.length} 个可用本地代理端口`
          : '未扫描到可用本地代理端口，当前保持直连',
        res.detected.length > 0 ? 'ok' : 'info'
      );
    } catch (err) {
      notify(`扫描代理失败: ${(err as Error).message}`, 'warn');
    } finally {
      setScanningProxy(false);
    }
  };

  const handleApplyProxyUrl = async () => {
    await onProxySave('custom', proxyUrlInput.trim());
  };

  const handleSync = async () => {
    setSyncing(true);
    try {
      const res = await api.syncFingerprint();
      onLibraryUpdate(res.library);
      notify('Dubias 指纹参考库已同步到最新', 'ok');
    } catch (err) {
      notify(`同步失败: ${(err as Error).message}`, 'warn');
    } finally {
      setSyncing(false);
    }
  };

  const handleBackup = async () => {
    if (!dirCheck.ok) return;
    setBackingUp(true);
    try {
      const res = await api.backupDB(customDir || isolatedDir);
      notify(`已备份至 ${res.path}`, 'ok');
    } catch (err) {
      notify(`备份失败: ${(err as Error).message}`, 'warn');
    } finally {
      setBackingUp(false);
    }
  };

  return (
    <div className="view-fade">
      {authEnabled && <TotpSettings notify={notify} />}
      <div className="sec-bar" style={{ paddingBottom: 14, borderBottom: '1px solid var(--line)', marginBottom: 26 }}>
        <div style={{ fontSize: '1.05rem', fontWeight: 700 }}>外观与本地存储</div>
      </div>

      <div className="pref-layout">
        <div style={{ display: 'flex', flexDirection: 'column', gap: 26 }}>
          <div>
            <div style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--ink-2)' }}>主题风格</div>
            <div className="swatch-row">
              <button className={`swatch ${theme === 'light' ? 'active' : ''}`} onClick={() => onTheme('light')}>
                <div className="thumb-mini" style={{ background: '#FFFFFF' }}>
                  <div style={{ height: 5, width: '45%', background: '#09090B', borderRadius: 2 }} />
                  <div style={{ display: 'flex', gap: 5 }}>
                    <div style={{ flex: 1, height: 24, background: '#F9F9FA', border: '1px solid #E9E9EE' }} />
                    <div style={{ flex: 1, height: 24, background: '#F9F9FA', border: '1px solid #E9E9EE' }} />
                  </div>
                </div>
                <div style={{ fontWeight: 600, fontSize: '0.83rem' }}>画报纯白</div>
              </button>
              <button className={`swatch ${theme === 'dark' ? 'active' : ''}`} onClick={() => onTheme('dark')}>
                <div className="thumb-mini" style={{ background: '#09090B', borderColor: '#27272A' }}>
                  <div style={{ height: 5, width: '45%', background: '#F4F4F6', borderRadius: 2 }} />
                  <div style={{ display: 'flex', gap: 5 }}>
                    <div style={{ flex: 1, height: 24, background: '#131317', border: '1px solid #27272A' }} />
                    <div style={{ flex: 1, height: 24, background: '#131317', border: '1px solid #27272A' }} />
                  </div>
                </div>
                <div style={{ fontWeight: 600, fontSize: '0.83rem' }}>暗房极黑</div>
              </button>
              <button className={`swatch ${theme === 'warm' ? 'active' : ''}`} onClick={() => onTheme('warm')}>
                <div className="thumb-mini" style={{ background: '#FAF7F2', borderColor: '#E5DED1' }}>
                  <div style={{ height: 5, width: '45%', background: '#181613', borderRadius: 2 }} />
                  <div style={{ display: 'flex', gap: 5 }}>
                    <div style={{ flex: 1, height: 24, background: '#F4EFE6', border: '1px solid #E5DED1' }} />
                    <div style={{ flex: 1, height: 24, background: '#F4EFE6', border: '1px solid #E5DED1' }} />
                  </div>
                </div>
                <div style={{ fontWeight: 600, fontSize: '0.83rem' }}>博物暖纸</div>
              </button>
            </div>
          </div>

          <div>
            <div style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--ink-2)' }}>画布材质</div>
            <div className="swatch-row">
              <button className={`swatch ${texture === 'clean' ? 'active' : ''}`} onClick={() => onTexture('clean')}>
                <div style={{ height: 34, borderRadius: 5, background: 'var(--bg)', border: '1px solid var(--line)', marginBottom: 6 }} />
                <div style={{ fontWeight: 600, fontSize: '0.81rem' }}>素面</div>
              </button>
              <button className={`swatch ${texture === 'dots' ? 'active' : ''}`} onClick={() => onTexture('dots')}>
                <div style={{ height: 34, borderRadius: 5, background: 'var(--bg)', backgroundImage: 'radial-gradient(var(--line-2) 1px, transparent 1px)', backgroundSize: '9px 9px', border: '1px solid var(--line)', marginBottom: 6 }} />
                <div style={{ fontWeight: 600, fontSize: '0.81rem' }}>微点阵</div>
              </button>
              <button className={`swatch ${texture === 'paper' ? 'active' : ''}`} onClick={() => onTexture('paper')}>
                <div style={{ height: 34, borderRadius: 5, background: 'var(--bg)', backgroundImage: 'linear-gradient(90deg,var(--line) 1px,transparent 1px),linear-gradient(var(--line) 1px,transparent 1px)', backgroundSize: '12px 12px', border: '1px solid var(--line)', marginBottom: 6 }} />
                <div style={{ fontWeight: 600, fontSize: '0.81rem' }}>制图格</div>
              </button>
            </div>
          </div>

          <div className="pref-controls">
            <div>
              <div style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--ink-2)', marginBottom: 8 }}>列表密度</div>
              <div className="seg" style={{ width: '100%' }}>
                {([
                  ['compact', '紧凑'],
                  ['comfortable', '舒适'],
                  ['spacious', '宽松'],
                ] as Array<[DensityMode, string]>).map(([v, l]) => (
                  <button key={v} className={`seg-b ${density === v ? 'active' : ''}`} style={{ flex: 1 }} onClick={() => onDensity(v)}>
                    {l}
                  </button>
                ))}
              </div>
            </div>
            <div>
              <div style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--ink-2)', marginBottom: 8 }}>字号缩放</div>
              <div className="seg" style={{ width: '100%' }}>
                {(['90', '100', '110'] as ScaleMode[]).map((v) => (
                  <button key={v} className={`seg-b ${scale === v ? 'active' : ''}`} style={{ flex: 1 }} onClick={() => onScale(v)}>
                    {v}%
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div style={{ borderTop: '1px solid var(--line)', paddingTop: 22 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 8, gap: 10 }}>
              <span style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--ink-2)' }}>绘图超时时间</span>
              <span className="mono" style={{ fontSize: '0.76rem', fontWeight: 600, color: 'var(--ink-2)' }}>
                当前 {effectiveDrawMin} 分钟（{effectiveDrawSec}s）
              </span>
            </div>

            <div className="seg" style={{ width: '100%', marginBottom: 10 }}>
              {[5, 10, 15, 30].map((m) => (
                <button
                  key={m}
                  className={`seg-b ${effectiveDrawSec === m * 60 ? 'active' : ''}`}
                  style={{ flex: 1 }}
                  disabled={savingDrawTimeout}
                  onClick={() => {
                    setDrawMinutesInput(String(m));
                    void handleSaveDrawTimeout(m * 60);
                  }}
                  data-tip={`将 2D/3D 绘图请求超时设为 ${m} 分钟（${m * 60} 秒）`}
                >
                  {m} 分钟
                </button>
              ))}
            </div>

            <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <input
                type="number"
                min={1}
                max={60}
                step={1}
                className={`input mono ${isCustomMinValid ? '' : 'error'}`}
                style={{ width: 120, fontSize: '0.82rem' }}
                value={drawMinutesInput}
                onChange={(e) => setDrawMinutesInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void handleApplyCustomDrawMinutes();
                  }
                }}
                aria-label="自定义绘图超时时间（分钟）"
                data-tip="输入 1~60 分钟的整数，例如 10"
              />
              <span style={{ fontSize: '0.8rem', color: 'var(--ink-3)', whiteSpace: 'nowrap' }}>
                分钟{isCustomMinValid ? `（${parsedCustomMin * 60}s）` : ''}
              </span>
              <button
                className="btn-line"
                style={{ height: 34, padding: '0 14px', fontSize: '0.78rem', marginLeft: 'auto' }}
                disabled={savingDrawTimeout || !isCustomMinValid}
                onClick={() => void handleApplyCustomDrawMinutes()}
                data-tip="保存自定义绘图超时时间"
              >
                {savingDrawTimeout ? '保存中…' : '保存'}
              </button>
            </div>

            <div style={{ fontSize: '0.75rem', marginTop: 8, color: isCustomMinValid ? 'var(--ink-3)' : 'var(--bad)' }}>
              {isCustomMinValid
                ? '同时适用于 2D SVG 与 3D HTML 绘图生成及重试（默认 10 分钟，高思考模型绘制复杂画面时可适当调大）。'
                : '请输入 1~60 之间的整数分钟。'}
            </div>
          </div>
        </div>

        <div className="pref-storage">
          <div>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 8 }}>
              <span style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--ink-2)' }}>网络代理</span>
              <span className={`status-dual ${proxy.effectiveEnabled ? 'ok' : ''}`} style={{ fontSize: 'var(--label-size)', color: proxy.effectiveEnabled ? 'var(--ok)' : 'var(--ink-2)' }}>
                <span className="s-dot" style={{ background: proxy.effectiveEnabled ? 'var(--ok)' : 'var(--ink-4)' }} />
                {proxy.effectiveEnabled ? `已开启 · ${proxy.effectiveUrl.replace(/^https?:\/\//, '')}` : '直连模式'}
              </span>
            </div>

            <div className="seg" style={{ width: '100%', marginBottom: 10 }}>
              {([
                ['auto', '自动检测', '启动时自动探测常用代理端口，检测到就开启'],
                ['on', '开启代理', '强制走指定代理地址（本地地址自动绕过）'],
                ['off', '关闭直连', '忽略系统环境变量，强制直连中转站'],
              ] as Array<['auto' | 'on' | 'off', string, string]>).map(([m, lbl, tip]) => (
                <button
                  key={m}
                  className={`seg-b ${(proxy.mode === 'custom' ? 'on' : proxy.mode) === m ? 'active' : ''}`}
                  style={{ flex: 1 }}
                  onClick={() => void onProxySave(m, proxyUrlInput.trim())}
                  data-tip={tip}
                >
                  {lbl}
                </button>
              ))}
            </div>

            <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <input
                className="input mono"
                style={{ flex: 1, fontSize: '0.78rem' }}
                placeholder={proxy.detected[0]?.url || 'http://127.0.0.1:7890'}
                value={proxyUrlInput}
                onChange={(e) => setProxyUrlInput(e.target.value)}
                data-tip="填写 HTTP / SOCKS5 代理地址，例如 http://127.0.0.1:7890"
              />
              <button
                className="btn-line"
                style={{ height: 34, padding: '0 12px', fontSize: '0.78rem' }}
                onClick={() => void handleApplyProxyUrl()}
                data-tip="应用自定义代理地址并切换为开启代理"
              >
                应用
              </button>
              <RefreshButton
                style={{ height: 34, fontSize: 'var(--label-size)' }}
                disabled={scanningProxy}
                onClick={handleScanProxy}
                data-tip="重新探测环境变量与 7890/7897/10808/1087/6152 等常用代理端口"
              >
                {scanningProxy ? '扫描中…' : '扫描端口'}
              </RefreshButton>
            </div>

            {proxy.detected.length > 0 ? (
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 10 }}>
                {proxy.detected.map((cand) => {
                  const active = proxy.effectiveEnabled && proxy.effectiveUrl === cand.url;
                  return (
                    <button
                      key={`${cand.source}-${cand.url}`}
                      className={`q-relay ${active ? 'active' : ''}`}
                      style={{ height: 26, fontSize: 'var(--label-size)', padding: '0 9px' }}
                      onClick={() => {
                        setProxyUrlInput(cand.url);
                        void onProxySave('on', cand.url);
                      }}
                      data-tip={`点击立即切换使用 ${cand.url}`}
                    >
                      <span style={{ width: 6, height: 6, borderRadius: '50%', background: active ? 'var(--ok)' : 'var(--ink-4)' }} />
                      <span>{cand.label}</span>
                      <span className="mono" style={{ color: 'var(--ink-3)' }}>{cand.url.replace(/^[a-z0-9]+:\/\//i, '')}</span>
                    </button>
                  );
                })}
              </div>
            ) : (
              <div style={{ fontSize: 'var(--label-size)', color: 'var(--ink-2)', marginTop: 8 }}>
                未检测到常用本地代理端口（已扫描 7890 / 7897 / 10808 / 1087 / 6152 等）。
              </div>
            )}
          </div>

          <div style={{ borderTop: '1px solid var(--line)', paddingTop: 16 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 8 }}>
              <label htmlFor="backup-dir" style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--ink-2)' }}>本地备份根目录</label>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <input
                id="backup-dir"
                className="input mono"
                aria-invalid={!dirCheck.ok}
                aria-describedby="backup-dir-hint"
                value={dirDraft ?? backupDir}
                readOnly={savingDir}
                onChange={(event) => setDirDraft(event.target.value)}
                onBlur={() => void saveDir()}
                onKeyDown={(event) => {
                  if (event.key === 'Enter' && !event.nativeEvent.isComposing) event.currentTarget.blur();
                }}
              />
              <button className="btn-line" disabled={!canSaveDir} onMouseDown={(event) => event.preventDefault()} onClick={() => void saveDir()}>
                {savingDir ? '保存中…' : '保存'}
              </button>
            </div>
            <div id="backup-dir-hint" style={{ fontSize: '0.76rem', marginTop: 6, color: !dirCheck.ok ? 'var(--warn)' : 'var(--ink-3)' }}>
              {!customDir ? '尚未设置（默认保存在主数据目录）' : dirCheck.ok ? (
                <>
                  实际写入：<code className="mono" style={{ fontWeight: 600 }}>{dirCheck.resolved}</code>
                </>
              ) : (
                dirCheck.msg
              )}
            </div>
          </div>

          <div style={{ borderTop: '1px solid var(--line)', paddingTop: 14 }}>
            <div className="kv">
              <span>当前数据目录</span>
              <span className="mono" style={{ fontSize: 'var(--label-size)' }}>{isolatedDir}</span>
            </div>
            <div className="kv">
              <span>SQLite 体积</span>
              <span className="mono">{Math.max(1, Math.round(stats.sizeBytes / 1024))} KB</span>
            </div>
            <div className="kv">
              <span>累计记录 / 今日</span>
              <span className="mono">
                {stats.totalRuns} / {stats.todayRuns}
              </span>
            </div>
            <div className="kv">
              <span>Dubias 指纹库</span>
              <span className="mono">{library.ready ? library.version || '已就绪' : '未下载'}</span>
            </div>
          </div>

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, flexWrap: 'wrap' }}>
            <button className="btn-line" disabled={syncing} onClick={handleSync} data-tip="从 lm.ikale.io / jsdmirror 同步最新模型指纹参考库">
              {syncing ? '同步中…' : '更新指纹库'}
            </button>
            <button className="btn-cta" style={{ height: 32, padding: '0 16px', fontSize: '0.82rem' }} disabled={backingUp || !dirCheck.ok} onClick={handleBackup}>
              {backingUp ? '备份中…' : '立即备份'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
