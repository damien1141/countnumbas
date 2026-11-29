// The app shell: sidebar navigation, page routing, data loading and the
// login gate. Deliberately dependency-free routing — this is a local tool with
// eight pages, so a hash-free `page` state plus the sidebar is the whole router.

import { useCallback, useEffect, useMemo, useState } from 'preact/hooks';
import {
  Activity,
  BarChart3,
  Briefcase,
  Clock,
  Building2,
  FileText,
  LogOut,
  Menu,
  Moon,
  Receipt,
  RefreshCw,
  Repeat,
  Settings as SettingsIcon,
  Sun,
  X,
} from 'lucide-preact';

import { ApiError, getDashboard, getSession, getState, logout } from './api';
import { getTheme, initTheme, setTheme, subscribe, toggleTheme, type Theme } from './theme';
import { Logo } from './components/Logo';
import { ToastStack, toast } from './components/ui';
import { money } from './format';
import type { AppState, Dashboard, Page } from './types';

import { LoginPage } from './pages/Login';
import { DashboardPage } from './pages/Dashboard';
import { ClientsPage } from './pages/Clients';
import { ProjectsPage } from './pages/Projects';
import { RetainersPage } from './pages/Retainers';
import { InvoicesPage } from './pages/Invoices';
import { ExpensesPage } from './pages/Expenses';
import { TimePage } from './pages/Time';
import { ReportsPage } from './pages/Reports';
import { SettingsPage } from './pages/Settings';

interface NavItem {
  id: Page;
  label: string;
  icon: typeof Activity;
}

const NAV: NavItem[] = [
  { id: 'dashboard', label: 'Dashboard', icon: Activity },
  { id: 'clients', label: 'Clients', icon: Building2 },
  { id: 'projects', label: 'Projects', icon: Briefcase },
  { id: 'retainers', label: 'Retainers', icon: Repeat },
  { id: 'invoices', label: 'Invoices', icon: FileText },
  { id: 'expenses', label: 'Expenses', icon: Receipt },
  { id: 'time', label: 'Time', icon: Clock },
  { id: 'reports', label: 'Reports', icon: BarChart3 },
  { id: 'settings', label: 'Settings', icon: SettingsIcon },
];

// hashParts splits "#/invoices/inv_07" into the page and the focused record id.
// A hash with only a page name has an empty id.
function hashParts(): { page: Page; focus: string } {
  const h = window.location.hash.replace(/^#\/?/, '');
  const [name, ...rest] = h.split('/');
  const found = NAV.find(n => n.id === name);
  return { page: found ? found.id : 'dashboard', focus: rest.join('/') };
}

function pageFromHash(): Page {
  return hashParts().page;
}

export default function App() {
  const [theme, setThemeState] = useState<Theme>(() => initTheme());
  const [booting, setBooting] = useState(true);
  const [authed, setAuthed] = useState(false);
  const [configured, setConfigured] = useState(true);

  const [page, setPage] = useState<Page>(() => pageFromHash());
  const [focus, setFocus] = useState<string>(() => hashParts().focus);
  const [state, setState] = useState<AppState | null>(null);
  const [dash, setDash] = useState<Dashboard | null>(null);
  const [loading, setLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [navOpen, setNavOpen] = useState(false);

  // Follow theme changes from anywhere (the toggle here, Settings, other tabs).
  // This must READ the current theme, not toggle again — toggling here would
  // re-emit a change and spin forever.
  useEffect(() => subscribe(() => setThemeState(getTheme())), []);

  // Hashes drive navigation so reload / back-button land on the same page.
  useEffect(() => {
    const onHash = () => {
      const h = hashParts();
      setPage(h.page);
      setFocus(h.focus);
    };
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  // go navigates to a page, optionally focusing one record (e.g. an invoice).
  const go = useCallback((p: Page, id?: string) => {
    window.location.hash = id ? `#/${p}/${id}` : `#/${p}`;
    setPage(p);
    setFocus(id ?? '');
    setNavOpen(false);
  }, []);

  const boot = useCallback(async () => {
    try {
      const s = await getSession();
      setAuthed(s.authenticated);
      setConfigured(s.configured);
    } catch {
      setAuthed(false);
    } finally {
      setBooting(false);
    }
  }, []);

  useEffect(() => {
    void boot();
  }, [boot]);

  const refresh = useCallback(async () => {
    setRefreshing(true);
    try {
      const [st, db] = await Promise.all([getState(), getDashboard()]);
      setState(st);
      setDash(db);
      // The stored theme is a hint for browsers with no local choice.
      if (!localStorage.getItem('cn-theme') && (st.settings.theme === 'dark' || st.settings.theme === 'light')) {
        setTheme(st.settings.theme);
      }
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        setAuthed(false);
        return;
      }
      toast('error', e instanceof Error ? e.message : 'could not load the ledger');
    } finally {
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    if (!authed) return;
    let alive = true;
    setLoading(true);
    refresh().finally(() => {
      if (alive) setLoading(false);
    });
    return () => {
      alive = false;
    };
  }, [authed, refresh]);

  const signOut = useCallback(async () => {
    try {
      await logout();
    } catch {
      // Signing out locally matters more than the round trip succeeding.
    }
    setAuthed(false);
    setState(null);
    setDash(null);
  }, []);

  // Global keyboard shortcuts: 1-8 jump between pages, "r" refreshes.
  useEffect(() => {
    if (!authed) return;
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (target && /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName)) return;
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      const idx = Number(e.key);
      if (idx >= 1 && idx <= NAV.length) {
        const item = NAV[idx - 1];
        if (item) {
          e.preventDefault();
          go(item.id);
        }
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [authed, go]);

  const currency = state?.settings.currency ?? '$';
  const mrr = useMemo(() => (dash ? money(dash.mrrCents, currency) : '—'), [dash, currency]);

  if (booting) {
    return (
      <div class="h-full flex items-center justify-center">
        <div class="flex flex-col items-center gap-3 text-ink-muted">
          <div class="w-8 h-8 rounded-md bg-seal/15 animate-pulse" />
          <span class="text-xs tracking-wide uppercase">Loading ledger…</span>
        </div>
      </div>
    );
  }

  if (!authed) {
    return (
      <>
        <LoginPage
          configured={configured}
          onSuccess={() => {
            setAuthed(true);
            void boot();
          }}
        />
        <ToastStack />
      </>
    );
  }

  const current = NAV.find(n => n.id === page) ?? NAV[0];

  return (
    <div class="h-full flex overflow-hidden">
      {/* Mobile backdrop */}
      {navOpen && (
        <div
          class="fixed inset-0 z-30 bg-ink/40 lg:hidden animate-fade-in"
          onClick={() => setNavOpen(false)}
        />
      )}

      <Sidebar
        page={page}
        onNavigate={go}
        open={navOpen}
        onClose={() => setNavOpen(false)}
        businessName={state?.settings.businessName ?? 'My Agency'}
        mrr={mrr}
        onSignOut={signOut}
        theme={theme}
        onToggleTheme={() => setThemeState(toggleTheme())}
      />

      <main class="flex-1 min-w-0 flex flex-col overflow-hidden">
        <header class="lg:hidden flex items-center justify-between gap-3 px-4 py-2.5 border-b border-hairline bg-paper-card/80 backdrop-blur no-print">
          <button
            class="p-1.5 rounded-sm text-ink-muted hover:text-seal hover:bg-seal/8"
            onClick={() => setNavOpen(true)}
            aria-label="Open navigation"
          >
            <Menu size={18} />
          </button>
          <span class="font-serif text-base font-semibold">{current?.label}</span>
          <button
            class="p-1.5 rounded-sm text-ink-muted hover:text-seal hover:bg-seal/8"
            onClick={() => setThemeState(toggleTheme())}
            aria-label="Toggle theme"
          >
            {theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}
          </button>
        </header>

        <div class="flex-1 overflow-y-auto">
          <div class="max-w-7xl mx-auto px-4 sm:px-6 py-6">
            {loading && !state ? (
              <LoadingSkeleton />
            ) : (
              <>
                {page === 'dashboard' && dash && state && (
                  <DashboardPage
                    dash={dash}
                    state={state}
                    onNavigate={go}
                    onRefresh={refresh}
                    refreshing={refreshing}
                  />
                )}
                {page === 'clients' && state && (
                  <ClientsPage state={state} onChanged={refresh} onNavigate={go} />
                )}
                {page === 'projects' && state && (
                  <ProjectsPage state={state} onChanged={refresh} />
                )}
                {page === 'retainers' && state && (
                  <RetainersPage state={state} onChanged={refresh} onNavigate={go} />
                )}
                {page === 'invoices' && state && (
                  <InvoicesPage
                    state={state}
                    onChanged={refresh}
                    onNavigate={go}
                    focusId={focus}
                  />
                )}
                {page === 'expenses' && state && (
                  <ExpensesPage state={state} onChanged={refresh} />
                )}
                {page === 'time' && state && (
                  <TimePage state={state} onChanged={refresh} />
                )}
                {page === 'reports' && state && <ReportsPage state={state} />}
                {page === 'settings' && state && (
                  <SettingsPage state={state} onChanged={refresh} onSignOut={signOut} />
                )}
              </>
            )}
          </div>
        </div>
      </main>

      <ToastStack />
    </div>
  );
}

// ---------------------------------------------------------------------------
// Sidebar
// ---------------------------------------------------------------------------

function Sidebar({
  page,
  onNavigate,
  open,
  onClose,
  businessName,
  mrr,
  onSignOut,
  theme,
  onToggleTheme,
}: {
  page: Page;
  onNavigate: (p: Page) => void;
  open: boolean;
  onClose: () => void;
  businessName: string;
  mrr: string;
  onSignOut: () => void;
  theme: Theme;
  onToggleTheme: () => void;
}) {
  return (
    <aside
      class={`fixed lg:static inset-y-0 left-0 z-40 w-60 shrink-0 flex flex-col bg-paper-card border-r border-hairline transition-transform duration-200 lg:translate-x-0 ${
        open ? 'translate-x-0' : '-translate-x-full'
      } no-print`}
    >
      <div class="flex items-center justify-between gap-2 px-4 py-3.5 border-b border-hairline">
        <div class="flex items-center gap-2 min-w-0">
          <div class="w-7 h-7 rounded-md bg-seal flex items-center justify-center shrink-0">
            <Logo size={28} class="text-on-seal" />
          </div>
          <div class="min-w-0">
            <div class="font-serif text-sm font-semibold text-ink leading-tight truncate">
              Countnumbas
            </div>
            <div class="text-[0.62rem] text-ink-muted uppercase tracking-wider truncate">
              {businessName}
            </div>
          </div>
        </div>
        <button
          class="lg:hidden p-1 rounded-sm text-ink-muted hover:text-ink"
          onClick={onClose}
          aria-label="Close navigation"
        >
          <X size={15} />
        </button>
      </div>

      <nav class="flex-1 overflow-y-auto px-2 py-3">
        {NAV.map((item, i) => {
          const active = item.id === page;
          const Icon = item.icon;
          return (
            <button
              key={item.id}
              onClick={() => onNavigate(item.id)}
              class={`group w-full flex items-center gap-2.5 px-2.5 py-2 rounded-sm text-sm transition-all duration-fast mb-0.5 ${
                active
                  ? 'bg-seal/10 text-seal font-medium'
                  : 'text-ink-light hover:bg-seal/6 hover:text-seal'
              }`}
            >
              <Icon size={16} class={active ? 'text-seal' : 'text-ink-muted group-hover:text-seal'} />
              <span class="flex-1 text-left">{item.label}</span>
              <kbd class="opacity-0 group-hover:opacity-60 transition-opacity text-[0.6rem]">
                {i + 1}
              </kbd>
            </button>
          );
        })}
      </nav>

      <div class="px-3 py-3 border-t border-hairline">
        <div class="flex items-center justify-between gap-2 mb-2.5 px-2">
          <div class="min-w-0">
            <div class="text-[0.6rem] uppercase tracking-wider text-ink-muted">
              Monthly recurring
            </div>
            <div class="tnum text-sm font-semibold text-moss truncate">{mrr}</div>
          </div>
          <button
            onClick={onToggleTheme}
            class="p-1.5 rounded-sm text-ink-muted hover:text-seal hover:bg-seal/8 transition-all duration-fast shrink-0"
            title={theme === 'dark' ? 'Switch to light' : 'Switch to dark'}
            aria-label="Toggle theme"
          >
            {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
          </button>
        </div>
        <button
          onClick={onSignOut}
          class="w-full flex items-center gap-2 px-2 py-1.5 rounded-sm text-xs text-ink-muted hover:text-cinnabar hover:bg-cinnabar/8 transition-all duration-fast"
        >
          <LogOut size={13} />
          Sign out
        </button>
      </div>
    </aside>
  );
}

// ---------------------------------------------------------------------------

function LoadingSkeleton() {
  return (
    <div class="space-y-4">
      <div class="skeleton h-8 w-56" />
      <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
        {[0, 1, 2, 3].map(i => (
          <div key={i} class="skeleton h-24" />
        ))}
      </div>
      <div class="skeleton h-64" />
      <div class="grid md:grid-cols-2 gap-4">
        <div class="skeleton h-48" />
        <div class="skeleton h-48" />
      </div>
    </div>
  );
}
