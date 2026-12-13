# syntax=docker/dockerfile:1

FROM golang:1.27.5-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/trackingfob-server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/trackingfob-server /usr/local/bin/trackingfob-server
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/trackingfob-server"]
