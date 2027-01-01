# Kettle shop, the sheet of the lead

Newest first. Written by the lead at the end of each shift, so that the next one goes on.

## 2026-12-24, 18:40

Last worked on: the export of orders as CSV. The columns are there, the totals are missing. Branch `feat/export-totals`, head `9f31c0de`, pull request #412.
Next: finish the totals, then ask Ada to look at one file with 3 orders in it.

- [x] #398 The search finds a product by its number (merged as 4be19a02, in 0.14.2)
- [x] #401 Prices in cents everywhere, migration `0031_prices_in_cents.sql`
- [x] #405 The login form is one page now, the old route answers 410
- [ ] #412 Totals in the export of orders
- [ ] #415 A mail when an order is late by more than 3 days
- [ ] #417 The page of an order shows the delivery date, 390 and 1360 wide
- [ ] #420 waits for the answer of the tax office about invoice numbers
- [ ] #421 Replace `http2Server` in cmd/shop/main.go:214, it closes idle connections after 30s

### What broke today

1. The checks were red for 40 minutes: `TestOrdersByDay` compares local time with UTC. Fixed in 7c02b1f.
2. staging ran out of disk, 48 GB of 50 GB were old images. `docker image prune` is forbidden there, so the job `clean-images` runs at 03:15 now.
3. The pod `shop-api` restarted 4 times with exit code 137 (out of memory). Limit raised from 256Mi to 512Mi in values.yaml line 88.
4. `npm ci` takes 94 s since lockfile version 3, before it was 61 s.

### Numbers

| What | Before | Now |
|---|---|---|
| Front page, p95 | 840 ms | 310 ms |
| Checks for one pull request | 14 min | 9 min |
| Size of the image | 412 MB | 187 MB |
| Open tickets | 37 | 29 |
| Tokens of the week | 41.2M in, 1.9M out | 28.7M in, 1.4M out |

## 2026-12-23, 09:10

- Decided with Ada: prices are whole numbers in cents, because of the rounding fault of 11 December (order 10-2231 was charged 0.01 too much).
- Decided: no queue between shop and stock. It cost 340 ms for each order and saved nothing.
- Refused: a cache in the browser. Two tabs showed two prices on 14 December.
- Refused: GraphQL. One client, 14 routes, nobody needs it.
- The export uses `encoding/csv` with a semicolon, Excel in Germany opens nothing else.
- Every route below /api/v2 has a contract test in tests/contract/, 118 of them.
- Do not touch `internal/legacy/`: it goes away with #433 in January.
- Time zone of the shop is Europe/Berlin, the database keeps UTC.

### Waits for somebody

| Who | For what | Since |
|---|---|---|
| Tax office | whether the number of an invoice may have letters | 2026-12-12 |
| Ada | which of the 3 pictures goes on the front page | 2026-12-21 |
| The host | IPv6 on the balancer, their ticket 5512 | 2026-12-15 |
| #433 | the last customer on the old API | end of January |

## 2026-12-22

Worked 6 hours, 9 pull requests merged, none reverted.

- release 0.14.1 is out, tag v0.14.1, chart 0.14.1, image sha256:4c1d6e0b9a7f3c52d8e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c9
- Upgraded Go from 1.26.4 to 1.27.1 and Node from 24 to 26. golangci-lint had 12 new findings, all fixed.
- `make check` runs lint, unit tests, contract tests and the walk of a customer (search, basket, pay with the test card, mail).
- The walk needs Chromium, Playwright 1.59.1 on the build machine.
- Flaky: `basket.spec.ts:88` waits for an animation. Set `reducedMotion: 'reduce'` in the config.
- Loki keeps logs for 14d, Tempo traces for 72h, Mimir metrics for 13 months.
- Grafana dashboard "Shop, requests" has the panel for p50, p95 and p99.

### Ideas, not decided

- A phone app with Capacitor 7, see docs/phone.md. Two weeks at least.
- Search by picture. Costs about 0.4 cents for each search with the small model.
- A second warehouse: needs `warehouse_id` in 11 tables, and the pick list by warehouse.

## 2026-12-21

- Customers can pay by invoice from the third order on. Limit 250 EUR, checked in `CheckCredit()`.
- The worker `order-mailer` sends 20 mails per second at most, the provider throws 429 above that.
- ERR_CONNECTION_RESET on the phone came from HTTP/2 and the old balancer, solved by keep-alive 55s.
- Kubernetes 1.33 on staging, 1.32 in production. Upgrade production after 6 January.
- The namespace `kettle-prod` has 3 replicas of the api, 2 of the worker, 1 of `cron`.
- Postgres 16.4 with 100 connections, pgbouncer in front with pool size 20.
- Backup every night at 02:00 to the bucket `kettle-backups`, tried out on 2026-12-05, restore took 11 minutes.
- Address of staging: https://staging.kettle.example.org, of the api: https://api.staging.kettle.example.org/api/v2/health
- Run the api alone: `PORT=8080 LOG_LEVEL=debug go run ./cmd/shop --config dev.yaml`
- Open the database: `kubectl -n kettle-staging exec -it shop-db-1 -- psql shop`
