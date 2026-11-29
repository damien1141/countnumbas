// Expenses: every cost the business carries, with category/deductible flags,
// quick entry, and a live category breakdown so the month's shape is visible
// while it is being entered.

import { useMemo, useState } from 'preact/hooks';
import { Pencil, Plus, Receipt, Search, Trash2 } from 'lucide-preact';

import {
  createExpense,
  deleteExpense,
  getFXRate,
  updateExpense,
  type ExpenseInput,
} from '../api';
import { OTHER_CURRENCIES } from '../currencies';
import {
  Badge,
  Button,
  Card,
  CardTitle,
  ConfirmModal,
  Empty,
  Field,
  IconButton,
  Input,
  Modal,
  PageHeader,
  Progress,
  Select,
  Stat,
  TextArea,
  toast,
} from '../components/ui';
import { centsToInput, day, money, parseMoney, pct, thisMonth } from '../format';
import type { AppState, Expense } from '../types';

export function ExpensesPage({
  state,
  onChanged,
}: {
  state: AppState;
  onChanged: () => Promise<void>;
}) {
  const cur = state.settings.currency;
  const [query, setQuery] = useState('');
  const [categoryFilter, setCategoryFilter] = useState('all');
  const [editing, setEditing] = useState<Expense | 'new' | null>(null);
  const [deleting, setDeleting] = useState<Expense | null>(null);

  const month = thisMonth();
  const year = month.slice(0, 4);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return state.expenses.filter(e => {
      if (categoryFilter !== 'all' && e.category !== categoryFilter) return false;
      if (!q) return true;
      return [e.vendor, e.description, e.category].join(' ').toLowerCase().includes(q);
    });
  }, [state.expenses, query, categoryFilter]);

  const totals = useMemo(() => {
    let monthTotal = 0;
    let yearTotal = 0;
    let deductible = 0;
    const byCat = new Map<string, number>();
    for (const e of state.expenses) {
      if (e.date.startsWith(month)) monthTotal += e.amountCents;
      if (e.date.startsWith(year)) {
        yearTotal += e.amountCents;
        if (e.deductible) deductible += e.amountCents;
        byCat.set(e.category, (byCat.get(e.category) ?? 0) + e.amountCents);
      }
    }
    const cats = [...byCat.entries()].sort((a, b) => b[1] - a[1]);
    return { monthTotal, yearTotal, deductible, cats };
  }, [state.expenses, month, year]);

  const categories = useMemo(
    () => [...new Set([...state.settings.categories, ...state.expenses.map(e => e.category)])].sort(),
    [state.settings.categories, state.expenses],
  );

  return (
    <div>
      <PageHeader
        title="Expenses"
        subtitle="Everything the agency spends, categorised and marked for deduction."
        actions={
          <Button variant="primary" size="sm" onClick={() => setEditing('new')}>
            <Plus size={14} />
            Add expense
          </Button>
        }
      />

      <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-4">
        <Stat label="This month" value={money(totals.monthTotal, cur)} tone="cinnabar" />
        <Stat label={`${year} total`} value={money(totals.yearTotal, cur)} />
        <Stat label="Deductible" value={money(totals.deductible, cur)} tone="moss" />
        <Stat label="Entries" value={String(state.expenses.length)} />
      </div>

      <div class="grid lg:grid-cols-3 gap-4">
        <div class="lg:col-span-1 order-2 lg:order-1">
          <Card>
            <CardTitle icon={<Receipt size={13} />}>By category · {year}</CardTitle>
            {totals.cats.length === 0 ? (
              <p class="text-xs text-ink-muted py-2">No expenses recorded this year.</p>
            ) : (
              <div class="space-y-2.5">
                {totals.cats.map(([cat, cents]) => (
                  <button
                    key={cat}
                    class="w-full text-left group"
                    onClick={() => setCategoryFilter(categoryFilter === cat ? 'all' : cat)}
                    title={categoryFilter === cat ? 'Clear filter' : `Filter by ${cat}`}
                  >
                    <div class="flex items-center justify-between gap-2 mb-1">
                      <span
                        class={`text-xs truncate ${categoryFilter === cat ? 'text-seal font-medium' : 'text-ink-light group-hover:text-ink'}`}
                      >
                        {cat}
                      </span>
                      <span class="tnum text-xs text-ink-muted shrink-0">
                        {money(cents, cur)}
                      </span>
                    </div>
                    <Progress value={cents} max={totals.yearTotal} tone="cinnabar" />
                  </button>
                ))}
              </div>
            )}
          </Card>
        </div>

        <div class="lg:col-span-2 order-1 lg:order-2">
          <Card padded={false}>
            <div class="flex items-center gap-2 px-3 py-2.5 border-b border-hairline flex-wrap">
              <Search size={14} class="text-ink-muted shrink-0" />
              <input
                value={query}
                onInput={e => setQuery((e.currentTarget as HTMLInputElement).value)}
                placeholder="Search vendor, description…"
                class="flex-1 min-w-[7rem] bg-transparent text-sm outline-none placeholder:text-ink-muted/60"
              />
              <div class="w-44">
                <Select value={categoryFilter} onChange={setCategoryFilter}>
                  <option value="all">All categories</option>
                  {categories.map(c => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </Select>
              </div>
            </div>

            {filtered.length === 0 ? (
              <Empty
                icon={<Receipt size={32} />}
                title={query || categoryFilter !== 'all' ? 'No expenses match' : 'No expenses yet'}
                action={
                  !query &&
                  categoryFilter === 'all' && (
                    <Button variant="primary" onClick={() => setEditing('new')}>
                      Record an expense
                    </Button>
                  )
                }
              >
                {!query &&
                  categoryFilter === 'all' &&
                  'Software, hosting, hardware, contractors. Log them here and the tax report follows.'}
              </Empty>
            ) : (
              <div class="divide-y divide-hairline/60 max-h-[36rem] overflow-y-auto">
                {filtered.map(e => (
                  <div
                    key={e.id}
                    class="flex items-center gap-3 px-3 py-2 hover:bg-seal/3 transition-colors duration-fast"
                  >
                    <div class="w-12 shrink-0 text-[0.68rem] text-ink-muted">{day(e.date)}</div>
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-1.5 flex-wrap">
                        <span class="text-sm text-ink truncate">{e.vendor || e.description}</span>
                        {e.deductible ? (
                          <Badge tone="moss">deductible</Badge>
                        ) : (
                          <Badge tone="neutral">not deductible</Badge>
                        )}
                        {e.billable && <Badge tone="seal">billable</Badge>}
                        {e.recurring && (
                          <Badge tone="neutral">
                            {e.recurEvery === 'quarter'
                              ? 'quarterly'
                              : e.recurEvery === 'year'
                                ? 'yearly'
                                : 'monthly'}
                          </Badge>
                        )}
                      </div>
                      <div class="text-[0.68rem] text-ink-muted truncate">
                        {e.category}
                        {e.vendor && e.description && ` · ${e.description}`}
                        {e.clientId && ` · ${clientName(state, e.clientId)}`}
                        {e.projectId && ` · ${projectName(state, e.projectId)}`}
                      </div>
                    </div>
                    <div class="text-right shrink-0">
                      <div class="tnum text-sm font-medium">{money(e.amountCents, cur)}</div>
                      {e.taxCents > 0 && (
                        <div class="text-[0.6rem] text-ink-muted tnum">
                          incl. {money(e.taxCents, cur)} tax
                        </div>
                      )}
                    </div>
                    <div class="flex items-center gap-0.5 shrink-0">
                      <IconButton title="Edit" tone="seal" onClick={() => setEditing(e)}>
                        <Pencil size={13} />
                      </IconButton>
                      <IconButton title="Delete" tone="danger" onClick={() => setDeleting(e)}>
                        <Trash2 size={13} />
                      </IconButton>
                    </div>
                  </div>
                ))}
              </div>
            )}
            <div class="flex items-center justify-between px-3 py-2 border-t border-hairline bg-paper-sunk/40 text-xs">
              <span class="text-ink-muted">
                Showing {filtered.length} of {state.expenses.length}
              </span>
              <span class="tnum font-semibold">
                {money(filtered.reduce((a, e) => a + e.amountCents, 0), cur)}
              </span>
            </div>
          </Card>
        </div>
      </div>

      {editing && (
        <ExpenseEditor
          expense={editing === 'new' ? null : editing}
          state={state}
          categories={categories}
          onClose={() => setEditing(null)}
          onSaved={async () => {
            setEditing(null);
            await onChanged();
          }}
        />
      )}

      {deleting && (
        <ConfirmModal
          title="Delete this expense?"
          message={`${deleting.vendor || deleting.description}, ${money(deleting.amountCents, cur)} on ${day(deleting.date)}.`}
          confirmLabel="Delete expense"
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            try {
              await deleteExpense(deleting.id);
              toast('success', 'Expense deleted');
              setDeleting(null);
              await onChanged();
            } catch (e) {
              toast('error', e instanceof Error ? e.message : 'could not delete');
              setDeleting(null);
            }
          }}
        />
      )}
    </div>
  );
}

function clientName(state: AppState, id: string): string {
  const c = state.clients.find(x => x.id === id);
  return c ? c.company || c.name : '—';
}

function projectName(state: AppState, id: string): string {
  const p = state.projects.find(x => x.id === id);
  return p ? p.name : '—';
}

function ExpenseEditor({
  expense,
  state,
  categories,
  onClose,
  onSaved,
}: {
  expense: Expense | null;
  state: AppState;
  categories: string[];
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const cur = state.settings.currency;
  const [form, setForm] = useState<ExpenseInput>({
    date: expense?.date ?? state.today,
    category: expense?.category ?? categories[0] ?? 'Other',
    vendor: expense?.vendor ?? '',
    description: expense?.description ?? '',
    amountCents: expense?.amountCents ?? 0,
    taxCents: expense?.taxCents ?? 0,
    clientId: expense?.clientId ?? '',
    billable: expense?.billable ?? false,
    recurring: expense?.recurring ?? false,
    recurEvery: expense?.recurEvery ?? 'month',
    originalCurrency: expense?.originalCurrency ?? '',
    originalCents: expense?.originalCents ?? 0,
    fxRate: expense?.fxRate ?? 0,
    deductible: expense?.deductible ?? true,
    method: expense?.method ?? '',
    reference: expense?.reference ?? '',
    projectId: expense?.projectId ?? '',
  });
  const home = state.settings.currencyCode || 'USD';
  const [fxCurrency, setFxCurrency] = useState(expense?.originalCurrency || home);
  const [rate, setRate] = useState<{ rate: number; date: string } | null>(
    expense?.fxRate ? { rate: expense.fxRate, date: '' } : null,
  );
  const [amountText, setAmountText] = useState(
    centsToInput(expense?.originalCents || expense?.amountCents || 0),
  );
  const [taxText, setTaxText] = useState(centsToInput(expense?.taxCents ?? 0));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const set = <K extends keyof ExpenseInput>(k: K, v: ExpenseInput[K]) =>
    setForm(f => ({ ...f, [k]: v }));

  const submit = async (e: Event) => {
    e.preventDefault();
    setError('');
    const amount = parseMoney(amountText);
    if (amount <= 0) {
      setError('The amount must be greater than zero.');
      return;
    }
    if (!form.vendor.trim() && !form.description.trim()) {
      setError('Add a vendor or a description.');
      return;
    }

    // A foreign amount is converted ONCE, here, and the home-currency result is
    // what gets stored. Every total and report then works in one currency with
    // integer arithmetic; the original amount is kept only for display.
    const foreign = state.settings.fxEnabled && fxCurrency !== home;
    if (foreign && !rate) {
      setError('Fetch a rate for this currency first.');
      return;
    }
    const homeAmount = foreign ? Math.round(amount * (rate?.rate ?? 1)) : amount;
    const homeTax = foreign ? Math.round(parseMoney(taxText) * (rate?.rate ?? 1)) : parseMoney(taxText);

    setBusy(true);
    try {
      const payload = {
        ...form,
        amountCents: homeAmount,
        taxCents: homeTax,
        originalCurrency: foreign ? fxCurrency : '',
        originalCents: foreign ? amount : 0,
        fxRate: foreign ? (rate?.rate ?? 0) : 0,
      };
      if (expense) await updateExpense(expense.id, payload);
      else await createExpense(payload);
      toast('success', expense ? 'Expense updated' : 'Expense recorded');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not save');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title={expense ? 'Edit expense' : 'Add expense'}
      subtitle="Recorded against the day it was incurred."
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? 'Saving…' : expense ? 'Save changes' : 'Record expense'}
          </Button>
        </>
      }
    >
      <form onSubmit={submit} class="space-y-3">
        <div class="grid sm:grid-cols-3 gap-3">
          <Field label="Date" required>
            <Input
              type="date"
              value={form.date}
              onInput={e => set('date', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label={`Amount (${fxCurrency || cur})`} required>
            <Input
              value={amountText}
              placeholder="42.00"
              inputMode="decimal"
              onInput={e => setAmountText((e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          {state.settings.fxEnabled && (
            <Field label="Currency" hint="Converted once, at today's rate.">
              <Select
                value={fxCurrency}
                onChange={async v => {
                  setFxCurrency(v);
                  if (v === home) {
                    setRate(null);
                    return;
                  }
                  try {
                    const r = await getFXRate(v, home);
                    setRate(r);
                  } catch (e) {
                    setRate(null);
                    setError(e instanceof Error ? e.message : 'could not fetch a rate');
                  }
                }}
              >
                <option value={home}>{home}</option>
                {OTHER_CURRENCIES.filter(c => c !== home).map(c => (
                  <option key={c} value={c}>{c}</option>
                ))}
              </Select>
            </Field>
          )}
          <Field label="Tax included" hint="Optional. Input tax you can reclaim.">
            <Input
              value={taxText}
              placeholder="0.00"
              inputMode="decimal"
              onInput={e => setTaxText((e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        <div class="grid sm:grid-cols-2 gap-3">
          <Field label="Category" required>
            <Select value={form.category} onChange={v => set('category', v)}>
              {categories.map(c => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Vendor">
            <Input
              value={form.vendor}
              placeholder="Figma"
              onInput={e => set('vendor', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        <Field label="Description">
          <TextArea
            rows={2}
            value={form.description}
            placeholder="Organization plan, annual renewal"
            onInput={e => set('description', (e.currentTarget as HTMLTextAreaElement).value)}
          />
        </Field>

        <div class="grid sm:grid-cols-3 gap-3">
          <Field label="Client" hint="Optional. For billable costs.">
            <Select value={form.clientId} onChange={v => set('clientId', v)}>
              <option value="">None</option>
              {state.clients.map(c => (
                <option key={c.id} value={c.id}>
                  {c.company || c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Charge to project" hint="Makes this cost count toward the job's margin.">
            <Select value={form.projectId} onChange={v => set('projectId', v)}>
              <option value="">Overhead (no project)</option>
              {state.projects.map(pr => (
                <option key={pr.id} value={pr.id}>
                  {pr.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Payment method">
            <Select value={form.method} onChange={v => set('method', v)}>
              <option value="">None</option>
              <option value="card">Card</option>
              <option value="bank">Bank transfer</option>
              <option value="cash">Cash</option>
              <option value="direct debit">Direct debit</option>
            </Select>
          </Field>
          <Field label="Reference">
            <Input
              value={form.reference}
              placeholder="Receipt no."
              onInput={e => set('reference', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        <div class="flex flex-wrap gap-4 bg-paper-sunk/50 border border-hairline rounded-sm px-3 py-2">
          {(
            [
              ['deductible', 'Deductible'],
              ['billable', 'Billable to client'],
              ['recurring', 'Recurring'],
            ] as const
          ).map(([key, label]) => (
            <label key={key} class="flex items-center gap-2 text-sm text-ink-light cursor-pointer">
              <input
                type="checkbox"
                checked={form[key]}
                onChange={e => set(key, (e.currentTarget as HTMLInputElement).checked)}
                class="accent-seal"
              />
              {label}
            </label>
          ))}
        </div>

        {form.recurring && (
          <Field label="Repeats every" hint="Used to work out the true monthly cost.">
            <Select value={form.recurEvery} onChange={v => set('recurEvery', v)}>
              <option value="month">Month</option>
              <option value="quarter">Quarter</option>
              <option value="year">Year</option>
            </Select>
          </Field>
        )}

        {error && (
          <div class="text-xs text-cinnabar bg-cinnabar/8 border border-cinnabar/20 rounded-sm px-2.5 py-2">
            {error}
          </div>
        )}
      </form>
    </Modal>
  );
}
