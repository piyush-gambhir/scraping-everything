# syntax=docker/dockerfile:1

# One image with the program, Chromium and Blood Browser.
#   docker build -t scrape .
#   docker run --rm --read-only --tmpfs /tmp --security-opt seccomp=docker/seccomp.json scrape fetch https://example.com
# SECURITY.md explains the seccomp profile.

FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /scrape ./cmd/scrape
# The parser for PDF files as machine code. Without it, every process that reads a PDF makes it again.
RUN /scrape prepare-pdf /pdfium && chmod -R a+rX /pdfium

# Blood Browser is pre-alpha and unaudited. The version and its checksum are pinned here.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979 AS blood
ARG TARGETARCH
ADD --checksum=sha256:8280d911ca4b123d770bdae730066028b949377da358ce9e8a40d217397af449 \
    https://github.com/context-dot-dev/blood-browser/releases/download/v0.1.12/blood-browser-linux-arm64.gz /arm64.gz
ADD --checksum=sha256:8671c280575f8b568869f02c2dc51c84338bcbe4a8cd6ff359641ea9d3a6fd2c \
    https://github.com/context-dot-dev/blood-browser/releases/download/v0.1.12/blood-browser-linux-x64.gz /amd64.gz
RUN gunzip -c "/$TARGETARCH.gz" > /blood-browser && chmod 755 /blood-browser

FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979 AS browsers
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates chromium-headless-shell \
        fonts-liberation fonts-noto-cjk fonts-noto-color-emoji fonts-noto-core \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 10001 --no-create-home --home-dir /tmp --shell /usr/sbin/nologin scrape
COPY --from=blood /blood-browser /usr/local/bin/blood-browser
ENV SCRAPE_BLOOD_PATH=/usr/local/bin/blood-browser
USER 10001:10001
WORKDIR /tmp

# The tests, with both browsers. Chromium's sandbox needs the seccomp profile, which CI's plain
# "docker run" does not have, so it is off for the tests' own pages.
FROM browsers AS test
USER root
# The full browser takes other switches than the headless shell, and people may point the program at it.
RUN apt-get update && apt-get install -y --no-install-recommends procps chromium && rm -rf /var/lib/apt/lists/*
COPY --from=build /usr/local/go /usr/local/go
COPY --from=build /go/pkg/mod /go/pkg/mod
COPY --from=build --chown=10001:10001 /src /src
USER 10001:10001
WORKDIR /src
ENV PATH=/usr/local/go/bin:$PATH GOMODCACHE=/go/pkg/mod GOCACHE=/tmp/go-build GOFLAGS=-mod=readonly GOTOOLCHAIN=local \
    CGO_ENABLED=0 SCRAPE_TEST_BROWSERS=all SCRAPE_CHROMIUM_NO_SANDBOX=true SCRAPE_TEST_FULL_CHROMIUM=/usr/lib/chromium/chromium
CMD ["go", "test", "-count=1", "-p=2", "./..."]

FROM browsers
COPY --from=build /scrape /usr/local/bin/scrape
COPY --from=build /pdfium /usr/local/share/scrape/pdfium
COPY LICENSE THIRD_PARTY_NOTICES /usr/share/doc/scrape/
# Inside a container, loopback cannot be reached from outside. The program refuses to listen here
# without SCRAPE_TOKEN.
ENV SCRAPE_LISTEN=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["scrape"]
CMD ["serve"]
