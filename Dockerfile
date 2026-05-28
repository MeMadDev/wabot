# --- build stage ---
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/server ./cmd/server

# --- run stage ---
FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /bin/server /app/server
# Bots config is baked in for Phase 0; in Phase 1 it moves to the database.
COPY bots ./bots
EXPOSE 8080
ENV PORT=8080
CMD ["/app/server"]
