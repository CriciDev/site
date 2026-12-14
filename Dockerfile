FROM golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS toolchain

ENV GOTOOLCHAIN=local

FROM toolchain AS dev

WORKDIR /workspace

COPY go.mod go.sum ./
RUN go mod download
RUN go install github.com/cosmtrek/air@v1.51.0
RUN go install github.com/a-h/templ/cmd/templ@v0.3.1020

FROM toolchain AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/site ./cmd/site
RUN mkdir -p /rootfs/tmp && chmod 1777 /rootfs/tmp

FROM scratch

WORKDIR /app

COPY --from=build /out/site /app/site
COPY --from=build /src/assets /app/assets
COPY --from=build /src/db /app/db
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /rootfs/ /

EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=4s --start-period=15s CMD ["/app/site", "health"]

ENTRYPOINT ["/app/site"]
