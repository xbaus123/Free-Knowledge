# Lab: Fix a Broken Container

This one happens in your own terminal. Click **Reset Lab Environment** and the app creates a container called `fk-intro-api` and a network called `fk-intro-backend` on your Docker. Something's wrong with them. Use the `docker` CLI to find out what, fix it, then click **Verify My Fix**.

Everything the lab creates is named `fk-intro-…`, and resetting only touches those names, so your own containers are safe.

## Commands you'll want

| Command | What it shows or does |
|---|---|
| `docker ps` | Running containers. Add `-a` to include stopped ones. |
| `docker inspect fk-intro-api` | Everything about a container: state, health, networks, mounts. |
| `docker inspect -f '{{json .NetworkSettings.Networks}}' fk-intro-api` | Just its networks (`-f` takes a Go template). |
| `docker logs fk-intro-api` | What the container printed. |
| `docker start` / `docker stop` | Start or stop an existing container. |
| `docker network ls` | Networks on this machine. |
| `docker network connect NETWORK CONTAINER` | Attach a container to another network, without restarting it. |

## The ticket

> The API container should be up, passing its health check, and attached to `fk-intro-backend` so the backend services can reach it. Right now none of that is true.

Start with `docker ps -a` and read the `STATUS` column. When `docker ps` shows `(healthy)` next to `fk-intro-api`, check its networks.

## Your task

1. Get `fk-intro-api` running.
2. Wait for it to report healthy (a few seconds).
3. Attach it to `fk-intro-backend`.

Then click **Verify My Fix**. Stuck or made a mess? **Reset Lab Environment** puts everything back to the broken starting point.
