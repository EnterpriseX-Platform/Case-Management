// Escape closes the dialog on top, not those under it.
const open: object[] = [];

/** Calls close when Escape is pressed while this is the last one opened; what comes back ends it. */
export function onEscape(close: () => void, on: EventTarget = window): () => void {
  const me = {};
  const key = (e: Event) => {
    if ((e as KeyboardEvent).key !== "Escape" || open[open.length - 1] !== me) return;
    e.stopImmediatePropagation(); // the one under it is on top as soon as this one is gone
    close();
  };
  open.push(me);
  on.addEventListener("keydown", key);
  return () => { on.removeEventListener("keydown", key); open.splice(open.indexOf(me), 1); };
}
