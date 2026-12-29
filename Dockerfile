FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
ARG TARGETOS TARGETARCH VERSION=dev COMMIT=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags "-s -w -X github.com/prometheus/common/version.Version=$VERSION -X main.gitCommit=$COMMIT" \
    -o /bin/exporter .

# CA certificates only: no shell, no package manager
FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /bin/exporter /bin/exporter

ENTRYPOINT [ "/bin/exporter" ]
