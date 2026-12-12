"""Dijkstra's algorithm, and RPKI route origin validation."""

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
    result = {}
    queue = [(0, source, None)]
    done = set()
    while queue:
        cost, node, first = heapq.heappop(queue)
        if node in done:
            continue
        done.add(node)
        if node != source:
            result[node] = (cost, first)
        for neighbor, link in graph.get(node, {}).items():
            if neighbor not in done:
                heapq.heappush(queue, (cost + link, neighbor, neighbor if node == source else first))
    return result


# ---------------------------------------------------------------------------
# Part 2: BGP security


def origin_validate(roas, prefix, origin_asn):
    net, length = parse_cidr(prefix)
    covered = False
    for roa_prefix, max_length, asn in roas:
        roa_net, roa_len = parse_cidr(roa_prefix)
        if length >= roa_len and net & mask(roa_len) == roa_net:
            covered = True
            if asn == origin_asn and length <= max_length:
                return "valid"
    return "invalid" if covered else "not found"
