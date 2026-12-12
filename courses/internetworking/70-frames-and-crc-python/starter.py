"""Error detection: a parity bit, a CRC by hand, and a real Ethernet frame.

You write four short pieces.
Look for "YOUR TURN", and replace each "raise NotImplementedError" line
with your code. Everything else is already done.
"""

import zlib

ETHERTYPE_IPV4 = 0x0800
ETHERTYPE_ARP = 0x0806


# --- Helpers (already done) -------------------------------------------------


def xor(a, b):
    """XOR two bits: '0' if they're the same, '1' if they differ."""
    return "0" if a == b else "1"


def mac_to_bytes(mac):
    """'3c:bd:c5:40:77:61' -> 6 bytes"""
    return bytes.fromhex(mac.replace(":", ""))


def pad(payload):
    """Add zero bytes until the payload is at least 46 bytes, Ethernet's minimum."""
    return payload.ljust(46, b"\x00")


def fcs(body):
    """The 4-byte Frame Check Sequence: a CRC-32, sent low byte first."""
    return zlib.crc32(body).to_bytes(4, "little")


def frame_ok(frame):
    """What a NIC does: recompute the FCS and compare it to the one that arrived."""
    return fcs(frame[:-4]) == frame[-4:]


# --- Step 1: parity -----------------------------------------------------------


def parity_bit(bits):
    """The even parity bit, "0" or "1", for a string like "1110000"."""
    # YOUR TURN. Count the 1s with bits.count("1").
    # An odd count needs a "1" to make it even. n % 2 is 1 when n is odd.
    raise NotImplementedError

# --- Steps 2 and 3: CRC -------------------------------------------------------


def crc_remainder(data, generator):
    """The CRC bits for data: crc_remainder("101110", "1001") == "011"."""
    r = len(generator) - 1
    bits = list(data + "0" * r)  # append r zeros, as a list so you can change it

    for i in range(len(data)):
        # YOUR TURN. If bits[i] is "1", XOR the generator into bits, starting
        # at position i: generator[0] lines up with bits[i], generator[1] with
        # bits[i + 1], and so on. If bits[i] is "0", do nothing.
        raise NotImplementedError

    return "".join(bits[-r:])  # the last r bits are the remainder


def crc_check(codeword, generator):
    """True if codeword (data followed by its CRC bits) arrived undamaged."""
    # YOUR TURN. Use crc_remainder: an undamaged codeword leaves all zeros.
    raise NotImplementedError

# --- Step 4: a real Ethernet frame ----------------------------------------------
# | dst MAC (6) | src MAC (6) | EtherType (2) | payload (46-1500) | FCS (4) |


def build_frame(dst, src, ethertype, payload):
    """Return an Ethernet II frame as bytes."""
    # YOUR TURN. Join four pieces with + to make the body, in the order shown:
    # mac_to_bytes(dst), mac_to_bytes(src), ethertype.to_bytes(2, "big"), and
    # pad(payload). Then return the body with fcs(body) on the end.
    raise NotImplementedError

if __name__ == "__main__":
    print("parity:", parity_bit("1110000"))

    # Uncomment these as you finish each step.
    # print("remainder:", crc_remainder("101110", "1001"))
    # print("undamaged:", crc_check("101110011", "1001"))
    # print("damaged:  ", crc_check("101010011", "1001"))

    # frame = build_frame("ff:ff:ff:ff:ff:ff", "3c:22:fb:45:a4:85", ETHERTYPE_ARP, b"who has 192.168.1.1?")
    # print(len(frame), "bytes:", frame.hex(" "))
    # damaged = b"\x00" + frame[1:]
    # print("frame ok?", frame_ok(frame), " damaged frame ok?", frame_ok(damaged))
