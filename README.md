# khata

Split shared costs with flatmates and travel buddies. Amounts in Nepali rupees.

A small Go app (standard library only) with an HTMX front end. It's also the demo project for
[Forgeline](https://github.com/Nabwinsaud/forgeline): new features here are built by the factory from
Jira tickets. See [WALKTHROUGH.md](WALKTHROUGH.md) for how that's set up and run, step by step.

## Run it

```sh
go run ./cmd/khata          # http://127.0.0.1:8080
go test -race ./...
```

Data lives in memory and is gone when you restart.

## What's in here

```
cmd/khata/            main: starts the server
internal/ledger/      money rules: paisa, equal split, balances (pure, heavily tested)
internal/store/       in-memory store
internal/web/         handlers + HTML templates (HTMX)
.factory/             Forgeline setup for this repo: business rules, gate, config
```

## API

| Method | Path | |
|---|---|---|
| GET | `/api/groups` | all groups |
| GET | `/api/groups/{id}` | group, expenses and balances |
| POST | `/api/groups/{id}/expenses` | `{"paid_by": "<member id>", "description": "Rent", "amount": "30000.00"}` |
| GET | `/healthz` | health check: `{"status": "ok", "version": "<commit>"}` |

Amounts go in as strings (`"120.50"`), never as JSON numbers, and come out as integer paisa.
