# How the shop signs people in, and what it costs

## Tokens

| What | Lives for | Signed with | Where it lies |
|---|---|---|---|
| Access token | 15 min | ES256 | memory of the page |
| Refresh token | 30 days | HS256 | cookie, HttpOnly |
| ID token | 15 min | ES256 | nowhere |
| Session key | 12h | AES-256-GCM | Valkey |
| Service token | 900s | RS256 | mounted file |
| Invite code | 24h | HMAC-SHA256 | table `invites` |

| Access token | Refresh token | Remarks |
|---|---|---|
| short | long | the usual pair |
| JWT | opaque | JWT for the API, opaque for the page |
| Valkey | PostgreSQL | where each one is kept |

| Setting | Default | Meaning |
|---|---|---|
| `access_token_ttl` | 900s | how long an access token holds |
| `refresh_token_ttl` | 30d | the same for the refresh token |
| `max_keys` | 1e6 | keys in the cache before the oldest go |
| `key_prefix` | `shop:v2:` | in front of all keys |
| `token_budget` | 200k | tokens for one agent and day |
| `password_min_length` | 12 | letters of a password |
| `login_attempts` | 5/min | before the door closes |
| `signing_key_rotation` | 90d | new signing keys every quarter |

| Keys | What they do |
|---|---|
| `Ctrl+K` | opens the search |
| `Ctrl+Shift+P` | all commands |
| `Alt+1` to `Alt+9` | goes to a tab |
| `g` then `b` | the board |

| Keys in the cache | Writes per second | p95 |
|---|---|---|
| 10k | 4.2k | 1.1ms |
| 100k | 3.9k | 1.4ms |
| 1M | 2.2k | 3.8ms |

| Library | Keys | Verdict |
|---|---|---|
| jose 5.9.6 | ES256, EdDSA | taken |
| jsonwebtoken 9.0.2 | RS256 | no types |
| node-forge 1.3.1 | PKCS#12 | only for old files |

| Endpoint | Needs | Answers |
|---|---|---|
| `POST /oauth2/token` | client credentials | 200, access token |
| `GET /api/v1/keys` | access token | the public keys (JWKS) |
| `DELETE /api/v1/sessions/{id}` | access token of an admin | 204 |
| `POST /api/v1/invites` | API key | 201 and the code |

## Formulas

cost = tokens_in * 0.25 + tokens_out * 1.25
score = 0.4 * keys_found + 0.6 * (1 - p95 / 400)
K = k1 * ((tf * (k1 + 1)) / (tf + k1 * (1 - b + b * len / avg)))
- Cost of a login: 0.3 ms for the hash + 1.1 ms for Valkey = 1.4 ms
- Keys per shard = total_keys / shards, so 1.2M / 16 = 75k
- `rate = min(burst, tokens + elapsed * refill_per_s)` is the token bucket of the login page
- Entropy of a code with 6 signs out of 32: log2(32^6) = 30 bits
- Tokens for one ticket = 1.9M × 0.35 + 41k × 4.2

## Decided

- Access token: JWT, signed, 15 minutes. Refresh token: opaque, 30 days.
- API keys: one for each shop, shown once, kept as a SHA-256 hash.
- Signing keys: ES256, two at a time, the old one stays for 24h.
- The session key comes from HKDF-SHA256, 32 bytes, a new one for each sign-in.
- We use OAuth 2.1 with PKCE (S256) for the login, no implicit flow.
- Login over WebAuthn (FIDO2) for admins, TOTP (RFC 6238) for everybody else.
- Secrets: OpenBao, mounted as files, never as variables.
- Encryption key per tenant, wrapped with the KEK of the region (AES-KW, RFC 3394).
- Tokens in the log are cut to their first 4 letters.
- Primary keys are UUIDv7, never a serial number.
- The code for the login page lies in `web/src/login/Form2.svelte`.
- [ ] Rotate the signing keys, step 3 of 5
- [ ] Access tokens for the CLI (#212), 5 points
- [ ] Token endpoint: answer 400 instead of 500 for a wrong grant_type
- [x] Keys of the map were too small on iPhone 12, now 44px
