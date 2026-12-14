# Lab: The Old Address

*Chapter 7 · DNS. Optional: needs Docker.*

## The ticket

> The intranet moved to a new server last week. It works for everyone except me. IT checked DNS, and they say it's correct.

| Computer | Name in the lab |
|---|---|
| The laptop with the problem | `fk-oldaddr-laptop` |
| A coworker's laptop, which works | `fk-oldaddr-coworker` |
| The new intranet server | `fk-oldaddr-server` |

## Your task

Make `http://intranet` open from the laptop, then click **Verify My Fix**. IT is right, by the way: DNS is correct.

## See it fail

```
docker exec -it fk-oldaddr-laptop sh
wget -T 4 -qO- http://intranet
```

This one hangs until it times out. So the laptop is sending packets somewhere, and nothing there is answering. Where is it sending them?

## Useful commands

On either laptop:

| Command | What it shows |
|---|---|
| `nslookup intranet` | The address that **DNS** gives for a name |
| `ping -c 2 intranet` | The address the computer **really uses**, at the start of the first line |
| `cat /etc/hosts` | Names and addresses saved on this computer |

Run the first two on the laptop, and compare the addresses. Then try them on the coworker's laptop.

## If you're stuck

1. `nslookup` and `ping` disagree on the laptop. `nslookup` always asks a DNS server. Other programs look in the **hosts file** first, and only ask DNS if the name isn't in it.
2. The laptop's `/etc/hosts` has a line for `intranet` with an old address. Take that line out.
3. You can edit the file with `vi /etc/hosts`: move to the line, type `dd` to delete it, then type `:wq` and press Enter. If you don't like `vi`, these two commands copy every other line and put them back:
   ```
   grep -v intranet /etc/hosts > /tmp/hosts
   cat /tmp/hosts > /etc/hosts
   ```
4. Don't restart the laptop. In this lab, that puts the old line back.

## Why it happens

Someone adds a line to a hosts file to test a new server, or to get around a DNS problem, and forgets about it. It works until the server moves, which might be years later. Every device has one, including yours, so when a name goes to the wrong place on only **one** computer, look there first.

It's also why attackers like the hosts file. A line for a bank's name would send you to their server, and DNS would look perfectly healthy.
