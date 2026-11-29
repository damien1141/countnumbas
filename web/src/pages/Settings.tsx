// Settings: the business profile stamped onto every document, tax and currency
// defaults, the expense chart of accounts, password changes, and the data tools
// (demo, export, wipe).

import { useEffect, useState } from 'preact/hooks';
import { History, Loader2, Undo2 } from 'lucide-preact';
import {
  AlertTriangle,
  Database,
  Download,
  Upload,
  Eye,
  FileText,
  KeyRound,
  Plus,
  Save,
  Sparkles,
  Trash2,
  Building2,
} from 'lucide-preact';

import {
  changePassword,
  exportURL,
  importLedger,
  getHistory,
  undoChange,
  reportURL,
  saveSettings,
  seedDemo,
  wipeData,
} from '../api';
import {
  Button,
  Card,
  CardTitle,
  ConfirmModal,
  Field,
  IconButton,
  Input,
  Modal,
  PageHeader,
  Select,
  TextArea,
  toast,
} from '../components/ui';
import { CURRENCIES, symbolFor } from '../currencies';
import { centsToInput, day, parseMoney } from '../format';
import type { AppState, Change, Settings } from '../types';


const MONTH_NAMES = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
];

export function SettingsPage({
  state,
  onChanged,
  onSignOut,
}: {
  state: AppState;
  onChanged: () => Promise<void>;
  onSignOut: () => void;
}) {
  const [settings, setSettings] = useState<Settings>(state.settings);
  const [rateText, setRateText] = useState(centsToInput(state.settings.hourlyRateCents));
  const [saving, setSaving] = useState(false);
  const [newCategory, setNewCategory] = useState('');
  const [pwOpen, setPwOpen] = useState(false);
  const [wipeOpen, setWipeOpen] = useState(false);
  const [demoBusy, setDemoBusy] = useState(false);
  const [history, setHistory] = useState<Change[] | null>(null);
  const [undoing, setUndoing] = useState<number | null>(null);
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importBusy, setImportBusy] = useState(false);

  const reloadHistory = () => {
    getHistory()
      .then(r => setHistory(r.changes))
      .catch(() => setHistory([]));
  };

  useEffect(() => {
    let alive = true;
    getHistory()
      .then(r => {
        if (alive) setHistory(r.changes);
      })
      .catch(() => {
        if (alive) setHistory([]);
      });
    return () => {
      alive = false;
    };
  }, []);

  const set = <K extends keyof Settings>(k: K, v: Settings[K]) =>
    setSettings(s => ({ ...s, [k]: v }));

  const dirty = JSON.stringify(settings) !== JSON.stringify(state.settings);

  const save = async () => {
    setSaving(true);
    try {
      await saveSettings(settings);
      toast('success', 'Settings saved');
      await onChanged();
    } catch (e) {
      toast('error', e instanceof Error ? e.message : 'could not save settings');
    } finally {
      setSaving(false);
    }
  };

  const addCategory = () => {
    const c = newCategory.trim();
    if (!c) return;
    if (settings.categories.some(x => x.toLowerCase() === c.toLowerCase())) {
      toast('info', 'That category already exists');
      return;
    }
    set('categories', [...settings.categories, c]);
    setNewCategory('');
  };

  const loadDemo = async () => {
    setDemoBusy(true);
    try {
      await seedDemo();
      toast('success', 'Demo ledger loaded');
      await onChanged();
    } catch (e) {
      toast('error', e instanceof Error ? e.message : 'could not load demo');
    } finally {
      setDemoBusy(false);
    }
  };

  return (
    <div>
      <PageHeader
        title="Settings"
        subtitle="Business details, tax defaults, and your data."
        actions={
          <Button variant="primary" size="sm" onClick={save} disabled={saving || !dirty}>
            <Save size={14} />
            {saving ? 'Saving…' : dirty ? 'Save changes' : 'Saved'}
          </Button>
        }
      />

      <div class="grid lg:grid-cols-2 gap-4">
        {/* Business profile */}
        <Card>
          <CardTitle icon={<Building2 size={13} />}>Business profile</CardTitle>
          <div class="space-y-3">
            <Field label="Business name" required>
              <Input
                value={settings.businessName}
                onInput={e => set('businessName', (e.currentTarget as HTMLInputElement).value)}
              />
            </Field>
            <div class="grid sm:grid-cols-2 gap-3">
              <Field label="Owner name">
                <Input
                  value={settings.ownerName}
                  onInput={e => set('ownerName', (e.currentTarget as HTMLInputElement).value)}
                />
              </Field>
              <Field label="Email">
                <Input
                  type="email"
                  value={settings.email}
                  onInput={e => set('email', (e.currentTarget as HTMLInputElement).value)}
                />
              </Field>
              <Field label="Phone">
                <Input
                  value={settings.phone}
                  onInput={e => set('phone', (e.currentTarget as HTMLInputElement).value)}
                />
              </Field>
              <Field label="Website">
                <Input
                  value={settings.website}
                  onInput={e => set('website', (e.currentTarget as HTMLInputElement).value)}
                />
              </Field>
            </div>
            <Field label="Address" hint="Printed on invoices and statements.">
              <TextArea
                rows={2}
                value={settings.address}
                onInput={e => set('address', (e.currentTarget as HTMLTextAreaElement).value)}
              />
            </Field>
            <Field label="Tax / VAT ID">
              <Input
                value={settings.taxId}
                onInput={e => set('taxId', (e.currentTarget as HTMLInputElement).value)}
              />
            </Field>
          </div>
        </Card>

        {/* Financial defaults */}
        <Card>
          <CardTitle icon={<Database size={13} />}>Financial defaults</CardTitle>
          <div class="space-y-3">
            <div class="grid sm:grid-cols-2 gap-3">
              <Field label="Currency">
                <Select
                  value={settings.currencyCode}
                  onChange={v => {
                    const c = CURRENCIES.find(x => x.code === v);
                    setSettings(s => ({
                      ...s,
                      currencyCode: v,
                      currency: c?.symbol ?? s.currency,
                    }));
                  }}
                >
                  {CURRENCIES.map(c => (
                    <option key={c.code} value={c.code}>
                      {c.code} · {c.label}
                    </option>
                  ))}
                  {!CURRENCIES.some(c => c.code === settings.currencyCode) && (
                    <option value={settings.currencyCode}>{settings.currencyCode}</option>
                  )}
                </Select>
              </Field>
              <Field label="Currency symbol" hint="Used in every amount.">
                <Input
                  value={settings.currency}
                  onInput={e => set('currency', (e.currentTarget as HTMLInputElement).value)}
                />
              </Field>
              <Field label="Sales tax rate (%)" hint="Applied to new invoices.">
                <Input
                  type="number"
                  step="0.01"
                  min="0"
                  max="100"
                  value={String(settings.taxRatePct)}
                  onInput={e =>
                    set('taxRatePct', Number((e.currentTarget as HTMLInputElement).value) || 0)
                  }
                />
              </Field>
              <Field label="Income tax rate (%)" hint="For the set-aside estimate.">
                <Input
                  type="number"
                  step="0.01"
                  min="0"
                  max="100"
                  value={String(settings.incomeTaxRatePct)}
                  onInput={e =>
                    set('incomeTaxRatePct', Number((e.currentTarget as HTMLInputElement).value) || 0)
                  }
                />
              </Field>
              <Field
                label="Currency conversion"
                hint="Off by default. When on, the app calls Frankfurter to price foreign amounts."
              >
                <label class="flex items-center gap-2 text-sm text-ink-light cursor-pointer pt-1.5">
                  <input
                    type="checkbox"
                    checked={settings.fxEnabled}
                    onChange={e => set('fxEnabled', (e.currentTarget as HTMLInputElement).checked)}
                    class="accent-seal"
                  />
                  Enable multi-currency entry
                </label>
              </Field>
              <Field label="Invoice prefix">
                <Input
                  value={settings.invoicePrefix}
                  placeholder="INV"
                  onInput={e => set('invoicePrefix', (e.currentTarget as HTMLInputElement).value)}
                />
              </Field>
              <Field
                label="Target hourly rate"
                hint="Used to judge what a fixed-fee job actually paid per hour."
              >
                <Input
                  value={rateText}
                  inputMode="decimal"
                  placeholder="0.00"
                  onInput={e => {
                    const v = (e.currentTarget as HTMLInputElement).value;
                    setRateText(v);
                    set('hourlyRateCents', parseMoney(v));
                  }}
                />
              </Field>
              <Field label="Payment terms (days)">
                <Input
                  type="number"
                  min="0"
                  value={String(settings.paymentTermsDays)}
                  onInput={e =>
                    set('paymentTermsDays', Number((e.currentTarget as HTMLInputElement).value) || 0)
                  }
                />
              </Field>
              <Field label="Fiscal year starts" hint="Month the books roll over.">
                <Select
                  value={String(settings.fiscalYearStart)}
                  onChange={v => set('fiscalYearStart', Number(v))}
                >
                  {MONTH_NAMES.map((m, i) => (
                    <option key={m} value={String(i + 1)}>
                      {m}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
          </div>
        </Card>

        {/* Categories */}
        <Card>
          <CardTitle icon={<Plus size={13} />}>Expense categories</CardTitle>
          <p class="text-[0.72rem] text-ink-muted mb-2.5">
            The chart of accounts your expenses are filed under. Keep it short: five or six
            categories is plenty for an agency.
          </p>
          <div class="flex flex-wrap gap-1.5 mb-3">
            {settings.categories.map(c => (
              <span
                key={c}
                class="group inline-flex items-center gap-1 text-[0.72rem] px-2 py-1 rounded-sm bg-paper-sunk border border-hairline text-ink-light"
              >
                {c}
                <button
                  onClick={() => set('categories', settings.categories.filter(x => x !== c))}
                  class="text-ink-muted hover:text-cinnabar transition-colors duration-fast"
                  title={`Remove ${c}`}
                >
                  ×
                </button>
              </span>
            ))}
          </div>
          <div class="flex gap-1.5">
            <Input
              value={newCategory}
              placeholder="New category"
              onInput={e => setNewCategory((e.currentTarget as HTMLInputElement).value)}
              onKeyDown={e => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  addCategory();
                }
              }}
            />
            <Button onClick={addCategory}>
              <Plus size={13} />
            </Button>
          </div>
        </Card>

        {/* Audit trail */}
        <Card class="lg:col-span-2">
          <CardTitle icon={<History size={13} />}>
            Change history
            {history && (
              <span class="text-[0.65rem] font-normal normal-case tracking-normal text-ink-muted">
                {history.length} recorded change{history.length === 1 ? '' : 's'}
              </span>
            )}
          </CardTitle>
          <p class="text-[0.72rem] text-ink-muted mb-3 leading-relaxed">
            Every save is recorded with the fields that changed, the old and new values, and the
            request that made it. Rejected saves leave no trace. The journal is append-only and
            lives in <code class="font-mono text-[0.68rem]">history.jsonl</code> beside the ledger.
          </p>
          {history === null ? (
            <div class="flex items-center gap-2 text-xs text-ink-muted py-3">
              <Loader2 size={13} class="animate-spin" /> Reading the journal…
            </div>
          ) : history.length === 0 ? (
            <p class="text-xs text-ink-muted py-3">No changes recorded yet.</p>
          ) : (
            <div class="max-h-72 overflow-y-auto divide-y divide-hairline/50 border border-hairline rounded-sm">
              {history.slice(0, 80).map(c => (
                <div key={c.id} class="px-3 py-2 text-[0.72rem]">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span
                      class={`font-medium ${
                        c.action === 'delete'
                          ? 'text-cinnabar'
                          : c.action === 'create'
                            ? 'text-moss'
                            : 'text-seal'
                      }`}
                    >
                      {c.action}
                    </span>
                    <span class="text-ink-light">{c.collection}</span>
                    <span class="font-mono text-[0.65rem] text-ink-muted truncate">{c.recordId}</span>
                    <span class="ml-auto text-[0.65rem] text-ink-muted shrink-0 flex items-center gap-1.5">
                      {new Date(c.at).toLocaleString()}
                      {c.undoesSeq ? (
                        <span class="px-1.5 py-0.5 rounded-xs bg-seal/10 text-seal border border-seal/20">
                          undoes #{c.undoesSeq}
                        </span>
                      ) : (
                        <button
                          onClick={async () => {
                            setUndoing(c.seq);
                            try {
                              await undoChange(c.seq);
                              toast('success', `Change #${c.seq} undone`);
                              reloadHistory();
                              await onChanged();
                            } catch (e) {
                              toast('error', e instanceof Error ? e.message : 'could not undo');
                            } finally {
                              setUndoing(null);
                            }
                          }}
                          disabled={undoing === c.seq}
                          title="Reverse this change (recorded as a new entry)"
                          class="p-1 rounded-sm text-ink-muted hover:text-cinnabar hover:bg-cinnabar/8 transition-colors duration-fast disabled:opacity-40"
                        >
                          {undoing === c.seq ? (
                            <Loader2 size={12} class="animate-spin" />
                          ) : (
                            <Undo2 size={12} />
                          )}
                        </button>
                      )}
                    </span>
                  </div>
                  <div class="text-[0.65rem] text-ink-muted mt-0.5 font-mono truncate">
                    {c.source ?? 'internal'}
                  </div>
                  {Object.keys(c.fields).length > 0 && (
                    <div class="mt-1 flex flex-wrap gap-1">
                      {Object.entries(c.fields).slice(0, 8).map(([field, change]) => (
                        <span
                          key={field}
                          class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-xs bg-paper-sunk border border-hairline"
                        >
                          <span class="text-ink-light">{field}</span>
                          {change.before !== undefined && change.after !== undefined && (
                            <>
                              <span class="text-ink-muted">{JSON.stringify(change.before)}</span>
                              <span class="text-ink-muted">→</span>
                            </>
                          )}
                          <span class="text-seal">
                            {JSON.stringify(change.after ?? change.before)}
                          </span>
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </Card>

        {/* PDF appearance */}
        <Card>
          <CardTitle icon={<FileText size={13} />}>PDF appearance</CardTitle>
          <p class="text-[0.72rem] text-ink-muted mb-3 leading-relaxed">
            How exported statements and invoices look. <strong class="text-ink-light">Classic</strong>{' '}
            is the plain default: clean, neutral, and what an accountant expects.{' '}
            <strong class="text-ink-light">Kami</strong> sets the same figures in a serif editorial
            style on parchment, with a single ink-blue accent.
          </p>

          <div class="grid sm:grid-cols-2 gap-2">
            {(
              [
                ['classic', 'Classic', 'Plain paper, Helvetica, boxed figures. The safe default.'],
                ['kami', 'Kami', 'Serif on parchment, dotted rules, one ink-blue accent.'],
              ] as const
            ).map(([value, label, desc]) => {
              const selected = settings.pdfStyle === value;
              return (
                <button
                  key={value}
                  onClick={() => set('pdfStyle', value)}
                  class={`text-left rounded-md border p-2.5 transition-all duration-fast ${
                    selected
                      ? 'border-seal bg-seal/6 shadow-sm'
                      : 'border-hairline hover:border-seal/40 hover:bg-seal/3'
                  }`}
                >
                  <div class="flex items-center gap-1.5 mb-0.5">
                    <span
                      class={`w-3 h-3 rounded-full border flex items-center justify-center shrink-0 ${
                        selected ? 'border-seal bg-seal' : 'border-ink-muted/40'
                      }`}
                    >
                      {selected && <span class="w-1 h-1 rounded-full bg-on-seal" />}
                    </span>
                    <span class="text-sm font-medium text-ink">{label}</span>
                    {value === 'classic' && (
                      <span class="text-[0.6rem] text-ink-muted uppercase tracking-wider">
                        default
                      </span>
                    )}
                  </div>
                  <p class="text-[0.68rem] text-ink-muted leading-relaxed">{desc}</p>
                </button>
              );
            })}
          </div>

          <div class="flex items-center gap-2 mt-3">
            <a
              href={reportURL('profit-loss', {
                preset: 'year',
                year: new Date().getFullYear(),
                style: settings.pdfStyle,
              })}
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-sm border border-hairline text-ink-light hover:text-seal hover:border-seal/40 transition-colors duration-fast"
            >
              <Eye size={12} /> Preview a statement
            </a>
            {dirty && (
              <span class="text-[0.68rem] text-cinnabar">Save to apply to new exports</span>
            )}
          </div>
        </Card>

        {/* Security */}
        <Card>
          <CardTitle icon={<KeyRound size={13} />}>Security</CardTitle>
          <p class="text-[0.72rem] text-ink-muted mb-3 leading-relaxed">
            One password guards the whole app. It is stored as a PBKDF2-SHA256 hash, never in
            plain text, and never sent anywhere.
          </p>
          <Button onClick={() => setPwOpen(true)}>
            <KeyRound size={13} />
            Change password
          </Button>
        </Card>

        {/* Data */}
        <Card class="lg:col-span-2">
          <CardTitle icon={<Database size={13} />}>Your data</CardTitle>
          <div class="grid sm:grid-cols-3 gap-3">
            <div class="border border-hairline rounded-md p-3">
              <div class="text-sm font-medium text-ink-light mb-1 flex items-center gap-1.5">
                <Download size={13} /> Export everything
              </div>
              <p class="text-[0.7rem] text-ink-muted mb-2.5 leading-relaxed">
                A complete JSON backup of clients, projects, invoices and expenses.
              </p>
              <a
                href={exportURL()}
                download
                class="inline-flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-sm border border-hairline text-ink-light hover:text-seal hover:border-seal/40 transition-colors duration-fast"
              >
                <Download size={12} /> Download JSON
              </a>
            </div>

            <div class="border border-hairline rounded-md p-3">
              <div class="text-sm font-medium text-ink-light mb-1 flex items-center gap-1.5">
                <Upload size={13} /> Import a backup
              </div>
              <p class="text-[0.7rem] text-ink-muted mb-2.5 leading-relaxed">
                Replace the ledger with a JSON backup. The current books are saved
                to disk first, so this can be undone.
              </p>
              <label class="inline-flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-sm border border-hairline text-ink-light hover:text-seal hover:border-seal/40 transition-colors duration-fast cursor-pointer">
                <Upload size={12} /> Choose file
                <input
                  type="file"
                  accept="application/json,.json"
                  class="hidden"
                  onChange={e => {
                    const f = (e.currentTarget as HTMLInputElement).files?.[0];
                    if (f) setImportFile(f);
                    (e.currentTarget as HTMLInputElement).value = '';
                  }}
                />
              </label>
            </div>

            <div class="border border-hairline rounded-md p-3">
              <div class="text-sm font-medium text-ink-light mb-1 flex items-center gap-1.5">
                <Sparkles size={13} /> Load demo data
              </div>
              <p class="text-[0.7rem] text-ink-muted mb-2.5 leading-relaxed">
                A full year of sample books so you can see every report working. Only available on an
                empty ledger.
              </p>
              <Button
                size="sm"
                onClick={loadDemo}
                disabled={demoBusy || state.clients.length > 0 || state.invoices.length > 0}
              >
                {demoBusy ? <Loader2 size={12} class="animate-spin" /> : <Sparkles size={12} />}
                {state.clients.length > 0 ? 'Ledger not empty' : 'Load demo'}
              </Button>
            </div>

            <div class="border border-cinnabar/25 rounded-md p-3 bg-cinnabar/4">
              <div class="text-sm font-medium text-cinnabar mb-1 flex items-center gap-1.5">
                <AlertTriangle size={13} /> Wipe all data
              </div>
              <p class="text-[0.7rem] text-ink-muted mb-2.5 leading-relaxed">
                Clears every client, project, invoice and expense. Your settings and password are
                kept.
              </p>
              <Button size="sm" variant="danger" onClick={() => setWipeOpen(true)}>
                <Trash2 size={12} /> Wipe ledger
              </Button>
            </div>
          </div>
        </Card>
      </div>

      {importFile && (
        <ConfirmModal
          title="Replace the ledger with this backup?"
          message={
            importBusy
              ? 'Importing…'
              : `${importFile.name}. Everything currently in the app is replaced. ` +
                'A copy of the current books is written to disk first, so this is recoverable.'
          }
          confirmLabel={importBusy ? 'Importing…' : 'Replace everything'}
          onCancel={() => setImportFile(null)}
          onConfirm={async () => {
            setImportBusy(true);
            try {
              const text = await importFile.text();
              let parsed: unknown;
              try {
                parsed = JSON.parse(text);
              } catch {
                throw new Error('that file is not valid JSON');
              }
              const r = await importLedger(parsed);
              toast(
                'success',
                `Imported ${r.clients} clients, ${r.invoices} invoices. Backup saved.`,
              );
              setImportFile(null);
              await onChanged();
            } catch (e) {
              toast('error', e instanceof Error ? e.message : 'import failed');
            } finally {
              setImportBusy(false);
            }
          }}
        />
      )}

      {pwOpen && (
        <PasswordModal
          onClose={() => setPwOpen(false)}
          onDone={() => {
            setPwOpen(false);
            onSignOut();
          }}
        />
      )}

      {wipeOpen && <WipeModal onClose={() => setWipeOpen(false)} onDone={onChanged} />}
    </div>
  );
}

function PasswordModal({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirm, setConfirm] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const submit = async () => {
    setError('');
    if (next.length < 8) {
      setError('The new password needs at least 8 characters.');
      return;
    }
    if (next !== confirm) {
      setError('The new passwords do not match.');
      return;
    }
    setBusy(true);
    try {
      await changePassword(current, next);
      toast('success', 'Password changed. Sign in again with the new one');
      onDone();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'could not change the password');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title="Change password"
      subtitle="You will be signed out and asked to log in again."
      onClose={onClose}
      size="sm"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? 'Saving…' : 'Change password'}
          </Button>
        </>
      }
    >
      <div class="space-y-3">
        <Field label="Current password">
          <Input
            type="password"
            value={current}
            autocomplete="current-password"
            onInput={e => setCurrent((e.currentTarget as HTMLInputElement).value)}
          />
        </Field>
        <Field label="New password">
          <Input
            type="password"
            value={next}
            autocomplete="new-password"
            onInput={e => setNext((e.currentTarget as HTMLInputElement).value)}
          />
        </Field>
        <Field label="Confirm new password">
          <Input
            type="password"
            value={confirm}
            autocomplete="new-password"
            onInput={e => setConfirm((e.currentTarget as HTMLInputElement).value)}
          />
        </Field>
        {error && (
          <div class="text-xs text-cinnabar bg-cinnabar/8 border border-cinnabar/20 rounded-sm px-2.5 py-2">
            {error}
          </div>
        )}
      </div>
    </Modal>
  );
}

function WipeModal({ onClose, onDone }: { onClose: () => void; onDone: () => Promise<void> }) {
  const [text, setText] = useState('');
  const [busy, setBusy] = useState(false);

  return (
    <Modal
      title="Wipe the ledger"
      subtitle="This cannot be undone."
      onClose={onClose}
      size="sm"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="danger"
            disabled={text !== 'DELETE' || busy}
            onClick={async () => {
              setBusy(true);
              try {
                await wipeData('DELETE');
                toast('success', 'Ledger wiped');
                onClose();
                await onDone();
              } catch (e) {
                toast('error', e instanceof Error ? e.message : 'could not wipe');
              } finally {
                setBusy(false);
              }
            }}
          >
            {busy ? 'Wiping…' : 'Wipe everything'}
          </Button>
        </>
      }
    >
      <p class="text-sm text-ink-light leading-relaxed mb-3">
        Every client, project, retainer, invoice and expense is deleted. Settings and your password
        stay. Type <strong class="font-mono text-cinnabar">DELETE</strong> to confirm.
      </p>
      <Input
        value={text}
        placeholder="DELETE"
        onInput={e => setText((e.currentTarget as HTMLInputElement).value)}
      />
    </Modal>
  );
}
