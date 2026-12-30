import type { CSSProperties, ReactNode } from 'react';

export const palette = {
  blue: ['#d9f5ff','#82d6ff','#3eaff6','#246ac6'],
  mint: ['#d5fff3','#7cebc6','#32cba6','#065e50'],
  gold: ['#fff5cf','#ffe38c','#ffbb49','#884409'],
  pink: ['#ffe7ed','#ffadbf','#ff758e','#99193e'],
  purple: ['#f1ebff','#d2c1ff','#ae91fc','#6944c8'],
  ice: ['#fff','#e2f2ff','#a2c6f2','#416697'],
} as const;
export type Hue = keyof typeof palette;
export const tones: Hue[] = ['blue','purple','mint','pink','gold','blue'];
export const navy = '#1d3963';
export const paint = (tone: Hue) => `url(#pr-${tone})`;
export const delay = (seconds: number) => ({ animationDelay: `${seconds}s` });
export const cos30 = Math.sqrt(3) / 2;
export const surface = `matrix(${cos30} .5 ${-cos30} .5 0 0)`;
export const wall = `matrix(${cos30} .5 0 1 0 0)`;

export function PastelDefs() {
  return <defs>
    {Object.entries(palette).map(([name, colors]) => <linearGradient id={`pr-${name}`} key={name} x2=".25" y2="1">
      <stop stopColor={colors[0]}/><stop offset="1" stopColor={colors[1]}/>
    </linearGradient>)}
    <pattern id="pr-grid" width={80 * cos30} height="40" patternUnits="userSpaceOnUse">
      <path d={`M0 0L${80*cos30} 40M0 40L${80*cos30} 0`} stroke="var(--pr-grid)" fill="none"/>
    </pattern>
    <radialGradient id="pr-halo"><stop stopColor="#75ffdc" stopOpacity=".78"/><stop offset="1" stopColor="#73ffdd" stopOpacity="0"/></radialGradient>
    <linearGradient id="pr-rail"><stop stopColor="#97ddff"/><stop offset="1" stopColor="#54e1ba"/></linearGradient>
  </defs>;
}

type Position = { x: number; y: number };
type Group = Position & { children: ReactNode; scale?: number };
export function At({ x, y, children, scale = 1 }: Group) {
  return <g transform={`translate(${x} ${y}) scale(${scale})`}>{children}</g>;
}

export function Pop({ wait = 0, ...group }: Group & { wait?: number }) {
  return <At {...group}><g className="pr-pop" style={delay(wait)}>{group.children}</g></At>;
}

export function Label({ x, y, children, size = 20, fill = 'var(--pr-ink)' }: Group & { size?: number; fill?: string }) {
  return <text x={x} y={y} fontSize={size} fontWeight="700" fill={fill} textAnchor="middle" dominantBaseline="central">{children}</text>;
}

export function Tag({ x, y, children, tone = 'blue', width = 116, wait = 0 }: Group & { tone?: Hue; width?: number; wait?: number }) {
  return <Pop x={x} y={y} wait={wait}>
    <rect x={-width/2} y="-17" width={width} height="34" rx="17" fill={palette[tone][0]} stroke="white" strokeOpacity=".7"/>
    <Label x={0} y={0} size={18} fill={palette[tone][3]}>{children}</Label>
  </Pop>;
}

export function Stamp({ x, y, bad, wait = 0 }: Position & { bad: boolean; wait?: number }) {
  const color = bad ? '#ef4165' : '#09b48b';
  return <Pop x={x} y={y} wait={wait}>
    <circle className="pr-ripple" style={delay(wait + .2)} r="21" fill="none" stroke={color} strokeWidth="3"/>
    <circle r="21" fill={color} stroke="white" strokeWidth="3"/>
    <path d={bad ? 'M-7 -7L7 7M7 -7L-7 7' : 'M-10 0L-3 7L10 -7'} stroke="white" strokeWidth="5" fill="none" strokeLinecap="round" strokeLinejoin="round"/>
  </Pop>;
}

type Solid = Position & { width: number; depth: number; height: number; tone?: Hue };
export function IsoBox({ x, y, width, depth, height, tone = 'blue' }: Solid) {
  const colors = palette[tone];
  const front = `${(width-depth)*cos30/2},${(width+depth)/4}`;
  const left = `${-(width+depth)*cos30/2},${(depth-width)/4}`;
  const right = `${(width+depth)*cos30/2},${(width-depth)/4}`;
  const back = `${(depth-width)*cos30/2},${-(width+depth)/4}`;
  return <At x={x} y={y-height}>
    <g strokeLinejoin="round" strokeWidth="1.5">
      <path d={`M${left}L${front}v${height}l${-width*cos30} ${-width/2}Z`} fill={colors[1]} stroke={colors[2]}/>
      <path d={`M${front}L${right}v${height}l${-depth*cos30} ${depth/2}Z`} fill={colors[2]} stroke={colors[2]}/>
      <path d={`M${back}L${right} ${front} ${left}Z`} fill={paint(tone)} stroke="#ffffffdd"/>
    </g>
  </At>;
}

export function IsoTile({ x, y, size = 146, tone = 'ice' }: Position & { size?: number; tone?: Hue }) {
  return <>
    <ellipse cx={x} cy={y+16} rx={size*.91} ry={size*.39} fill="var(--pr-shadow)"/>
    <IsoBox x={x} y={y+14} width={size} depth={size} height={14} tone={tone}/>
  </>;
}

export function IsoConveyor({ x, y, length, rising = false, depth = 60 }: Position & { length: number; rising?: boolean; depth?: number }) {
  const direction = rising ? -1 : 1;
  const width = length / cos30;
  return <At x={x} y={y}>
    <IsoBox x={length/2} y={direction*width/4+12} width={rising ? depth : width} depth={rising ? width : depth} height={12} tone="ice"/>
    <g transform={`matrix(${cos30} ${direction*.5} ${-cos30} ${direction*.5} 0 0)`}>
      <rect y={5-depth/2} width={width} height={depth-10} rx="4" fill="#779ecb"/>
      {Array.from({ length: Math.floor(width/19) }, (_, index) => <rect key={index} x={index*19+4} y={8-depth/2} width="13" height={depth-16} rx="6" fill="url(#pr-ice)"/>)}
      <path className="pr-flow" d={`M0 0H${width}`} stroke="white" strokeWidth="4" strokeDasharray="12 18"/>
    </g>
  </At>;
}

export function Belt({ x, y, length }: Position & { length: number }) {
  return <At x={x} y={y}>
    <rect y="1" width={length} height="41" rx="20" fill="#84a7d8"/>
    <rect width={length} height="34" rx="17" fill="url(#pr-ice)" stroke="white" strokeWidth="2"/>
    {Array.from({length: Math.floor(length/34)}, (_, index) => <circle key={index} cx={20+34*index} cy="17" r="9" stroke="#82abd9" strokeWidth="5" fill="white"/>)}
    <path className="pr-flow" d={`M17 2H${length-17}`} stroke="#548ddd" strokeWidth="5" strokeDasharray="16 14"/>
  </At>;
}

export function Ride({ path, children, wait = 0, duration = 1.5 }: { path: string; children: ReactNode; wait?: number; duration?: number }) {
  return <g className="pr-ride" style={{ offsetPath: `path('${path}')`, animationDelay: `${wait}s`, animationDuration: `${duration}s` } as CSSProperties}>{children}</g>;
}

export function Floor({ iso }: { iso: boolean }) {
  return <>
    {iso ? <rect y="55" width="1000" height="305" fill="url(#pr-grid)"/> : <>
      <path d="M20 294H980" stroke="var(--pr-grid)" strokeWidth="2"/>
      {[55,945].map(side => <At key={side} x={side} y={294} scale={.83}>
        <ellipse rx="36" ry="6" fill="var(--pr-shadow)"/>
        {[-40,5,45].map((angle,index) => <ellipse key={angle} cy="-49" rx="10" ry="29" transform={`rotate(${angle} 0 -26)`} fill={palette.mint[index+1]}/>)}
        <path d="M-21 -31H21L16 0H-16Z" fill={paint('ice')} stroke="white" strokeWidth="2"/>
      </At>)}
    </>}
    {[[66,77],[331,42],[688,285],[934,60],[262,270]].map(([left,top],index) => <At key={left} x={left} y={top}>
      <path className="pr-spark" style={delay(-index*.3)} d="M0 -11Q1 0 10 0Q0 1 0 11Q-1 0 -10 0Q0 -1 0 -11" fill={index%2 ? '#ffce60' : '#75c6ff'}/>
    </At>)}
  </>;
}
