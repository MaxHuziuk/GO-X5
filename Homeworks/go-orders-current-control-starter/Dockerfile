FROM golang:1.26-alpine3.23 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ENV CGO_ENABLED=0
RUN go build -trimpath -o /src/orders-api ./cmd/api
RUN go build -trimpath -o /src/orders-pricing ./cmd/pricing
RUN GOBIN=/src go install github.com/pressly/goose/v3/cmd/goose@v3.24.1

FROM alpine:3.23
WORKDIR /app

COPY --from=build /src/orders-api /usr/local/bin/orders-api
COPY --from=build /src/orders-pricing /usr/local/bin/orders-pricing
COPY --from=build /src/goose /usr/local/bin/goose
COPY migrations /app/migrations

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/orders-api"]
