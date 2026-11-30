# Two Services with Docker Compose

Real apps are several containers: a web server, a cache, a database. **Docker Compose** describes them in one `docker-compose.yml` and starts them together with `docker compose up`. This stack has a web service (built from the read-only `Dockerfile`) and a Redis cache, and two bugs.

## Networks: who can talk to whom

Compose puts services on networks. Services on a **shared** network can reach each other, and Docker's built-in DNS lets them use the **service name** as a hostname: from `web`, the cache is simply `cache:6379`. Services on separate networks can't see each other at all. That's useful for isolation (keep the database off the network the internet-facing proxy is on) and a classic cause of "connection refused".

```yaml
services:
  web:
    networks: [frontend, backend]   # a service can join several
  cache:
    networks: [backend]
```

After a run, the **topology diagram** draws your services and the networks joining them.

## Volumes: data that outlives containers

A container's filesystem is thrown away when the container is removed, and `docker compose down` removes them. A **named volume** is storage Docker keeps separately and mounts back in:

```yaml
services:
  cache:
    volumes:
      - redis-data:/data   # Redis saves to /data
volumes:
  redis-data: {}
```

## Your task

Edit `docker-compose.yml` so that:

1. `web` can reach `cache` on port 6379 (put them on a shared network).
2. Redis's data in `/data` survives the stack being torn down and started again (mount a named volume).

The grader starts your stack, checks the web page, looks up and connects to `cache` from inside `web`, then writes a key to Redis, runs `docker compose down` and `up` again, and reads the key back. If something fails, open the **Logs** tab to see each container's output.
