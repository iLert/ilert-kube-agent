# The builder runs on the build host's platform and cross-compiles for the
# target platform (CGO is disabled), so multi-arch builds need no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.4-trixie@sha256:430985542100b871e108ccc00e8dcc5eef08ca14ee5825e98ebf563d8ffec4ee AS builder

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
# Unprivileged user; the agent writes no files except /tmp/kubeconfig when a
# base64 KUBECONFIG is set.
USER 65532:65532
CMD ["/bin/ilert-kube-agent"]
