FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go install github.com/a-h/templ/cmd/templ@v0.3.1118 && /go/bin/templ generate
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.22

RUN apk add --no-cache ca-certificates && adduser -D -H app
WORKDIR /app
COPY --from=builder /out/server ./server
USER app
EXPOSE 8080
ENTRYPOINT ["./server"]
