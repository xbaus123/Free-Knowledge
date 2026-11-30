# Shrink It: Multi-Stage Builds

The Go server on the right works: submit it now and the HTTP checks pass. But look at the image size in the **layer breakdown**. It's around 300 MB to ship an 8 MB program.

## Where the megabytes go

An image is a stack of **layers**, one per instruction that changes files. `docker history <image>` lists them, and the breakdown bar after each run shows the same thing: each layer's instruction, its size, and its share of the image.

In the starter, almost everything comes from `FROM golang:1.25-alpine`: the Go compiler, the standard library sources, and the build cache. Your program needs none of that to *run*. It needs it to *build*.

## Two stages, one image

A multi-stage Dockerfile has more than one `FROM`. Each starts a fresh stage, and only the **last** stage becomes the image. Earlier stages are scratch space you can copy results out of:

```dockerfile
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /out/greeter .

FROM alpine:3.20
COPY --from=build /out/greeter /usr/local/bin/greeter
CMD ["greeter"]
```

`CGO_ENABLED=0` makes a static binary that runs on any Linux, with no C library needed. The final image is Alpine (about 8 MB) plus your binary. The compiler never leaves the build stage, and it won't appear in the layer breakdown at all.

Copying `go.mod` before the source is a caching habit: Docker reuses a layer when its inputs haven't changed, so dependency downloads (when you have them) aren't repeated for every code edit.

## A health check

`HEALTHCHECK` tells Docker how to ask your app whether it's working. Docker runs it every interval and marks the container `healthy` or `unhealthy`, which Compose and orchestrators use to wait for your app or restart it:

```dockerfile
HEALTHCHECK --interval=10s --timeout=3s CMD wget -q -O /dev/null http://localhost:8080/health || exit 1
```

Alpine's BusyBox includes `wget`, so this needs nothing extra.

## Your task

Rewrite the `Dockerfile` so that:

1. It builds in a `golang:1.25-alpine` stage and runs from `alpine:3.20`.
2. The final image is **30 MB or less**.
3. The server runs as a non-root user (`adduser -D app`, then `USER app`).
4. It has a `HEALTHCHECK` that requests `/health`.

Keep `EXPOSE 8080`. The engine builds the image, starts it on a random local port, and calls `/health` and `/` for real.
