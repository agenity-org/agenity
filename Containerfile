# chepherd — multi-stage container build
#
# Stage 1: build Astro web UI
# Stage 2: build Go binary
# Stage 3: what it takes to read scans, and the model that says what a text means
# Stage 4: minimal runtime image (AlmaLinux 9 + podman for ContainerRuntime)
#
# Usage:
#   podman build -t chepherd:latest .
#   docker build -t chepherd:latest .
#
# --build-arg SCANS=without leaves out stage 3, its two minutes and 42 MB: then the page says
# that this Agenity cannot read scans. --build-arg MEANING=without leaves out the model for the
# search by meaning, 75 MB: it is used only where a store for the meaning is connected.
ARG SCANS=with
ARG MEANING=with

# ─── Stage 1: Astro / Svelte web build ────────────────────────────────────────
FROM node:22-alpine AS web-builder
WORKDIR /build/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --prefer-offline
COPY web/ ./
COPY connectors/ /build/connectors/
# Build with production API path (no proxy prefix needed — same-origin)
RUN npm run build

# ─── Stage 2: Go binary ───────────────────────────────────────────────────────
FROM golang:1.27-alpine AS go-builder
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILDDATE=unknown
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags "-s -w \
      -X 'github.com/agenity-org/agenity/cmd.Version=${VERSION}' \
      -X 'github.com/agenity-org/agenity/cmd.Commit=${COMMIT}' \
      -X 'github.com/agenity-org/agenity/cmd.BuildDate=${BUILDDATE}'" \
    -o /usr/local/bin/chepherd . \
 && sh scripts/adapters.sh /usr/local/lib/agenity/adapters
# The licences of what is in the program and in the dashboard.
COPY --from=web-builder /build/web ./web
RUN go run ./scripts/third-party-notices

# ─── Stage 3: what it takes to read scans (docs/adr/0044, 8) ──────────────────
# Each file is taken only with its checksum, and there is no image when they cannot read.
FROM rust:1.95.0-slim AS scan-engine
COPY connectors/paddleocr/engine /engine
RUN rustup target add wasm32-unknown-unknown && /engine/build.sh

FROM go-builder AS scans-with
COPY --from=scan-engine /engine/target/wasm32-unknown-unknown/release/engine.wasm /engine.wasm
RUN go run ./scripts/scan-files /engine.wasm /scan-files \
    && AGENITY_SCAN_FILES=/scan-files go test -count=1 -run TestTheModelsRead ./connectors/paddleocr

FROM go-builder AS scans-without
RUN mkdir /scan-files

FROM scans-${SCANS} AS scans

# The model for the search by meaning (docs/adr/0061), taken with its checksums too.
FROM go-builder AS meaning-with
RUN go run ./scripts/meaning-files /meaning-files \
    && AGENITY_MEANING_FILES=/meaning-files go test -count=1 -run TestTheModelUnderstands ./connectors/blink

FROM go-builder AS meaning-without
RUN mkdir /meaning-files

FROM meaning-${MEANING} AS meaning

# ─── Stage 4: runtime image ───────────────────────────────────────────────────
# AlmaLinux 9 is the free build of Red Hat Enterprise Linux 9. Until May 2032 its makers
# repair podman, and build it again when Go is repaired. The image of AlmaLinux 10 on
# Docker Hub does not run on processors without AVX2.
FROM almalinux:9-minimal

# git for the daemon, podman to start the agents; crun, netavark and newuidmap come with
# podman. tar is for `kubectl cp`; ps, diff and hostname are for a shell in the container.
# The upgrade brings the repairs that are newer than the image of AlmaLinux.
RUN microdnf -y upgrade \
    && microdnf -y install --setopt=install_weak_deps=0 --nodocs \
       git-core podman fuse-overlayfs python3.12-pip \
       tar procps-ng diffutils hostname \
    && microdnf clean all

# For the checks that run beside Agenity in this container, when the tests of a project drive a browser: the libraries of
# Chromium, a display that nobody sees, and letters to draw with. The browser itself is fetched when a project needs
# one, in the version that it names (docs/adr/0058).
RUN microdnf -y install --setopt=install_weak_deps=0 --nodocs \
       alsa-lib at-spi2-atk at-spi2-core atk cairo cups-libs dbus-libs expat glib2 libX11 libXcomposite libXdamage \
       libXext libXfixes libXrandr libdrm libxcb libxkbcommon mesa-libgbm nspr nss pango \
       xorg-x11-server-Xvfb google-noto-emoji-color-fonts \
       liberation-sans-fonts liberation-serif-fonts liberation-mono-fonts \
    && microdnf clean all \
    && command -v Xvfb

# Graphify (#725) — daemon-central codebase knowledge-graph plugin. Pinned.
# Code-only builds are local tree-sitter (no LLM / no tokens); the daemon
# shells out to `graphify update <repo> --no-cluster`, and to `graphify explain` and
# `graphify path` for the agents' questions. Default-on; opt-out at provisioning
# (the Plugins step). Without sql and terraform it counts such files as failed, and reads
# them again at each change (docs/adr/0051).
RUN pip3.12 install --no-cache-dir 'graphifyy[sql,terraform]==0.9.139' \
    && ln -s /usr/bin/python3.12 /usr/local/bin/python3

# The user for whoever starts the image without root, as the Helm chart does (uid 1000).
# useradd gives it the numbers in /etc/subuid and /etc/subgid that podman needs then.
RUN useradd -m -u 1000 -s /bin/bash chepherd \
    && mkdir -p /app/web /home/chepherd/.local/state/chepherd /home/chepherd/.local/share \
    && chown -R chepherd:chepherd /home/chepherd/.local

COPY --from=go-builder  /usr/local/bin/chepherd /usr/local/bin/chepherd
COPY --from=go-builder  /usr/local/lib/agenity/adapters /usr/local/lib/agenity/adapters
COPY --from=web-builder /build/web/dist          /app/web/dist
COPY --from=go-builder  /build/catalog            /app/catalog
COPY --from=go-builder  /build/LICENSE /build/THIRD_PARTY_NOTICES /app/
COPY --from=scans       /scan-files              /app/scan-files
COPY --from=meaning     /meaning-files           /app/meaning-files
COPY scripts/chepherd-entrypoint.sh             /usr/local/bin/chepherd-entrypoint
RUN chmod +x /usr/local/bin/chepherd-entrypoint \
 && ln -s chepherd /usr/local/bin/agenity

# When its storage folder already holds containers, this podman takes the network of
# older versions (CNI), whose programs are not in the image. Name the one that is.
RUN mkdir -p /etc/containers/containers.conf.d && \
    printf '[network]\nnetwork_backend = "netavark"\n' \
      > /etc/containers/containers.conf.d/agenity.conf

# Podman storage config for rootless inside container
RUN mkdir -p /home/chepherd/.config/containers && \
    printf '[storage]\ndriver = "overlay"\n[storage.options.overlay]\nmount_program = "/usr/bin/fuse-overlayfs"\n' \
      > /home/chepherd/.config/containers/storage.conf && \
    chown -R chepherd:chepherd /home/chepherd/.config

# Run as root inside the container (outer podman uses --privileged, so UID 0
# in container = host UID — rootless but with full capabilities for inner podman).
ENV HOME=/home/chepherd AGENITY_SCAN_FILES=/app/scan-files AGENITY_MEANING_FILES=/app/meaning-files
WORKDIR /home/chepherd

# State dir mounted by compose.yaml for persistence across container restarts
VOLUME ["/home/chepherd/.local/state/chepherd"]

EXPOSE 8080 9090

# The daemon runs as the user of the container, root unless it is started with another:
# podman inside needs root (see chepherd-entrypoint).
ENTRYPOINT ["/usr/local/bin/chepherd-entrypoint"]
