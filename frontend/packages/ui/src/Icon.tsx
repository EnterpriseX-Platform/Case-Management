// The pictures a menu entry may have: thin lines on a 24 × 24 field, drawn
// in the colour of the text beside them.
const D: Record<string, string> = {
  house: "M4 11 12 4l8 7M6 9.5V20h12V9.5M10 20v-6h4v6",
  inbox: "M4 13 6.5 5h11L20 13v6H4zM4 13h5l1.5 3h3L15 13h5",
  folder: "M3 6h6l2 2.5h10V19H3z",
  plus: "M6 3h8l4 4v14H6zM14 3v4h4M12 11v6M9 14h6",
  chart: "M4 4v16h16M8 16v-4M12 16V8M16 16v-6",
  page: "M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6",
  news: "M4 10v4h3l8 4V6l-8 4zM18 9.5a4 4 0 0 1 0 5M7 14l1 5h2l-1-4.4",
  link: "M10 14 20 4M14 4h6v6M18 14v6H4V6h6",
  coins: "M12 4c4 0 7 1.2 7 2.8S16 9.600 12 9.600 5 8.400 5 6.800 8 4 12 4zM5 6.800v5c0 1.600 3 2.800 7 2.800s7-1.200 7-2.800v-5M5 11.800v5c0 1.600 3 2.800 7 2.800s7-1.200 7-2.800v-5",
  people: "M9 11a3.500 3.500 0 1 0 0-7 3.500 3.500 0 0 0 0 7zM2.500 20c0-4 3-6 6.500-6s6.500 2 6.500 6M16 4.500a3.500 3.500 0 0 1 0 6.200M18 14.500c2.200.8 3.500 2.700 3.500 5.500",
  person: "M12 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21c0-5 4-7 8-7s8 2 8 7",
  check: "M4 4h16v16H4zM8 12l3 3 5-6",
  list: "M9 6h11M9 12h11M9 18h11M4.500 6h.01M4.500 12h.01M4.500 18h.01",
  calendar: "M4 6h16v14H4zM4 10h16M8 3v5M16 3v5",
  clock: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3.500 2",
  target: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 16.500a4.500 4.500 0 1 0 0-9 4.500 4.500 0 0 0 0 9zM12 12h.01",
  flag: "M5 21V4M5 4h13l-3 4.500L18 13H5",
  shield: "M12 3l8 3v6c0 5-3.500 8-8 9-4.500-1-8-4-8-9V6zM9 12l2 2 4-4",
  scale: "M12 4v16M7 20h10M5 7h14M5 7l-3 7h6zM19 7l-3 7h6z",
  book: "M5 4h14v16H7a2 2 0 0 1-2-2zM5 18a2 2 0 0 1 2-2h12M9 8h6",
  mail: "M3 6h18v13H3zM3 7l9 7 9-7",
  phone: "M5 4h4l1.500 5-2.500 1.500a11 11 0 0 0 5.500 5.500L15 13.500l5 1.500v4c0 1-1 1.500-2 1.500C10.500 20 4 13.500 4 6c0-1 .3-2 1-2z",
  truck: "M2 6h12v10H2zM14 10h4l4 3v3h-8zM6.500 19a1.700 1.700 0 1 0 0-3.400 1.700 1.700 0 0 0 0 3.400zM17.500 19a1.700 1.700 0 1 0 0-3.400 1.700 1.700 0 0 0 0 3.400z",
  box: "M12 3l8 4.500v9L12 21l-8-4.500v-9zM4 7.500l8 4.500 8-4.500M12 12v9",
  tool: "M14.500 6.500a4 4 0 0 1 5-2l-2.500 2.500 1.500 1.500L21 6a4 4 0 0 1-5.500 4.500L7 19l-2-2 8.500-8.500z",
  building: "M5 21V4h9v17M14 9h5v12M3 21h18M8 8h3M8 12h3M8 16h3M16.500 13h.01M16.500 17h.01",
  map: "M12 21s7-6.500 7-11.500a7 7 0 1 0-14 0C5 14.500 12 21 12 21zM12 12a2.500 2.500 0 1 0 0-5 2.500 2.500 0 0 0 0 5z",
  heart: "M12 20s-8-4.800-8-10.500A4.500 4.500 0 0 1 12 7a4.500 4.500 0 0 1 8 2.500C20 15.200 12 20 12 20z",
  leaf: "M5 19C4 10 10 4 20 4c0 10-6 16-13 14M5 21c1-5 4-8 9-10",
  question: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.500 9.500a2.500 2.500 0 1 1 3.500 2.300c-.7.3-1 .8-1 1.700M12 16.500h.01",
  gear: "M12 15.500a3.500 3.500 0 1 0 0-7 3.500 3.500 0 0 0 0 7zM12 3v3M12 18v3M3 12h3M18 12h3M5.600 5.600l2.200 2.200M16.200 16.200l2.200 2.200M18.400 5.600l-2.200 2.200M7.800 16.200l-2.200 2.200",
  search: "M10.500 17a6.500 6.500 0 1 0 0-13 6.500 6.500 0 0 0 0 13zM15.500 15.500 21 21",
};
export const ICONS = Object.keys(D);
/** Pictures of the frame around the pages; not offered for menu entries. */
const FRAME: Record<string, string> = {
  menu: "M4 6h16M4 12h16M4 18h16",
  close: "M6 6l12 12M18 6 6 18",
  bell: "M6 17V11a6 6 0 0 1 12 0v6l1.500 1.500h-15zM10 20.500a2 2 0 0 0 4 0",
  moon: "M20 14.500A8.500 8.500 0 0 1 9.500 4 8.500 8.500 0 1 0 20 14.500z",
  sun: "M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 2.500v2M12 19.500v2M2.500 12h2M19.500 12h2M5.300 5.300l1.400 1.400M17.300 17.300l1.400 1.400M18.700 5.300l-1.400 1.400M6.700 17.300l-1.400 1.400",
  swap: "M4 8h15l-4-4M20 16H5l4 4",
  again: "M19.500 12a7.500 7.500 0 1 1-2.200-5.300L20 9.500M20 4v5.500h-5.500",
  funnel: "M4 5h16l-6.500 7.500V19l-3-1.500v-5z",
  download: "M12 4v11M7.500 10.500 12 15l4.500-4.500M4 16v4h16v-4",
  more: "M12 5.500h.01M12 12h.01M12 18.500h.01",
  eye: "M2.500 12S6 5.500 12 5.500 21.500 12 21.500 12 18 18.500 12 18.500 2.500 12 2.500 12zM12 14.800a2.800 2.800 0 1 0 0-5.600 2.800 2.800 0 0 0 0 5.600z",
  back: "M20 12H5M11 6l-6 6 6 6",
  load: "M12 4v11M7.5 11l4.5 4.500 4.500-4.500M5 20h14",
  tick: "M5 12.500l4.500 4.500L19 7.500",
  out: "M14 4h6v16h-6M4 12h11M11 8l4 4-4 4",
  globe: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM3 12h18M12 3c3 3 3.500 6 3.500 9s-.5 6-3.500 9c-3-3-3.500-6-3.500-9S9 6 12 3z",
  lock: "M6 11h12v9H6zM8.500 11V8a3.500 3.500 0 0 1 7 0v3",
  wave: "M3 12h4l3-7 4 14 3-7h4",
  layers: "M12 4l9 4.500-9 4.500-9-4.500zM3 13l9 4.500 9-4.500",
  form: "M5 3h14v18H5zM8 8h8M8 12h3v3H8zM13.500 12H16M13.500 15H16",
  bolt: "M13 3 5 14h6l-1 7 8-11h-6z",
};
/** The picture a menu entry has when none was chosen. */
export const USUAL: Record<string, string> = { home: "house", work: "inbox", cases: "folder", list: "list", new: "plus", dashboard: "chart", report: "page", page: "page", news: "news", documents: "folder", calendar: "calendar", link: "link" };

export default function Icon({ name, size = 20 }: { name: string; size?: number }) {
  return <svg viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" strokeWidth="1.700" strokeLinecap="round" strokeLinejoin="round" aria-hidden focusable="false"><path d={D[name] ?? FRAME[name] ?? D.page} /></svg>;
}
