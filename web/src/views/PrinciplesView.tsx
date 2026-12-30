import { useEffect, useState } from 'react';
import { chapters, isPrincipleTopic, type PrincipleMode, type PrincipleStyle, type PrincipleTopicId, type PrincipleVerdictCard } from '../components/principles/types';
import { principleTopicMap } from '../components/principles/registry';
import { PastelDefs } from '../components/principles/primitives';
import '../components/principles/principles.css';

const icons = {
  flat: 'M12 3l10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5',
  iso: 'M12 2l9 5v10l-9 5-9-5V7zM3 7l9 5 9-5m-9 5v10',
  normal: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M8 12l3 3 5-6',
  shady: 'M12 3L2 21H22ZM12 10v4m0 3v.2',
  play: 'M6 4l13 8-13 8Z', pause: 'M8 5v14M16 5v14', restart: 'M3 4v6h6M3 10a9 9 0 1 1 2 8',
  chart: 'M4 3h16v18H4zM8 16v-4m4 4V7m4 9v-6',
  meaning: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M12 11v5m0-9v.2',
  impact: 'M2 12h5l3-9 4 18 3-9h5',
  advice: 'M9 18c0-4-4-4-4-9a7 7 0 0 1 14 0c0 5-4 5-4 9Zm1 3h4',
};

function Icon({ name }: { name: keyof typeof icons }) {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill={name === 'play' ? 'currentColor' : 'none'} stroke="currentColor"
    strokeWidth={name === 'pause' ? 3.6 : 1.9} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={icons[name]}/></svg>;
}

function Verdict({ card, tag }: { card: PrincipleVerdictCard; tag: string }) {
  const labels = ['说明什么','有什么影响','建议怎么做'];
  const symbols = ['meaning','impact','advice'] as const;
  return <section className={`pr-report pr-${card.status} pr-enter`} aria-label="真实结果对照卡">
    <div className="pr-report-head">
      <h2><Icon name="chart"/>真实结果对照卡</h2>
      <span><Icon name={card.status === 'green' ? 'normal' : 'shady'}/>{{green:'正常', amber:'留意', red:'异常'}[card.status]}</span>
      <small>{tag}　/　模拟报告</small>
    </div>
    <dl className="pr-metrics">{card.metrics.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
    <div className="pr-notes">{card.takeaways.map((text,index) => <div key={labels[index]}>
      <strong><Icon name={symbols[index]}/>{labels[index]}</strong><p>{text}</p>
    </div>)}</div>
  </section>;
}

interface PrinciplesProps {
  topicId?: string;
  onNavigate: (view: 'home' | 'advanced' | 'principles', topic?: PrincipleTopicId) => void;
}

const styleKey = 'modellens.principles.style';
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

export function PrinciplesView({ topicId, onNavigate }: PrinciplesProps) {
  const active = topicId && isPrincipleTopic(topicId) ? topicId : 'fingerprint';
  const topic = principleTopicMap[active];
  const [style, setStyle] = useState<PrincipleStyle>(() => {
    try { return localStorage.getItem(styleKey) === 'iso' ? 'iso' : 'flat'; }
    catch { return 'flat'; }
  });
  const [mode, setMode] = useState<PrincipleMode>('normal');
  const [zoom, setZoom] = useState(false);
  const [playing, setPlaying] = useState(!reducedMotion.matches);
  const [hidden, setHidden] = useState(document.hidden);
  const [position, setPosition] = useState({ active, step: 0, revision: 0, still: false });
  if (position.active !== active) setPosition({ active, step: 0, revision: 0, still: !playing });
  const { step, revision, still } = position;
  const script = topic.steps[mode];
  const meta = script[step];
  const Scene = topic.Scene;
  const advanced = topic.chapter === '高级压测' || active === 'tokenizer';
  const running = playing && !hidden;

  useEffect(() => {
    const visibility = () => setHidden(document.hidden);
    const motion = () => { if (reducedMotion.matches) setPlaying(false); };
    document.addEventListener('visibilitychange', visibility);
    reducedMotion.addEventListener('change', motion);
    return () => {
      document.removeEventListener('visibilitychange', visibility);
      reducedMotion.removeEventListener('change', motion);
    };
  }, []);

  function jump(next: number, freeze = !playing) {
    setPosition(previous => ({ active, step: next, revision: previous.revision+1, still: freeze }));
  }

  function selectStyle(next: PrincipleStyle) {
    if (style === next) return;
    setStyle(next);
    jump(step);
    try { localStorage.setItem(styleKey, next); } catch { return; }
  }

  return <div className="principles-page">
    <div className="pr-heading">
      <h1>测试原理</h1>
      <div className="pr-switch" role="group" aria-label="画面风格">
        {(['flat','iso'] as const).map(option => <button key={option} aria-pressed={option === style} onClick={() => selectStyle(option)}>
          <Icon name={option}/>{option === 'flat' ? '平面科普图解' : '2.5D 微缩工坊'}
        </button>)}
      </div>
    </div>
    <div className="pr-layout">
      <nav className="pr-index" aria-label="原理章节">
        {Object.entries(chapters).map(([chapter, ids],index) => <section key={chapter}>
          <h2>0{index+1}　{chapter}</h2>
          {ids.map(id => <button key={id} aria-current={active === id ? 'page' : undefined} onClick={() => {
            if (id !== active) onNavigate('principles',id);
          }}>
            {principleTopicMap[id].title}
            <Icon name="play"/>
          </button>)}
        </section>)}
      </nav>
      <div className="pr-body" data-paused={!running} data-still={still}>
        <section aria-label={topic.title}>
          <div className="pr-stage">
            <div className="pr-stage-head">
              <span>0{step+1} <small>/ 04</small></span><strong>{meta.title}</strong>
              <button className="pr-zoom" aria-pressed={zoom} onClick={() => setZoom(!zoom)}>{zoom ? '还原' : '放大'}</button>
              <div className="pr-switch pr-mode" role="group" aria-label="渠道类型">
                {(['normal','shady'] as const).map(option => <button key={option} aria-pressed={option === mode} onClick={() => {
                  if (option !== mode) { setMode(option); jump(step); }
                }}><Icon name={option}/>{option === 'normal' ? '正规渠道' : '掺水异常'}</button>)}
              </div>
            </div>
            <div className="pr-viewport" data-zoom={zoom}>
              <svg className="pr-scene" viewBox="0 0 1000 360" role="img" aria-label={`${topic.title} · ${meta.title}：${meta.caption}`}>
                <PastelDefs/>
                <g key={`${active}-${revision}`} className="pr-enter"><Scene style={style} mode={mode} step={step} playing={running}/></g>
              </svg>
            </div>
          </div>
          <div className="pr-caption">
            <span className="pr-wave" aria-hidden="true"><i/><i/><i/><i/><i/></span>
            <span aria-live="polite"><span key={`${active}-${revision}`} className="pr-enter">{meta.caption}</span></span>
          </div>
          <div className="pr-controls" role="group" aria-label="播放与步骤">
            <button className="pr-round pr-play" aria-label={playing ? '暂停播放' : '继续播放'} onClick={() => {
              if (still) jump(step, false);
              setPlaying(!playing);
            }}><Icon name={playing ? 'pause' : 'play'}/></button>
            {script.map(({ title },index) => <button className={`pr-step ${index < step ? 'pr-done' : ''}`} key={index}
              aria-current={index === step ? 'step' : undefined} onClick={() => jump(index)}>
              {index === step && <i key={`${active}-${revision}`} onAnimationEnd={() => jump((index+1)%4, false)}/>}
              <b>{index+1}</b>{title}
            </button>)}
            <button className="pr-round" aria-label="重新播放" onClick={() => { jump(0,false); setPlaying(true); }}><Icon name="restart"/></button>
          </div>
        </section>
        <Verdict key={`${active}-${mode}`} card={topic.verdict[mode]} tag={topic.tag}/>
        <button className="pr-cta" onClick={() => onNavigate(advanced ? 'advanced' : 'home')}>{advanced ? '去高级测试 →' : '去首页实测 →'}</button>
      </div>
    </div>
  </div>;
}
