# Before the Labs

*Chapter 5 · Subnetting in Practice.*

So far, the networks in this course have been drawings. The labs are real ones, running on your own computer, and each one is broken. You find out why and fix it.

There are four, spread over the rest of the course. They're **optional**: they need a free program called Docker, and you can finish the course without them.

## What Docker does here

**Docker** runs **containers**. For these labs, think of a container as a tiny computer. It has its own files, its own IP address, and its own network connection. Docker also makes the **networks** that connect them, and it keeps separate networks apart, just as a router or VLAN would.

So a lab might be a laptop, a server, and two networks. They're all real enough that `ping`, `wget` and the rest behave the way they would anywhere else.

## Setting up

1. Install Docker Desktop from docker.com. Colima and OrbStack work too, and so does Docker Engine on Linux.
2. Start it, and wait until it says it's running.
3. Open a terminal: **Terminal** on macOS and Linux, or **PowerShell** on Windows.
4. Type `docker ps` and press Enter. If you see a line of headings, such as `CONTAINER ID` and `IMAGE`, you're ready.

The first lab downloads a small image, of a few megabytes. After that, they work offline.

## How a lab works

1. Click **Reset Lab Environment**. The app builds the lab, already broken.
2. Work in your terminal until it's fixed.
3. Click **Verify My Fix**.

You can reset as often as you like. Everything a lab makes has a name that starts with `fk-`, and nothing else on your computer is touched.

## Sitting down at a computer

This is the one command you need. It opens a terminal **inside** one of the lab's computers:

```
docker exec -it fk-wrongnet-laptop sh
```

Now everything you type runs on that computer, until you type `exit`. The start of each line tells you where you are: `laptop$` means you're on the laptop. If you get lost, type `exit` to come back to your own computer.

A few commands only work from your own terminal, and they all start with `docker`:

| Command | What it does |
|---|---|
| `docker ps` | Lists the computers that are running |
| `docker network ls` | Lists the networks |
| `docker network connect NETWORK COMPUTER` | Plugs a computer into a network |
| `docker network disconnect NETWORK COMPUTER` | Unplugs it |
| `docker restart COMPUTER` | Turns it off and on again |

## Troubleshooting

It's tempting to change things until something works. This is quicker:

1. **See it fail yourself**, and read the exact error. A connection that *hangs* and one that's *refused* have different causes.
2. **Compare** with a computer that works.
3. **Work upwards.** Does it have the right address? Can it reach the other computer? Does the name give the right address? Is the service listening?
4. **Change one thing**, then test again.

Next, the first lab.
