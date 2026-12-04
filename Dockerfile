# syntax=docker/dockerfile:1

FROM golang:1.22-alpine AS build
WORKDIR /app
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Build static binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/wzj_sign ./
# Prepare writable application directories before switching to the distroless
# runtime image (which intentionally has no shell for RUN commands).
RUN mkdir -p /out/data /out/local \
    && touch /out/data/.keep /out/local/.keep

FROM gcr.io/distroless/base-debian12:nonroot
WORKDIR /app
COPY --from=build /out/wzj_sign /app/wzj_sign
COPY static /app/static
COPY --chown=nonroot:nonroot --from=build /out/data /app/data
COPY --chown=nonroot:nonroot --from=build /out/local /app/local
VOLUME ["/app/data", "/app/local"]
ENV PORT=8080
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/wzj_sign"]
