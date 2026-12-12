"""Read an IPv4 header, check it, and forward it like a router does.

You write four short pieces.
Look for "YOUR TURN", and replace each "raise NotImplementedError" line
with your code. Everything else is already done.
"""

PROTOCOLS = {1: "ICMP", 6: "TCP", 17: "UDP"}


def bytes_to_ip(raw):
    """4 bytes -> text like '192.168.0.1' (already done)"""
    return ".".join(str(b) for b in raw)


# --- Step 1: read the header --------------------------------------------------


def parse_header(raw):
    """Return the main fields of an IPv4 header as a dictionary."""
    return {
        "version": raw[0] >> 4,  # the high half of byte 0
        "total_length": int.from_bytes(raw[2:4], "big"),  # bytes 2 and 3, as one number
        # YOUR TURN. Replace each None.
        "ttl": None,  # byte 8
        "protocol": None,  # byte 9, as a name: look it up in PROTOCOLS
        "source": None,  # bytes 12 to 15, using bytes_to_ip
        "destination": None,  # bytes 16 to 19, using bytes_to_ip
    }


# --- Step 2: the checksum -----------------------------------------------------


def checksum(data):
    """The Internet checksum of data: checksum(bytes.fromhex("45000054c000")) == 0xFAAA."""
    total = 0
    for i in range(0, len(data), 2):
        word = int.from_bytes(data[i:i + 2], "big")  # the next 2 bytes, as one number
        # YOUR TURN. Add word to total. Then, if total is bigger than 0xFFFF,
        # it no longer fits in 16 bits: subtract 0x10000 and add 1.
        raise NotImplementedError
    return 0xFFFF - total  # flip every bit


# --- Step 3: is this header undamaged? ----------------------------------------


def header_ok(raw):
    """True if the checksum of the header (the first 20 bytes) comes out as 0."""
    # YOUR TURN. One line: take the checksum of raw[:20] and compare it to 0.
    raise NotImplementedError

# --- Step 4: forward it, like a router ----------------------------------------


def forward(raw):
    """Return a copy with the TTL one lower, or None if the packet must be dropped."""
    packet = bytearray(raw)  # a copy you can change, byte by byte

    # YOUR TURN. If the TTL, packet[8], is 1 or less, return None.
    # Otherwise, make packet[8] one lower.
    raise NotImplementedError

    # Already done: the header changed, so it needs a new checksum.
    packet[10:12] = b"\x00\x00"
    packet[10:12] = checksum(packet[:20]).to_bytes(2, "big")
    return bytes(packet)


if __name__ == "__main__":
    # A ping from 172.20.10.2 to 172.20.10.1
    ping = bytes.fromhex("45000054 1c464000 4001b237 ac140a02 ac140a01")
    print(parse_header(ping))

    # Uncomment these as you finish each step.
    # print("checksum:", hex(checksum(bytes.fromhex("45000054c000"))))
    # print("header ok?", header_ok(ping))

    # packet = ping
    # while packet is not None:
    #     print("TTL", packet[8], "ok?", header_ok(packet))
    #     packet = forward(packet)
    # print("TTL would be 0: dropped")
