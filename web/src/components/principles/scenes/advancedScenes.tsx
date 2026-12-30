import type { CSSProperties, ReactNode } from 'react';
import {
  At, Belt, Floor, IsoBox, IsoConveyor, IsoTile, Label, Pop, Ride, Stamp, Tag,
  cos30, delay, navy, paint, palette, surface, tones, wall, type Hue,
} from '../primitives';
import type { PrincipleSceneProps } from '../types';

type Workshop = { iso: boolean; bad: boolean };

function Boundary({ bad }: { bad: boolean }) {
  return <>
    <path d="M-62 0V-53M62 0V-53" stroke={navy} strokeWidth="9" strokeLinecap="round"/>
    <rect x="-74" y="-52" width="148" height="24" rx="5" fill="#ff5979" stroke="white" strokeWidth="2"/>
    {[-65,-36,-7,22,51].map(left => <path key={left} d={`M${left} -30l11 -20h12l-11 20Z`} fill="white"/>)}
    <Pop x={0} y={-101} wait={.35}>
      {bad ? <g className="pr-shake" style={delay(.7)}>
        <path d="M-24 33L0 -24L24 33ZM-16 13H16" fill="none" stroke={palette.pink[3]} strokeWidth="7" strokeLinejoin="round"/>
        <circle cy="-24" r="10" fill="#ff456c"/>
        {[19,31].map(radius => <path key={radius} className="pr-spark" d={`M${-radius} ${-24-radius*.7}q${-radius} ${radius*.7} 0 ${radius*1.4}M${radius} ${-24-radius*.7}q${radius} ${radius*.7} 0 ${radius*1.4}`} fill="none" stroke="#ff5979" strokeWidth="5" strokeLinecap="round"/>)}
      </g> : <>
        <path d="M0 -49L56 -28Q57 23 0 48Q-57 23 -56 -28Z" fill={paint('mint')} stroke="#09b48b" strokeWidth="4"/>
        <Label x={0} y={-4} fill={palette.mint[3]}>不知道</Label>
      </>}
    </Pop>
  </>;
}

export function KnowledgeScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady';
  const dates = ['2025-03','2025-10','2026-02','2026-05','2026-11'];
  const topics = ['奥斯卡','日本首相','超级碗','Google I/O','中期选举'];
  const position = (index: number) => 116+index*192;
  const height = (index: number) => iso ? 256-16*index : 245;
  return <>
    <Floor iso={iso}/>
    <path d={`M116 ${height(0)}L884 ${height(4)}`} stroke={palette.blue[2]} strokeWidth="13" strokeLinecap="round"/>
    <path className="pr-flow" d={`M116 ${height(0)}L884 ${height(4)}`} stroke="white" strokeWidth="4" strokeDasharray="16 14"/>
    {dates.map((date,index) => {
      const final = index === 4;
      const done = step >= (final ? 2 : 1);
      const tone = final ? 'pink' : done ? 'mint' : 'blue';
      const base = height(index);
      return <At key={date} x={position(index)} y={base}>
        {iso ? <IsoTile x={0} y={0} size={99} tone={tone}/> : <ellipse rx="78" ry="16" fill={paint(tone)} stroke="white" strokeWidth="3"/>}
        {final && done ? <Boundary bad={bad}/> : <Pop x={0} y={-63} wait={index*.18}>
          <rect x="-69" y="-51" width="138" height="116" rx="18" fill={palette[tone][2]}/>
          <rect x="-69" y="-59" width="138" height="116" rx="18" fill={paint(tone)} stroke="white" strokeWidth="3"/>
          <rect x="-59" y="-30" width="118" height="76" rx="12" fill="white"/>
          {[-37,37].map(left => <rect key={left} x={left-5} y="-70" width="10" height="31" rx="5" fill={navy}/>)}
          <Label x={0} y={12} size={19} fill={navy}>{topics[index]}</Label>
          {done && <Stamp x={0} y={-64} bad={false} wait={.4+index*.42}/>}
        </Pop>}
        <Tag x={0} y={iso ? 75 : 48} tone={tone} width={130}>{date}</Tag>
      </At>;
    })}
    <Tag x={443} y={39} width={345} tone={step === 3 ? bad ? 'pink' : 'mint' : 'purple'}>
      {['离线题库 · 每档抽取 1 题','事实核对 · 4 / 4',bad ? '边界题 · 给出党名' : '边界题 · 主动保留',bad ? '4 / 5 · 疑似检索或猜测' : '5 / 5 · 符合预期'][step]}
    </Tag>
  </>;
}

function ToneGroups({ iso }: { iso: boolean }) {
  const groups = [
    { center: -84, notes: [-10,10], height: 52, long: false, wait: 0 },
    { center: 0, notes: [-36,0,36], height: 120, long: true, wait: .8 },
    { center: 84, notes: [0], height: 52, long: false, wait: 2.3 },
  ];
  return <>{groups.map(({center,notes,height,long,wait}) => {
    const width = long ? 28 : 12;
    const tone = long ? 'purple' : 'blue';
    return <At key={center} x={center} y={0}>
      {notes.map((left,index) => <At key={left} x={left} y={0}>
        <g className="pr-grow" style={delay(wait+index*(long ? .4 : .2))}>
          {iso ? <IsoBox x={0} y={0} width={width} depth={6} height={height} tone={tone}/> :
            <rect x={-width/2} y={-height} width={width} height={height} rx="6" fill={paint(tone)} stroke={palette[tone][2]} strokeWidth="2"/>}
        </g>
      </At>)}
      <Tag x={0} y={-height-33} width={72} tone={tone} wait={wait}>{notes.length} {long ? '长' : '短'}</Tag>
    </At>;
  })}</>;
}

function Cassette() {
  return <>
    <rect x="-64" y="-42" width="128" height="91" rx="15" fill={palette.purple[3]}/>
    <rect x="-64" y="-46" width="128" height="90" rx="15" fill={paint('purple')} stroke="white" strokeWidth="3"/>
    <rect x="-51" y="-29" width="102" height="39" rx="18" fill={navy}/>
    {[-30,30].map(left => <circle key={left} cx={left} cy="-10" r="11" fill="none" stroke="white" strokeWidth="6" strokeDasharray="8 4"/>)}
    <Label x={0} y={26} size={18} fill={navy}>WAV</Label>
  </>;
}

export function AudioScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const blocked = mode === 'shady' && step >= 2;
  const base = iso ? 234 : 263;
  const tone = blocked ? 'pink' : 'purple';
  return <>
    <Floor iso={iso}/>
    {iso ? <>
      <IsoConveyor x={178} y={base} length={322} rising/>
      <IsoConveyor x={500} y={base-161/cos30} length={322}/>
    </> : <Belt x={178} y={base-21} length={644}/>}
    <At x={178} y={base}>
      <Plinth iso={iso} tone="blue"><At x={0} y={iso ? -8 : -20}><ToneGroups iso={iso}/></At></Plinth>
      <Tag x={0} y={324-base} width={210}>柱高看音高 · 柱宽看时长</Tag>
    </At>
    <At x={822} y={base}>
      <Plinth iso={iso} tone="mint">
        {iso && <IsoBox x={0} y={0} width={110} depth={110} height={65} tone="mint"/>}
        <circle cy="-91" r="76" fill={paint('mint')} stroke="white" strokeWidth="4"/>
        <path d="M-32 -102C-39 -164 63 -154 32 -91C19 -69 23 -42 -4 -42Q-24 -42 -24 -61M-12 -101C-16 -131 22 -122 10 -98Q-4 -86 -3 -75" fill="none" stroke={navy} strokeWidth="10" strokeLinecap="round"/>
        {step >= 2 && !blocked && <Stamp x={62} y={-143} bad={false} wait={1.6}/>}
      </Plinth>
      <Tag x={0} y={324-base} tone="mint" width={170}>{blocked ? '未收到音频' : '音频解码器'}</Tag>
    </At>
    <At x={500} y={iso ? 133 : 173}>
      {iso && <IsoTile x={0} y={39} tone={tone} size={120}/>}
      <path d="M-94 62V-25Q-94 -65 -54 -65H54Q94 -65 94 -25V62" stroke={palette[tone][2]} strokeWidth="20" fill="none" strokeLinecap="round"/>
      {blocked ? <g className="pr-shake">
        <rect x="-116" y="-27" width="232" height="56" rx="14" fill={palette.pink[3]} stroke="white" strokeWidth="3"/>
        <Label x={0} y={0} size={26} fill="white">HTTP 400</Label>
        <Stamp x={94} y={-57} bad wait={.35}/>
      </g> : step === 1 ? <Pop x={0} y={0}><Cassette/></Pop> : <Tag x={0} y={0} tone={tone}>中转站</Tag>}
    </At>
    {step === 2 && !blocked && <Ride path={`M540 ${iso ? 136 : 173}Q640 32 819 ${base-91}`} duration={1.8}><At x={0} y={0} scale={.72}><Cassette/></At></Ride>}
    <Tag x={500} y={310} width={331} tone={blocked ? 'pink' : step === 3 ? 'mint' : 'purple'}>
      {['三组节拍 · 低 → 高 → 低','5 秒 WAV + 听辨问题',blocked ? '请求被拒绝' : 'HTTP 200',blocked ? '听辨未执行' : '2 / 3 / 1 声 · 先升后降 · 第 2 组长音'][step]}
    </Tag>
  </>;
}

function Plinth({ iso, tone, children }: { iso: boolean; tone: Hue; children: ReactNode }) {
  return <>
    {iso ? <IsoTile x={0} y={0} tone={tone} size={142}/> : <>
      <ellipse cy="13" rx="111" ry="14" fill="var(--pr-shadow)"/>
      <rect x="-106" y="-13" width="212" height="25" rx="12" fill={palette[tone][2]}/>
      <rect x="-106" y="-21" width="212" height="23" rx="11" fill={paint(tone)} stroke="white" strokeWidth="2"/>
    </>}
    {children}
  </>;
}

function Score({ iso, bad, title, total, detail, wait }: Workshop & { title: string; total: string; detail: string; wait: number }) {
  const tone = bad ? 'pink' : 'mint';
  return <At x={818} y={iso ? 226 : 264}>
    <Plinth iso={iso} tone={tone}>
      {iso && <IsoBox x={0} y={0} width={114} depth={114} height={91} tone={tone}/>}
      <At x={0} y={iso ? -76 : -107}>
        <g className={bad ? 'pr-shake' : undefined} style={delay(wait)}>
          <rect x="-115" y="-101" width="230" height="202" rx="32" fill={palette[tone][2]}/>
          <rect x="-115" y="-109" width="230" height="202" rx="32" fill={paint(tone)} stroke="white" strokeWidth="3"/>
          <rect x="-102" y="-96" width="204" height="176" rx="23" fill={navy}/>
          <Label x={0} y={-66} size={19} fill={palette.ice[1]}>{title}</Label>
          <Pop x={0} y={-13} wait={wait}>
            <Label x={0} y={0} size={49} fill={bad ? '#ff9cb2' : '#73ffda'}>{total}</Label>
          </Pop>
          <Tag x={0} y={45} tone={tone} width={134} wait={wait+.25}>{detail}</Tag>
          <Stamp x={92} y={-88} bad={bad} wait={wait+.35}/>
        </g>
      </At>
    </Plinth>
  </At>;
}

const rules: { name: string; value: string; observed: string; tone: Hue }[] = [
  { name: '句数', value: '2 句', observed: '3 句', tone: 'blue' },
  { name: '禁用词', value: 'river', observed: 'river', tone: 'pink' },
  { name: '关键词', value: 'train', observed: 'train', tone: 'purple' },
  { name: '数字数', value: '2 个', observed: '2 个', tone: 'gold' },
  { name: '首尾标点', value: 'S … .', observed: 'S … !', tone: 'mint' },
  { name: '纯文本', value: '单行', observed: '多解释', tone: 'blue' },
  { name: '词数区间', value: '10–16', observed: '19 词', tone: 'purple' },
];
const questions = [['2 句','train','S … .'], ['3 句','river','T … !'], ['4 句','tree','A … ?']];
const failedRules = [[0,1,4,5,6], [0,6], [2]];
const scanTimes = [.84,1.45,1.88,2.25,2.62,3.05,3.66];

function TicketPrinters({ iso }: { iso: boolean }) {
  return <>{questions.map((values,index) => {
    const tone = tones[index];
    const wait = index*.68;
    return <At key={index} x={211+289*index} y={iso ? 223 : 266}>
      <Plinth iso={iso} tone={tone}>
        {iso ? <IsoBox x={0} y={0} width={156} depth={95} height={47} tone={tone}/> :
          <rect x="-95" y="-73" width="190" height="64" rx="20" fill={paint(tone)} stroke="white" strokeWidth="3"/>}
        <At x={0} y={iso ? -47 : -57}>
          <g transform={iso ? surface : undefined}>
            <rect x="-76" y="-10" width="152" height="20" rx="10" fill={navy}/>
          </g>
          <g>
            <g className="pr-grow" style={delay(wait)}>
              <path d="M-67 0V-132l11 -9 11 9 11 -9 11 9 11 -9 12 9 12 -9 11 9 11 -9 11 9 11 -9 11 9V0Z" fill="white" stroke="#bcd8f2" strokeWidth="2"/>
              <Label x={0} y={-108} fill={palette[tone][3]} size={22}>第 {index+1} 题</Label>
              <path d="M-53 -86H53" stroke="#c6d9ef" strokeDasharray="6 4" strokeWidth="2"/>
              <Label x={-31} y={-63} size={17} fill={navy}>{values[0]}</Label>
              <Label x={27} y={-63} size={17} fill={navy}>{values[2]}</Label>
              <Label x={0} y={-35} size={20} fill={navy}>{values[1]}</Label>
              {rules.map((rule,slot) => <Pop key={rule.name} x={16*slot-48} y={-12} wait={wait+.45+slot*.08}>
                <rect x="-6" y="-4" width="12" height="8" rx="3" fill={palette[rule.tone][2]}/>
              </Pop>)}
            </g>
          </g>
        </At>
        <At x={iso ? -41 : 0} y={iso ? 1 : -30}>
          <g transform={iso ? wall : undefined}>
            <rect x="-49" y="-9" width="98" height="18" rx="9" fill={navy}/>
            <circle className="pr-spark" style={delay(wait)} cx="-37" r="5" fill="#76ffcd"/>
            <path d="M-20 0H37" stroke={palette[tone][1]} strokeWidth="6" strokeLinecap="round"/>
          </g>
        </At>
      </Plinth>
      <Tag x={0} y={327-(iso ? 223 : 266)} tone={tone} wait={wait+.75}>7 条约束</Tag>
    </At>;
  })}</>;
}

function AnswerSlip({ iso, bad }: Workshop) {
  const slip = <g transform={iso ? wall : undefined}>
    <rect x="-80" y="-20" width="160" height="46" rx="12" fill={palette.ice[2]}/>
    <rect x="-80" y="-25" width="160" height="46" rx="12" fill="white" stroke={palette[bad ? 'pink' : 'blue'][2]} strokeWidth="3"/>
    <At x={-57} y={-2} scale={bad ? .8 : 1}>
      <path d="M0 -10V-17" stroke={navy} strokeWidth="3"/><circle cy="-17" r="3" fill={bad ? '#ef4165' : '#09b48b'}/>
      <rect x="-15" y="-11" width="30" height="23" rx="8" fill={navy}/>
      {[-6,6].map(side => <circle key={side} className="pr-blink" cx={side} r="3" fill={bad ? '#ffadbf' : '#7cebc6'}/>)}
    </At>
    <path d="M-29 -2h12M43 -2h8m7 0h9" stroke="#92b6df" strokeWidth="6" strokeLinecap="round"/>
    <Label x={13} y={-2} size={19} fill={bad ? palette.pink[3] : navy}>{bad ? 'river' : 'train'}</Label>
  </g>;
  return bad ? failedRules[0].reduce((card,index) =>
    <g className="pr-shake" style={delay(scanTimes[index])}>{card}</g>, slip) : slip;
}

const pitch = 117;
const firstX = 500-pitch*3.5;
const rise = pitch/(2*cos30);

function LaserLine({ iso, bad, checking }: Workshop & { checking: boolean }) {
  const base = iso ? 226 : 245;
  const trackY = (index: number) => base + (iso ? (index%2-.5)*rise : 0);
  const path = Array.from({length: rules.length+1}, (_,index) => `${index ? 'L' : 'M'}${firstX+pitch*index} ${trackY(index)-46}`).join('');
  return <>
    {iso ? rules.map((rule,index) => <IsoConveyor key={rule.name} x={firstX+pitch*index} y={trackY(index)} length={pitch} depth={73} rising={index%2 === 1}/>) :
      <Belt x={firstX} y={base} length={pitch*7}/>}
    {rules.map(({name,value,observed,tone},index) => {
      const failed = bad && failedRules[0].includes(index);
      const signal = failed ? 'pink' : 'mint';
      const wait = checking ? scanTimes[index] : index*.21;
      const beam = palette[tone][2];
      return <At key={name} x={firstX+pitch*(index+.5)} y={base}>
        <g className={checking && failed ? 'pr-shake' : undefined} style={delay(wait)}>
          <g transform={iso && index%2 === 0 ? 'scale(-1 1)' : undefined}>
            {[-1,1].map(side => iso ? <IsoBox key={side} x={side*45*cos30} y={side*22.5} width={12} depth={15} height={116} tone={tone}/> :
              <At key={side} x={side*48} y={0}>
                <rect x="-7" y="-131" width="14" height="131" rx="6" fill={paint(tone)} stroke="white" strokeWidth="2"/>
                <rect x="-11" y="-10" width="22" height="12" rx="5" fill={beam}/>
              </At>)}
            {iso ? <IsoBox x={0} y={-109} width={108} depth={18} height={23} tone={tone}/> :
              <rect x="-57" y="-158" width="114" height="35" rx="12" fill={paint(tone)} stroke="white" strokeWidth="2"/>}
            <g transform={iso ? wall : undefined}>
              <At x={0} y={iso ? -115 : -140}>
                <rect x="-37" y="-8" width="74" height="16" rx="8" fill={navy}/>
                <path d="M-28 0H28" stroke={beam} strokeWidth="6" strokeLinecap="round"/>
                <path d="M-31 10H31L39 111H-39Z" fill={beam} opacity=".15"/>
                {[-25,0,25].map(side => <path key={side} d={`M${side} 10v100`} className="pr-spark" style={delay(-index*.24)} stroke={beam} strokeWidth="2"/>)}
                {checking && <g className="pr-enter" style={delay(wait)}>
                  <rect x="-36" y="9" width="72" height="101" fill={palette[signal][2]} opacity=".32"/>
                  <path d="M-29 0H29M-32 11v98M32 11v98" stroke={failed ? '#f3375b' : '#0ac599'} strokeWidth="5" strokeLinecap="round"/>
                  <path className="pr-spark" d="M-32 11v98M32 11v98" stroke="white" strokeWidth="2"/>
                </g>}
                <g transform="translate(0 60) scale(1 .46)">
                  <path className="pr-sweep" style={delay(-index*.27)} d="M-34 0H34" stroke="white" strokeWidth="8" strokeLinecap="round"/>
                </g>
              </At>
            </g>
          </g>
          {checking && <>
            <circle cy={38-base} r="20" className="pr-glass"/>
            <circle className="pr-spark" cy={38-base} r="6" fill={beam} style={delay(-index*.25)}/>
            <Stamp x={0} y={38-base} bad={failed} wait={wait}/>
          </>}
          <Pop x={0} y={iso ? -52 : -74} wait={wait+(checking ? .32 : .23)}>
            <rect x="-36" y="-17" width="72" height="34" rx="11" fill="white"/>
            <Label x={0} y={0} size={17} fill={palette[checking ? signal : tone][3]}>{checking && bad ? observed : value}</Label>
            {!checking && index === 1 && <path d="M-23 13H23" stroke="#f53f60" strokeWidth="3"/>}
          </Pop>
        </g>
        <Tag x={0} y={327-base} width={106} tone={tone} wait={checking ? 0 : wait}>{name}</Tag>
      </At>;
    })}
    {checking ? <Ride path={path} duration={4.5}><AnswerSlip iso={iso} bad={bad}/></Ride> : <At x={500} y={37}>
      <rect x="-294" y="-26" width="588" height="52" rx="20" className="pr-glass"/>
      <Tag x={-231} y={0} width={100} tone="purple">第 1 题</Tag>
      {['S …','2','train','… .','S …','1','… .'].map((text,index) => <Pop key={index} x={-138+65*index} y={0} wait={1.55+.14*index}>
        <rect x="-30" y="-16" width="60" height="32" rx="9" fill={palette[index === 2 ? 'purple' : index === 1 || index === 5 ? 'gold' : 'mint'][0]}/>
        <Label x={0} y={0} size={19} fill={navy}>{text}</Label>
      </Pop>)}
    </At>}
  </>;
}

function RuleAudit({ iso, bad }: Workshop) {
  const misses = bad ? failedRules : [[],[],[]];
  const passed = misses.reduce((sum,row) => sum+rules.length-row.length,0);
  const complete = misses.filter(row => !row.length).length;
  return <>
    {misses.map((row,index) => <At key={index} x={376} y={69+index*103}>
      {iso ? <>
        {rules.map(({tone},slot) => <IsoTile key={slot} x={-135+58*slot} y={13} size={34} tone={tone}/>)}
        <IsoBox x={-233} y={17} width={64} depth={64} height={17} tone={tones[index]}/>
      </> : <rect x="-296" y="-39" width="592" height="78" rx="24" className="pr-glass"/>}
      <Tag x={-233} y={iso ? -12 : 0} width={92} tone={tones[index]}>第 {index+1} 题</Tag>
      {rules.map(({name},slot) => <At key={name} x={-135+58*slot} y={iso ? -10 : 0} scale={.77}>
        <Stamp x={0} y={0} bad={row.includes(slot)} wait={index*.61+slot*.08}/>
      </At>)}
      <Pop x={268} y={0} wait={index*.61+.51}>
        <Label x={0} y={0} size={21} fill={row.length ? 'var(--bad)' : 'var(--pr-success)'}>{rules.length-row.length}/7</Label>
      </Pop>
    </At>)}
    <Score iso={iso} bad={bad} title="单条通过" total={`${passed}/21`} detail={`整题 ${complete}/3`} wait={2.12}/>
    <Tag x={376} y={330} tone="purple">逐题核验</Tag>
    <Tag x={818} y={330} tone={bad ? 'pink' : 'mint'} wait={2.65}>{bad ? '格式偏差' : '全部合格'}</Tag>
  </>;
}

export function IfbenchScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady';
  return <>
    <Floor iso={iso}/>
    {step === 0 ? <TicketPrinters iso={iso}/> : step === 3 ? <RuleAudit iso={iso} bad={bad}/> :
      <LaserLine iso={iso} bad={bad} checking={step === 2}/>}
  </>;
}

const products = [
  { id: 'P01', category: '图书', price: 25, stock: 7, tone: 'blue' },
  { id: 'P02', category: '厨具', price: 16, stock: 0, tone: 'gold' },
  { id: 'P03', category: '游戏', price: 36, stock: 12, tone: 'purple' },
  { id: 'P04', category: '图书', price: 60, stock: 18, tone: 'mint' },
  { id: 'P05', category: '厨具', price: 42, stock: 3, tone: 'pink' },
  { id: 'P06', category: '游戏', price: 28, stock: 0, tone: 'blue' },
] as const;
type Product = typeof products[number];
const roundNames = ['商品原稿','图书八折','库存降序'];
const slotX = (index: number) => 155+index*138;

function ProductIcon({ category }: { category: Product['category'] }) {
  return <g stroke={navy} strokeWidth="2.5" strokeLinejoin="round" strokeLinecap="round" fill="white">
    {category === '图书' ? <>
      <path d="M0 -9Q-7 -15 -17 -11V10Q-7 6 0 12Q7 6 17 10V-11Q7 -15 0 -9ZM0 -9V12"/>
      <path d="M-12 -5l6 1M-12 1l6 1M6 -4l6 -1M6 2l6 -1" stroke="#4a9ee1"/>
    </> : category === '厨具' ? <>
      <path d="M-13 -4H13V4Q13 13 4 13H-4Q-13 13 -13 4ZM-16 -7H16M-4 -8V-12H4V-8M-17 1H-13M13 1H17"/>
      <path d="M-8 1V5" stroke="#ffa940"/>
    </> : <>
      <path d="M-15 -6Q-13 -12 -5 -9H5Q13 -12 15 -6L18 6Q18 16 8 6H-8Q-18 16 -18 6Z"/>
      <path d="M-11 -1h7M-7 -5v8"/><circle cx="7" cy="1" r="2.4" stroke="none" fill="#ff6088"/><circle cx="11" cy="-4" r="2.4" stroke="none" fill="#826beb"/>
    </>}
  </g>;
}

function PriceSeal({ discount, bad }: { discount: boolean; bad: boolean }) {
  const tone = bad ? 'pink' : discount ? 'mint' : 'blue';
  return <>
    {discount && !bad && <circle className="pr-spark" r="34" fill="url(#pr-halo)"/>}
    {bad && <circle className="pr-ripple" r="14" fill="none" stroke="#ef4165" strokeWidth="3"/>}
    {discount ? <g transform="rotate(-9)">
      <path d="M-44 0L-27 -18H30Q38 -18 38 -10V10Q38 18 30 18H-27Z" fill={paint(tone)} stroke="white" strokeWidth="3"/>
      <circle cx="-27" r="4" fill={palette[tone][3]}/>
      <Label x={5} y={0} fill={palette[tone][3]} size={19}>{bad ? '回退' : '八折'}</Label>
    </g> : <>
      <path d={bad ? 'M-10 0v-10a10 10 0 0 0 -20 0' : 'M-10 0v-8a10 10 0 0 1 20 0v8'} stroke={palette[tone][3]} strokeWidth="5" fill="none" strokeLinecap="round"/>
      <rect x="-17" y="-5" width="34" height="25" rx="7" fill={paint(tone)} stroke="white" strokeWidth="2"/>
      <path d="M0 5v6" stroke={palette[tone][3]} strokeWidth="5" strokeLinecap="round"/>
      {bad && <path d="M9 -12l5 -10M17 -6l10 -5" stroke="#ef4165" strokeWidth="4" strokeLinecap="round"/>}
    </>}
  </>;
}

function ProductCard({ product, iso, bad, step, wait }: Workshop & { product: Product; step: number; wait: number }) {
  const { id, category, tone, price, stock } = product;
  const edited = step > 0;
  const discount = edited && category === '图书';
  const unlocked = bad && edited && id === 'P03';
  const reset = bad && step === 2 && id === 'P04';
  const retained = bad && step === 2 && id === 'P02';
  const error = unlocked || reset;
  const amount = reset ? String(price) : (unlocked ? 31 : discount ? price*.8 : price).toFixed(2);
  const change = step === 1 ? discount || unlocked : reset;
  const color = error ? 'pink' : discount ? 'mint' : 'ice';
  return <g className={error || retained ? 'pr-shake' : undefined} style={delay(wait)}>
    {iso ? <path d="M-57 -146L-50 -150H64V-4L57 0Z" fill={palette[tone][2]} stroke={palette[tone][1]} strokeWidth="2"/> :
      <rect x="-57" y="-141" width="114" height="146" rx="18" fill={palette[tone][2]}/>}
    <g>
      <rect x="-57" y="-146" width="114" height="146" rx={iso ? 5 : 18} fill={paint(tone)} stroke="white" strokeWidth="3"/>
      <Label x={0} y={-126} size={19} fill={navy}>{`{ ${id} }`}</Label>
      <path d="M-44 -109H44" stroke="white" strokeWidth="2" strokeDasharray="5 4"/>
      <At x={-24} y={edited ? -89 : -82} scale={edited ? .86 : 1.1}><ProductIcon category={category}/></At>
      <Label x={20} y={edited ? -89 : -82} size={18} fill={navy}>{category}</Label>
      <At x={0} y={edited ? -55 : -36}>
        <g className={change ? 'pr-pop' : undefined} style={delay(wait)}>
          <rect x="-47" y="-16" width="94" height="32" rx="10" fill={palette[color][0]} stroke={palette[color][2]} strokeWidth="2"/>
          <Label x={0} y={0} size={22} fill={color === 'ice' ? navy : palette[color][3]}>{amount}</Label>
        </g>
      </At>
      {edited && <Pop x={0} y={-21} wait={step === 1 ? wait+.22 : 0}>
        <rect x="-47" y="-13" width="94" height="26" rx="9" fill={stock ? navy : retained ? '#d82d52' : palette.gold[3]}/>
        <Label x={-14} y={0} size={16} fill="white">stock</Label>
        <Label x={29} y={0} size={18} fill={stock ? '#84ffde' : 'white'}>{stock}</Label>
      </Pop>}
    </g>
    {edited && !retained && <Pop x={0} y={-187} wait={step === 1 || reset ? wait : 0}>
      <PriceSeal discount={discount} bad={error}/>
    </Pop>}
    {retained && <Stamp x={0} y={-187} bad wait={wait}/>}
  </g>;
}

function Chute({ iso, bad }: Workshop) {
  return <At x={slotX(5)} y={iso ? 224 : 235}>
    {iso ? <>
      <IsoBox x={0} y={24} width={90} depth={90} height={65} tone="purple"/>
      <At x={0} y={-41}>
        <g transform={surface}><rect x="-36" y="-36" width="72" height="72" rx="10" fill={navy}/></g>
      </At>
    </> : <>
      <path d="M-60 -36H60L48 25H-48Z" fill={paint('purple')} stroke="white" strokeWidth="3"/>
      <rect x="-66" y="-53" width="132" height="27" rx="12" fill={palette.purple[2]} stroke="white" strokeWidth="2"/>
      <rect x="-56" y="-46" width="112" height="13" rx="6" fill={navy}/>
    </>}
    <At x={iso ? -38 : 0} y={iso ? 13 : 0}>
      <g transform={iso ? wall : undefined}>
        {[0,120,240].map(angle => <path key={angle} transform={`rotate(${angle})`} d="M-10 -9Q0 -20 10 -9L5 -9M10 -9V-14" stroke={palette.purple[3]} strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round" fill="none"/>)}
      </g>
    </At>
    <Pop x={0} y={-124} wait={bad ? 1.15 : 2.05}>
      <path className="pr-bob" d="M-12 0L0 11L12 0M-12 13L0 24L12 13" stroke={palette.purple[2]} strokeWidth="6" strokeLinecap="round" fill="none"/>
      <Tag x={0} y={-34} tone={bad ? 'pink' : 'purple'} width={115} wait={bad ? 1.15 : 2.05}>回收 {bad ? 1 : 2} 件</Tag>
    </Pop>
  </At>;
}

function Catalog({ iso, bad, step }: Workshop & { step: number }) {
  const sorting = step === 2;
  const baseline = iso ? 229 : 239;
  const kept = products.filter(item => !sorting || item.stock || (bad && item.id === 'P02'));
  if (sorting) kept.sort((left,right) => right.stock-left.stock);
  const removed = products.filter(item => !kept.includes(item)).reverse();
  return <>
    <style>{`
      @keyframes pr-catalog-sort {
        from { transform: translateX(var(--shift)); }
        25% { transform: translate(var(--shift), var(--lift)) scale(.38); }
        75% { transform: translate(0, var(--lift)) scale(.38); }
        to { transform: translateX(0); }
      }
      @keyframes pr-catalog-drop {
        0% { transform: translateX(var(--shift)); opacity: 1; }
        28% { transform: translate(var(--shift), -161px) scale(.25); opacity: 1; }
        78% { transform: translateY(-161px) scale(.25); opacity: 1; }
        100% { transform: translateY(-36px) scale(.06); opacity: 0; }
      }
      .pr-catalog-sort { animation: pr-catalog-sort 1.8s ease-in-out both; }
      .pr-catalog-drop { animation: pr-catalog-drop 1.12s ease-in-out both; opacity: 0; }
    `}</style>
    {iso ? products.map(({id,tone},index) => <IsoTile key={id} x={slotX(index)} y={baseline} size={80} tone={sorting ? 'ice' : tone}/>) :
      <Belt x={92} y={baseline} length={816}/>}
    {!sorting && <>
      <path d="M88 83H71V246H88M912 83H929V246H912" stroke="var(--pr-muted)" strokeWidth="5" strokeLinecap="round" strokeLinejoin="round" fill="none"/>
      {products.slice(1).map(({id},index) => <Label key={id} x={slotX(index)+(iso ? 73 : 69)} y={iso ? 176 : 225} size={22}>,</Label>)}
    </>}
    {step === 0 && <Tag x={500} y={29} tone="purple">JSON</Tag>}
    {sorting && <Chute iso={iso} bad={bad}/>}
    {kept.map((product,index) => {
      const shift = slotX(products.indexOf(product))-slotX(index);
      const start = removed.length === 1 ? 1.16 : 2.02;
      const wait = sorting ? start+1.8 : .45+index*.31;
      const motion = { ...delay(start), '--shift': `${shift}px`, '--lift': index === 0 ? '-120px' : shift > 0 ? '-32px' : '58px' } as CSSProperties;
      return <At key={product.id} x={slotX(index)} y={baseline}>
        <g className={sorting && shift ? 'pr-catalog-sort' : undefined} style={motion}>
          {step === 0 ? <Pop x={0} y={0} wait={index*.3}>
            <ProductCard iso={iso} bad={bad} product={product} step={step} wait={wait}/>
          </Pop> : <ProductCard iso={iso} bad={bad} product={product} step={step} wait={wait}/>}
        </g>
      </At>;
    })}
    {removed.map((product,index) => <At key={product.id} x={slotX(5)} y={baseline}>
      <g className="pr-catalog-drop" style={{ ...delay(index*.86), '--shift': `${slotX(products.indexOf(product))-slotX(5)}px` } as CSSProperties}>
        <ProductCard iso={iso} bad={false} product={product} step={1} wait={-.8}/>
      </g>
    </At>)}
    <path d="M212 327H788" stroke="var(--pr-grid)" strokeWidth="5" strokeDasharray="7 7"/>
    {roundNames.map((name,index) => <At key={name} x={212+index*288} y={327}>
      <rect x="-112" y="-24" width="224" height="48" rx="24" className="pr-glass"/>
      <Tag x={-53} y={0} tone={index === step ? tones[index] : 'ice'} width={96}>第 {index+1} 轮</Tag>
      <Label x={46} y={0} fill={index === step ? 'var(--pr-ink)' : 'var(--pr-muted)'} size={18}>{name}</Label>
      {index < step && <Stamp x={113} y={-11} bad={bad && index === 1} wait={.3}/>}
    </At>)}
  </>;
}

function RoundAudit({ iso, bad }: Workshop) {
  return <>
    {roundNames.map((name,index) => {
      const failed = bad && index > 0;
      const tone = failed ? 'pink' : tones[index];
      const wait = index*.63;
      return <At key={name} x={170+207*index} y={iso ? 218 : 248} scale={.82}>
        <Plinth iso={iso} tone={tone}>
          <Pop x={0} y={iso ? -30 : -32} wait={wait}>
            {iso && <IsoBox x={0} y={20} width={118} depth={90} height={87} tone={tone}/>}
            <g className={failed ? 'pr-shake' : undefined} style={delay(wait+.5)}>
              <rect x="-94" y="-174" width="188" height="174" rx="24" fill={paint(tone)} stroke="white" strokeWidth="3"/>
              <rect x="-82" y="-161" width="164" height="96" rx="15" fill={navy}/>
              <At x={0} y={-112} scale={1.55}>
                {index === 0 ? <Label x={0} y={0} size={28} fill="white">{'[ { } ]'}</Label> : index === 1 ?
                  <PriceSeal discount={!failed} bad={failed}/> : <Label x={0} y={0} size={27} fill={failed ? '#ff9cb2' : '#73ffda'}>{failed ? '60' : '48.00'}</Label>}
              </At>
              <Label x={0} y={-31} size={24} fill={navy}>{failed ? (index === 1 ? '误改价格' : '折扣回退') : name}</Label>
              <Stamp x={75} y={-159} bad={failed} wait={wait+.5}/>
            </g>
          </Pop>
        </Plinth>
        <Tag x={0} y={iso ? 130 : 93} tone={tone} wait={wait}>第 {index+1} 轮</Tag>
      </At>;
    })}
    <Score iso={iso} bad={bad} title="通过" total={bad ? '1/3 轮' : '3/3 轮'} detail={bad ? '两轮误改' : '改动保留'} wait={2.22}/>
    <Tag x={818} y={327} tone={bad ? 'pink' : 'mint'} wait={2.6}>逐轮对照</Tag>
  </>;
}

export function MultiIfScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady';
  return <>
    <Floor iso={iso}/>
    {step === 3 ? <RoundAudit iso={iso} bad={bad}/> : <Catalog iso={iso} bad={bad} step={step}/>}
  </>;
}
