# Lab: Connection Refused

*Chapter 6 · Routing. Optional: needs Docker.*

## The ticket

> I set up the new intranet server. It works perfectly when I test it on the server, but nobody else can open it. The network must be broken.

| Computer | Name in the lab |
|---|---|
| A laptop | `fk-refused-laptop` |
| The new server | `fk-refused-server` |

## Your task

Make `http://intranet` open from the laptop, then click **Verify My Fix**.

## See it fail

Try it from the laptop, and read the error carefully:

```
docker exec -it fk-refused-laptop sh
wget -T 4 -qO- http://intranet
ping -c 3 intranet
```

Then `exit`, and test it on the server, as the person who set it up did:

```
docker exec -it fk-refused-server sh
wget -T 4 -qO- http://localhost
```

Is the network really broken? Think about what has to happen before a computer can *refuse* you.

## Useful commands

On the server:

| Command | What it shows |
|---|---|
| `netstat -tln` | Which TCP ports are listening, and **on which address** |
| `cat /etc/site.conf` | The web server's settings |

Look at the **Local Address** column for port 80. Ignore the line for `127.0.0.11`, which belongs to Docker.

## If you're stuck

1. A refusal comes **from** the server. So the packets got there and back, and the network is fine.
2. The web server is listening on `127.0.0.1:80`. That's the loopback address, which only the server itself can reach.
3. `0.0.0.0` means "every address this computer has". On the server, write that in the settings instead:
   ```
   echo 0.0.0.0:80 > /etc/site.conf
   ```
4. The web server only reads its settings when it starts. `exit`, and restart the server from your own terminal:
   ```
   docker restart fk-refused-server
   ```
5. Run `netstat -tln` on the server again to see the difference.

## Why it happens

Many programs listen only on `127.0.0.1` until you tell them otherwise. It's a safe default, because a service you haven't finished setting up isn't open to everyone. It's also why "it works on my machine" doesn't prove much: test from where your users are.
