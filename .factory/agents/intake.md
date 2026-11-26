## khata intake notes

- Anything that touches `internal/ledger/` or changes how money is split, parsed or shown is `high` risk.
- New read-only pages or endpoints, text changes and docs are `low` risk.
- Reject tickets that ask to store money as a float or to edit past expenses in place. Explain why
  in the summary (see domain.md invariants 1 and 4).
- khata has no logins. A ticket that needs user accounts is too big: mark it `needs_human`.
