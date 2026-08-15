# Patched Go 1.26.6 closes stdlib CVEs (HTTP/2, crypto/x509, net, mime, …).
FROM golang:1.26.6-alpine AS build
WORKDIR /src
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/kfp-exporter .

# static-debian12:nonroot — no shell, no package manager, non-root uid 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/kfp-exporter /kfp-exporter
USER nonroot:nonroot
EXPOSE 9146
ENTRYPOINT ["/kfp-exporter"]
