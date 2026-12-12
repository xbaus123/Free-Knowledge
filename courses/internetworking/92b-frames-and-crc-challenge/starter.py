"""Optional challenge: a CRC that refuses bad input, and Ethernet frames both ways."""

import zlib

ETHERTYPE_IPV4 = 0x0800
ETHERTYPE_ARP = 0x0806
ETHERTYPE_IPV6 = 0x86DD


# ---------------------------------------------------------------------------
# Part 1: CRC on bit strings like "101110"


def check_bits(bits):
    """Already done: raise ValueError unless bits is a string of only 0s and 1s."""
    if not isinstance(bits, str) or any(b not in "01" for b in bits):
        raise ValueError(f"not a bit string: {bits!r}")


def crc_remainder(data, generator):
    """The r CRC bits R for data and a generator G of r + 1 bits.

    Append r zeros to data, then do mod-2 long division by generator:
    wherever the leading bit is 1, XOR the generator in.
    The last r bits are the remainder.

    crc_remainder("101110", "1001") == "011"
    Raise ValueError if either argument isn't a bit string, or if the
    generator is shorter than 2 bits or doesn't start with '1'.
    """
    # TODO
    raise NotImplementedError


def crc_encode(data, generator):
    """The bits to send: data followed by its CRC bits."""
    # TODO
    raise NotImplementedError


def crc_check(codeword, generator):
    """True if codeword divides by generator with a remainder of all zeros."""
    # TODO
    raise NotImplementedError


# ---------------------------------------------------------------------------
# Part 2: real Ethernet II frames, as bytes


def build_frame(dst, src, ethertype, payload):
    """Build an Ethernet II frame.

    dst and src are MAC addresses like "3c:bd:c5:40:77:61".
    ethertype is an int such as ETHERTYPE_IPV4; write it as 2 bytes, big-endian.
    payload is bytes. Pad it with zero bytes up to 46 bytes. Raise
    ValueError if it's longer than 1500 bytes.
    Finish with the 4-byte FCS: zlib.crc32() of everything before it,
    written little-endian: zlib.crc32(body).to_bytes(4, "little")
    """
    # TODO
    raise NotImplementedError


def parse_frame(frame):
    """Take an Ethernet II frame (bytes) apart.

    Return a dictionary:
        "dst":       destination MAC as "aa:bb:cc:dd:ee:ff"
        "src":       source MAC, the same way
        "ethertype": an int
        "payload":   the bytes between the header and the FCS (padding included)
        "fcs_ok":    True if the FCS matches the rest of the frame
    Raise ValueError for a runt (under 64 bytes) or a frame over 1518 bytes.
    """
    # TODO
    raise NotImplementedError


if __name__ == "__main__":
    print(crc_remainder("101110", "1001"))

    # Uncomment these when you get to part 2.
    # frame = build_frame("ff:ff:ff:ff:ff:ff", "3c:22:fb:45:a4:85", ETHERTYPE_ARP, b"who has 192.168.1.1?")
    # print(len(frame), "bytes:", frame.hex(" "))
    # print(parse_frame(frame))
