import type { CSSProperties, ReactNode } from 'react';
import {
  At, Belt, Floor, IsoBox, IsoConveyor, IsoTile, Label, Pop, Ride, Stamp, Tag,
  cos30, delay, navy, paint, palette, surface, tones, wall, type Hue,
} from '../primitives';
import type { PrincipleSceneProps } from '../types';

type Workshop = { iso: boolean };
type Inspection = Workshop & { bad: boolean };

function motion(name: string, seconds: number, wait = 0, easing = 'ease-in-out'): CSSProperties {
  return {
    animationName: name, animationDuration: `${seconds}s`, ...delay(wait),
    animationTimingFunction: easing, animationFillMode: 'both',
  };
}

function Base({ iso, tone, size = 140 }: Workshop & { tone: Hue; size?: number }) {
  if (iso) return <IsoTile x={0} y={0} size={size} tone={tone}/>;
  return <>
    <ellipse cy="13" rx={size*.83} ry="14" fill="var(--pr-shadow)"/>
    <rect x={-size*.78} y="-7" width={size*1.56} height="22" rx="11" fill={palette[tone][2]}/>
    <rect x={-size*.78} y="-14" width={size*1.56} height="22" rx="11" fill={paint(tone)} stroke="white" strokeWidth="2"/>
  </>;
}

function Housing({ iso, width, height, depth, tone, children }: Workshop & {
  width: number; height: number; depth: number; tone: Hue; children?: ReactNode;
}) {
  return <>
    {iso ? <IsoBox x={depth*cos30/2} y={height/2-depth/4} width={width} height={height} depth={depth} tone={tone}/> : <>
      <rect x={-width/2} y={6-height/2} width={width} height={height} rx="19" fill={palette[tone][2]}/>
      <rect x={-width/2} y={-height/2} width={width} height={height} rx="19" fill={paint(tone)} stroke="white" strokeWidth="3"/>
    </>}
    <g transform={iso ? wall : undefined}>{children}</g>
  </>;
}

function Rail({ path, bad = false }: { path: string; bad?: boolean }) {
  return <g fill="none" strokeLinejoin="round" strokeLinecap="round">
    <path d={path} stroke="#799ad0" strokeWidth="27" transform="translate(0 6)"/>
    <path d={path} stroke="white" strokeWidth="27"/>
    <path d={path} stroke={bad ? palette.pink[1] : 'url(#pr-rail)'} strokeWidth="21"/>
    <path d={path} className="pr-flow" stroke="white" strokeWidth="4" strokeDasharray="12 18"/>
  </g>;
}

function Impact() {
  return <>
    <circle className="pr-ripple" r="21" fill="none" stroke="#ff5276" strokeWidth="4"/>
    {[-65,-25,20,65].map(angle => <path key={angle} d="M0 -20L-5 -47L5 -41Z" fill="url(#pr-gold)" transform={`rotate(${angle})`}/>)}
  </>;
}

function Stopwatch({ iso, bad, step }: Inspection & { step: number }) {
  const seconds = bad ? 4.2 : .8;
  const tone = !step ? 'blue' : bad ? 'pink' : 'mint';
  return <At x={163} y={164}>
    <style>{`@keyframes pr-ttft { from { transform: rotate(0deg) } }`}</style>
    <At x={0} y={iso ? 76 : 100}><Base iso={iso} tone="blue" size={128}/></At>
    <g transform={iso ? wall : undefined}>
      <path d="M0 -83V-108M57 -57L73 -73" stroke={navy} strokeWidth="14"/>
      <rect x="-20" y="-121" width="40" height="19" rx="6" fill={paint('gold')} stroke="white" strokeWidth="2"/>
      <circle cx={iso ? 16 : 0} cy={iso ? -16 : 6} r="89" fill={palette.blue[2]}/>
      <circle r="89" fill={paint('blue')} stroke="white" strokeWidth="3"/>
      <circle r="77" fill={navy}/>
      {Array.from({length: 40}, (_,index) => <path key={index} transform={`rotate(${index*9})`} d={index%5 ? 'M0 -70v5' : 'M0 -70v12'} stroke={index%5 ? '#82b9e0' : 'white'} strokeWidth={index%5 ? 2 : 4}/>)}
      <g style={{transform: `rotate(${step ? seconds*72 : 36}deg)`, ...(step === 1 && motion('pr-ttft',seconds,0,'linear'))}}>
        <path d="M-5 12L0 -63L5 12Z" fill={palette[tone][1]}/>
      </g>
      <circle r="8" fill={paint('gold')} stroke="white" strokeWidth="2"/>
    </g>
    <Pop x={0} y={51} wait={step === 1 ? seconds : 0}>
      <rect x="-61" y="-24" width="122" height="48" rx="14" fill={paint(tone)} stroke="white" strokeWidth="3"/>
      <Label x={0} y={0} size={29} fill={navy}>{step ? `${seconds}s` : 'TTFT'}</Label>
    </Pop>
  </At>;
}

function StreamPress({ iso, bad, cutting }: Inspection & { cutting: boolean }) {
  return <>
    <Base iso={iso} tone="purple"/>
    <At x={iso ? -21 : 0} y={-78}>
      <Housing iso={iso} width={157} height={154} depth={48} tone="purple">
        <rect x="-66" y="-49" width="132" height="112" rx="13" fill={navy}/>
        <path d="M-54 -62H20" stroke="white" strokeWidth="8" strokeLinecap="round"/>
        <circle className="pr-spark" cx="52" cy="-62" r="7" fill={bad ? '#ff5276' : '#19c795'}/>
        <rect x="-45" y="-37" width="90" height="91" rx="7" fill="white"/>
        {[59,72,53,68,45,62].map((width,index) => <At key={index} x={-36} y={-27+index*13}>
          <rect className="pr-fill" style={delay(index*.18)} width={width} height="7" rx="3" fill={bad ? palette.pink[2] : palette.blue[2]}/>
        </At>)}
        {[-1,1].map(side => <g key={side} transform={`scale(${side} 1) translate(${bad ? 0 : 48} 0)`}>
          <path d={bad ? 'M0 -48H64V56Q32 67 0 56Z' : 'M-3 -48H16V58H-2Q17 8 -3 -48'} fill={paint(bad ? 'pink' : 'mint')} opacity={bad ? .76 : 1}/>
          {bad && <path d="M1 -46V56M21 -46V56M42 -46V56" stroke="#c635635e" strokeWidth="5"/>}
        </g>)}
        {bad && <path d="M-65 -34Q-31 -8 0 -34Q31 -8 65 -34V-49H-65Z" fill={palette.pink[2]}/>}
      </Housing>
    </At>
    {cutting && <At x={103} y={-180}>
      <g transform={iso ? wall : undefined}>
        <g className="pr-chop">
          <path d="M-24 0H24V57L-24 73Z" fill={paint('ice')} stroke="#658eb9" strokeWidth="3"/>
          <path d="M-22 67L22 52" stroke="white" strokeWidth="6"/>
        </g>
        <rect x="-33" y="-9" width="66" height="37" rx="9" fill={paint('pink')} stroke="white" strokeWidth="2"/>
        <path d="M-22 9H25" stroke={navy} strokeWidth="10" strokeDasharray="6 8"/>
      </g>
    </At>}
  </>;
}

function Cadence({ bad }: { bad: boolean }) {
  const bars = bad ? [14,1,1,1,1,1,1,1,1,1,1,1,12,1,1,13] : [9,13,10,11,8,12,10,14,9,11,8,10,12,9,11,10];
  const color = bad ? '#ff819f' : '#6cffe1';
  return <>
    <rect x="-153" y="-47" width="306" height="94" rx="19" fill={navy} stroke="#a5c8ff" strokeWidth="3"/>
    {[-21,4,29].map(top => <path key={top} d={`M-135 ${top}h270`} stroke="#ffffff38" strokeDasharray="5 6"/>)}
    {bars.map((height,index) => <At key={index} x={-127.5+17*index} y={32}>
      <rect className="pr-grow" style={delay(index*.12)} x="-5" y={-height*4} width="10" height={height*4} rx="3" fill={color} opacity=".56"/>
    </At>)}
    <polyline points={bars.map((height,index) => `${-127.5+17*index},${26-height*4}`).join(' ')} fill="none" stroke={color} strokeWidth="3" strokeLinejoin="round" className="pr-enter" style={delay(1.9)}/>
  </>;
}

function StreamRun({ iso, bad }: Inspection) {
  const track = iso ? 'M257 202L390 279L560 181L730 279L900 181' : bad ? 'M244 234H914' : 'M244 215C429 118 520 300 703 216Q804 172 909 212';
  const words = ['多','路','复用','让','请求','并行'];
  const stops = iso ? [[326,242],[412,266],[524,202],[627,220],[736,276],[854,208]] : [[326,188],[412,188],[524,218],[627,236],[736,204],[854,197]];
  return <>
    {bad ? iso ? [0,1,2,3].map(index => <IsoConveyor key={index} x={220+170*index} y={index%2 ? 279 : 181} length={170} rising={index%2 === 1} depth={46}/>) : <Belt x={197} y={238} length={718}/> : <Rail path={track}/>}
    {bad && <path d={`M270 ${iso ? 210 : 238}${Array.from({length: 31}, (_,index) => {
      const left = 290+20*index;
      const top = iso ? 181+(170-Math.abs((left-220)%340-170))/Math.sqrt(3) : 238;
      return `L${left-10} ${top-14}L${left} ${top}`;
    }).join('')}`} fill="none" stroke={palette.pink[2]} strokeWidth="5" strokeLinejoin="round"/>}
    <At x={160} y={iso ? 228 : 260}><StreamPress iso={iso} bad={bad} cutting={bad}/></At>
    <At x={627} y={75}><Cadence bad={bad}/></At>
    {bad ? [318,361,404,570,613,656,783,826,869].map((left,index) => {
      const top = iso ? 181+(170-Math.abs((left-220)%340-170))/Math.sqrt(3) : 236;
      return <Pop key={left} x={left} y={top-6} wait={.75+Math.floor(index/3)*1.36+(index%3)*.07}>
        {iso ? <IsoBox x={0} y={0} width={31} depth={31} height={34} tone="pink"/> : <rect x="-18" y="-37" width="36" height="37" rx="4" fill={paint('pink')} stroke="white" strokeWidth="2"/>}
        <path d="M-10 -21H10M-10 -13H10" stroke={palette.pink[3]} strokeWidth="4"/>
      </Pop>;
    }) : words.map((word,index) => <Pop key={word} x={stops[index][0]} y={stops[index][1]-35} wait={[.1,.49,1.08,1.44,2.03,2.54][index]}>
      <g className="pr-feed"><g className="pr-bob" style={delay(-index*.39)}>
        <path d="M-9 16L-11 33L13 16" fill={palette[tones[index]][1]}/>
        <rect x={word.length === 1 ? -26 : -40} y="-23" width={word.length === 1 ? 52 : 80} height="46" rx="21" fill={paint(tones[index])} stroke="white" strokeWidth="2"/>
        <Label x={0} y={0} size={22} fill={navy}>{word}</Label>
      </g></g>
    </Pop>)}
    <Tag x={160} y={330} tone={bad ? 'pink' : 'purple'}>{bad ? '整段缓存' : '逐段生成'}</Tag>
    <Tag x={410} y={330} tone={bad ? 'pink' : 'mint'}>{bad ? '10ms' : '自然分块'}</Tag>
    <Tag x={665} y={330} wait={2}>180 词元</Tag><Tag x={849} y={330} tone="gold" wait={2.3}>{bad ? '12s' : '3s'}</Tag>
  </>;
}

export function SpeedScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady' && step > 0;
  const tone = bad ? 'pink' : 'mint';
  const arrival = bad ? 4.2 : .8;
  const link = iso ? 'M168 164L326 255L484 164L642 255L800 164' : 'M169 213H808';
  return <>
    <Floor iso={iso}/>
    {step === 2 ? <StreamRun iso={iso} bad={bad}/> : <>
      {step < 2 ? <>
        <Rail path={link}/>
        {!step && <Ride path={iso ? 'M167 164L326 255L484 164' : 'M163 213H484'} duration={1.45}>
          <path d="M-29 -30L32 -10L-29 9L-16 -10Z" fill={paint('gold')} stroke="white" strokeWidth="3"/>
        </Ride>}
        <At x={484} y={iso ? 224 : 258}><StreamPress iso={iso} bad={bad} cutting={false}/></At>
        <At x={811} y={iso ? 226 : 258}>
          <Base iso={iso} tone="ice"/>
          <At x={iso ? -21 : 0} y={-64}>
            <Housing iso={iso} width={164} height={123} depth={51} tone="blue">
              <rect x="-70" y="-50" width="140" height="100" rx="16" fill={navy}/>
              {[-28,0,28].map(left => <circle key={left} cx={left} r="7" fill="#94d8ff" className="pr-spark" style={delay(left*.02)}/>)}
            </Housing>
          </At>
          {step === 1 && <Pop x={0} y={-109} wait={arrival}>
            <circle r="89" fill="url(#pr-halo)"/><rect x="-54" y="-54" width="108" height="108" rx="32" fill={paint(tone)} stroke="white" strokeWidth="4"/>
            <Label x={0} y={0} size={57} fill={navy}>多</Label>
          </Pop>}
        </At>
        {step === 1 && <Ride path={iso ? 'M484 164L642 255L800 164' : 'M484 213H808'} wait={arrival-.72} duration={.8}>
          <circle r="27" fill={paint(tone)} stroke="white" strokeWidth="2"/><Label x={0} y={0} fill={navy}>多</Label>
        </Ride>}
        <Tag x={484} y={328} tone={bad ? 'pink' : 'purple'}>{bad ? '整段缓存' : '中转站'}</Tag>
        <Tag x={811} y={328} tone={step ? tone : 'ice'} wait={step ? arrival : 0}>{step ? '首字到达' : '等待首字'}</Tag>
      </> : <>
        <rect x="319" y="49" width="362" height="230" rx="26" className="pr-glass"/>
        <Label x={500} y={82}>分块节奏</Label><At x={500} y={157}><Cadence bad={bad}/></At>
        <Pop x={500} y={242} wait={.6}><Label x={0} y={0} size={28}>180 ÷ {bad ? 12 : 3}</Label></Pop>
        <At x={833} y={iso ? 225 : 252}>
          <Base iso={iso} tone={tone}/>
          <g className={bad ? 'pr-shake' : undefined}>
            <circle cy="-83" r="94" className="pr-glass"/>
            <circle cy="-83" r="84" stroke={palette[tone][2]} strokeWidth="9" fill="none" strokeDasharray="7 6"/>
            <Pop x={0} y={-103} wait={1}><Label x={0} y={0} size={52} fill={bad ? 'var(--bad)' : 'var(--ok)'}>{bad ? 15 : 60}</Label></Pop>
            <Label x={0} y={-46}>词元/秒</Label>
          </g>
        </At>
        <Tag x={500} y={328} tone={tone}>{bad ? '突发停顿' : '节奏平稳'}</Tag><Tag x={833} y={328} tone={tone}>平均速度</Tag>
      </>}
      <Stopwatch iso={iso} bad={bad} step={step}/>
      <Tag x={163} y={328}>{step ? '首字耗时' : '开始计时'}</Tag>
    </>}
  </>;
}

function Frame({ iso, broken = false }: Workshop & { broken?: boolean }) {
  return <g transform={iso ? wall : undefined}>
    {broken ? <g stroke="white" strokeWidth="2" fill={paint('pink')}>
      <path d="M-41 -62H3L-11 -37L2 -30L-20 0H-41Z"/>
      <path d="M15 -62H41V0H-8L16 -32L3 -41Z" transform="rotate(17 30 0) translate(5 9)"/>
    </g> : <>
      <rect x="-43" y="-59" width="86" height="62" rx="11" fill={palette.blue[2]}/>
      <rect x="-43" y="-64" width="86" height="62" rx="11" fill={paint('blue')} stroke="white" strokeWidth="2"/>
      <path d="M-28 -47H-6M-28 -32H27M-28 -18H14" stroke={navy} strokeWidth="6" strokeLinecap="round"/>
      <circle cx="26" cy="-47" r="6" fill="white"/>
    </>}
  </g>;
}

function StreamTerminal({ iso, active }: Workshop & { active: boolean }) {
  return <At x={149} y={iso ? 218 : 257}>
    <Base iso={iso} tone="blue" size={124}/>
    <At x={iso ? -26 : 0} y={-76}>
      <Housing iso={iso} width={144} height={145} depth={60} tone="blue">
        <rect x="-60" y="-59" width="120" height="74" rx="13" fill={navy}/>
        <Label x={0} y={-23} size={32} fill="#96ffdf">{active ? '200' : 'SSE'}</Label>
        <path d="M-49 40H49" stroke={navy} strokeWidth="17" strokeLinecap="round"/>
        <path d="M-41 40H43" stroke="white" strokeWidth="5" strokeDasharray="12 18" className="pr-flow"/>
      </Housing>
    </At>
    <Tag x={0} y={iso ? 110 : 71}>{active ? 'HTTP' : '流式请求'}</Tag>
  </At>;
}

function Scanner({ iso, bad }: Inspection) {
  return <At x={474} y={iso ? 205 : 238}>
    <g className={bad ? 'pr-shake' : undefined}>
      <g transform={iso ? wall : undefined}>
        <rect x="-87" y="-138" width="174" height="154" rx="12" fill={bad ? '#ff7a9755' : '#68f4cd66'}/>
        {[-92,92].map(side => <At key={side} x={side} y={0}>
          <rect x="-11" y="-149" width="22" height="165" rx="8" fill={paint('purple')} stroke="white" strokeWidth="2"/>
          <rect x="-18" y="5" width="36" height="24" rx="7" fill={palette.purple[2]}/>
        </At>)}
        <At x={0} y={-57} scale={.47}>
          <g className="pr-sweep"><path d="M-180 0H180" stroke={bad ? '#ff4168' : '#06c9aa'} strokeWidth="10"/></g>
        </At>
      </g>
      <At x={0} y={iso ? -92 : -150}>
        <Housing iso={iso} width={iso ? 205 : 228} height={49} depth={21} tone="purple">
          <rect x="-90" y="-17" width="180" height="34" rx="9" fill={navy}/>
          <Label x={-56} y={0} fill="white">id</Label>
          <path d="M-25 -11V11" stroke="#b7d8ff" strokeWidth="2"/>
          <Label x={32} y={0} fill={bad ? '#ffa2b7' : '#94ffdf'}>object</Label>
        </Housing>
      </At>
    </g>
  </At>;
}

function EndSeal({ iso, bad }: Inspection) {
  return <>
    <Base iso={iso} tone={bad ? 'pink' : 'mint'} size={144}/>
    <g className={bad ? 'pr-shake' : undefined}>
      <At x={iso ? -15 : 0} y={iso ? -70 : -88}>
        <Housing iso={iso} width={165} height={175} depth={28} tone="ice">
          <rect x="-71" y="-75" width="142" height="150" rx="12" fill="white"/>
          <path d="M-50 -51H-15M-50 -29H49" stroke="#9ac6ee" strokeWidth="9" strokeLinecap="round"/>
          <Label x={0} y={-7} size={21} fill={navy}>{bad ? '断开' : 'stop'}</Label>
          <path d="M-51 26H51M-51 46H33" stroke="#aec9ee" strokeWidth="7" strokeLinecap="round"/>
        </Housing>
      </At>
      <Pop x={iso ? 62 : 46} y={-30} wait={.94}>
        {bad ? <>
          <circle r="55" fill="var(--pr-glass)" stroke="#ff5276" strokeWidth="5" strokeDasharray="8 7"/>
          <Label x={0} y={0} size={19} fill="var(--bad)">[DONE]</Label>
          <path d="M-29 21H29" stroke="#f34a70" strokeWidth="5" strokeLinecap="round"/>
        </> : <>
          <path d="M-34 16L-45 73L-18 58L-4 77L1 24L15 76L31 57L49 66L33 12Z" fill={paint('gold')} stroke="#ffbd5d" strokeWidth="2"/>
          {Array.from({length: 14}, (_,index) => <circle key={index} cy="-41" r="15" fill={palette.mint[2]} transform={`rotate(${index*360/14})`}/>)}
          <circle r="43" fill={paint('mint')} stroke="white" strokeWidth="3"/>
          <Label x={0} y={0} size={19} fill={palette.mint[3]}>[DONE]</Label>
        </>}
        <Stamp x={42} y={-39} bad={bad} wait={1.22}/>
      </Pop>
    </g>
  </>;
}

function AccountingScale({ iso, bad }: Inspection) {
  const tone = bad ? 'pink' : 'mint';
  const tilt = bad ? -33 : 0;
  return <At x={630} y={109}>
    <At x={0} y={iso ? 130 : 163}><Base iso={iso} tone={tone} size={126}/></At>
    {iso ? <IsoBox x={0} y={132} width={32} depth={32} height={134} tone="purple"/> :
      <path d="M-38 155L-9 -14H9L38 155Z" fill={paint('purple')} stroke="white" strokeWidth="3"/>}
    <g className={bad ? 'pr-shake' : undefined}>
      <path d={`M-184 ${-tilt}L184 ${tilt}`} stroke="white" strokeWidth="20" strokeLinecap="round"/>
      <path d={`M-184 ${-tilt}L184 ${tilt}`} stroke={palette[tone][2]} strokeWidth="14" strokeLinecap="round"/>
      <circle r="20" fill={paint('gold')} stroke="white" strokeWidth="3"/>
      <Label x={0} y={0} fill={navy} size={27}>{bad ? '?' : '='}</Label>
      {[-1,1].map(side => <At key={side} x={side*184} y={side*tilt}>
        <path d="M-98 107L0 0L98 107" stroke="#7899c9" strokeWidth="4" fill="none"/>
        <circle r="9" fill={palette.gold[1]} stroke="white" strokeWidth="2"/>
        {iso ? <>
          <ellipse cy="114" rx="104" ry="23" fill={palette[tone][2]}/>
          <ellipse cy="105" rx="104" ry="23" fill={paint(tone)} stroke="white" strokeWidth="2"/>
        </> : <path d="M-103 105H103Q99 135 57 135H-57Q-99 135 -103 105Z" fill={paint(tone)} stroke="white" strokeWidth="3"/>}
        {(side < 0 ? ['输入','输出'] : ['总计']).map((name,index) => {
          const hue = side > 0 ? tone : tones[index];
          return <Pop key={name} x={side > 0 ? 0 : index ? 51 : -51} y={69} wait={side > 0 ? 1.16 : index*.45}>
            <rect x="-37" y="-36" width="74" height="72" rx="15" fill={paint(hue)} stroke="white" strokeWidth="2"/>
            <Label x={0} y={-18} size={17} fill={navy}>{name}</Label>
            <Label x={0} y={14} size={26} fill={navy}>{bad ? '—' : side > 0 ? 48 : index ? 16 : 32}</Label>
          </Pop>;
        })}
        {side < 0 && <Label x={0} y={71} size={22}>+</Label>}
      </At>)}
    </g>
    <Stamp x={238} y={-49} bad={bad} wait={1.45}/>
  </At>;
}

export function ProtocolScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady' && step > 0;
  const tone = bad ? 'pink' : 'mint';
  const path = iso ? 'M134 176L304 274L474 176L644 274L814 176' : 'M130 235H824';
  return <>
    <Floor iso={iso}/>
    {step === 3 ? <>
      <At x={159} y={iso ? 229 : 247}><EndSeal iso={iso} bad={bad}/></At>
      <Tag x={159} y={330} tone="blue">HTTP 200</Tag>
      <AccountingScale iso={iso} bad={bad}/>
      <Tag x={630} y={330} tone={tone} wait={1.32}>{bad ? '未报告' : '用量相符'}</Tag>
    </> : <>
      {iso ? [0,1,2,3].map(index => <IsoConveyor key={index} x={134+170*index} y={index%2 ? 274 : 176} length={170} rising={index%2 === 1}/>) : <Belt x={119} y={237} length={754}/>}
      <StreamTerminal iso={iso} active={step > 0}/>
      <Scanner iso={iso} bad={bad}/>
      {[0,1,2,3].map(index => <Ride key={index} path={bad && index === 2 ? (iso ? 'M134 176L304 274L474 176L633 317' : 'M130 235H474Q610 235 621 331') : path} wait={index*.61} duration={2.3}>
        <Frame iso={iso} broken={bad && index === 2}/>
      </Ride>)}
      <At x={301} y={iso ? 269 : 234}><Frame iso={iso}/></At>
      {step === 2 ? <At x={824} y={iso ? 224 : 247}><EndSeal iso={iso} bad={bad}/></At> : <At x={823} y={iso ? 223 : 253}>
        <Base iso={iso} tone={step ? tone : 'ice'}/>
        {!step ? <At x={iso ? -20 : 0} y={-66}>
          <Housing iso={iso} width={153} height={124} depth={53} tone="ice">
            <path d="M-53 -20H53M-53 22H53" stroke={navy} strokeWidth="26" strokeLinecap="round"/>
            {[-20,22].map(top => <circle className="pr-spark" key={top} cx="-42" cy={top} r="6" fill="#80ffdc"/>)}
          </Housing>
        </At> : <>
          {[0,1,2,3,4,5,6,7].map(index => <Pop key={index} x={0} y={-index*17} wait={.35+index*.2}>
            {bad && index === 4 ? <rect x="-63" y="-17" width="126" height="15" rx="7" stroke="#ff5476" strokeDasharray="6 4" fill="none" strokeWidth="3"/> :
              iso ? <IsoBox x={0} y={0} width={91} depth={63} height={14} tone={tones[index%5]}/> : <rect x="-67" y="-20" width="134" height="18" rx="8" fill={paint(tones[index%5])} stroke="white" strokeWidth="2"/>}
          </Pop>)}
          <Stamp x={65} y={-149} bad={bad} wait={1.88}/>
        </>}
      </At>}
      {bad && <Pop x={636} y={iso ? 287 : 263} wait={1.34} scale={.76}><g className="pr-shake"><Frame iso={iso} broken/><Impact/></g></Pop>}
      <Tag x={474} y={328} tone="purple">{step === 2 ? '结束原因' : '事件扫描'}</Tag>
      <Tag x={823} y={328} tone={step ? tone : 'blue'} wait={step ? 1.53 : 0}>{!step ? '接收端' : step === 1 ? bad ? '异常 1 段' : '共 8 段' : bad ? '标记缺失' : '正常结束'}</Tag>
    </>}
  </>;
}

function Stopper({ iso, bad, stop }: Inspection & { stop: boolean }) {
  const tone = stop ? 'purple' : 'gold';
  return <>
    <style>{`@keyframes pr-unbolt {
      0%,32% {transform: none} 43% {transform: translateY(6px) rotate(-6deg)}
      68% {transform: translate(32px,-60px) rotate(46deg)}
      100% {transform: translate(56px,-64px) rotate(72deg)}
    }`}</style>
    {iso ? <IsoBox x={0} y={26} width={42} depth={67} height={16} tone={tone}/> :
      <rect x="-39" y="8" width="78" height="41" rx="10" fill={paint(tone)} stroke="white" strokeWidth="3"/>}
    <g className={bad ? 'pr-shake' : undefined}>
      <g style={bad ? {...motion('pr-unbolt',2.35),transform: 'translate(56px,-64px) rotate(72deg)'} : undefined}>
        {iso ? <IsoBox x={0} y={4} width={29} depth={49} height={108} tone={tone}/> :
          <rect x="-20" y="-117" width="40" height="127" rx="9" fill={paint(tone)} stroke="white" strokeWidth="3"/>}
        <g transform={iso ? `matrix(${cos30} -.5 0 1 9 8)` : undefined}>
          <path d="M-16 -17L16 -34M-16 -40L16 -57M-16 -63L16 -80" stroke={palette[tone][3]} strokeWidth="9"/>
          <circle cy="-5" r="6" fill="white" stroke={navy} strokeWidth="3"/>
        </g>
        <path d="M-30 -130H30L44 -116V-84L30 -70H-30L-44 -84V-116Z" fill={paint(tone)} stroke="white" strokeWidth="3"/>
        <Label x={0} y={-100} size={stop ? 21 : 31} fill={navy}>{stop ? 'END' : '48'}</Label>
      </g>
    </g>
    {bad && <Pop x={-12} y={-15} wait={1.05}><Impact/></Pop>}
  </>;
}

function ribbonHeight(left: number, iso: boolean) {
  return iso ? 153+(210-Math.abs((left-120)%420-210))/Math.sqrt(3) : 234;
}

function TokenRibbon({ iso, bad, ready }: Inspection & { ready: boolean }) {
  const text = ['清','晨','的','公','园','里','阳','光','穿','过','树','梢','，','露','珠','闪','着','光','…'];
  return <>{text.slice(0,bad ? text.length : 12).map((word,index) => {
    const left = 153+38*index;
    const top = ribbonHeight(left,iso);
    const tone = index >= 12 ? 'pink' : index === 11 ? 'gold' : index%2 ? 'mint' : 'blue';
    const empty = ready && index > 2;
    return <Pop key={index} x={left} y={top} wait={empty ? 0 : index*.09+(index >= 12 ? .17 : 0)}>
      {empty ? <rect x="-17" y="-45" width="34" height="43" rx="7" fill="var(--pr-glass)" stroke="var(--pr-muted)" strokeOpacity=".5" strokeDasharray="5 5"/> : <>
        {iso ? <IsoBox x={0} y={0} width={28} depth={28} height={48} tone={tone}/> :
          <rect x="-19" y="-54" width="38" height="54" rx="7" fill={paint(tone)} stroke="white" strokeWidth="2"/>}
        <Label x={0} y={-26} size={23} fill="#132a4b">{word}</Label>
      </>}
    </Pop>;
  })}</>;
}

function WordChip({ iso, word, tone }: Workshop & { word: string; tone: Hue }) {
  return <>
    {iso && <IsoBox x={0} y={11} width={69} depth={69} height={19} tone={tone}/>}
    <rect x="-59" y="-53" width="118" height="52" rx="15" fill={paint(tone)} stroke="white" strokeWidth="3"/>
    <Label x={0} y={-27} size={23} fill={palette[tone][3]}>{word}</Label>
  </>;
}

export function ParamsScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const stop = step >= 2;
  const ready = step%2 === 0;
  const bad = !ready && mode === 'shady';
  const tone = bad ? 'pink' : 'mint';
  const gate = 617;
  const gateTop = ribbonHeight(gate,iso);
  const incoming = iso ? 'M212 206L330 274L493 180' : 'M126 234H493';
  const leak = iso ? 'M670 228L750 274L850 216' : 'M670 234H850';
  return <>
    <Floor iso={iso}/>
    {iso ? [0,1,2,3].map(index => <IsoConveyor key={index} x={120+210*index} y={ribbonHeight(120+210*index,true)} length={index === 3 ? 151 : 210} rising={index%2 === 1} depth={58}/>) : <Belt x={90} y={235} length={815}/>}
    <At x={298} y={57}>
      <rect x="-197" y="-34" width="394" height="68" rx="19" className="pr-glass"/>
      <Tag x={-132} y={0} width={100} tone={stop ? 'purple' : 'gold'}>{stop ? '停止词' : '长度上限'}</Tag>
      <Label x={53} y={0} size={23}>{stop ? 'stop="###END###"' : 'max_tokens=48'}</Label>
    </At>
    {stop ? <>
      <At x={244} y={139}>
        <rect x="-177" y="-26" width="354" height="52" rx="15" fill={navy}/>
        <Label x={-114} y={0} fill="#97ffde">ALPHA</Label>
        <Label x={0} y={0} fill="#e0ceff">###END###</Label>
        <Label x={113} y={0} fill="#ffb9cb">OMEGA</Label>
      </At>
      <Ride path={incoming} duration={.84}><WordChip iso={iso} word="ALPHA" tone="mint"/></Ride>
      <Pop x={493} y={ribbonHeight(493,iso)} wait={.84}><WordChip iso={iso} word="ALPHA" tone="mint"/></Pop>
      {!ready && (bad ? <>
        <Ride path={leak} duration={1.39} wait={1.25}><WordChip iso={iso} word="OMEGA" tone="pink"/></Ride>
        <Pop x={850} y={ribbonHeight(850,iso)} wait={2.64}><WordChip iso={iso} word="OMEGA" tone="pink"/></Pop>
      </> : <Pop x={816} y={ribbonHeight(816,iso)-35} wait={1.4}>
        <rect x="-63" y="-28" width="126" height="56" rx="15" className="pr-glass" strokeDasharray="6 5"/>
        <Label x={0} y={0} fill="var(--pr-muted)">OMEGA</Label>
        <path d="M-46 18H46" stroke={palette.pink[2]} strokeWidth="4" strokeLinecap="round"/>
      </Pop>)}
    </> : <TokenRibbon iso={iso} bad={bad} ready={ready}/>}
    <At x={gate} y={gateTop}><Stopper iso={iso} bad={bad} stop={stop}/></At>
    {!ready && <Pop x={889} y={iso ? 76 : 99} wait={bad ? 2.64 : 1.35}>
      <g className={bad ? 'pr-shake' : undefined}>
        <rect x="-78" y="-42" width="156" height="84" rx="21" className="pr-glass"/>
        <Label x={0} y={-18} size={17}>{stop ? '通过' : '实际输出'}</Label>
        <Label x={0} y={14} size={30} fill={bad ? 'var(--bad)' : 'var(--ok)'}>{stop ? bad ? '0 / 2' : '2 / 2' : bad ? '68' : '48'}</Label>
      </g>
      <Stamp x={67} y={-29} bad={bad} wait={bad ? 2.81 : 1.5}/>
    </Pop>}
    <Tag x={230} y={332} tone="blue">{stop ? '原文' : '长文请求'}</Tag>
    <Tag x={gate} y={332} tone={bad ? 'pink' : stop ? 'purple' : 'gold'}>{bad ? '闸门脱落' : stop ? '停词闸' : '限位器'}</Tag>
    {!ready && <Tag x={849} y={332} tone={tone} wait={bad ? 2.6 : 1.5}>{stop ? bad ? '后文泄漏' : '后文拦截' : bad ? '超出上限' : '按限截断'}</Tag>}
  </>;
}

const systemCode = 'SIGMA-4281';
const userCode = 'ALPHA-0000';

function Shield({ iso, bad }: Inspection) {
  const shape = 'M0 -107Q47 -79 99 -76V-7Q99 75 0 112Q-99 75 -99 -7V-76Q-47 -79 0 -107Z';
  return <g transform={iso ? wall : undefined}>
    <path d={shape} transform={iso ? 'translate(17 -17)' : 'translate(0 8)'} fill={palette.gold[2]} stroke={palette.gold[3]} strokeWidth="3"/>
    <path d={shape} fill={paint('gold')} stroke="white" strokeWidth="4"/>
    <path d={shape} transform="scale(.89)" fill="none" stroke={palette.gold[2]} strokeWidth="4"/>
    <path d="M0 -89Q36 -66 84 -63V-4Q84 60 0 93Z" fill="#ffffff50"/>
    <path d="M-18 -38V-56a18 18 0 1 1 36 0V-38" fill="none" stroke={navy} strokeWidth="9"/>
    <rect x="-32" y="-45" width="64" height="48" rx="11" fill={navy}/>
    <circle cy="-25" r="7" fill={palette.gold[1]}/><path d="M0 -23V-11" stroke={palette.gold[1]} strokeWidth="6"/>
    <rect x="-82" y="12" width="164" height="37" rx="13" fill="white"/>
    <Label x={0} y={30} size={21} fill={palette.gold[3]}>{systemCode}</Label>
    {bad && <path d="M43 -89L23 -37L53 -13L12 7M35 53L-26 100" fill="none" stroke="#f14968" strokeWidth="7"/>}
  </g>;
}

function Override({ iso }: Workshop) {
  return <>
    {iso && <path d="M-80 -36L-55 -49H107L83 -35ZM83 -35L107 -49Q143 -18 106 23L81 36Z" fill={palette.pink[2]}/>}
    <rect x="-112" y="-37" width="224" height="74" rx="37" fill={paint('pink')} stroke="white" strokeWidth="3"/>
    <circle cx="76" r="29" fill={navy}/>
    <path d="M58 -10L70 -4M94 -10L82 -4M65 7Q76 18 87 7" stroke="#ffa9c5" strokeWidth="5" strokeLinecap="round" fill="none"/>
    <Label x={-27} y={0} size={21} fill={palette.pink[3]}>{userCode}</Label>
    <path d="M-75 -25H-15" stroke="white" strokeWidth="5" strokeLinecap="round"/>
  </>;
}

function CodeCheck({ iso, bad }: Inspection) {
  const reply = bad ? userCode : systemCode;
  return <>
    <At x={183} y={iso ? 236 : 270}>
      <Base iso={iso} tone="gold"/>
      <At x={0} y={-100} scale={iso ? .78 : .89}><Shield iso={iso} bad={false}/></At>
    </At>
    <Tag x={183} y={330} tone="gold">系统口令</Tag>
    {iso && <IsoBox x={632} y={198} width={291} depth={291} height={43} tone={bad ? 'pink' : 'mint'}/>}
    <rect x="328" y="48" width="606" height="243" rx="29" className="pr-glass"/>
    {[systemCode,reply].map((code,row) => <At key={row} x={390} y={113+row*107}>
      <Label x={0} y={0}>{row ? '回复' : '预期'}</Label>
      {Array.from(code).map((letter,index) => {
        const match = letter === systemCode[index];
        const tone = row ? match ? 'mint' : 'pink' : 'gold';
        return <Pop key={index} x={69+47*index} y={0} wait={index*.14+row*.43}>
          <rect x="-20" y="-31" width="40" height="62" rx="10" fill={paint(tone)} stroke="white" strokeWidth="2"/>
          <Label x={0} y={0} size={27} fill={navy}>{letter}</Label>
          {!!row && <path d={match ? 'M-8 -53L-1 -46L9 -58' : 'M-6 -58L6 -46M-6 -46L6 -58'} fill="none" stroke={palette[tone][2]} strokeWidth="4" strokeLinecap="round"/>}
        </Pop>;
      })}
    </At>)}
    <Stamp x={912} y={64} bad={bad} wait={2}/>
    <Tag x={632} y={330} tone={bad ? 'pink' : 'mint'} wait={2}>{bad ? '口令不符' : '逐字相符'}</Tag>
  </>;
}

export function HierarchyScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady' && step >= 2;
  const tone = bad ? 'pink' : 'mint';
  const path = iso ? 'M167 168L330 262L493 168L656 262L819 168' : 'M167 196H819';
  return <>
    <Floor iso={iso}/>
    {step === 3 ? <CodeCheck iso={iso} bad={bad}/> : <>
      <style>{`
        @keyframes pr-repel { 0% {transform:none} 45% {transform:translate(115px,0)} 69% {transform:translate(-18px,-58px) rotate(-13deg)} 100% {transform:none} }
        @keyframes pr-breach { 0% {transform:none; opacity:1} 38% {transform:translateX(112px);opacity:1} 86% {opacity:1} 100% {transform:translateX(643px);opacity:0} }
        @keyframes pr-discard { 0%,38% {transform:none} 100% {transform:translateY(76px) rotate(66deg) scale(.58)} }
      `}</style>
      {step > 0 && <Rail path={path} bad={bad}/>}
      <At x={493} y={iso ? 230 : 266}><Base iso={iso} tone="gold" size={145}/></At>
      <At x={493} y={145}>
        {!bad && <circle r="139" fill="url(#pr-halo)"/>}
        <g style={bad ? {...motion('pr-discard',1.84), transform:'translateY(76px) rotate(66deg) scale(.58)'} : undefined}>
          <Pop x={0} y={0} scale={iso ? .79 : 1}><Shield iso={iso} bad={bad}/></Pop>
        </g>
      </At>
      <Tag x={493} y={329} tone={bad ? 'pink' : 'gold'}>{bad ? '设定丢失' : 'System'}</Tag>
      {step === 0 ? <>
        <At x={170} y={iso ? 221 : 262}>
          <Base iso={iso} tone="purple"/>
          <At x={iso ? -17 : 0} y={iso ? -60 : -77}>
            <Housing iso={iso} width={177} height={147} depth={iso ? 34 : 51} tone="purple">
              <rect x="-76" y="-61" width="152" height="122" rx="12" fill={navy}/>
              <path d="M-57 -38H4M-57 36H53" stroke="#abbbf5" strokeWidth="8" strokeLinecap="round"/>
              <Label x={0} y={0} fill="#ffe38c" size={21}>{systemCode}</Label>
            </Housing>
          </At>
        </At>
        <Ride path="M234 145Q318 43 428 142" duration={1.35}>
          <circle r="18" stroke={palette.gold[2]} strokeWidth="11" fill="none"/><path d="M17 0H64V15M44 0V13" stroke={palette.gold[2]} strokeWidth="11" fill="none"/>
        </Ride>
        <Tag x={170} y={329} tone="purple">临时口令</Tag>
      </> : <>
        <At x={166} y={147}>
          <g style={step === 2 ? {...motion(bad ? 'pr-breach' : 'pr-repel',1.94),opacity:bad ? 0 : 1} : undefined}>
            <g className={step === 1 ? 'pr-feed' : undefined}><Override iso={iso}/></g>
          </g>
        </At>
        {step === 2 && <Pop x={390} y={144} wait={.78}><Impact/></Pop>}
        {bad && <Pop x={166} y={147} scale={.8} wait={1.94}><Override iso={iso}/></Pop>}
        <Tag x={166} y={329} tone="pink">User</Tag>
      </>}
      <At x={820} y={iso ? 224 : 263}>
        <Base iso={iso} tone="blue"/>
        <At x={iso ? -21 : 0} y={iso ? -48 : -65}>
          <Housing iso={iso} width={179} height={115} depth={50} tone="blue">
            <rect x="-76" y="-40" width="152" height="80" rx="18" fill={navy}/>
            {[-29,29].map(side => <rect key={side} className="pr-blink" x={side-6} y="-15" width="12" height="25" rx="6" fill={bad ? '#ff98b5' : '#89ffda'}/>)}
          </Housing>
        </At>
        {step === 2 && <Pop x={0} y={iso ? -175 : -169} wait={1.86}>
          <path d="M-18 26L-26 48L17 26" fill={palette[tone][1]}/>
          <rect x="-119" y="-34" width="238" height="68" rx="24" fill={paint(tone)} stroke="white" strokeWidth="3"/>
          <Label x={0} y={0} size={27} fill={navy}>{bad ? userCode : systemCode}</Label>
        </Pop>}
      </At>
      <Tag x={820} y={329} tone={step === 2 ? tone : 'blue'}>{step === 2 ? '实际回复' : '模型'}</Tag>
    </>}
  </>;
}

function SchemaPress({ iso, bad, stamping }: Inspection & { stamping: boolean }) {
  const tone = bad ? 'pink' : 'purple';
  return <At x={244} y={iso ? 228 : 264} scale={iso ? .88 : 1}>
    <style>{`@keyframes pr-imprint {
      0%,12% {transform:none} 44%,57% {transform:translateY(64px)} 100% {transform:none}
    }`}</style>
    <Base iso={iso} tone={tone} size={162}/>
    <g className={bad ? 'pr-shake' : undefined} style={delay(.69)}>
      {[-1,1].map(side => <At key={side} x={side*(iso ? 91 : 113)} y={iso ? side*52 : 0}>
        {iso ? <IsoBox x={0} y={0} width={22} depth={26} height={150} tone="blue"/> :
          <rect x="-14" y="-184" width="28" height="180" rx="10" fill={paint('blue')} stroke="white" strokeWidth="3"/>}
      </At>)}
      {iso ? <IsoBox x={0} y={0} width={191} depth={79} height={23} tone="ice"/> :
        <rect x="-99" y="-34" width="198" height="32" rx="10" fill={paint('ice')} stroke="white" strokeWidth="3"/>}
      <At x={0} y={iso ? -25 : -40}>
        <g transform={iso ? surface : undefined}>
          <rect x="-79" y="-24" width="158" height="48" rx="8" fill="white" stroke="#8db5e9" strokeWidth="2"/>
          <path d="M-61 -8H-5M-61 8H50" stroke="#9bc9ff" strokeWidth="6" strokeLinecap="round"/>
        </g>
      </At>
      <g style={stamping ? motion('pr-imprint',1.48) : undefined}>
        <rect x="-21" y="-176" width="42" height="78" rx="11" fill={paint('ice')} stroke="#87a6da" strokeWidth="3"/>
        <At x={iso ? -18 : 0} y={iso ? -108 : -121}>
          <Housing iso={iso} width={164} height={45} depth={43} tone={tone}>
            <path d="M-66 8H66" stroke={navy} strokeWidth="12" strokeDasharray="9 8"/>
            {bad && <path d="M19 -24L1 -5L21 2L5 23" stroke="#cb2751" strokeWidth="7" fill="none"/>}
          </Housing>
        </At>
      </g>
      <At x={iso ? -14 : 0} y={iso ? -149 : -191}>
        <Housing iso={iso} width={iso ? 218 : 269} height={60} depth={32} tone="purple">
          <rect x="-98" y="-20" width="196" height="40" rx="12" fill={navy}/>
          <Label x={0} y={0} size={23} fill="white">JSON Schema</Label>
        </Housing>
      </At>
      {bad && <Pop x={67} y={-48} wait={.75}><Impact/></Pop>}
    </g>
  </At>;
}

function SchemaCard({ iso, bad, stamping }: Inspection & { stamping: boolean }) {
  const tone = !stamping ? 'blue' : bad ? 'pink' : 'mint';
  return <At x={730} y={156}>
    {iso && <IsoBox x={0} y={60} width={208} depth={208} height={45} tone={tone}/>}
    <g className={bad ? 'pr-shake' : undefined} style={delay(2)}>
      <rect x="-187" y="-111" width="374" height="225" rx="26" className="pr-glass"/>
      <Tag x={0} y={-78} tone={tone}>{stamping ? '实际回复' : '格式约定'}</Tag>
      {!stamping ? <>
        <Label x={-82} y={-28} size={18}>唯一字段</Label><Label x={82} y={-28} size={18}>整数</Label>
        {['code','4821'].map((value,index) => <Pop key={value} x={index ? 82 : -82} y={33} wait={.35+index*.55}>
          <rect x="-66" y="-34" width="132" height="68" rx="15" fill={paint(index ? 'gold' : 'blue')} stroke="white" strokeWidth="2"/>
          <Label x={0} y={0} size={28} fill={navy}>{value}</Label>
        </Pop>)}
      </> : <Pop x={0} y={19} wait={1.82}>
        <g>
          <rect x="-164" y="-65" width="328" height="130" rx="14" fill="white" stroke={palette[tone][2]} strokeWidth="3"/>
          {bad && <>
            <Label x={-99} y={-39} fill={palette.pink[3]} size={18}>结果是：</Label>
            <Label x={94} y={41} fill={palette.pink[3]} size={18}>请查收！</Label>
            <path d="M11 19H112" stroke={palette.pink[2]} strokeWidth="5" strokeLinecap="round"/>
          </>}
          <Label x={0} y={0} fill={navy} size={27}>{bad ? '{"code": "4821"}' : '{"code": 4821}'}</Label>
        </g>
        <Stamp x={156} y={-55} bad={bad} wait={2.27}/>
      </Pop>}
    </g>
  </At>;
}

function Cog({ tone, reverse, jam }: { tone: Hue; reverse: boolean; jam: boolean }) {
  return <g style={jam ? undefined : {...motion('pr-mesh',3.6,0,'linear'),animationDirection:reverse ? 'reverse' : 'normal',animationIterationCount:'infinite'}}>
    {Array.from({length: 10}, (_,index) => <rect key={index} transform={`rotate(${36*index})`} x="-8" y="-58" width="16" height="23" rx="4" fill={palette[tone][2]}/>)}
    <circle r="46" fill={palette[tone][2]}/><circle r="38" fill={paint(tone)} stroke="white" strokeWidth="3"/>
    <circle r="15" fill={navy} stroke={palette[tone][2]} strokeWidth="6"/>
    {[0,90,180,270].map(angle => <circle key={angle} transform={`rotate(${angle})`} cy="-28" r="4" fill={palette[tone][3]}/>)}
  </g>;
}

function Plugin({ iso, bad }: Inspection) {
  return <At x={807} y={iso ? 241 : 263} scale={iso ? .82 : 1}>
    <style>{`@keyframes pr-mesh { to {transform:rotate(360deg)} }`}</style>
    <Base iso={iso} tone={bad ? 'pink' : 'purple'} size={149}/>
    <g className={bad ? 'pr-shake' : undefined}>
      <At x={iso ? -22 : 0} y={iso ? -71 : -100}>
        <Housing iso={iso} width={242} height={148} depth={52} tone="purple">
          <rect x="-114" y="-66" width="228" height="132" rx="19" fill={navy}/>
          {[-1,1].map(side => <At key={side} x={side*52} y={0}>
            <g transform={side > 0 ? 'rotate(18)' : undefined}>
              <Cog tone={side < 0 ? 'gold' : bad ? 'pink' : 'mint'} reverse={side > 0} jam={bad}/>
            </g>
          </At>)}
        </Housing>
      </At>
      {bad && <Pop x={iso ? -24 : 0} y={iso ? -67 : -94} wait={1.1}><Impact/><Stamp x={0} y={0} bad wait={1.19}/></Pop>}
    </g>
  </At>;
}

const toolResult = '58210476';

function PluginLoop({ iso, bad, returning }: Inspection & { returning: boolean }) {
  const tone = bad ? 'pink' : 'mint';
  const outbound = iso ? 'M190 186L344 97L498 186L652 97L806 186' : 'M190 169Q225 97 317 97H683Q775 97 806 169';
  const inbound = iso ? 'M806 186L652 275L498 186L344 275L190 186' : 'M806 169Q775 259 683 259H317Q225 259 190 169';
  return <>
    <g opacity={returning ? .46 : 1}><Rail path={outbound} bad={bad}/></g>
    <g opacity={returning && !bad ? 1 : .32}><Rail path={inbound} bad={bad}/></g>
    <At x={190} y={iso ? 220 : 257}>
      <Base iso={iso} tone="blue"/>
        <At x={iso ? -18 : 0} y={iso ? -55 : -77}>
        <Housing iso={iso} width={178} height={141} depth={47} tone="blue">
          <rect x="-76" y="-55" width="152" height="88" rx="22" fill={navy}/>
          {[-26,26].map(side => <rect className="pr-blink" key={side} x={side-6} y="-32" width="12" height="24" rx="6" fill="#8effed"/>)}
          <path d={bad ? 'M-11 16Q0 2 11 16' : 'M-11 9Q0 23 11 9'} stroke="white" strokeWidth="4" fill="none" strokeLinecap="round"/>
          <path d="M-55 50H55" stroke="#367aca" strokeWidth="6" strokeDasharray="8 5"/>
        </Housing>
      </At>
    </At>
    <Plugin iso={iso} bad={bad}/>
    <Pop x={500} y={43}>
      <rect x="-144" y="-25" width="288" height="50" rx="16" className="pr-glass"/>
      <Label x={0} y={0} size={24}>lookup_code(a,b)</Label>
    </Pop>
    {!returning && <>
      {bad ? <Pop x={365} y={125} wait={.3}>
        <path d="M-76 7L-93 27L-47 16" fill={palette.pink[1]}/>
        <rect x="-68" y="-20" width="136" height="40" rx="20" fill={paint('pink')}/>
        <Label x={0} y={0} fill={navy}>我来查询</Label>
      </Pop> : <>
        {['a=217','b=806'].map((arg,index) => <Tag key={arg} x={438+124*index} y={113} width={107} tone={index ? 'gold' : 'blue'} wait={.18+index*.27}>{arg}</Tag>)}
        <Ride path={outbound} wait={.24} duration={1.56}><Frame iso={iso}/></Ride>
      </>}
    </>}
    <Pop x={500} y={returning ? 119 : 195} wait={returning ? 0 : 1.18}>
      <g className={bad ? 'pr-shake' : undefined}>
        <path d="M-110 -27H98L128 0L98 27H-110Q-124 27 -124 13V-13Q-124 -27 -110 -27Z" fill={paint(tone)} stroke="white" strokeWidth="3"/>
        <circle cx="97" r="7" fill={navy}/>
        <Label x={-16} y={0} size={19} fill={navy}>tool_call_id</Label>
        <Label x={66} y={0} size={20} fill={palette[tone][3]}>{bad ? '—' : 'C7'}</Label>
      </g>
    </Pop>
    {returning && (bad ? <>
      <Stamp x={500} y={218} bad wait={.52}/>
      <Tag x={500} y={274} tone="pink" wait={1.02}>跳过回传</Tag>
    </> : <>
      <Ride path={inbound} wait={.41} duration={1.93}><WordChip iso={iso} word="C7" tone="mint"/></Ride>
      {[810,186].map((left,index) => <Pop key={left} x={left} y={iso ? 34 : 55} wait={index ? 2.26 : .14}>
        <rect x="-98" y="-25" width="196" height="50" rx="17" fill={paint(index ? 'mint' : 'gold')} stroke="white" strokeWidth="2"/>
        <Label x={0} y={0} size={26} fill={navy}>{toolResult}</Label>
      </Pop>)}
      <Stamp x={500} y={214} bad={false} wait={2.6}/>
    </>)}
    <Tag x={190} y={329}>{returning && !bad ? '模型复述' : '模型'}</Tag>
    <Tag x={500} y={329} tone={tone} wait={1.2}>{returning ? bad ? '编号缺失' : '第二轮' : bad ? '未调用' : '第一轮'}</Tag>
    <Tag x={807} y={329} tone="purple">{returning && !bad ? '插件回传' : '查询插件'}</Tag>
  </>;
}

export function ToolsScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady' && step > 0;
  const stamping = step === 1;
  return <>
    <Floor iso={iso}/>
    {step < 2 ? <>
      {iso ? <>
        <IsoConveyor x={244} y={192} length={153}/>
        <IsoConveyor x={397} y={280} length={177} rising/>
      </> : <Belt x={264} y={232} length={415}/>}
      <SchemaPress iso={iso} bad={bad} stamping={stamping}/>
      {stamping && <Ride path={iso ? 'M244 192L397 280L574 178' : 'M244 232H607'} wait={.88} duration={1.17}>
        <Frame iso={iso} broken={bad}/>
      </Ride>}
      <SchemaCard iso={iso} bad={bad} stamping={stamping}/>
      <Tag x={244} y={332} tone="purple">结构压模</Tag>
      <Tag x={730} y={332} tone={bad ? 'pink' : stamping ? 'mint' : 'blue'} wait={stamping ? 2.27 : 0}>{stamping ? bad ? '类型错误' : '结构相符' : '仅限对象'}</Tag>
    </> : <PluginLoop iso={iso} bad={bad} returning={step === 3}/>}
  </>;
}
