# Dockerfile Hygiene

A `Dockerfile` is a recipe: each instruction runs in order and produces the next version of the image. The one on the right builds and runs, but it has four habits that cause trouble in real projects. This lesson only reads your files, so it works even before Docker is installed.

## Pin your base image

`FROM python:latest` means "whatever Python image is newest the day you build". Build it today and next month and you can get two different Python versions, with no change to your code. Pin a version, and prefer a small variant:

```dockerfile
FROM python:3.12-slim
```

`-slim` images drop compilers and documentation you don't need at runtime, which makes them several hundred MB smaller.

## Don't run as root

Containers run as `root` unless you say otherwise. If someone breaks into your app, they're root inside the container, one kernel bug away from the host. Create a user and switch to it after you've installed things:

```dockerfile
RUN useradd --create-home app
USER app
```

## `COPY`, not `ADD`

`ADD` copies files, but it also downloads URLs and unpacks archives automatically. That's surprising behavior to have in a line you meant as a copy. Use `COPY` unless you need those extras.

## Keep the build context small

`docker build .` sends the whole folder to the builder, including `.git`, virtual environments, and caches. A `.dockerignore` file lists what to leave out, just like `.gitignore`:

```
.git
__pycache__
.venv
```

## Your task

Fix the `Dockerfile` and `.dockerignore`:

1. Pin the base image (for example `python:3.12-slim`).
2. Replace `ADD` with `COPY`.
3. Add a non-root user and switch to it with `USER`.
4. List `.git`, `__pycache__`, and `.venv` in `.dockerignore`.

Each failing check names the line that needs attention.
