FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /miniterminal .

FROM alpine:3.19
RUN apk add --no-cache openssh-client
WORKDIR /app
COPY --from=builder /miniterminal .
EXPOSE 8080
ENTRYPOINT ["./miniterminal"]
