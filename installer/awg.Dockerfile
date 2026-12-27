# The installer validates the local base before invoking this build.
FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/awg/ internal/awg/
COPY cmd/orbit-awg/ cmd/orbit-awg/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/orbit-awg ./cmd/orbit-awg

FROM amnezia-awg2:latest
COPY --from=builder /out/orbit-awg /usr/local/bin/orbit-awg
ENTRYPOINT ["/usr/local/bin/orbit-awg"]
CMD []
