FROM node:26-alpine@sha256:6bd9ab43c0ec0190ca7b2d193906cb8b7edf6e7f4afa43ddeccd6452710bffb5 AS web
ARG PNPM_VERSION=12.28.0
ARG PNPM_SHA256=bff945d051b1e7ef84fc075344777cbbad1c0566f9174b8eceb59dd2a63b4630
RUN wget -q -O /tmp/pnpm.tar.gz "https://github.com/pnpm/pnpm/releases/download/v${PNPM_VERSION}/pnpm-linux-x64-musl.tar.gz" \
 && echo "${PNPM_SHA256}  /tmp/pnpm.tar.gz" | sha256sum -c - \
 && mkdir -p /opt/pnpm && tar -xzf /tmp/pnpm.tar.gz -C /opt/pnpm && rm /tmp/pnpm.tar.gz \
 && ln -s /opt/pnpm/pnpm /usr/local/bin/pnpm && pnpm --version
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build

FROM golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/ ./internal/webassets/dist/
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/timekeepr ./cmd/timekeepr \
 && mkdir -p /out/data /out/backups && chown 65532:65532 /out/data /out/backups

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source="https://github.com/bart-sysf/timekeepr" \
      org.opencontainers.image.description="Self-hosted time and mileage registration" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /out/timekeepr /timekeepr
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/doc/timekeepr/
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build --chown=65532:65532 /out/backups /backups
USER 65532:65532
ENV TIMEKEEPR_LISTEN=:8080 TIMEKEEPR_DATA_DIR=/data TIMEKEEPR_BACKUP_DIR=/backups
EXPOSE 8080
ENTRYPOINT ["/timekeepr"]
CMD ["serve"]
