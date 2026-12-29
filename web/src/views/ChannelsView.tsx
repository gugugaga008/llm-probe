import React, { useState } from 'react';
import type { Channel } from '../types';
import { PROTO_INFO } from '../types';
import { chunkKey } from '../utils/smartPaste';
import { BrandIcon, EyeIcon } from '../components/Icons';
import { ModalMask } from '../components/ModalMask';

interface ChannelsViewProps {
  channels: Channel[];
  onAdd: () => void;
  onEdit: (ch: Channel) => void;
  onDelete: (id: string) => void;
  onGoTest: (chId: string, model: string) => void;
  notify: (msg: string, type?: 'ok' | 'warn' | 'info') => void;
}

export function ChannelsView({ channels, onAdd, onEdit, onDelete, onGoTest, notify }: ChannelsViewProps) {
  const [mode, setMode] = useState<'table' | 'grid'>('table');
  const [visMap, setVisMap] = useState<Record<string, boolean>>({});
  const [deleting, setDeleting] = useState<Channel | null>(null);

  const toggleVis = (id: string) => setVisMap((m) => ({ ...m, [id]: !m[id] }));
  const copyKey = (k: string) => {
    navigator.clipboard?.writeText(k).catch(() => {});
    notify('已复制 API 密钥', 'ok');
  };

  return (
    <div className="view-fade">
      <div className="sec-bar" style={{ paddingBottom: 14, borderBottom: '1px solid var(--line)' }}>
        <div style={{ fontSize: '1.05rem', fontWeight: 700 }}>供应商与 API 密钥</div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <div className="seg">
            <button className={`seg-b ${mode === 'table' ? 'active' : ''}`} onClick={() => setMode('table')}>
              列表
            </button>
            <button className={`seg-b ${mode === 'grid' ? 'active' : ''}`} onClick={() => setMode('grid')}>
              网格
            </button>
          </div>
          <button className="btn-cta" onClick={onAdd}>
            + 添加供应商
          </button>
        </div>
      </div>

      {channels.length === 0 ? (
        <div className="empty-state" style={{ marginTop: 20 }}>
          还没有保存任何供应商。点击「+ 添加供应商」，支持智能粘贴文本与 Base64 密钥解码。
        </div>
      ) : mode === 'table' ? (
        <div className="bench-wrap provider-table" role="region" aria-label="供应商列表" tabIndex={0} style={{ marginTop: 6 }}>
          <table className="bench-table">
            <thead>
              <tr>
                <th>供应商</th>
                <th>协议</th>
                <th>Base URL</th>
                <th>API 密钥（点击眼睛显隐）</th>
                <th>模型</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {channels.map((ch) => (
                <tr key={ch.id} className="b-row" style={{ cursor: 'default' }}>
                  <td>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 9 }}>
                      <BrandIcon brand={ch.brand || ch.models[0] || ch.name} size={16} />
                      <div>
                        <div style={{ fontWeight: 600 }}>{ch.name}</div>
                        {ch.keyAlias && <div style={{ fontSize: '0.73rem', color: 'var(--ink-3)' }}>{ch.keyAlias}</div>}
                      </div>
                    </div>
                  </td>
                  <td>
                    <span className="tag-m">{PROTO_INFO[ch.proto].label}</span>
                  </td>
                  <td className="mono" style={{ fontSize: '0.78rem', color: 'var(--ink-3)' }}>
                    {ch.baseUrl}
                  </td>
                  <td>
                    <div style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }} className="mono">
                      <span style={{ fontSize: '0.79rem', userSelect: 'all' }}>{chunkKey(ch.apiKey, Boolean(visMap[ch.id]))}</span>
                      <button
                        className="btn-icon"
                        style={{ width: 26, height: 26 }}
                        onClick={() => toggleVis(ch.id)}
                        data-tip={visMap[ch.id] ? '闭眼隐藏' : '睁眼查看明文'}
                      >
                        <EyeIcon open={Boolean(visMap[ch.id])} />
                      </button>
                      <button
                        className="btn-icon"
                        style={{ width: 26, height: 26 }}
                        onClick={() => copyKey(ch.apiKey)}
                        data-tip="一键复制密钥"
                      >
                        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9">
                          <rect x="9" y="9" width="13" height="13" rx="2" />
                          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                        </svg>
                      </button>
                    </div>
                  </td>
                  <td className="mono" style={{ fontSize: '0.78rem', color: 'var(--ink-3)' }}>
                    {ch.models.length} 款
                  </td>
                  <td>
                    <button className="btn-quiet" onClick={() => onGoTest(ch.id, ch.models[0] || 'gpt-5.4')}>
                      去检测
                    </button>
                    <button className="btn-quiet" onClick={() => onEdit(ch)}>
                      编辑
                    </button>
                    <button className="btn-danger-quiet" onClick={() => setDeleting(ch)}>
                      删除
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="provider-grid">
          {channels.map((ch) => (
            <div key={ch.id} style={{ padding: '16px 0', borderBottom: '1px solid var(--line)', display: 'flex', flexDirection: 'column', gap: 9 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap' }}>
                <div className="provider-identity">
                  <BrandIcon brand={ch.brand || ch.models[0] || ch.name} size={16} />
                  <strong className="truncate" title={ch.name}>{ch.name}</strong>
                  <span className="tag-m">{PROTO_INFO[ch.proto].label}</span>
                </div>
                <div>
                  <button className="btn-quiet" onClick={() => onGoTest(ch.id, ch.models[0] || 'gpt-5.4')}>
                    去检测
                  </button>
                  <button className="btn-quiet" onClick={() => onEdit(ch)}>
                    编辑
                  </button>
                  <button className="btn-danger-quiet" onClick={() => setDeleting(ch)}>
                    删除
                  </button>
                </div>
              </div>
              <div className="mono" style={{ fontSize: '0.77rem', color: 'var(--ink-3)' }}>
                {ch.baseUrl}
              </div>
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }} className="mono">
                <span style={{ fontSize: '0.79rem' }}>{chunkKey(ch.apiKey, Boolean(visMap[ch.id]))}</span>
                <button className="btn-icon" style={{ width: 24, height: 24 }} onClick={() => toggleVis(ch.id)}>
                  <EyeIcon open={Boolean(visMap[ch.id])} />
                </button>
              </div>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                {ch.models.map((m) => (
                  <span key={m} className="tag-m" title={m}>
                    {m}
                  </span>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}

      {deleting && (
        <ModalMask label="移除供应商" onClose={() => setDeleting(null)}>
          <div className="modal-panel">
            <div className="modal-head">
              <h2 style={{ fontSize: '1rem', fontWeight: 700, margin: 0 }}>移除供应商</h2>
              <button className="btn-icon" onClick={() => setDeleting(null)}>
                ✕
              </button>
            </div>
            <p style={{ margin: 0, color: 'var(--ink-2)', fontSize: '0.87rem' }}>
              确定移除 <strong>{deleting.name}</strong> 吗？往期历史报告仍会保留。
            </p>
            <div className="modal-foot">
              <button className="btn-quiet" onClick={() => setDeleting(null)}>
                取消
              </button>
              <button
                className="btn-line"
                style={{ color: 'var(--bad)', borderColor: 'var(--bad)' }}
                onClick={() => {
                  const id = deleting.id;
                  setDeleting(null);
                  onDelete(id);
                }}
              >
                确认移除
              </button>
            </div>
          </div>
        </ModalMask>
      )}
    </div>
  );
}
