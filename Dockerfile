# Two images from one file: "web" (the default) and "prep".

FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod ./
COPY cmd cmd
COPY internal internal
COPY web/embed.go web/
COPY web/static web/static
ARG TARGETOS TARGETARCH
# Short commit hash, added to the version number of builds between releases.
ARG REVISION=""
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X yeongsa/internal/version.revision=$REVISION" \
    -o /out/ ./cmd/web ./cmd/prep

# prep needs ffmpeg and the internet (for TMDB). It runs once and exits.
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS prep
RUN apk add --no-cache ffmpeg ca-certificates
COPY --from=build /out/prep /usr/local/bin/prep
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/prep"]

# web is a single static program: no shell, no libraries, nothing else.
FROM scratch AS web
COPY --from=build /out/web /web
ENV GOMEMLIMIT=100MiB
USER 65534:65534
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/web", "-healthcheck"]
ENTRYPOINT ["/web"]
