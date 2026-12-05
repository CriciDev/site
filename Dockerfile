FROM golang:1.26.1-alpine AS dev

WORKDIR /workspace

COPY go.mod go.sum ./
RUN go mod download
RUN go install github.com/cosmtrek/air@v1.51.0
RUN go install github.com/a-h/templ/cmd/templ@v0.3.1020

FROM golang:1.26.1-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /out/site ./cmd/site

FROM scratch

WORKDIR /app

COPY --from=build /out/site /app/site
COPY --from=build /src/assets /app/assets
COPY --from=build /src/db /app/db
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=4s --start-period=15s CMD ["/app/site", "health"]

ENTRYPOINT ["/app/site"]
