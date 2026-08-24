# syntax=docker/dockerfile:1
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server

FROM alpine:3.20
RUN addgroup -S app && adduser -S app -G app
WORKDIR /app
COPY --from=build /out/server /app/server
COPY --from=build /src/web /app/web
RUN mkdir -p /app/data && chown -R app:app /app
USER app
ENV ADDR=:8080 DB_PATH=/app/data/resolver.db STATIC_DIR=/app/web
EXPOSE 8080
ENTRYPOINT ["/app/server"]
