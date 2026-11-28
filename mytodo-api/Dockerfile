FROM golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/mytodo-api ./cmd/api

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -u 10001 app

WORKDIR /app
COPY --from=build /out/mytodo-api /usr/local/bin/mytodo-api
RUN mkdir -p /data/attachments && chown -R app:app /data

USER app
ENV PORT=8080 \
    DB_PATH=/data/data.db \
    UPLOAD_DIR=/data/attachments \
    TZ=Asia/Shanghai \
    SEED_DEMO=true

EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["mytodo-api"]
