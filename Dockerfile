# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
WORKDIR /app
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Build for the requested image, even when the builder runs on another CPU.
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/wzj_sign .
# Prepare writable application directories before switching to the distroless
# runtime image (which intentionally has no shell for RUN commands).
RUN mkdir -p /out/data /out/local \
    && touch /out/data/.keep /out/local/.keep

FROM gcr.io/distroless/base-debian12:nonroot
WORKDIR /app
COPY --from=build /out/wzj_sign /app/wzj_sign
COPY static /app/static
COPY examples/config.example.yml /app/examples/config.example.yml
COPY --chown=nonroot:nonroot --from=build /out/data /app/data
COPY --chown=nonroot:nonroot --from=build /out/local /app/local
VOLUME ["/app/data", "/app/local"]
ENV PORT=8080 LISTEN_HOST=0.0.0.0
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/wzj_sign"]
