import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api, eventStream, getBasePath } from './api/client';
import type {
  AuditEventPayloads,
  AuditOptions,
  AuditRecord,
  AuditStage,
  Channel,
  DBStats,
  DensityMode,
  DrawPool,
  DrawingProgress,
  Effort,
  HealthCheckItem,
  LibraryInfo,
  PelicanProgress,
  ProxyConfig,
  RecordSummary,
  RefModel,
  ScaleMode,
  Schedule,
  TextureMode,
  ThemeMode,
  ViewName,
} from './types';
import { PROTO_INFO } from './types';
import { mergeChecks } from './utils/audit';
import { resolveTarget, targetOptions, targetTests } from './utils/targetModel';
import { BrandIcon } from './components/Icons';
import { Header } from './components/Header';
import { LogDrawer } from './components/LogDrawer';
import { topModal } from './components/ModalMask';
import { SupplierModal } from './components/SupplierModal';
import { TooltipHost } from './components/TooltipHost';
import { ChannelsView } from './views/ChannelsView';
import { CompareView } from './views/CompareView';
import { HistoryView } from './views/HistoryView';
import { HomeView, type LiveSampleState } from './views/HomeView';
import { ReportView } from './views/ReportView';
import { SettingsView } from './views/SettingsView';
import { AdvancedView } from './views/AdvancedView';
import { SchedulesView } from './views/SchedulesView';
import { PrinciplesView } from './views/PrinciplesView';

type AuditEvents = AuditEventPayloads & { sample: LiveSampleState };

const narrowViewport = window.matchMedia('(width < 960px)');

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

function parsePathname(pathname: string): { view: ViewName; reportId: string | null; principleTopic?: string } {
  const base = getBasePath();
  if (base && pathname.startsWith(base + '/')) pathname = pathname.slice(base.length);
  const clean = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname || '/';
  if (clean === '/' || clean === '') return { view: 'home', reportId: null };
  if (clean === '/compare') return { view: 'compare', reportId: null };
  if (clean === '/records' || clean === '/history') return { view: 'history', reportId: null };
  if (clean === '/providers' || clean === '/channels') return { view: 'channels', reportId: null };
  if (clean === '/settings') return { view: 'settings', reportId: null };
  if (clean === '/advanced') return { view: 'home', reportId: null };
  if (clean === '/schedules') return { view: 'schedules', reportId: null };
  const principleMatch = clean.match(/^\/principles(?:\/([^/]+))?$/);
  if (principleMatch) return { view: 'principles', reportId: null, principleTopic: principleMatch[1] };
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

function buildPathForView(view: ViewName, routeId?: string | null): string {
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
      return routeId ? `/records/${encodeURIComponent(routeId)}` : '/records';
    case 'advanced':
      return '/advanced';
    case 'schedules':
      return '/schedules';
    case 'principles':
      return routeId ? `/principles/${encodeURIComponent(routeId)}` : '/principles';
  }
}

function pushRoute(targetPath: string, compareIds?: string[]) {
  targetPath = getBasePath() + targetPath;
  if (window.location.pathname !== targetPath || compareIds || window.history.state?.compareIds) {
    window.history.pushState(compareIds ? { compareIds } : null, '', targetPath);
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

export function App({ onLogout, lowCodes }: { onLogout?: () => Promise<void>; lowCodes: boolean }) {
  const [initialRoute] = useState(() => parsePathname(window.location.pathname));
  const [view, setView] = useState<ViewName>(initialRoute.view);
  const [principleTopic, setPrincipleTopic] = useState<string | undefined>(initialRoute.principleTopic);
  const [prevView, setPrevView] = useState<ViewName>(initialRoute.view === 'report' ? 'history' : initialRoute.view);
  const [railOpen, setRailOpen] = useState(false);
  const [narrow, setNarrow] = useState(narrowViewport.matches);
  const railOverlay = narrow && railOpen;

  useEffect(() => {
    const update = () => setNarrow(narrowViewport.matches);
    narrowViewport.addEventListener('change', update);
    return () => narrowViewport.removeEventListener('change', update);
  }, []);

  useEffect(() => {
    if (!railOverlay) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented || event.isComposing || event.repeat || topModal()) return;
      event.preventDefault();
      setRailOpen(false);
      document.querySelector<HTMLButtonElement>('[aria-controls="side-rail"]')?.focus({ preventScroll: true });
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [railOverlay]);

  const [channels, setChannels] = useState<Channel[]>([]);
  const [records, setRecords] = useState<RecordSummary[]>([]);
  const [report, setReport] = useState<AuditRecord | null>(null);
  const [compareIds, setCompareIds] = useState<string[] | undefined>(() => window.history.state?.compareIds);
  const [schedules, setSchedules] = useState<Schedule[]>([]);
  const [gateway, setGateway] = useState({ channelId: '', model: '', manual: '' });
  const { channelId: selectedChannelId, model: selectedModel } = gateway;
  const selectGateway = useCallback((channelId: string, model: string) => {
    setGateway({ channelId, model, manual: '' });
  }, []);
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
  const target = useMemo(() => resolveTarget(gateway.model, refModels, gateway.manual), [gateway, refModels]);
  const [drawPool, setDrawPool] = useState<DrawPool>(DEFAULT_DRAW_POOL);
  const [logsOpen, setLogsOpen] = useState(false);
  const [logFilters, setLogFilters] = useState({ level: 'ALL', category: 'all', q: '' });
  const [loading, setLoading] = useState(true);

  const [opts, setOpts] = useState<AuditOptions>({
    channelId: '',
    model: '',
    effort: 'high',
    speedRounds: 1,
    fpRounds: 3,
    fpForceLow: true,
    tokenizer: true,
    checkHealth: true,
    checkTools: true,
    pelicanMode: '2d',
    drawPromptMode: 'random',
    drawPromptTitle: '',
    advancedTests: [],
    contextLength: '256k',
  });

  useEffect(() => {
    setOpts(prev => ({ ...prev, advancedTests: targetTests(prev.advancedTests, target.id, true) }));
  }, [target.id]);

  const [isRunning, setIsRunning] = useState(false);
  const [runId, setRunId] = useState<string | null>(null);
  const [elapsedSec, setElapsedSec] = useState(0);
  const [liveSamples, setLiveSamples] = useState<LiveSampleState[]>([]);
  const [liveStatusText, setLiveStatusText] = useState('');
  const [stage, setStage] = useState<AuditStage>('started');
  const [liveHealthChecks, setLiveHealthChecks] = useState<HealthCheckItem[]>([]);
  const [liveReportId, setLiveReportId] = useState<string | null>(null);
  const [pendingKinds, setPendingKinds] = useState<PelicanProgress['kind'][]>([]);
  const [pelicanProgress, setPelicanProgress] = useState<DrawingProgress>({});
  const [retrying, setRetrying] = useState<Record<string, { d2?: boolean; d3?: boolean }>>({});

  const [supplierModalOpen, setSupplierModalOpen] = useState(false);
  const [editingChannel, setEditingChannel] = useState<Channel | null>(null);
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  const esRef = useRef<EventSource | null>(null);
  const drawingOverrides = useRef<Partial<AuditRecord>>({});
  const timerRef = useRef<number | null>(null);
  const startMsRef = useRef<number>(0);
  const toastSeqRef = useRef<number>(1);
  const activeToasts = useRef(new Set<string>());

  const notify = useCallback((msg: string, type: 'ok' | 'warn' | 'info' = 'info') => {
    if (activeToasts.current.has(msg)) return;
    activeToasts.current.add(msg);
    const id = toastSeqRef.current++;
    setToasts((prev) => [...prev, { id, msg, type }]);
    window.setTimeout(() => {
      activeToasts.current.delete(msg);
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3200);
  }, []);

  useEffect(() => {
    if (lowCodes) notify('恢复码即将用完，请到偏好设置重新生成。', 'warn');
  }, [lowCodes, notify]);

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
      setBackupDir(res.settings.backup_dir || '');
      const parsedDrawTimeout = Number.parseInt(res.settings?.draw_timeout_sec || '', 10);
      if (Number.isFinite(parsedDrawTimeout) && parsedDrawTimeout >= 60 && parsedDrawTimeout <= 3600) {
        setDrawTimeoutSec(parsedDrawTimeout);
      }
      return res;
    } catch {
      return null;
    }
  }, []);

  const resultsRequest = useRef(0);
  const refreshScheduleResults = useCallback(async () => {
    const request = ++resultsRequest.current;
    try {
      const [items, settings] = await Promise.all([api.listRecords(), api.getSettings()]);
      if (request !== resultsRequest.current) return;
      setRecords(items);
      setStats(settings.stats);
    } catch (error) {
      if (request === resultsRequest.current) notify(`刷新检测记录失败：${(error as Error).message}`, 'warn');
    }
  }, [notify]);

  const previousView = useRef(view);
  useEffect(() => {
    if (loading || previousView.current === view) return;
    previousView.current = view;
    if (view === 'schedules' || view === 'history') void refreshScheduleResults();
  }, [loading, view, refreshScheduleResults]);

  const scheduleRequest = useRef(0);
  const schedulesLoading = useRef(false);
  const loadSchedules = useCallback(async (poll = false, silent = false) => {
    if (poll && schedulesLoading.current) return;
    const request = ++scheduleRequest.current;
    schedulesLoading.current = true;
    try {
      const items = await api.listSchedules();
      if (request === scheduleRequest.current) setSchedules(items);
    } catch (error) {
      if (!silent && request === scheduleRequest.current) notify((error as Error).message, 'warn');
    } finally {
      if (request === scheduleRequest.current) schedulesLoading.current = false;
    }
  }, [notify]);

  const showingSchedules = view === 'schedules';
  const sampling = schedules.some((item) => item.lastStatus === 'running');
  useEffect(() => {
    if (loading) return;
    void loadSchedules(false, !showingSchedules);
    return () => { scheduleRequest.current++; };
  }, [loading, showingSchedules, loadSchedules]);

  useEffect(() => {
    if (loading) return;
    const interval = sampling ? 2000 : showingSchedules ? 5000 : 30000;
    const timer = window.setInterval(() => void loadSchedules(true, !showingSchedules), interval);
    return () => window.clearInterval(timer);
  }, [loading, showingSchedules, sampling, loadSchedules]);

  const previousSchedules = useRef(new Map<string, Schedule>());
  useEffect(() => {
    const completed = schedules.some((item) => {
      const prev = previousSchedules.current.get(item.id);
      return prev && (item.completedRuns > prev.completedRuns ||
        (item.lastStatus !== 'running' && (prev.lastStatus === 'running' ||
          (item.lastRunAt && item.lastRunAt !== prev.lastRunAt))));
    });
    previousSchedules.current = new Map(schedules.map((item) => [item.id, item]));
    if (completed) void refreshScheduleResults();
  }, [schedules, refreshScheduleResults]);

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
          selectGateway(chs[0].id, chs[0].models[0] || '');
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
  }, [notify, selectGateway]);

  const stopStream = useCallback(() => {
    drawingOverrides.current = {};
    setPelicanProgress({});
    setPendingKinds([]);
    setLiveReportId(null);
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
    const redirectAdvanced = () => {
      if (window.location.pathname.replace(/\/+$/, '') === `${getBasePath()}/advanced`) {
        window.history.replaceState(null, '', `${getBasePath()}/`);
      }
    };
    redirectAdvanced();
    const onPopState = () => {
      redirectAdvanced();
      if (narrowViewport.matches) setRailOpen(false);
      const parsed = parsePathname(window.location.pathname);
      if (parsed.view === 'compare') setCompareIds(window.history.state?.compareIds);
      if (parsed.view !== 'report') {
        setPrevView(parsed.view);
      }
      setView(parsed.view);
      setPrincipleTopic(parsed.principleTopic);
      setActiveReportId(parsed.reportId);
      setNotFoundReportId(null);
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  useEffect(() => {
    if (loading || view !== 'report' || !activeReportId) return;
    if (report?.id === activeReportId) {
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
        setReport(rec);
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
  }, [loading, view, activeReportId, report, notFoundReportId]);

  const navigate = useCallback(
    (next: ViewName, routeId?: string, selectedRecords?: string[]) => {
      if (narrowViewport.matches) setRailOpen(false);
      if (next !== 'report') setPrevView(next);
      if (next === 'report' && routeId !== undefined) {
        setActiveReportId(routeId);
        setNotFoundReportId(null);
      }
      setView(next);
      if (next === 'compare') setCompareIds(selectedRecords);
      if (next === 'principles') setPrincipleTopic(routeId);
      const targetPath = buildPathForView(next, next === 'report' ? (routeId ?? activeReportId) : routeId);
      pushRoute(targetPath, selectedRecords);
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
        if (kv.backup_dir !== undefined) setBackupDir(res.settings.backup_dir ?? kv.backup_dir);
        return true;
      } catch (err) {
        notify(`保存偏好失败：${(err as Error).message}`, 'warn');
        return false;
      }
    },
    [notify]
  );

  const handleProxySave = async (mode: ProxyConfig['mode'], url: string) => {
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
    const ch = channels.find((c) => c.id === id);
    if (ch) selectGateway(id, ch.models[0] || '');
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
      selectGateway(ch.id, ch.models[0] || '');
    }
    setSupplierModalOpen(false);
    setEditingChannel(null);
    notify(isNew ? `已添加供应商「${ch.name}」` : `已保存供应商「${ch.name}」`, 'ok');
    void refreshSettings();
  };

  const handleDeleteChannel = async (id: string) => {
    try {
      await api.deleteChannel(id);
      setChannels((prev) => prev.filter((channel) => channel.id !== id));
      if (selectedChannelId === id) {
        const next = channels.find((channel) => channel.id !== id);
        selectGateway(next?.id || '', next?.models[0] || '');
      }
      notify('已删除供应商', 'ok');
      void refreshSettings();
    } catch (err) {
      notify(`删除失败：${(err as Error).message}`, 'warn');
    }
  };

  const handleOpenReport = (rec: { id: string }) => {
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
      selectGateway(chId, model || ch?.models[0] || '');
      setPrevView('home');
      setView('home');
      pushRoute('/');
      window.scrollTo({ top: 0, behavior: 'smooth' });
      notify(`已预填「${ch?.name || '所选中转站'}」，确认参数后点击「立即检测」`, 'info');
    },
    [channels, notify, selectGateway]
  );

  const handleDeleteRecords = async (ids?: string[]) => {
    try {
      const result = ids ? await api.batchDeleteRecords(ids) : await api.clearRecords();
      resultsRequest.current++;
      const deleted = new Set(ids);
      setRecords((prev) => ids ? prev.filter((record) => !deleted.has(record.id)) : []);
      setReport((prev) => prev && ids && !deleted.has(prev.id) ? prev : null);
      if (!ids || (activeReportId && deleted.has(activeReportId))) setActiveReportId(null);
      notify('deleted' in result ? `已删除 ${result.deleted} 条检测记录` : '已清空所有检测记录', 'ok');
      void refreshScheduleResults();
      return true;
    } catch (err) {
      notify(`删除失败：${(err as Error).message}`, 'warn');
      return false;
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
      const current = channelId === gateway.channelId && model === gateway.model;
      const selection = current ? target : resolveTarget(model, refModels);
      const comparison = targetOptions(selection.id, opts.fpRounds);
      if (!current) selectGateway(channelId, model);
      if (!comparison) {
        navigate('home');
        return;
      }
      const advancedTests = targetTests(opts.advancedTests, selection.id, selection.id !== target.id);
      if (opts.speedRounds <= 0 && comparison.fpRounds <= 0 && !opts.checkHealth && !opts.checkTools && opts.pelicanMode === 'off' && advancedTests.length === 0) {
        notify('请至少启用一项基础或高级专项检查', 'warn');
        return;
      }
      stopStream();
      setView('home');
      pushRoute('/');
      setIsRunning(true);
      setElapsedSec(0);
      setStage('started');
      setLiveHealthChecks([]);
      setLiveSamples(comparison.fpRounds > 0 ? makePendingSamples(comparison.fpRounds) : []);
      setLiveStatusText('正在连接中转站…');

      startMsRef.current = Date.now();
      timerRef.current = window.setInterval(() => {
        setElapsedSec((Date.now() - startMsRef.current) / 1000);
      }, 100);

      try {
        const payload: AuditOptions = {
          ...opts,
          ...comparison,
          advancedTests,
          channelId,
          model: model.trim(),
          drawPromptTitle: opts.drawPromptMode === 'random' ? opts.drawPromptTitle : '',
        };
        const { runId: newRunId } = await api.startAudit(payload);
        setRunId(newRunId);

        const es = eventStream(`/api/audits/${newRunId}/events`);
        esRef.current = es;
        let checks: HealthCheckItem[] = [];
        const mergeLiveRecord = (record: AuditRecord) => {
          checks = mergeChecks(checks, record.healthChecks ?? []);
          return { ...record, healthChecks: checks.length ? checks : undefined, ...drawingOverrides.current };
        };

        const parseData = <Payload,>(data: string): Payload | null => {
          try {
            const envelope = JSON.parse(data);
            return envelope && 'payload' in envelope ? envelope.payload : envelope;
          } catch {
            return null;
          }
        };

        const onAuditEvent = <Name extends keyof AuditEvents>(
          name: Name,
          handle: (payload: AuditEvents[Name] | null) => void
        ) => {
          es.addEventListener(name, (event) => {
            if ('data' in event && typeof event.data === 'string' && event.data) {
              handle(parseData<AuditEvents[Name]>(event.data));
            }
          });
        };

        onAuditEvent('stage', (data) => {
          const labels: Record<AuditStage, string> = {
            started: '正在连接中转站…',
            speed: '正在测速…',
            checks: '正在核验模型能力…',
            drawing: '正在生成画面…',
          };
          if (!data || !labels[data.stage]) return;
          setStage(data.stage);
          setLiveStatusText(data.message || labels[data.stage]);
        });

        onAuditEvent('adv_item_start', (item) => {
          if (item?.name) setLiveStatusText(`正在执行${item.name}…`);
        });

        onAuditEvent('health_item', (item) => {
          if (!item?.key) return;
          checks = mergeChecks(checks, [item]);
          setLiveHealthChecks(checks);
        });

        onAuditEvent('pelican_progress', (progress) => {
          if (progress?.kind !== '2d' && progress?.kind !== '3d') return;
          setPelicanProgress((prev) => ({ ...prev, [progress.kind]: progress }));
        });

        onAuditEvent('sample', (u) => {
          if (!u) return;
          setLiveSamples((prev) => {
            const next = prev.length ? [...prev] : makePendingSamples(Math.max(u.index + 1, comparison.fpRounds || 1));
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

        onAuditEvent('pelican', (d) => {
          if (!d) return;
          const k = String(d.kind || '').toUpperCase();
          if (d.state === 'running') {
            setLiveStatusText(`正在生成 ${k} 画面…`);
          } else if (d.ok) {
            setLiveStatusText(`${k} 画面已完成（${(d.time || 0).toFixed(1)}s）`);
          } else if (d.state === 'error' || d.error) {
            setLiveStatusText(`${k} 画面生成失败：${d.error || '未知错误'}`);
          }
        });

        onAuditEvent('core_ready', (data) => {
          if (!data?.record) return;
          const saved = mergeLiveRecord(data.record);
          const pend = data.pendingPelican ?? [];
          setLiveReportId(saved.id);
          setLiveHealthChecks(checks);
          setPendingKinds(pend);
          if (timerRef.current !== null) {
            window.clearInterval(timerRef.current);
            timerRef.current = null;
          }
          setIsRunning(false);
          setReport(saved);
          setPrevView('home');
          setActiveReportId(saved.id);
          setNotFoundReportId(null);
          setView('report');
          pushRoute(buildPathForView('report', saved.id));
          if (pend.length > 0) {
            setStage('drawing');
            notify('检测结果已就绪，正在后台绘图…', 'ok');
          } else {
            notify(`「${saved.channelName}」检测完成`, 'ok');
          }
          if (pend.length > 0) void refreshScheduleResults();
        });

        onAuditEvent('pelican_update', (data) => {
          if (!data) return;
          const { kind, record, ok, error } = data;
          if (kind) {
            setPelicanProgress((prev) => ({ ...prev, [kind]: undefined }));
            setPendingKinds((prev) => prev.filter((pending) => pending !== kind));
          }
          if (record) {
            const updated = mergeLiveRecord(record);
            setLiveHealthChecks(checks);
            setReport((prev) => prev?.id === updated.id ? updated : prev);
          }
          const lbl = kind === '2d' ? '2D' : '3D';
          if (ok) notify(`${lbl} 画面已完成`, 'ok');
          else if (error) notify(`${lbl} 画面生成失败：${error}`, 'warn');
        });

        onAuditEvent('completed', (record) => {
          const saved = record && mergeLiveRecord(record);
          stopStream();
          setIsRunning(false);
          setRunId(null);
          if (saved) setReport((prev) => prev?.id === saved.id ? saved : prev);
          void refreshScheduleResults();
        });

        onAuditEvent('error', (data) => {
          stopStream();
          setIsRunning(false);
          setRunId(null);
          notify(`检测失败：${data?.error || '连接异常'}`, 'warn');
        });

        es.addEventListener('cancelled', () => {
          stopStream();
          setIsRunning(false);
          setRunId(null);
          notify('已取消本次检测', 'info');
        });
      } catch (err) {
        stopStream();
        setIsRunning(false);
        setRunId(null);
        notify(`发起检测失败：${(err as Error).message}`, 'warn');
      }
    },
    [opts, gateway, target, refModels, selectGateway, navigate, stopStream, notify, refreshScheduleResults]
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
    const source = esRef.current;
    setRetrying((prev) => ({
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
      const drawing = kind === '2d'
        ? {
            pelican2dSvg: updated.pelican2dSvg,
            pelican2dNodes: updated.pelican2dNodes,
            pelican2dError: updated.pelican2dError,
            pelican2dTime: updated.pelican2dTime,
          }
        : {
            pelican3dHtml: updated.pelican3dHtml,
            pelican3dError: updated.pelican3dError,
            pelican3dTime: updated.pelican3dTime,
          };
      const retryPatch: Partial<AuditRecord> = { ...drawing };
      for (const field of ['totalInputTokens', 'totalOutputTokens', 'totalCachedTokens'] as const) {
        if (updated[field] != null) retryPatch[field] = updated[field];
      }
      const errMsg = kind === '2d' ? updated.pelican2dError : updated.pelican3dError;
      if (!errMsg && recordId === liveReportId && source && source === esRef.current) {
        drawingOverrides.current = { ...drawingOverrides.current, ...retryPatch };
        setPendingKinds((prev) => prev.filter((pending) => pending !== kind));
        setPelicanProgress((prev) => ({ ...prev, [kind]: undefined }));
      }
      setReport((record) => {
        if (record?.id !== updated.id) return record;
        return reroll ? updated : { ...record, ...retryPatch };
      });
      void refreshScheduleResults();
      if (errMsg) notify(`${kind.toUpperCase()} 绘图失败：${errMsg}`, 'warn');
      else notify(`${kind.toUpperCase()} 绘图已更新${updated.drawPromptTitle ? `（${updated.drawPromptTitle}）` : ''}`, 'ok');
    } catch (err) {
      notify(`重试失败：${(err as Error).message}`, 'warn');
    } finally {
      setRetrying((prev) => {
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
      selectGateway(ch.id, '');
      setView('home');
      pushRoute('/');
      notify(`请为「${ch.name}」填写模型 ID`, 'warn');
      return;
    }
    void runAuditFor(ch.id, model);
  };

  const activeReport = report?.id === activeReportId ? report : null;
  const isLiveReport = activeReport?.id === liveReportId;

  return (
    <>
      <Header
        onLogout={onLogout && (() => void onLogout().catch(() => notify('退出失败，请重试', 'warn')))}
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
        <div className={`rail-backdrop ${railOverlay ? 'open' : ''}`} aria-hidden="true" onClick={() => setRailOpen(false)} />
        <aside id="side-rail" className={`side-rail ${railOpen ? 'open' : ''}`} inert={!railOpen} aria-label="侧边历史栏">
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
                    <button
                      type="button"
                      key={ch.id}
                      className={`rail-item ${isActive ? 'active' : ''}`}
                      disabled={isRunning}
                      onClick={() => {
                        handleSelectChannel(ch.id);
                        navigate('home');
                      }}
                      data-tip={`${ch.name} · ${PROTO_INFO[ch.proto].label}`}
                    >
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
                        <BrandIcon brand={ch.brand || ch.models[0] || ch.name} size={15} />
                        <div style={{ minWidth: 0 }}>
                          <div style={{ fontSize: '0.84rem', fontWeight: 600, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                            {ch.name}
                          </div>
                          <div className="mono" style={{ fontSize: '0.68rem', color: 'var(--ink-4)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                            {ch.models[0] || PROTO_INFO[ch.proto].label}
                          </div>
                        </div>
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </aside>

        <main className="main-canvas" inert={railOverlay}>
          <div className="page-wrap">
            {loading ? (
              <div className="empty-state">正在连接本地 ModelLens 引擎…</div>
            ) : view === 'home' ? (
              <HomeView
                channels={channels}
                records={records}
                selectedChannelId={selectedChannelId}
                selectedModel={selectedModel}
                target={target}
                opts={opts}
                isRunning={isRunning}
                elapsedSec={elapsedSec}
                liveSamples={liveSamples}
                stage={stage}
                liveHealthChecks={liveHealthChecks}
                liveStatusText={liveStatusText}
                library={library}
                proxy={proxy}
                refModels={refModels}
                drawPool={drawPool}
                onSelectChannel={handleSelectChannel}
                onSelectModel={(model) => selectGateway(selectedChannelId, model)}
                onSelectTarget={(manual) => setGateway((prev) => ({ ...prev, manual }))}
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
                recordIds={compareIds}
                onReset={() => navigate('compare')}
                onOpenReport={handleOpenReport}
                onBatchRetest={handleBatchRetest}
              />
            ) : view === 'history' ? (
              <HistoryView
                records={records}
                onOpenReport={handleOpenReport}
                onCompare={(ids) => navigate('compare', undefined, ids)}
                onDelete={handleDeleteRecords}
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
                authEnabled={!!onLogout}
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
                onBackupDirSave={(dir) => persistSetting({ backup_dir: dir })}
                onDrawTimeoutSave={handleDrawTimeoutSave}
                onLibraryUpdate={(lib) => {
                  setLibrary(lib);
                  void api.listRefModels().then(setRefModels).catch(() => {});
                }}
                onProxySave={handleProxySave}
                onProxyUpdate={setProxy}
                notify={notify}
              />
            ) : view === 'advanced' ? (
              <AdvancedView
                channels={channels}
                initialChannelId={selectedChannelId}
                initialModel={selectedModel}
                initialContextLen="256k"
                notify={notify}
              />
            ) : view === 'schedules' ? (
              <SchedulesView
                refModels={refModels}
                channels={channels}
                notify={notify}
                schedules={schedules}
                setSchedules={setSchedules}
                loadSchedules={loadSchedules}
                onOpenRecord={(id) => handleOpenReport({ id })}
              />
            ) : view === 'principles' ? (
              <PrinciplesView topicId={principleTopic} onNavigate={navigate} />
            ) : activeReport ? (
              <ReportView
                key={activeReport.id}
                record={activeReport}
                theme={theme}
                stage={isLiveReport && pendingKinds.length ? stage : undefined}
                liveHealthChecks={isLiveReport ? liveHealthChecks : undefined}
                pelicanProgress={isLiveReport ? pelicanProgress : undefined}
                timeoutSec={drawTimeoutSec}
                retrying={retrying[activeReport.id]}
                pending2d={isLiveReport && pendingKinds.includes('2d')}
                pending3d={isLiveReport && pendingKinds.includes('3d')}
                onBack={() => navigate(prevView === 'report' ? 'history' : prevView, undefined, prevView === 'compare' ? compareIds : undefined)}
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

      {logsOpen && (
        <LogDrawer filters={logFilters} onFiltersChange={setLogFilters} onClose={() => setLogsOpen(false)} notify={notify} />
      )}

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
