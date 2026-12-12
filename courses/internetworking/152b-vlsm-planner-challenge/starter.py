"""Optional challenge: strict parsing, equal splits, and why largest first matters."""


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
    # TODO
    raise NotImplementedError

# ---------------------------------------------------------------------------
# Part 2: equal-size subnets


def split(cidr, new_prefix):
    """split("10.1.1.0/24", 26) ->
    ["10.1.1.0/26", "10.1.1.64/26", "10.1.1.128/26", "10.1.1.192/26"]

    Use every subnet, the first and last included.
    Raise ValueError unless prefix <= new_prefix <= 30.
    """
    # TODO
    raise NotImplementedError

# ---------------------------------------------------------------------------
# Part 3: allocate in the order the requests arrive


def allocate_in_order(cidr, needs):
    """Give each (name, hosts) a subnet, in the order given. Don't sort.

    Each block goes at the next free address that's a multiple of its own
    size. Return a list of (name, "a.b.c.d/p"). Raise ValueError if a
    block would go past the end of the network.
    """
    # TODO
    raise NotImplementedError


if __name__ == "__main__":
    print(parse_cidr("10.1.1.64/26"))

    # Uncomment these as you finish each part.
    # print(split("10.1.1.0/24", 26))
    # print(allocate_in_order("10.1.1.0/24", [("Link", 2), ("Lab", 50), ("Printers", 12)]))

    # The same three groups, in two different orders. One of these fails.
    # print(allocate_in_order("10.1.1.0/24", [("Staff", 100), ("Lab", 50), ("Link", 2)]))
    # print(allocate_in_order("10.1.1.0/24", [("Link", 2), ("Staff", 100), ("Lab", 50)]))
