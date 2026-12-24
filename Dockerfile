FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY testdata ./testdata
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
RUN --mount=type=cache,target=/root/.cache/go-build \
    if [ "$TARGETARCH" = arm ]; then export GOARM="${TARGETVARIANT#v}"; fi && \
    CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /out/kvgate ./cmd/kvgate

FROM scratch
LABEL org.opencontainers.image.title="kvgate" \
      org.opencontainers.image.source="https://github.com/Yashraj-Jangra/kvgate" \
      org.opencontainers.image.licenses="Apache-2.0"
COPY --from=build /out/kvgate /kvgate
COPY LICENSE /LICENSE
WORKDIR /work
USER 65532:65532
EXPOSE 8787
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/kvgate", "web", "--healthcheck"]
ENTRYPOINT ["/kvgate"]
CMD ["web", "--bind", "0.0.0.0"]
