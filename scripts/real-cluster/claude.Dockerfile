# IMAGE with the stand-in of our tests in the place of Claude Code, because nobody can sign in to Claude in
# scripts/real-cluster.sh. Agents start /usr/bin/claude (internal/register/shipped/programs.yaml). It keeps its conversations where the real one does, and goes on with them.
ARG IMAGE
FROM docker.io/library/golang:1.27-alpine AS claude
WORKDIR /build
COPY go.mod go.sum ./
COPY internal/e2e/testdata/claude ./internal/e2e/testdata/claude
RUN CGO_ENABLED=0 go build -o /claude ./internal/e2e/testdata/claude

FROM ${IMAGE}
COPY --from=claude --chmod=755 /claude /usr/bin/claude
