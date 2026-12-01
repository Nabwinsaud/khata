# khata: domain rules

Every factory agent reads this file. If it disagrees with generic advice, this file wins.

## What khata is

khata is a shared expense tracker for small groups: flatmates splitting rent and groceries, friends
on a trip. Someone pays, khata records it, and everyone can see who owes whom. The currency is Nepali
rupees (NPR).

The thing that matters most is that **the numbers are always right**. If the balances are off by
even one paisa, people stop trusting the app. Speed and looks come after that.

## Glossary

- **Group**: a set of people sharing costs, like "Baneshwor flat" or "Pokhara trip". Has 2 or more members.
- **Member**: a person inside one group. Not a user account. There is no login yet.
- **Expense**: one payment made by one member for the group. It has an amount, who paid, and how it
  is split.
- **Share**: the part of an expense one member is responsible for.
- **Balance**: a member's net position in a group. Positive means they get money back, negative means
  they owe.
- **Settlement**: a payment between two members to pay back what one owes. (Not built yet.)
- **Paisa**: 1/100 of a rupee. All money in code is stored in paisa.

## Invariants (never break these)

1. **Money is `ledger.Paisa` (int64 paisa). Never float32 or float64**, not in code, JSON, or
   templates. The API takes amounts as strings like `"120.50"` and parses them with `ledger.ParseNPR`.
2. **The shares of an expense add up to exactly the expense amount.** Leftover paisa from rounding go
   to members in a fixed order (group member order), so results are repeatable.
3. **Balances in a group always add up to zero.**
4. **Recorded expenses are never edited or deleted in place.** A correction is a new reversing entry,
   so history stays readable.
5. **Every lookup is scoped to a group.** A member id or expense id from group A must never affect
   group B. Check that the payer and every share member belong to the group.
6. **A member with a non-zero balance cannot be removed** from a group.
7. Amounts must be positive and at most `ledger.MaxAmount` (Rs 10,00,000) per expense.

## High-risk areas

Any change here is `high` risk and needs a human to merge:

- `internal/ledger/`: money types, splitting, balances
- anything that changes how amounts are parsed, stored, or shown

Low risk: page layout and text, new read-only endpoints, logging, docs, tests that only add coverage.

## Architecture

- Go 1.22+, **standard library only**. Do not add a dependency unless the ticket asks for it.
- `cmd/khata/`: main, server setup.
- `internal/ledger/`: pure domain logic. No I/O, no time.Now, no randomness. Most tests go here.
- `internal/store/`: in-memory store behind a mutex. Returns copies, never internal slices.
- `internal/web/`: HTTP handlers. Routes use Go 1.22 patterns (`"POST /groups/{id}/expenses"`).
  - HTML routes return **full pages on GET** and **HTML fragments on POST** (HTMX swaps them in).
  - `/api/...` routes return JSON.
- `internal/web/templates/`: `html/template` files, embedded. HTMX is loaded from unpkg, pinned to 2.0.4.
  No build step, no npm, no JavaScript framework.

## Conventions

- Errors: sentinel errors in the package that owns the rule (`store.ErrUnknownPayer`). Handlers map
  `store.ErrNotFound` to 404, validation errors to 422, bad JSON to 400.
- User-facing amounts are always rendered through `Paisa.String()` ("Rs 1,250.50").
- Names in UI text: "gets back" / "owes" / "settled". Don't say "credit" or "debit".
- Tests are table-driven where it fits. Money logic gets property-style tests (loop over many
  amounts and group sizes and check the invariants).
- Logging with `log/slog`. Never log full request bodies.

## Running it

- `go run ./cmd/khata` serves on http://127.0.0.1:8080 (change it with `KHATA_ADDR`).
- `go test -race ./...` runs all tests.
- Data is in memory and is lost on restart. That is expected for now.

## Test data and environments

- No real environments yet. QA runs the app locally on `http://127.0.0.1:8080`.
- Use made-up names (Asha, Bikash, Chandra). There is no real customer data anywhere.

<!-- pack:money -->
### Money (pack: money)

- Amounts are integers in the smallest unit (cents, paisa) or an exact decimal type. Never float or double.
- Every amount carries its currency. Never add amounts in different currencies.
- Round once, at the edge (display or invoice line), with a stated rule. Splits must add back up to the total exactly; say who gets the remainder.
- Money movements are append-only records (ledger entries). Corrections are new entries, never edits or deletes.
- Charges and payouts are idempotent: a retry with the same idempotency key must not charge twice.
- Balances are derived from entries, or checked against them. A stored balance that can drift is a bug.
- Anything that moves money, changes prices or touches refunds is high risk and needs a human to merge.
<!-- /pack:money -->
