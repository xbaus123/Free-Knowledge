# Optional Challenge: Dijkstra and BGP Hijacks

*Chapter 6 · Routing.*

**This one is optional.** It's harder than the regular exercises, and nothing later depends on it. If you'd rather keep going, click **Next** and come back any time.

In *A Router's Brain in Python*, your router believed whatever its neighbors said. Here are two ways to do better: work out the routes yourself from a full map, and check whether an announcement is allowed at all.

## Part 1: Dijkstra's algorithm

`dijkstra(graph, source)` is what every OSPF router runs. The graph maps each router to its links, like `{"A": {"B": 1, "C": 4}, ...}`. Return `{destination: (cost, first_hop)}` for every router you can reach, leaving out `source` itself.

The idea, from the link state reading: again and again, take the closest router you haven't finished with, then see where its links lead.

Python's `heapq` hands you the closest one cheaply. It keeps a list where the smallest item always comes out first, and tuples are compared by their first value, so put the cost first:

```python
queue = [(0, source, None)]                        # (cost, router, first_hop)
cost, router, first_hop = heapq.heappop(queue)     # take out the cheapest
heapq.heappush(queue, (cost + 1, "B", "B"))        # add one
```

One way to build it:

1. Keep a `set` of finished routers, and loop while the queue isn't empty.
2. Pop the cheapest. If that router is already finished, skip it: you found a cheaper way there earlier.
3. Otherwise, mark it finished and save its cost and first hop (unless it's `source`).
4. Push each of its neighbors that isn't finished, with the cost of going through this router.

The **first hop** is the trick. When you step out of `source`, the first hop is the neighbor itself. After that, every router you reach has the same first hop as the router you reached it through.

Check your steps against the worked table in the link state reading.

## Part 2: catch a hijack

`origin_validate(roas, prefix, origin_asn)` does RPKI origin validation. Each ROA is `(roa_prefix, max_length, asn)`, and says "this AS may announce this prefix, or pieces of it up to this length."

A ROA **covers** an announcement when the announced prefix lies inside the ROA's prefix. That means both:

- the announced prefix is at least as long as the ROA's, and
- their first bits are the same, up to the ROA's length: `net & mask(roa_length) == roa_net`.

Then return:

| Result | When |
|---|---|
| `"valid"` | Some covering ROA has the same AS, and the announced length is no more than its max length |
| `"invalid"` | At least one ROA covers it, but none of them allow it |
| `"not found"` | No ROA covers it |

Check every ROA before you decide on `"invalid"`, because a later one might allow it.

Use **Run** to try things out, and **Run tests** to check your work.
