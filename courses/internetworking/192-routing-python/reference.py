"""A router's brain: choose a route, learn routes from neighbors, avoid loops."""

ALL_ONES = 0xFFFFFFFF
INFINITY = 16  # RIP's "unreachable"


# --- Helpers (already done) -------------------------------------------------


def ip_to_int(text):
    """'10.1.2.0' -> one 32-bit number"""
    a, b, c, d = (int(part) for part in text.split("."))
    return (a << 24) | (b << 16) | (c << 8) | d


def mask(length):
    """The mask for a prefix length, as a number"""
    return (ALL_ONES << (32 - length)) & ALL_ONES


def prefix_length(cidr):
    """'10.1.2.0/24' -> 24"""
    return int(cidr.split("/")[1])


def matches(cidr, address):
    """Is address inside cidr? matches('10.1.2.0/24', '10.1.2.50') is True."""
    network = ip_to_int(cidr.split("/")[0])
    m = mask(prefix_length(cidr))
    return ip_to_int(address) & m == network & m


def costs(table):
    """What a router tells its neighbors: {'C': (3, 'A')} -> {'C': 3}"""
    return {dest: cost for dest, (cost, next_hop) in table.items()}


# --- Step 1: longest prefix match ---------------------------------------------


def lookup(table, destination):
    """The next hop of the longest prefix that matches, or None if none do.

    table is a list of (cidr, next_hop), in any order.
    """
    best_hop = None
    best_length = -1
    for cidr, next_hop in table:
        if matches(cidr, destination) and prefix_length(cidr) > best_length:
            best_hop = next_hop
            best_length = prefix_length(cidr)

    return best_hop


# --- Step 2: distance vector --------------------------------------------------


def dv_update(me, links, vectors):
    """Work out my routes from what my neighbors tell me.

    links:   {neighbor: cost of my link to it}
    vectors: {neighbor: {destination: the cost that neighbor reports}}
    Returns  {destination: (cost, next_hop)}
    """
    table = {}
    for neighbor in sorted(links):
        # A neighbor can reach itself at cost 0, plus everything it reported.
        reported = {neighbor: 0, **vectors.get(neighbor, {})}
        for dest, their_cost in reported.items():
            if dest == me:
                continue  # I don't need a route to myself
            total = links[neighbor] + their_cost
            if dest not in table or total < table[dest][0]:
                table[dest] = (total, neighbor)

    # Already done: leave out anything too far away to reach.
    return {dest: route for dest, route in table.items() if route[0] < INFINITY}


# --- Step 3: path vector ------------------------------------------------------


def accept_path(my_asn, as_path):
    """False if my own AS number is already in as_path, because that's a loop."""
    return my_asn not in as_path
