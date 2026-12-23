# syntax=docker/dockerfile:1
# Minecraft Dungeons' own services for OpenPak: the api.minecraftservices.com stand-in and the
# WebRTC signaling relay. Plain HTTP inside the pod network; Traefik terminates the console's TLS.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false \
    -ldflags="-s -w -X main.version=${VERSION}" -o /out/dungeonsd ./cmd/dungeonsd

FROM gcr.io/distroless/static@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a
COPY --from=build /out/dungeonsd /dungeonsd
USER nonroot:nonroot
EXPOSE 23520 23521 23522 23525/udp 23526/udp 23527/udp 23528/udp 23529/udp
HEALTHCHECK CMD ["/dungeonsd", "healthcheck"]
ENTRYPOINT ["/dungeonsd"]
