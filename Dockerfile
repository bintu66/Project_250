# step 1: build with the full go image
FROM golang:1.27-alpine AS build
WORKDIR /src

# deps first so docker can cache them
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# static binary, templates + css are inside it already
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/classtrail .

# step 2: small image with only the binary (~20 MB)
FROM alpine:3
RUN adduser -D -H appuser
COPY --from=build /out/classtrail /usr/local/bin/classtrail
# dont run as root
USER appuser
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s \
  CMD wget -qO- http://localhost:8080/healthz || exit 1
CMD ["classtrail"]
