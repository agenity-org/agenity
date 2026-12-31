# What a team writes about keys and tokens

| Token type | Size | Lifetime |
|---|---|---|
| access | 1.2 kB | 10 min |
| refresh | 64 bytes | 60 d |
| Key | Value | Unit |
| batch_size | 512 | rows |
| timeout | 30s | |
| max_tokens | 4096 | tokens |
| temperature | 0.2 | |
| Model | Tokens in | Tokens out | Cost |
| small | 12.5k | 1.9k | $0.04 |
| large | 283k | 18.9k | $1.92 |
tokens = chars / 4 + 12
cost_per_ticket = (in * 3 + out * 15) / 1e6
- Keyboard: Cmd+Shift+K deletes a line, F2 renames it.
- We sort by the key (created_at, id), with an index on both.
- Foreign key from orders.user_id to users.id, on delete cascade.
- The token bucket holds 60 and refills 1/s.
- Access tokens expire after 3600 seconds (see RFC 6749).
- API key header is X-Api-Key, 401 without it.
- Primary key: (tenant_id, id)
- [ ] #88 Token refresh fails on Safari 17.2
- [ ] Rename the key "adr" to "address" in v3 of the API
- The JWT has the claims iss, sub, aud, exp and a kid.
- Keys are rotated on the 1st of each month at 03:00 UTC.
- Code review takes 2h on average, p90 9h.
- Error codes: E1001 no stock, E1002 no price, E1003 no user
- Exit code 137 means out of memory.
- Zip code is optional outside of the EU.
- Country codes follow ISO 3166-1 alpha-2.
- Colour tokens: blue-500 for links, gray-900 for text, red-600 for errors
- Design tokens lie in tokens.css, 48 of them.
- Cache key: shop:v2:{tenant}:{id}
- Partition key is tenant_id, sort key is ts#id.
- Login takes 1.4s on 3G, 0.3s on wifi.
- Login page: LCP 1.2s, CLS 0.02
- Users: 1200 active, 85 paying
- Account 1 to 5 are for tests.
- Secrets live in the vault under kv/shop/prod.
- Secret scanning with gitleaks 8.21 runs in CI.
- Two keys on the ring open the store.
- Session keys are 32 bytes, nonces 12.
- Token limit of the model: 200k in, 64k out
- idempotency key = sha256(order_id + day)
- S3 key: invoices/2026/12/inv-0042.pdf
- Redis key orders:open has a TTL of 60s
