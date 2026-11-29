# Image de l'API Go, construite en deux étapes : compilation puis image d'exécution légère.
#
# Étape 1 : compilation. Les dépendances sont téléchargées avant de copier le code,
# pour que Docker réutilise cette couche tant que go.mod et go.sum ne changent pas.
FROM golang:1.26 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Binaire statique (sans cgo) pour qu'il fonctionne sur Alpine.
RUN CGO_ENABLED=0 GOOS=linux go build -o api ./cmd/api

# Étape 2 : image d'exécution qui ne contient que le binaire compilé.
FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/api .
EXPOSE 8081
CMD ["./api"]


