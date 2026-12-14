# Your Network: The Way Out

*Chapter 6 · Routing. Optional.*

Your packets pass through other people's routers to reach a website. Here you find out how many, and where the time goes. Then you look at who your computer is talking to right now.

## 1. Trace a path

**This step needs the internet.**

**Predict:** how many routers are there between you and example.com? Then count them:

| System | Command |
|---|---|
| macOS, Linux | `traceroute -n example.com` |
| Windows | `tracert -4 -d example.com` |

The `-n` or `-d` skips looking up names, which makes it much faster. Some Linux systems don't include `traceroute`, so you may have to install it. Press Ctrl+C if it gets stuck in a long run of stars.

Look for these things:

- **Hop 1.** Do you recognize it? Check the map you drew in *Address and Router*, or look up your default gateway again.
- **Private addresses.** Which hops start with 10, 192.168, or 172.16 to 172.31? Addresses from 100.64 to 100.127 are similar: internet providers use them inside their own networks.
- **Stars.** Do any hops not answer, when later ones do?
- **The biggest jump in time.** Where is it? It's often the link between your home and your provider, or a long distance.

## 2. Distance is time

Light travels about 200 km in a millisecond through fiber. A reply has to come back too, so **1 ms of round trip is at most 100 km**.

Take the time from your last hop, and work out the farthest away that server could be. For a round trip of 30 ms, it's 3,000 km. The real distance is usually a lot less, because routers and Wi-Fi take time too.

Now trace a site that's based in another part of the world, such as a university. Many big sites keep copies near you, so they can seem closer than you'd expect.

## 3. Who are you talking to?

**You don't need the internet for this step, but it's more interesting if you have it.**

Open a website or two, and then run:

| System | Connections | What's listening |
|---|---|---|
| macOS | `netstat -an -p tcp` | Look for `LISTEN` |
| Windows | `netstat -an` | Look for `LISTENING` |
| Linux | `ss -tan` | Look for `LISTEN` |

**Predict:** which port number will you see most often on the far side of the `ESTABLISHED` connections? Count a few.

Then look at the lines that are **listening**. Each is a program on your computer that's waiting for someone to connect. Sort them into two groups by their local address:

- `127.0.0.1` or `::1`: only your own computer can connect.
- `*`, `0.0.0.0` or `::`: other devices may be able to, unless a firewall stops them.

It's normal to have some in both groups, such as file sharing or music streaming. If you want to know which program one belongs to, `lsof -nP -iTCP -sTCP:LISTEN` lists yours on macOS and Linux.

## Add to your map

Write in the number of hops, the first address that isn't private, and the round trip to the last hop.

Your results are about your own network, so think twice before posting them publicly. Nothing you type in a terminal is sent to this app.

Now answer the questions.
