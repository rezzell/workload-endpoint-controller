# Build the registry with patched dependencies and ship only the server binary.
FROM golang:1.26 AS builder
WORKDIR /build
RUN go mod init catalog-build && \
    go mod edit -require=github.com/go-openapi/swag/yamlutils@v0.27.1 \
        -require=github.com/go-git/go-git/v5@v5.19.2 \
        -require=github.com/klauspost/compress@v1.20.2 \
        -require=google.golang.org/grpc@v1.83.2 \
        -require=github.com/operator-framework/operator-registry@v1.74.0 \
        -require=golang.org/x/crypto@v0.62.0 \
        -require=golang.org/x/net@v0.65.0 \
        -require=golang.org/x/text@v0.45.0 \
        -require=github.com/go-jose/go-jose/v4@v4.1.6 && \
    CGO_ENABLED=0 go build -tags containers_image_openpgp -mod=mod -trimpath -o /bin/opm github.com/operator-framework/operator-registry/cmd/opm

COPY catalog /configs
RUN /bin/opm serve /configs --cache-dir=/cache --cache-only

FROM scratch
COPY --from=builder --chown=65532:65532 /cache /tmp/cache
COPY --from=builder /bin/opm /bin/opm
COPY catalog /configs
EXPOSE 50051
USER 65532:65532
ENTRYPOINT ["/bin/opm", "serve", "/configs", "--cache-dir=/tmp/cache"]
