# syntax=docker/dockerfile:1.7

FROM golang:1.25-bookworm@sha256:3b4a11519ad929d1e1d261a12cff056f0c85b735253d7d861346b9c6f8b36437 AS build

ENV GOTOOLCHAIN=local
ARG VMS_GATEWAY_DEBUG_SYMBOLS=0
ARG GOPROXY=https://proxy.golang.org,direct

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  set -eu; \
  if [ "$VMS_GATEWAY_DEBUG_SYMBOLS" = 1 ]; then \
    CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /out/vms-gateway ./cmd/vms-gateway; \
  else \
    CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/vms-gateway ./cmd/vms-gateway; \
  fi

FROM scratch AS binary
COPY --from=build /out/vms-gateway /vms-gateway

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS runtime-base
ARG VMS_GATEWAY_APT_SNAPSHOT=
ARG VMS_GATEWAY_REVISION=unknown
LABEL org.opencontainers.image.revision=${VMS_GATEWAY_REVISION}

RUN set -eu; \
  if [ -n "$VMS_GATEWAY_APT_SNAPSHOT" ]; then \
    printf '%s\n' "$VMS_GATEWAY_APT_SNAPSHOT" | grep -Eq '^[0-9]{8}T[0-9]{6}Z$'; \
    printf 'Types: deb\nURIs: http://snapshot.debian.org/archive/debian/%s/\nSuites: bookworm bookworm-updates\nComponents: main\nSigned-By: /usr/share/keyrings/debian-archive-keyring.gpg\nCheck-Valid-Until: no\n\nTypes: deb\nURIs: http://snapshot.debian.org/archive/debian-security/%s/\nSuites: bookworm-security\nComponents: main\nSigned-By: /usr/share/keyrings/debian-archive-keyring.gpg\nCheck-Valid-Until: no\n' \
      "$VMS_GATEWAY_APT_SNAPSHOT" "$VMS_GATEWAY_APT_SNAPSHOT" > /etc/apt/sources.list.d/debian.sources; \
  fi

RUN --mount=type=cache,target=/var/cache/apt,sharing=locked \
  --mount=type=cache,target=/var/lib/apt,sharing=locked \
  apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates ffmpeg \
  && rm -rf /var/lib/apt/lists/*

RUN groupadd --gid 65532 nonroot \
  && useradd --system --uid 65532 --gid 65532 --create-home nonroot \
  && install -d -m 0775 -o 65532 -g 65532 /data/media

COPY --from=build /out/vms-gateway /vms-gateway
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/vms-gateway"]

FROM runtime-base AS release
RUN test -n "$VMS_GATEWAY_APT_SNAPSHOT" || \
  (echo 'A Gateway release requires VMS_GATEWAY_APT_SNAPSHOT' >&2; exit 1)

FROM runtime-base AS runtime
