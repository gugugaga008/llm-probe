import React, { useCallback, useEffect, useState } from 'react';
import { api } from '../api/client';
import type { LogEntry } from '../types';

interface LogDrawerProps {
  onClose: () => void;
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
}

const LEVELS = ['ALL', 'INFO', 'WARN', 'ERROR'] as const;

export function LogDrawer({ onClose, notify }: LogDrawerProps) {
  const [entries, setEntries] = useState<LogEntry[]>([]);
  const [categories, setCategories] = useState<string[]>([]);
  const [logDir, setLogDir] = useState('');
  const [currentFile, setCurrentFile] = useState('');
  const [level, setLevel] = useState<string>('ALL');
  const [category, setCategory] = useState<string>('all');
  const [q, setQ] = useState('');
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      const res = await api.getLogs({ level, category, q, limit: 300 });
      setEntries(res.entries || []);
      setCategories(res.categories || []);
      setLogDir(res.logDir || '');
      setCurrentFile(res.currentFile || '');
    } catch (err) {
      notify(`加载日志失败：${(err as Error).message}`, 'warn');
    } finally {
      setLoading(false);
    }
  }, [level, category, q, notify]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!autoRefresh) return;
    const t = window.setInterval(() => {
      void load();
    }, 2500);
    return () => window.clearInterval(t);
  }, [autoRefresh, load]);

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
    <div className="modal-mask" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal-panel wide" style={{ maxWidth: 1020, width: '94vw', maxHeight: '88vh', display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="modal-head" style={{ marginBottom: 0 }}>
          <div>
            <h2 style={{ fontSize: '1.02rem', fontWeight: 700, margin: 0 }}>运行日志与请求记录</h2>
            <div className="mono" style={{ fontSize: '0.72rem', color: 'var(--ink-4)', marginTop: 2 }}>
              {currentFile || logDir || '密钥已自动脱敏 · 保留近 14 天每日 .log'}
            </div>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <label className="chk" style={{ fontSize: '0.76rem' }} data-tip="每 2.5 秒自动拉取最新日志">
              <input
                type="checkbox"
                checked={autoRefresh}
                onChange={(e) => setAutoRefresh(e.target.checked)}
              />
              自动刷新
            </label>
            <a
              className="btn-line"
              style={{ height: 30, textDecoration: 'none' }}
              href="/api/logs/download"
              data-tip="下载今日完整 JSONL 日志文件"
            >
              下载 .log
            </a>
            <button className="btn-quiet" style={{ height: 30 }} onClick={() => void load()}>
              刷新
            </button>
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
                onClick={() => setLevel(lv)}
              >
                {lv === 'ALL' ? '全部' : lv}
              </button>
            ))}
          </div>

          <select
            className="input"
            style={{ width: 140, height: 32, padding: '0 10px', fontSize: '0.79rem' }}
            value={category}
            onChange={(e) => setCategory(e.target.value)}
            data-tip="按模块分类筛选日志"
          >
            <option value="all">全部分类</option>
            {categories.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>

          <input
            className="input mono"
            style={{ flex: 1, minWidth: 180, height: 32, fontSize: '0.78rem' }}
            placeholder="搜索模型、接口、报错关键词…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          <span className="mono" style={{ fontSize: '0.74rem', color: 'var(--ink-4)' }}>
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
            <div style={{ padding: 32, textAlign: 'center', color: 'var(--ink-3)', fontSize: '0.84rem' }}>
              正在读取日志…
            </div>
          ) : entries.length === 0 ? (
            <div style={{ padding: 36, textAlign: 'center', color: 'var(--ink-3)', fontSize: '0.84rem' }}>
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
                  <div style={{ display: 'grid', gridTemplateColumns: '150px 56px 92px 1fr', gap: 10, alignItems: 'baseline', fontSize: '0.76rem' }}>
                    <span className="mono" style={{ color: 'var(--ink-4)' }}>
                      {e.time}
                    </span>
                    <span className="mono" style={{ fontWeight: 700, color: levelColor(e.level) }}>
                      {e.level}
                    </span>
                    <span className="tag-m" style={{ justifySelf: 'start', fontSize: '0.68rem', padding: '1px 6px' }}>
                      {e.category}
                    </span>
                    <span style={{ color: 'var(--ink-2)', wordBreak: 'break-word' }}>
                      {e.message}
                      {hasMeta && (
                        <span style={{ marginLeft: 6, color: 'var(--ink-4)', fontSize: '0.7rem' }}>
                          {open ? '▾' : '▸ 详情'}
                        </span>
                      )}
                    </span>
                  </div>
                  {open && hasMeta && (
                    <pre
                      className="mono"
                      style={{
                        margin: '6px 0 2px 318px',
                        padding: '8px 10px',
                        borderRadius: 6,
                        background: 'var(--bg-panel)',
                        border: '1px solid var(--line)',
                        fontSize: '0.72rem',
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
    </div>
  );
}
