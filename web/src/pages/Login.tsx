// The login gate. On a fresh install no password exists yet, so the same form
// doubles as "create your password" — the first one entered becomes the login.

import { useEffect, useState } from 'preact/hooks';
import { AlertCircle, ArrowRight, Lock } from 'lucide-preact';

import { ApiError, login } from '../api';
import { Logo } from '../components/Logo';
import { Button, Input } from '../components/ui';

export function LoginPage({
  configured,
  onSuccess,
}: {
  configured: boolean;
  onSuccess: () => void;
}) {
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  // Input is a function component, so a `ref` prop would not reach the DOM
  // node — query it after mount instead and focus the first password field.
  useEffect(() => {
    document.querySelector<HTMLInputElement>('input[type="password"]')?.focus();
  }, []);

  const creating = !configured;

  const submit = async (e: Event) => {
    e.preventDefault();
    setError('');

    if (creating && password.length < 8) {
      setError('Choose a password with at least 8 characters.');
      return;
    }
    if (creating && password !== confirm) {
      setError('The two passwords do not match.');
      return;
    }
    if (!password) {
      setError('Enter your password.');
      return;
    }

    setBusy(true);
    try {
      await login(password);
      onSuccess();
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Could not sign in.');
      setPassword('');
      if (creating) setConfirm('');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div class="min-h-full flex items-center justify-center p-6">
      <div class="w-full max-w-sm animate-rise-in">
        <div class="flex flex-col items-center mb-7">
          <div class="w-12 h-12 rounded-lg bg-seal flex items-center justify-center shadow-md mb-3">
            <Logo size={48} class="text-on-seal" />
          </div>
          <h1 class="font-serif text-2xl font-semibold text-ink">Countnumbas</h1>
          <p class="text-xs text-ink-muted mt-1 tracking-wide">
            {creating ? 'Set a password for your ledger' : 'Enter your password to unlock the ledger'}
          </p>
        </div>

        <form
          onSubmit={submit}
          class="bg-paper-card border border-hairline rounded-lg shadow-sm p-5 space-y-3.5"
        >
          <label class="block">
            <span class="block text-[0.7rem] font-medium text-ink-light mb-1">Password</span>
            <div class="relative">
              <Lock
                size={14}
                class="absolute left-2.5 top-1/2 -translate-y-1/2 text-ink-muted pointer-events-none"
              />
              <Input
                type="password"
                value={password}
                autocomplete={creating ? 'new-password' : 'current-password'}
                placeholder={creating ? 'At least 8 characters' : '••••••••'}
                class="pl-8"
                onInput={e => setPassword((e.currentTarget as HTMLInputElement).value)}
              />
            </div>
          </label>

          {creating && (
            <label class="block">
              <span class="block text-[0.7rem] font-medium text-ink-light mb-1">
                Confirm password
              </span>
              <div class="relative">
                <Lock
                  size={14}
                  class="absolute left-2.5 top-1/2 -translate-y-1/2 text-ink-muted pointer-events-none"
                />
                <Input
                  type="password"
                  value={confirm}
                  autocomplete="new-password"
                  placeholder="Repeat it"
                  class="pl-8"
                  onInput={e => setConfirm((e.currentTarget as HTMLInputElement).value)}
                />
              </div>
            </label>
          )}

          {error && (
            <div class="flex items-start gap-2 text-xs text-cinnabar bg-cinnabar/8 border border-cinnabar/20 rounded-sm px-2.5 py-2">
              <AlertCircle size={13} class="mt-0.5 shrink-0" />
              <span>{error}</span>
            </div>
          )}

          <Button variant="primary" type="submit" disabled={busy} class="w-full justify-center">
            {busy ? 'Checking…' : creating ? 'Create password & continue' : 'Unlock'}
            {!busy && <ArrowRight size={14} />}
          </Button>
        </form>

        <p class="text-[0.68rem] text-ink-muted text-center mt-4 leading-relaxed">
          Local only. The ledger never leaves this machine.
          {creating && ' You can change this password later in Settings.'}
        </p>
      </div>
    </div>
  );
}
