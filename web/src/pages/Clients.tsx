// Clients: the customer list with each client's commercial roll-up, an editor,
// and a detail view that pulls their projects, retainers and invoices together.

import { useMemo, useState } from 'preact/hooks';
import {
  Archive,
  Building2,
  Mail,
  Pencil,
  Phone,
  Plus,
  Repeat,
  Search,
  Trash2,
  User,
} from 'lucide-preact';

import {
  createClient,
  deleteClient,
  updateClient,
  type ClientInput,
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
  Td,
  TextArea,
  toast,
} from '../components/ui';
import { day, initials, money, shortDay, titleOf } from '../format';
import type { AppState, ClientView, Page } from '../types';

export function ClientsPage({
  state,
  onChanged,
  onNavigate,
}: {
  state: AppState;
  onChanged: () => Promise<void>;
  onNavigate: (p: Page) => void;
}) {
  const cur = state.settings.currency;
  const [query, setQuery] = useState('');
  const [editing, setEditing] = useState<ClientView | 'new' | null>(null);
  const [deleting, setDeleting] = useState<ClientView | null>(null);
  const [expanded, setExpanded] = useState<string | null>(null);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return state.clients;
    return state.clients.filter(c =>
      [c.name, c.company, c.email, ...(c.tags ?? [])].join(' ').toLowerCase().includes(q),
    );
  }, [state.clients, query]);

  const totalMrr = state.clients.reduce((a, c) => a + c.mrrCents, 0);

  return (
    <div>
      <PageHeader
        title="Clients"
        subtitle={`${state.clients.filter(c => !c.archived).length} active · ${money(totalMrr, cur)} recurring`}
        actions={
          <Button variant="primary" size="sm" onClick={() => setEditing('new')}>
            <Plus size={14} />
            New client
          </Button>
        }
      />

      <Card padded={false}>
        <div class="flex items-center gap-2 px-3 py-2.5 border-b border-hairline">
          <Search size={14} class="text-ink-muted shrink-0" />
          <input
            value={query}
            onInput={e => setQuery((e.currentTarget as HTMLInputElement).value)}
            placeholder="Search clients, companies, tags…"
            class="flex-1 bg-transparent text-sm outline-none placeholder:text-ink-muted/60"
          />
          {query && (
            <button class="text-[0.68rem] text-ink-muted hover:text-ink" onClick={() => setQuery('')}>
              clear
            </button>
          )}
        </div>

        {filtered.length === 0 ? (
          <Empty
            icon={<Building2 size={32} />}
            title={query ? 'No clients match that search' : 'No clients yet'}
            action={
              !query && (
                <Button variant="primary" onClick={() => setEditing('new')}>
                  Add your first client
                </Button>
              )
            }
          >
            {!query && 'Add a client, then attach projects and retainers to them.'}
          </Empty>
        ) : (
          <div class="divide-y divide-hairline/60">
            {filtered.map(c => {
              const open = expanded === c.id;
              return (
                <div key={c.id}>
                  <div class="flex items-center gap-3 px-3 py-2.5 hover:bg-seal/3 transition-colors duration-fast">
                    <button
                      class="w-8 h-8 rounded-md bg-seal/10 text-seal flex items-center justify-center text-[0.7rem] font-semibold shrink-0"
                      onClick={() => setExpanded(open ? null : c.id)}
                      title="Show detail"
                    >
                      {initials(c.company || c.name)}
                    </button>
                    <button class="min-w-0 flex-1 text-left" onClick={() => setExpanded(open ? null : c.id)}>
                      <div class="flex items-center gap-1.5 flex-wrap">
                        <span class="text-sm font-medium text-ink truncate">
                          {c.company || c.name}
                        </span>
                        {c.archived && <Badge tone="neutral">archived</Badge>}
                        {c.activeRetainers > 0 && (
                          <Badge tone="moss" dot>
                            {money(c.mrrCents, cur)}/mo
                          </Badge>
                        )}
                      </div>
                      <div class="text-[0.7rem] text-ink-muted truncate">
                        {[c.company && c.name, c.email, ...(c.tags ?? [])]
                          .filter(Boolean)
                          .join(' · ') || 'No contact details'}
                      </div>
                    </button>
                    <div class="hidden sm:flex items-center gap-4 shrink-0 text-right">
                      <div>
                        <div class="text-[0.6rem] uppercase tracking-wider text-ink-muted">
                          Invoiced
                        </div>
                        <div class="tnum text-sm">{money(c.invoicedCents, cur)}</div>
                      </div>
                      <div>
                        <div class="text-[0.6rem] uppercase tracking-wider text-ink-muted">
                          Owing
                        </div>
                        <div
                          class={`tnum text-sm ${c.outstandingCents > 0 ? 'text-cinnabar' : 'text-ink-muted'}`}
                        >
                          {money(c.outstandingCents, cur)}
                        </div>
                      </div>
                    </div>
                    <div class="flex items-center gap-0.5 shrink-0">
                      <IconButton title="Edit client" tone="seal" onClick={() => setEditing(c)}>
                        <Pencil size={13} />
                      </IconButton>
                      <IconButton title="Delete client" tone="danger" onClick={() => setDeleting(c)}>
                        <Trash2 size={13} />
                      </IconButton>
                    </div>
                  </div>

                  {open && <ClientDetail client={c} state={state} onNavigate={onNavigate} />}
                </div>
              );
            })}
          </div>
        )}
      </Card>

      {editing && (
        <ClientEditor
          client={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={async () => {
            setEditing(null);
            await onChanged();
          }}
        />
      )}

      {deleting && (
        <ConfirmModal
          title={`Delete ${deleting.company || deleting.name}?`}
          message={
            deleting.invoicedCents > 0
              ? 'This client has invoices. The server will refuse the delete. Archive them first, or delete the invoices.'
              : 'Their projects and retainers go too. This cannot be undone.'
          }
          confirmLabel="Delete client"
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            try {
              await deleteClient(deleting.id);
              toast('success', 'Client deleted');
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

function ClientDetail({
  client,
  state,
  onNavigate,
}: {
  client: ClientView;
  state: AppState;
  onNavigate: (p: Page) => void;
}) {
  const cur = state.settings.currency;
  const projects = state.projects.filter(p => p.clientId === client.id);
  const retainers = state.retainers.filter(r => r.clientId === client.id);
  const invoices = state.invoices.filter(i => i.clientId === client.id);

  return (
    <div class="px-3 pb-3 pt-1 bg-paper-sunk/40 animate-fade-in">
      <div class="grid sm:grid-cols-2 gap-3 mb-3">
        <div class="text-xs text-ink-muted space-y-1">
          {client.email && (
            <div class="flex items-center gap-1.5">
              <Mail size={11} /> <span class="text-ink-light">{client.email}</span>
            </div>
          )}
          {client.phone && (
            <div class="flex items-center gap-1.5">
              <Phone size={11} /> <span class="text-ink-light">{client.phone}</span>
            </div>
          )}
          {client.address && (
            <div class="flex items-start gap-1.5">
              <Building2 size={11} class="mt-0.5" />
              <span class="text-ink-light">{client.address}</span>
            </div>
          )}
          <div class="text-[0.68rem]">Client since {day(client.createdAt.slice(0, 10))}</div>
        </div>
        {client.notes && (
          <div class="text-[0.72rem] text-ink-light bg-paper-card border border-hairline rounded-sm p-2 leading-relaxed">
            {client.notes}
          </div>
        )}
      </div>

      <div class="grid sm:grid-cols-3 gap-2 text-[0.72rem]">
        <div class="bg-paper-card border border-hairline rounded-sm p-2">
          <div class="text-ink-muted uppercase tracking-wider text-[0.6rem] mb-1">
            Projects ({projects.length})
          </div>
          {projects.length === 0 ? (
            <span class="text-ink-muted">None</span>
          ) : (
            <ul class="space-y-0.5">
              {projects.map(p => (
                <li key={p.id} class="flex items-center justify-between gap-1">
                  <span class="truncate text-ink-light">{p.name}</span>
                  <span class="tnum text-ink-muted shrink-0">{money(p.priceCents, cur)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
        <div class="bg-paper-card border border-hairline rounded-sm p-2">
          <div class="text-ink-muted uppercase tracking-wider text-[0.6rem] mb-1">
            Retainers ({retainers.length})
          </div>
          {retainers.length === 0 ? (
            <span class="text-ink-muted">None</span>
          ) : (
            <ul class="space-y-0.5">
              {retainers.map(r => (
                <li key={r.id} class="flex items-center justify-between gap-1">
                  <span class="truncate text-ink-light flex items-center gap-1">
                    {r.active ? (
                      <span class="w-1.5 h-1.5 rounded-full bg-moss shrink-0" />
                    ) : (
                      <span class="w-1.5 h-1.5 rounded-full bg-ink-muted/40 shrink-0" />
                    )}
                    {r.name}
                  </span>
                  <span class="tnum text-ink-muted shrink-0">{money(r.amountCents, cur)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
        <div class="bg-paper-card border border-hairline rounded-sm p-2">
          <div class="text-ink-muted uppercase tracking-wider text-[0.6rem] mb-1">
            Recent invoices
          </div>
          {invoices.length === 0 ? (
            <span class="text-ink-muted">None</span>
          ) : (
            <ul class="space-y-0.5">
              {invoices.slice(0, 5).map(i => (
                <li key={i.id} class="flex items-center justify-between gap-1">
                  <span class="truncate text-ink-light font-mono">{i.number}</span>
                  <span class="tnum text-ink-muted shrink-0">{money(i.totalCents, cur)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>

      <div class="flex gap-2 mt-3">
        <Button size="sm" onClick={() => onNavigate('projects')}>
          <Plus size={12} /> Project
        </Button>
        <Button size="sm" onClick={() => onNavigate('retainers')}>
          <Repeat size={12} /> Retainer
        </Button>
        <Button size="sm" onClick={() => onNavigate('invoices')}>
          Invoices
        </Button>
      </div>
    </div>
  );
}

function ClientEditor({
  client,
  onClose,
  onSaved,
}: {
  client: ClientView | null;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [form, setForm] = useState<ClientInput>({
    name: client?.name ?? '',
    company: client?.company ?? '',
    email: client?.email ?? '',
    phone: client?.phone ?? '',
    address: client?.address ?? '',
    taxId: client?.taxId ?? '',
    notes: client?.notes ?? '',
    tags: client?.tags ?? [],
    archived: client?.archived ?? false,
  });
  const [tagInput, setTagInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const set = <K extends keyof ClientInput>(k: K, v: ClientInput[K]) =>
    setForm(f => ({ ...f, [k]: v }));

  const addTag = () => {
    const t = tagInput.trim();
    if (!t) return;
    if (!form.tags.some(x => x.toLowerCase() === t.toLowerCase())) {
      set('tags', [...form.tags, t]);
    }
    setTagInput('');
  };

  const submit = async (e: Event) => {
    e.preventDefault();
    setError('');
    if (!form.name.trim() && !form.company.trim()) {
      setError('Give the client a name or a company.');
      return;
    }
    setBusy(true);
    try {
      if (client) await updateClient(client.id, form);
      else await createClient(form);
      toast('success', client ? 'Client updated' : 'Client added');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not save');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title={client ? 'Edit client' : 'New client'}
      subtitle={client ? client.company || client.name : 'A new customer for the agency'}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? 'Saving…' : client ? 'Save changes' : 'Add client'}
          </Button>
        </>
      }
    >
      <form onSubmit={submit} class="space-y-3">
        <div class="grid sm:grid-cols-2 gap-3">
          <Field label="Contact name">
            <Input
              value={form.name}
              placeholder="Amara Osei"
              onInput={e => set('name', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Company">
            <Input
              value={form.company}
              placeholder="Osei Ceramics"
              onInput={e => set('company', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Email">
            <Input
              type="email"
              value={form.email}
              placeholder="amara@oseiceramics.com"
              onInput={e => set('email', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Phone">
            <Input
              value={form.phone}
              placeholder="+1 415 555 0161"
              onInput={e => set('phone', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
        </div>
        <Field label="Billing address" hint="Printed on invoices.">
          <TextArea
            rows={2}
            value={form.address}
            placeholder="88 Bluxome St, San Francisco, CA"
            onInput={e => set('address', (e.currentTarget as HTMLTextAreaElement).value)}
          />
        </Field>
        <div class="grid sm:grid-cols-2 gap-3">
          <Field label="Tax ID" hint="VAT / EIN / GST number, if any.">
            <Input
              value={form.taxId}
              onInput={e => set('taxId', (e.currentTarget as HTMLInputElement).value)}
            />
          </Field>
          <Field label="Tags">
            <div class="flex gap-1.5">
              <Input
                value={tagInput}
                placeholder="ecommerce"
                onInput={e => setTagInput((e.currentTarget as HTMLInputElement).value)}
                onKeyDown={e => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    addTag();
                  }
                }}
              />
              <Button onClick={addTag} size="md">
                Add
              </Button>
            </div>
            {form.tags.length > 0 && (
              <div class="flex flex-wrap gap-1 mt-1.5">
                {form.tags.map(t => (
                  <button
                    key={t}
                    onClick={() => set('tags', form.tags.filter(x => x !== t))}
                    class="text-[0.68rem] px-1.5 py-0.5 rounded-xs bg-seal/10 text-seal border border-seal/20 hover:bg-cinnabar/10 hover:text-cinnabar hover:border-cinnabar/25 transition-colors duration-fast"
                    title="Remove tag"
                  >
                    {t} ×
                  </button>
                ))}
              </div>
            )}
          </Field>
        </div>
        <Field label="Notes">
          <TextArea
            rows={3}
            value={form.notes}
            placeholder="How they like to work, who signs off, anything worth remembering."
            onInput={e => set('notes', (e.currentTarget as HTMLTextAreaElement).value)}
          />
        </Field>
        <label class="flex items-center gap-2 text-sm text-ink-light cursor-pointer">
          <input
            type="checkbox"
            checked={form.archived}
            onChange={e => set('archived', (e.currentTarget as HTMLInputElement).checked)}
            class="accent-seal"
          />
          <Archive size={13} class="text-ink-muted" />
          Archived (keep history, hide from active lists)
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
