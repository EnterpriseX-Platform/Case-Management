/** A switch with its words. */
export function Toggle({ label, on, set, disabled }: { label: string; on: boolean; set: (v: boolean) => void; disabled?: boolean }) {
  return <button type="button" className="fb-toggle" role="switch" aria-checked={on} disabled={disabled} onClick={() => set(!on)}><span>{label}</span><i className={on ? "on" : ""} /></button>;
}
