FROM golang:1.25-alpine
WORKDIR /src
COPY . .
RUN go build -o /usr/local/bin/greeter .
EXPOSE 8080
CMD ["greeter"]
