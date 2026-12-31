# IMAGE with OpenCode in it, for an agent that runs beside Agenity in scripts/real-cluster.sh: the image of Agenity has no program of an
# agent. VERSION is the one of Dockerfile.agent.
ARG IMAGE
FROM docker.io/library/node:22-bookworm-slim AS opencode
ARG VERSION
RUN npm install -g @opencode/cli@${VERSION} && cp "$(readlink -f "$(command -v opencode)")" /opencode

FROM ${IMAGE}
COPY --from=opencode --chmod=755 /opencode /usr/local/bin/opencode
RUN HOME=/tmp/try opencode --version && rm -rf /tmp/try
