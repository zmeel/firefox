# syntax=docker/dockerfile:1

# Stap 1: het poortje testen en bouwen.
FROM golang:1.27-alpine AS build
WORKDIR /source
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go test ./... \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gateway . \
 && install -d -o 1000 -g 1000 -m 0700 /data /shared

# Stap 2: een lege image met alleen het poortje erin.
FROM scratch
COPY --from=build /gateway /gateway
COPY --from=build --chown=1000:1000 --chmod=0700 /data /data
COPY --from=build --chown=1000:1000 --chmod=0700 /shared /shared
USER 1000:1000
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/gateway", "check-health"]
ENTRYPOINT ["/gateway"]
