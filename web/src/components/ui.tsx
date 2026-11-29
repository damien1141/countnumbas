// Shared UI primitives. These carry the whole visual language of the app: warm
// paper cards on a hairline border, seal-blue accents, a two-step radius scale,
// and 120ms feedback. Every page composes from here so the app stays coherent
// as it grows.
//
// Note on the palette: colours are Tailwind tokens backed by CSS variables
// (see tailwind.config.cjs + styles.css), so nothing here hardcodes a hex and
// the dark theme is a variable swap.

import type { ComponentChildren, JSX } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import { X, Check, AlertTriangle, Info, ChevronDown } from 'lucide-preact';

// ---------------------------------------------------------------------------
// Button
// ---------------------------------------------------------------------------

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'moss';
type ButtonSize = 'sm' | 'md';

const BUTTON_BASE =
  'inline-flex items-center justify-center gap-1.5 font-medium rounded-sm transition-all duration-fast ' +
  'disabled:opacity-45 disabled:pointer-events-none select-none whitespace-nowrap';

const BUTTON_VARIANTS: Record<ButtonVariant, string> = {
  primary: 'bg-seal text-on-seal hover:bg-seal-hover shadow-sm active:translate-y-px',
  secondary:
    'bg-paper-card text-ink-light border border-hairline hover:text-seal hover:border-seal/40 shadow-sm active:translate-y-px',
  ghost: 'text-ink-muted hover:text-seal hover:bg-seal/6',
  danger: 'text-cinnabar border border-cinnabar/30 hover:bg-cinnabar/8 active:translate-y-px',
  moss: 'bg-moss text-white hover:opacity-90 shadow-sm active:translate-y-px',
};

const BUTTON_SIZES: Record<ButtonSize, string> = {
  sm: 'text-xs px-2.5 py-1.5',
  md: 'text-sm px-3.5 py-2',
};

export function Button({
  variant = 'secondary',
  size = 'md',
  onClick,
  disabled,
  children,
  type = 'button',
  title,
  class: cls,
}: {
  variant?: ButtonVariant;
  size?: ButtonSize;
  onClick?: (e: MouseEvent) => void;
  disabled?: boolean;
  children: ComponentChildren;
  type?: 'button' | 'submit';
  title?: string;
  class?: string;
}) {
  return (
    <button
      type={type}
      title={title}
      disabled={disabled}
      onClick={onClick}
      class={`${BUTTON_BASE} ${BUTTON_VARIANTS[variant]} ${BUTTON_SIZES[size]} ${cls ?? ''}`}
    >
      {children}
    </button>
  );
}

// IconButton is the square affordance for table row actions.
export function IconButton({
  onClick,
  title,
  children,
  tone = 'muted',
  disabled,
}: {
  onClick?: (e: MouseEvent) => void;
  title: string;
  children: ComponentChildren;
  tone?: 'muted' | 'seal' | 'danger' | 'moss';
  disabled?: boolean;
}) {
  const tones = {
    muted: 'text-ink-muted hover:text-ink hover:bg-ink/6',
    seal: 'text-ink-muted hover:text-seal hover:bg-seal/8',
    danger: 'text-ink-muted hover:text-cinnabar hover:bg-cinnabar/8',
    moss: 'text-ink-muted hover:text-moss hover:bg-moss/8',
  } as const;
  return (
    <button
      type="button"
      title={title}
      aria-label={title}
      disabled={disabled}
      onClick={onClick}
      class={`p-1.5 rounded-sm transition-all duration-fast disabled:opacity-40 ${tones[tone]}`}
    >
      {children}
    </button>
  );
}

// ---------------------------------------------------------------------------
// Card
// ---------------------------------------------------------------------------

export function Card({
  children,
  class: cls,
  padded = true,
}: {
  children: ComponentChildren;
  class?: string;
  padded?: boolean;
}) {
  return (
    <section
      class={`bg-paper-card border border-hairline rounded-lg shadow-sm ${padded ? 'p-4' : ''} min-w-0 ${cls ?? ''}`}
    >
      {children}
    </section>
  );
}

export function CardTitle({
  children,
  right,
  icon,
  class: cls,
}: {
  children: ComponentChildren;
  right?: ComponentChildren;
  icon?: ComponentChildren;
  class?: string;
}) {
  return (
    <div class={`flex items-center justify-between gap-3 mb-3 ${cls ?? ''}`}>
      <h2 class="flex items-center gap-2 text-[0.7rem] font-semibold uppercase tracking-wider text-ink-muted">
        {icon}
        {children}
      </h2>
      {right}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Stat
// ---------------------------------------------------------------------------

export function Stat({
  label,
  value,
  hint,
  icon,
  tone = 'ink',
  trend,
}: {
  label: string;
  value: string;
  hint?: string;
  icon?: ComponentChildren;
  tone?: 'ink' | 'moss' | 'cinnabar' | 'seal';
  trend?: { value: string; up: boolean };
}) {
  const tones = {
    ink: 'text-ink',
    moss: 'text-moss',
    cinnabar: 'text-cinnabar',
    seal: 'text-seal',
  } as const;
  return (
    <div class="bg-paper-card border border-hairline rounded-lg shadow-sm p-3.5 min-w-0 animate-rise-in">
      <div class="flex items-center justify-between gap-2 mb-1.5">
        <span class="text-[0.65rem] font-semibold uppercase tracking-wider text-ink-muted truncate">
          {label}
        </span>
        {icon && <span class="text-ink-muted/70 shrink-0">{icon}</span>}
      </div>
      <div class={`tnum text-xl font-semibold leading-tight truncate ${tones[tone]}`}>{value}</div>
      {hint && <div class="text-[0.72rem] text-ink-muted mt-1 truncate">{hint}</div>}
      {trend && (
        <div class={`text-[0.72rem] mt-1 ${trend.up ? 'text-moss' : 'text-cinnabar'}`}>
          {trend.up ? '▲' : '▼'} {trend.value}
        </div>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Badge
// ---------------------------------------------------------------------------

type BadgeTone = 'neutral' | 'seal' | 'moss' | 'cinnabar' | 'amber';

const BADGE_TONES: Record<BadgeTone, string> = {
  neutral: 'bg-ink/6 text-ink-muted border-ink/10',
  seal: 'bg-seal/10 text-seal border-seal/25',
  moss: 'bg-moss/10 text-moss border-moss/25',
  cinnabar: 'bg-cinnabar/10 text-cinnabar border-cinnabar/25',
  amber: 'bg-amber-500/10 text-amber-700 dark:text-amber-400 border-amber-500/25',
};

export function Badge({
  children,
  tone = 'neutral',
  dot,
}: {
  children: ComponentChildren;
  tone?: BadgeTone;
  dot?: boolean;
}) {
  return (
    <span
      class={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded-xs border text-[0.68rem] font-medium leading-tight whitespace-nowrap ${BADGE_TONES[tone]}`}
    >
      {dot && <span class="w-1.5 h-1.5 rounded-full bg-current opacity-70" />}
      {children}
    </span>
  );
}

// statusTone maps invoice/project status onto the badge palette in one place,
// so a paid invoice is the same green everywhere it appears.
export function statusTone(status: string): BadgeTone {
  switch (status) {
    case 'paid':
    case 'completed':
    case 'active':
      return 'moss';
    case 'sent':
    case 'lead':
      return 'seal';
    case 'overdue':
    case 'cancelled':
      return 'cinnabar';
    case 'draft':
      return 'amber';
    default:
      return 'neutral';
  }
}

// ---------------------------------------------------------------------------
// Field / inputs
// ---------------------------------------------------------------------------

const INPUT_BASE =
  'w-full bg-paper border border-hairline rounded-sm px-2.5 py-1.5 text-sm text-ink ' +
  'placeholder:text-ink-muted/60 transition-colors duration-fast ' +
  'focus:border-seal focus:ring-2 focus:ring-seal/15 outline-none';

export function Field({
  label,
  children,
  hint,
  required,
  class: cls,
}: {
  label: string;
  children: ComponentChildren;
  hint?: string;
  required?: boolean;
  class?: string;
}) {
  return (
    <label class={`block ${cls ?? ''}`}>
      <span class="block text-[0.7rem] font-medium text-ink-light mb-1">
        {label}
        {required && <span class="text-cinnabar ml-0.5">*</span>}
      </span>
      {children}
      {hint && <span class="block text-[0.68rem] text-ink-muted mt-1">{hint}</span>}
    </label>
  );
}

export function Input(props: JSX.InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} class={`${INPUT_BASE} ${props.class ?? ''}`} />;
}

export function TextArea(props: JSX.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea {...props} class={`${INPUT_BASE} resize-y ${props.class ?? ''}`} />;
}

export function Select({
  value,
  onChange,
  children,
  class: cls,
}: {
  value: string;
  onChange: (v: string) => void;
  children: ComponentChildren;
  class?: string;
}) {
  return (
    <div class={`relative ${cls ?? ''}`}>
      <select
        value={value}
        onChange={e => onChange((e.currentTarget as HTMLSelectElement).value)}
        class={`${INPUT_BASE} appearance-none pr-8 cursor-pointer`}
      >
        {children}
      </select>
      <ChevronDown
        size={14}
        class="absolute right-2.5 top-1/2 -translate-y-1/2 pointer-events-none text-ink-muted"
      />
    </div>
  );
}

// Toggle is the switch used for retainer on/off and expense flags.
export function Toggle({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label?: string;
  disabled?: boolean;
}) {
  return (
    <label class={`inline-flex items-center gap-2 ${disabled ? 'opacity-50' : 'cursor-pointer'}`}>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        class={`relative w-9 h-5 rounded-full transition-colors duration-fast shrink-0 ${
          checked ? 'bg-moss' : 'bg-ink/20'
        }`}
      >
        <span
          class={`absolute top-0.5 w-4 h-4 rounded-full bg-white shadow transition-all duration-fast ${
            checked ? 'left-[1.15rem]' : 'left-0.5'
          }`}
        />
      </button>
      {label && <span class="text-sm text-ink-light select-none">{label}</span>}
    </label>
  );
}

export function Checkbox({
  checked,
  onChange,
  label,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label: string;
}) {
  return (
    <label class="inline-flex items-center gap-2 cursor-pointer select-none">
      <span
        onClick={() => onChange(!checked)}
        class={`w-4 h-4 rounded-xs border flex items-center justify-center transition-colors duration-fast ${
          checked ? 'bg-seal border-seal' : 'bg-paper border-hairline hover:border-seal/50'
        }`}
      >
        {checked && <Check size={11} strokeWidth={3.5} class="text-on-seal" />}
      </span>
      <span class="text-sm text-ink-light" onClick={() => onChange(!checked)}>
        {label}
      </span>
    </label>
  );
}

// ---------------------------------------------------------------------------
// Modal
// ---------------------------------------------------------------------------

export function Modal({
  title,
  subtitle,
  onClose,
  children,
  footer,
  size = 'md',
}: {
  title: string;
  subtitle?: string;
  onClose: () => void;
  children: ComponentChildren;
  footer?: ComponentChildren;
  size?: 'sm' | 'md' | 'lg';
}) {
  const [closing, setClosing] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  const closingRef = useRef(false);

  // Every close path (Esc, backdrop, the X) routes through requestClose so the
  // exit animation always plays before unmount.
  const requestClose = () => {
    if (closingRef.current) return;
    closingRef.current = true;
    setClosing(true);
    timer.current = setTimeout(() => onCloseRef.current(), 150);
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        requestClose();
      }
    };
    window.addEventListener('keydown', onKey);
    document.body.style.overflow = 'hidden';
    return () => {
      window.removeEventListener('keydown', onKey);
      document.body.style.overflow = '';
      if (timer.current) clearTimeout(timer.current);
    };
  }, []);

  const widths = { sm: 'max-w-md', md: 'max-w-2xl', lg: 'max-w-4xl' } as const;

  return (
    <div
      class={`fixed inset-0 z-50 flex items-start justify-center overflow-y-auto p-4 sm:p-8 bg-ink/35 backdrop-blur-[2px] ${
        closing ? 'animate-fade-out' : 'animate-fade-in'
      }`}
      onClick={e => {
        if (e.target === e.currentTarget) requestClose();
      }}
    >
      <div
        class={`w-full ${widths[size]} bg-paper-card border border-hairline rounded-lg shadow-xl my-auto ${
          closing ? 'animate-pop-out' : 'animate-pop-in'
        }`}
        role="dialog"
        aria-modal="true"
      >
        <header class="flex items-start justify-between gap-4 px-5 py-3.5 border-b border-hairline">
          <div class="min-w-0">
            <h2 class="text-base font-semibold text-ink truncate">{title}</h2>
            {subtitle && <p class="text-xs text-ink-muted mt-0.5">{subtitle}</p>}
          </div>
          <IconButton title="Close" onClick={requestClose}>
            <X size={16} />
          </IconButton>
        </header>
        <div class="px-5 py-4">{children}</div>
        {footer && (
          <footer class="flex items-center justify-end gap-2 px-5 py-3 border-t border-hairline bg-paper/60 rounded-b-lg">
            {footer}
          </footer>
        )}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Table
// ---------------------------------------------------------------------------

export function Table({
  head,
  children,
  empty,
  colspan,
}: {
  head: (string | { label: string; align?: 'left' | 'right' | 'center'; class?: string })[];
  children: ComponentChildren;
  empty?: string;
  colspan?: number;
}) {
  const cols = colspan ?? head.length;
  const hasRows = Array.isArray(children) ? children.flat().filter(Boolean).length > 0 : !!children;
  return (
    <div class="overflow-x-auto -mx-1 px-1">
      <table class="w-full border-collapse text-sm">
        <thead>
          <tr class="border-b border-hairline">
            {head.map((h, i) => {
              const label = typeof h === 'string' ? h : h.label;
              const align = typeof h === 'string' ? 'left' : (h.align ?? 'left');
              const extra = typeof h === 'string' ? '' : (h.class ?? '');
              const alignCls =
                align === 'right' ? 'text-right' : align === 'center' ? 'text-center' : 'text-left';
              return (
                <th
                  key={i}
                  class={`py-1.5 px-2 text-[0.65rem] font-semibold uppercase tracking-wider text-ink-muted ${alignCls} ${extra}`}
                >
                  {label}
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody class="divide-y divide-hairline/60">{children}</tbody>
      </table>
      {!hasRows && empty && (
        <div class="text-center text-sm text-ink-muted py-8 px-4">{empty}</div>
      )}
      {cols === 0 && null}
    </div>
  );
}

export function Td({
  children,
  align = 'left',
  class: cls,
  mono,
}: {
  children: ComponentChildren;
  align?: 'left' | 'right' | 'center';
  class?: string;
  mono?: boolean;
}) {
  const alignCls = align === 'right' ? 'text-right' : align === 'center' ? 'text-center' : 'text-left';
  return (
    <td class={`py-2 px-2 align-middle ${alignCls} ${mono ? 'tnum' : ''} ${cls ?? ''}`}>
      {children}
    </td>
  );
}

// ---------------------------------------------------------------------------
// Empty state
// ---------------------------------------------------------------------------

export function Empty({
  icon,
  title,
  children,
  action,
}: {
  icon?: ComponentChildren;
  title: string;
  children?: ComponentChildren;
  action?: ComponentChildren;
}) {
  return (
    <div class="flex flex-col items-center justify-center text-center py-12 px-6 animate-fade-in">
      {icon && <div class="text-ink-muted/40 mb-3">{icon}</div>}
      <p class="text-sm font-medium text-ink-light">{title}</p>
      {children && <p class="text-xs text-ink-muted mt-1 max-w-sm leading-relaxed">{children}</p>}
      {action && <div class="mt-4">{action}</div>}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Toast
// ---------------------------------------------------------------------------

export type ToastLevel = 'success' | 'error' | 'info';
export interface ToastItem {
  id: number;
  level: ToastLevel;
  message: string;
}

let toastSeq = 0;
type ToastListener = (t: ToastItem) => void;
const toastListeners = new Set<ToastListener>();

export function toast(level: ToastLevel, message: string) {
  const item: ToastItem = { id: ++toastSeq, level, message };
  toastListeners.forEach(fn => fn(item));
}

export function ToastStack() {
  const [items, setItems] = useState<ToastItem[]>([]);

  useEffect(() => {
    const listener: ToastListener = t => {
      setItems(prev => [...prev, t]);
      // Errors linger; successes get out of the way.
      const ttl = t.level === 'error' ? 6000 : 3000;
      setTimeout(() => setItems(prev => prev.filter(x => x.id !== t.id)), ttl);
    };
    toastListeners.add(listener);
    return () => {
      toastListeners.delete(listener);
    };
  }, []);

  const icons = {
    success: <Check size={14} class="text-moss shrink-0" />,
    error: <AlertTriangle size={14} class="text-cinnabar shrink-0" />,
    info: <Info size={14} class="text-seal shrink-0" />,
  } as const;

  const borders = {
    success: 'border-moss/30',
    error: 'border-cinnabar/35',
    info: 'border-seal/30',
  } as const;

  return (
    <div class="fixed bottom-4 right-4 z-[60] flex flex-col gap-2 items-end pointer-events-none">
      {items.map(t => (
        <div
          key={t.id}
          class={`pointer-events-auto flex items-start gap-2 max-w-sm px-3 py-2 rounded-md bg-paper-card border shadow-lg animate-slide-in-right ${borders[t.level]}`}
        >
          <span class="mt-0.5">{icons[t.level]}</span>
          <span class="text-sm text-ink-light leading-snug">{t.message}</span>
        </div>
      ))}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Confirm
// ---------------------------------------------------------------------------

// confirmDialog is a promise-based confirmation built on Modal, so destructive
// actions can be confirmed inline without a browser confirm().
export function ConfirmModal({
  title,
  message,
  confirmLabel = 'Delete',
  onConfirm,
  onCancel,
  danger = true,
}: {
  title: string;
  message: string;
  confirmLabel?: string;
  onConfirm: () => void;
  onCancel: () => void;
  danger?: boolean;
}) {
  return (
    <Modal
      title={title}
      onClose={onCancel}
      size="sm"
      footer={
        <>
          <Button variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
          <Button variant={danger ? 'danger' : 'primary'} onClick={onConfirm}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      <p class="text-sm text-ink-light leading-relaxed">{message}</p>
    </Modal>
  );
}

// ---------------------------------------------------------------------------
// Progress bar
// ---------------------------------------------------------------------------

export function Progress({
  value,
  max,
  tone = 'seal',
}: {
  value: number;
  max: number;
  tone?: 'seal' | 'moss' | 'cinnabar';
}) {
  const pctVal = max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0;
  const tones = { seal: 'bg-seal', moss: 'bg-moss', cinnabar: 'bg-cinnabar' } as const;
  return (
    <div class="w-full h-1.5 rounded-full bg-ink/8 overflow-hidden">
      <div
        class={`h-full rounded-full ${tones[tone]} transition-[width] duration-500 origin-left animate-grow-x`}
        style={{ width: `${pctVal}%` }}
      />
    </div>
  );
}

// ---------------------------------------------------------------------------
// Section header used at the top of every page
// ---------------------------------------------------------------------------

export function PageHeader({
  title,
  subtitle,
  actions,
}: {
  title: string;
  subtitle?: string;
  actions?: ComponentChildren;
}) {
  return (
    <div class="flex items-start justify-between gap-4 mb-5 flex-wrap">
      <div class="min-w-0">
        <h1 class="font-serif text-2xl font-semibold text-ink leading-tight">{title}</h1>
        {subtitle && <p class="text-sm text-ink-muted mt-1">{subtitle}</p>}
      </div>
      {actions && <div class="flex items-center gap-2 flex-wrap no-print">{actions}</div>}
    </div>
  );
}
