# Packet Journey: Laptop to Server

*Chapter 4 · The Network Layer.*

Follow one packet from a laptop to a server, through a switch and two routers. At each stop, predict what happens next. Then the packet moves, and you see if the network agrees with you.

This is the network for an office with two floors. Each floor is its own network, and a router connects each one to the other:

| Network | Devices on it |
|---|---|
| 10.0.1.0/24 | Laptop, Printer, Router A |
| between the routers | Router A, Router B |
| 10.0.2.0/24 | Router B, Server |

## Two kinds of address

Everything here comes down to one idea:

- The **IP addresses** say where the packet comes from and where it's going **in the end**.
- The **MAC addresses** say which device sent the frame and which one gets it **next**.

## How it works

The map shows where the packet is. Under it are the packet's headers **as it arrives at that point**, and any value that changed since its last stop is marked. To keep things readable, MAC addresses are shown as the name of the device they belong to.

Some steps ask you to click a device on the map. When you get a step right, press **Next step**.
