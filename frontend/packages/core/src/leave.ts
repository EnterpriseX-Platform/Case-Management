// What stands open with something that is not saved: whoever opens another page
// without a link (a search, a shortcut) asks here first.
type Ask = () => Promise<boolean>;
const open = new Set<Ask>();

/** Is asked before the page is left; what comes back takes it out again. */
export function beforeLeaving(ask: Ask): () => void {
  open.add(ask);
  return () => { open.delete(ask); };
}
/** Whether another page may be opened now. */
export async function mayLeave(): Promise<boolean> {
  for (const ask of [...open]) if (!(await ask())) return false;
  return true;
}
