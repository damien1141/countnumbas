// The dashboard: the numbers that answer "how is the business doing?" before
// any table is read — cash in, recurring revenue, what is owed, and the shape
// of the year.

import {
  AlertTriangle,
  ArrowRight,
  Banknote,
  CalendarClock,
  Clock,
  FileText,
  RefreshCw,
  Repeat,
  Sparkles,
  TrendingDown,
  TrendingUp,
  Users,
  Wallet,
} from 'lucide-preact';

import { useEffect, useRef, useState } from 'preact/hooks';

import {
  Badge,
  Button,
  Card,
  CardTitle,
  Empty,
  PageHeader,
  Progress,
  Stat,
  statusTone,
  Td,
} from '../components/ui';
import { day, money, moneyShort, monthLabel, pct, shortDay } from '../format';
import type { AppState, Dashboard, Page } from '../types';

export function DashboardPage({
  dash,
  state,
  onNavigate,
  onRefresh,
  refreshing,
}: {
  dash: Dashboard;
  state: AppState;
  onNavigate: (p: Page, id?: string) => void;
  onRefresh: () => void;
  refreshing: boolean;
}) {
  const cur = state.settings.currency;
  const year = new Date().getFullYear();

  const isEmpty =
    state.clients.length === 0 && state.invoices.length === 0 && state.expenses.length === 0;

  return (
    <div>
      <PageHeader
        title="Dashboard"
        subtitle={`${state.settings.businessName} · ${year} so far`}
        actions={
          <>
            <Button variant="secondary" size="sm" onClick={onRefresh} disabled={refreshing}>
              <RefreshCw size={13} class={refreshing ? 'animate-spin' : ''} />
              Refresh
            </Button>
            <Button variant="primary" size="sm" onClick={() => onNavigate('reports')}>
              Statements
              <ArrowRight size={13} />
            </Button>
          </>
        }
      />

      {isEmpty ? (
        <Card>
          <Empty
            icon={<Wallet size={36} />}
            title="Your ledger is empty"
            action={
              <div class="flex gap-2">
                <Button variant="primary" onClick={() => onNavigate('settings')}>
                  Load demo data
                </Button>
                <Button onClick={() => onNavigate('clients')}>Add your first client</Button>
              </div>
            }
          >
            Start with a client, then a project. The reports fill in as you invoice. Or load a
            year of sample data from Settings to see how everything fits together.
          </Empty>
        </Card>
      ) : (
        <div class="space-y-4">
          {/* Headline figures */}
          <div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
            <Stat
              label="Revenue this year"
              value={money(dash.yearRevenueCents, cur)}
              hint={`${money(dash.monthRevenueCents, cur)} this month`}
              icon={<TrendingUp size={15} />}
              tone="moss"
            />
            <Stat
              label="Monthly recurring"
              value={money(dash.mrrCents, cur)}
              hint={`${money(dash.arrCents, cur)} annualised`}
              icon={<Repeat size={15} />}
              tone="seal"
            />
            <Stat
              label="Outstanding"
              value={money(dash.outstandingCents, cur)}
              hint={
                dash.overdueCents > 0
                  ? `${money(dash.overdueCents, cur)} overdue`
                  : 'nothing overdue'
              }
              icon={<Clock size={15} />}
              tone={dash.overdueCents > 0 ? 'cinnabar' : 'ink'}
            />
            <Stat
              label="Net profit this year"
              value={money(dash.yearNetCents, cur)}
              hint={`${money(dash.yearExpenseCents, cur)} in expenses`}
              icon={<Banknote size={15} />}
              tone={dash.yearNetCents >= 0 ? 'ink' : 'cinnabar'}
            />
          </div>

          {/* Chart + pipeline */}
          <div class="grid lg:grid-cols-3 gap-4">
            <Card class="lg:col-span-2 flex flex-col">
              <CardTitle
                right={
                  <div class="flex items-center gap-3 text-[0.65rem] text-ink-muted">
                    <span class="flex items-center gap-1">
                      <span class="w-2 h-2 rounded-sm bg-moss/70" /> Revenue
                    </span>
                    <span class="flex items-center gap-1">
                      <span class="w-2 h-2 rounded-sm bg-cinnabar/60" /> Expenses
                    </span>
                  </div>
                }
              >
                Last 12 months
              </CardTitle>
              <RevenueChart series={dash.series} currency={cur} />
            </Card>

            <div class="space-y-3">
              {(() => {
                const ins = dash.insights;
                const questions: { label: string; value: string; tone: 'cinnabar' | 'ink' | 'seal' }[] = [];
                if (ins?.concentration) {
                  questions.push({
                    label: `${ins.concentration.name} share of revenue`,
                    value: `${ins.concentration.sharePct.toFixed(0)}%`,
                    tone: 'cinnabar',
                  });
                }
                for (const r of ins?.staleRetainers ?? []) {
                  questions.push({
                    label: `${r.clientName} retainer eroding`,
                    value: `${r.monthsUnchanged}mo`,
                    tone: 'ink',
                  });
                }
                for (const m of ins?.marginDrain ?? []) {
                  questions.push({
                    label: `${m.name} below rate`,
                    value: money(m.effectiveRateCents, cur) + '/h',
                    tone: 'cinnabar',
                  });
                }
                if (questions.length === 0) return null;
                return (
                  <Card>
                    <CardTitle icon={<Sparkles size={13} />}>Worth knowing</CardTitle>
                    <div class="space-y-2.5">
                      {questions.map((q, i) => (
                        <AttentionRow
                          key={i}
                          label={q.label}
                          value={q.value}
                          tone={q.tone}
                          onClick={() => onNavigate('reports')}
                        />
                      ))}
                    </div>
                  </Card>
                );
              })()}
              <Card>
                <CardTitle icon={<CalendarClock size={13} />}>Needs attention</CardTitle>
                <div class="space-y-2.5">
                  <AttentionRow
                    label="Overdue invoices"
                    value={money(dash.overdueCents, cur)}
                    tone={dash.overdueCents > 0 ? 'cinnabar' : 'moss'}
                    onClick={() => onNavigate('invoices')}
                  />
                  <AttentionRow
                    label="Open invoices"
                    value={String(dash.openInvoices)}
                    tone="ink"
                    onClick={() => onNavigate('invoices')}
                  />
                  <AttentionRow
                    label="Pipeline (active + leads)"
                    value={money(dash.pipelineCents, cur)}
                    tone="seal"
                    onClick={() => onNavigate('projects')}
                  />
                  <AttentionRow
                    label={
                      dash.forecast.firstNegativeMonth
                        ? `Cash gap in ${monthLabel(dash.forecast.firstNegativeMonth)}`
                        : '6-month cash outlook'
                    }
                    value={
                      dash.forecast.firstNegativeMonth
                        ? money(Math.abs(dash.forecast.totalNetCents), cur)
                        : money(dash.forecast.totalNetCents, cur)
                    }
                    tone={
                      dash.forecast.firstNegativeMonth
                        ? 'cinnabar'
                        : dash.forecast.totalNetCents >= 0
                          ? 'moss'
                          : 'ink'
                    }
                    onClick={() => onNavigate('reports')}
                  />
                  {dash.projectedTaxCents > 0 && (
                    <AttentionRow
                      label={`Tax set-aside (${state.settings.incomeTaxRatePct}%)`}
                      value={money(dash.projectedTaxCents, cur)}
                      tone="ink"
                      onClick={() => onNavigate('reports')}
                    />
                  )}
                </div>
              </Card>

              <Card>
                <CardTitle icon={<Users size={13} />}>Book health</CardTitle>
                <div class="space-y-2">
                  <div class="flex items-center justify-between text-sm">
                    <span class="text-ink-muted">Active clients</span>
                    <span class="tnum font-medium">{dash.activeClients}</span>
                  </div>
                  <div class="flex items-center justify-between text-sm">
                    <span class="text-ink-muted">Retainers running</span>
                    <span class="tnum font-medium">{dash.activeRetainers.length}</span>
                  </div>
                  <div class="flex items-center justify-between text-sm">
                    <span class="text-ink-muted">Month net</span>
                    <span
                      class={`tnum font-medium ${dash.monthNetCents >= 0 ? 'text-moss' : 'text-cinnabar'}`}
                    >
                      {money(dash.monthNetCents, cur)}
                    </span>
                  </div>
                </div>
              </Card>
            </div>
          </div>

          {/* Recent invoices + top clients + retainers */}
          <div class="grid lg:grid-cols-2 gap-4">
            <Card>
              <CardTitle
                right={
                  <button
                    class="text-[0.68rem] text-seal hover:underline"
                    onClick={() => onNavigate('invoices')}
                  >
                    View all
                  </button>
                }
              >
                Recent invoices
              </CardTitle>
              {dash.recentInvoices.length === 0 ? (
                <Empty title="No invoices yet">
                  Bill a project deposit or a retainer and it will appear here.
                </Empty>
              ) : (
                <div class="space-y-1">
                  {dash.recentInvoices.map(inv => (
                    <div
                      key={inv.id}
                      class="flex items-center gap-2.5 py-1.5 border-b border-hairline/50 last:border-0"
                    >
                      <div class="min-w-0 flex-1">
                        <div class="flex items-center gap-1.5">
                          <span class="font-mono text-[0.72rem] text-ink-muted">{inv.number}</span>
                          <Badge tone={statusTone(inv.status)}>{inv.status}</Badge>
                          {inv.overdue && <Badge tone="cinnabar">overdue</Badge>}
                        </div>
                        <div class="text-sm text-ink-light truncate">{inv.clientName}</div>
                      </div>
                      <div class="text-right shrink-0">
                        <div class="tnum text-sm font-medium">{money(inv.totalCents, cur)}</div>
                        <div class="text-[0.65rem] text-ink-muted">{shortDay(inv.issuedOn)}</div>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </Card>

            <Card class="flex flex-col">
              <CardTitle
                icon={<TrendingUp size={13} />}
                right={
                  <button
                    class="text-[0.68rem] text-seal hover:underline"
                    onClick={() => onNavigate('clients')}
                  >
                    View all
                  </button>
                }
              >
                Top clients this year
              </CardTitle>
              {dash.topClients.length === 0 ? (
                <Empty title="No revenue recorded yet" />
              ) : (
                <div class="flex-1 space-y-3 min-h-0">
                  {dash.topClients.map((c, i) => {
                    const top = dash.topClients[0]?.invoicedCents ?? 0;
                    return (
                      <div key={c.clientId}>
                        <div class="flex items-baseline justify-between gap-2 mb-1">
                          <span class="flex items-center gap-1.5 text-sm text-ink-light min-w-0">
                            <span class="text-[0.65rem] text-ink-muted tnum w-3 shrink-0">
                              {i + 1}
                            </span>
                            <span class="truncate">{c.name}</span>
                          </span>
                          <span class="tnum text-sm font-medium shrink-0">
                            {moneyShort(c.invoicedCents, cur)}
                          </span>
                        </div>
                        <Progress value={c.invoicedCents} max={top} tone="moss" />
                        <div class="flex items-center justify-between gap-2 mt-1 text-[0.65rem] text-ink-muted">
                          <span>
                            {c.invoiceCount} invoice{c.invoiceCount === 1 ? '' : 's'}
                          </span>
                          {c.outstandingCents > 0 ? (
                            <span class="text-cinnabar tnum">
                              {moneyShort(c.outstandingCents, cur)} owed
                            </span>
                          ) : (
                            <span class="text-moss">settled</span>
                          )}
                        </div>
                        {c.latestInvoiceId && (
                          <button
                            onClick={() => onNavigate('invoices', c.latestInvoiceId)}
                            class="mt-2 w-full flex items-center justify-between gap-2 rounded-sm border border-hairline px-2 py-1.5 text-[0.68rem] text-ink-muted hover:border-seal/40 hover:text-seal hover:bg-seal/4 transition-colors duration-fast"
                            title={`Open the latest invoice for ${c.name}`}
                          >
                            <span class="flex items-center gap-1.5 min-w-0">
                              <FileText size={11} class="shrink-0" />
                              <span class="truncate">Latest invoice</span>
                            </span>
                            <span class="flex items-center gap-1 shrink-0">
                              <span>{shortDay(c.latestInvoiceOn)}</span>
                              <ArrowRight size={11} />
                            </span>
                          </button>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}
              {dash.clientFocus?.headline && (
                <div class="mt-auto pt-3 border-t border-hairline/70">
                  <div class="flex items-start gap-1.5">
                    <Sparkles size={12} class="text-seal mt-0.5 shrink-0" />
                    <div class="min-w-0">
                      <div class="text-[0.78rem] text-ink-light leading-snug">
                        {dash.clientFocus.headline}
                      </div>
                      {dash.clientFocus.detail && (
                        <div class="text-[0.68rem] text-ink-muted leading-snug mt-0.5">
                          {dash.clientFocus.detail}
                        </div>
                      )}
                    </div>
                  </div>
                </div>
              )}
            </Card>
          </div>

          {/* Active retainers strip */}
          {dash.activeRetainers.length > 0 && (
            <Card>
              <CardTitle
                icon={<Repeat size={13} />}
                right={
                  <button
                    class="text-[0.68rem] text-seal hover:underline"
                    onClick={() => onNavigate('retainers')}
                  >
                    Manage
                  </button>
                }
              >
                Running retainers
              </CardTitle>
              <div class="grid sm:grid-cols-2 lg:grid-cols-4 gap-2">
                {dash.activeRetainers.map(r => (
                  <div
                    key={r.id}
                    class="border border-hairline rounded-md px-2.5 py-2 bg-paper/50 min-w-0"
                  >
                    <div class="text-sm text-ink-light truncate">{r.clientName}</div>
                    <div class="text-[0.68rem] text-ink-muted truncate">{r.name}</div>
                    <div class="tnum text-sm font-semibold text-moss mt-1">
                      {money(r.amountCents, cur)}
                      <span class="text-[0.65rem] font-normal text-ink-muted">/mo</span>
                    </div>
                  </div>
                ))}
              </div>
            </Card>
          )}
        </div>
      )}
    </div>
  );
}

function AttentionRow({
  label,
  value,
  tone,
  onClick,
}: {
  label: string;
  value: string;
  tone: 'cinnabar' | 'moss' | 'ink' | 'seal';
  onClick: () => void;
}) {
  const tones = {
    cinnabar: 'text-cinnabar',
    moss: 'text-moss',
    ink: 'text-ink',
    seal: 'text-seal',
  } as const;
  return (
    <button
      onClick={onClick}
      class="w-full flex items-center justify-between gap-2 text-left group hover:bg-seal/4 rounded-sm px-1 py-0.5 -mx-1 transition-colors duration-fast"
    >
      <span class="flex items-center gap-1.5 text-xs text-ink-muted group-hover:text-ink-light min-w-0">
        {tone === 'cinnabar' && <AlertTriangle size={11} class="text-cinnabar shrink-0" />}
        <span class="truncate">{label}</span>
      </span>
      <span class={`tnum text-sm font-semibold shrink-0 ${tones[tone]}`}>{value}</span>
    </button>
  );
}

// RevenueChart is a hand-drawn SVG bar chart — no chart library, so the styling
// follows the app's own palette and the bundle stays small. Bars are revenue
// (moss) with expenses (cinnabar) overlaid at half width, and the zero line
// stays anchored so a loss-making month reads as a dip below it.
function RevenueChart({
  series,
  currency,
}: {
  series: Dashboard['series'];
  currency: string;
}) {
  if (series.length === 0) {
    return <Empty title="No monthly data yet" />;
  }

  // The plot is drawn to fill whatever height its card gives it. A fixed
  // viewBox cannot do that — it letterboxes inside a taller box, which is the
  // empty band under the bars — so the box is measured and the viewBox is sized
  // to match, leaving no gap at any card height.
  const wrapRef = useRef<HTMLDivElement>(null);
  const [boxH, setBoxH] = useState(0);

  useEffect(() => {
    const el = wrapRef.current;
    if (!el) return;
    const measure = () => setBoxH(el.clientHeight);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const W = 720;
  // Fall back to a sensible aspect before the first measurement lands.
  const H = boxH > 0 ? Math.round((boxH / Math.max(1, wrapRef.current?.clientWidth ?? W)) * W) : 430;
  const padL = 8;
  const padR = 8;
  const padT = 12;
  const padB = 26;
  const innerW = W - padL - padR;
  const innerH = H - padT - padB;

  const maxVal = Math.max(
    1,
    ...series.map(s => Math.max(s.revenueCents, s.expenseCents)),
  );
  const max = maxVal * 1.15;
  const slot = innerW / series.length;
  const barW = Math.max(4, Math.min(20, slot * 0.34));

  const yFor = (v: number) => padT + innerH - (v / max) * innerH;

  return (
    <div class="w-full flex-1 flex flex-col min-h-0">
      <div ref={wrapRef} class="relative w-full flex-1 min-h-0">
      <svg
        viewBox={`0 0 ${W} ${H}`}
        class="absolute inset-0 w-full h-full"
        preserveAspectRatio="none"
        role="img"
        aria-label="Revenue and expenses by month"
      >
        {/* horizontal guides */}
        {[0.25, 0.5, 0.75, 1].map(f => (
          <line
            key={f}
            x1={padL}
            x2={W - padR}
            y1={yFor(max * f)}
            y2={yFor(max * f)}
            stroke="rgb(var(--hairline))"
            stroke-width="0.75"
            stroke-dasharray="2 3"
            opacity="0.7"
          />
        ))}
        <line
          x1={padL}
          x2={W - padR}
          y1={padT + innerH}
          y2={padT + innerH}
          stroke="rgb(var(--hairline))"
          stroke-width="1"
        />

        {series.map((s, i) => {
          const cx = padL + slot * i + slot / 2;
          const rh = Math.max(0, (s.revenueCents / max) * innerH);
          const eh = Math.max(0, (s.expenseCents / max) * innerH);
          return (
            <g key={s.month}>
              {s.revenueCents > 0 && (
                <rect
                  x={cx - barW / 2}
                  y={padT + innerH - rh}
                  width={barW}
                  height={rh}
                  rx="1.5"
                  fill="rgb(var(--moss))"
                  opacity="0.62"
                >
                  <title>{`${s.label}: ${money(s.revenueCents, currency)} revenue`}</title>
                </rect>
              )}
              {s.expenseCents > 0 && (
                <rect
                  x={cx + barW / 2 + 1}
                  y={padT + innerH - eh}
                  width={Math.max(2, barW * 0.5)}
                  height={eh}
                  rx="1.5"
                  fill="rgb(var(--cinnabar))"
                  opacity="0.5"
                >
                  <title>{`${s.label}: ${money(s.expenseCents, currency)} expenses`}</title>
                </rect>
              )}
              <text
                x={cx}
                y={H - 8}
                text-anchor="middle"
                font-size="9"
                fill="rgb(var(--ink-muted))"
                font-family="var(--font-ui)"
              >
                {monthLabel(s.month).split(' ')[0]}
              </text>
            </g>
          );
        })}
      </svg>
      </div>
      <div class="flex items-center justify-between text-[0.68rem] text-ink-muted mt-1 px-1 shrink-0">
        <span>Peak month {moneyShort(maxVal, currency)}</span>
        <span class="tnum">
          {series.length} months · net{' '}
          <span
            class={
              series.reduce((a, s) => a + s.netCents, 0) >= 0 ? 'text-moss' : 'text-cinnabar'
            }
          >
            {money(series.reduce((a, s) => a + s.netCents, 0), currency)}
          </span>
        </span>
      </div>
    </div>
  );
}
