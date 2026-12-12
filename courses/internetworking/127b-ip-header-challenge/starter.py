"""Optional challenge: every field of an IPv4 header, and the message ping sends."""

PROTOCOLS = {1: "ICMP", 6: "TCP", 17: "UDP"}

ICMP_ECHO_REQUEST = 8


def checksum(data):
    """The Internet checksum (RFC 1071) of some bytes.

    1. Pad an odd-length input with one zero byte.
    2. Add up the 16-bit big-endian words.
    3. Fold any carry above 16 bits back in: s = (s & 0xFFFF) + (s >> 16)
       (the same as "subtract 0x10000 and add 1" when s is over 0xFFFF)
    4. Return the ones' complement: ~s & 0xFFFF
    """
    # TODO
    raise NotImplementedError


def parse_header(raw):
    """Read an IPv4 header from raw bytes. Return a dictionary:

        {
            "version": 4,
            "header_length": 20,          # IHL * 4, in bytes
            "total_length": 84,
            "identification": 0x1C46,
            "dont_fragment": True,        # byte 6 & 0x40
            "more_fragments": False,      # byte 6 & 0x20
            "fragment_offset": 0,         # low 13 bits of bytes 6-7, times 8
            "ttl": 64,
            "protocol": "ICMP",           # PROTOCOLS name, or "unknown"
            "checksum": 0xB237,           # the field as it is, not recomputed
            "source": "172.20.10.2",
            "destination": "172.20.10.1",
        }
    """
    # TODO
    raise NotImplementedError


def echo_request(identifier, sequence, payload=b""):
    """An ICMP Echo Request: type 8, code 0, checksum (2 bytes),
    identifier (2 bytes), sequence (2 bytes), then the payload.

    Compute the checksum over the whole message with the checksum
    field set to zero.
    """
    # TODO
    raise NotImplementedError


if __name__ == "__main__":
    print(hex(checksum(b"hello")))  # 5 bytes, so an odd one at the end: 0xbc2d

    # Uncomment these as you finish each part.
    # print(parse_header(bytes.fromhex("45000054 1c464000 4001b237 ac140a02 ac140a01")))
    # print(echo_request(1, 0, b"hi").hex(" "))
