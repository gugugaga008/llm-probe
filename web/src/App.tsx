import React, { useCallback, useEffect, useRef, useState } from 'react';
import { api } from './api/client';
import type {
  AuditOptions,
  AuditRecord,
  Channel,
  DBStats,
  DensityMode,
  DrawPool,
  Effort,
  LibraryInfo,
  ProxyConfig,
  RefModel,
  ScaleMode,
  TextureMode,
  ThemeMode,
  ViewName,
} from './types';
import { PROTO_INFO } from './types';
import { BrandIcon } from './components/Icons';
import { Header } from './components/Header';
import { LogDrawer } from './components/LogDrawer';
import { SupplierModal } from './components/SupplierModal';
import { TooltipHost } from './components/TooltipHost';
import { ChannelsView } from './views/ChannelsView';
import { CompareView } from './views/CompareView';
import { HistoryView } from './views/HistoryView';
import { HomeView, type LiveSampleState } from './views/HomeView';
import { ReportView } from './views/ReportView';
import { SettingsView } from './views/SettingsView';

interface ToastItem {
  id: number;
  msg: string;
  type: 'ok' | 'warn' | 'info';
}

const DEFAULT_STATS: DBStats = {
  path: '',
  sizeBytes: 0,
  todayRuns: 0,
  totalRuns: 0,
  channels: 0,
};

const DEFAULT_LIB: LibraryInfo = {
  modelCount: 0,
  version: '',
  source: 'lm.ikale.io / jsdmirror',
  ready: false,
};

const DEFAULT_PROXY: ProxyConfig = {
  mode: 'auto',
  url: '',
  effectiveEnabled: false,
  effectiveUrl: '',
  detected: [],
};

const DEFAULT_DRAW_POOL: DrawPool = {
  subjects: ['小狐狸', '浣熊', '柴犬', '企鹅', '水豚', '黑猫', '小熊猫', '猫头鹰', '柯基', '水獭', '白鹅', '鹈鹕'],
  actions: ['骑恐龙', '乘热气球', '划独木舟', '踩滑板车', '骑复古自行车', '撑油纸伞泛舟', '荡秋千', '拉小提琴'],
  scenes: ['晨雾山谷', '日出湖面', '樱花溪流', '霓虹雨夜', '雪落竹林', '星海云端', '秋日银杏大道', '荷塘月色'],
};

function parsePathname(pathname: string): { view: ViewName; reportId: string | null } {
  const clean = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname || '/';
  if (clean === '/' || clean === '') return { view: 'home', reportId: null };
  if (clean === '/compare') return { view: 'compare', reportId: null };
  if (clean === '/records') return { view: 'history', reportId: null };
  if (clean === '/providers' || clean === '/channels') return { view: 'channels', reportId: null };
  if (clean === '/settings') return { view: 'settings', reportId: null };
  const recMatch = clean.match(/^\/(?:records|reports)\/(.+)$/);
  if (recMatch) {
    try {
      return { view: 'report', reportId: decodeURIComponent(recMatch[1]) };
    } catch {
      return { view: 'report', reportId: recMatch[1] };
    }
  }
  return { view: 'home', reportId: null };
}

function buildPathForView(view: ViewName, reportId?: string | null): string {
  switch (view) {
    case 'home':
      return '/';
    case 'compare':
      return '/compare';
    case 'history':
      return '/records';
    case 'channels':
      return '/providers';
    case 'settings':
      return '/settings';
    case 'report':
      return reportId ? `/records/${encodeURIComponent(reportId)}` : '/records';
  }
}

function pushRoute(targetPath: string) {
  if (window.location.pathname !== targetPath) {
    window.history.pushState(null, '', targetPath);
  }
}

function makePendingSamples(count: number): LiveSampleState[] {
  return Array.from({ length: count }, (_, i) => ({
    index: i,
    state: 'pending',
    prompt: '等待分配 Dubias 多语种随机数字挑战…',
    text: '',
    count: 0,
    expected: 300,
  }));
}

export function App() {
  const [initialRoute] = useState(() => parsePathname(window.location.pathname));
  const [view, setView] = useState<ViewName>(initialRoute.view);
  const [prevView, setPrevView] = useState<ViewName>(initialRoute.view === 'report' ? 'history' : initialRoute.view);
  const [railOpen, setRailOpen] = useState(false);

  const [channels, setChannels] = useState<Channel[]>([]);
  const [records, setRecords] = useState<AuditRecord[]>([]);
  const [selectedChannelId, setSelectedChannelId] = useState('');
  const [selectedModel, setSelectedModel] = useState('');
  const [activeReportId, setActiveReportId] = useState<string | null>(initialRoute.reportId);
  const [fetchingReportId, setFetchingReportId] = useState<string | null>(null);
  const [notFoundReportId, setNotFoundReportId] = useState<string | null>(null);

  const [theme, setTheme] = useState<ThemeMode>('light');
  const [texture, setTexture] = useState<TextureMode>('clean');
  const [density, setDensity] = useState<DensityMode>('comfortable');
  const [scale, setScale] = useState<ScaleMode>('100');
  const [backupDir, setBackupDir] = useState('');
  const [isolatedDir, setIsolatedDir] = useState('');
  const [drawTimeoutSec, setDrawTimeoutSec] = useState<number>(600);
  const [stats, setStats] = useState<DBStats>(DEFAULT_STATS);
  const [library, setLibrary] = useState<LibraryInfo>(DEFAULT_LIB);
  const [proxy, setProxy] = useState<ProxyConfig>(DEFAULT_PROXY);
  const [refModels, setRefModels] = useState<RefModel[]>([]);
  const [drawPool, setDrawPool] = useState<DrawPool>(DEFAULT_DRAW_POOL);
  const [logsOpen, setLogsOpen] = useState(false);
  const [loading, setLoading] = useState(true);

  const [opts, setOpts] = useState<AuditOptions>({
    channelId: '',
    model: '',
    expectedModel: '',
    effort: 'high',
    speedRounds: 1,
    fpRounds: 3,
    fpForceLow: true,
    tokenizer: true,
    pelicanMode: '2d',
    drawPromptMode: 'random',
    drawPromptTitle: '',
  });

  const [isRunning, setIsRunning] = useState(false);
  const [runId, setRunId] = useState<string | null>(null);
  const [elapsedSec, setElapsedSec] = useState(0);
  const [liveSamples, setLiveSamples] = useState<LiveSampleState[]>([]);
  const [liveStatusText, setLiveStatusText] = useState('');
  const [pendingPelicans, setPendingPelicans] = useState<Record<string, { d2?: boolean; d3?: boolean }>>({});

  const [supplierModalOpen, setSupplierModalOpen] = useState(false);
  const [editingChannel, setEditingChannel] = useState<Channel | null>(null);
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  const esRef = useRef<EventSource | null>(null);
  const timerRef = useRef<number | null>(null);
  const startMsRef = useRef<number>(0);
  const toastSeqRef = useRef<number>(1);

  const notify = useCallback((msg: string, type: 'ok' | 'warn' | 'info' = 'info') => {
    const id = toastSeqRef.current++;
    setToasts((prev) => [...prev, { id, msg, type }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3200);
  }, []);

  const applyVisualPrefs = useCallback(
    (t: ThemeMode, tex: TextureMode, den: DensityMode, sc: ScaleMode) => {
      const root = document.documentElement;
      root.dataset.theme = t;
      root.dataset.texture = tex;
      root.dataset.density = den;
      root.dataset.scale = sc;
    },
    []
  );

  useEffect(() => {
    applyVisualPrefs(theme, texture, density, scale);
  }, [theme, texture, density, scale, applyVisualPrefs]);

  const refreshSettings = useCallback(async () => {
    try {
      const res = await api.getSettings();
      setStats(res.stats);
      setIsolatedDir(res.isolatedDir);
      setLibrary(res.library);
      if (res.proxy) setProxy(res.proxy);
      if (res.settings.backup_dir) setBackupDir(res.settings.backup_dir);
      const parsedDrawTimeout = Number.parseInt(res.settings?.draw_timeout_sec || '', 10);
      if (Number.isFinite(parsedDrawTimeout) && parsedDrawTimeout >= 60 && parsedDrawTimeout <= 3600) {
        setDrawTimeoutSec(parsedDrawTimeout);
      }
      return res;
    } catch {
      return null;
    }
  }, []);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const [chs, recs, setRes, rms, pool] = await Promise.all([
          api.listChannels(),
          api.listRecords(),
          api.getSettings(),
          api.listRefModels().catch(() => [] as RefModel[]),
          api.getDrawPool().catch(() => DEFAULT_DRAW_POOL),
        ]);
        if (!alive) return;
        setChannels(chs);
        setRecords(recs);
        setRefModels(rms);
        if (pool?.subjects?.length && pool?.actions?.length && pool?.scenes?.length) {
          setDrawPool(pool);
        }
        if (chs.length > 0) {
          setSelectedChannelId(chs[0].id);
          setSelectedModel(chs[0].models[0] || '');
        }
        const s = setRes.settings || {};
        if (s.theme === 'light' || s.theme === 'dark' || s.theme === 'warm') setTheme(s.theme);
        if (s.texture === 'clean' || s.texture === 'dots' || s.texture === 'paper') setTexture(s.texture);
        if (s.density === 'compact' || s.density === 'comfortable' || s.density === 'spacious') setDensity(s.density);
        if (s.scale === '90' || s.scale === '100' || s.scale === '110') setScale(s.scale);
        if (s.backup_dir) setBackupDir(s.backup_dir);
        const parsedDrawTimeout = Number.parseInt(s.draw_timeout_sec || '', 10);
        if (Number.isFinite(parsedDrawTimeout) && parsedDrawTimeout >= 60 && parsedDrawTimeout <= 3600) {
          setDrawTimeoutSec(parsedDrawTimeout);
        } else {
          setDrawTimeoutSec(600);
        }
        setIsolatedDir(setRes.isolatedDir);
        setStats(setRes.stats);
        setLibrary(setRes.library);
        if (setRes.proxy) setProxy(setRes.proxy);
      } catch (err) {
        if (alive) notify(`加载本地数据失败：${(err as Error).message}`, 'warn');
      } finally {
        if (alive) setLoading(false);
      }
    })();
    return () => {
      alive = false;
    };
  }, [notify]);

  const stopStream = useCallback(() => {
    if (esRef.current) {
      esRef.current.close();
      esRef.current = null;
    }
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  useEffect(() => {
    return () => stopStream();
  }, [stopStream]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        if (supplierModalOpen) {
          setSupplierModalOpen(false);
          setEditingChannel(null);
        } else if (logsOpen) {
          setLogsOpen(false);
        }
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [supplierModalOpen, logsOpen]);

  useEffect(() => {
    const onPopState = () => {
      const parsed = parsePathname(window.location.pathname);
      if (parsed.view !== 'report') {
        setPrevView(parsed.view);
      }
      setView(parsed.view);
      setActiveReportId(parsed.reportId);
      setNotFoundReportId(null);
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  useEffect(() => {
    if (loading || view !== 'report' || !activeReportId) return;
    if (records.some((r) => r.id === activeReportId)) {
      setFetchingReportId(null);
      setNotFoundReportId(null);
      return;
    }
    if (notFoundReportId === activeReportId) return;
    let alive = true;
    setFetchingReportId(activeReportId);
    api
      .getRecord(activeReportId)
      .then((rec) => {
        if (!alive) return;
        setRecords((prev) => (prev.some((r) => r.id === rec.id) ? prev : [rec, ...prev]));
        setNotFoundReportId(null);
      })
      .catch(() => {
        if (!alive) return;
        setNotFoundReportId(activeReportId);
      })
      .finally(() => {
        if (alive) setFetchingReportId((cur) => (cur === activeReportId ? null : cur));
      });
    return () => {
      alive = false;
    };
  }, [loading, view, activeReportId, records, notFoundReportId]);

  const navigate = useCallback(
    (next: ViewName, reportId?: string) => {
      if (next !== 'report') setPrevView(next);
      if (next === 'report' && reportId !== undefined) {
        setActiveReportId(reportId);
        setNotFoundReportId(null);
      }
      setView(next);
      const targetPath = buildPathForView(next, next === 'report' ? (reportId ?? activeReportId) : undefined);
      pushRoute(targetPath);
      window.scrollTo({ top: 0, behavior: 'smooth' });
    },
    [activeReportId]
  );

  const persistSetting = useCallback(
    async (kv: Record<string, string>) => {
      try {
        const res = await api.putSettings(kv);
        setStats(res.stats);
        setLibrary(res.library);
        if (res.proxy) setProxy(res.proxy);
      } catch (err) {
        notify(`保存偏好失败：${(err as Error).message}`, 'warn');
      }
    },
    [notify]
  );

  const handleProxySave = async (mode: 'auto' | 'on' | 'off', url: string) => {
    try {
      const res = await api.putSettings({ proxy_mode: mode, proxy_url: url });
      if (res.proxy) {
        setProxy(res.proxy);
        const msg =
          res.proxy.effectiveEnabled
            ? `代理已开启：${res.proxy.effectiveUrl}`
            : mode === 'off'
              ? '已切换为直连模式'
              : '未检测到可用本地代理，当前保持直连';
        notify(msg, res.proxy.effectiveEnabled || mode === 'off' ? 'ok' : 'info');
      }
    } catch (err) {
      notify(`保存代理设置失败：${(err as Error).message}`, 'warn');
    }
  };

  const handleDrawTimeoutSave = async (sec: number) => {
    const clamped = Math.min(3600, Math.max(60, Math.round(sec)));
    try {
      const res = await api.putSettings({ draw_timeout_sec: String(clamped) });
      const saved = Number.parseInt(res.settings?.draw_timeout_sec || '', 10) || clamped;
      setDrawTimeoutSec(saved);
      setStats(res.stats);
      setLibrary(res.library);
      if (res.proxy) setProxy(res.proxy);
      const mins = Math.round((saved / 60) * 10) / 10;
      notify(`绘图超时时间已保存为 ${mins} 分钟（${saved}s）`, 'ok');
    } catch (err) {
      notify(`保存绘图超时失败：${(err as Error).message}`, 'warn');
    }
  };

  const handleTheme = (t: ThemeMode) => {
    setTheme(t);
    void persistSetting({ theme: t });
  };
  const handleTexture = (t: TextureMode) => {
    setTexture(t);
    void persistSetting({ texture: t });
  };
  const handleDensity = (d: DensityMode) => {
    setDensity(d);
    void persistSetting({ density: d });
  };
  const handleScale = (s: ScaleMode) => {
    setScale(s);
    void persistSetting({ scale: s });
  };
  const handleCycleTheme = () => {
    const order: ThemeMode[] = ['light', 'dark', 'warm'];
    const next = order[(order.indexOf(theme) + 1) % order.length];
    handleTheme(next);
  };

  const handleSelectChannel = (id: string) => {
    setSelectedChannelId(id);
    const ch = channels.find((c) => c.id === id);
    if (ch) setSelectedModel(ch.models[0] || '');
    setOpts((prev) => ({ ...prev, expectedModel: '' }));
  };

  const openAddSupplier = () => {
    setEditingChannel(null);
    setSupplierModalOpen(true);
  };
  const openEditSupplier = (ch: Channel) => {
    setEditingChannel(ch);
    setSupplierModalOpen(true);
  };

  const handleSupplierSaved = (ch: Channel, isNew: boolean) => {
    setChannels((prev) => {
      if (isNew) return [...prev, ch];
      return prev.map((x) => (x.id === ch.id ? ch : x));
    });
    if (isNew || selectedChannelId === ch.id) {
      setSelectedChannelId(ch.id);
      setSelectedModel(ch.models[0] || '');
    }
    setSupplierModalOpen(false);
    setEditingChannel(null);
    notify(isNew ? `已添加供应商「${ch.name}」` : `已保存供应商「${ch.name}」`, 'ok');
    void refreshSettings();
  };

  const handleDeleteChannel = async (id: string) => {
    try {
      await api.deleteChannel(id);
      setChannels((prev) => {
        const next = prev.filter((c) => c.id !== id);
        if (selectedChannelId === id) {
          setSelectedChannelId(next[0]?.id || '');
          setSelectedModel(next[0]?.models[0] || '');
        }
        return next;
      });
      notify('已删除供应商', 'ok');
      void refreshSettings();
    } catch (err) {
      notify(`删除失败：${(err as Error).message}`, 'warn');
    }
  };

  const handleOpenReport = (rec: AuditRecord) => {
    if (view !== 'report') setPrevView(view);
    setActiveReportId(rec.id);
    setNotFoundReportId(null);
    setView('report');
    pushRoute(buildPathForView('report', rec.id));
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  const handlePrepareTest = useCallback(
    (chId: string, model: string) => {
      const ch = channels.find((c) => c.id === chId);
      setSelectedChannelId(chId);
      setSelectedModel(model || ch?.models[0] || '');
      setOpts((prev) => ({ ...prev, expectedModel: '' }));
      setPrevView('home');
      setView('home');
      pushRoute('/');
      window.scrollTo({ top: 0, behavior: 'smooth' });
      notify(`已预填「${ch?.name || '所选中转站'}」，确认参数后点击「立即检测」`, 'info');
    },
    [channels, notify]
  );

  const handleClearRecords = async () => {
    try {
      await api.clearRecords();
      setRecords([]);
      setActiveReportId(null);
      notify('已清空所有检测记录', 'ok');
      void refreshSettings();
    } catch (err) {
      notify(`清空失败：${(err as Error).message}`, 'warn');
    }
  };

  const runAuditFor = useCallback(
    async (channelId: string, model: string) => {
      if (!channelId) {
        notify('请先添加并选择一个中转站', 'warn');
        openAddSupplier();
        return;
      }
      if (!model.trim()) {
        notify('请先填写或选择一个模型 ID', 'warn');
        return;
      }
      stopStream();
      setSelectedChannelId(channelId);
      setSelectedModel(model);
      setView('home');
      pushRoute('/');
      setIsRunning(true);
      setElapsedSec(0);
      setLiveSamples(opts.fpRounds > 0 ? makePendingSamples(opts.fpRounds) : []);
      setLiveStatusText('正在直连采样…');

      startMsRef.current = Date.now();
      timerRef.current = window.setInterval(() => {
        setElapsedSec((Date.now() - startMsRef.current) / 1000);
      }, 100);

      try {
        const payload: AuditOptions = {
          ...opts,
          channelId,
          model: model.trim(),
          drawPromptTitle: opts.drawPromptMode === 'random' ? opts.drawPromptTitle : '',
        };
        const { runId: newRunId } = await api.startAudit(payload);
        setRunId(newRunId);

        const es = new EventSource(`/api/audits/${newRunId}/events`);
        esRef.current = es;

        const parseData = <T,>(e: MessageEvent): T | null => {
          try {
            const env = JSON.parse(e.data) as { payload?: T };
            return (env.payload ?? null) as T | null;
          } catch {
            return null;
          }
        };

        es.addEventListener('stage', (e) => {
          const d = parseData<{ stage?: string; message?: string; error?: string }>(e as MessageEvent);
          if (!d) return;
          if (d.stage === 'speed_done') setLiveStatusText('测速已完成，等待指纹与鹈鹕采样…');
          else if (d.stage === 'speed_error') setLiveStatusText(`测速异常：${d.error || '未知错误'}`);
          else if (d.message) setLiveStatusText(d.message);
        });

        es.addEventListener('sample', (e) => {
          const u = parseData<LiveSampleState>(e as MessageEvent);
          if (!u) return;
          setLiveSamples((prev) => {
            const next = prev.length ? [...prev] : makePendingSamples(Math.max(u.index + 1, opts.fpRounds || 1));
            if (u.index >= 0 && u.index < next.length) {
              next[u.index] = {
                index: u.index,
                state: u.state,
                prompt: u.prompt || next[u.index].prompt,
                text: u.text ?? next[u.index].text,
                count: u.count ?? next[u.index].count,
                expected: u.expected || next[u.index].expected,
                error: u.error,
              };
            }
            return next;
          });
        });

        es.addEventListener('pelican', (e) => {
          const d = parseData<{ kind?: string; state?: string; time?: number; ok?: boolean; error?: string }>(e as MessageEvent);
          if (!d) return;
          const k = String(d.kind || '').toUpperCase();
          if (d.state === 'running') {
            setLiveStatusText(`正在生成鹈鹕 ${k}…`);
          } else if (d.ok) {
            setLiveStatusText(`鹈鹕 ${k} 完成（${(d.time || 0).toFixed(1)}s）`);
          } else if (d.state === 'error' || d.error) {
            setLiveStatusText(`鹈鹕 ${k} 生成失败：${d.error || '未知错误'}`);
          }
        });

        es.addEventListener('core_ready', (e) => {
          const d = parseData<{ record?: AuditRecord; pendingPelican?: string[] }>(e as MessageEvent);
          if (!d || !d.record) return;
          const saved = d.record;
          const pend = d.pendingPelican || [];
          // Core (Speed + Fingerprint) is done: stop blocking the home console and show report immediately!
          if (timerRef.current !== null) {
            window.clearInterval(timerRef.current);
            timerRef.current = null;
          }
          setIsRunning(false);
          setRecords((prev) => [saved, ...prev.filter((r) => r.id !== saved.id)]);
          setPrevView('home');
          setActiveReportId(saved.id);
          setNotFoundReportId(null);
          setView('report');
          pushRoute(buildPathForView('report', saved.id));
          if (pend.length > 0) {
            setPendingPelicans((prev) => ({
              ...prev,
              [saved.id]: { d2: pend.includes('2d'), d3: pend.includes('3d') },
            }));
            notify('测速与指纹已完成，鹈鹕继续在后台生成…', 'ok');
          } else {
            notify(`「${saved.channelName}」检测完成`, 'ok');
          }
          void refreshSettings();
        });

        es.addEventListener('pelican_update', (e) => {
          const d = parseData<{
            record?: AuditRecord;
            kind?: '2d' | '3d';
            state?: string;
            ok?: boolean;
            error?: string;
          }>(e as MessageEvent);
          if (!d) return;
          if (d.record) {
            const updated = d.record;
            setRecords((prev) => prev.map((r) => (r.id === updated.id ? updated : r)));
            setPendingPelicans((prev) => {
              const cur = prev[updated.id];
              if (!cur) return prev;
              const next = { ...cur };
              if (d.kind === '2d') delete next.d2;
              if (d.kind === '3d') delete next.d3;
              if (!next.d2 && !next.d3) {
                const copy = { ...prev };
                delete copy[updated.id];
                return copy;
              }
              return { ...prev, [updated.id]: next };
            });
          }
          const lbl = d.kind === '2d' ? '2D' : '3D';
          if (d.ok) notify(`${lbl} 鹈鹕生成完成`, 'ok');
          else if (d.error) notify(`${lbl} 鹈鹕生成失败：${d.error}`, 'warn');
        });

        es.addEventListener('completed', (e) => {
          const saved = parseData<AuditRecord>(e as MessageEvent);
          stopStream();
          setIsRunning(false);
          setRunId(null);
          if (saved) {
            setRecords((prev) => {
              const exists = prev.some((r) => r.id === saved.id);
              return exists ? prev.map((r) => (r.id === saved.id ? saved : r)) : [saved, ...prev];
            });
            setPendingPelicans((prev) => {
              if (!prev[saved.id]) return prev;
              const copy = { ...prev };
              delete copy[saved.id];
              return copy;
            });
          }
          void refreshSettings();
        });

        es.addEventListener('error', (e) => {
          const me = e as MessageEvent;
          if (typeof me.data === 'string' && me.data.length > 0) {
            const d = parseData<{ error?: string }>(me);
            stopStream();
            setIsRunning(false);
            setRunId(null);
            notify(`检测失败：${d?.error || '连接异常'}`, 'warn');
          }
        });

        es.addEventListener('cancelled', () => {
          stopStream();
          setIsRunning(false);
          setRunId(null);
          setPendingPelicans({});
          notify('已取消本次检测', 'info');
        });
      } catch (err) {
        stopStream();
        setIsRunning(false);
        setRunId(null);
        notify(`发起检测失败：${(err as Error).message}`, 'warn');
      }
    },
    [opts, stopStream, notify, refreshSettings]
  );

  const handleStartAudit = () => {
    void runAuditFor(selectedChannelId, selectedModel);
  };

  const handleCancelAudit = async () => {
    if (runId) {
      try {
        await api.cancelAudit(runId);
      } catch {
        // ignore cancel race
      }
    }
    stopStream();
    setIsRunning(false);
    setRunId(null);
    notify('已停止检测', 'info');
  };

  const handleQuickRetest = (chId: string, model: string) => {
    void runAuditFor(chId, model);
  };

  const handleRetryPelican = async (recordId: string, kind: '2d' | '3d', effort?: Effort, reroll?: boolean) => {
    const key = kind === '2d' ? 'd2' : 'd3';
    setPendingPelicans((prev) => ({
      ...prev,
      [recordId]: { ...(prev[recordId] || {}), [key]: true },
    }));
    notify(
      reroll
        ? `正在换题重新绘制 ${kind.toUpperCase()}…`
        : effort
          ? `正在用低思考重试 ${kind.toUpperCase()} 绘图…`
          : `正在重新生成 ${kind.toUpperCase()} 绘图…`,
      'info'
    );
    try {
      const updated = await api.retryPelican(recordId, kind, effort, reroll);
      setRecords((prev) => prev.map((r) => (r.id === updated.id ? updated : r)));
      const errMsg = kind === '2d' ? updated.pelican2dError : updated.pelican3dError;
      if (errMsg) notify(`${kind.toUpperCase()} 绘图失败：${errMsg}`, 'warn');
      else notify(`${kind.toUpperCase()} 绘图已更新${updated.drawPromptTitle ? `（${updated.drawPromptTitle}）` : ''}`, 'ok');
    } catch (err) {
      notify(`重试失败：${(err as Error).message}`, 'warn');
    } finally {
      setPendingPelicans((prev) => {
        const cur = prev[recordId];
        if (!cur) return prev;
        const next = { ...cur };
        delete next[key];
        if (!next.d2 && !next.d3) {
          const copy = { ...prev };
          delete copy[recordId];
          return copy;
        }
        return { ...prev, [recordId]: next };
      });
    }
  };

  const handleBatchRetest = (chIds: string[]) => {
    const firstId = chIds[0];
    const ch = channels.find((c) => c.id === firstId);
    if (!ch) return;
    const model = ch.models[0] || records.find((r) => r.channelId === ch.id)?.declaredModel || '';
    if (!model) {
      setSelectedChannelId(ch.id);
      setView('home');
      pushRoute('/');
      notify(`请为「${ch.name}」填写模型 ID`, 'warn');
      return;
    }
    void runAuditFor(ch.id, model);
  };

  const activeReport = activeReportId
    ? records.find((r) => r.id === activeReportId) || null
    : view === 'report'
      ? records[0] || null
      : null;

  return (
    <>
      <Header
        view={view}
        prevView={prevView}
        recordsCount={records.length}
        channelsCount={channels.length}
        railOpen={railOpen}
        theme={theme}
        onToggleRail={() => setRailOpen((v) => !v)}
        onNavigate={navigate}
        onCycleTheme={handleCycleTheme}
        onOpenLogs={() => setLogsOpen(true)}
        onOpenAddSupplier={openAddSupplier}
      />

      <div className="workspace-layout">
        <aside className={`side-rail ${railOpen ? 'open' : ''}`} aria-label="快捷中转站列表">
          <div className="rail-inner">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <span style={{ fontSize: '0.78rem', fontWeight: 700, color: 'var(--ink-3)', letterSpacing: '0.03em' }}>
                快捷中转站
              </span>
              <button className="btn-quiet" style={{ height: 24, fontSize: '0.74rem' }} onClick={openAddSupplier}>
                + 新增
              </button>
            </div>
            {channels.length === 0 ? (
              <div style={{ fontSize: '0.78rem', color: 'var(--ink-4)', padding: '8px 4px' }}>暂无中转站</div>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
                {channels.map((ch) => {
                  const isActive = ch.id === selectedChannelId;
                  return (
                    <div
                      key={ch.id}
                      className={`rail-item ${isActive ? 'active' : ''}`}
                      onClick={() => {
                        handleSelectChannel(ch.id);
                        navigate('home');
                      }}
                      data-tip={`${ch.name} · ${PROTO_INFO[ch.proto].label}`}
                    >
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
                        <BrandIcon model={ch.models[0] || ch.name} brand={ch.brand} size={15} />
                        <div style={{ minWidth: 0 }}>
                          <div style={{ fontSize: '0.84rem', fontWeight: 600, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                            {ch.name}
                          </div>
                          <div className="mono" style={{ fontSize: '0.68rem', color: 'var(--ink-4)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                            {ch.models[0] || PROTO_INFO[ch.proto].label}
                          </div>
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </aside>

        <main className="main-canvas">
          <div className="page-wrap">
            {loading ? (
              <div className="empty-state">正在连接本地 ModelLens 引擎…</div>
            ) : view === 'home' ? (
              <HomeView
                channels={channels}
                records={records}
                selectedChannelId={selectedChannelId}
                selectedModel={selectedModel}
                opts={opts}
                isRunning={isRunning}
                elapsedSec={elapsedSec}
                liveSamples={liveSamples}
                liveStatusText={liveStatusText}
                library={library}
                proxy={proxy}
                refModels={refModels}
                drawPool={drawPool}
                onSelectChannel={handleSelectChannel}
                onSelectModel={setSelectedModel}
                onChangeOpts={(patch) => setOpts((prev) => ({ ...prev, ...patch }))}
                onStartAudit={handleStartAudit}
                onCancelAudit={handleCancelAudit}
                onOpenReport={handleOpenReport}
                onQuickRetest={handleQuickRetest}
                onOpenAddSupplier={openAddSupplier}
                onOpenSettings={() => navigate('settings')}
              />
            ) : view === 'compare' ? (
              <CompareView
                channels={channels}
                records={records}
                onOpenReport={handleOpenReport}
                onBatchRetest={handleBatchRetest}
              />
            ) : view === 'history' ? (
              <HistoryView
                records={records}
                onOpenReport={handleOpenReport}
                onClearAll={handleClearRecords}
              />
            ) : view === 'channels' ? (
              <ChannelsView
                channels={channels}
                onAdd={openAddSupplier}
                onEdit={openEditSupplier}
                onDelete={handleDeleteChannel}
                onGoTest={handlePrepareTest}
                notify={notify}
              />
            ) : view === 'settings' ? (
              <SettingsView
                theme={theme}
                texture={texture}
                density={density}
                scale={scale}
                backupDir={backupDir}
                isolatedDir={isolatedDir}
                drawTimeoutSec={drawTimeoutSec}
                stats={stats}
                library={library}
                proxy={proxy}
                onTheme={handleTheme}
                onTexture={handleTexture}
                onDensity={handleDensity}
                onScale={handleScale}
                onBackupDirChange={(d) => {
                  setBackupDir(d);
                  void persistSetting({ backup_dir: d });
                }}
                onDrawTimeoutSave={handleDrawTimeoutSave}
                onLibraryUpdate={(lib) => {
                  setLibrary(lib);
                  void api.listRefModels().then(setRefModels).catch(() => {});
                }}
                onProxySave={handleProxySave}
                onProxyUpdate={setProxy}
                notify={notify}
              />
            ) : activeReport ? (
              <ReportView
                record={activeReport}
                theme={theme}
                pending2d={Boolean(pendingPelicans[activeReport.id]?.d2)}
                pending3d={Boolean(pendingPelicans[activeReport.id]?.d3)}
                onBack={() => navigate(prevView === 'report' ? 'history' : prevView)}
                onRetest={handleQuickRetest}
                onRetryPelican={(id, kind, effort, reroll) => void handleRetryPelican(id, kind, effort, reroll)}
                notify={notify}
              />
            ) : activeReportId && (fetchingReportId === activeReportId || notFoundReportId !== activeReportId) ? (
              <div className="empty-state">正在加载检测报告…</div>
            ) : (
              <div className="empty-state">未找到该检测报告</div>
            )}

            {view !== 'home' && (
              <footer className="editorial-footer">
                <div className="live-pill">
                  <span className="live-dot" />
                  <span>本地直连模式 · 密钥与记录存于隔离目录</span>
                  {library.ready && (
                    <span className="mono" style={{ color: 'var(--ink-4)' }}>
                      · Dubias 库{library.modelCount > 0 ? ` ${library.modelCount} 模型` : '已就绪'}
                    </span>
                  )}
                  <span style={{ color: 'var(--ink-4)' }}>·</span>
                  <button
                    type="button"
                    className="btn-quiet"
                    style={{ height: 22, padding: '0 4px', fontSize: '0.75rem', color: proxy.effectiveEnabled ? 'var(--ok)' : 'var(--ink-3)' }}
                    onClick={() => navigate('settings')}
                    data-tip="点击前往「偏好」调整代理设置或重新扫描本地端口"
                  >
                    {proxy.effectiveEnabled ? `代理 ${proxy.effectiveUrl.replace(/^[a-z0-9]+:\/\//i, '')}` : '直连模式'}
                  </button>
                </div>
                <div className="mono" style={{ color: 'var(--ink-4)' }}>
                  ModelLens 镜测 · 今日 {stats.todayRuns} 次 · 累计 {stats.totalRuns} 次
                </div>
              </footer>
            )}
          </div>
        </main>
      </div>

      {supplierModalOpen && (
        <SupplierModal
          editing={editingChannel}
          onClose={() => {
            setSupplierModalOpen(false);
            setEditingChannel(null);
          }}
          onSaved={handleSupplierSaved}
          notify={notify}
        />
      )}

      {logsOpen && <LogDrawer onClose={() => setLogsOpen(false)} notify={notify} />}

      <div id="toasts" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className="toast-item">
            <span
              style={{
                width: 7,
                height: 7,
                borderRadius: '50%',
                background: t.type === 'ok' ? 'var(--ok)' : t.type === 'warn' ? 'var(--warn)' : 'var(--ink-3)',
                flexShrink: 0,
              }}
            />
            <span>{t.msg}</span>
          </div>
        ))}
      </div>

      <TooltipHost />
    </>
  );
}
