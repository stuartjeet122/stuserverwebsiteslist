FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/stuserver ./cmd/server

FROM alpine:3.20

RUN apk add --no-cache ca-certificates && \
    addgroup -S stuserver && adduser -S -G stuserver stuserver

COPY --from=build --chown=stuserver:stuserver /out/stuserver /app/stuserver
COPY --chown=stuserver:stuserver data/websites.example.json /data/websites.json
COPY --chown=stuserver:stuserver static /app/static

USER stuserver
WORKDIR /app
EXPOSE 8080

ENV HOST=0.0.0.0
ENV PORT=8080
ENV WEBSITES_REGISTRY_PATH=/data/websites.json
ENV STATIC_ASSETS_PATH=/app/static

ENTRYPOINT ["/app/stuserver"]
