# Capture Detective: TCP

*Chapter 4 · The Network Layer.*

"It won't connect" can mean very different things. The first few packets of a TCP connection tell you which one you've got, and who to call about it.

## How to read these

Each line is one TCP packet. **From** and **To** are sockets: an IP address, then a port. **Time** is in seconds from the start of the capture. All three were captured on the client, `10.0.0.5`.

## What a SYN can get back

| Answer to the SYN | What it means | What the user sees |
|---|---|---|
| **SYN, ACK** | A program is listening on that port | It connects |
| **RST** | The host is there, but nothing is listening on that port | "Connection refused", right away |
| **Nothing** | The packets are being lost or dropped: the host is off, or a firewall is throwing them away | A long wait, then "timed out" |

With no answer, TCP sends its SYN again, waiting longer each time.

## The cases

- **Case 1** (questions 1 to 3): a connection that works, so you know what normal looks like.
- **Case 2** (questions 4 to 6): *"The test site on port 8080 fails the instant I click."*
- **Case 3** (questions 7 to 10): *"Logging in to our server just hangs."* Two connections are mixed together here, as they would be in a real capture. Use the ports to tell them apart.

There are 10 questions. Most are answered by clicking a packet. Where you're asked to select several, pick them all and then press **Check**. A wrong answer costs nothing, so try again.
