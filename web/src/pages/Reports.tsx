// Reports: the export surface. Each statement is generated server-side from the
// live ledger and streamed as a PDF, so the file is always current and always
// matches the books.

import { useEffect, useMemo, useState } from 'preact/hooks';
import {
  BadgeEuro,
  Banknote,
  Clock,
  Download,
  Eye,
  FileSpreadsheet,
  FileText,
  LineChart,
  Repeat,
  Scale,
  Sparkles,
  Target,
  Users,
  Wallet,
} from 'lucide-preact';

import { getReports, reportURL, type ReportQuery } from '../api';
import {
  Badge,
  Button,
  Card,
  CardTitle,
  Field,
  Input,
  PageHeader,
  Select,
  toast,
} from '../components/ui';
import { money, monthLabel } from '../format';
import type { AppState, ReportMeta } from '../types';

// One icon per statement, so the grid reads at a glance.
const ICONS: Record<string, typeof FileText> = {
  'profit-loss': LineChart,
  'income-statement': FileText,
  aging: Clock,
  expenses: Wallet,
  'revenue-by-client': Users,
  'project-profitability': Target,
  tax: Scale,
  'cash-flow': Banknote,
  retainers: Repeat,
  invoice: FileSpreadsheet,
};

export function ReportsPage({ state }: { state: AppState }) {
  const cur = state.settings.currency;
  const [reports, setReports] = useState<ReportMeta[]>([]);
  const [loading, setLoading] = useState(true);

  // Period controls. The defaults are the ones a small agency needs most: the
  // current year, accrual basis, everything else server-computed.
  const [year, setYear] = useState(new Date().getFullYear());
  // 'custom' is a UI-only range the server never sees: it is translated into
  // explicit from/to dates before the download URL is built.
  type Preset = NonNullable<ReportQuery['preset']> | 'custom';
  const [preset, setPreset] = useState<Preset>('year');
  const [month, setMonth] = useState(state.today.slice(0, 7));
  const [from, setFrom] = useState('');
  const [to, setTo] = useState('');
  const [basis, setBasis] = useState<'accrual' | 'cash'>('accrual');
  const [asOf, setAsOf] = useState(state.today);

  useEffect(() => {
    let alive = true;
    getReports()
      .then(r => {
        if (alive) setReports(r.reports);
      })
      .catch(e => toast('error', e instanceof Error ? e.message : 'could not load reports'))
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  const query = useMemo<ReportQuery>(() => {
    const q: ReportQuery = { basis };
    if (preset === 'year') q.preset = 'year', (q.year = year);
    else if (preset === 'month') (q.preset = 'month'), (q.month = month);
    else if (preset === 'quarter') (q.preset = 'quarter'), (q.month = month);
    else if (preset === 'all') q.preset = 'all';
    else if (preset === 'custom') {
      if (from) q.from = from;
      if (to) q.to = to;
    }
    q.asOf = asOf;
    // Carry the saved look so the download matches the setting; the server
    // also defaults to it when no style is supplied.
    q.style = state.settings.pdfStyle;
    return q;
  }, [preset, year, month, from, to, basis, asOf, state.settings.pdfStyle]);

  const years = useMemo(() => {
    const set = new Set<number>([new Date().getFullYear()]);
    for (const inv of state.invoices) {
      const y = Number(inv.issuedOn?.slice(0, 4));
      if (y) set.add(y);
    }
    for (const e of state.expenses) {
      const y = Number(e.date?.slice(0, 4));
      if (y) set.add(y);
    }
    return [...set].sort((a, b) => b - a);
  }, [state.invoices, state.expenses]);

  const periodSummary = useMemo(() => {
    if (preset === 'year') return `Year ${year}`;
    if (preset === 'month') return monthLabel(month);
    if (preset === 'quarter') {
      const [y, m] = month.split('-').map(Number);
      const q = Math.floor(((m ?? 1) - 1) / 3) + 1;
      return `Q${q} ${y}`;
    }
    if (preset === 'all') return 'All time';
    if (from && to) return `${from} → ${to}`;
    return 'Custom range';
  }, [preset, year, month, from, to]);

  return (
    <div>
      <PageHeader
        title="Statements"
        subtitle="Every report is written straight from the ledger and exported as a PDF."
      />

      {/* Period controls */}
      <Card class="mb-4">
        <CardTitle icon={<FileText size={13} />}>Report period</CardTitle>
        <div class="grid sm:grid-cols-2 lg:grid-cols-5 gap-3">
          <Field label="Range">
            <Select value={preset} onChange={v => setPreset(v as Preset)}>
              <option value="year">Whole year</option>
              <option value="quarter">Quarter</option>
              <option value="month">Single month</option>
              <option value="custom">Custom dates</option>
              <option value="all">All time</option>
            </Select>
          </Field>

          {preset === 'year' && (
            <Field label="Year">
              <Select value={String(year)} onChange={v => setYear(Number(v))}>
                {years.map(y => (
                  <option key={y} value={String(y)}>
                    {y}
                  </option>
                ))}
              </Select>
            </Field>
          )}

          {(preset === 'month' || preset === 'quarter') && (
            <Field label={preset === 'month' ? 'Month' : 'Quarter containing'}>
              <Input type="month" value={month} onInput={e => setMonth((e.currentTarget as HTMLInputElement).value)} />
            </Field>
          )}

          {preset === 'custom' && (
            <>
              <Field label="From">
                <Input type="date" value={from} onInput={e => setFrom((e.currentTarget as HTMLInputElement).value)} />
              </Field>
              <Field label="To">
                <Input type="date" value={to} onInput={e => setTo((e.currentTarget as HTMLInputElement).value)} />
              </Field>
            </>
          )}

          <Field label="Basis" hint="Accrual counts issued invoices; cash counts received money.">
            <Select value={basis} onChange={v => setBasis(v as 'accrual' | 'cash')}>
              <option value="accrual">Accrual (invoiced)</option>
              <option value="cash">Cash (received)</option>
            </Select>
          </Field>

          <Field label="Aging as at">
            <Input type="date" value={asOf} onInput={e => setAsOf((e.currentTarget as HTMLInputElement).value)} />
          </Field>
        </div>
        <div class="flex items-center gap-2 mt-3 text-[0.72rem] text-ink-muted">
          <Badge tone="seal">{periodSummary}</Badge>
          <Badge tone="neutral">{basis === 'accrual' ? 'Accrual basis' : 'Cash basis'}</Badge>
          <span>·</span>
          <span>
            {money(
              state.invoices
                .filter(i => i.status !== 'void' && i.status !== 'draft')
                .reduce((a, i) => a + i.amountCents, 0),
              cur,
            )}{' '}
            invoiced all time
          </span>
        </div>
      </Card>

      {loading ? (
        <Card>
          <div class="skeleton h-40" />
        </Card>
      ) : (
        <div class="grid sm:grid-cols-2 lg:grid-cols-3 gap-3">
          {reports
            .filter(r => r.id !== 'invoice')
            .map(r => {
              const Icon = ICONS[r.id] ?? FileText;
              const url = reportURL(
                r.id,
                r.needsPeriod || r.needsBasis ? query : { asOf, style: state.settings.pdfStyle },
              );
              return (
                <Card key={r.id} class="flex flex-col hover:border-seal/40 transition-colors duration-fast">
                  <div class="flex items-start gap-2.5 mb-2">
                    <div class="w-8 h-8 rounded-md bg-seal/10 text-seal flex items-center justify-center shrink-0">
                      <Icon size={15} />
                    </div>
                    <div class="min-w-0">
                      <h3 class="text-sm font-medium text-ink leading-tight">{r.name}</h3>
                      {(r.needsPeriod || r.needsBasis) && (
                        <div class="text-[0.62rem] text-ink-muted mt-0.5">{periodSummary}</div>
                      )}
                    </div>
                  </div>
                  <p class="text-[0.72rem] text-ink-muted leading-relaxed flex-1 mb-3">
                    {r.description}
                  </p>
                  <div class="flex items-center gap-2">
                    <a
                      href={url}
                      target="_blank"
                      rel="noopener noreferrer"
                      class="inline-flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-sm bg-seal text-on-seal hover:bg-seal-hover transition-colors duration-fast shadow-sm"
                    >
                      <Eye size={12} /> Open PDF
                    </a>
                    <a
                      href={url}
                      download
                      class="inline-flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-sm border border-hairline text-ink-light hover:text-seal hover:border-seal/40 transition-colors duration-fast"
                    >
                      <Download size={12} /> Download
                    </a>
                  </div>
                </Card>
              );
            })}
        </div>
      )}

      {/* Per-invoice PDFs */}
      <Card class="mt-4">
        <CardTitle icon={<FileSpreadsheet size={13} />}>Invoice PDFs</CardTitle>
        {state.invoices.length === 0 ? (
          <p class="text-xs text-ink-muted">No invoices yet. Raise one from Projects or Retainers.</p>
        ) : (
          <div class="grid sm:grid-cols-2 lg:grid-cols-3 gap-2 max-h-64 overflow-y-auto pr-1">
            {state.invoices.slice(0, 24).map(inv => (
              <a
                key={inv.id}
                href={reportURL('invoice', { invoice: inv.id, style: state.settings.pdfStyle })}
                target="_blank"
                rel="noopener noreferrer"
                class="flex items-center justify-between gap-2 border border-hairline rounded-sm px-2.5 py-1.5 hover:border-seal/40 hover:bg-seal/4 transition-colors duration-fast"
              >
                <div class="min-w-0">
                  <div class="font-mono text-[0.68rem] text-ink-muted">{inv.number}</div>
                  <div class="text-xs text-ink-light truncate">{inv.clientName}</div>
                </div>
                <div class="text-right shrink-0">
                  <div class="tnum text-xs font-medium">{money(inv.totalCents, cur)}</div>
                  <div class="text-[0.6rem] text-ink-muted">{inv.status}</div>
                </div>
              </a>
            ))}
          </div>
        )}
      </Card>

      <p class="text-[0.68rem] text-ink-muted mt-4 leading-relaxed">
        PDFs are generated on demand from the live ledger. Nothing is cached, so a statement opened
        today always reflects today's books. Use the browser's download button to keep a copy.
      </p>
    </div>
  );
}
