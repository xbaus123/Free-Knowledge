# Lab: Nothing Works

*Wrap-Up · The Whole Course. Optional: needs Docker.*

## The ticket

> Nothing works.

That's all they wrote. This is the last lab, and it has **more than one** fault. When you fix one, the error will change instead of going away. That's progress.

| Computer | Name in the lab |
|---|---|
| The laptop | `fk-nothing-laptop` |
| The intranet server | `fk-nothing-server` |

## How it should be

- The laptop belongs on `fk-nothing-staff`, and **not** on `fk-nothing-guest`.
- Computers here use the DNS server at `127.0.0.11`, which Docker provides.
- The intranet is at `http://intranet`, on the usual port for HTTP. The web server's settings are in `/etc/site.conf`.

## Your task

Get this to work on the laptop, then click **Verify My Fix**:

```
wget -T 4 -qO- http://intranet
```

## Work upwards

There's no coworker to compare with this time. Take one layer at a time, and don't move up until the one you're on is right:

| Question | Where to look |
|---|---|
| Is the laptop on the right network? | `ip addr` on both computers |
| Can it reach the server by **address**? | `ping -c 3 ADDRESS` |
| Can it find the server by **name**? | `nslookup intranet`, and `cat /etc/resolv.conf`, which says which DNS server it uses |
| Is the service listening on the right port? | `netstat -tln` on the server |

## If you're stuck

**The address.** The two computers are on different networks. From your own terminal, plug the laptop into `fk-nothing-staff`, and unplug it from `fk-nothing-guest`.

**The name.** The laptop can reach the server by its address now, but the name still doesn't work. `/etc/resolv.conf` points to a DNS server that doesn't exist. On the laptop:

```
echo nameserver 127.0.0.11 > /etc/resolv.conf
```

**The service.** Now the connection is refused. The web server is listening on port 8080, but `http://` means port 80. On the server:

```
echo 0.0.0.0:80 > /etc/site.conf
```

Then restart it from your own terminal, with `docker restart fk-nothing-server`.

## What you just did

You started with "nothing works", and found three separate faults: at the data link and network layers, in DNS, and in the application. Each one hid the next. If you had started by changing the web server, nothing would have seemed to help, and you might have put it back.

That's what the layers are for. They let you split one big problem into small questions, and answer them in order.
