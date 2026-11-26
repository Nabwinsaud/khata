# KAN-3: Show who should pay whom

| | |
|---|---|
| Status | ⚙️ in progress |
| Ticket | [KAN-3](https://arsenalgopher.atlassian.net/browse/KAN-3) |
| Risk / size | high / small |
| Pull request | none yet |
| Merged commit | not merged |
| Time | 4.5 min |
| Cost | $1.95 |
| Retries | none |

## The ticket

The balances table says "Bikash owes Rs 250" but not who to pay. With 4+ people that's confusing. Show a short list of payments that would settle the whole group.
What to build
On the group page, under Balances, a "Settle up" section like:
Bikash pays Asha Rs 250.00

Chandra pays Asha Rs 120.50

Also add it to GET /api/groups/{id} as "settle_up": [{"from": "<member id>", "to": "<member id>", "amount": 25000}].
Rules
If everyone made those payments, every balance would be exactly zero.

Use as few payments as is reasonable (match the person who owes the most with the person owed the most, repeat).

Same balances must always give the same list (stable order).

Nobody pays themselves, no zero-amount payments.

If everyone is settled, show "Everyone is settled up."

Done when
tests check the rules above for lots of random balance sets, not just one example

the page and the API both show the list

## Spec written by the factory

<details><summary>Show spec</summary>

# Spec: KAN-3 Show who should pay whom (Settle up)

## Goal
The Balances table says who owes and who gets back, but not who should pay whom. With 4 or more people that is confusing. Under Balances, the group page will show a short, stable list of payments that would settle the whole group, for example `Bikash pays Asha Rs 250.00`. If nobody owes anything it shows `Everyone is settled up.` The same list is returned by `GET /api/groups/{id}` as `settle_up` so API clients get identical data. These are only suggestions: nothing is recorded, and no balances or expenses change.

## Definitions
- **Balance sheet**: `ledger.Sheet(g, expenses)`, the `[]ledger.Line` in group member order. This is the input.
- **Debtor**: a member whose balance is < 0. **Creditor**: a member whose balance is > 0.
- **Transfer**: one suggested payment `{From, To, Amount}`. Amount is `ledger.Paisa`, and the member ids belong to the group.

## Algorithm (normative)
`ledger.SettleUp(lines []Line) ([]Transfer, error)`:
1. If the balances in `lines` do not add up to 0, return `nil, ErrUnbalanced`. This is a defensive check; invariant 3 says it can't happen.
2. Work on a copy of the remaining balances, keyed by position in `lines` (group member order). Never change the input.
3. Loop:
   - Pick the debtor with the largest debt (most negative remaining balance). On a tie, pick the one that comes first in `lines`.
   - Pick the creditor with the largest remaining positive balance. On a tie, pick the one that comes first in `lines`.
   - If there is no debtor (and so no creditor), stop.
   - `amount = min(-debt, credit)`. Append `Transfer{From: debtor.ID, To: creditor.ID, Amount: amount}`. Add `amount` to the debtor's remaining balance and subtract it from the creditor's.
4. Return the transfers in the order they were made. When everyone is settled, return an empty non-nil slice, so JSON gives `[]` and not `null`.

Each step brings at least one member to zero, so there are at most `len(lines)-1` transfers. Use only integer `Paisa` arithmetic. No floats, no map iteration order (maps would make the output non-deterministic), and no randomness.

## Acceptance criteria
1. **Settles everyone exactly.** Given any zero-sum balance sheet, when `SettleUp` runs and every transfer is applied (From's balance += Amount, To's balance -= Amount), then every member's balance is exactly 0 paisa.
2. **No self-payments.** Given any zero-sum balance sheet, every transfer has `From != To`.
3. **No zero or negative amounts.** Every transfer has `Amount > 0`.
4. **Only debtors pay, only creditors receive, nobody overpays.** Every `From` had a negative starting balance and every `To` had a positive one. The total paid by a member equals exactly their debt, and the total received equals exactly their credit.
5. **Few payments.** Given a sheet of n members, the result has at most n-1 transfers, and at most (number of members with a non-zero balance) - 1 when that number is ≥ 1.
6. **Greedy matching.** Given balances Asha +370.50, Bikash -250.00, Chandra -120.50 (in that member order), the result is exactly `[Bikash→Asha 25000, Chandra→Asha 12050]`. Given a sheet where two debtors owe the same largest amount, the one earlier in member order pays first. The same tie rule applies to creditors.
7. **Stable.** Given the same balance sheet (same members, same order, same amounts), calling `SettleUp` many times returns the same list. The input slice is not modified.
8. **Settled group.** Given a sheet where every balance is 0 (including a group with no expenses), `SettleUp` returns an empty, non-nil slice and no error.
9. **Unbalanced input is rejected.** Given a sheet whose balances do not add up to 0, `SettleUp` returns `ErrUnbalanced` and no transfers.
10. **Property tests over random data.** A test generates at least 1,000 random zero-sum sheets with a fixed seed, so it is deterministic. Each sheet has 2 to 12 members, amounts from -MaxAmount to +MaxAmount, including sheets with zeros and ties. A second test builds balances from random expense histories via `SplitEqual` and `Balances`. Both assert AC1-AC5 and AC7 for every case. A single example is not enough.
11. **Group page shows the list.** Given a group where Asha paid Rs 300 split equally between Asha, Bikash and Chandra, when `GET /groups/{id}` is requested, then the response contains a `Settle up` heading under Balances and the lines `Bikash pays Asha Rs 100.00` and `Chandra pays Asha Rs 100.00`, in that order. Amounts go through `Paisa.String()`.
12. **Fragment refreshes.** Given the group page, when an expense is added with `POST /groups/{id}/expenses`, then the returned `ledger` fragment contains the updated Settle up section.
13. **Settled message on page.** Given a group with no expenses, or one where all balances are zero, the group page shows `Everyone is settled up.` and no payment lines.
14. **API shows the list.** Given the group from AC11, `GET /api/groups/{id}` returns JSON with `"settle_up": [{"from": "<bikash id>", "to": "<asha id>", "amount": 10000}, {"from": "<chandra id>", "to": "<asha id>", "amount": 10000}]`. `amount` is a JSON integer (paisa), never a float or string. The existing keys `group`, `expenses` and `balances` are unchanged.
15. **API settled group.** Given a group with no expenses, `GET /api/groups/{id}` returns `"settle_up": []` (not `null`).
16. **Unknown group.** `GET /api/groups/missing` still returns 404, and `GET /groups/missing` still returns 404.

## API / data changes
### `internal/ledger` (high risk)
```go
var ErrUnbalanced = errors.New("balances do not add up to zero")

// Transfer is one suggested payment that helps settle a group. It is not recorded.
type Transfer struct {
    From   string `json:"from"`   // member id paying
    To     string `json:"to"`     // member id receiving
    Amount Paisa  `json:"amount"` // paisa, > 0
}

func SettleUp(lines []Line) ([]Transfer, error)
```
- The function is pure: no I/O, no time, no randomness. It goes in `ledger.go` next to `Sheet`, or in a new `settle.go` in the same package.
- Name it `Transfer`, not `Settlement`. The glossary keeps "Settlement" for recorded payments, which are not built yet.

### `internal/web`
- Add `SettleUp []ledger.Transfer` to `groupView`. Fill it in `Server.view` from `ledger.SettleUp(v.Sheet)`. If it returns an error, return it wrapped (`fmt.Errorf("settle up: %w", err)`).
- In `view`, `store.ErrNotFound` is still the only error that means 404. Any other `view` error goes to a generic 500: `writeErr` already sends non-NotFound errors to 422, so the API path needs a 500 branch for `ErrUnbalanced`. Keep that mapping in one place, and don't send `err.Error()` for 500s. The HTML handlers currently send every `view` error to 404. For the unbalanced case they should return a plain 500 instead. This is a defensive path only.
- `apiGroup` response adds the key `"settle_up": v.SettleUp`.
- No new routes. No store changes. No schema or migration (data is in memory).

## UI changes
`internal/web/templates/group.html`, inside `{{define "ledger"}}`, directly after the Balances table and before Expenses:
```html
<h2>Settle up</h2>
{{if .SettleUp}}
<ul>
  {{range .SettleUp}}<li>{{name $.Group .From}} pays {{name $.Group .To}} {{.Amount}}</li>{{end}}
</ul>
{{else}}<p class="muted">Everyone is settled up.</p>{{end}}
```
- It sits inside `#ledger`, so the existing HTMX swap after adding an expense refreshes it. No new JS.
- Wording: "pays". Don't use "credit" or "debit". Amounts render through `Paisa.String()` ("Rs 250.00").
- States: there is no loading state (server-rendered). The empty state is "Everyone is settled up." An error can't happen for valid data; the defensive 500 is described above.
- Accessibility: a real `<h2>` heading and a semantic `<ul>` list. Text only, no meaning carried by color alone.

## Out of scope
- Recording settlements or marking a payment as done (the Settlement feature).
- Optimal minimum-transfer algorithms. The greedy match from the ticket is enough.
- Editing or removing members, and multi-currency.
- Any change to how amounts are parsed, stored, split or how balances are calculated.
- Any change to the existing `balances` JSON shape.

## Test plan
- **Unit tests in `internal/ledger/ledger_test.go`** (or `settle_test.go`):
  - Table-driven examples: AC6 (the ticket example and both tie cases), AC8 (all zeros and an empty sheet), AC9 (unbalanced).
  - Property test with seeded `math/rand` (deterministic): at least 1,000 random zero-sum sheets with 2 to 12 members. Include forced ties, zero balances, and extremes near ±MaxAmount × members, staying within int64. Assert AC1-AC5 and AC7 (call twice and compare with `reflect.DeepEqual`; check the input is unchanged). Seeded `math/rand` in tests is fine: it isn't security-related, and production code uses no randomness.
  - Property test from random expense histories through `SplitEqual` and `Balances`, using `Sheet` with a `Group`. Same assertions.
- **Handler tests in `internal/web/web_test.go`** (httptest through `Routes()`):
  - AC11: GET page contains the heading and the lines in order.
  - AC12: the POST expense fragment contains a Settle up line.
  - AC13: a new group shows "Everyone is settled up."
  - AC14: decode the API JSON and check `settle_up` from, to and amount (as integers) for the AC11 group.
  - AC15: the raw body of a new group's API response contains `"settle_up":[]`.
  - AC16: existing 404 tests still pass.
- **e2e**: optional. The handler tests cover the page through the real router. If the e2e stage runs, one journey is enough: create a group of 3, add an expense, see the Settle up lines, then a new group shows "Everyone is settled up."
- Run `go test -race -count=1 ./...`, `go vet ./...` and `gofmt -l .`.

## Risks
- **High (domain harness):** this adds code to `internal/ledger/`, the money logic. A human must merge.
- Non-deterministic output if the code iterates over the `Balances` map. It must iterate over `lines` (member order).
- A JSON `null` instead of `[]` for a settled group if a nil slice is returned. AC15 guards this.
- int64 overflow is not realistic (MaxAmount per expense, in-memory data), but property-test generators must keep sums within int64.
- The HTML handlers currently treat every `view` error as 404. The new error path must not hide a ledger bug as 'not found' on the API.

</details>

## Stages

| Stage | Try | Result | Time | Cost | What happened |
|---|---|---|---|---|---|
| Intake | 1 | ✅ pass | 13 s | $0.15 | intake: KAN-3 is clear enough to spec and build. It adds a 'Settle up' list of who pays whom, on the group page and as 'settle_up' in GET /… |
| Worktree | 1 | ✅ pass | 0 s | $0.00 | worktree .factory/worktrees/jira-kan-3 on factory/jira-kan-3 from main |
| Spec | 1 | ✅ pass | 1.2 min | $0.46 | spec-writer: Wrote the spec for KAN-3, 'Settle up'. A new pure function `ledger.SettleUp` takes the balance sheet and returns a short list … |
| Build | 1 | ✅ pass | 3.1 min | $1.33 | backend-builder: Added ledger.SettleUp in a new internal/ledger/settle.go, with Transfer and ErrUnbalanced. It pairs the member who owes th… |

## What each agent said

### Intake #1: intake ✅ `pass`

KAN-3 is clear enough to spec and build. It adds a 'Settle up' list of who pays whom, on the group page and as 'settle_up' in GET /api/groups/{id}. It needs no logins, floats or in-place edits, so nothing in it triggers a reject or needs_human. The settle-up computation is new money logic. It turns balances into payments whose amounts must exactly zero out every balance, so it belongs in internal/ledger/. The domain harness marks that package as high risk, which means a human has to merge. The change is also small and self-contained. It is a pure function (greedy matching of the biggest debtor with the biggest creditor, with a deterministic tie-break on member order), one template section, and one JSON field. The spec writer should pin down three things. First, the tie-break rule for equal balances, using group member order. Second, 'amount' in the API JSON is an integer in paisa, as the ticket example shows, which differs from the string amounts used on input. Third, the page should render amounts through Paisa.String(), using the wording 'pays' and 'Everyone is settled up.'. Tests should be property-style over many random balance sets. They should check that applying the payments zeroes every balance, that nobody pays themselves, that there are no zero amounts, and that the same input always gives the same list.

### Spec #1: spec-writer ✅ `pass`

Wrote the spec for KAN-3, 'Settle up'. A new pure function `ledger.SettleUp` takes the balance sheet and returns a short list of payments. It repeatedly matches the member who owes the most with the member owed the most, and breaks ties by group member order so the same balances always give the same list. The group page shows the list in a 'Settle up' section under Balances. Because that section sits inside the `ledger` fragment, it also refreshes after an expense is added. `GET /api/groups/{id}` gains a `settle_up` array of {from, to, amount} where amount is integer paisa. Tests are property-style: seeded random zero-sum balance sets and random expense histories, checking that payments zero every balance, nobody pays themselves, no amount is zero, only debtors pay and only creditors receive, there are at most n-1 payments, and the output is the same every time. There are also handler tests for the page and the API. Risk stays high because this touches internal/ledger. No product questions are open. The ticket's example format and empty-state text are used as written.

### Build #1: backend-builder ✅ `pass`

Added ledger.SettleUp in a new internal/ledger/settle.go, with Transfer and ErrUnbalanced. It pairs the member who owes the most with the member owed the most and repeats, using integer Paisa only. Ties go to whoever comes first in member order. A settled group gives an empty list (not null), unbalanced input returns ErrUnbalanced, and the input is never changed. In web, Server.view fills groupView.SettleUp and wraps any error as 'settle up: %w'. GET /api/groups/{id} now includes 'settle_up'. The group page has a Settle up section (an h2 heading and a list, or 'Everyone is settled up.') inside the ledger fragment, so adding an expense refreshes it. Error mapping now lives in one function, errorStatus: not found gives 404, ErrUnbalanced gives 500 with a generic body, anything else gives 422. The HTML handlers now return 404 only for not found and a plain 500 otherwise. Tests were written first. The full test suite, vet and gofmt are clean. Two commits on factory/jira-kan-3.

### Build #1: frontend-builder ✅ `pass`

khata has no separate frontend (no frontend/ dir, no npm). The UI is server-rendered Go html/template. The spec's only UI change was already committed on the job branch in a1633f5, together with handler tests. That change is the Settle up section inside {{define "ledger"}} in internal/web/templates/group.html, placed after Balances and before Expenses. It has a real <h2>, a semantic <ul>, 'pays' wording, amounts through Paisa.String(), and the 'Everyone is settled up.' empty state. The tests cover AC11 (heading and lines in order between Balances and Expenses), AC12 (the POST expense fragment includes the updated Settle up section) and AC13 (a new group and an evenly balanced group show the settled message and no payment lines). I checked the template against the spec (exact match) and the tests against the acceptance criteria, found no gaps, and made no further changes. There is no loading state because the page is server-rendered. The defensive 500 error path is in web.go. go test -race -count=1 ./..., go vet ./... and gofmt -l . all pass, and the working tree is clean.

---
Generated by `scripts/factory-report.py` from Forgeline's run state.
