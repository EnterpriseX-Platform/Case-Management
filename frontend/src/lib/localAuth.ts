// Built-in e-mail and password sign-in (when the server runs with AUTH=local).
import { Session, setSession } from "./api";

export const LOCAL_TOKEN = "cm.ltoken";
export type AuthConfig = { mode: "local" | "sso" | "dev"; signUpOpen: boolean };
type Result = { token: string; expires: string; user: Session; mustChange?: boolean; error?: string };

export async function authConfig(): Promise<AuthConfig> {
  try { const r = await fetch("/api/auth/config"); if (r.ok) return await r.json(); } catch { /* offline */ }
  return { mode: "sso", signUpOpen: false };
}

function keep(res: Result) {
  try { localStorage.setItem(LOCAL_TOKEN, JSON.stringify({ access: res.token, exp: Math.floor(new Date(res.expires).getTime() / 1000), mustChange: !!res.mustChange })); } catch { /* storage blocked */ }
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
  keep(res);
  try { localStorage.setItem("cm.lastEmail", email); } catch { /* storage blocked */ }
  return res;
}

export async function localSignUp(email: string, name: string, password: string) {
  const res = await post("/api/auth/signup", { email, name, password });
  keep(res);
  return res;
}

export function localToken(): { access: string; exp: number; mustChange?: boolean } | null {
  try {
    const raw = localStorage.getItem(LOCAL_TOKEN);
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
  try { localStorage.removeItem(LOCAL_TOKEN); } catch { /* storage blocked */ }
}

export const lastEmail = () => { try { return localStorage.getItem("cm.lastEmail") ?? ""; } catch { return ""; } };
