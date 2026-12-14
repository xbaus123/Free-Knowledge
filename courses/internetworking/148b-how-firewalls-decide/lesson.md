# How a Firewall Decides

*Chapter 5 · Subnetting in Practice.*

Firewalls have come up several times in this course. A **firewall** sits between networks, and decides which traffic is allowed through. Dividing a network into subnets only helps security if something checks what crosses between them, and that's the firewall's job.

Here's how it makes each decision.

## Rules

A firewall has a list of rules. Each one describes some traffic, and says what to do with it:

| # | From | To | Port | Action |
|---|---|---|---|---|
| 1 | any | 10.0.2.10 | 443 | allow |
| 2 | 10.0.1.0/24 | 10.0.3.0/24 | any | deny |
| 3 | 10.0.1.0/24 | any | any | allow |
| 4 | any | any | any | deny |

**Port** is the destination port, which says what service the traffic is for: 443 is HTTPS, for example.

In most firewalls, the rules are read **from the top**, and the **first** one that matches decides. The rest aren't looked at. So the order matters:

- A packet from 10.0.1.5 to 10.0.3.20 matches rules 2, 3 and 4. Rule 2 comes first, so it's denied.
- If rules 2 and 3 were swapped, the same packet would be allowed.

This is different from routing, where the **most specific** match wins and the order doesn't matter.

## Deny by default

The last rule matches everything, and denies it. So anything you didn't think about is blocked, and you only list what should be allowed. Many firewalls do this even if you don't write the rule down.

## Replies

Look at rule 1 again. Anyone can send to the web server on port 443. But the server's replies go the other way, to whatever port the visitor happened to use, and no rule allows that.

You could allow everything out of the web server, but then an attacker who broke into it could connect to anywhere. Instead, most firewalls are **stateful**: they remember which connections they've allowed.

1. A packet that **starts** a connection is checked against the rules. For TCP, that's the **SYN**.
2. If it's allowed, the firewall writes the connection in a **connection table**: both addresses, and both ports.
3. Any later packet that belongs to a connection in the table is allowed, in **either direction**, without checking the rules.

So the rules are only about **who may start a connection, and to what**.

## Saying no

A firewall can refuse in two ways:

- **Drop**: throw the packet away and say nothing. The sender waits, tries again, and eventually gives up. You saw this in *Capture Detective: TCP*, as the connection that hangs.
- **Reject**: send back an error, so the sender knows immediately.

Dropping gives a stranger less information. Rejecting is kinder to your own users, who can see that something was refused.

Next, you'll be the firewall.
