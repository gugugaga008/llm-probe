import type { AuditStage, HealthCheckItem } from '../types';
import { checkName, checkStatus } from '../utils/audit';

interface AuditProgressProps {
  stage: AuditStage;
  checks?: HealthCheckItem[];
  checksLabel?: string;
  drawingOff?: boolean;
}

export function AuditProgress({ stage, checks, checksLabel = '指纹与基础体检', drawingOff }: AuditProgressProps) {
  const current = stage === 'drawing' ? 2 : stage === 'checks' ? 1 : 0;
  const steps = ['独占测速', checksLabel, drawingOff ? '异步绘图（已关闭）' : '异步绘图'];
  return (
    <div className="audit-progress">
      <ol className="audit-steps" aria-label="检测进度">
        {steps.map((label, index) => (
          <li key={index} aria-current={index === current ? 'step' : undefined} className={index < current ? 'done' : ''}>
            <span className="mono">0{index + 1}</span>{label}
          </li>
        ))}
      </ol>
      {!!checks?.length && (
        <div className="audit-lights" aria-live="polite">
          {checks.map((item) => (
            <span key={item.key} className={`status-dual ${item.status}`} data-tip={item.summary}>
              <span className="s-dot" />{checkName(item)} · {checkStatus[item.status]}
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
