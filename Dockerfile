# Shared by the test and build stages; gcc is for -race. The Go version matches go.mod's.
FROM golang:1.27.5-alpine AS source
RUN apk add --no-cache gcc musl-dev
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# Built before every deploy: a failure stops the deploy. The cache mount keeps compiled packages between builds.
FROM source AS test
RUN unformatted="$(gofmt -l .)" && [ -z "$unformatted" ] || { echo "These files need gofmt:"; echo "$unformatted"; exit 1; }
RUN --mount=type=cache,target=/root/.cache/go-build go vet ./...
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=1 go test -race -count=1 ./...

FROM source AS builder
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o plop-web ./cmd/plop-web

# Pinned on purpose; bumped with a release.
FROM alpine:3.24
COPY --from=builder /app/plop-web /plop-web
USER 10001:10001
EXPOSE 3115
CMD ["/plop-web", "serve"]
