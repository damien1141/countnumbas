// Projects: fixed-price client work, billed in halves. Each project row shows
// how much of the fee has been invoiced and collected, with one-click deposit
// and balance billing — the core workflow of the agency's cash cycle.

import { useMemo, useState } from 'preact/hooks';
import {
  Briefcase,
  CheckCircle2,
  CircleDollarSign,
  Pencil,
  Plus,
  Search,
  Trash2,
} from 'lucide-preact';

import {
  billProject,
  createProject,
  deleteProject,
  updateProject,
  type ProjectInput,
} from '../api';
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
  Progress,
  Select,
  Td,
  TextArea,
  statusTone,
  toast,
} from '../components/ui';
import { centsToInput, day, money, parseMoney, titleOf } from '../format';
import type { AppState, ProjectView } from '../types';

const STATUSES = ['lead', 'active', 'completed', 'cancelled'] as const;

export function ProjectsPage({
  state,
  onChanged,
}: {
  state: AppState;
  onChanged: () => Promise<void>;
}) {
  const cur = state.settings.currency;
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<'all' | (typeof STATUSES)[number]>('all');
  const [editing, setEditing] = useState<ProjectView | 'new' | null>(null);
  const [deleting, setDeleting] = useState<ProjectView | null>(null);
  const [billing, setBilling] = useState<string | null>(null);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return state.projects.filter(p => {
      if (filter !== 'all' && p.status !== filter) return false;
      if (!q) return true;
      return [p.name, p.description, clientName(state, p.clientId)]
        .join(' ')
        .toLowerCase()
        .includes(q);
    });
  }, [state, query, filter]);

  const totals = useMemo(() => {
    const active = state.projects.filter(p => p.status === 'active');
    const value = active.reduce((a, p) => a + p.priceCents, 0);
    const billed = state.projects.reduce((a, p) => a + p.billedCents, 0);
    return { value, billed, count: active.length };
  }, [state.projects]);

  const doBill = async (p: ProjectView, part: 'deposit' | 'final') => {
    setBilling(p.id);
    try {
      const inv = (await billProject(p.id, part)) as { number: string };
      toast('success', `${part === 'deposit' ? 'Deposit' : 'Balance'} invoiced as ${inv.number}`);
      await onChanged();
    } catch (e) {
      toast('error', e instanceof Error ? e.message : 'could not raise the invoice');
    } finally {
      setBilling(null);
    }
  };

  return (
    <div>
      <PageHeader
        title="Projects"
        subtitle={`${totals.count} active · ${money(totals.value, cur)} in flight · ${money(totals.billed, cur)} billed to date`}
        actions={
          <Button
            variant="primary"
            size="sm"
            onClick={() => setEditing('new')}
            disabled={state.clients.length === 0}
            title={state.clients.length === 0 ? 'Add a client first' : undefined}
          >
            <Plus size={14} />
            New project
          </Button>
        }
      />

      <Card padded={false}>
        <div class="flex items-center gap-2 px-3 py-2.5 border-b border-hairline flex-wrap">
          <Search size={14} class="text-ink-muted shrink-0" />
          <input
            value={query}
            onInput={e => setQuery((e.currentTarget as HTMLInputElement).value)}
            placeholder="Search projects…"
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
            icon={<Briefcase size={32} />}
            title={query || filter !== 'all' ? 'No projects match' : 'No projects yet'}
            action={
              !query &&
              filter === 'all' &&
              state.clients.length > 0 && (
                <Button variant="primary" onClick={() => setEditing('new')}>
                  Add a project
                </Button>
              )
            }
          >
            {!query &&
              filter === 'all' &&
              (state.clients.length === 0
                ? 'Add a client first, then a project.'
                : 'A project carries the price, and billing it raises the two halves as invoices.')}
          </Empty>
        ) : (
          <div class="divide-y divide-hairline/60">
            {filtered.map(p => {
              const half = Math.floor(p.priceCents / 2);
              const remainder = p.priceCents - half;
              const paidPct = p.priceCents > 0 ? (p.paidCents / p.priceCents) * 100 : 0;
              return (
                <div key={p.id} class="px-3 py-2.5 hover:bg-seal/3 transition-colors duration-fast">
                  <div class="flex items-start gap-3">
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-1.5 flex-wrap">
                        <span class="text-sm font-medium text-ink">{p.name}</span>
                        <Badge tone={statusTone(p.status)} dot>
                          {p.status}
                        </Badge>
                        {p.billedCents >= p.priceCents && p.priceCents > 0 && (
                          <Badge tone="moss">fully billed</Badge>
                        )}
                      </div>
                      <div class="text-[0.7rem] text-ink-muted mt-0.5">
                        {clientName(state, p.clientId)}
                        {p.description && ` · ${p.description}`}
                      </div>
                      <div class="mt-1.5 flex items-center gap-2">
                        <Progress
                          value={p.paidCents}
                          max={p.priceCents}
                          tone={paidPct >= 100 ? 'moss' : 'seal'}
                        />
                        <span class="text-[0.65rem] text-ink-muted tnum shrink-0 w-24 text-right">
                          {money(p.paidCents, cur)} collected
                        </span>
                      </div>
                    </div>

                    <div class="hidden md:block text-right shrink-0 w-28">
                      <div class="text-[0.6rem] uppercase tracking-wider text-ink-muted">Fee</div>
                      <div class="tnum text-sm font-semibold">{money(p.priceCents, cur)}</div>
                      <div class="text-[0.62rem] text-ink-muted tnum">
                        {money(half, cur)} × 2
                      </div>
                    </div>

                    <div class="hidden lg:block text-right shrink-0 w-32">
                      <div class="text-[0.6rem] uppercase tracking-wider text-ink-muted">
                        Contribution
                      </div>
                      <div
                        class={`tnum text-sm ${
                          p.billedCents === 0
                            ? 'text-ink-muted'
                            : p.profitCents < 0
                              ? 'text-cinnabar'
                              : 'text-moss'
                        }`}
                      >
                        {money(p.profitCents, cur)}
                      </div>
                      <div class="text-[0.62rem] text-ink-muted">
                        {p.billedCents > 0
                          ? `${p.marginPct.toFixed(0)}% · ${money(p.costCents, cur)} cost`
                          : 'not billed'}
                      </div>
                      {p.minutes > 0 && (
                        <div
                          class={`text-[0.62rem] ${
                            p.targetRateCents > 0 && p.effectiveRateCents < p.targetRateCents
                              ? 'text-cinnabar'
                              : 'text-ink-muted'
                          }`}
                        >
                          {money(p.effectiveRateCents, cur)}/h · {Math.round(p.minutes / 60)}h
                        </div>
                      )}
                    </div>

                    <div class="flex items-center gap-1 shrink-0">
                      <Button
                        size="sm"
                        variant={p.depositSent ? 'ghost' : 'primary'}
                        disabled={p.depositSent || billing === p.id}
                        onClick={() => doBill(p, 'deposit')}
                        title={
                          p.depositSent
                            ? 'Deposit already invoiced'
                            : `Invoice the ${money(half, cur)} deposit`
                        }
                      >
                        {p.depositSent ? '✓' : <CircleDollarSign size={12} />}
                        <span class="hidden sm:inline">Deposit</span>
                      </Button>
                      <Button
                        size="sm"
                        variant={p.finalSent ? 'ghost' : 'secondary'}
                        disabled={p.finalSent || billing === p.id}
                        onClick={() => doBill(p, 'final')}
                        title={
                          p.finalSent
                            ? 'Balance already invoiced'
                            : `Invoice the ${money(remainder, cur)} balance and mark complete`
                        }
                      >
                        {p.finalSent ? <CheckCircle2 size={12} /> : null}
                        <span class="hidden sm:inline">Balance</span>
                      </Button>
                      <IconButton title="Edit" tone="seal" onClick={() => setEditing(p)}>
                        <Pencil size={13} />
                      </IconButton>
                      <IconButton title="Delete" tone="danger" onClick={() => setDeleting(p)}>
                        <Trash2 size={13} />
                      </IconButton>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>

      {editing && (
        <ProjectEditor
          project={editing === 'new' ? null : editing}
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
          title={`Delete "${deleting.name}"?`}
          message={
            deleting.billedCents > 0
              ? 'This project has live invoices. Void or delete those first.'
              : 'The project is removed. Its price and dates go with it.'
          }
          confirmLabel="Delete project"
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            try {
              await deleteProject(deleting.id);
              toast('success', 'Project deleted');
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
  if (!c) return '—';
  return c.company || c.name;
}

function ProjectEditor({
  project,
  state,
  onClose,
  onSaved,
}: {
  project: ProjectView | null;
  state: AppState;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [form, setForm] = useState<ProjectInput>({
    clientId: project?.clientId ?? state.clients[0]?.id ?? '',
    name: project?.name ?? '',
    description: project?.description ?? '',
    priceCents: project?.priceCents ?? 0,
    rateCents: project?.rateCents ?? 0,
    status: project?.status ?? 'active',
    startDate: project?.startDate ?? state.today,
    endDate: project?.endDate ?? '',
    notes: project?.notes ?? '',
  });
  const [priceText, setPriceText] = useState(centsToInput(project?.priceCents ?? 0));
  const [rateText, setRateText] = useState(centsToInput(project?.rateCents ?? 0));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const cur = state.settings.currency;

  const set = <K extends keyof ProjectInput>(k: K, v: ProjectInput[K]) =>
    setForm(f => ({ ...f, [k]: v }));

  const half = Math.floor(form.priceCents / 2);
  const remainder = form.priceCents - half;

  const submit = async (e: Event) => {
    e.preventDefault();
    setError('');
    if (!form.name.trim()) {
      setError('Give the project a name.');
      return;
    }
    if (!form.clientId) {
      setError('Choose a client.');
      return;
    }
    setBusy(true);
    try {
      const payload = { ...form, priceCents: parseMoney(priceText) };
      if (project) await updateProject(project.id, payload);
      else await createProject(payload);
      toast('success', project ? 'Project updated' : 'Project added');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not save');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title={project ? 'Edit project' : 'New project'}
      subtitle="Fixed-price work, billed as a deposit and a balance."
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? 'Saving…' : project ? 'Save changes' : 'Add project'}
          </Button>
        </>
      }
    >
      <form onSubmit={submit} class="space-y-3">
        <div class="grid sm:grid-cols-2 gap-3">
          <Field label="Client" required>
            <Select value={form.clientId} onChange={v => set('clientId', v)}>
              {state.clients.map(c => (
                <option key={c.id} value={c.id}>
                  {c.company || c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Project name" required>
            <Input
              value={form.name}
              placeholder="Shopify storefront rebuild"
              onInput={e => set('name', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        <Field label="Description">
          <TextArea
            rows={2}
            value={form.description}
            placeholder="What the work covers. This appears on the invoice line."
            onInput={e => set('description', (e.currentTarget as HTMLTextAreaElement).value)}
          />
        </Field>

        <div class="grid sm:grid-cols-3 gap-3">
          <Field label={`Total fee (${cur})`} required>
            <Input
              value={priceText}
              placeholder="14500.00"
              inputMode="decimal"
              onInput={e => {
                const v = (e.currentTarget as HTMLInputElement).value;
                setPriceText(v);
                set('priceCents', parseMoney(v));
              }}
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
          <Field label="Start date">
            <Input
              type="date"
              value={form.startDate}
              onInput={e => set('startDate', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        {form.priceCents > 0 && (
          <div class="flex items-center gap-3 text-[0.72rem] bg-paper-sunk/60 border border-hairline rounded-sm px-3 py-2">
            <span class="text-ink-muted">Billing split:</span>
            <span class="tnum text-ink-light">
              deposit <strong class="text-seal">{money(half, cur)}</strong>
            </span>
            <span class="text-ink-muted">+</span>
            <span class="tnum text-ink-light">
              balance <strong class="text-seal">{money(remainder, cur)}</strong>
            </span>
          </div>
        )}

        <Field
          label={`Rate override (${cur}/h)`}
          hint="Optional. Blank uses the studio rate; set it for discount or premium work."
        >
          <Input
            value={rateText}
            placeholder="studio default"
            inputMode="decimal"
            onInput={e => {
              const v = (e.currentTarget as HTMLInputElement).value;
              setRateText(v);
              set('rateCents', parseMoney(v));
            }}
          />
        </Field>

        <Field label="End date" hint="Optional. Set automatically when the balance is invoiced.">
          <Input
            type="date"
            value={form.endDate}
            onInput={e => set('endDate', (e.currentTarget as HTMLInputElement).value)}
          />
        </Field>

        <Field label="Notes">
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
