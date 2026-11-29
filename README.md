<div align="center">

<img src="web/public/favicon.svg" width="72" height="72" alt="Countnumbas">

# Countnumbas

**Accounting for a small studio. Yours, on your machine, in one binary.**

Clients, projects billed in halves, monthly retainers, expenses, invoices and
real PDF statements, behind one password and no cloud.

[Quick start](#quick-start) · [What it does](#what-it-does) · [PDF appearance](#pdf-appearance) · [Security](#security) · [Development](#development)

</div>

---

![The dashboard](assets/dashboard.png)

Revenue, recurring income, what is owed and the shape of the year, before any
table is read.

## Why it exists

Spreadsheets get the arithmetic right and the decisions wrong. QuickBooks and
Xero get every business on earth and therefore no business in particular. This
is the opposite bet: **an opinionated tool for one kind of work**, where
half-billing, monthly retainers and a cost-per-job are first-class ideas rather
than a workaround you build out of "classes" and "tracking categories".

It runs where your books live. One Go binary, one JSON ledger, no account to
create, no subscription. The app makes no outbound calls unless you switch on
currency conversion, and then it calls exactly one free exchange-rate service and
nothing else. The whole onboarding is choosing a password.

## What it does

**Money in, properly split.** A project carries a fixed fee and bills in halves:
a deposit when you start, the balance when you finish. The two halves always sum
to the exact price: a fee of `1000.01` bills as `500.00` + `500.01`, never
losing a cent to rounding. Billing the balance marks the project complete.

**Recurring revenue you can switch off.** A retainer is a monthly fee per client.
"Bill this month" raises one invoice per active retainer and skips any month
already billed, so it is safe to click twice. Pausing stamps an end date so the
schedule stays truthful; resuming clears it. Nothing is silently deleted.

**Time, so a fee becomes a rate.** Log hours against a project and the app tells
you what the job *actually* paid per hour. A fixed-fee job can show a healthy
83% margin and still have paid £69/h against an £85 target. That gap is
invisible without hours, and it is the number that decides whether you take the
next job like it.

**Expenses with a chart of accounts.** Date, amount, tax paid, category, vendor,
whether it is deductible, billable, or recurring. Attribute a cost to a project
and it counts against that job's margin. Categories are yours to edit.

**Every change is recorded.** Each save appends to an append-only journal: which
record, which fields, old value → new value, the request that made it and when.
Prices keep dated history. Any single change can be undone, and undo never
erases history: it appends a compensating entry, so the record reads *"changed
to X"* then *"that change was undone"*.

## Twelve real statements

Generated on demand from the live ledger by a small zero-dependency PDF engine.

| Statement | What it answers |
|---|---|
| Profit & Loss | Revenue against costs, month by month, with a full-year total |
| Income Statement | Single-period statement with per-account shares of revenue |
| Expense Report | Every expense itemised, grouped, with deductible totals |
| Revenue by Client | Who paid what, invoiced vs collected, ranked, with concentration risk |
| Project Profitability | What each job earned against what it directly cost, and what it paid per hour |
| AR Aging | Outstanding invoices bucketed 1–30 / 31–60 / 61–90 / 90+ days |
| Tax Summary | Sales tax collected, input tax paid, net position, income-tax set-aside |
| Cash Flow | Money actually received against money spent, with a running total |
| Cash Forecast | Six months forward from contractual retainers and known costs |
| Business Insights | What to notice: concentration, eroding retainers, jobs below rate |
| Retainer Schedule | Active and ended retainers with monthly and annual value |
| Invoice | A single sendable invoice document |

Every statement honours a period: year, quarter, month, custom dates, or all
time. Revenue reports work on either an **accrual** (invoiced) or **cash**
(received) basis.

<div align="center">

<a href="examples/kami-profit-and-loss.pdf"><img src="assets/profit+loss.png" width="330" alt="Profit &amp; Loss, Kami look"></a>
<a href="examples/kami-cash-flow.pdf"><img src="assets/cashflow.png" width="330" alt="Cash Flow, Kami look"></a>

<sub><a href="examples/kami-profit-and-loss.pdf">Profit &amp; Loss</a> and
<a href="examples/kami-cash-flow.pdf">Cash Flow</a>, in the Kami look. Click either
to open the PDF.</sub>

</div>

## See the output

**[examples/](examples/)** holds every statement in both looks: 24 real PDFs
generated from one invented ledger. Start there if you want to see the exports
before running anything.

Regenerate them with `make examples`. The generator pins its document timestamp,
so re-running produces byte-identical files: a diff means the layout genuinely
changed.

## PDF appearance

Every statement and invoice exports in either of two looks. **Classic is the
default**: plain paper, Helvetica, boxed figures, exactly what an accountant
expects to receive.

**Kami** is the editorial alternative:

- parchment ground (`#f5f4ed`), ivory zebra stripes
- a single ink-blue accent (`#1B365D`) kept under 5% of the page: rules,
  eyebrows and headlines only
- serif type throughout, weights 400/500, never a heavier bold
- wide-tracked small caps for section labels, dotted hairline rules
- chromeless metric figures instead of boxed cards
- **three charts, and only where they add a dimension**

Switch it in **Settings → PDF appearance**. Any single download can override it
with `?style=classic` or `?style=kami` on the report URL, so sharing one plain
copy never means changing your setting.

Both styles are generated by the same code path: a statement body never branches
on style, it asks the theme for "the accent colour" and gets whatever that style
says an accent is. The two looks are structurally identical, so they can never
disagree about a number.

### Charts, and the ones we left out

| Statement | Chart | Why it earns its place |
|---|---|---|
| Profit & Loss | revenue vs expenses trend | the *shape* of the year: when it peaked, which way it is heading |
| Expense Report | spend composition bars | proportions are easier to judge as lengths than as percentages |
| Cash Flow | cumulative cash line | a running balance is exactly what a table conveys badly |

Three deliberate omissions, because a chart that restates the text is decoration:

- **no chart for a single active month**: a trend line through one point
  restates one number;
- **no chart on the aging report**: the table already carries a share column;
- **no chart on the income statement**: the per-account percentages are already
  proportional.

Every chart is captioned with an **insight derived from the data**, never
asserted ("Peak month was Jun 2025 at £11,800"), and every mark is drawn from the
same numbers the table prints, so a bar can never disagree with a figure.

## Quick start

```bash
make build        # builds the UI, embeds it, compiles one binary
./countnumbas     # → http://127.0.0.1:9002
```

The first password you enter becomes the login. There is no default password and
no account to create. That is the whole onboarding.

To explore before entering your own books: **Settings → Load demo data** seeds a
coherent year of sample agency books. **Wipe ledger** clears it again while
keeping your settings and password.

## Install as a service (starts on boot)

```bash
./scripts/install.sh              # build, install, enable, start
./scripts/install.sh --uninstall  # stop and remove (your data is kept)
```

This installs a **systemd user service** and enables lingering, so it survives
logout and starts at boot.

```bash
systemctl --user status countnumbas
journalctl --user -u countnumbas -f
```

## Where your data lives

```
~/.countnumbas/
├── ledger.json      # clients, projects, retainers, invoices, expenses, settings
├── history.jsonl    # append-only audit trail
└── auth/
    ├── credentials.json   # PBKDF2-SHA256 hash of the login, never the password
    └── session.key        # HMAC key for signed cookies
```

Override with `-data /some/dir` or `COUNTNUMBAS_DATA=/some/dir`. The ledger is
written atomically (temp file, fsync, rename), so a crash mid-save cannot leave
a half-written book. **Settings → Export** downloads the whole ledger as JSON at
any time. Your data is never locked in.

## Options

```
-addr 127.0.0.1:9002   address to listen on (loopback by default)
-data DIR              data directory (default ~/.countnumbas)
-open                  open the app in a browser on start
-set-password PASS     set the login password and exit (for scripts/recovery)
-no-auth               disable the password gate (development only)
-print-data            print the data directory and exit
-version               print the version and exit
```

## Security

A single-user tool for one machine, and the model is sized for that honestly:

- **One password**, hashed with PBKDF2-SHA256 (210,000 iterations), compared in
  constant time. The plaintext is never stored or transmitted.
- **Signed session cookies** (HMAC-SHA256, `HttpOnly`, `SameSite=Strict`,
  30-day expiry). The signing key persists, so a redeploy does not log you out.
- **Login throttling**: five failed attempts lock that address out for five
  minutes.
- **Loopback binding by default**: the ledger is not reachable from the network.
- **No outbound calls by default.** Multi-currency conversion is off until you
  enable it in Settings. The only code that can reach the internet is
  `internal/fx`, and it exists solely to fetch a rate from
  [Frankfurter](https://frankfurter.dev) (ECB reference data, no key, no account).
  Nothing else in the app contacts anything, and no telemetry is sent ever.
- **Encrypted at rest.** `ledger.json` and `history.jsonl` are sealed with
  **AES-256-GCM**, keyed by **Argon2id** (64 MiB, t=3, p=4) over your password.
  The key exists only in memory, so a restart returns the app locked and a
  stolen disk yields nothing readable.

A note on why GCM rather than the XTS mode LUKS uses: XTS is a disk-sector mode
with no authentication. A single flipped bit decrypts to silent garbage, which
in a ledger is worse than a hard failure. GCM gives the same 256-bit strength
and makes tampering detectable, including tampering with the stored KDF
parameters, since the header is authenticated as additional data.

It is not hardened for exposure to the open internet, and does not pretend to
be. For remote access, put it behind a VPN or an authenticating reverse proxy.

## Development

```bash
make dev     # prints the two commands: `go run . -no-auth` + `cd web && bun run dev`
make check   # go vet + tsc --noEmit + go test ./...
make test    # go test ./...
```

```
main.go              flags, embed, server bootstrap
embed.go             //go:embed all:dist
internal/store       the ledger: atomic JSON, audit journal, int64 cents
internal/auth        PBKDF2 credential file, signed sessions, throttling
internal/crypto      AES-256-GCM at rest, Argon2id key derivation
internal/pdf         zero-dependency PDF writer (Helvetica, WinAnsi, tables)
internal/reports     ledger aggregations + the twelve statements
internal/server      HTTP API, auth middleware, SPA serving
web/                 Preact + Tailwind UI
scripts/             systemd unit + install script
examples/            generated sample PDFs, committed for reference
assets/              the screenshots in this README
dist/                generated UI bundle, embedded into the binary
```

**Money is always integer cents** (`int64`) from storage to the wire format. No
float ever touches a monetary value. That class of bug is exactly what makes an
accounting tool untrustworthy.

**The PDF engine is ~1,500 lines with no dependencies.** It writes genuine
PDF 1.4 with a cross-reference table and Flate-compressed streams, uses the
base-14 faces with WinAnsi encoding, declares explicit `/Widths` so every reader
measures glyphs identically, paginates tables with repeated headers, and sets
document metadata as UTF-16BE so non-ASCII titles read correctly.

## Tests

`go test ./...` covers the parts where being wrong would be expensive:

- money formatting, parsing and thousands grouping
- period arithmetic, including leap-year February and Q4 year rollover
- accrual vs cash revenue, draft/void exclusion
- aging buckets (and that they sum to the outstanding total)
- the odd-price half-billing split summing exactly
- retainer run idempotency and the on/off switch
- every statement producing a valid PDF
- copy-on-write safety: a rejected write cannot mutate the live ledger
- auth: password persistence, session forgery/expiry, per-address throttling
- encryption: round trip, wrong password, ciphertext and header tamper
- audit trail: field diffs, deletions, rejected writes, sequence after restart
- undo: update/create/delete inverses, double-undo and superseded refusals
- axis rounding to the documented 1/2/2.5/5 step
- geometry: no ink outside the content column, chart labels reaching its edge
- the classic theme drawing zero chart geometry

Run with `-race` for the store and server packages.

---

<div align="center"><sub>Local only. No account, no telemetry. Makes no outbound calls unless you enable currency conversion. Licensed with AGPLv3, contact damien@nexuswebdev.net to inquire about a commercial license.</sub></div>
