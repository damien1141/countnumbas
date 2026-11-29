// Invoices: the ledger of billing documents. Status changes are one click,
// and each row links straight to a server-rendered PDF so what gets sent is
// exactly what the books say.

import { useEffect, useMemo, useState } from 'preact/hooks';
import {
  Check,
  Download,
  ExternalLink,
  FileText,
  Pencil,
  Plus,
  Search,
  Send,
  Trash2,
  XCircle,
} from 'lucide-preact';

import {
  createInvoice,
  deleteInvoice,
  setInvoiceStatus,
  updateInvoice,
  type InvoiceInput,
} from '../api';
import { reportURL } from '../api';
import {
  Badge,
  Button,
  Card,
  ConfirmModal,
  Empty,
  Field,
  IconButton,
  Input,
  Modal,
  PageHeader,
  Select,
  Stat,
  TextArea,
  statusTone,
  toast,
} from '../components/ui';
import { centsToInput, day, money, monthLabel, parseMoney, titleOf } from '../format';
import type { AppState, InvoiceView, Page } from '../types';

const KINDS = ['deposit', 'final', 'retainer', 'other'] as const;
const STATUSES = ['draft', 'sent', 'paid', 'void'] as const;

export function InvoicesPage({
  state,
  onChanged,
  onNavigate,
  focusId,
}: {
  state: AppState;
  onChanged: () => Promise<void>;
  onNavigate: (p: Page) => void;
  // focusId deep-links one invoice, e.g. from a dashboard client row.
  focusId?: string;
}) {
  const cur = state.settings.currency;
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<'all' | (typeof STATUSES)[number]>('all');
  const [editing, setEditing] = useState<InvoiceView | 'new' | null>(null);
  const [deleting, setDeleting] = useState<InvoiceView | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  // Deep link: when the dashboard sends us here with an invoice id, open that
  // invoice. Runs once per id so closing the editor does not reopen it.
  useEffect(() => {
    if (!focusId) return;
    const target = state.invoices.find(i => i.id === focusId);
    if (target) setEditing(target);
  }, [focusId]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return state.invoices.filter(i => {
      if (filter !== 'all' && i.status !== filter) return false;
      if (!q) return true;
      return [i.number, i.clientName, i.description].join(' ').toLowerCase().includes(q);
    });
  }, [state.invoices, query, filter]);

  const stats = useMemo(() => {
    let paid = 0;
    let outstanding = 0;
    let overdue = 0;
    for (const i of state.invoices) {
      if (i.status === 'paid') paid += i.totalCents;
      else if (i.status === 'sent') {
        outstanding += i.totalCents;
        if (i.overdue) overdue += i.totalCents;
      }
    }
    return { paid, outstanding, overdue };
  }, [state.invoices]);

  const setStatus = async (inv: InvoiceView, status: string) => {
    setBusyId(inv.id);
    try {
      await setInvoiceStatus(inv.id, status);
      toast('success', `${inv.number} marked ${status}`);
      await onChanged();
    } catch (e) {
      toast('error', e instanceof Error ? e.message : 'could not update status');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div>
      <PageHeader
        title="Invoices"
        subtitle="Every billing document, with a PDF that matches the books exactly."
        actions={
          <Button variant="primary" size="sm" onClick={() => setEditing('new')} disabled={state.clients.length === 0}>
            <Plus size={14} />
            New invoice
          </Button>
        }
      />

      <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-4">
        <Stat label="Collected" value={money(stats.paid, cur)} tone="moss" />
        <Stat label="Outstanding" value={money(stats.outstanding, cur)} tone="seal" />
        <Stat
          label="Overdue"
          value={money(stats.overdue, cur)}
          tone={stats.overdue > 0 ? 'cinnabar' : 'ink'}
        />
        <Stat label="Invoices" value={String(state.invoices.length)} />
      </div>

      <Card padded={false}>
        <div class="flex items-center gap-2 px-3 py-2.5 border-b border-hairline flex-wrap">
          <Search size={14} class="text-ink-muted shrink-0" />
          <input
            value={query}
            onInput={e => setQuery((e.currentTarget as HTMLInputElement).value)}
            placeholder="Search by number, client, description…"
            class="flex-1 min-w-[8rem] bg-transparent text-sm outline-none placeholder:text-ink-muted/60"
          />
          <div class="flex items-center gap-1">
            {(['all', ...STATUSES] as const).map(s => (
              <button
                key={s}
                onClick={() => setFilter(s)}
                class={`px-2 py-0.5 rounded-sm text-[0.68rem] transition-colors duration-fast ${
                  filter === s
                    ? 'bg-seal/12 text-seal font-medium'
                    : 'text-ink-muted hover:text-ink hover:bg-ink/5'
                }`}
              >
                {s === 'all' ? 'All' : titleOf(s)}
              </button>
            ))}
          </div>
        </div>

        {filtered.length === 0 ? (
          <Empty
            icon={<FileText size={32} />}
            title={query || filter !== 'all' ? 'No invoices match' : 'No invoices yet'}
            action={
              !query &&
              filter === 'all' &&
              state.clients.length > 0 && (
                <Button variant="primary" onClick={() => setEditing('new')}>
                  Create an invoice
                </Button>
              )
            }
          >
            {!query && filter === 'all' && (
              <>
                Bill a project deposit from the Projects page, run a month of retainers, or write one
                by hand.{' '}
                <button class="text-seal hover:underline" onClick={() => onNavigate('projects')}>
                  Go to projects
                </button>
              </>
            )}
          </Empty>
        ) : (
          <div class="divide-y divide-hairline/60">
            {filtered.map(inv => (
              <div
                key={inv.id}
                class="flex items-center gap-3 px-3 py-2.5 hover:bg-seal/3 transition-colors duration-fast"
              >
                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-1.5 flex-wrap">
                    <span class="font-mono text-[0.72rem] text-ink-muted">{inv.number}</span>
                    <Badge tone={statusTone(inv.overdue ? 'overdue' : inv.status)} dot>
                      {inv.overdue ? 'overdue' : inv.status}
                    </Badge>
                    <Badge tone="neutral">{titleOf(inv.kind)}</Badge>
                    {inv.period && <span class="text-[0.65rem] text-ink-muted">{monthLabel(inv.period)}</span>}
                  </div>
                  <div class="text-sm text-ink-light truncate">{inv.clientName}</div>
                  <div class="text-[0.68rem] text-ink-muted truncate">
                    {inv.description}
                    {inv.projectName && ` · ${inv.projectName}`}
                  </div>
                </div>

                <div class="hidden sm:block text-right shrink-0 w-24">
                  <div class="text-[0.6rem] uppercase tracking-wider text-ink-muted">Issued</div>
                  <div class="text-[0.72rem] text-ink-light">{day(inv.issuedOn)}</div>
                  {inv.status === 'sent' && (
                    <div class="text-[0.62rem] text-ink-muted">due {day(inv.dueOn)}</div>
                  )}
                  {inv.status === 'paid' && inv.paidOn && (
                    <div class="text-[0.62rem] text-moss">paid {day(inv.paidOn)}</div>
                  )}
                </div>

                <div class="text-right shrink-0 w-24">
                  <div class="tnum text-sm font-semibold">{money(inv.totalCents, cur)}</div>
                  {inv.taxCents > 0 && (
                    <div class="text-[0.62rem] text-ink-muted tnum">
                      {money(inv.amountCents, cur)} + tax
                    </div>
                  )}
                </div>

                <div class="flex items-center gap-0.5 shrink-0">
                  {inv.status !== 'paid' && inv.status !== 'void' && (
                    <IconButton
                      title="Mark paid"
                      tone="moss"
                      disabled={busyId === inv.id}
                      onClick={() => setStatus(inv, 'paid')}
                    >
                      <Check size={13} />
                    </IconButton>
                  )}
                  {inv.status === 'draft' && (
                    <IconButton
                      title="Mark sent"
                      tone="seal"
                      disabled={busyId === inv.id}
                      onClick={() => setStatus(inv, 'sent')}
                    >
                      <Send size={13} />
                    </IconButton>
                  )}
                  <a
                    href={reportURL('invoice', { invoice: inv.id })}
                    target="_blank"
                    rel="noopener noreferrer"
                    title="Open PDF"
                    class="p-1.5 rounded-sm text-ink-muted hover:text-seal hover:bg-seal/8 transition-all duration-fast"
                  >
                    <ExternalLink size={13} />
                  </a>
                  <IconButton title="Edit" tone="seal" onClick={() => setEditing(inv)}>
                    <Pencil size={13} />
                  </IconButton>
                  <IconButton title="Delete" tone="danger" onClick={() => setDeleting(inv)}>
                    <Trash2 size={13} />
                  </IconButton>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      {editing && (
        <InvoiceEditor
          invoice={editing === 'new' ? null : editing}
          state={state}
          onClose={() => setEditing(null)}
          onSaved={async () => {
            setEditing(null);
            await onChanged();
          }}
        />
      )}

      {deleting && (
        <ConfirmModal
          title={`Delete ${deleting.number}?`}
          message="The invoice is removed from the books. The numbering counter does not rewind, so later invoices keep their numbers."
          confirmLabel="Delete invoice"
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            try {
              await deleteInvoice(deleting.id);
              toast('success', 'Invoice deleted');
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

function InvoiceEditor({
  invoice,
  state,
  onClose,
  onSaved,
}: {
  invoice: InvoiceView | null;
  state: AppState;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const cur = state.settings.currency;
  const [form, setForm] = useState<InvoiceInput>({
    clientId: invoice?.clientId ?? state.clients[0]?.id ?? '',
    projectId: invoice?.projectId ?? '',
    retainerId: invoice?.retainerId ?? '',
    kind: invoice?.kind ?? 'other',
    period: invoice?.period ?? '',
    description: invoice?.description ?? '',
    amountCents: invoice?.amountCents ?? 0,
    taxCents: invoice ? invoice.taxCents : null,
    status: invoice?.status ?? 'sent',
    issuedOn: invoice?.issuedOn ?? state.today,
    dueOn: invoice?.dueOn ?? '',
    paidOn: invoice?.paidOn ?? '',
    method: invoice?.method ?? '',
    notes: invoice?.notes ?? '',
  });
  const [amountText, setAmountText] = useState(centsToInput(invoice?.amountCents ?? 0));
  const [autoTax, setAutoTax] = useState(!invoice);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const set = <K extends keyof InvoiceInput>(k: K, v: InvoiceInput[K]) =>
    setForm(f => ({ ...f, [k]: v }));

  // The previewed total mirrors what the server will compute, so the number on
  // screen is never a surprise once it is saved.
  const amount = parseMoney(amountText);
  const tax = autoTax ? Math.round((amount * state.settings.taxRatePct) / 100) : (form.taxCents ?? 0);

  const clientProjects = state.projects.filter(p => p.clientId === form.clientId);
  const clientRetainers = state.retainers.filter(r => r.clientId === form.clientId);

  const submit = async (e: Event) => {
    e.preventDefault();
    setError('');
    if (!form.clientId) {
      setError('Choose a client.');
      return;
    }
    if (amount <= 0) {
      setError('The amount must be greater than zero.');
      return;
    }
    setBusy(true);
    try {
      const payload: InvoiceInput = {
        ...form,
        amountCents: amount,
        taxCents: autoTax ? null : (form.taxCents ?? 0),
        description: form.description.trim() || titleOf(form.kind),
      };
      if (invoice) await updateInvoice(invoice.id, payload);
      else await createInvoice(payload);
      toast('success', invoice ? 'Invoice updated' : 'Invoice created');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not save');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title={invoice ? `Edit ${invoice.number}` : 'New invoice'}
      subtitle="Write an invoice by hand. Projects and retainers bill themselves."
      onClose={onClose}
      size="lg"
      footer={
        <>
          {invoice && (
            <a
              href={reportURL('invoice', { invoice: invoice.id })}
              target="_blank"
              rel="noopener noreferrer"
              class="mr-auto inline-flex items-center gap-1.5 text-xs text-seal hover:underline"
            >
              <Download size={13} /> Open PDF
            </a>
          )}
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? 'Saving…' : invoice ? 'Save changes' : 'Create invoice'}
          </Button>
        </>
      }
    >
      <form onSubmit={submit} class="space-y-3">
        <div class="grid sm:grid-cols-2 gap-3">
          <Field label="Client" required>
            <Select
              value={form.clientId}
              onChange={v => {
                set('clientId', v);
                // A project or retainer from another client would be nonsense,
                // so clear the link when the client changes.
                set('projectId', '');
                set('retainerId', '');
              }}
            >
              {state.clients.map(c => (
                <option key={c.id} value={c.id}>
                  {c.company || c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Kind">
            <Select value={form.kind} onChange={v => set('kind', v)}>
              {KINDS.map(k => (
                <option key={k} value={k}>
                  {k === 'deposit' ? 'Project deposit' : k === 'final' ? 'Project balance' : titleOf(k)}
                </option>
              ))}
            </Select>
          </Field>
        </div>

        <div class="grid sm:grid-cols-2 gap-3">
          <Field label="Linked project" hint="Optional. Ties revenue to the work.">
            <Select value={form.projectId} onChange={v => set('projectId', v)}>
              <option value="">None</option>
              {clientProjects.map(p => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Linked retainer" hint="Optional. For retainer months.">
            <Select value={form.retainerId} onChange={v => set('retainerId', v)}>
              <option value="">None</option>
              {clientRetainers.map(r => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </Select>
          </Field>
        </div>

        <Field label="Description" hint="Prints as the invoice line.">
          <TextArea
            rows={2}
            value={form.description}
            placeholder="Site care & SEO, Mar 2026"
            onInput={e => set('description', (e.currentTarget as HTMLTextAreaElement).value)}
          />
        </Field>

        <div class="grid sm:grid-cols-3 gap-3">
          <Field label={`Amount (${cur})`} required>
            <Input
              value={amountText}
              placeholder="1850.00"
              inputMode="decimal"
              onInput={e => setAmountText((e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Retainer period" hint="YYYY-MM, for retainer invoices.">
            <Input
              type="month"
              value={form.period}
              onInput={e => set('period', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Status">
            <Select value={form.status} onChange={v => set('status', v)}>
              {STATUSES.map(s => (
                <option key={s} value={s}>
                  {titleOf(s)}
                </option>
              ))}
            </Select>
          </Field>
        </div>

        <div class="bg-paper-sunk/60 border border-hairline rounded-sm px-3 py-2 space-y-1.5">
          <label class="flex items-center gap-2 text-sm text-ink-light cursor-pointer">
            <input
              type="checkbox"
              checked={autoTax}
              onChange={e => setAutoTax((e.currentTarget as HTMLInputElement).checked)}
              class="accent-seal"
            />
            Apply sales tax at {state.settings.taxRatePct}%
          </label>
          {!autoTax && (
            <Field label={`Tax amount (${cur})`}>
              <Input
                value={centsToInput(form.taxCents ?? 0)}
                inputMode="decimal"
                onInput={e => set('taxCents', parseMoney((e.currentTarget as HTMLInputElement).value))}
              />
            </Field>
          )}
          <div class="flex items-center justify-between text-sm pt-1 border-t border-hairline/60">
            <span class="text-ink-muted">
              {money(amount, cur)} + {money(tax, cur)} tax
            </span>
            <span class="tnum font-semibold">{money(amount + tax, cur)} total</span>
          </div>
        </div>

        <div class="grid sm:grid-cols-3 gap-3">
          <Field label="Issued">
            <Input
              type="date"
              value={form.issuedOn}
              onInput={e => set('issuedOn', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field
            label="Due"
            hint={`Default: ${state.settings.paymentTermsDays} days after issue.`}
          >
            <Input
              type="date"
              value={form.dueOn}
              onInput={e => set('dueOn', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          {form.status === 'paid' && (
            <Field label="Paid on">
              <Input
                type="date"
                value={form.paidOn}
                onInput={e => set('paidOn', (e.currentTarget as HTMLInputElement).value)}
              />
            </Field>
          )}
        </div>

        <Field label="Notes" hint="Appears on the invoice PDF.">
          <TextArea
            rows={2}
            value={form.notes}
            onInput={e => set('notes', (e.currentTarget as HTMLTextAreaElement).value)}
          />
        </Field>

        {error && (
          <div class="text-xs text-cinnabar bg-cinnabar/8 border border-cinnabar/20 rounded-sm px-2.5 py-2">
            {error}
          </div>
        )}
      </form>
    </Modal>
  );
}
