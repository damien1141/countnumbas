// Formatting helpers. Money arrives as integer cents from the API and is only
// ever formatted for display here — no arithmetic happens on formatted strings.

export function money(cents: number, symbol = '$'): string {
  const neg = cents < 0;
  const abs = Math.abs(cents);
  const whole = Math.floor(abs / 100);
  const frac = abs % 100;
  const grouped = whole.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  return `${neg ? '-' : ''}${symbol}${grouped}.${String(frac).padStart(2, '0')}`;
}

// moneyShort keeps big figures glanceable on cards (1.2M, 84.5k).
export function moneyShort(cents: number, symbol = '$'): string {
  const abs = Math.abs(cents);
  const neg = cents < 0 ? '-' : '';
  if (abs >= 100_000_000) return `${neg}${symbol}${(abs / 100_000_000).toFixed(1)}M`;
  if (abs >= 10_000_000) return `${neg}${symbol}${(abs / 100_000).toFixed(0)}k`;
  if (abs >= 100_000) return `${neg}${symbol}${(abs / 100_000).toFixed(1)}k`;
  return money(cents, symbol);
}

// parseMoney turns a typed "1,234.56" or "1234.5" into cents. Accepts a comma
// decimal separator too, because a European keyboard will produce one.
export function parseMoney(input: string): number {
  const cleaned = input.replace(/[^0-9.,-]/g, '').replace(/,(\d{1,2})$/, '.$1').replace(/,/g, '');
  const v = Number.parseFloat(cleaned);
  if (!Number.isFinite(v)) return 0;
  return Math.round(v * 100);
}

// centsToInput renders cents into an editable "1234.56" string.
export function centsToInput(cents: number): string {
  if (!cents) return '';
  return (cents / 100).toFixed(2);
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

// day formats YYYY-MM-DD as "3 Feb 2026".
export function day(iso: string): string {
  if (!iso) return '—';
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso);
  if (!m) return iso;
  const [, y, mo, d] = m;
  const mi = Number(mo) - 1;
  return `${Number(d)} ${MONTHS[mi] ?? mo} ${y}`;
}

// shortDay formats as "3 Feb" — for dense tables inside one year.
export function shortDay(iso: string): string {
  if (!iso) return '—';
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso);
  if (!m) return iso;
  const mi = Number(m[2]) - 1;
  return `${Number(m[3])} ${MONTHS[mi] ?? m[2]}`;
}

// monthLabel renders "2026-02" as "Feb 2026".
export function monthLabel(key: string): string {
  const m = /^(\d{4})-(\d{2})/.exec(key);
  if (!m) return key;
  const mi = Number(m[2]) - 1;
  return `${MONTHS[mi] ?? m[2]} ${m[1]}`;
}

// todayISO is the local date in YYYY-MM-DD.
export function todayISO(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

// thisMonth is the local YYYY-MM.
export function thisMonth(): string {
  return todayISO().slice(0, 7);
}

// pct renders a share with one decimal.
export function pct(part: number, whole: number): string {
  if (!whole) return '—';
  return `${((part / whole) * 100).toFixed(1)}%`;
}

// daysBetween returns b - a in whole days.
export function daysBetween(a: string, b: string): number {
  const da = Date.parse(a + 'T00:00:00Z');
  const db = Date.parse(b + 'T00:00:00Z');
  if (Number.isNaN(da) || Number.isNaN(db)) return 0;
  return Math.round((db - da) / 86_400_000);
}

// initials makes an avatar label from a name.
export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return '?';
  if (parts.length === 1) return (parts[0] ?? '?').slice(0, 2).toUpperCase();
  return ((parts[0]?.[0] ?? '') + (parts[parts.length - 1]?.[0] ?? '')).toUpperCase();
}

// titleOf sentence-cases an enum slug for display.
export function titleOf(s: string): string {
  if (!s) return '';
  return s.charAt(0).toUpperCase() + s.slice(1);
}
