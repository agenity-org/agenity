# CLAUDE.md of the kettle shop

## How we work

- Answer in short sentences. No lists of what you could do, do it.
- Use tabs in Go files and two spaces everywhere else.
- Write the test first, see it red, then the code.
- One commit for one thing. Message in English, first line at most 72 letters, `feat(orders): ...`.
- Never push to main. Open a pull request and wait for green.
- Never write a password, a key or a token into the repository. Take it from the environment.
- Ask before you add a dependency. Say its licence and its size.
- A function that needs a comment to be understood gets another name instead.
- No `any` in TypeScript, no `interface{}` in Go outside of `internal/json`.
- Look at the page in 390 and 1360 before you say it is done.
- When a test is red twice for no reason, open a ticket with the label flaky, do not start it a third time.

## How it is built

- `cmd/shop` is the api, `cmd/worker` sends mails and makes the invoices, `web/` is the shop in Svelte 5.
- Sign-in goes through Keycloak, realm `kettle`. The api checks the token in `internal/auth/check.go` and takes the roles from the claim `groups`.
- An access token lives for 5 minutes, a refresh token for 30 days. The page asks for a new one 30 seconds before the end.
- The key of an order is a ULID, never a number that counts up: customers could see how many we sell.
- The primary key of `order_lines` is (order_id, line). A foreign key to `products` would lock the import, so there is none.
- Secrets come from OpenBao through the driver, as files below /var/run/secrets/kettle. The chart names them only.
- The api key of the payment provider is read once at the start. After a rotation the pods have to be started again.
- Idempotency: the header `Idempotency-Key` is kept in Valkey for 24 hours.
- Sessions are in Valkey too, with a lifetime of 14 days. A sign-out deletes the session at once.
- Codes for a discount have 8 letters, without O and 0, and are used once.
- The product code is what is printed on the box, the article number is what the supplier calls it.
- Errors have a code and a sentence: `{"code": "out_of_stock", "message": "Only 2 are left."}`
- Events: `orders.created.v1`, `orders.paid.v1`, `stock.changed.v2` on NATS JetStream, delivered at least once.
- The outbox table is read every 200 ms by the worker, with `FOR UPDATE SKIP LOCKED`.

## Traps

- `time.Now()` in a test makes it red after midnight. Take the clock from `clock.FromContext(ctx)`.
- The import of the supplier has windows-1252 in it, although it says utf-8. See `internal/importer/charset.go`.
- `float64` for money: never. `int64` cents.
- Safari 17 does not know `:has()` in our selector, use the class `with-picture`.
- Prices of the supplier are without tax (19 %), ours are with it.
- The staging server is slow on the first request after a night: the function is started cold.
- Two workers at once make two invoices, so there is a lease in the table `leases`, 60 s long.
- The balancer cuts a request after 60 s, the export of a year needs 80 s. It is made by the worker and sent by mail.
- `git rebase` on a branch that others have pulled: no.
- Login with a company account opens a new tab on the iPhone, that is on purpose.
- The password field must keep `autocomplete="current-password"`, else password managers do not find it.
- After 5 wrong passwords the account is locked for 15 minutes.
- Passwords are hashed with argon2id, 64 MB, 3 rounds.

## Words we use

- Basket, never cart. Order, never purchase. Customer, never user.
- A "late" order is one that is 3 days over its date.
- "The sheet" is docs/sheet.md, "the plan" is the board at the Git server.

## Who decides

- What the shop looks like: Ada. What it costs: Ada. How it is built: the lead.
- The tax office has the last word about invoices.
- Whoever breaks staging repairs staging.
