// Built-in e-mail and password sign-in (when the server runs with AUTH=local).
import { Session, setSession } from "./api";
import { explain } from "./say";
import { inside } from "./siteaddr";
import { tkey } from "./tenant";

// when the session of this organisation ends; the session itself is in a cookie
const UNTIL = () => tkey("cm.until");
export type AuthConfig = { mode: "local" | "sso" | "dev"; signUpOpen: boolean; reset?: boolean; provider?: { name: string; start: string; logout?: string } };
export type Challenge = { ticket: string; methods: string[]; sent?: boolean };
export type Result = { expires: string; user: Session; mustChange?: boolean; mfaSetup?: boolean; mfa?: Challenge; status?: string; error?: string };

export async function authConfig(): Promise<AuthConfig> {
  try { const r = await fetch("/api/auth/config"); if (r.ok) return await r.json(); } catch { /* offline */ }
  return { mode: "sso", signUpOpen: false };
}

/** Remembers who signed in through the outside sign-in (/auth/sso#exp=…). */
export function keepProviderSession(exp: number, user: Session) {
  keep({ expires: new Date(exp * 1000).toISOString(), user });
}

function keep(res: Result) {
  try { localStorage.setItem(UNTIL(), JSON.stringify({ exp: Math.floor(new Date(res.expires).getTime() / 1000), mustChange: !!res.mustChange })); } catch { /* storage blocked */ }
  setSession({ id: res.user.id, name: res.user.name, roles: res.user.roles ?? [] });
}

async function post(path: string, body: unknown): Promise<Result> {
  const r = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CM": "1" }, body: JSON.stringify(body) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(explain(j.error || "error", r.status));
  return j as Result;
}

export async function localSignIn(email: string, password: string) {
  const res = await post("/api/auth/login", { email, password });
  if (!res.mfa) keep(res);
  try { localStorage.setItem("cm.lastEmail", email); } catch { /* storage blocked */ }
  return res;
}

/** Second sign-in step: a code from the authenticator, a recovery code or an e-mailed code. */
export async function localSignInCode(ticket: string, method: string, code: string) {
  const res = await post("/api/auth/mfa", { ticket, method, code });
  keep(res);
  return res;
}

export async function sendSignInCode(ticket: string) {
  await post("/api/auth/mfa-code", { ticket });
}

export type Registration = { email: string; name: string; password: string; phone?: string; position?: string; userType?: string; organization?: string };
export type SignUpOptions = { userTypes: { key: string; label: string }[]; verify: boolean; approval: boolean; requireOrganization: boolean; organizations: boolean; minLength: number; classes: number };

export async function signUpOptions(): Promise<SignUpOptions | null> {
  try { const r = await fetch("/api/auth/signup-options"); if (r.ok) return await r.json(); } catch { /* offline */ }
  return null;
}

/** Registers; signs in at once when no e-mail verification is configured. */
export async function localSignUp(reg: Registration) {
  const res = await post("/api/auth/signup", reg);
  if (res.user?.id) keep(res);
  return res;
}

export async function verifyEmail(token: string): Promise<string> {
  const r = await fetch("/api/auth/verify", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(explain(j.error || "error", r.status));
  return j.status;
}

/** Opens the account of a visitor: the link of the letter and the password it was asked for with; signs in at once. */
export async function openAccount(token: string, password: string) {
  const res = await post("/api/auth/verify", { token, password });
  if (res.user?.id) keep(res);
  return res;
}

/** Asks for a link to choose a new password; the answer never says whether the address has an account. */
export const askReset = (email: string) => post("/api/auth/forgot", { email });
export const resetPassword = (token: string, password: string) => post("/api/auth/reset", { token, password });

/** The session of the built-in sign-in, if one is open. */
export function localSession(): { exp: number; mustChange?: boolean } | null {
  try {
    const raw = localStorage.getItem(UNTIL());
    if (!raw) return null;
    const t = JSON.parse(raw);
    return t.exp * 1000 > Date.now() ? t : null;
  } catch { return null; }
}

export async function changePassword(current: string, next: string) {
  const res = await post("/api/auth/password", { current, new: next });
  keep(res);
  return res;
}

export function clearLocal() {
  try { localStorage.removeItem(UNTIL()); } catch { /* storage blocked */ }
}

export const lastEmail = () => { try { return localStorage.getItem("cm.lastEmail") ?? ""; } catch { return ""; } };

// ---- where to go after signing in
const NEXT = () => tkey("cm.next");
/** The page asked for before the sign-in (?next=…): only an address inside this application. */
export function nextPage(): string {
  const n = inside(new URLSearchParams(location.search).get("next") ?? "");
  return n && (n === "/auth/again" || !/^\/(login|auth|signup)(\/|\?|$)/.test(n)) ? n : "/";
}
/** Kept in this tab while the person is at the outside sign-in. */
export function keepNext(path: string) { try { sessionStorage.setItem(NEXT(), path); } catch { /* storage blocked */ } }
export function takeNext(): string {
  try { const n = sessionStorage.getItem(NEXT()) ?? "/"; sessionStorage.removeItem(NEXT()); return n; } catch { return "/"; }
}
