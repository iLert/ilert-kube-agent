# Cross-compiles on the build platform, so multi-arch builds need no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev

COPY . .
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH make build VERSION=$VERSION

FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
COPY --from=builder /app/bin/ilert-kube-agent /bin/ilert-kube-agent
# The agent writes no files except /tmp/kubeconfig when KUBECONFIG is base64.
USER 65532:65532
CMD ["/bin/ilert-kube-agent"]
