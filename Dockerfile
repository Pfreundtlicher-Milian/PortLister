FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /portlister ./cmd/portlister

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && addgroup -g 10001 portlister && adduser -D -u 10001 -G portlister portlister
COPY --from=build /portlister /usr/local/bin/portlister
USER 10001:10001
ENTRYPOINT ["portlister"]
CMD ["-config", "/etc/portlister/config.json"]
