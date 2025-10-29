
# Etap 1: Budowanie aplikacji
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Kopiuj pliki go.mod i go.sum i pobierz zależności
COPY go.mod go.sum ./
RUN go mod download

# Kopiuj resztę kodu źródłowego
COPY . .

# Zbuduj aplikację
# CGO_ENABLED=0 tworzy statycznie linkowaną binarkę
# -ldflags "-s -w" usuwa symbole debugowania, zmniejszając rozmiar
RUN CGO_ENABLED=0 GOOS=linux go build -a -ldflags "-s -w" -o /tunel-server .

# Etap 2: Finalny, lekki obraz
FROM alpine:latest

WORKDIR /root/

# Kopiuj binarkę z etapu budowania
COPY --from=builder /tunel-server .

# Uruchom aplikację
CMD ["./tunel-server"]
