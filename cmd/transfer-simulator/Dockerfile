FROM golang:1.24.2 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/app ./cmd/transfer-simulator

FROM alpine:3.19
RUN adduser -D -u 10001 app
USER app
COPY --from=build /out/app /app
EXPOSE 8081
ENTRYPOINT ["/app"]
