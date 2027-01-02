# IMAGE, the one of the agents, whose Codex and Claude Code take the certificate of internal/e2e/testdata/makers.mjs for one of
# their makers. Nobody can sign in to the real ones in scripts/real-cluster.sh.
ARG IMAGE
FROM ${IMAGE}
COPY ca.crt /etc/makers.crt
ENV CODEX_CA_CERTIFICATE=/etc/makers.crt NODE_EXTRA_CA_CERTS=/etc/makers.crt
