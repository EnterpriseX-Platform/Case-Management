// Drawings of our own for the pages: flat scenes in the colours of the look
// (blocks.css gives --mo-a … --mo-f), and patterns for the ground of a section.
// Scenes stand on a field of 640 × 480 and may be cut at the sides and the top.
import { useId } from "react";

const A = "var(--mo-a)", B = "var(--mo-b)", C = "var(--mo-c)", D = "var(--mo-d)", E = "var(--mo-e)", F = "var(--mo-f)";
const R = ({ x, y, w, h, c, r }: { x: number; y: number; w: number; h: number; c: string; r?: number }) => <rect x={x} y={y} width={w} height={h} fill={c} rx={r} />;
const O = ({ x, y, r, c }: { x: number; y: number; r: number; c: string }) => <circle cx={x} cy={y} r={r} fill={c} />;
const Tree = ({ x, y, r, c = A }: { x: number; y: number; r: number; c?: string }) => <><R x={x - 2.5} y={y} w={5} h={380 - y} c={B} /><O x={x} y={y} r={r} c={c} /></>;
const upto = (n: number) => Array.from({ length: n }, (_, i) => i);

/** Windows of a house: rows and columns of small openings. */
const Windows = ({ x, y, nx, ny, c, dx = 18, dy = 24 }: { x: number; y: number; nx: number; ny: number; c: string; dx?: number; dy?: number }) =>
  <>{upto(nx * ny).map((i) => <R key={i} x={x + (i % nx) * dx} y={y + Math.floor(i / nx) * dy} w={8} h={12} c={c} />)}</>;

function City() {
  return <>
    <O x={492} y={140} r={62} c={E} />
    {[[-420, 250, 70], [-340, 206, 54], [-270, 276, 80], [-170, 228, 48], [-110, 262, 64], [-40, 210, 40], [650, 254, 66], [730, 196, 50], [792, 268, 84], [890, 222, 56], [960, 260, 70], [0, 236, 58], [58, 196, 62], [128, 262, 46], [180, 168, 54], [422, 206, 52], [478, 252, 46], [536, 158, 58], [600, 222, 40]].map(([x, y, w]) => <R key={x} x={x} y={y} w={w} h={380 - y} c={D} />)}
    <R x={22} y={282} w={86} h={98} c={C} /><Windows x={36} y={296} nx={4} ny={3} c={F} />
    <R x={552} y={262} w={72} h={118} c={C} /><Windows x={565} y={278} nx={3} ny={4} c={F} />
    {/* the public building in the middle, with a roof in two tiers */}
    <path d="M176 268 320 172l144 96z" fill={B} /><path d="M236 214 320 146l84 68-12 9-72-51-72 51z" fill={A} /><path d="M320 146v-26" stroke={B} strokeWidth="5" strokeLinecap="round" />
    <O x={320} y={226} r={15} c={F} />
    <R x={204} y={268} w={232} h={96} c={F} /><R x={204} y={268} w={232} h={10} c={C} />
    {upto(7).map((i) => <R key={i} x={216 + i * 33.300} y={278} w={9} h={86} c={i === 3 ? "none" : A} />)}
    <path d="M300 364v-46a20 20 0 0 1 40 0v46z" fill={B} />
    <R x={192} y={364} w={256} h={8} c={C} /><R x={180} y={372} w={280} h={8} c={B} />
    <Tree x={146} y={338} r={24} /><Tree x={488} y={330} r={28} /><Tree x={524} y={350} r={17} c={B} />
    {/* the river, with the light of the building in it */}
    <R x={-2600} y={380} w={5840} h={100} c={A} />
    {[[210, 396, 220], [236, 410, 150], [180, 424, 96], [330, 424, 120], [262, 440, 130], [20, 404, 70], [500, 408, 110], [560, 432, 60], [-40, 446, 110], [440, 456, 90]].map(([x, y, w], i) => <R key={i} x={x} y={y} w={w} h={4} c={C} r={2} />)}
    <path d="M66 428c44 18 118 18 176-4l20-20c-34 14-64 18-96 18-40 0-76-2-108-8z" fill={B} /><path d="M112 412c0-20 10-26 38-26s38 6 38 26" fill="none" stroke={F} strokeWidth="6" /><path d="M112 398c10-12 66-12 76 0" fill={E} />
  </>;
}

function Papers() {
  const line = (y: number, w: number, c = D) => <R x={222} y={y} w={w} h={9} c={c} r={4.5} />;
  return <>
    <O x={330} y={250} r={205} c={D} />
    <g transform="rotate(-9 320 250)"><R x={176} y={66} w={274} h={366} c={C} r={6} /></g>
    <g transform="rotate(5 320 250)"><R x={184} y={62} w={274} h={370} c={B} r={6} /></g>
    <g transform="rotate(-2 320 250)">
      <path d="M190 58h216l54 54v322a6 6 0 0 1-6 6H190a6 6 0 0 1-6-6V64a6 6 0 0 1 6-6z" fill={F} /><path d="M406 58v48a6 6 0 0 0 6 6h48z" fill={C} />
      <R x={222} y={96} w={128} h={18} c={A} r={3} />{line(140, 200)}{line(162, 168)}
      {[204, 244, 284].map((y, i) => <g key={y}><rect x={222} y={y - 6} width={24} height={24} rx={4} fill={i < 2 ? A : "none"} stroke={A} strokeWidth="4" />{i < 2 && <path d={`M227 ${y + 6}l5 6 9-11`} fill="none" stroke={F} strokeWidth="4" strokeLinecap="round" strokeLinejoin="round" />}<R x={262} y={y + 1} w={[150, 112, 134][i]} h={9} c={D} r={4.5} /></g>)}
      {line(346, 84)}{line(368, 60)}
    </g>
    <g transform="rotate(-14 424 352)" fill="none" stroke={E}><circle cx={424} cy={352} r={60} strokeWidth="8" /><circle cx={424} cy={352} r={45} strokeWidth="3" /><path d="M402 354l16 17 30-36" strokeWidth="10" strokeLinecap="round" strokeLinejoin="round" /></g>
    <g transform="translate(-26 0) rotate(16 540 180)"><O x={540} y={86} r={33} c={B} /><path d="M524 110h32l6 72h-44z" fill={B} /><path d="M486 182h108a12 12 0 0 1 12 12v22H474v-22a12 12 0 0 1 12-12z" fill={A} /><R x={474} y={216} w={132} h={12} c={E} /></g>
  </>;
}

function Roads() {
  const pin = (x: number, y: number, s: number, c: string) => <g transform={`translate(${x} ${y}) scale(${s})`}><ellipse cx={0} cy={2} rx={15} ry={5} fill={B} opacity=".25" /><path d="M0 0C-9-20-32-38-32-64a32 32 0 0 1 64 0C32-38 9-20 0 0z" fill={c} /><O x={0} y={-64} r={13} c={F} /></g>;
  const parks = new Set(["1,2", "2,2", "4,0", "-1,4"]);
  return <>
    <R x={-2600} y={-100} w={5840} h={680} c="var(--mo-r)" />
    <g transform="rotate(-17 320 240)">
      {upto(13).flatMap((i) => upto(9).map((j) => { const x = i - 4, y = j - 2, big = (i * 3 + j * 5) % 7 === 0, park = parks.has(`${x},${y}`);
        return <g key={`${i}.${j}`}><R x={x * 112} y={y * 88} w={94} h={70} c={park ? C : D} r={5} />{big && !park && <R x={x * 112 + 52} y={y * 88 + 12} w={30} h={46} c={C} r={2} />}
          {park && [[22, 24], [48, 46], [70, 22]].map(([a, b]) => <O key={a} x={x * 112 + a} y={y * 88 + b} r={11} c={A} />)}</g>; }))}
    </g>
    <path d="M-60 360C120 300 150 420 300 392S520 250 760 300" fill="none" stroke={A} strokeWidth="58" /><path d="M-60 360C120 300 150 420 300 392S520 250 760 300" fill="none" stroke={C} strokeWidth="3" strokeDasharray="46 30" strokeLinecap="round" />
    <path d="M204 442 150 270l170-52-26-86 166-50" fill="none" stroke={B} strokeWidth="9" strokeLinejoin="round" strokeLinecap="round" strokeDasharray="1 17" />
    {pin(204, 444, 0.72, B)}{pin(558, 214, 0.72, B)}{pin(462, 84, 1.05, E)}{pin(320, 222, 1.7, A)}
  </>;
}

/** Faces take a little of the warm colour of the look. */
const SKIN = `color-mix(in srgb, ${E} 34%, ${F})`;
function People() {
  const bust = (x: number, y: number, s: number, body: string, head: string, hair: string) => <g transform={`translate(${x} ${y}) scale(${s})`}>
    <path d="M-104 300V190C-104 128-62 96 0 96s104 32 104 94v110z" fill={body} /><path d="M-24 66h48v38c0 16-48 16-48 0z" fill={head} /><circle cx={0} cy={34} r={48} fill={head} />
    <path d="M-52 34C-56-8-30-24 2-24s58 18 50 58c-10-6-18-18-20-30-18 14-50 16-68 10-6 6-10 14-16 20z" fill={hair} /></g>;
  return <>
    <O x={330} y={262} r={196} c={D} />
    {bust(170, 206, 0.94, C, SKIN, B)}{bust(486, 214, 0.9, B, SKIN, E)}{bust(328, 230, 1.12, A, SKIN, B)}
    {/* what is handed over */}
    <g transform="rotate(-7 330 420)"><R x={268} y={372} w={124} h={130} c={F} r={5} /><R x={284} y={390} w={56} h={10} c={E} r={5} /><R x={284} y={412} w={92} h={7} c={D} r={3.5} /><R x={284} y={428} w={78} h={7} c={D} r={3.5} /><R x={284} y={444} w={86} h={7} c={D} r={3.5} /></g>
    <path d="M58 44h132a16 16 0 0 1 16 16v58a16 16 0 0 1-16 16h-46l-22 26v-26H58a16 16 0 0 1-16-16V60a16 16 0 0 1 16-16z" fill={F} /><R x={64} y={68} w={118} h={9} c={C} r={4.5} /><R x={64} y={90} w={82} h={9} c={C} r={4.5} />
    <path d="M462 58h112a16 16 0 0 1 16 16v44a16 16 0 0 1-16 16h-30v24l-24-24h-58a16 16 0 0 1-16-16V74a16 16 0 0 1 16-16z" fill={A} />{[494, 518, 542].map((x) => <O key={x} x={x} y={96} r={7} c={F} />)}
  </>;
}

function Fields() {
  const vx = 372, top = 288;
  return <>
    <O x={474} y={150} r={66} c={E} />
    <path d="M-2600 260H-400C-200 180-60 214 60 236s170-70 280-34 150 66 260 26 260-20 440 20v140H-400z" fill={D} />
    <path d="M-2600 292H-400c200-50 330-46 470-20s210-36 330-22 190 40 300 18 200-12 340 10v110H-400z" fill={C} />
    <R x={-2600} y={top - 4} w={5840} h={200} c={C} />
    {/* rows that run together far away */}
    {upto(30).map((i) => { const k = i - 15; return <path key={i} d={`M${vx + k * 17} ${top}h9L${vx + k * 122 + 66} 480h-66z`} fill={k % 3 === 0 ? B : A} />; })}
    {/* a house on stilts beside a palm */}
    <g><path d="M118 230 176 190l58 40-8 8H126z" fill={B} /><R x={132} y={236} w={88} h={38} c={F} /><R x={146} y={246} w={18} h={18} c={A} /><R x={182} y={244} w={20} h={30} c={E} /><R x={126} y={274} w={100} h={7} c={B} />{[132, 160, 190, 214].map((x) => <R key={x} x={x} y={280} w={5} h={22} c={B} />)}</g>
    <path d="M270 304c-4-44 2-84 14-122" fill="none" stroke={B} strokeWidth="8" strokeLinecap="round" />
    {["M284 182c-22-20-46-18-62 0 24-6 42-4 62 0z", "M284 182c-10-28-32-36-52-30 24 6 38 14 52 30z", "M284 182c6-28 28-40 50-32-24 6-38 16-50 32z", "M284 182c22-16 48-12 60 10-22-10-40-12-60-10z", "M284 182c-20 0-36 14-38 36 14-20 24-28 38-36z", "M284 182c18 4 32 18 32 40-10-20-20-30-32-40z"].map((d) => <path key={d} d={d} fill={A} />)}
  </>;
}

function Circuit() {
  const ways: [string, number, number, string][] = [ // the line, its end, its colour
    ["M404 186H470l54-54h76", 604, 132, C], ["M404 214h92l40-40h64", 604, 174, A], ["M404 242H640", 580, 242, E], ["M404 270h70l44 44h70", 592, 314, A], ["M404 298h34l74 74h52", 568, 372, C],
    ["M236 186h-60l-60-60H40", 36, 126, A], ["M236 214h-96l-28-28H30", 26, 186, C], ["M236 242H0", 78, 242, A], ["M236 270h-66l-46 46H46", 42, 316, E], ["M236 298h-24l-84 84H70", 66, 382, C],
    ["M264 158V96l-44-44V0", 220, 40, C], ["M292 158V70", 292, 66, A], ["M320 158V0", 320, 34, C], ["M348 158V84l30-30", 380, 52, E], ["M376 158v-32l66-66V20", 442, 40, A],
    ["M264 326v50l-40 40v64", 224, 440, A], ["M292 326v96", 292, 426, C], ["M320 326v154", 320, 456, A], ["M348 326v62l34 34", 384, 424, C], ["M376 326v24l72 72v58", 448, 450, E],
  ];
  return <>
    {ways.map(([d, x, y, c]) => <g key={d}><path d={d} fill="none" stroke={c} strokeWidth="6" strokeLinejoin="round" strokeLinecap="round" /><circle cx={x} cy={y} r={11} fill={F} stroke={c} strokeWidth="6" /></g>)}
    <R x={236} y={158} w={168} h={168} c={B} r={16} /><R x={262} y={184} w={116} h={116} c={A} r={8} />
    {/* a person in the middle of it */}
    <O x={320} y={226} r={18} c={F} /><path d="M284 284c0-24 15-36 36-36s36 12 36 36z" fill={F} />
  </>;
}

function Ledger() {
  const high = [2, 3, 3, 5, 6, 8], w = 62, h = 36, x0 = 112, base = 404;
  const at = high.map((n, i) => [x0 + i * (w + 14) + w / 2, base - n * (h + 6) - 26]);
  return <>
    {upto(7).map((i) => <R key={i} x={-2600} y={base - (i + 1) * 54} w={5840} h={2} c={D} />)}
    {high.flatMap((n, i) => upto(n).map((j) => <R key={`${i}.${j}`} x={x0 + i * (w + 14)} y={base - (j + 1) * (h + 6)} w={w} h={h} r={3} c={j === n - 1 ? A : i === high.length - 1 ? B : (i + j) % 3 === 0 ? D : C} />))}
    <polyline points={at.map((p) => p.join(",")).join(" ")} fill="none" stroke={E} strokeWidth="7" strokeLinejoin="round" strokeLinecap="round" />{at.map(([x, y]) => <circle key={x} cx={x} cy={y} r={9} fill={F} stroke={E} strokeWidth="6" />)}
    <R x={-2600} y={base + 2} w={5840} h={8} c={B} />
    {/* coins in front */}
    {[[70, 4], [146, 2]].flatMap(([x, n]) => upto(n).map((j) => <g key={`${x}.${j}`}><path d={`M${x - 40} ${456 - j * 17}v12c0 7 18 13 40 13s40-6 40-13v-12z`} fill={B} /><ellipse cx={x} cy={456 - j * 17} rx={40} ry={13} fill={j === n - 1 ? E : A} /></g>))}
  </>;
}

const SCENES: Record<string, { name: string; draw: () => React.ReactNode }> = {
  city: { name: "Public building and river", draw: City }, papers: { name: "Papers and stamp", draw: Papers }, roads: { name: "Roads and map", draw: Roads }, people: { name: "People", draw: People },
  fields: { name: "Fields", draw: Fields }, circuit: { name: "Circuits", draw: Circuit }, ledger: { name: "Budget blocks", draw: Ledger },
};
export const MOTIFS = Object.entries(SCENES).map(([value, x]) => ({ value, label: x.name }));

/** A scene. It fills the box it stands in; what does not fit is cut. band: whole, in the middle of a wide strip, with its ground running on to both sides. */
export default function Motif({ name = "city", at = "xMidYMax", band }: { name?: string; at?: string; band?: boolean }) {
  const Draw = (SCENES[name] ?? SCENES.city).draw, whole = band && name !== "roads";
  return <svg className={"mo" + (whole ? " mo-band" : "")} viewBox="0 0 640 480" preserveAspectRatio={`${at} ${whole ? "meet" : "slice"}`} aria-hidden focusable="false"><Draw /></svg>;
}

const PATTERNS: Record<string, { name: string; w: number; h: number; draw: React.ReactNode }> = {
  lattice: { name: "Lattice", w: 56, h: 56, draw: <path d="M28 0 56 28 28 56 0 28zM28 16c4 6 6 8 12 12-6 4-8 6-12 12-4-6-6-8-12-12 6-4 8-6 12-12zM0-12c4 6 6 8 12 12-6 4-8 6-12 12M56-12c-4 6-6 8-12 12 6 4 8 6 12 12M0 44c4 6 6 8 12 12-6 4-8 6-12 12M56 44c-4 6-6 8-12 12 6 4 8 6 12 12" /> },
  waves: { name: "Waves", w: 80, h: 28, draw: <path d="M0 14c13-12 27-12 40 0s27 12 40 0M0 28c13-12 27-12 40 0s27 12 40 0M0 0c13-12 27-12 40 0s27 12 40 0" /> },
  grid: { name: "Squared paper", w: 32, h: 32, draw: <path d="M0 .5h32M.5 0v32" /> },
};
export const GROUNDS = Object.entries(PATTERNS).map(([value, x]) => ({ value, label: x.name }));

/** A quiet pattern behind a section. */
export function Pattern({ name }: { name?: string }) {
  const id = "pt" + useId().replace(/\W/g, ""), p = name ? PATTERNS[name] : undefined;
  return p ? <svg className="pt" aria-hidden focusable="false" width="100%" height="100%"><pattern id={id} width={p.w} height={p.h} patternUnits="userSpaceOnUse"><g fill="none" stroke="currentColor" strokeWidth="1.200">{p.draw}</g></pattern><rect width="100%" height="100%" fill={`url(#${id})`} /></svg> : null;
}
