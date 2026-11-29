// Wire types. These mirror the Go structs exactly; every monetary value is
// integer cents (never a float), and every date is a YYYY-MM-DD string.

export interface Settings {
  businessName: string;
  ownerName: string;
  email: string;
  phone: string;
  address: string;
  taxId: string;
  website: string;
  currency: string;
  currencyCode: string;
  taxRatePct: number;
  incomeTaxRatePct: number;
  fiscalYearStart: number;
  invoicePrefix: string;
  paymentTermsDays: number;
  hourlyRateCents: number;
  // Turns on currency conversion for entry forms. Off by default: with it off
  // the app makes no outbound network calls at all.
  fxEnabled: boolean;
  categories: string[];
  theme: 'light' | 'dark';
  // Look of exported PDFs. 'classic' is the plain default; 'kami' is the
  // editorial treatment.
  pdfStyle: 'classic' | 'kami';
}

export interface Client {
  id: string;
  name: string;
  company: string;
  email: string;
  phone: string;
  address: string;
  taxId: string;
  notes: string;
  tags: string[] | null;
  archived: boolean;
  createdAt: string;
}

export interface ClientView extends Client {
  projectCount: number;
  activeRetainers: number;
  mrrCents: number;
  invoicedCents: number;
  paidCents: number;
  outstandingCents: number;
}

export type ProjectStatus = 'lead' | 'active' | 'completed' | 'cancelled';

export interface PricePoint {
  date: string;
  amountCents: number;
  note?: string;
}

export interface Project {
  id: string;
  clientId: string;
  name: string;
  description: string;
  priceCents: number;
  rateCents: number;
  status: ProjectStatus;
  startDate: string;
  endDate: string;
  notes: string;
  priceHistory?: PricePoint[];
  createdAt: string;
  updatedAt?: string;
  lastChanged?: string;
}

export interface ProjectView extends Project {
  billedCents: number;
  paidCents: number;
  depositSent: boolean;
  finalSent: boolean;
  // Contribution figures: direct cost attributed to this job, and what is left.
  costCents: number;
  profitCents: number;
  marginPct: number;
  minutes: number;
  effectiveRateCents: number;
  targetRateCents: number;
}

export interface Retainer {
  id: string;
  clientId: string;
  name: string;
  amountCents: number;
  active: boolean;
  startDate: string;
  endedOn: string;
  billDay: number;
  notes: string;
  priceHistory?: PricePoint[];
  createdAt: string;
  updatedAt?: string;
  lastChanged?: string;
}

export interface RetainerView extends Retainer {
  clientName: string;
  monthlyLabel: string;
  billedThisMonth: boolean;
}

export type InvoiceKind = 'deposit' | 'final' | 'retainer' | 'other';
export type InvoiceStatus = 'draft' | 'sent' | 'paid' | 'void';

export interface Invoice {
  id: string;
  number: string;
  clientId: string;
  projectId: string;
  retainerId: string;
  kind: InvoiceKind;
  period: string;
  description: string;
  amountCents: number;
  taxCents: number;
  status: InvoiceStatus;
  issuedOn: string;
  dueOn: string;
  paidOn: string;
  method: string;
  notes: string;
  createdAt: string;
}

export interface InvoiceView extends Invoice {
  clientName: string;
  projectName: string;
  totalCents: number;
  overdue: boolean;
}

export interface Expense {
  id: string;
  date: string;
  category: string;
  vendor: string;
  description: string;
  amountCents: number;
  taxCents: number;
  clientId: string;
  billable: boolean;
  recurring: boolean;
  // How often a recurring charge lands: "month", "quarter" or "year".
  recurEvery?: string;
  // Set when the expense was entered in another currency. amountCents is always
  // the home-currency value; these record what the bill actually said.
  originalCurrency?: string;
  originalCents?: number;
  fxRate?: number;
  deductible: boolean;
  method: string;
  reference: string;
  // ProjectID attributes the cost to a specific job; empty means overhead.
  projectId: string;
  createdAt: string;
}

export interface TimeEntry {
  id: string;
  projectId: string;
  date: string;
  minutes: number;
  note: string;
  billable: boolean;
  createdAt: string;
}

export interface AppState {
  settings: Settings;
  clients: ClientView[];
  projects: ProjectView[];
  retainers: RetainerView[];
  invoices: InvoiceView[];
  expenses: Expense[];
  time: TimeEntry[];
  today: string;
}

export interface MonthSeries {
  month: string;
  label: string;
  revenueCents: number;
  expenseCents: number;
  netCents: number;
}

export interface ClientRevenue {
  clientId: string;
  name: string;
  invoicedCents: number;
  paidCents: number;
  outstandingCents: number;
  invoiceCount: number;
  // Points at the client's most recent invoice, so a row can deep-link to it.
  latestInvoiceId: string;
  latestInvoiceOn: string;
}

export interface Dashboard {
  currency: string;
  mrrCents: number;
  arrCents: number;
  monthRevenueCents: number;
  yearRevenueCents: number;
  monthExpenseCents: number;
  yearExpenseCents: number;
  monthNetCents: number;
  yearNetCents: number;
  outstandingCents: number;
  overdueCents: number;
  pipelineCents: number;
  activeClients: number;
  openInvoices: number;
  series: MonthSeries[];
  recentInvoices: InvoiceView[];
  topClients: ClientRevenue[];
  activeRetainers: RetainerView[];
  projectedTaxCents: number;
  forecast: Forecast;
  insights: Insights;
  clientFocus: ClientFocus;
}

export interface ReportMeta {
  id: string;
  name: string;
  description: string;
  needsPeriod: boolean;
  needsBasis: boolean;
}

export interface ForecastMonth {
  month: string;
  label: string;
  index: number;
  retainerCents: number;
  receivableCents: number;
  costCents: number;
  netCents: number;
  cumulativeCents: number;
}

export interface Change {
  id: string;
  seq: number;
  at: string;
  collection: string;
  recordId: string;
  action: 'create' | 'update' | 'delete';
  fields: Record<string, { before?: unknown; after?: unknown }>;
  source?: string;
  // Set on the compensating entry that reversed an earlier change.
  undoesSeq?: number;
}

export interface HistoryResponse {
  changes: Change[];
  count: number;
}

export interface InsightConcentration {
  clientId: string;
  name: string;
  sharePct: number;
  cents: number;
  totalCents: number;
  clientCount: number;
  thresholdPct: number;
}

export interface InsightRetainer {
  retainerId: string;
  clientName: string;
  name: string;
  amountCents: number;
  monthsUnchanged: number;
  note: string;
}

export interface InsightMargin {
  projectId: string;
  name: string;
  effectiveRateCents: number;
  targetRateCents: number;
  minutes: number;
  shortfallCents: number;
}

export interface ClientFocus {
  headline: string;
  detail: string;
}

export interface Insights {
  concentration: InsightConcentration | null;
  staleRetainers: InsightRetainer[];
  marginDrain: InsightMargin[];
}

export interface Forecast {
  months: ForecastMonth[];
  mrrCents: number;
  recurringCostCents: number;
  receivableCents: number;
  costBasisMonths: number;
  pipelineCents: number;
  totalRetainerCents: number;
  totalCostCents: number;
  totalNetCents: number;
  firstNegativeMonth: string;
}

export interface Session {
  authenticated: boolean;
  configured: boolean;
}

export type Page =
  | 'dashboard'
  | 'clients'
  | 'projects'
  | 'retainers'
  | 'invoices'
  | 'expenses'
  | 'time'
  | 'reports'
  | 'settings';
