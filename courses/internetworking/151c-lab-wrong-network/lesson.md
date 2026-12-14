# Lab: Plugged Into the Wrong Network

*Chapter 5 · Subnetting in Practice. Optional: needs Docker.*

## The ticket

> I moved desks this morning and now I can't open the intranet. My coworker is right next to me and theirs works fine.

| Computer | Name in the lab |
|---|---|
| The laptop that moved | `fk-wrongnet-laptop` |
| The coworker's laptop, which works | `fk-wrongnet-coworker` |
| The intranet server | `fk-wrongnet-server` |

There are two networks: `fk-wrongnet-staff` and `fk-wrongnet-guest`.

## Your task

Get the laptop working again, then click **Verify My Fix**. It should be on the network it belongs on, and **only** that one.

Start by clicking **Reset Lab Environment**. If this is your first lab, read the lesson before this one.

## See it fail

Sit down at the laptop, and try the intranet:

```
docker exec -it fk-wrongnet-laptop sh
wget -T 4 -qO- http://intranet
```

`wget` fetches a web page. `-T 4` gives up after 4 seconds, and `-qO-` prints the page instead of saving it. You'll see `bad address`, which means the laptop couldn't find any computer called `intranet`.

Type `exit`, then try the same thing on the coworker's laptop.

## Useful commands

On either laptop:

| Command | What it shows |
|---|---|
| `ip addr` | Its IP addresses, and how long the network part is. Ignore `lo`, which is the loopback. |
| `ip route` | Where it sends packets |
| `ping -c 3 ADDRESS` | If another computer answers |

You have everything you need once you've compared `ip addr` on the two laptops. Work out each one's network, as you've done throughout this chapter.

## If you're stuck

1. The two laptops have different network parts, so they're on different networks. The laptop is on the guest one.
2. Networks are plugged in from **your own** terminal, so `exit` first.
3. Use `docker network connect` to plug the laptop into the staff network, and `docker network disconnect` to unplug it from the guest one. Both take the network's name first, and then the computer's.

## Why it happens

In an office, this is a wall socket or Wi-Fi name that belongs to the wrong VLAN. The laptop has a perfectly good address, for a network that can't reach what it needs. Leaving it on both networks would work too, but then it would be a bridge between your guests and your staff.
