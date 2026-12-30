import { getBasePath } from '../api/client';
import type { PrincipleTopicId } from './principles/types';

export function PrincipleShortcut({ topic }: { topic: PrincipleTopicId }) {
  return (
    <a className="principle-shortcut" href={`${getBasePath()}/principles/${topic}`} target="_blank" rel="noopener"
      aria-label="查看测试原理" data-tip="查看测试原理">?</a>
  );
}
