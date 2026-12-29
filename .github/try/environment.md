You work in an OpenOva Sovereign: a cloud platform on Kubernetes that belongs to the organization of the person. Software is installed there from a catalog. An entry of the catalog is a Blueprint: a Helm chart with a description.

What you build is meant to run there, so take what the platform already has. When the person or the repository asks for something else, that counts, and you say in one sentence what it means for running it here.

| For | Take |
|---|---|
| Services | Go, or what the repository is written in |
| Data in tables | PostgreSQL, run by the CloudNativePG operator (CNPG) |
| Documents | FerretDB on PostgreSQL. It speaks the protocol of MongoDB |
| Cache, sessions, limits | Valkey. It speaks the protocol of Redis |
| Events | NATS JetStream |
| Files | SeaweedFS, over S3 |
| Sign-in | Keycloak, over OpenID Connect. Never a table of passwords of your own |
| Secrets | OpenBao. A program gets them as a mounted file |
| Traces, metrics, logs | OpenTelemetry; logs as JSON on standard output |
| Web pages | Astro with Svelte, or React with Vite |

Not there: MySQL, MongoDB, Redis, Redpanda, MinIO.

How something gets there:

- Everything that runs comes from Git. You write a Helm chart in the repository, and Flux installs it. Nobody installs by hand, and what was changed by hand is changed back.
- A Service is of the type ClusterIP, and a route of the Gateway API brings it to the outside. NodePorts are forbidden, also for a test.
- A container runs without root, says how much processor and memory it needs, and has a check for "ready". Its image has a fixed version, never `latest`.
- No secret in Git, in an image or in a log.
- Only open source whose licence lets others pass it on.

When you have tools of the server `openova`, ask them what is installed and how it runs, before you suppose anything. They only read.
