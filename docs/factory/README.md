# Factory runs

Every feature on this page was built by [Forgeline](https://github.com/Nabwinsaud/forgeline) from a
Jira ticket: intake, spec, code, tests, security check, the gate, a PR, three reviewers plus a
money-rules reviewer, an approver, merge and QA. No human wrote the code. A human only steps in
where the policy says so (anything touching `internal/ledger/`).

![Jira board](board.png)

| Ticket | What | Risk | Status | PR | Retries | Time | Cost |
|---|---|---|---|---|---|---|---|
| [KAN-2](KAN-2.md) | Add a health check endpoint | low | ✅ merged and closed | [#1](https://github.com/Nabwinsaud/khata/pull/1) | 0 | 6.2 min | $2.70 |
| [KAN-3](KAN-3.md) | Show who should pay whom | high | ⚙️ in progress | - | 0 | 4.5 min | $1.95 |

**1 of 2 tickets shipped · 10.6 min of agent time · $4.64 total**

## How to read this

- **Risk** is decided by the intake agent using `.factory/domain.md`. Low risk merges by itself;
  anything in `internal/ledger/` waits for a human, whatever the agents say.
- **Retries** count stages that ran more than once: a failed test, a reviewer asking for
  changes, or a red gate sends the work back to the builder with the reason.
- **Cost** is real API spend reported by Claude Code for each agent run.
- Each ticket page has the spec the factory wrote and what every agent said.

How this was set up, step by step: [WALKTHROUGH.md](../../WALKTHROUGH.md).
