FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -o /out/seed ./cmd/seed

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/api /usr/local/bin/api
COPY --from=build /out/seed /usr/local/bin/seed
COPY migrations /app/migrations
COPY openapi.yaml /app/openapi.yaml
ENV MIGRATIONS_DIR=/app/migrations
ENV OPENAPI_PATH=/app/openapi.yaml
ENV HTTP_ADDR=:8080
EXPOSE 8080
CMD ["api"]
