"""A router's brain: choose a route, learn routes from neighbors, avoid loops.

You write three short pieces.
Look for "YOUR TURN", and replace each "raise NotImplementedError" line
with your code. Everything else is already done.
"""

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
        # YOUR TURN. If cidr matches destination, AND prefix_length(cidr) is
        # more than best_length, this is the best route so far: save its
        # next_hop in best_hop and its length in best_length.
        raise NotImplementedError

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
            # YOUR TURN.
            #   1. total = the cost of my link to this neighbor, links[neighbor],
            #      plus their_cost.
            #   2. If dest isn't in table yet, or total is less than the cost
            #      already there, table[dest][0], then save (total, neighbor)
            #      in table[dest].
            raise NotImplementedError

    # Already done: leave out anything too far away to reach.
    return {dest: route for dest, route in table.items() if route[0] < INFINITY}


# --- Step 3: path vector ------------------------------------------------------


def accept_path(my_asn, as_path):
    """False if my own AS number is already in as_path, because that's a loop."""
    # YOUR TURN. One line: "x not in some_list" is True or False.
    raise NotImplementedError


if __name__ == "__main__":
    table = [("200.23.16.0/21", 0), ("200.23.24.0/24", 1), ("200.23.24.0/21", 2), ("0.0.0.0/0", 3)]
    print("200.23.24.170 goes to interface", lookup(table, "200.23.24.170"))

    # Uncomment these as you finish each step.
    # links = {"B": 1, "C": 4}
    # vectors = {"B": {"A": 1, "C": 2, "D": 3, "E": 6}, "C": {"A": 3, "B": 2, "D": 1, "E": 4}}
    # print("A's routes:", dv_update("A", links, vectors))

    # Count to infinity: A - B - C in a line, and the link from B to C just failed.
    # a = {"B": (1, "B"), "C": (2, "B")}
    # for update in range(7):
    #     b = dv_update("B", {"A": 1}, {"A": costs(a)})
    #     a = dv_update("A", {"B": 1}, {"B": costs(b)})
    #     print("B's route to C:", b.get("C"), "  A's route to C:", a.get("C"))
