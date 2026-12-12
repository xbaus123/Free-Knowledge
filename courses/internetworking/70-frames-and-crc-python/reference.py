"""Error detection: a parity bit, a CRC by hand, and a real Ethernet frame.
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
    return "1" if bits.count("1") % 2 else "0"

# --- Steps 2 and 3: CRC -------------------------------------------------------


def crc_remainder(data, generator):
    """The CRC bits for data: crc_remainder("101110", "1001") == "011"."""
    r = len(generator) - 1
    bits = list(data + "0" * r)  # append r zeros, as a list so you can change it

    for i in range(len(data)):
        if bits[i] == "1":
            for j in range(len(generator)):
                bits[i + j] = xor(bits[i + j], generator[j])

    return "".join(bits[-r:])  # the last r bits are the remainder


def crc_check(codeword, generator):
    """True if codeword (data followed by its CRC bits) arrived undamaged."""
    return "1" not in crc_remainder(codeword, generator)

# --- Step 4: a real Ethernet frame ----------------------------------------------
# | dst MAC (6) | src MAC (6) | EtherType (2) | payload (46-1500) | FCS (4) |


def build_frame(dst, src, ethertype, payload):
    """Return an Ethernet II frame as bytes."""
    body = mac_to_bytes(dst) + mac_to_bytes(src) + ethertype.to_bytes(2, "big") + pad(payload)
    return body + fcs(body)
