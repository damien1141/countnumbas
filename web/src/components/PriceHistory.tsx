// A compact, read-only view of a record's price timeline and last write.
//
// This exists so a price change is a visible fact rather than a silent
// overwrite — the whole point of recording history.

import { useEffect, useState } from 'preact/hooks';
import { History, Loader2 } from 'lucide-preact';

import { getRecordHistory } from '../api';
import type { HistoryResponse } from '../types';
import { day, money } from '../format';
import type { PricePoint } from '../types';

export function PriceHistory({
  collection,
  id,
  points,
  currency,
}: {
  collection: 'retainers' | 'projects';
  id: string;
  points?: PricePoint[];
  currency: string;
}) {
  const [history, setHistory] = useState<HistoryResponse | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    if (!open || history) return;
    let alive = true;
    getRecordHistory(collection, id)
      .then(r => {
        if (alive) setHistory(r);
      })
      .catch(() => {
        if (alive) setHistory({ changes: [], count: 0 });
      });
    return () => {
      alive = false;
    };
  }, [open, history, collection, id]);

  if (!points || points.length === 0) return null;

  const changes = history?.changes.filter(c => c.action === 'update') ?? [];

  return (
    <div class="mt-2">
      <button
        onClick={() => setOpen(!open)}
        class="inline-flex items-center gap-1.5 text-[0.68rem] text-ink-muted hover:text-seal transition-colors duration-fast"
      >
        <History size={12} />
        {open ? 'Hide' : 'Show'} price history ({points.length})
      </button>

      {open && (
        <div class="mt-2 border-l-2 border-hairline pl-3 space-y-1.5 animate-fade-in">
          {points.map((p, i) => {
            const prev = i > 0 ? points[i - 1] : undefined;
            const rose = prev ? p.amountCents > prev.amountCents : false;
            return (
              <div key={`${p.date}-${i}`} class="flex items-center justify-between gap-2 text-[0.72rem]">
                <span class="text-ink-muted">{day(p.date)}</span>
                <span class="flex items-center gap-1.5">
                  <span class="tnum text-ink-light">{money(p.amountCents, currency)}</span>
                  {prev && (
                    <span class={`text-[0.65rem] ${rose ? 'text-moss' : 'text-cinnabar'}`}>
                      {rose ? '▲' : '▼'} {money(Math.abs(p.amountCents - prev.amountCents), currency)}
                    </span>
                  )}
                </span>
                <span class="text-[0.62rem] text-ink-muted/70 shrink-0 w-20 text-right truncate">
                  {p.note ?? ''}
                </span>
              </div>
            );
          })}
          {history === null ? (
            <div class="flex items-center gap-1.5 text-[0.68rem] text-ink-muted pt-1">
              <Loader2 size={11} class="animate-spin" /> Loading changes…
            </div>
          ) : changes.length > 0 ? (
            <div class="text-[0.65rem] text-ink-muted pt-1 border-t border-hairline/60">
              {changes.length} recorded change{changes.length === 1 ? '' : 's'} in the audit trail
            </div>
          ) : null}
        </div>
      )}
    </div>
  );
}
