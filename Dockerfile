FROM golang:1.23-bookworm AS builder
WORKDIR /app
COPY . .
RUN apt-get update && apt-get install -y libasound2-dev && \
    go build -o alsamixer-web ./cmd/alsamixer-web

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends libasound2 && \
    rm -rf /var/lib/apt/lists/* && useradd -u 1000 alsamixer
COPY --from=builder /app/alsamixer-web /usr/local/bin/
USER alsamixer
EXPOSE 8080
ENTRYPOINT ["alsamixer-web"]