FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o s3-console .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/s3-console .
EXPOSE 8088
CMD ["./s3-console"]
