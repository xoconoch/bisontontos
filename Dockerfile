FROM node:24-alpine AS frontend
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.24-alpine AS backend
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/web/build ./web/build
RUN CGO_ENABLED=0 go build -buildvcs=false -ldflags="-s -w" -o /out/bisontontos .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H -u 10001 appuser && mkdir -p /data && chown appuser:appuser /data
COPY --from=backend /out/bisontontos /usr/local/bin/bisontontos
USER appuser
ENV DB_PATH=/data/bisontontos.db
ENV PORT=8080
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/bisontontos"]
