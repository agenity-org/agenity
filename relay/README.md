# chepherd-relay

Status: Living
Authority: subproject README (relay implementation). The wire contract is canon in [docs/PROTOCOL.md](../docs/PROTOCOL.md) — protocol changes go via ADR + semver; this implementation conforms to it, not vice-versa.
Audience: operators self-hosting the chepherd-rc relay.

Signaling + auth + push proxy for the chepherd-rc remote-control client line (web, iOS, Android; currently v0.2.0-rc3, versioned independently of the chepherd daemon).

There is no default relay: you run your own. The daemon does not connect to one yet; `agenity rc enable --relay` only stores its address.

## Privacy contract

With WebRTC, the default mode, this service **never sees the data plane** of a chepherd session. The mode `relayed` does not work yet: `/v1/signaling/ws` answers 501.

| The relay sees | The relay never sees |
|---|---|
| OAuth bearer tokens (identity) | session state snapshots |
| WebRTC SDP offers + answers | log lines |
| ICE candidates (NAT discovery) | verdicts + reasoning |
| Push notification metadata | command payloads |
| Bastion registration ledger | DataChannel contents |

When two peers establish a WebRTC DataChannel via this relay's signaling endpoints, the resulting channel is DTLS-encrypted end-to-end. The relay cannot decrypt it — the DTLS keys are derived inside each peer's stack from the SDP fingerprint exchange.

## Endpoints

| Endpoint | Method | Purpose |
|---|---|---|
| `/v1/signaling/offer` | POST | Client sends its offer; gets the bastion's answer |
| `/v1/signaling/candidate` | POST | Client or bastion sends one ICE candidate |
| `/v1/signaling/candidates` | GET | The other side long-polls for them |
| `/v1/signaling/initiate` | POST | Older form of `offer`, with the ICE in it |
| `/v1/signaling/poll` | GET | Bastion long-polls for incoming offers |
| `/v1/signaling/answer` | POST | Bastion sends SDP answer back to client |
| `/v1/signaling/ws` | WS | The mode `relayed`; does not work yet and answers 501 |
| `/v1/register` | POST | A signed-in person registers a bastion |
| `/v1/bastions` | GET | The bastions that this person registered |
| `/v1/push/register` | POST | A device registers its APNs or FCM token |
| `/v1/push/send` | POST | Sends a push message to all devices of the same person |
| `/v1/health` | GET | Liveness probe; asks for no token |
| `/v1/stats` | GET | Numbers of the whole relay; asks for no token |

All others ask for a token of your sign-in service: `Authorization: Bearer <token>`. The relay has no sign-in of its own.

## Protocol

This relay implements the server side of the chepherd-rc protocol; the canonical spec is [docs/PROTOCOL.md](../docs/PROTOCOL.md). That doc is authoritative — protocol changes land there via ADR + semver, and this implementation conforms to it.

## Run your own

There is no image and no Helm chart; you build it with Go.

```bash
git clone https://github.com/agenity-org/agenity
cd agenity/relay
go build -o chepherd-relay ./cmd/chepherd-relay
./chepherd-relay --addr 127.0.0.1:9889 \
  --jwks https://sign-in.example.com/realms/example/protocol/openid-connect/certs \
  --issuer https://sign-in.example.com/realms/example
```

- `--jwks` and `--issuer` name your sign-in service, for example a Keycloak realm. It has to sign its tokens with RS256, and they need two claims:
  - `aud`, the audience: the one word `chepherd-rc`, or the one you give with `--audience`. A list is refused with 401, even a list of one. Many services write a list as soon as a token is for more than one audience.
  - `chepherd:user_id`, a name for the person. Registering a machine fails without it (409). A sign-in service does not send this claim by itself: add it there.
- **Without `--jwks` the relay checks nobody**: everybody who reaches it can use the signaling. Registering a machine, the list of machines and push messages then answer 401. It says so at its start. Do that only on your own machine, for a trial.
- Run it for yourself, or for people who may all reach the same machines.
- It speaks plain HTTP. Put a proxy with TLS in front of it and give the address of the proxy: `agenity rc enable --relay https://relay.example.com`.
- It keeps the registered machines and phones in memory, so they are gone after a restart.
- For push messages set `CHEPHERD_RELAY_APNS_TEAM_ID`, `CHEPHERD_RELAY_APNS_KEY_ID` and `CHEPHERD_RELAY_APNS_KEY_PATH` (iPhone), and `CHEPHERD_RELAY_FCM_CRED_PATH` (Android). Without them there are none. For an app from Apple's store also set `CHEPHERD_RELAY_APNS_PRODUCTION=true`; otherwise the relay uses Apple's test service.

## License

MIT.

## Related

- Agenity (the daemon and the dashboard): https://github.com/agenity-org/agenity
