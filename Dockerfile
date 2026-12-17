# syntax=docker/dockerfile:1
FROM --platform=${BUILDPLATFORM} golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS builder
ARG TARGETOS
ARG TARGETARCH
ENV GOTOOLCHAIN=local
WORKDIR /workspace

COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY api/ api/
COPY internal/ internal/
COPY pkg/ pkg/
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -o manager ./cmd

FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG VERSION=dev
ARG REVISION=unknown
LABEL org.opencontainers.image.title="CAPLXC" \
      org.opencontainers.image.source="https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.description="Cluster API infrastructure provider for Proxmox VE, derived from CAPMOX"
COPY --from=builder /workspace/manager /manager
COPY LICENSE NOTICE /licenses/
USER 65532:65532
ENTRYPOINT ["/manager"]
