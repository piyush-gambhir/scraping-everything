# syntax=docker/dockerfile:1

# The comparison, in our own image: it has the Chromium that the reference needs. run.sh builds it.
ARG OURS=se-rivals-ours
FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOMAXPROCS=4 go build -trimpath -o /rivals ./bench/rivals

FROM ${OURS}
COPY --from=build /rivals /usr/local/bin/rivals
COPY bench/score/sites.txt /sites.txt
USER root
RUN mkdir /results && chown 10001:10001 /results
USER 10001:10001
ENTRYPOINT ["rivals", "-sites", "/sites.txt", "-out", "/results"]
CMD []
