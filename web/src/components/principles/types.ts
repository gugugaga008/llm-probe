import type { ComponentType } from 'react';

export const chapters = {
  真伪辨别: ['fingerprint', 'tokenizer'],
  基础体检与能力: ['speed', 'protocol', 'params', 'hierarchy', 'cache', 'tools'],
  高级压测: ['multi_needle', 'ifbench', 'multi_if', 'knowledge_cutoff', 'native_audio'],
} as const;

export type PrincipleTopicId = (typeof chapters)[keyof typeof chapters][number];
export type PrincipleStyle = 'flat' | 'iso';
export type PrincipleMode = 'normal' | 'shady';

export function isPrincipleTopic(value: string): value is PrincipleTopicId {
  return Object.values(chapters).flat().some(id => id === value);
}

export interface PrincipleStepMeta {
  title: string;
  caption: string;
}

export interface PrincipleVerdictCard {
  status: 'green' | 'amber' | 'red';
  metrics: [label: string, value: string][];
  takeaways: [meaning: string, impact: string, advice: string];
}

export interface PrincipleSceneProps {
  step: number;
  style: PrincipleStyle;
  mode: PrincipleMode;
  playing: boolean;
}

export interface PrincipleTopicDef {
  id: PrincipleTopicId;
  chapter: keyof typeof chapters;
  title: string;
  tag: string;
  Scene: ComponentType<PrincipleSceneProps>;
  steps: Record<PrincipleMode, [PrincipleStepMeta, PrincipleStepMeta, PrincipleStepMeta, PrincipleStepMeta]>;
  verdict: Record<PrincipleMode, PrincipleVerdictCard>;
}
