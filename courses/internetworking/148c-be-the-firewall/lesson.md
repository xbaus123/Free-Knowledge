# Be the Device: Firewall

*Chapter 5 · Subnetting in Practice.*

You're a firewall between the Internet and a small company. Every packet has to get past you.

## Your job

For every packet:

1. **Check your connection table.** If the packet belongs to a connection you already allowed, in either direction, pass it on.
2. **Otherwise, read your rules from the top.** The first one that matches decides.
3. If it's allowed, pass it on, and **write down the new connection**. If it's denied, drop it.

## What you're protecting

| Subnet | What's there |
|---|---|
| 10.0.1.0/24 | The office: staff laptops |
| 10.0.2.0/24 | The web server, which the public can use |
| 10.0.3.0/24 | The database, which the public must never reach |

## How it works

Your rules and connections are under the map, and new rows are marked. Addresses are written with their port, so `10.0.2.10:443` is port 443 on 10.0.2.10. The **Port** in a rule is the **destination** port.

The company's addresses are private, so in real life NAT would be involved too. It's left out here to keep the addresses readable. When you get a step right, press **Next step**.
