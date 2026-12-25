# Tools for .gitlab-ci.yml (CONTINUITY): what a laptop needs to run the full
# local gate and the E2E suite. Nothing here comes from github.com or ghcr.io.
# Keep GO_VERSION equal to tools/versions.env and FLUTTER_VERSION equal to
# .github/workflows/ci.yml; scripts/test_continuity.sh checks both.
ARG GO_VERSION=1.26.12
FROM docker:29-cli AS docker
FROM golang:${GO_VERSION}-bookworm
ARG FLUTTER_VERSION=3.44.9
RUN apt-get update \
	&& apt-get install -y --no-install-recommends jq openssl python3 python3-yaml unzip xz-utils \
	&& rm -rf /var/lib/apt/lists/*
COPY --from=docker /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker /usr/local/libexec/docker/cli-plugins /usr/local/libexec/docker/cli-plugins
RUN curl -fsSL "https://storage.googleapis.com/flutter_infra_release/releases/stable/linux/flutter_linux_${FLUTTER_VERSION}-stable.tar.xz" \
	| tar -xJ -C /opt \
	&& git config --system --add safe.directory '*'
ENV PATH="/opt/flutter/bin:${PATH}"
