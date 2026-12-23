FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY backend/ backend/
COPY frontend/ frontend/
COPY shared/ shared/
COPY collector/ collector/
COPY integration/ integration/
COPY LICENSE NOTICE.md ./
RUN set -eu; mkdir -m 700 /state; touch /state/.keep; \
    mkdir /notices; cp "$(go env GOROOT)/LICENSE" /notices/go.txt; \
    go list -mod=readonly -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./backend ./collector/cmd/orbit-agent | sort -u > /tmp/modules; \
    while read -r name dir; do \
      test -n "$name" || continue; mkdir -p "/notices/$name"; cp "$dir"/LICENSE* "/notices/$name/"; \
    done < /tmp/modules
ARG ORBIT_TEST_BANDWIDTH=0
RUN go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/orbit ./backend && \
    go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/orbit-agent ./collector/cmd/orbit-agent && \
    ORBIT_TEST_SERVER=/out/orbit ORBIT_TEST_AGENT=/out/orbit-agent go test -mod=readonly -count=1 ./... && \
    go vet -mod=readonly ./...

FROM build AS agent-build
COPY install/install.sh /release/install.sh
RUN set -eu; for arch in amd64 arm64; do \
      GOOS=linux GOARCH=$arch go build -mod=readonly -trimpath -ldflags="-s -w" -o "/release/orbit-agent-linux-$arch" ./collector/cmd/orbit-agent; \
    done; \
    mkdir /bundle; cp LICENSE NOTICE.md /bundle/; cp -R /notices /bundle/licenses; \
    tar -czf /release/notices.tar.gz -C /bundle .; \
    cd /release; sha256sum install.sh orbit-agent-linux-* notices.tar.gz > SHA256SUMS

FROM scratch AS agent-files
COPY --from=agent-build /release/ /

FROM build AS dashboard-build
ARG TARGETOS TARGETARCH
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/orbit ./backend

FROM scratch
LABEL org.opencontainers.image.title="Orbit" \
      org.opencontainers.image.description="Self-hosted Bitcoin, Monero and XRP Ledger node dashboard" \
      org.opencontainers.image.source="https://github.com/Outlain/orbit" \
      org.opencontainers.image.licenses="MIT"
COPY --from=dashboard-build /out/orbit /orbit
COPY --from=build /notices /usr/share/doc/orbit/licenses/
COPY --from=build --chown=65532:65532 /state/ /data/
COPY LICENSE NOTICE.md /usr/share/doc/orbit/
WORKDIR /app
COPY frontend/ frontend/
USER 65532:65532
ENV ORBIT_DATA=/data ORBIT_LISTEN=:8443 ORBIT_COLLECTOR_LISTEN=:8444
VOLUME ["/data"]
EXPOSE 8443 8444
ENTRYPOINT ["/orbit"]
