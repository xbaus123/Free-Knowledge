"""Strict parsing, equal splits, and allocation in arrival order."""


# --- Helpers (already done) -------------------------------------------------


def ip_to_int(text):
    """'10.1.1.0' -> 167837952, so you can do arithmetic on addresses"""
    a, b, c, d = (int(part) for part in text.split("."))
    return (a << 24) | (b << 16) | (c << 8) | d


def int_to_ip(n):
    """167837952 -> '10.1.1.0'"""
    return ".".join(str((n >> shift) & 0xFF) for shift in (24, 16, 8, 0))


def block_size(prefix):
    """How many addresses a subnet has, usable or not: 26 -> 64"""
    return 2 ** (32 - prefix)


def hosts_to_prefix(hosts):
    """The smallest subnet that holds this many hosts: 50 -> 26, 2 -> 30"""
    if hosts < 1:
        raise ValueError("need at least one host")
    return 32 - (hosts + 1).bit_length()


# ---------------------------------------------------------------------------
# Part 1: read a network, strictly


def parse_cidr(cidr):
    """"10.1.1.64/26" -> (ip_to_int("10.1.1.64"), 26).

    Raise ValueError if there's no prefix, if it isn't a whole number from
    0 to 32, or if the address isn't a multiple of the block size, as in
    "10.1.1.8/28".
    """
    address, _, prefix = cidr.partition("/")
    if not prefix.isdigit() or int(prefix) > 32:
        raise ValueError(f"bad prefix in {cidr!r}")
    start, prefix = ip_to_int(address), int(prefix)
    if start % block_size(prefix):
        raise ValueError(f"{cidr!r} isn't a network address")
    return start, prefix

# ---------------------------------------------------------------------------
# Part 2: equal-size subnets


def split(cidr, new_prefix):
    """split("10.1.1.0/24", 26) ->
    ["10.1.1.0/26", "10.1.1.64/26", "10.1.1.128/26", "10.1.1.192/26"]

    Use every subnet, the first and last included.
    Raise ValueError unless prefix <= new_prefix <= 30.
    """
    start, prefix = parse_cidr(cidr)
    if not prefix <= new_prefix <= 30:
        raise ValueError(f"can't split a /{prefix} into /{new_prefix}s")
    size = block_size(new_prefix)
    end = start + block_size(prefix)
    return [f"{int_to_ip(n)}/{new_prefix}" for n in range(start, end, size)]

# ---------------------------------------------------------------------------
# Part 3: allocate in the order the requests arrive


def allocate_in_order(cidr, needs):
    """Give each (name, hosts) a subnet, in the order given. Don't sort.

    Each block goes at the next free address that's a multiple of its own
    size. Return a list of (name, "a.b.c.d/p"). Raise ValueError if a
    block would go past the end of the network.
    """
    start, prefix = parse_cidr(cidr)
    end = start + block_size(prefix)
    plan = []
    next_free = start
    for name, hosts in needs:
        p = hosts_to_prefix(hosts)
        size = block_size(p)
        begin = (next_free + size - 1) // size * size  # round up to a multiple of size
        if begin + size > end:
            raise ValueError(f"{name} doesn't fit in {cidr}")
        plan.append((name, f"{int_to_ip(begin)}/{p}"))
        next_free = begin + size
    return plan
