"""A VLSM planner: give it a network and a list of groups, get back a plan."""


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


def parse_cidr(cidr):
    """'10.1.1.64/26' -> (ip_to_int('10.1.1.64'), 26)"""
    address, prefix = cidr.split("/")
    return ip_to_int(address), int(prefix)


# --- Step 1: how big a subnet? ------------------------------------------------


def hosts_to_prefix(hosts):
    """The smallest subnet that holds this many hosts: 50 -> 26, 2 -> 30."""
    for prefix in range(30, 0, -1):  # 30, 29, 28, ...: smallest subnet first
        if block_size(prefix) - 2 >= hosts:
            return prefix
    raise ValueError(f"no subnet is big enough for {hosts} hosts")


# --- Step 2: describe one subnet ----------------------------------------------


def subnet_info(cidr):
    """The addresses that matter in one subnet, as a dictionary."""
    start, prefix = parse_cidr(cidr)
    size = block_size(prefix)
    return {
        "network": int_to_ip(start),
        "broadcast": int_to_ip(start + size - 1),
        "gateway": int_to_ip(start + 1),
        "last_host": int_to_ip(start + size - 2),
        "hosts": size - 2,
    }


# --- Step 3: the plan ---------------------------------------------------------


def vlsm(cidr, needs):
    """Give each (name, hosts) in needs its own subnet, largest first.

    Return a list like [("Staff", "10.1.1.0/25"), ("Lab", "10.1.1.128/26")].
    """
    start, prefix = parse_cidr(cidr)
    end = start + block_size(prefix)  # the first address past our network

    plan = []
    next_free = start
    largest_first = sorted(needs, key=lambda need: need[1], reverse=True)
    for name, hosts in largest_first:
        prefix = hosts_to_prefix(hosts)
        plan.append((name, f"{int_to_ip(next_free)}/{prefix}"))
        next_free += block_size(prefix)

    if next_free > end:
        raise ValueError(f"these groups don't fit in {cidr}")
    return plan
