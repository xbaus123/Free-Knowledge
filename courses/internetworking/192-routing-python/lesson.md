# A Router's Brain in Python

*Chapter 6 · Routing.*

A router does two jobs. For every packet, it picks the best route from its table. In the background, it talks to its neighbors to keep that table right. In this exercise you'll write a small version of both.

There are three steps, and each one is only a few lines. The examples all come from this chapter's readings.

## Step 1: longest prefix match

`lookup(table, destination)` picks the route for one packet. The table is a list of pairs, a prefix and where to send it:

```python
table = [("200.23.16.0/21", 0), ("200.23.24.0/24", 1), ("200.23.24.0/21", 2), ("0.0.0.0/0", 3)]
```

Several prefixes can match the same address, and the **longest** one wins. So go through the table and remember the best match so far, like finding the biggest number in a list. For `200.23.24.170`:

| Prefix | Matches? | Length | Best so far |
|---|---|---|---|
| `200.23.16.0/21` | no | | none |
| `200.23.24.0/24` | yes | 24 | interface 1 |
| `200.23.24.0/21` | yes | 21, shorter | interface 1 |
| `0.0.0.0/0` | yes | 0, shorter | interface 1 |

Two helpers do the fiddly parts: `matches(cidr, address)` says whether an address is inside a prefix, and `prefix_length(cidr)` gives its length.

## Step 2: distance vector

`dv_update(me, links, vectors)` works out a router's routes from what its neighbors report. The rule is the one from the reading:

> cost through a neighbor = **my link to it** + **the cost it reports**

Keep the cheapest. Here's router A, with links to B (cost 1) and C (cost 4):

| Through | To | Link + reported | What A does |
|---|---|---|---|
| B | B | 1 + 0 = 1 | new: save it |
| B | C | 1 + 2 = 3 | new: save it |
| B | D | 1 + 3 = 4 | new: save it |
| B | E | 1 + 6 = 7 | new: save it |
| C | C | 4 + 0 = 4 | 3 is cheaper: keep it |
| C | B | 4 + 2 = 6 | 1 is cheaper: keep it |
| C | D | 4 + 1 = 5 | 4 is cheaper: keep it |
| C | E | 4 + 4 = 8 | 7 is cheaper: keep it |

The two loops that visit every neighbor and destination are written for you. You write the inside: add up the cost, and save the route if it's new or cheaper. Each route is saved as a pair, `(cost, next_hop)`, so D ends up as `(4, "B")`.

**Stuck?** Put `print(neighbor, dest, total)` after you work out `total`, click **Run**, and compare with the table.

## Step 3: path vector

BGP avoids loops by passing along the whole path of networks, as a list of AS numbers. If your own number is already in the list, the route has been through you before, so you reject it.

`accept_path(my_asn, as_path)` returns `True` if the path is safe to accept, and `False` if it contains `my_asn`.

## Watch it go wrong

Once step 2 works, uncomment the last lines of the file and click **Run**. The link to C has failed, but A and B keep believing each other, and the cost creeps up until it reaches RIP's infinity, 16, and the route finally disappears (`None`). That's **count to infinity** from the reading, and your own code is doing it.

Do one step at a time. **Run tests** runs tests for each step, so you can check step 1 before you start step 2.

Want more? An optional challenge at the end of this chapter has you write Dijkstra's algorithm, and the check that catches BGP hijacks.
