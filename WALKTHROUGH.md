# Walkthrough: building khata with Forgeline

This is the full flow I used to set up khata and have Forgeline build features for it, from a
Jira ticket all the way to a merged PR. Every step is a real command. Follow it top to bottom to
redo it on another project.

The short version:

```
write the app  →  forgeline init  →  write domain rules  →  push to GitHub
   →  create Jira tickets  →  forgeline run  →  PRs get opened, reviewed, merged
```

---

## 1. Start with a small working app

Forgeline adds features to an app that already exists, so you need something that builds and has
tests. For khata that's a Go server with an HTMX page:

```sh
mkdir khata && cd khata
git init -b main
go mod init github.com/Nabwinsaud/khata
# ...write the code...
go test -race ./...
```

What matters at this point:

- **Tests pass.** The factory's gate runs them on every change, so a broken start blocks everything.
- **The core rules live in one place.** All the money logic is in `internal/ledger/`. That
  makes it easy to tell Forgeline "this folder is high risk".

## 2. Run `forgeline init`

From the app repo:

```sh
forgeline init --tracker jira
```

(If `forgeline` isn't on your PATH yet, run it straight from the Forgeline clone:
`~/path/to/forgeline/bin/forgeline init --tracker jira`.)

It looks at the repo, sees `go.mod`, and writes:

```
.factory/
├── config.json          tracker, git host, merge policy, models
├── checks.sh            the gate: gofmt, build, vet, test -race, secrets
├── domain.md            template for your business rules (you fill this in)
├── reviewers/           extra reviewers that know your domain
└── agents/README.md     how to add notes for one agent
.claude/rules/forgeline/ coding rules for common + Go
```

## 3. Give the factory your domain knowledge

This is the step that makes the factory yours instead of a generic code bot. Every agent reads
these files before it does anything.

### `.factory/domain.md`

Write down what the app is and which rules must never break. For khata:

- money is always integer paisa, never a float
- the shares of an expense add up to exactly the amount
- balances in a group add up to zero
- past expenses are never edited, only reversed
- `internal/ledger/` is high risk

Keep it short and true. If a rule isn't real, leave it out, because agents will follow it.

### A domain reviewer: `.factory/reviewers/money-rules.md`

`init` gives you a generic `business-rules.md`. I renamed it to `money-rules.md` and wrote it to
look only for khata's money problems (floats, rounding, editing old expenses, cross-group lookups).
It runs in parallel with the normal code / security / UX reviewers on every PR.

### Notes for single agents: `.factory/agents/<agent>.md`

- `intake.md`: what counts as high risk, and which tickets to reject outright (e.g. "store money as a float").
- `qa-validator.md`: how to start khata locally and which odd amounts to try.

### A business check in the gate: `.factory/checks.sh`

The gate is plain bash. No AI, and agents can't edit it. I added one khata rule to it:

```sh
step "money is never a float (domain.md invariant 1)"
if grep -rnE 'float(32|64)|ParseFloat' --include='*.go' cmd internal | grep -vE ':[0-9]+:[[:space:]]*//'; then
  echo "found floating point in Go code. Money must be ledger.Paisa (int64 paisa)."; exit 1
fi
```

So even if every reviewer misses a float, the PR still can't merge. Test the gate by hand:

```sh
FACTORY_BASE=main bash .factory/checks.sh      # should end with "gate: all checks passed"
```

### `.factory/config.json`

The parts I changed:

```json
"tracker": {
  "type": "jira",
  "base_url": "https://arsenalgopher.atlassian.net",
  "jql": "project = KHATA AND labels = factory AND status = \"To Do\" ORDER BY rank"
},
"vcs":    { "type": "github", "repo": "Nabwinsaud/khata", "base_branch": "main", "merge_method": "squash" },
"envs":   { "dev": { "type": "none", "local_url": "http://127.0.0.1:8080" } },
"policy": {
  "auto_merge_max_risk": "low",
  "protected_paths": ["internal/ledger/**", ".factory/**", ".github/workflows/**", "go.mod"]
},
"domain_reviewers": [{ "name": "money-rules", "prompt": "reviewers/money-rules.md", "model": "sonnet" }]
```

What this means in practice:

- The factory only picks up Jira tickets that are in **To Do** and have the **`factory`** label. No
  label, no work, so you decide what it touches.
- **Low-risk PRs merge on their own.** Anything that touches `internal/ledger/` stops and waits for
  you, no matter what the agents say.

### `.factory/pipeline.json`

khata has no staging server, so I copied the default pipeline and removed `deploy_stg` and
`qa_stg`. QA runs once against the app on localhost, then the ticket closes.

## 4. Push it to GitHub

```sh
git add -A
git commit -m "feat: khata shared expense app with Forgeline setup"
gh repo create Nabwinsaud/khata --private --source . --remote origin --push
```

To make it public later: `gh repo edit Nabwinsaud/khata --visibility public --accept-visibility-change-consequences`

## 5. Check everything is wired up

```sh
forgeline doctor
```

It checks python, git, claude, gh login, the base branch, and whether the Jira env vars are set.
The first time, it reported the two Jira env vars as missing. That's step 6.
