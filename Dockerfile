# syntax=docker/dockerfile:1

FROM node:22-alpine AS frontend
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# go:embed needs the frontend's build output in place before compiling.
COPY --from=frontend /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/orbit ./cmd/orbit

FROM alpine:3.23
RUN apk add --no-cache ca-certificates wget \
 && addgroup -S orbit \
 && adduser -S orbit -G orbit

COPY --from=backend /out/orbit /usr/local/bin/orbit
COPY internal/awg/NOTICE /usr/share/licenses/orbit/amneziawg-go

# Holds orbit's own users/session key/organizations/activity log --
# not the ZeroTier controller's own data. Mount a volume here, or
# override ORBIT_DATA_DIR.
RUN mkdir -p /data && chown orbit:orbit /data
VOLUME ["/data"]
USER orbit
WORKDIR /data

ENV ORBIT_LISTEN=127.0.0.1:3000 \
    ORBIT_DATA_DIR=/data
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:3000/healthz || exit 1

ENTRYPOINT ["orbit"]
