# Sample documents

Twenty-four PDFs, every statement in both looks, generated from the same invented
ledger ("Kiln & Co Web Studio", a small web design studio, year to date 2025).

These are **generated, not drawn by hand**. Regenerate them with:

```bash
go run ./cmd/examples
```

The generator pins its document timestamp, so regenerating produces
byte-identical files: a diff in git means the layout genuinely changed, not that
the clock moved. Open a PDF in any viewer, or click through on GitHub.

## The two looks

Everything below exists twice. `classic-*` is the default: plain paper,
Helvetica, boxed figures, no charts. `kami-*` is the editorial look: parchment
ground, serif type, one ink-blue accent, dotted rules and three charts.

| Statement | Classic (default) | Kami (editorial) |
|---|---|---|
| Profit & Loss | [classic](classic-profit-and-loss.pdf) | [kami](kami-profit-and-loss.pdf) |
| Income Statement | [classic](classic-income-statement.pdf) | [kami](kami-income-statement.pdf) |
| Expense Report | [classic](classic-expense-report.pdf) | [kami](kami-expense-report.pdf) |
| Revenue by Client | [classic](classic-revenue-by-client.pdf) | [kami](kami-revenue-by-client.pdf) |
| Project Profitability | [classic](classic-project-profitability.pdf) | [kami](kami-project-profitability.pdf) |
| Accounts Receivable Aging | [classic](classic-aging.pdf) | [kami](kami-aging.pdf) |
| Tax Summary | [classic](classic-tax-summary.pdf) | [kami](kami-tax-summary.pdf) |
| Cash Flow | [classic](classic-cash-flow.pdf) | [kami](kami-cash-flow.pdf) |
| Cash Forecast | [classic](classic-cash-forecast.pdf) | [kami](kami-cash-forecast.pdf) |
| Business Insights | [classic](classic-insights.pdf) | [kami](kami-insights.pdf) |
| Retainer Schedule | [classic](classic-retainer-schedule.pdf) | [kami](kami-retainer-schedule.pdf) |
| Invoice | [classic](classic-invoice.pdf) | [kami](kami-invoice.pdf) |

Switch between them in **Settings → PDF appearance**. Any single download can
override the saved setting with `?style=classic` or `?style=kami`.

## What to look for

**The numbers are identical in both themes.** The two looks share one code path:
a statement asks the theme for "the accent colour", it never branches on style,
so they can never disagree about a figure. Compare any pair above and the totals
match exactly.

**Charts appear only where they add a dimension** (Kami only):

- `kami-profit-and-loss.pdf`: the revenue-vs-expenses trend, showing when the
  year peaked
- `kami-expense-report.pdf`: spend composition as ranked bars
- `kami-cash-flow.pdf`: the cumulative cash line, which a table conveys badly

`kami-project-profitability.pdf` carries no chart: it has more to say in its
columns. Note the Shopify build: 83% margin, but £69/h against an £85 target,
called out in prose underneath.

There is deliberately **no chart** on the aging report (its table already carries
a share column), on the income statement (the percentages are already
proportional), or on any month-by-month view with fewer than three active months
(a trend through one point restates one number).

**Classic contains zero chart geometry**: no curves, no plots. That is asserted
in `internal/reports/charts_test.go`, not just intended.

## The data

Invented, on purpose. Three clients, three projects (two completed, one active
and billed in halves), three retainers (two running, one ended mid-year), 21
invoices, 10 expenses. Two invoices are left open and overdue so the aging report
has something real to say.

Nothing in these files belongs to a real person or business.
