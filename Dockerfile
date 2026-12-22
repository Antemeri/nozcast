# Stage 1: build. The binary is static (no CGO), so it is compiled for the target platform
# (amd64, arm64) on the platform of the builder: no emulation, even for a multi-platform image.
FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /nozcast ./cmd/nozcast

# Stage 2: the final image only holds the binary and the root certificates.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /nozcast /nozcast
ENV NOZCAST_ADDR=:8080 NOZCAST_DATA_DIR=/data NOZCAST_DOWNLOADS_DIR=/downloads
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s CMD ["/nozcast", "health"]
ENTRYPOINT ["/nozcast"]
