# ---- Stage 1: build ----
# Full Go toolchain, used only to compile. None of it ends up in the final image.
FROM golang:1.27-alpine AS build
WORKDIR /src

# Download dependencies first: Docker caches this layer, so later builds
# that only change our code skip the download.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0 gives a static binary (pgx is pure Go, no C compiler needed).
# Templates and static files are embedded, so the binary is all we need.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/schoolos .

# ---- Stage 2: run ----
# A tiny image with just the binary (about 20 MB instead of ~800 MB).
FROM alpine:3
RUN adduser -D -H appuser
COPY --from=build /out/schoolos /usr/local/bin/schoolos
# Never run a web server as root inside the container.
USER appuser
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s \
  CMD wget -qO- http://localhost:8080/healthz || exit 1
CMD ["schoolos"]
