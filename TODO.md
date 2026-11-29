# Countnumbas: what's next

Nothing in flight. Everything below is a note to future-me, not a backlog.

## Where this could go

The app is deliberately opinionated about one business shape: a small studio
with fixed-fee projects billed in halves, monthly retainers, and costs that
belong to a job. That specificity is the advantage. QuickBooks and Xero serve
every business on earth and therefore none in particular, which is exactly why
"bill this project 50/50" is native here and a workaround there.

If it grows, the version worth building is **not** "accounting + CRM + assets".
A module for everything assumes nothing, and assuming nothing is how these tools
turn into the thing we are trying to beat. The version worth building is the
same opinionated core, one domain deeper:

- **Invoice → contract.** Retainers are recurring revenue. The next layer is the
  agreement behind them: term, notice period, what triggers a rate review.
- **Expense → asset.** A £1,499 display is currently a cost. With depreciation
  and a useful-life field it becomes an asset, which is a real accounting
  difference and a small amount of code.
- **Project → pipeline.** Lead-status projects exist but carry no dates or
  probabilities. A pipeline that can honestly feed the cash forecast (which is
  currently commitments-only, on purpose) needs those before it means anything. (kanban board????)

Each of those extends a shape that already exists. None of them is a new module.

## What is already hard to retrofit, and is done

The reason a bigger version is even plausible:

- append-only audit journal with field-level diffs, plus reversible changes
- dated price history on retainers and projects
- integer cents from storage to wire, with no float on any monetary value
- encryption at rest, key held only in memory, idle auto-lock
- import/export that refuses to destroy books without a backup
- a PDF engine with no dependencies and geometry tests that measure output

These are the parts that are miserable to add later. Breadth is cheap to add and
expensive to maintain; depth is the opposite, and it is the side this codebase is
already on.

## Known rough edges

Not bugs, just honest limitations:

- The PDF engine is hand-positioned, so every new statement is coordinate
  arithmetic. `internal/pdf/box.go` exists to make that safe; prefer it over
  computing an x by hand.
- `htmltopdf_examples/` was tried and deleted. `boxesandglue/htmlbag` is a real
  pure-Go CSS engine, but it has no flexbox and no `text-transform`, and the
  output was worse than the hand-built engine. Do not revisit without a reason.
- Charts are Kami-only by design (`Theme.Charts`). Classic must stay chart-free
  and byte-identical; a test enforces it.

## Deliberately not building

Bank feeds (per-country regulatory grind), payroll, multi-user permissions,
jurisdiction-specific compliance (MTD, e-invoicing). Their moat is partnerships
and lawyers, not code.

## Notes from a later pass

- **Multi-currency is opt-in and off by default.** The app makes no outbound
  calls unless `fxEnabled` is set; when off, nothing reaches the network.
  Conversion happens once at entry and the result is stored in home-currency
  cents, so every downstream calculation stays integer arithmetic in one
  currency. The original amount and the rate used are kept beside it, so an old
  expense still shows what the invoice actually said.
