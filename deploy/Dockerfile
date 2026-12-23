FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY backend/ backend/
COPY frontend/ frontend/
RUN go test -mod=readonly ./backend && go vet -mod=readonly ./backend
ARG TARGETOS TARGETARCH
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/orbit ./backend
RUN set -eu; mkdir -m 700 /state; touch /state/.keep; \
    mkdir /notices; cp "$(go env GOROOT)/LICENSE" /notices/go.txt; \
    go list -mod=readonly -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./backend | sort -u > /tmp/modules; \
    while read -r name dir; do \
      test -n "$name" || continue; mkdir -p "/notices/$name"; cp "$dir"/LICENSE* "/notices/$name/"; \
    done < /tmp/modules

FROM scratch
LABEL org.opencontainers.image.title="Orbit" \
      org.opencontainers.image.description="Self-hosted HTTPS dashboard with synchronized settings and simulated node traffic" \
      org.opencontainers.image.source="https://github.com/Outlain/orbit" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /out/orbit /orbit
COPY --from=build /notices /usr/share/doc/orbit/licenses/
COPY --from=build --chown=65532:65532 /state/ /data/
COPY LICENSE NOTICE.md /usr/share/doc/orbit/
WORKDIR /app
COPY frontend/ frontend/
USER 65532:65532
ENV ORBIT_DATA=/data ORBIT_LISTEN=:8443
VOLUME ["/data"]
EXPOSE 8443
ENTRYPOINT ["/orbit"]
