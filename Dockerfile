FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build

ARG TARGETOS TARGETARCH

WORKDIR /src

COPY go.mod VERSION *.go ./
RUN go test ./...
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/app/ishrink .

# The binary acts as the command it is called by.
RUN mkdir -p /out/app/urls /out/usr/local/bin && \
    for name in ishrink add_url list_urls delete_url; do \
        ln -s /app/ishrink /out/usr/local/bin/$name; \
    done

FROM scratch

COPY --from=build /out/ /
COPY LICENSE /app/

ENV PATH=/usr/local/bin
WORKDIR /app

EXPOSE 8080

ENTRYPOINT ["/app/ishrink"]
