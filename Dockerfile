# Multi-stage build — produces a ~15 MB image with just the static binary.
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
RUN CGO_ENABLED=0 go build \
      -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}" \
      -o /out/finterion ./cmd/finterion

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/finterion /usr/local/bin/finterion
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/finterion"]
