import React, { useState } from 'react';
import type { AuditRecord } from '../types';
import { EFFORT_LABELS, PROTO_INFO } from '../types';
import { formatTps, verdictLabel } from '../utils/audit';
import { formatTimeShort, getAuthPct, tierTextCls, tpsTier, ttftTier } from '../utils/smartPaste';
import { BrandIcon } from '../components/Icons';
import { ModalMask } from '../components/ModalMask';

interface HistoryViewProps {
  records: AuditRecord[];
  onOpenReport: (r: AuditRecord) => void;
  onClearAll: () => void;
}

export function HistoryView({ records, onOpenReport, onClearAll }: HistoryViewProps) {
  const [confirmOpen, setConfirmOpen] = useState(false);

  return (
    <div className="view-fade">
      <div className="sec-bar" style={{ paddingBottom: 14, borderBottom: '1px solid var(--line)' }}>
        <div>
          <div style={{ fontSize: '1.05rem', fontWeight: 700 }}>检测记录</div>
          <div style={{ fontSize: '0.8rem', color: 'var(--ink-3)', marginTop: 2 }}>
            每次单站体检独立存档，点击任意记录进入该次完整报告
          </div>
        </div>
        {records.length > 0 && (
          <button className="btn-danger-quiet" onClick={() => setConfirmOpen(true)}>
            清空记录
          </button>
        )}
      </div>

      {records.length === 0 ? (
        <div className="empty-state" style={{ marginTop: 20 }}>
          暂无检测记录
        </div>
      ) : (
        <div className="bench-wrap history-table" role="region" aria-label="检测记录" tabIndex={0} style={{ marginTop: 6 }}>
          <table className="bench-table">
            <thead>
              <tr>
                <th>检测时间</th>
                <th>中转站与宣称模型</th>
                <th>首字 / 吞吐</th>
                <th>指纹置信度</th>
                <th>思考强度</th>
                <th>检测结论</th>
              </tr>
            </thead>
            <tbody>
              {records.map((r) => {
                const auth = getAuthPct(r);
                return (
                  <tr key={r.id} className="b-row" onClick={() => onOpenReport(r)}>
                    <td className="mono nowrap"><time dateTime={r.createdAt}>{formatTimeShort(r.createdAt)}</time></td>
                    <td>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 9 }}>
                        <BrandIcon
                          model={r.expectedModel || r.declaredModel}
                          family={r.fpMatchFamily}
                          brand={r.brand}
                          size={16}
                        />
                        <div>
                          <div style={{ fontWeight: 600 }}>
                            {r.channelName} <span className="tag-m">{PROTO_INFO[r.proto].label}</span>
                            {!!r.advancedTests?.length && <span className="tag-m" style={{ marginLeft: 5 }}>专项 {r.advancedTests.length}</span>}
                          </div>
                          <div className="mono" style={{ fontSize: '0.74rem', color: 'var(--ink-3)' }}>
                            {r.declaredModel}
                          </div>
                        </div>
                      </div>
                    </td>
                    <td className="mono nowrap">
                      <span className={tierTextCls(ttftTier(r.ttftText))} style={{ fontWeight: 600 }}>
                        {r.ttftText.toFixed(2)}s
                      </span>
                      <span style={{ color: 'var(--ink-4)', margin: '0 5px' }}>/</span>
                      <span className={tierTextCls(tpsTier(r.tps))} style={{ fontWeight: 600 }}>
                        {formatTps(r)}
                      </span>
                    </td>
                    <td className={`mono nowrap ${r.fpStatus === 'ok' ? 'sp-fast' : r.fpStatus === 'bad' ? 'sp-slow' : ''}`} style={{ fontWeight: 700 }}>
                      {r.fpStatus === 'skipped'
                        ? '未测'
                        : r.fpStatus === 'warn' && r.fpConfidence === 0
                          ? '—'
                          : `${auth.toFixed(1)}%`}
                    </td>
                    <td>
                      <span className="tag-m">{EFFORT_LABELS[r.effortUsed] || r.effortUsed}</span>
                    </td>
                    <td>
                      <span className={`status-dual ${r.fpStatus}`}>
                        <span className="s-dot" />
                        {verdictLabel(r)}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      {confirmOpen && (
        <ModalMask label="清空所有检测记录" onClose={() => setConfirmOpen(false)}>
          <div className="modal-panel">
            <div className="modal-head">
              <h2 style={{ fontSize: '1rem', fontWeight: 700, margin: 0 }}>清空所有检测记录</h2>
              <button className="btn-icon" onClick={() => setConfirmOpen(false)}>
                ✕
              </button>
            </div>
            <p style={{ margin: 0, color: 'var(--ink-2)', fontSize: '0.87rem' }}>
              将永久清空本地保存的 {records.length} 条检测记录，是否确认？
            </p>
            <div className="modal-foot">
              <button className="btn-quiet" onClick={() => setConfirmOpen(false)}>
                取消
              </button>
              <button
                className="btn-line"
                style={{ color: 'var(--bad)', borderColor: 'var(--bad)' }}
                onClick={() => {
                  setConfirmOpen(false);
                  onClearAll();
                }}
              >
                确认清空
              </button>
            </div>
          </div>
        </ModalMask>
      )}
    </div>
  );
}
