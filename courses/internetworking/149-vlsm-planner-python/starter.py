"""A VLSM planner: give it a network and a list of groups, get back a plan.

You write three short pieces.
Look for "YOUR TURN", and replace each "raise NotImplementedError" line
with your code. Everything else is already done.
"""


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
        # YOUR TURN. If a subnet with this prefix has enough usable addresses
        # for hosts, return prefix. Usable means block_size(prefix) - 2.
        raise NotImplementedError

    raise ValueError(f"no subnet is big enough for {hosts} hosts")


# --- Step 2: describe one subnet ----------------------------------------------


def subnet_info(cidr):
    """The addresses that matter in one subnet, as a dictionary."""
    start, prefix = parse_cidr(cidr)
    size = block_size(prefix)
    return {
        "network": int_to_ip(start),
        # YOUR TURN. Replace each None. start and size are numbers, so do the
        # arithmetic first, then turn the answer into text with int_to_ip.
        "broadcast": None,  # the last address
        "gateway": None,  # the first usable address, just after the network address
        "last_host": None,  # the last usable address, just before the broadcast
        "hosts": None,  # how many usable addresses, as a number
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
        # YOUR TURN. Four short lines:
        #   1. Find the prefix this group needs, with hosts_to_prefix.
        #   2. Make its CIDR text: f"{int_to_ip(next_free)}/{prefix}"
        #   3. Append (name, that text) to plan.
        #   4. Move next_free past this subnet, by adding its block_size.
        raise NotImplementedError

    if next_free > end:
        raise ValueError(f"these groups don't fit in {cidr}")
    return plan


if __name__ == "__main__":
    print("100 hosts need a /", hosts_to_prefix(100), sep="")

    # Uncomment these as you finish each step.
    # print(subnet_info("166.23.9.16/28"))

    # needs = [("Link 1", 2), ("Staff", 100), ("Printers", 12), ("Lab", 50), ("Link 2", 2)]
    # for name, cidr in vlsm("10.1.1.0/24", needs):
    #     info = subnet_info(cidr)
    #     print(f"{name:14} {cidr:15} hosts {info['gateway']} to {info['last_host']}")
