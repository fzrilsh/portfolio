# Stage 1: Compile Tailwind CSS v4
FROM node:22-alpine AS css-builder
WORKDIR /src

RUN npm install --no-save @tailwindcss/cli@^4 tailwindcss@^4

COPY web/styles ./web/styles
COPY web/templates ./web/templates
COPY web/static/js ./web/static/js

RUN npx @tailwindcss/cli -i web/styles/input.css -o /out/app.css --minify

# Stage 2: Build static Go binary
FROM golang:1.25-alpine AS go-builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
COPY --from=css-builder /out/app.css ./web/static/css/app.css

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/portfolio ./cmd/server

# Stage 3: Minimal runtime image
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 1001 -S app \
    && adduser -u 1001 -S -G app -h /app app \
    && mkdir -p /app/uploads \
    && chown -R app:app /app

COPY --from=go-builder --chown=app:app /out/portfolio /app/portfolio

USER app
WORKDIR /app

EXPOSE 80

ENTRYPOINT ["/app/portfolio"]
