# Three Addresses: Port, IP, and MAC

*Chapter 1 · Intro to Networks.*

You've met headers, and you know each layer adds its own. Most of what goes *in* those headers is addresses. Three layers have one each, and each answers a different question:

| Address | Layer | Question it answers | Example |
|---|---|---|---|
| **Port** | 4 Transport | Which **program** on the computer? | `443` |
| **IP address** | 3 Network | Which **computer**, anywhere on the Internet? | `203.0.113.20` |
| **MAC address** | 2 Data Link | Which **device on this link** gets it next? | `3c:bd:c5:40:77:61` |

## Port: which program

Your computer may be running a browser, a game, and a chat app at once, and data arrives for all of them. A **port** is a number from 0 to 65535 that tells the computer which program a piece of data belongs to.

Servers wait on well-known ports, so clients know where to knock: 80 for HTTP, 443 for HTTPS. Your own side of the conversation usually gets a temporary port, such as 51000, picked by your operating system.

(This has nothing to do with the physical ports you plug cables into. It's the same word for two different things.)

## IP address: which computer

An **IP address** says which computer the data is for, wherever it is. Routers read it to choose a path. An IPv4 address is written as four numbers with dots between them, each from 0 to 255: `203.0.113.20`.

Your IP address depends on the network you're connected to. Take your laptop from home to a café and it gets a different one.

## MAC address: which device on this link

A **MAC address** identifies a piece of network hardware, such as your laptop's Wi-Fi card. It's normally set at the factory, and it's written as six pairs of characters with colons between them: `3c:bd:c5:40:77:61`. Those characters are hexadecimal, which the next reading explains.

MAC addresses only matter on one link, between neighbors. Your laptop puts the *router's* MAC address on a frame, because the router is the next device to receive it, even when the data is going to another continent.

## All three on one trip

Your laptop asks a web server for a page, through your home router:

```
            link 1                          link 2, 3, 4 …
  Laptop ───────────▶ Home router ───────────────────────────▶ Web server

  Port:  to 443       stays the same the whole way
  IP:    to server    stays the same the whole way
  MAC:   to router    replaced on every link with the next device's
```

Think of a letter to someone in a large office. The IP address is the street address, the port is the name of the person inside, and the MAC address is whoever carries the letter on the next leg of the trip.

## Source and destination

Every one of these comes in a pair. Headers carry a **source** address (who sent it) as well as a **destination** address (who it's for), so the other side knows where to send its reply. You'll often see them shortened to `src` and `dst`.

Later chapters cover each address in depth. For now, you only need to know which is which.

Next, a short check on the three addresses.
