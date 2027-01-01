# The settings of a service, and its routes

ACCESS_TOKEN_TTL=3600
REFRESH_TOKEN_LIFETIME_SECONDS=2592000
export TOKEN_ISSUER=https://auth.example.org
SIGNING_KEY_PATH=/run/secrets/signing
API_KEYS_ENABLED=true
API_KEY_HEADER=X-Shop-Key
KEYS_PER_PAGE=1000
MAX_KEYS=10000
TOKEN_ALGORITHM=ES256
LOGIN_ATTEMPTS=5000

| Setting | Default | What it does |
|---|---|---|
| `ACCESS_TOKEN_TTL` | 3600 | seconds until an access token ends |
| `REFRESH_TOKEN_MAX_AGE` | 2592000 | the same for the refresh token |
| `KEYS_CACHE_SIZE` | 10000 | keys that stay in memory |
| `SESSION_KEY_LENGTH` | 4096 | bits |
| `API_KEY_PREFIX` | shop_ | in front of each key |

- `POST /v1/licences/{key}/check`: 200 with an access token, 404 without
- `GET /v1/keys?limit=1000&after=4711` gives the next keys
- `PUT /v1/accounts/42/tokens/7` renames a token
- access_token_ttl: 3600, refresh_token_ttl: 2592000
- Lifetime of an access token: 3600 seconds
- n_keys = 2^16 − 1 = 65535
- load = keys · 1.5 + tokens / 4096
- p(hit) = 1 − (1 − 1/n)^k with k = 1200 keys and n = 65536
