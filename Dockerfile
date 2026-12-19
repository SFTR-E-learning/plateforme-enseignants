# syntax=docker/dockerfile:1

# Etape 1: construire le SPA React avec Node. web/dist n'est pas committe.
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Etape 2: compiler le binaire Go statique (bibliotheque standard seule).
FROM golang:1.21-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/plateforme ./cmd/server

# Etape 3: image finale legere. Le binaire Go sert l'API et le SPA sur le meme port.
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S app && adduser -S -G app -H -h /app app \
 && mkdir -p /app/web /data \
 && chown -R app:app /app /data
WORKDIR /app
COPY --from=build /out/plateforme /app/plateforme
COPY --from=web /src/web/dist /app/web/dist
ENV PORT=8080 DATA_DIR=/data DIST_DIR=/app/web/dist
EXPOSE 8080
VOLUME ["/data"]
USER app
ENTRYPOINT ["/app/plateforme"]
