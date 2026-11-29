// Thin fetch wrapper over the Go API. Every call is same-origin and carries the
// session cookie automatically; a 401 bubbles up as a typed error so App can
// drop to the login screen from anywhere.

import type {
  AppState,
  Dashboard,
  Expense,
  HistoryResponse,
  Invoice,
  ReportMeta,
  Session,
} from './types';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
    this.name = 'ApiError';
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 401) {
    // Session gone: surface it as a distinct status so the shell can react.
    throw new ApiError(401, 'not signed in');
  }
  const text = await res.text();
  const data = text ? safeParse(text) : null;
  if (!res.ok) {
    const msg =
      data && typeof data === 'object' && 'error' in (data as Record<string, unknown>)
        ? String((data as Record<string, unknown>).error)
        : `request failed (${res.status})`;
    throw new ApiError(res.status, msg);
  }
  return data as T;
}

function safeParse(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

// --- audit trail -----------------------------------------------------------

export const getHistory = () => request<HistoryResponse>('GET', '/api/history');
export const getRecordHistory = (collection: string, id: string) =>
  request<HistoryResponse>('GET', `/api/history/${collection}/${id}`);
export const undoChange = (seq: number) =>
  request<{ ok: boolean; undone: number; changes: number }>('POST', `/api/history/${seq}/undo`);

// --- session ---------------------------------------------------------------

export const getSession = () => request<Session>('GET', '/api/session');
export const login = (password: string) =>
  request<{ ok: boolean; created?: boolean }>('POST', '/api/login', { password });
export const logout = () => request<{ ok: boolean }>('POST', '/api/logout');
export const changePassword = (current: string, next: string) =>
  request<{ ok: boolean }>('POST', '/api/password', { current, next });

// --- state -----------------------------------------------------------------

export const getState = () => request<AppState>('GET', '/api/state');
export const getDashboard = () => request<Dashboard>('GET', '/api/dashboard');
export const getSettings = () => request<AppState['settings']>('GET', '/api/settings');
export const saveSettings = (s: AppState['settings']) =>
  request<AppState['settings']>('PUT', '/api/settings', s);

// --- clients ---------------------------------------------------------------

export const createClient = (c: Partial<ClientInput>) => request('POST', '/api/clients', c);
export const updateClient = (id: string, c: Partial<ClientInput>) =>
  request('PUT', `/api/clients/${id}`, c);
export const deleteClient = (id: string) => request('DELETE', `/api/clients/${id}`);

export interface ClientInput {
  name: string;
  company: string;
  email: string;
  phone: string;
  address: string;
  taxId: string;
  notes: string;
  tags: string[];
  archived: boolean;
}

// --- projects --------------------------------------------------------------

export const createProject = (p: Partial<ProjectInput>) => request('POST', '/api/projects', p);
export const updateProject = (id: string, p: Partial<ProjectInput>) =>
  request('PUT', `/api/projects/${id}`, p);
export const deleteProject = (id: string) => request('DELETE', `/api/projects/${id}`);
export const billProject = (id: string, part: 'deposit' | 'final') =>
  request<Invoice>('POST', `/api/projects/${id}/bill`, { part });

export interface ProjectInput {
  clientId: string;
  name: string;
  description: string;
  priceCents: number;
  rateCents: number;
  status: string;
  startDate: string;
  endDate: string;
  notes: string;
}

// --- retainers -------------------------------------------------------------

export const createRetainer = (r: Partial<RetainerInput>) => request('POST', '/api/retainers', r);
export const updateRetainer = (id: string, r: Partial<RetainerInput>) =>
  request('PUT', `/api/retainers/${id}`, r);
export const deleteRetainer = (id: string) => request('DELETE', `/api/retainers/${id}`);
export const toggleRetainer = (id: string) => request('POST', `/api/retainers/${id}/toggle`);
export const runRetainers = (period: string) =>
  request<{ created: Invoice[]; period: string; count: number }>('POST', '/api/retainers/run', {
    period,
  });

export interface RetainerInput {
  clientId: string;
  name: string;
  amountCents: number;
  active: boolean;
  startDate: string;
  endedOn: string;
  billDay: number;
  notes: string;
}

// --- invoices --------------------------------------------------------------

export const createInvoice = (i: Partial<InvoiceInput>) => request('POST', '/api/invoices', i);
export const updateInvoice = (id: string, i: Partial<InvoiceInput>) =>
  request('PUT', `/api/invoices/${id}`, i);
export const deleteInvoice = (id: string) => request('DELETE', `/api/invoices/${id}`);
export const setInvoiceStatus = (id: string, status: string, paidOn?: string, method?: string) =>
  request('POST', `/api/invoices/${id}/status`, { status, paidOn: paidOn ?? '', method: method ?? '' });

export interface InvoiceInput {
  clientId: string;
  projectId: string;
  retainerId: string;
  kind: string;
  period: string;
  description: string;
  amountCents: number;
  taxCents: number | null;
  status: string;
  issuedOn: string;
  dueOn: string;
  paidOn: string;
  method: string;
  notes: string;
}

// --- time ------------------------------------------------------------------

export const createTime = (t: Partial<TimeInput>) => request('POST', '/api/time', t);
export const updateTime = (id: string, t: Partial<TimeInput>) =>
  request('PUT', `/api/time/${id}`, t);
export const deleteTime = (id: string) => request('DELETE', `/api/time/${id}`);

export interface TimeInput {
  projectId: string;
  date: string;
  minutes: number;
  note: string;
  billable: boolean;
}

// --- expenses --------------------------------------------------------------

export const createExpense = (e: Partial<ExpenseInput>) => request('POST', '/api/expenses', e);
export const updateExpense = (id: string, e: Partial<ExpenseInput>) =>
  request('PUT', `/api/expenses/${id}`, e);
export const deleteExpense = (id: string) => request('DELETE', `/api/expenses/${id}`);

export interface ExpenseInput {
  date: string;
  category: string;
  vendor: string;
  description: string;
  amountCents: number;
  taxCents: number;
  clientId: string;
  billable: boolean;
  recurring: boolean;
  recurEvery: string;
  originalCurrency: string;
  originalCents: number;
  fxRate: number;
  deductible: boolean;
  method: string;
  reference: string;
  projectId: string;
}

// --- reports ---------------------------------------------------------------

export const getReports = () =>
  request<{ reports: ReportMeta[]; currency: string; today: string }>('GET', '/api/reports');

// reportURL builds the download link. Pasting this into an <a href> lets the
// browser stream the PDF straight from the server, which keeps cookies,
// filenames and the print dialog all working normally.
export interface ReportQuery {
  preset?: 'month' | 'quarter' | 'year' | 'all';
  year?: number | string;
  month?: string;
  from?: string;
  to?: string;
  basis?: 'accrual' | 'cash';
  asOf?: string;
  invoice?: string;
  style?: 'classic' | 'kami';
}

export function reportURL(id: string, q: ReportQuery): string {
  const params = new URLSearchParams();
  if (q.preset) params.set('preset', q.preset);
  if (q.year) params.set('year', String(q.year));
  if (q.month) params.set('month', q.month);
  if (q.from) params.set('from', q.from);
  if (q.to) params.set('to', q.to);
  if (q.basis) params.set('basis', q.basis);
  if (q.asOf) params.set('asOf', q.asOf);
  if (q.invoice) params.set('invoice', q.invoice);
  if (q.style) params.set('style', q.style);
  const qs = params.toString();
  return `/api/reports/${id}${qs ? `?${qs}` : ''}`;
}

// --- data ------------------------------------------------------------------

export const seedDemo = () => request<{ ok: boolean }>('POST', '/api/demo');
export const wipeData = (confirm: string) => request<{ ok: boolean }>('POST', '/api/wipe', { confirm });
export const exportURL = () => '/api/export';

// getFXRate looks up an exchange rate. The server refuses unless conversion is
// enabled in settings, which is the only path to the network in this app.
export const getFXRate = (from: string, to: string) =>
  request<{ base: string; quote: string; rate: number; date: string }>(
    'GET',
    `/api/fx/rate?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`,
  );

// importLedger replaces the whole ledger. The confirm string is required by the
// server so an accidental call cannot destroy the books.
export const importLedger = (data: unknown) =>
  request<{ ok: boolean; backup: string; clients: number; invoices: number; expenses: number }>(
    'POST',
    '/api/import',
    { data, confirm: 'replace' },
  );
