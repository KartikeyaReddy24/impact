FROM golang:1.25-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/building-management ./cmd/server

FROM alpine:3.21

WORKDIR /app
COPY --from=build /bin/building-management /app/building-management

EXPOSE 8080
CMD ["/app/building-management"]
