## khata QA notes

- Start the app yourself: `KHATA_ADDR=127.0.0.1:8080 go run ./cmd/khata &` from the repo root, wait
  2 seconds, and stop it when you are done.
- The UI is plain HTML + HTMX. You can test it with `curl`: forms post as
  `application/x-www-form-urlencoded`, and POST responses are HTML fragments.
- Always check the balances after adding expenses: they must add up to zero, and the numbers must
  match what you work out by hand.
- Try odd amounts on purpose: `0.01`, `100` split between 3 people, `1,250.50`, `-5`, `abc`.
