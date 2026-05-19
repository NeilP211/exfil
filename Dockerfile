# syntax=docker/dockerfile:1

# --- build stage ---
FROM golang:1.23-alpine AS build
ENV GOTOOLCHAIN=auto
WORKDIR /src
COPY server/ ./server/
WORKDIR /src/server
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /exfil-server ./cmd/exfil-server

# --- runtime stage ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /exfil-server /exfil-server
EXPOSE 8080
ENTRYPOINT ["/exfil-server"]
