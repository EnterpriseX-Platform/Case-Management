"use client";
// Connects the low-code parts (packages/) with this system: where people,
// lists, files and figures come from. The parts know nothing about the API.
import { useSearchParams } from "next/navigation";
import { configure, type ChoiceList, type Answer, type Person } from "@lowcode/core/host";
import type { DataFieldDef, FileLimits, FileMeta, Form, Purpose } from "@lowcode/core/types";
import type { Problem } from "@lowcode/core/problems";
import type { About, AboutAnswer, Read, Run } from "@lowcode/data/types";
import type { Query } from "@lowcode/dashboards/query";
import type { Result } from "@lowcode/dashboards/model";
import type { Drawings } from "@lowcode/flow/sources";
import type { CaseData, FormPart, Parts as FormParts, Similar, SimilarCase, SimilarField, Tick } from "@lowcode/forms/sources";
import type { KeptLook, Looks } from "@lowcode/look/sources";
import { useTheme } from "@lowcode/look/theme";
import { wrongKey } from "@/app/Technical";
import TLink from "@/components/TLink";
import { api, Case, CaseModel, fetchBlob, Organization, ProcessDef, Queue, SESSION_BACK, sessionEnded, Step, Version } from "@/lib/api";
import "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { publicFile } from "@/lib/publicfile";
import { appHere, siteNow, tkey, withTenant } from "@/lib/tenant";

const some = <T,>(p: Promise<T[] | null>) => p.then((x) => x ?? []);
const e = encodeURIComponent;

configure({
  space: appHere,
  Link: TLink,
  useGo: () => useRouter().push,
  useBrand: () => { const x = useTheme(); return { logo: x.logo, name: x.org || x.product }; },
  href: (what, key) => (what === "record" ? `/cases/${key}` : what === "work" ? `/work/${key}` : what === "form" ? `/designer/forms/${key}` : withTenant(what === "list" ? `/admin/lists/${key}` : "/admin/lists")),
  signedOut: (x) => (x as { status?: number })?.status === 401 && sessionEnded(),
  back: (f) => { window.addEventListener(SESSION_BACK, f); return () => window.removeEventListener(SESSION_BACK, f); },

  people: () => some(api.get<Person[]>("/api/users")),
  organisations: () => (siteNow() ? Promise.resolve([]) : some(api.get<Organization[]>("/api/organizations"))), // the public has no list of the offices
  purposes: () => some(api.get<Purpose[]>("/api/purposes")),
  lists: {
    all: () => some(api.get<ChoiceList[]>("/api/lists")),
    ask: (list, q, outside) => api.post<Answer>(`/api/${outside ? "public/" : ""}lists/${e(list)}/choices`, q),
  },
  files: {
    limits: () => api.get<FileLimits>("/api/files/limits"),
    upload: async (files, record, field) => {
      const out: FileMeta[] = [];
      for (const f of files) {
        const fd = new FormData();
        if (record) fd.append("caseId", record);
        if (field) fd.append("field", field);
        fd.append("file", f, f.name);
        out.push(...(await api.upload<FileMeta[]>("/api/files", fd)));
      }
      return out;
    },
    read: (id, { preview, record, outside }) => {
      const q = new URLSearchParams({ ...(preview ? { preview: "1" } : {}), ...(record ? { case: record } : {}) });
      return outside ? publicFile(id) : fetchBlob(`/api/files/${id}?${q}`);
    },
  },
  first: {
    values: (of) => api.get<Record<string, string>>(`/api/me/first-values?${of.map((s) => `of=${e(s)}`).join("&")}`),
    more: () => api.get("/api/first-sources"),
  },
  records: {
    pick: (kind) => some(api.get<Case[]>(`/api/cases?pick=1&process=${e(kind)}`)).then((cs) => cs.map((c) => ({ id: c.id, number: c.number, title: c.title, hint: c.stageName }))),
    values: (id) => api.get<{ case: Case }>(`/api/cases/${id}`).then((x) => x.case.instance.vars),
  },
  forms: () => some(api.get<Form[]>("/api/forms")),
  roles: () => some(api.get<string[]>("/api/role-names")),
  queues: () => some(api.get<Queue[]>("/api/queues")),
  processes: () => some(api.get<ProcessDef[]>("/api/processes")),

  "forms:parts": {
    all: () => some(api.get<FormPart[]>("/api/form-parts")),
    keep: (key, p) => api.put(`/api/form-parts/${e(key)}`, p),
    drop: (key) => api.del(`/api/form-parts/${e(key)}`),
    wrong: wrongKey,
  } satisfies FormParts,
  "forms:similar": {
    like: (work, field, text) => some(api.post<SimilarCase[]>(`/api/work/${work}/similar`, { field, text })),
    of: (id) => api.get<SimilarField[]>(`/api/cases/${id}/similar`),
    asks: async (kind) => {
      const vs = await some(api.get<Version[]>(`/api/processes/${kind}/versions`)), v = vs.find((x) => x.status === "published") ?? vs[0];
      return v ? some(api.get<DataFieldDef[]>(`/api/versions/${v.id}/asked`)) : [];
    },
  } satisfies Similar,
  "forms:data": (async (kind, inUse) => {
    const vs = await some(api.get<Version[]>(`/api/processes/${kind}/versions`)), v = (inUse && vs.find((x) => x.status === "published")) || vs[0];
    return v ? (await api.get<CaseModel>(`/api/versions/${v.id}/model`))?.data ?? [] : [];
  }) satisfies CaseData,
  "forms:tick": ((work, point, done) => api.put(`/api/work/${work}/points/${point}`, { done })) satisfies Tick,
  "dashboards:query": ((widget, filter, drill) => api.post<Result>("/api/dashboards/query", { widget, filter, drill })) satisfies Query,
  "data:about": ((as) => api.get<AboutAnswer>(`/api/records${as ? `?as=${e(as)}` : ""}`)) satisfies About,
  "data:read": ((op, how, body) => api.post(`/api/records/${e(op)}/${how}`, body)) satisfies Read,
  "data:run": {
    run: (op, body) => api.post(`/api/records/${e(op)}/run`, body),
    look: (request) => api.post(`/api/records/calls/${e(request)}/look`, {}),
    settle: (request, saved) => api.post(`/api/records/calls/${e(request)}/settle`, { saved }),
  } satisfies Run,
  "flow:drawings": {
    steps: (id) => some(api.get<Step[]>(`/api/versions/${id}/steps`)),
    problems: (id) => some(api.get<Problem[]>(`/api/versions/${id}/problems`)),
    save: async (id, d, settings) => {
      const r = await api.put<{ version: Version; warnings: string[] }>(`/api/versions/${id}`, d);
      await api.put(`/api/versions/${id}/bindings`, settings(await some(api.get<Step[]>(`/api/versions/${id}/steps`))));
      return r;
    },
  } satisfies Drawings,
  "flow:useStep": () => useSearchParams().get("step"),
  "look:kept": {
    all: () => some(api.get<KeptLook[]>("/api/looks")),
    keep: (name, theme) => api.post<KeptLook>("/api/looks", { name, theme }),
    drop: (id) => api.del(`/api/looks/${id}`),
  } satisfies Looks,
  "look:page": withTenant,
  "look:key": () => tkey("cm.theme"),
  "look:theme": () => fetch("/api/theme").then((r) => (r.ok ? r.json() : null)),
});

/** Stands in the layout so that the parts are connected before any page is drawn. */
export default function Parts() { return null; }
