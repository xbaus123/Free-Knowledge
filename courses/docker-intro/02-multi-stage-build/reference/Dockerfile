FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/greeter .

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/greeter /usr/local/bin/greeter
USER app
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s CMD wget -q -O /dev/null http://localhost:8080/health || exit 1
CMD ["greeter"]
