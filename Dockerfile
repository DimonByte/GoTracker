# Optional: GoTracker is one executable and doesn't need Docker. This image is
# for home servers that run everything in containers. See docs/docker.md.
#
#   docker build -t gotracker .
#   docker compose up -d
#
# The base images are named by their exact content (sha256); Dependabot moves them.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
ARG TARGETOS
ARG TARGETARCH
# empty: main.go uses version.txt
ARG VERSION=
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/gotracker .

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
# security fixes made since the base image was published come first;
# ffmpeg finds intros and credits; tzdata makes TZ work
RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates ffmpeg tzdata \
    && addgroup -g 1000 gotracker \
    && adduser -D -H -u 1000 -G gotracker gotracker \
    && mkdir /data && chown gotracker:gotracker /data && chmod 700 /data
COPY --from=build /out/gotracker /usr/local/bin/gotracker
COPY LICENSE THIRD_PARTY_LICENSES.txt FFMPEG-NOTICE.txt /usr/share/licenses/gotracker/
USER gotracker
ENV GOTRACKER_DATA=/data \
    GOTRACKER_ADDR=0.0.0.0:8085 \
    GOTRACKER_SERVER=1 \
    GOTRACKER_DOCKER=1 \
    HOME=/data
VOLUME /data
EXPOSE 8085
# on localhost plain HTTP keeps answering when HTTPS is on
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s \
    CMD wget -q -O /dev/null http://127.0.0.1:8085/ping || exit 1
ENTRYPOINT ["gotracker"]
