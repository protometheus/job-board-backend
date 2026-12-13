# syntax=docker/dockerfile:1
ARG GO_VERSION
FROM golang:${GO_VERSION} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# modernc.org/sqlite is pure Go, so no cgo is needed and the binary is static.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /jobboard ./cmd/jobboard

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /jobboard /jobboard
ENV HOST=0.0.0.0 PORT=8080 DATA_DIR=/tmp/data
EXPOSE 8080
ENTRYPOINT ["/jobboard"]
