FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/typhoon-response ./cmd/server

FROM alpine:3.22
RUN addgroup -S app && adduser -S -G app app && mkdir -p /data && chown app:app /data
USER app
COPY --from=build /out/typhoon-response /usr/local/bin/typhoon-response
ENV LISTEN_ADDR=:8080 DATABASE_PATH=/data/response.db
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/typhoon-response"]
