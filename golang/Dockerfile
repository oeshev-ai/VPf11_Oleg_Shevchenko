FROM golang:1.26 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/userserver .

FROM alpine:3.22

RUN adduser -D -u 1000 appuser \
    && mkdir -p /data \
    && chown appuser:appuser /data

COPY --from=build /out/userserver /userserver

USER appuser
EXPOSE 5000
VOLUME ["/data"]

ENTRYPOINT ["/userserver"]
CMD ["-addr", "0.0.0.0:5000", "-db", "/data/users.db"]
