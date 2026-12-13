# syntax=docker/dockerfile:1

FROM golang:1.27.5-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
        -o /out/trackingfob-server ./cmd/server \
    && go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
        -o /out/trackingfob-fetcher ./cmd/fetcher

# One image, two binaries. The api service uses the default entrypoint; the
# fetcher service overrides it with /usr/local/bin/trackingfob-fetcher.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/trackingfob-server /usr/local/bin/trackingfob-server
COPY --from=build /out/trackingfob-fetcher /usr/local/bin/trackingfob-fetcher
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/trackingfob-server"]
