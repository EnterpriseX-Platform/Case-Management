// Built-in e-mail and password sign-in (when the server runs with AUTH=local).
import { Session, setSession } from "./api";
import { tkey } from "./tenant";

export const LOCAL_TOKEN_BASE = "cm.ltoken";
const LOCAL_TOKEN_KEY = () => tkey(LOCAL_TOKEN_BASE);
export type AuthConfig = { mode: "local" | "sso" | "dev"; signUpOpen: boolean; provider?: { name: string; start: string; logout?: string } };
export type Challenge = { ticket: string; methods: string[]; sent?: boolean };
export type Result = { token: string; expires: string; user: Session; mustChange?: boolean; mfaSetup?: boolean; mfa?: Challenge; status?: string; error?: string };

export async function authConfig(): Promise<AuthConfig> {
  try { const r = await fetch("/api/auth/config"); if (r.ok) return await r.json(); } catch { /* offline */ }
  return { mode: "sso", signUpOpen: false };
}

/** Keeps the session handed back by the outside sign-in (/auth/sso#token=…). */
export function keepProviderSession(token: string, exp: number, user: Session) {
  keep({ token, expires: new Date(exp * 1000).toISOString(), user });
}

function keep(res: Result) {
  try { localStorage.setItem(LOCAL_TOKEN_KEY(), JSON.stringify({ access: res.token, exp: Math.floor(new Date(res.expires).getTime() / 1000), mustChange: !!res.mustChange })); } catch { /* storage blocked */ }
  setSession({ id: res.user.id, name: res.user.name, roles: res.user.roles ?? [] });
}

async function post(path: string, body: unknown, token?: string): Promise<Result> {
  const r = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", ...(token ? { Authorization: `Bearer ${token}` } : {}) }, body: JSON.stringify(body) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error ?? r.statusText);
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
  if (res.token) keep(res);
  return res;
}

export async function verifyEmail(token: string): Promise<string> {
  const r = await fetch("/api/auth/verify", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error ?? r.statusText);
  return j.status;
}

export function localToken(): { access: string; exp: number; mustChange?: boolean } | null {
  try {
    const raw = localStorage.getItem(LOCAL_TOKEN_KEY());
    if (!raw) return null;
    const t = JSON.parse(raw);
    return t.exp * 1000 > Date.now() ? t : null;
  } catch { return null; }
}

export async function changePassword(current: string, next: string) {
  const res = await post("/api/auth/password", { current, new: next }, localToken()?.access);
  keep(res);
  return res;
}

export function clearLocal() {
  try { localStorage.removeItem(LOCAL_TOKEN_KEY()); } catch { /* storage blocked */ }
}

export const lastEmail = () => { try { return localStorage.getItem("cm.lastEmail") ?? ""; } catch { return ""; } };
