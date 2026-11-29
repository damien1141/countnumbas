// Time: the hours that make "what did this job actually pay per hour?" answerable.
//
// Logging time is deliberately one field plus a project — the moment it feels
// like a timesheet people stop doing it, and an unlogged project silently reads
// as infinitely profitable.

import { useMemo, useState } from 'preact/hooks';
import { Clock, Pencil, Plus, Search, Timer, Trash2 } from 'lucide-preact';

import { createTime, deleteTime, updateTime, type TimeInput } from '../api';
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
import { day, money, thisMonth } from '../format';
import type { AppState, TimeEntry } from '../types';

// minutesToText renders 90 as "1h 30m" — the format a person actually reads.
function minutesToText(m: number): string {
  if (m <= 0) return '—';
  const h = Math.floor(m / 60);
  const rem = m % 60;
  if (h === 0) return `${rem}m`;
  if (rem === 0) return `${h}h`;
  return `${h}h ${rem}m`;
}

export function TimePage({
  state,
  onChanged,
}: {
  state: AppState;
  onChanged: () => Promise<void>;
}) {
  const cur = state.settings.currency;
  const [query, setQuery] = useState('');
  const [projectFilter, setProjectFilter] = useState('all');
  const [editing, setEditing] = useState<TimeEntry | 'new' | null>(null);
  const [deleting, setDeleting] = useState<TimeEntry | null>(null);

  const month = thisMonth();

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return state.time.filter(t => {
      if (projectFilter !== 'all' && t.projectId !== projectFilter) return false;
      if (!q) return true;
      return [t.note, projectName(state, t.projectId)].join(' ').toLowerCase().includes(q);
    });
  }, [state, query, projectFilter]);

  const totals = useMemo(() => {
    let monthMin = 0;
    let allMin = 0;
    for (const t of state.time) {
      allMin += t.minutes;
      if (t.date.startsWith(month)) monthMin += t.minutes;
    }
    // Blended realised rate across the whole book, from projects that have time.
    let rev = 0;
    let mins = 0;
    for (const p of state.projects) {
      if (p.minutes > 0) {
        rev += p.billedCents;
        mins += p.minutes;
      }
    }
    const blended = mins > 0 ? Math.round((rev * 60) / mins) : 0;
    return { monthMin, allMin, blended };
  }, [state.time, state.projects, month]);

  return (
    <div>
      <PageHeader
        title="Time"
        subtitle="Hours logged against projects. This is what turns a fee into a rate."
        actions={
          <Button
            variant="primary"
            size="sm"
            onClick={() => setEditing('new')}
            disabled={state.projects.length === 0}
            title={state.projects.length === 0 ? 'Add a project first' : undefined}
          >
            <Plus size={14} />
            Log time
          </Button>
        }
      />

      <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-4">
        <Stat label="This month" value={minutesToText(totals.monthMin)} icon={<Clock size={14} />} />
        <Stat label="All logged" value={minutesToText(totals.allMin)} />
        <Stat
          label="Blended rate"
          value={totals.blended > 0 ? money(totals.blended, cur) : '—'}
          hint={
            state.settings.hourlyRateCents > 0
              ? `target ${money(state.settings.hourlyRateCents, cur)}`
              : 'no target set'
          }
          tone={
            state.settings.hourlyRateCents > 0 && totals.blended > 0
              ? totals.blended < state.settings.hourlyRateCents
                ? 'cinnabar'
                : 'moss'
              : 'ink'
          }
        />
        <Stat label="Entries" value={String(state.time.length)} />
      </div>

      <Card padded={false}>
        <div class="flex items-center gap-2 px-3 py-2.5 border-b border-hairline flex-wrap">
          <Search size={14} class="text-ink-muted shrink-0" />
          <input
            value={query}
            onInput={e => setQuery((e.currentTarget as HTMLInputElement).value)}
            placeholder="Search notes…"
            class="flex-1 min-w-[8rem] bg-transparent text-sm outline-none placeholder:text-ink-muted/60"
          />
          <div class="w-52">
            <Select value={projectFilter} onChange={setProjectFilter}>
              <option value="all">All projects</option>
              {state.projects.map(p => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </div>
        </div>

        {filtered.length === 0 ? (
          <Empty
            icon={<Timer size={32} />}
            title={query || projectFilter !== 'all' ? 'No entries match' : 'No time logged yet'}
            action={
              !query &&
              projectFilter === 'all' &&
              state.projects.length > 0 && (
                <Button variant="primary" onClick={() => setEditing('new')}>
                  Log your first hours
                </Button>
              )
            }
          >
            {state.projects.length === 0
              ? 'Add a project first, then log time against it.'
              : 'Without hours, a fixed-fee job looks infinitely profitable. A few entries a week is enough to see the real rate.'}
          </Empty>
        ) : (
          <div class="divide-y divide-hairline/60 max-h-[36rem] overflow-y-auto">
            {filtered.map(t => {
              const proj = state.projects.find(p => p.id === t.projectId);
              const short =
                proj && proj.targetRateCents > 0 && proj.effectiveRateCents > 0
                  ? proj.effectiveRateCents < proj.targetRateCents
                  : false;
              return (
                <div
                  key={t.id}
                  class="flex items-center gap-3 px-3 py-2 hover:bg-seal/3 transition-colors duration-fast"
                >
                  <div class="w-14 shrink-0 text-[0.68rem] text-ink-muted">{day(t.date)}</div>
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-1.5 flex-wrap">
                      <span class="text-sm text-ink truncate">
                        {projectName(state, t.projectId)}
                      </span>
                      {!t.billable && <Badge tone="neutral">non-billable</Badge>}
                      {short && <Badge tone="cinnabar">under target</Badge>}
                    </div>
                    {t.note && (
                      <div class="text-[0.68rem] text-ink-muted truncate">{t.note}</div>
                    )}
                  </div>
                  <div class="tnum text-sm font-medium shrink-0">{minutesToText(t.minutes)}</div>
                  <div class="flex items-center gap-0.5 shrink-0">
                    <IconButton title="Edit" tone="seal" onClick={() => setEditing(t)}>
                      <Pencil size={13} />
                    </IconButton>
                    <IconButton title="Delete" tone="danger" onClick={() => setDeleting(t)}>
                      <Trash2 size={13} />
                    </IconButton>
                  </div>
                </div>
              );
            })}
          </div>
        )}
        <div class="flex items-center justify-between px-3 py-2 border-t border-hairline bg-paper-sunk/40 text-xs">
          <span class="text-ink-muted">
            Showing {filtered.length} of {state.time.length}
          </span>
          <span class="tnum font-semibold">
            {minutesToText(filtered.reduce((a, t) => a + t.minutes, 0))}
          </span>
        </div>
      </Card>

      {editing && (
        <TimeEditor
          entry={editing === 'new' ? null : editing}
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
          title="Delete this time entry?"
          message={`${projectName(state, deleting.projectId)}, ${minutesToText(deleting.minutes)} on ${day(deleting.date)}.`}
          confirmLabel="Delete entry"
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            try {
              await deleteTime(deleting.id);
              toast('success', 'Time entry deleted');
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

function projectName(state: AppState, id: string): string {
  const p = state.projects.find(x => x.id === id);
  return p ? p.name : '—';
}

function TimeEditor({
  entry,
  state,
  onClose,
  onSaved,
}: {
  entry: TimeEntry | null;
  state: AppState;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [projectId, setProjectId] = useState(
    entry?.projectId ??
      state.projects.find(p => p.status === 'active')?.id ??
      state.projects[0]?.id ??
      '',
  );
  const [date, setDate] = useState(entry?.date ?? state.today);
  // Hours + minutes as separate boxes: typing "1.5" into one field is the most
  // common source of a wrong entry.
  const [hours, setHours] = useState(entry ? String(Math.floor(entry.minutes / 60)) : '');
  const [mins, setMins] = useState(entry ? String(entry.minutes % 60) : '');
  const [note, setNote] = useState(entry?.note ?? '');
  const [billable, setBillable] = useState(entry?.billable ?? true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const totalMinutes = (Number(hours) || 0) * 60 + (Number(mins) || 0);
  const proj = state.projects.find(p => p.id === projectId);
  const rate = proj?.rateCents || state.settings.hourlyRateCents;

  const submit = async (e: Event) => {
    e.preventDefault();
    setError('');
    if (!projectId) {
      setError('Choose a project.');
      return;
    }
    if (totalMinutes <= 0) {
      setError('Enter how long you worked.');
      return;
    }
    if (totalMinutes > 24 * 60) {
      setError('That is more than 24 hours in a day.');
      return;
    }
    setBusy(true);
    try {
      const payload: TimeInput = { projectId, date, minutes: totalMinutes, note, billable };
      if (entry) await updateTime(entry.id, payload);
      else await createTime(payload);
      toast('success', entry ? 'Time entry updated' : 'Time logged');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not save');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title={entry ? 'Edit time' : 'Log time'}
      subtitle="What it cost you in hours is what makes the fee comparable to a rate."
      onClose={onClose}
      size="sm"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? 'Saving…' : entry ? 'Save changes' : 'Log time'}
          </Button>
        </>
      }
    >
      <form onSubmit={submit} class="space-y-3">
        <Field label="Project" required>
          <Select value={projectId} onChange={setProjectId}>
            {state.projects.map(p => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </Select>
        </Field>

        <div class="grid grid-cols-3 gap-2">
          <Field label="Hours" class="col-span-1">
            <Input
              type="number"
              min={0}
              max={24}
              value={hours}
              placeholder="0"
              onInput={e => setHours((e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Minutes">
            <Input
              type="number"
              min={0}
              max={59}
              value={mins}
              placeholder="0"
              onInput={e => setMins((e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Date">
            <Input
              type="date"
              value={date}
              onInput={e => setDate((e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>

        {totalMinutes > 0 && (
          <div class="text-[0.72rem] bg-paper-sunk/60 border border-hairline rounded-sm px-3 py-2 flex items-center justify-between">
            <span class="text-ink-muted">{minutesToText(totalMinutes)} logged</span>
            {rate > 0 && (
              <span class="tnum text-ink-light">
                worth <strong class="text-seal">{money(Math.round((rate * totalMinutes) / 60), state.settings.currency)}</strong>{' '}
                at rate
              </span>
            )}
          </div>
        )}

        <Field label="Note">
          <TextArea
            rows={2}
            value={note}
            placeholder="What you worked on"
            onInput={e => setNote((e.currentTarget as HTMLTextAreaElement).value)}
          />
        </Field>

        <label class="flex items-center gap-2 text-sm text-ink-light cursor-pointer">
          <input
            type="checkbox"
            checked={billable}
            onChange={e => setBillable((e.currentTarget as HTMLInputElement).checked)}
            class="accent-seal"
          />
          Billable. Counts toward the project's rate
        </label>

        {error && (
          <div class="text-xs text-cinnabar bg-cinnabar/8 border border-cinnabar/20 rounded-sm px-2.5 py-2">
            {error}
          </div>
        )}
      </form>
    </Modal>
  );
}
