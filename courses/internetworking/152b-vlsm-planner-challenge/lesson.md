# Optional Challenge: Why Largest First?

*Chapter 5 · Subnetting in Practice.*

**This one is optional.** It's harder than the regular exercises, and nothing later depends on it. If you'd rather keep going, click **Next** and come back any time.

In *A VLSM Planner in Python*, sorting the groups largest first meant every block landed in the right place by itself. Here you'll allocate blocks in whatever order they arrive, as happens when a network grows over the years, and see what it costs.

`hosts_to_prefix` and the other helpers are already written.

## Part 1: read a network, strictly

`parse_cidr(cidr)` turns `"10.1.1.64/26"` into `(integer, 26)`. Raise `ValueError` if:

- the prefix is missing, or isn't a whole number from 0 to 32, or
- the address isn't the start of a block. A /28 has 16 addresses, so `10.1.1.8/28` isn't a real network: 8 isn't a multiple of 16. The remainder operator `%` tells you whether one number is a multiple of another.

Check the prefix is made of digits (`text.isdigit()`) before you turn it into a number.

## Part 2: equal-size subnets

`split(cidr, new_prefix)` cuts a network into subnets that are all the same size, like the four /26s in the equal-size subnets reading. Use every subnet, the first and last included. Raise `ValueError` if `new_prefix` is smaller than the network's own prefix, or bigger than 30.

`range(start, end, step)` counts in steps of any size.

## Part 3: allocate in the order given

`allocate_in_order(cidr, needs)` is like `vlsm`, but **without** sorting. Now a block might not be allowed to start at the next free address, so you have to round up to the next multiple of its size:

```python
begin = (next_free + size - 1) // size * size
```

For example, after a /30 at the start of `10.1.1.0/24`, the next free address is .4. A /26 has 64 addresses, so it can't start there. It rounds up to .64, and the 60 addresses in between are skipped.

Raise `ValueError` if a block would go past the end of the network.

The last two lines of the starter file try the same three groups in two different orders. One fits and the other doesn't. Work out where the space went, and you'll know why VLSM goes largest first.

Use **Run** to try things out, and **Run tests** to check your work.
