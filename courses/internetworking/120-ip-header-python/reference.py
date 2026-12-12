"""Read an IPv4 header, check it, and forward it like a router does."""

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
        "ttl": raw[8],
        "protocol": PROTOCOLS[raw[9]],
        "source": bytes_to_ip(raw[12:16]),
        "destination": bytes_to_ip(raw[16:20]),
    }


# --- Step 2: the checksum -----------------------------------------------------


def checksum(data):
    """The Internet checksum of data: checksum(bytes.fromhex("45000054c000")) == 0xFAAA."""
    total = 0
    for i in range(0, len(data), 2):
        word = int.from_bytes(data[i:i + 2], "big")  # the next 2 bytes, as one number
        total += word
        if total > 0xFFFF:
            total = total - 0x10000 + 1
    return 0xFFFF - total  # flip every bit


# --- Step 3: is this header undamaged? ----------------------------------------


def header_ok(raw):
    """True if the checksum of the header (the first 20 bytes) comes out as 0."""
    return checksum(raw[:20]) == 0

# --- Step 4: forward it, like a router ----------------------------------------


def forward(raw):
    """Return a copy with the TTL one lower, or None if the packet must be dropped."""
    packet = bytearray(raw)  # a copy you can change, byte by byte

    if packet[8] <= 1:
        return None
    packet[8] -= 1

    # Already done: the header changed, so it needs a new checksum.
    packet[10:12] = b"\x00\x00"
    packet[10:12] = checksum(packet[:20]).to_bytes(2, "big")
    return bytes(packet)
