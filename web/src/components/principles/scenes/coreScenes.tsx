import type { ReactNode } from 'react';
import {
  At, Belt, Floor, IsoBox, IsoConveyor, IsoTile, Label, Pop, Ride, Stamp, Tag,
  delay, navy, paint, palette, surface, tones, wall, type Hue,
} from '../primitives';
import type { PrincipleSceneProps } from '../types';

function Bench({ iso, x, y, children, tone = 'blue', scale = 1 }: {
  iso: boolean; x: number; y: number; children: ReactNode; tone?: Hue; scale?: number;
}) {
  return <At x={x} y={y} scale={scale}>
    {iso ? <IsoTile x={0} y={0} size={138} tone={tone}/> : <>
      <ellipse cy="10" rx="106" ry="16" fill="var(--pr-shadow)"/>
      <rect x="-98" y="-21" width="196" height="28" rx="14" fill={palette[tone][2]}/>
      <rect x="-98" y="-28" width="196" height="23" rx="11" fill={paint(tone)} stroke="white" strokeWidth="2"/>
    </>}
    {children}
  </At>;
}

function Server({ iso, tone, mark }: { iso: boolean; tone: Hue; mark?: string }) {
  return <>
    {[0,1,2].map(index => <At key={index} x={0} y={-index*34-(iso ? 0 : 23)}>
      {iso ? <IsoBox x={0} y={0} width={100} depth={90} height={30} tone={tone}/> :
        <rect x="-80" y="-35" width="160" height="34" rx="10" fill={paint(tone)} stroke="white" strokeWidth="2"/>}
      <At x={iso ? -39 : 0} y={iso ? 8 : -18}>
        <g transform={iso ? wall : 'scale(1.5 1)'}>
          <rect x="-43" y="-10" width="86" height="20" rx="6" fill={navy}/>
          <circle className="pr-spark" style={delay(-index*.4)} cx="-32" r="5" fill="#81ffca"/>
          <rect x="-19" y="-3" width="52" height="6" rx="3" fill={palette[tone][1]}/>
        </g>
      </At>
      {iso && <path d="M15 25l58 -33" stroke={palette[tone][3]} strokeWidth="10" strokeDasharray="3 4"/>}
    </At>)}
    {mark && <At x={0} y={iso ? -100 : -103}>
      <g transform={iso ? surface : undefined}><circle r="28" fill="white"/><Label x={0} y={0} size={34} fill={navy}>{mark}</Label></g>
    </At>}
  </>;
}

function Robot({ iso, bad = false }: { iso: boolean; bad?: boolean }) {
  return <>
    {iso ? <IsoBox x={0} y={0} width={90} depth={86} height={72} tone="purple"/> :
      <rect x="-64" y="-93" width="128" height="72" rx="22" fill={paint('purple')} stroke="white" strokeWidth="3"/>}
    <At x={iso ? -35 : 0} y={iso ? -12 : -47}>
      <g transform={iso ? wall : undefined}>
        <rect x="-32" y="-10" width="64" height="20" rx="10" fill={navy}/>
        {[0,1,2].map(index => <circle key={index} cx={index*16-16} r="4" fill={palette[tones[index]][1]}/>)}
      </g>
    </At>
    <g className="pr-bob">
      <path d="M0 -144V-186" stroke="#709ada" strokeWidth="6"/>
      <circle cy="-187" r="10" fill={bad ? '#ff6684' : '#57d8b3'} stroke="white" strokeWidth="3"/>
      {iso ? <IsoBox x={0} y={-67} width={128} depth={84} height={90} tone="ice"/> : <>
        <rect x="-97" y="-136" width="194" height="43" rx="16" fill={paint('blue')} stroke="white" strokeWidth="3"/>
        <rect x="-80" y="-166" width="160" height="103" rx="34" fill={paint('ice')} stroke="white" strokeWidth="3"/>
      </>}
      <At x={iso ? -36 : 0} y={iso ? -91 : -115}>
        <g transform={iso ? wall : 'scale(1.2 1.14)'}>
          <rect x="-55" y="-34" width="110" height="68" rx="22" fill={navy}/>
          {[-24,24].map(side => <rect className="pr-blink" key={side} x={side-6} y="-15" width="12" height="20" rx="6" fill={bad ? '#ff92ac' : '#81ffdf'}/>)}
          <path d={bad ? 'M-9 19Q0 8 9 19' : 'M-9 12Q0 23 9 12'} fill="none" stroke="white" strokeLinecap="round" strokeWidth="4"/>
        </g>
      </At>
    </g>
  </>;
}

function Parcel({ iso, tone }: { iso: boolean; tone: Hue }) {
  return iso ? <><IsoBox x={0} y={0} width={36} depth={36} height={32} tone={tone}/>
    <path d="M-16 -41L16 -23V8" stroke="white" strokeWidth="6" fill="none"/></> : <>
    <rect x="-23" y="-40" width="46" height="40" rx="8" fill={palette[tone][1]} stroke="white" strokeWidth="2"/>
    <path d="M0 -39V-20M-21 -29H21" stroke={palette[tone][3]} strokeWidth="5"/>
  </>;
}

function Documents({ iso }: { iso: boolean }) {
  return <>
    {[0,1,2,3,4].map(index => <At key={index} x={0} y={-index*(iso ? 18 : 8)-(iso ? 0 : 19)}>
      {iso ? <IsoBox x={0} y={0} width={91} depth={119} height={13} tone="ice"/> :
        <rect x="-65" y="-125" width="130" height="125" rx="12" fill={paint('ice')} stroke="#87b2e0" strokeWidth="2"/>}
    </At>)}
    <At x={0} y={iso ? -86 : -113}>
      <g transform={iso ? surface : undefined}>
        {[0,1,2,3,4,5].map(index => <rect key={index} x="-34" y={-42+index*15} width={index%3 ? 68 : 42} height="7" rx="3" fill={index ? '#87bff4' : '#aa87fc'}/>)}
      </g>
    </At>
  </>;
}

function DoubleBelt({ iso }: { iso: boolean }) {
  return iso ? <>{[0,1,2,3].map(index => <IsoConveyor key={index} x={150+175*index} y={index%2 ? 281 : 180} length={175} rising={index%2 === 1}/>)}</> :
    <Belt x={105} y={254} length={790}/>;
}

function Meter({ iso, height, tone, wait }: { iso: boolean; height: number; tone: Hue; wait: number }) {
  return <g className="pr-grow" style={delay(wait)}>
    {iso ? <IsoBox x={0} y={0} width={53} depth={50} height={height} tone={tone}/> : <>
      <rect x="-39" y={-height} width="78" height={height} rx="10" fill={palette[tone][2]}/>
      <rect x="-32" y={6-height} width="64" height="7" rx="3" fill={palette[tone][0]}/>
    </>}
  </g>;
}

export function CacheScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady' && step > 0;
  const tone = bad ? 'pink' : 'mint';
  const again = step === 2;
  const input = iso ? 'M150 180L325 281L500 180' : 'M150 254H500';
  const output = iso ? 'M500 180L675 281L850 180' : 'M500 254H850';
  const rail = iso ? 'M540 157L700 64.6L850 151.2' : 'M506 204C640 204 601 101 706 101H850';
  if (step === 3) return <>
    <Floor iso={iso}/>
    <Bench x={161} y={iso ? 228 : 274} iso={iso} tone="purple"><Robot iso={iso} bad={bad}/></Bench>
    <Tag x={161} y={327} tone="purple">中转站</Tag>
    <rect x="306" y="24" width="388" height="272" rx="28" className="pr-glass"/>
    <Label x={500} y={52}>首字耗时</Label>
    {[0,1,2,3].map(index => <path key={index} d={`M336 ${231-index*44}h328`} stroke="var(--pr-grid)" strokeDasharray="6 6" strokeWidth="2"/>)}
    {[2.4, bad ? 3.1 : .6].map((value,index) => {
      const height = value*(iso ? 33 : 42);
      return <At key={index} x={411+178*index} y={227}>
        <Meter iso={iso} height={height} tone={index ? tone : 'blue'} wait={index*.65}/>
        <Pop x={0} y={-height-(iso ? 44 : 22)} wait={index*.65+.36}><Label x={0} y={0} size={24}>{value}s</Label></Pop>
        <Label x={0} y={43} size={18}>第 {index+1} 次</Label>
      </At>;
    })}
    <Tag x={500} y={327} tone={tone} wait={1.5}>{bad ? '增加 29%' : '缩短 75%'}</Tag>
    <Bench x={838} y={iso ? 236 : 272} iso={iso} tone={tone}><Server iso={iso} tone={tone}/></Bench>
    <Pop x={838} y={86} wait={1.7}>
      <circle r="60" className="pr-glass"/><circle r="53" fill="none" stroke={palette[tone][2]} strokeWidth="5"/>
      <Label x={0} y={-10} size={31}>{bad ? '0%' : '86%'}</Label><Label x={0} y={22} size={16}>缓存复用</Label>
      <Stamp x={44} y={-38} bad={bad} wait={1.9}/>
    </Pop>
    <Tag x={838} y={327} tone={tone}>{bad ? '未命中' : '命中缓存'}</Tag>
  </>;
  return <>
    <Floor iso={iso}/><DoubleBelt iso={iso}/>
    {iso && <IsoBox x={699} y={236} width={27} depth={27} height={164} tone="ice"/>}
    <g fill="none" strokeLinejoin="round" strokeLinecap="round">
      <path d={rail} stroke="#7595c5" strokeWidth="34" transform="translate(0 8)"/>
      <path d={rail} stroke="white" strokeWidth="34"/>
      <path d={rail} stroke={bad ? '#91a2bd' : 'url(#pr-rail)'} strokeWidth="27"/>
      <path d={rail} stroke="white" strokeWidth="4" strokeDasharray="14 16" className="pr-flow"/>
    </g>
    <Tag x={678} y={iso ? 28 : 55} tone={tone}>{bad ? '缓存隔离' : '记忆捷径'}</Tag>
    {step === 0 ? tones.slice(0,3).map((color,index) => <Ride key={color} path={input} wait={index*.56} duration={2.1}><Parcel iso={iso} tone={color}/></Ride>) : <>
      {again && <Ride path={input} duration={1.1}><Parcel iso={iso} tone={tone}/></Ride>}
      <Ride path={bad ? (again ? output : rail) : (again ? rail : output)} duration={again && !bad ? .8 : 1.9} wait={again ? 1 : 0}><Parcel iso={iso} tone={bad ? 'pink' : again ? 'mint' : 'gold'}/></Ride>
      <Tag x={654} y={iso ? 176 : 178} tone={tone} wait={again ? 2.1 : 1.6} width={88}>{again ? bad ? '3.1s' : '0.6s' : '2.4s'}</Tag>
      {again && <Tag x={654} y={iso ? 219 : 222} tone={tone} wait={2.6}>{bad ? '复用 0%' : '复用 86%'}</Tag>}
    </>}
    <Bench x={150} y={iso ? 206 : 258} iso={iso}><Documents iso={iso}/></Bench>
    <Tag x={150} y={iso ? 35 : 50}>135 行</Tag>
    <Bench x={500} y={iso ? 222 : 260} iso={iso} tone="purple"><Robot iso={iso} bad={bad}/></Bench>
    {step === 0 && <><Stamp x={558} y={62} bad={false} wait={2.48}/><Tag x={322} y={152} tone="mint" wait={2.65}>已接收</Tag></>}
    {bad ? <>
      <Stamp x={717} y={iso ? 77 : 101} bad wait={.5}/>
      {[0,1].map(index => <g key={index} opacity={index === Number(again) ? 1 : .76}>
        <Bench iso={iso} x={847} y={114+133*index} scale={.72} tone={index ? 'pink' : 'purple'}><Server iso={iso} tone={index ? 'pink' : 'purple'} mark={index ? 'B' : 'A'}/></Bench>
        {index === Number(again) && <Pop x={752} y={94+144*index} wait={.65}><path d="M-23 0H9M-3 -12L10 0L-3 12" stroke="#ef4165" strokeWidth="7" strokeLinecap="round" fill="none"/></Pop>}
      </g>)}
    </> : <>
      <Bench x={850} y={iso ? 227 : 261} iso={iso} tone="mint"><Server iso={iso} tone="mint"/></Bench>
      <At x={850} y={iso ? 67 : 82}>
        <g className="pr-bob" opacity={step ? 1 : .56}>
          <circle r="58" fill="url(#pr-halo)"/>
          {iso ? <IsoBox x={0} y={25} width={58} depth={58} height={44} tone="mint"/> : <>
            {[0,90,180,270].map(angle => <path key={angle} transform={`rotate(${angle})`} d="M-18 -42v14M0 -42v14M18 -42v14" stroke="#22ae93" strokeWidth="6"/>)}
            <rect x="-34" y="-34" width="68" height="68" rx="14" fill={paint('mint')} stroke="white" strokeWidth="3"/>
          </>}
          <path d="M4 -21L-16 3H-3L-5 20L16 -5H4Z" fill="#07896d"/>
        </g>
        {step > 0 && <Stamp x={57} y={-19} bad={false} wait={2}/>}
      </At>
    </>}
    <Tag x={150} y={330}>{again ? '第 2 次' : '第 1 次'}</Tag><Tag x={500} y={330} tone="purple">中转站</Tag>
    <Tag x={850} y={330} tone={tone}>{bad ? '节点池' : step === 1 ? '写入缓存' : '官方模型'}</Tag>
  </>;
}

function Ball({ value, tone }: { value: number; tone: Hue }) {
  return <>
    <circle cy="3" r="26" fill={palette[tone][2]}/>
    <circle r="25" fill={paint(tone)} stroke="white" strokeWidth="2"/>
    <ellipse cx="-10" cy="-15" rx="6" ry="3" fill="white"/>
    <Label x={0} y={0} size={23} fill={navy}>{value}</Label>
  </>;
}

function Distribution({ iso, shifted, scan = false }: { iso: boolean; shifted: boolean; scan?: boolean }) {
  const bars = shifted ? [35,74,146,40,77,53,42,61,133,56] : [40,69,53,113,64,42,85,152,49,81];
  return <>
    {iso ? <>
      <IsoBox x={0} y={18} width={232} depth={232} height={18} tone="ice"/>
      <g transform={surface}>
        {[-80,-40,0,40,80].map(line => <path key={line} d={`M-110 ${line}h220M${line} -110v220`} stroke="#a1c5ec" strokeWidth="2"/>)}
      </g>
    </> : <>
      <rect x="-224" y="-194" width="448" height="256" rx="28" className="pr-glass"/>
      {[0,1,2,3].map(line => <path key={line} d={`M-200 ${-line*48}h400`} stroke="var(--pr-grid)" strokeWidth="2" strokeDasharray="5 5"/>)}
    </>}
    {bars.map((height,index) => {
      const side = (index-4.5)*(iso ? 32 : 40);
      const depth = iso ? (index%2 ? 12 : -12) : 0;
      const tone = tones[index%5];
      return <At key={index} x={side} y={depth}>
        <g className="pr-grow" style={delay(index*.115)}>
          {iso ? <IsoBox x={0} y={0} width={25} depth={25} height={height} tone={tone}/> : <>
            <rect x="-14" y={-height} width="28" height={height} rx="7" fill={palette[tone][2]}/>
            <rect x="-11" y={4-height} width="22" height="6" rx="3" fill={palette[tone][0]}/>
          </>}
        </g>
        <Label x={0} y={iso ? 24 : 26} fill={iso ? navy : 'var(--pr-ink)'}>{index}</Label>
      </At>;
    })}
    {scan && <g className="pr-scan"><rect x="-11" y="-182" width="22" height="208" rx="10" fill="#58f4cd66"/><path d="M0 -182V26" stroke="#09c6ad" strokeWidth="5"/></g>}
  </>;
}

export function FingerprintScene({ step, style, mode }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady';
  const tone = bad ? 'pink' : 'mint';
  const rows = bad ? [[2,0,8,2,6,8],[4,2,7,8,1,2],[8,4,2,5,1,9]] : [[7,3,1,6,7,3],[4,7,3,9,0,7],[6,2,7,3,5,9]];
  return <>
    <Floor iso={iso}/>
    {step === 0 ? <>
      {iso ? <IsoConveyor x={170} y={183} length={194}/> : <Belt x={158} y={240} length={248}/>}
      <Bench x={178} y={iso ? 218 : 256} iso={iso} tone="purple"><Robot iso={iso}/></Bench>
      <Tag x={178} y={326} tone="purple">随机采样</Tag>
      {rows.map((row,index) => <Pop key={index} x={649} y={78+index*98} wait={index*.8}>
        {iso ? <>
          <path d="M-265 0l61 -35h408l61 35v12l-61 35h-408l-61 -35Z" fill={palette[tones[index]][2]}/>
          <path d="M-265 0l61 -35h408l61 35-61 35h-408Z" fill={paint(tones[index])} stroke="white" strokeWidth="2"/>
          {row.map((_,slot) => <ellipse key={slot} cx={-96+slot*64} cy="20" rx="27" ry="11" fill="var(--pr-shadow)"/>)}
        </> : <path d="M-293 0l23 -14v-5q0 -21 24 -21h478q34 0 34 40t-34 40h-478q-24 0 -24 -21v-6Z" className="pr-glass"/>}
        <Tag x={-193} y={0} tone={tones[index]} width={95} wait={index*.8}>第 {index+1} 轮</Tag>
        {row.map((value,slot) => <Pop key={slot} x={-96+slot*64} y={0} wait={index*.8+slot*.104+.22}>
          <g className="pr-bob" style={delay(-slot*.31)}><Ball value={value} tone={tones[value%5]}/></g>
        </Pop>)}
      </Pop>)}
    </> : step === 1 ? <>
      <Bench x={188} y={iso ? 218 : 255} iso={iso} tone="gold">
        {rows.map((row,index) => row.slice(0,3-index).map((value,slot) => <Pop key={`${index}-${slot}`} x={(slot-1+index*.5)*56} y={-53-index*49} wait={index*.23+slot*.1}>
          <Ball value={value} tone={tones[value%5]}/>
        </Pop>))}
      </Bench>
      {[0,1,2].map(index => <Ride key={index} path="M245 135Q347 16 477 180" wait={index*.44} duration={1.04}><Ball value={rows[index][0]} tone={tones[index]}/></Ride>)}
      <At x={671} y={iso ? 201 : 224}><Distribution iso={iso} shifted={bad}/></At>
      <Tag x={188} y={327} tone="gold">数字偏好</Tag><Tag x={671} y={327} tone="purple">分布指纹</Tag>
    </> : step === 2 ? <>
      <At x={240} y={207} scale={.84}><Distribution iso={iso} shifted={bad} scan/></At>
      <path className="pr-flow" d="M428 165H592" stroke="#669ee0" strokeWidth="6" strokeDasharray="12 18"/>
      <Ride path="M429 165H595" wait={1.04}><Parcel iso={iso} tone="purple"/></Ride>
      <At x={741} y={164}>
        {iso && <IsoBox x={0} y={60} width={209} depth={209} height={90} tone="blue"/>}
        <rect x="-152" y="-126" width="304" height="252" rx="23" fill={paint('ice')} stroke="white" strokeWidth="3"/>
        <rect x="-139" y="-113" width="278" height="226" rx="16" fill={navy}/>
        {Array.from({length: 90}, (_,index) => <Pop key={index} x={-117+26*(index%10)} y={-92+23*Math.floor(index/10)} wait={index*.016}>
          <rect x="-10" y="-8" width="20" height="16" rx="4" fill={palette[tones[(index*7+Math.floor(index/10))%5]][1]}/>
          <path d="M-6 3v-5M0 3v-8M6 3v-3" stroke={navy} strokeWidth="3"/>
        </Pop>)}
        <g className="pr-sweep"><path d="M-136 0H136" stroke="#92ffe1" strokeWidth="8" opacity=".78"/></g>
      </At>
      <Tag x={240} y={326}>本次采样</Tag><Tag x={741} y={326} tone="purple" width={152}>90 个参考模型</Tag>
    </> : <>
      <At x={255} y={iso ? 205 : 218} scale={.88}><Distribution iso={iso} shifted={bad}/></At>
      <Tag x={255} y={326} tone={tone}>{bad ? '分布偏移' : '分布相近'}</Tag>
      {iso && <IsoBox x={725} y={220} width={221} depth={221} height={43} tone={tone}/>}
      <At x={722} y={157}>
        <g className={bad ? 'pr-shake' : undefined}>
          <rect x="-183" y="-119" width="366" height="235" rx="26" className="pr-glass"/>
          <Tag x={0} y={-79} tone={tone}>{bad ? '低价小模型' : '宣称模型'}</Tag>
          <Pop x={0} y={-17} wait={.58}><Label x={0} y={0} size={53} fill={bad ? 'var(--bad)' : 'var(--ok)'}>{bad ? '97.6%' : '99.2%'}</Label></Pop>
          <rect x="-138" y="26" width="276" height="13" rx="6" fill="var(--pr-grid)"/>
          <At x={-138} y={26}><rect className="pr-fill" width={bad ? 269 : 274} height="13" rx="6" fill={palette[tone][2]}/></At>
          <Label x={0} y={76} size={19}>{bad ? '宣称模型  1.3%' : '其他候选  0.8%'}</Label>
          <Stamp x={157} y={-95} bad={bad} wait={1.2}/>
        </g>
      </At>
      <Tag x={722} y={326} tone={tone} wait={1.4}>{bad ? '匹配异常' : '最高匹配'}</Tag>
    </>}
  </>;
}

function Blocks({ count, iso, tone, wait, width }: { count: number; iso: boolean; tone: Hue; wait: number; width: number }) {
  const unit = width/count;
  return <>{Array.from({length: count}, (_,index) => <Pop key={index} x={unit*(index+.5)} y={0} wait={wait+.74*index/count}>
    {iso ? <IsoBox x={0} y={8} width={unit*.56} depth={unit*.56} height={20} tone={tone}/> :
      <rect x={1-unit/2} y="-15" width={unit-2} height="30" rx={Math.min(6,unit/3)} fill={palette[tone][2]} stroke="white" strokeWidth=".7"/>}
  </Pop>)}</>;
}

const profiles = [
  ['o200k',40,51,10,17,16,8],['cl100k',44,72,14,17,16,8],['DeepSeek',40,45,14,17,16,8],
  ['Qwen',24,33,10,17,48,8],['Claude',36,60,15,17,6,8],
] as const;

export function TokenizerScene({ style, step, mode }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady';
  const tone = bad ? 'pink' : 'mint';
  const observed = bad ? [42,33,10,17,48,8] : profiles[0].slice(1);
  return <>
    <Floor iso={iso}/>
    {step === 0 ? <>
      <DoubleBelt iso={iso}/>
      <Ride path={iso ? 'M150 180L325 281L500 180' : 'M150 254H500'}><Parcel iso={iso} tone="gold"/></Ride>
      <Bench x={150} y={iso ? 212 : 263} iso={iso} tone="gold">
        {iso && <IsoBox x={0} y={0} width={91} depth={91} height={80} tone="gold"/>}
        <g className="pr-bob"><rect x="-59" y="-153" width="118" height="110" rx="22" fill={paint('gold')} stroke="white" strokeWidth="3"/><Label x={0} y={-105} size={64} fill={navy}>a</Label></g>
      </Bench>
      <Bench x={500} y={iso ? 222 : 263} iso={iso}><Robot iso={iso}/></Bench>
      <Bench x={839} y={iso ? 215 : 263} iso={iso} tone="purple">
        <Pop x={0} y={-166} wait={1.45}><Label x={0} y={0} size={34}>8 − 1 = 7</Label></Pop>
        {Array.from({length: 8}, (_,index) => <Pop key={index} x={-72+48*(index%4)} y={-85+46*Math.floor(index/4)} scale={.89} wait={1.1+index*.1}>
          <g className={index === 7 ? 'pr-deduct' : undefined}><Parcel iso={iso} tone={index === 7 ? 'gold' : 'purple'}/></g>
        </Pop>)}
      </Bench>
      <Tag x={150} y={328} tone="gold">单词元</Tag><Tag x={500} y={328}>计数器</Tag><Tag x={839} y={328} tone="purple" wait={2}>固定开销</Tag>
    </> : step === 1 ? <>
      {iso ? <IsoConveyor x={89} y={119} length={275}/> : <Belt x={67} y={246} length={370}/>}
      {['生僻字','表情','中英混排','代码','48 位数','空格'].map((name,index) => <Tag key={name} x={108+117*(index%2)} y={80+58*Math.floor(index/2)} tone={tones[index]} width={106} wait={index*.09}>{name}</Tag>)}
      <Ride path={iso ? 'M172 167L360 276' : 'M172 246H360'} duration={1} wait={.4}><Parcel iso={iso} tone="gold"/></Ride>
      <Bench iso={iso} x={362} y={iso ? 245 : 262} scale={.86} tone="purple">
        <g transform={iso ? wall : undefined}>
          <rect x="-68" y="-187" width="136" height="163" rx="18" fill="none" stroke="#789bcc" strokeWidth="15"/>
          <g className="pr-chop"><path d="M-55 -174H55V-110L-55 -85Z" fill={paint('ice')} stroke="#5781b6" strokeWidth="3"/><path d="M-54 -86L55 -111" stroke="white" strokeWidth="6"/></g>
          <rect x="-83" y="-221" width="166" height="60" rx="15" fill={paint('purple')} stroke="white" strokeWidth="3"/>
          <path d="M-59 -192H59" stroke={navy} strokeWidth="14" strokeLinecap="round" strokeDasharray="9 18"/>
        </g>
      </Bench>
      {['龘','🌈','中A','!=','123','a b'].map((value,index) => <Pop key={index} x={254+index*43} y={272} wait={.85+index*.28}>
        <rect x="-20" y="-14" width="40" height="28" rx="7" fill={paint(tones[index])} stroke="white"/>
        <Label x={0} y={0} size={16} fill={navy}>{value}</Label>
      </Pop>)}
      {['Qwen','GPT','Claude'].map((name,index) => {
        const count = [48,16,6][index];
        return <At key={name} x={508} y={86+91*index}>
          <Label x={119} y={-34} size={18}>{name}</Label>
          <Blocks count={count} width={344} iso={iso} tone={tones[index]} wait={.9+index*.55}/>
          <Pop x={393} y={0} wait={1.45+index*.55}><Label x={0} y={0} size={26}>{count}</Label></Pop>
        </At>;
      })}
      <Tag x={164} y={325}>六组文本</Tag><Tag x={362} y={325} tone="purple">切词刀</Tag><Tag x={704} y={325} tone="gold" width={163}>48 位数字</Tag>
    </> : step === 2 ? <>
      <Bench x={157} y={iso ? 228 : 261} iso={iso} tone="blue"><Server iso={iso} tone="blue" mark="5"/></Bench>
      <Tag x={157} y={326}>离线词表</Tag>
      {iso && <IsoBox x={608} y={190} width={310} depth={310} height={28} tone="ice"/>}
      <rect x="307" y="13" width="606" height="333" rx="24" className="pr-glass"/>
      {[['实测',...observed], ...profiles].map(([name,...values],row) => {
        const best = row === (bad ? 4 : 1);
        return <At key={name} x={397} y={48+row*52}>
          {best && <Pop x={208} y={0} wait={1.86}><rect x="-279" y="-24" width="570" height="48" rx="14" fill="none" stroke={palette[tone][2]} strokeWidth="3"/></Pop>}
          <Label x={0} y={0} size={18}>{name}</Label>
          {values.map((count,index) => <Pop key={index} x={104+64*index} y={0} wait={row*.2+index*.07}>
            <rect x="-26" y="-18" width="52" height="36" rx="9" fill={palette[!row ? 'blue' : count === observed[index] ? 'mint' : 'pink'][0]}/>
            <Label x={0} y={0} fill={navy}>{count}</Label>
          </Pop>)}
          {best && <Stamp x={508} y={0} bad={bad} wait={2.2}/>}
        </At>;
      })}
    </> : <>
      <Bench iso={iso} x={191} y={iso ? 225 : 267} tone={tone}><Robot iso={iso} bad={bad}/></Bench>
      <Tag x={191} y={327} tone={tone}>{bad ? '计数不同' : '完全对齐'}</Tag>
      {iso && <IsoBox x={635} y={184} width={300} depth={300} height={26} tone={tone}/>}
      <rect x="351" y="37" width="568" height="258" rx="30" className="pr-glass"/>
      <Tag x={635} y={75} tone={tone} width={165}>{bad ? 'Qwen' : 'o200k'}</Tag>
      {['匹配度','平均偏差'].map((name,index) => <Pop key={name} x={509+255*index} y={139} wait={.38+index*.6}>
        <Label x={0} y={0}>{name}</Label><Label x={0} y={51} size={43} fill={bad ? 'var(--bad)' : 'var(--ok)'}>{index ? bad ? '12.5%' : '0%' : bad ? '87.5%' : '100%'}</Label>
      </Pop>)}
      {observed.map((_,index) => <Stamp key={index} x={451+index*73} y={250} bad={bad && index === 0} wait={1.25+index*.19}/>)}
      <Tag x={635} y={327} tone={tone} wait={2.3}>{bad ? '5 / 6' : '6 / 6'}</Tag>
    </>}
  </>;
}

const pins = ['初始值','倍率','覆盖值','撤奖励','修正','偏移'];
const depths = [5,20,40,65,85,95];

function LogStrip({ iso, passing, cut }: { iso: boolean; passing: boolean; cut: boolean }) {
  const height = (percent: number) => iso ? 144+(25-Math.abs(percent%50-25))*8.8/Math.sqrt(3) : 216;
  const gate = 324;
  const baseline = height(30);
  function segment(begin: number, end: number) {
    return <g className={passing ? 'pr-feed' : undefined}>
      {Array.from({length: end-begin}, (_, offset) => {
        const index = begin+offset;
        const percent = index*2.5+1.25;
        const tone = tones[Math.floor(index/7)];
        return <Pop key={index} x={60+8.8*percent} y={height(percent)} wait={passing ? 0 : index*.019}>
          {iso ? <g transform={index%20 >= 10 ? 'scale(-1 1)' : undefined}>
            <IsoBox x={0} y={0} width={24} depth={58} height={23} tone={tone}/>
            <path d="M-18 -16L12 -33M-10 -13L18 -29" stroke={palette[tone][2]} strokeWidth="3"/>
          </g> : <>
            <rect x="-11" y="-34" width="22" height="72" rx="5" fill={paint(tone)} stroke="white"/>
            <path d="M-3 -23V19M3 -23V9" stroke={palette[tone][2]} strokeWidth="3"/>
          </>}
        </Pop>;
      })}
      {depths.map((percent,index) => {
        if (percent < begin*2.5 || percent >= end*2.5) return null;
        const rise = iso ? (index === 5 ? 61 : 77) : 91+(index%2)*22;
        const tone = tones[index];
        return <Pop key={percent} x={60+8.8*percent} y={height(percent)-30} wait={passing ? 0 : .55+index*.36}>
          <path d={`M0 0V-${rise}`} stroke={palette[tone][3]} strokeWidth="4"/>
          <circle r="7" fill={palette[tone][2]} stroke="white" strokeWidth="2"/>
          <rect x="-39" y={-rise-19} width="78" height="40" rx="12" stroke="white" strokeWidth="2" fill={paint(tone)}/>
          <Label x={0} y={-rise} size={18} fill={navy}>{pins[index]}</Label>
          <Label x={0} y={-rise-36} size={17}>{percent}%</Label>
        </Pop>;
      })}
    </g>;
  }
  return <>
    {iso ? [0,1,2,3].map(index => <IsoConveyor key={index} x={60+220*index} y={height(25*index)} length={220} rising={index%2 === 1} depth={76}/>) : <Belt x={41} y={255} length={918}/>}
    <g className={cut ? 'pr-fall' : undefined}>{segment(0,12)}</g>{segment(12,40)}
    {passing && <At x={gate} y={baseline}>
      <g className={cut ? 'pr-shake' : undefined}>
        <g transform={iso ? wall : undefined}>
          <rect x="-45" y="-147" width="90" height="164" fill={cut ? '#ff758e44' : '#75ffcf55'}/>
          {cut && <g className="pr-cut">
            <path d="M-41 -150H41V-101L-41 -77Z" fill={paint('ice')} stroke="#cf305b" strokeWidth="3"/>
            <path d="M-39 -126H40" stroke="#ff7390" strokeWidth="18" strokeDasharray="10 8"/>
          </g>}
          {[-47,47].map(side => <rect key={side} x={side-7} y="-152" width="14" height="186" rx="6" fill={paint('ice')} stroke="#9bbbea"/>)}
          <rect x="-61" y="-174" width="122" height="40" rx="12" fill={navy}/>
          <rect x="-46" y="-160" width="92" height="12" rx="6" fill={cut ? '#ff7390' : '#71ffd5'}/>
        </g>
        {iso && <IsoBox x={47} y={34} width={28} depth={27} height={188} tone="ice"/>}
      </g>
      <Stamp x={0} y={-155} bad={cut} wait={1.35}/>
    </At>}
    {cut && <><Stamp x={150} y={148} bad wait={2}/><Tag x={150} y={203} tone="pink" wait={2.1}>丢失两针</Tag></>}
    <path d="M68 333H420M580 333H932" stroke="var(--pr-grid)" strokeWidth="3" strokeDasharray="6 6"/>
    <Tag x={500} y={333} tone={cut ? 'pink' : 'blue'} wait={passing ? 1.85 : 0}>{passing ? cut ? '4 / 6' : '6 / 6' : '256K'}</Tag>
  </>;
}

export function MultiNeedleScene({ style, mode, step }: PrincipleSceneProps) {
  const iso = style === 'iso';
  const bad = mode === 'shady';
  const tone = bad ? 'pink' : 'mint';
  return <>
    <Floor iso={iso}/>
    {step < 2 ? <LogStrip iso={iso} passing={step === 1} cut={bad && step === 1}/> : step === 2 ? <>
      {iso && [218,500,782].map(side => <IsoTile key={side} x={side} y={213} size={150} tone="purple"/>)}
      <rect x="79" y="101" width="842" height="145" rx="33" fill={paint('ice')} stroke="white" strokeWidth="3"/>
      <rect x="96" y="117" width="808" height="105" rx="23" fill={navy}/>
      {['12','× 3','18','+ 10','− 4','+ 2'].map((value,index) => {
        const missing = bad && index < 2;
        const crossed = index === 0 || index === 3;
        const hue = missing ? 'pink' : tones[index];
        const side = 163+index*135;
        return <At key={value} x={side} y={166}>
          <Tag x={0} y={-109} tone={hue} width={108}>{missing ? '缺失' : pins[index]}</Tag>
          <Pop x={0} y={0} wait={index*.19}>
            {iso ? <IsoBox x={0} y={17} width={67} depth={54} height={35} tone={hue}/> : <rect x="-51" y="-28" width="102" height="56" rx="14" fill={paint(hue)}/>}
            <Label x={0} y={iso ? -15 : 0} size={25} fill={navy}>{missing ? '?' : value}</Label>
          </Pop>
          {crossed && !missing && <Pop x={0} y={iso ? -14 : 0} wait={index ? 1.95 : 1.3}><path d="M-38 19H38" stroke="#bc1941" strokeWidth="5" strokeLinecap="round"/></Pop>}
        </At>;
      })}
      <Pop x={500} y={310} wait={2.35}>
        <rect x="-204" y="-29" width="408" height="58" rx="20" className="pr-glass"/>
        <Label x={-18} y={0} size={26}>{bad ? '18 × 1 − 4 + 2 = 16' : '18 × 3 − 4 + 2 = 52'}</Label>
        <Stamp x={161} y={0} bad={bad} wait={2.55}/>
      </Pop>
    </> : <>
      {iso ? <IsoConveyor x={165} y={161} length={205}/> : <Belt x={172} y={236} length={280}/>}
      <Ride path={iso ? 'M165 161L370 279' : 'M172 236H436'}><Parcel iso={iso} tone={tone}/></Ride>
      <Bench x={162} y={iso ? 209 : 257} iso={iso} tone="purple"><Server iso={iso} tone="purple"/></Bench>
      <Tag x={162} y={323} tone="purple">推理台</Tag>
      <At x={468} y={245}>
        {iso && <IsoBox x={0} y={10} width={166} depth={166} height={45} tone="blue"/>}
        <rect x="-154" y="-32" width="308" height="79" rx="21" fill={paint('ice')} stroke="white" strokeWidth="3"/>
        <rect x="-138" y="-14" width="276" height="28" rx="12" fill={navy}/>
        <g className="pr-grow" style={delay(.9)}>
          <path d="M-118 0V-204h236V0Z" fill="white"/>
          {Array.from({length: 12}, (_, index) => <path key={index} d={`M${index*19.66-118} -203l10 -9 10 9Z`} fill="white"/>)}
          <Label x={0} y={-175} fill="#6544bc">JSON</Label>
          <path d="M-96 -150H96" stroke="#c4d6ed" strokeWidth="2" strokeDasharray="6 6"/>
          {['{',`"recall": ${bad ? 4 : 6},`,`"answer": ${bad ? 16 : 52},`,`"ok": ${!bad}`,'}'].map((line,index) => <Label key={line} x={0} y={-129+index*26} size={18} fill={index === 3 ? palette[tone][3] : navy}>{line}</Label>)}
        </g>
        <rect x="-127" y="3" width="254" height="20" rx="8" fill="#d9e8ff"/>
      </At>
      {['原文召回','跨段计算'].map((title,index) => <Pop key={title} x={794} y={111+110*index} wait={1.7+index*.65}>
        <rect x="-137" y="-41" width="274" height="82" rx="20" className="pr-glass"/>
        <Stamp x={-99} y={0} bad={bad} wait={1.85+index*.65}/>
        <Label x={-21} y={0}>{title}</Label><Label x={80} y={0} size={23} fill={bad ? 'var(--bad)' : 'var(--ok)'}>{index ? bad ? '错误' : '正确' : bad ? '4 / 6' : '6 / 6'}</Label>
      </Pop>)}
    </>}
  </>;
}
