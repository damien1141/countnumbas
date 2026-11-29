// Retainers: recurring monthly fees. The headline action is billing the month
// in one click, and the switch on each row turns a client's retainer on or off
// without deleting its history.

import { useMemo, useState } from 'preact/hooks';
import { PriceHistory } from '../components/PriceHistory';
import {
  CalendarPlus,
  CirclePlay,
  Pause,
  Pencil,
  Play,
  Plus,
  Repeat,
  Trash2,
} from 'lucide-preact';

import {
  createRetainer,
  deleteRetainer,
  runRetainers,
  toggleRetainer,
  updateRetainer,
  type RetainerInput,
} from '../api';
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
  Select,
  Stat,
  TextArea,
  toast,
} from '../components/ui';
import { centsToInput, day, money, monthLabel, parseMoney, thisMonth } from '../format';
import type { AppState, Page, RetainerView } from '../types';

export function RetainersPage({
  state,
  onChanged,
  onNavigate,
}: {
  state: AppState;
  onChanged: () => Promise<void>;
  onNavigate: (p: Page) => void;
}) {
  const cur = state.settings.currency;
  const [editing, setEditing] = useState<RetainerView | 'new' | null>(null);
  const [deleting, setDeleting] = useState<RetainerView | null>(null);
  const [period, setPeriod] = useState(thisMonth());
  const [busyId, setBusyId] = useState<string | null>(null);
  const [running, setRunning] = useState(false);

  const active = state.retainers.filter(r => r.active);
  const ended = state.retainers.filter(r => !r.active);
  const mrr = active.reduce((a, r) => a + r.amountCents, 0);

  const billedThisPeriod = useMemo(
    () =>
      state.invoices.filter(i => i.kind === 'retainer' && i.period === period && i.status !== 'void'),
    [state.invoices, period],
  );
  const billedIds = useMemo(() => new Set(billedThisPeriod.map(i => i.retainerId)), [billedThisPeriod]);

  // Retainers that a run would actually invoice for the chosen month.
  const pending = useMemo(
    () =>
      active.filter(r => {
        if (billedIds.has(r.id)) return false;
        if (r.startDate && r.startDate > `${period}-31`) return false;
        if (r.endedOn && r.endedOn < `${period}-01`) return false;
        return true;
      }),
    [active, billedIds, period],
  );

  const doRun = async () => {
    setRunning(true);
    try {
      const res = await runRetainers(period);
      if (res.count === 0) toast('info', `Nothing to bill for ${monthLabel(period)}`);
      else toast('success', `${res.count} invoice${res.count === 1 ? '' : 's'} raised for ${monthLabel(period)}`);
      await onChanged();
    } catch (e) {
      toast('error', e instanceof Error ? e.message : 'could not run billing');
    } finally {
      setRunning(false);
    }
  };

  const doToggle = async (r: RetainerView) => {
    setBusyId(r.id);
    try {
      await toggleRetainer(r.id);
      toast('success', r.active ? `${r.name} ended` : `${r.name} resumed`);
      await onChanged();
    } catch (e) {
      toast('error', e instanceof Error ? e.message : 'could not update');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div>
      <PageHeader
        title="Retainers"
        subtitle="Recurring monthly revenue. Bill the month in one click, switch a client off any time."
        actions={
          <>
            <Button
              variant="primary"
              size="sm"
              onClick={doRun}
              disabled={running || pending.length === 0 || state.clients.length === 0}
              title={
                pending.length === 0
                  ? `Already billed for ${monthLabel(period)}`
                  : `Invoice ${pending.length} retainer${pending.length === 1 ? '' : 's'}`
              }
            >
              <CirclePlay size={14} />
              {running ? 'Billing…' : `Bill ${monthLabel(period)}`}
            </Button>
            <Button size="sm" onClick={() => setEditing('new')} disabled={state.clients.length === 0}>
              <Plus size={14} />
              New retainer
            </Button>
          </>
        }
      />

      <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-4">
        <Stat label="Monthly recurring" value={money(mrr, cur)} tone="moss" icon={<Repeat size={14} />} />
        <Stat label="Annualised" value={money(mrr * 12, cur)} tone="moss" />
        <Stat label="Active retainers" value={String(active.length)} />
        <Stat
          label={`Billed ${monthLabel(period)}`}
          value={String(billedThisPeriod.length)}
          hint={pending.length > 0 ? `${pending.length} still to bill` : 'all billed'}
          tone={pending.length > 0 ? 'seal' : 'moss'}
        />
      </div>

      <Card padded={false} class="mb-4">
        <div class="flex items-center justify-between gap-3 px-3 py-2.5 border-b border-hairline flex-wrap">
          <CardTitle icon={<CalendarPlus size={13} />} class="!mb-0">
            Billing month
          </CardTitle>
          <div class="flex items-center gap-2">
            <Input
              type="month"
              value={period}
              class="!w-40 !py-1"
              onInput={e => setPeriod((e.currentTarget as HTMLInputElement).value)}
            />
          </div>
        </div>
        {pending.length === 0 ? (
          <div class="px-3 py-2.5 text-[0.72rem] text-ink-muted">
            {active.length === 0
              ? 'No active retainers to bill.'
              : `Every active retainer already has an invoice for ${monthLabel(period)}.`}
          </div>
        ) : (
          <div class="px-3 py-2.5 text-[0.72rem] text-ink-light flex items-center gap-1.5 flex-wrap">
            <span class="text-ink-muted">Will invoice:</span>
            {pending.map(r => (
              <span key={r.id} class="px-1.5 py-0.5 rounded-xs bg-seal/8 border border-seal/20 text-seal">
                {r.clientName} · {money(r.amountCents, cur)}
              </span>
            ))}
          </div>
        )}
      </Card>

      <Card padded={false}>
        {state.retainers.length === 0 ? (
          <Empty
            icon={<Repeat size={32} />}
            title="No retainers yet"
            action={
              state.clients.length > 0 && (
                <Button variant="primary" onClick={() => setEditing('new')}>
                  Add a retainer
                </Button>
              )
            }
          >
            {state.clients.length === 0
              ? 'Add a client first.'
              : 'A retainer is a recurring fee: hosting, care plans, SEO. It bills monthly until you switch it off.'}
          </Empty>
        ) : (
          <>
            <div class="px-3 py-2 border-b border-hairline text-[0.62rem] uppercase tracking-wider text-ink-muted flex items-center justify-between">
              <span>Active</span>
              <span>{money(mrr, cur)} / month</span>
            </div>
            <div class="divide-y divide-hairline/60">
              {active.map(r => (
                <RetainerRow
                  key={r.id}
                  r={r}
                  cur={cur}
                  billed={billedIds.has(r.id)}
                  period={period}
                  busy={busyId === r.id}
                  onToggle={() => doToggle(r)}
                  onEdit={() => setEditing(r)}
                  onDelete={() => setDeleting(r)}
                />
              ))}
              {active.length === 0 && (
                <div class="px-3 py-3 text-[0.72rem] text-ink-muted">
                  No active retainers.{' '}
                  {ended.length > 0 && 'Resume one below, or add a new retainer.'}
                </div>
              )}
            </div>

            {ended.length > 0 && (
              <>
                <div class="px-3 py-2 border-t border-hairline text-[0.62rem] uppercase tracking-wider text-ink-muted">
                  Ended ({ended.length})
                </div>
                <div class="divide-y divide-hairline/60">
                  {ended.map(r => (
                    <RetainerRow
                      key={r.id}
                      r={r}
                      cur={cur}
                      billed={billedIds.has(r.id)}
                      period={period}
                      busy={busyId === r.id}
                      onToggle={() => doToggle(r)}
                      onEdit={() => setEditing(r)}
                      onDelete={() => setDeleting(r)}
                    />
                  ))}
                </div>
              </>
            )}
          </>
        )}
      </Card>

      {editing && (
        <RetainerEditor
          retainer={editing === 'new' ? null : editing}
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
          message="Invoiced months stay on the books. Prefer switching it off to keep the schedule complete."
          confirmLabel="Delete retainer"
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            try {
              await deleteRetainer(deleting.id);
              toast('success', 'Retainer deleted');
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

function RetainerRow({
  r,
  cur,
  billed,
  period,
  busy,
  onToggle,
  onEdit,
  onDelete,
}: {
  r: RetainerView;
  cur: string;
  billed: boolean;
  period: string;
  busy: boolean;
  onToggle: () => void;
  onEdit: () => void;
  onDelete: () => void;
}) {
  return (
    <div
      class={`px-3 py-2.5 transition-colors duration-fast border-b border-hairline/40 last:border-0 ${
        r.active ? 'hover:bg-seal/3' : 'opacity-70 hover:bg-ink/3'
      }`}
    >
      <div class="flex items-center gap-3">
      <div class="min-w-0 flex-1">
        <div class="flex items-center gap-1.5 flex-wrap">
          <span class="text-sm font-medium text-ink truncate">{r.clientName}</span>
          {r.active ? (
            <Badge tone="moss" dot>
              active
            </Badge>
          ) : (
            <Badge tone="neutral">ended {r.endedOn ? day(r.endedOn) : ''}</Badge>
          )}
          {billed && <Badge tone="seal">{monthLabel(period)} billed</Badge>}
        </div>
        <div class="text-[0.7rem] text-ink-muted truncate">
          {r.name} · bills on day {r.billDay}
          {r.startDate && ` · from ${day(r.startDate)}`}
        </div>
      </div>

      <div class="text-right shrink-0">
        <div class={`tnum text-sm font-semibold ${r.active ? 'text-moss' : 'text-ink-muted'}`}>
          {money(r.amountCents, cur)}
        </div>
        <div class="text-[0.62rem] text-ink-muted">per month</div>
      </div>

      <div class="flex items-center gap-0.5 shrink-0">
        <Button
          size="sm"
          variant={r.active ? 'secondary' : 'moss'}
          disabled={busy}
          onClick={onToggle}
          title={r.active ? 'Switch this retainer off' : 'Resume this retainer'}
        >
          {r.active ? <Pause size={12} /> : <Play size={12} />}
          <span class="hidden sm:inline">{r.active ? 'Pause' : 'Resume'}</span>
        </Button>
        <IconButton title="Edit" tone="seal" onClick={onEdit}>
          <Pencil size={13} />
        </IconButton>
        <IconButton title="Delete" tone="danger" onClick={onDelete}>
          <Trash2 size={13} />
        </IconButton>
      </div>
      </div>
      <PriceHistory collection="retainers" id={r.id} points={r.priceHistory} currency={cur} />
    </div>
  );
}

function RetainerEditor({
  retainer,
  state,
  onClose,
  onSaved,
}: {
  retainer: RetainerView | null;
  state: AppState;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const cur = state.settings.currency;
  const [form, setForm] = useState<RetainerInput>({
    clientId: retainer?.clientId ?? state.clients[0]?.id ?? '',
    name: retainer?.name ?? '',
    amountCents: retainer?.amountCents ?? 0,
    active: retainer?.active ?? true,
    startDate: retainer?.startDate ?? state.today,
    endedOn: retainer?.endedOn ?? '',
    billDay: retainer?.billDay ?? 1,
    notes: retainer?.notes ?? '',
  });
  const [amountText, setAmountText] = useState(centsToInput(retainer?.amountCents ?? 0));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const set = <K extends keyof RetainerInput>(k: K, v: RetainerInput[K]) =>
    setForm(f => ({ ...f, [k]: v }));

  const submit = async (e: Event) => {
    e.preventDefault();
    setError('');
    if (!form.name.trim()) {
      setError('Give the retainer a name.');
      return;
    }
    const amount = parseMoney(amountText);
    if (amount <= 0) {
      setError('The monthly amount must be greater than zero.');
      return;
    }
    setBusy(true);
    try {
      const payload = { ...form, amountCents: amount };
      if (retainer) await updateRetainer(retainer.id, payload);
      else await createRetainer(payload);
      toast('success', retainer ? 'Retainer updated' : 'Retainer added');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not save');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title={retainer ? 'Edit retainer' : 'New retainer'}
      subtitle="A recurring monthly fee for one client."
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? 'Saving…' : retainer ? 'Save changes' : 'Add retainer'}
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
          <Field label="Retainer name" required>
            <Input
              value={form.name}
              placeholder="Site care & SEO"
              onInput={e => set('name', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        <div class="grid sm:grid-cols-3 gap-3">
          <Field label={`Monthly amount (${cur})`} required>
            <Input
              value={amountText}
              placeholder="850.00"
              inputMode="decimal"
              onInput={e => setAmountText((e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Bills on day" hint="1–28, to keep every month valid.">
            <Input
              type="number"
              min={1}
              max={28}
              value={String(form.billDay)}
              onInput={e =>
                set('billDay', Number((e.currentTarget as HTMLInputElement).value) || 1)
              }
            />
          </Field>
          <Field label="Started">
            <Input
              type="date"
              value={form.startDate}
              onInput={e => set('startDate', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        <div class="flex items-center justify-between gap-3 bg-paper-sunk/50 border border-hairline rounded-sm px-3 py-2">
          <div>
            <div class="text-sm text-ink-light">Active</div>
            <div class="text-[0.68rem] text-ink-muted">
              {form.active
                ? 'Billed every month until you switch it off.'
                : 'Not billed. Turning it off stamps today as the end date.'}
            </div>
          </div>
          <Button
            size="sm"
            variant={form.active ? 'secondary' : 'moss'}
            onClick={() => set('active', !form.active)}
          >
            {form.active ? <Pause size={12} /> : <Play size={12} />}
            {form.active ? 'Switch off' : 'Switch on'}
          </Button>
        </div>

        <Field label="Notes">
          <TextArea
            rows={2}
            value={form.notes}
            placeholder="What the retainer covers, review cadence, anything to remember."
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
