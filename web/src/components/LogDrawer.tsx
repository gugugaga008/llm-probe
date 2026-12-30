import React, { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import type { LogEntry } from '../types';
import { ModalMask } from './ModalMask';
import { RefreshButton } from './RefreshButton';

interface LogFilters {
  level: string;
  category: string;
  q: string;
}

interface LogDrawerProps {
  filters: LogFilters;
  onFiltersChange: (filters: LogFilters) => void;
  onClose: () => void;
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
}

const LEVELS = ['ALL', 'INFO', 'WARN', 'ERROR'] as const;

export function LogDrawer({ filters, onFiltersChange, onClose, notify }: LogDrawerProps) {
  const { level, category, q } = filters;
  const [entries, setEntries] = useState<LogEntry[]>([]);
  const [categories, setCategories] = useState<string[]>([]);
  const [logDir, setLogDir] = useState('');
  const [currentFile, setCurrentFile] = useState('');
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const latestRequest = useRef(0);

  const load = useCallback(async () => {
    const request = ++latestRequest.current;
    try {
      const res = await api.getLogs({ level, category, q, limit: 300 });
      if (request !== latestRequest.current) return;
      setEntries(res.entries || []);
      setCategories(res.categories || []);
      setLogDir(res.logDir || '');
      setCurrentFile(res.currentFile || '');
    } catch (err) {
      if (request === latestRequest.current) notify(`加载日志失败：${(err as Error).message}`, 'warn');
    } finally {
      if (request === latestRequest.current) setLoading(false);
    }
  }, [level, category, q, notify]);

  useEffect(() => {
    void load();
    return () => { latestRequest.current++; };
  }, [load]);

  useEffect(() => {
    if (!autoRefresh) return;
    const t = window.setInterval(() => {
      void load();
    }, 2500);
    return () => window.clearInterval(t);
  }, [autoRefresh, load]);

  const download = async () => {
    try {
      const response = await api.downloadLogs();
      const link = document.createElement('a');
      link.href = URL.createObjectURL(await response.blob());
      link.download = response.headers.get('Content-Disposition')?.match(/filename="([^"]+)"/)?.[1] || 'modellens.log';
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    } catch (err) {
      notify(`下载日志失败：${(err as Error).message}`, 'warn');
    }
  };

  const handleClear = async () => {
    try {
      await api.clearLogs(false);
      setEntries([]);
      notify('已清空内存日志缓冲（磁盘文件仍保留）', 'ok');
    } catch (err) {
      notify(`清空失败：${(err as Error).message}`, 'warn');
    }
  };

  const levelColor = (lv: string) =>
    lv === 'ERROR' ? 'var(--bad)' : lv === 'WARN' ? 'var(--warn)' : 'var(--ok)';

  return (
    <ModalMask label="运行日志与请求记录" onClose={onClose}>
      <div className="modal-panel wide log-drawer" style={{ maxWidth: 1020, maxHeight: '88vh', display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="modal-head" style={{ marginBottom: 0 }}>
          <div>
            <h2 style={{ fontSize: '1.02rem', fontWeight: 700, margin: 0 }}>运行日志与请求记录</h2>
            <div className="mono log-secondary" style={{ marginTop: 2 }}>
              {currentFile || logDir || '密钥已自动脱敏 · 保留近 14 天每日 .log'}
            </div>
          </div>
          <div className="inline-bar">
            <label className="chk" data-tip="每 2.5 秒自动拉取最新日志">
              <input
                type="checkbox"
                checked={autoRefresh}
                onChange={(e) => setAutoRefresh(e.target.checked)}
              />
              自动刷新
            </label>
            <button
              className="btn-line"
              style={{ height: 30, textDecoration: 'none' }}
              onClick={download}
              data-tip="下载今日完整 JSONL 日志文件"
            >
              下载 .log
            </button>
            <RefreshButton style={{ height: 30 }} onClick={() => void load()}>
              刷新
            </RefreshButton>
            <button className="btn-danger-quiet" style={{ height: 30 }} onClick={() => void handleClear()}>
              清空
            </button>
            <button className="btn-icon" onClick={onClose} aria-label="关闭日志">
              ✕
            </button>
          </div>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
          <div className="seg">
            {LEVELS.map((lv) => (
              <button
                key={lv}
                className={`seg-b ${level === lv ? 'active' : ''}`}
                onClick={() => onFiltersChange({ ...filters, level: lv })}
              >
                {lv === 'ALL' ? '全部' : lv}
              </button>
            ))}
          </div>

          <select
            className="input"
            style={{ width: 140, height: 32, padding: '0 10px' }}
            value={category}
            aria-label="日志分类"
            onChange={(e) => onFiltersChange({ ...filters, category: e.target.value })}
            data-tip="按模块分类筛选日志"
          >
            <option value="all">全部分类</option>
            {category !== 'all' && !categories.includes(category) && <option value={category}>{category}</option>}
            {categories.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>

          <input
            className="input mono"
            style={{ flex: 1, minWidth: 180, height: 32 }}
            placeholder="搜索模型、接口、报错关键词…"
            value={q}
            onChange={(e) => onFiltersChange({ ...filters, q: e.target.value })}
          />
          <span className="mono log-secondary">
            {entries.length} 条
          </span>
        </div>

        <div
          style={{
            flex: 1,
            minHeight: 300,
            maxHeight: '58vh',
            overflowY: 'auto',
            border: '1px solid var(--line)',
            borderRadius: 10,
            background: 'var(--bg-subtle)',
          }}
        >
          {loading ? (
            <div className="log-secondary" style={{ padding: 32, textAlign: 'center' }}>
              正在读取日志…
            </div>
          ) : entries.length === 0 ? (
            <div className="log-secondary" style={{ padding: 36, textAlign: 'center' }}>
              当前筛选条件下暂无日志记录
            </div>
          ) : (
            entries.map((e) => {
              const hasMeta = e.meta && Object.keys(e.meta).length > 0;
              const open = expandedId === e.id;
              return (
                <div
                  key={e.id}
                  style={{
                    borderBottom: '1px solid var(--line)',
                    padding: '7px 12px',
                    cursor: hasMeta ? 'pointer' : 'default',
                    background: open ? 'var(--bg)' : 'transparent',
                  }}
                  onClick={() => hasMeta && setExpandedId(open ? null : e.id)}
                >
                  <div className="log-entry">
                    <span className="mono log-secondary">
                      {e.time}
                    </span>
                    <span className="mono" style={{ fontWeight: 700, color: levelColor(e.level) }}>
                      {e.level}
                    </span>
                    <span className="tag-m" style={{ justifySelf: 'start' }}>
                      {e.category}
                    </span>
                    <span style={{ color: 'var(--ink-2)', wordBreak: 'break-word' }}>
                      {e.message}
                      {hasMeta && (
                        <button className="log-detail" aria-expanded={open}>
                          {open ? '▾ 收起' : '▸ 详情'}
                        </button>
                      )}
                    </span>
                  </div>
                  {open && hasMeta && (
                    <pre
                      className="mono log-meta"
                      style={{
                        padding: '8px 10px',
                        borderRadius: 6,
                        background: 'var(--bg-panel)',
                        border: '1px solid var(--line)',
                        color: 'var(--ink-2)',
                        whiteSpace: 'pre-wrap',
                        wordBreak: 'break-all',
                      }}
                    >
                      {JSON.stringify(e.meta, null, 2)}
                    </pre>
                  )}
                </div>
              );
            })
          )}
        </div>
      </div>
    </ModalMask>
  );
}
