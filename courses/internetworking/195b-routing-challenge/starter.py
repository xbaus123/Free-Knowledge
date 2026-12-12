"""Optional challenge: Dijkstra's algorithm, and RPKI route origin validation."""

import heapq

ALL_ONES = 0xFFFFFFFF


# ---------------------------------------------------------------------------
# Helpers, done for you.


def ip_to_int(text):
    a, b, c, d = (int(part) for part in text.split("."))
    return (a << 24) | (b << 16) | (c << 8) | d


def mask(prefix):
    """The mask for a prefix length, as a 32-bit integer."""
    return (ALL_ONES << (32 - prefix)) & ALL_ONES


def parse_cidr(cidr):
    """"10.1.2.0/24" -> (ip_to_int("10.1.2.0"), 24)."""
    ip, prefix = cidr.split("/")
    return ip_to_int(ip), int(prefix)


# ---------------------------------------------------------------------------
# Part 1: link state


def dijkstra(graph, source):
    """Shortest paths from source.

    graph maps each router to {neighbor: link_cost}. Return
    {destination: (cost, first_hop)} for every router you can reach,
    not including source itself. first_hop is the neighbor of source that
    the path starts through.

    For the network in the readings, dijkstra(graph, "A")["D"] == (4, "B").
    """
    # TODO
    raise NotImplementedError


# ---------------------------------------------------------------------------
# Part 2: BGP security


def origin_validate(roas, prefix, origin_asn):
    """RPKI route origin validation.

    roas is a list of (roa_prefix, max_length, asn). A ROA covers an announced
    prefix when the prefix lies inside the ROA's prefix (it's at least as long,
    and its first roa-length bits match).

    Return "valid" if some covering ROA has the same asn and the announced
    length is <= its max_length; "invalid" if ROAs cover it but none match;
    "not found" if no ROA covers it.
    """
    # TODO
    raise NotImplementedError


if __name__ == "__main__":
    graph = {
        "A": {"B": 1, "C": 4},
        "B": {"A": 1, "C": 2, "D": 5},
        "C": {"A": 4, "B": 2, "D": 1},
        "D": {"B": 5, "C": 1, "E": 3},
        "E": {"D": 3},
    }
    print(dijkstra(graph, "A"))  # every first hop is B

    # Uncomment this when you get to part 2. A hijack: it should be invalid.
    # print(origin_validate([("203.0.113.0/24", 25, 64500)], "203.0.113.128/25", 64999))
