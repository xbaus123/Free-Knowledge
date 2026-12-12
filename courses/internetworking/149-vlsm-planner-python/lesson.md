# A VLSM Planner in Python

*Chapter 5 · Subnetting in Practice.*

You've planned networks by hand: pick a size for each group, then hand out blocks, largest first. Now write a program that does it for you. Give it a network and a list of groups, and it gives back the whole plan.

There are three steps, and each one is only a few lines.

## Addresses are just numbers

An IP address is a 32-bit number written in four parts, so you can do arithmetic on it. The helpers convert back and forth:

```python
start = ip_to_int("10.1.1.0")   # 167837952
int_to_ip(start + 64)           # "10.1.1.64"
```

Adding 64 moves you 64 addresses along, even across a dot: one past `10.1.1.255` is `10.1.2.0`.

The helper `block_size(prefix)` tells you how many addresses a subnet has: `block_size(26)` is `64`.

## Step 1: how big a subnet?

`hosts_to_prefix(hosts)` finds the smallest subnet that holds a group. Two addresses in every subnet are taken, by the network and the broadcast, so a /26 has 64 − 2 = 62 usable ones.

The loop tries every size for you, smallest subnet first. You write the inside: if this size has enough usable addresses, return it.

## Step 2: describe one subnet

`subnet_info(cidr)` returns the addresses that matter. For `10.1.1.64/26`, where `size` is 64:

| | Address | Where it is |
|---|---|---|
| network | `10.1.1.64` | `start` |
| gateway | `10.1.1.65` | the one after the network address |
| last host | `10.1.1.126` | the one before the broadcast |
| broadcast | `10.1.1.127` | the last address in the block |

The network is done for you. Work out the others from `start` and `size`. Careful with the broadcast: 64 addresses starting at .64 end at **.127**, not .128.

## Step 3: the plan

`vlsm(cidr, needs)` hands out the blocks. `needs` is a list of groups, like `("Staff", 100)`. Sorting them largest first is done for you.

The variable `next_free` is the first address nobody has yet. For each group, work out its prefix, give it the block that starts at `next_free`, then move `next_free` past it. Here's the reading's example, `10.1.1.0/24`:

| Group | Prefix | Size | Gets | Then `next_free` is |
|---|---|---|---|---|
| | | | | `10.1.1.0` |
| Staff (100) | 25 | 128 | `10.1.1.0/25` | `10.1.1.128` |
| Lab (50) | 26 | 64 | `10.1.1.128/26` | `10.1.1.192` |
| Printers (12) | 28 | 16 | `10.1.1.192/28` | `10.1.1.208` |
| Link 1 (2) | 30 | 4 | `10.1.1.208/30` | `10.1.1.212` |
| Link 2 (2) | 30 | 4 | `10.1.1.212/30` | `10.1.1.216` |

Every block has to start on a multiple of its own size. You don't need any code for that: going largest first makes it come out right every time.

**Stuck?** Put `print(name, prefix, int_to_ip(next_free))` at the end of your loop, click **Run**, and compare with the table.

Once it works, uncomment the last lines of the file and click **Run** to print the whole plan. Then try it on a network of your own.

Do one step at a time. **Run tests** runs tests for each step, so you can check step 1 before you start step 2.

Want more? An optional challenge at the end of this chapter shows what goes wrong when you don't go largest first.
