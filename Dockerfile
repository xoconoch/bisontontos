ARG VERSION=1.5.2

FROM node:24-alpine AS frontend
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27.5-alpine AS backend
ARG VERSION
WORKDIR /src
RUN apk add --no-cache ca-certificates upx
COPY go.mod go.sum ./
RUN go mod download
# Solo fuentes Go; los cambios de frontend no deben invalidar estas capas.
COPY *.go ./
COPY internal ./internal
COPY --from=frontend /src/web/build ./web/build
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -tags nodynamic -buildvcs=false -ldflags="-s -w -X main.version=${VERSION}" -o /out/bisontontos . \
    && upx --lzma -9 /out/bisontontos \
    && mkdir -p /out/data /out/tmp \
    && chown 10001:10001 /out/data \
    && chmod 1777 /out/tmp

FROM scratch
COPY --from=backend /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=backend /out/bisontontos /usr/local/bin/bisontontos
COPY --from=backend --chown=10001:10001 /out/data /data
# SQLite necesita un directorio temporal escribible (ORDER BY/FTS y KNN grandes).
COPY --from=backend --chmod=1777 /out/tmp /tmp
USER 10001:10001
ENV DB_PATH=/data/bisontontos.db
ENV PORT=8080
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/bisontontos"]
