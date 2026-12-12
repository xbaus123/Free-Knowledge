"""Encapsulation: send data down a tiny network stack, and bring it back up.

Going down, each layer puts its own header in front of what it gets.
Coming up, each layer removes its own header and hands up the rest.
"""

import struct
import zlib


# --- Helpers (already done) -------------------------------------------------


def ip_to_bytes(ip):
    """'10.0.0.1' -> b'\\x0a\\x00\\x00\\x01'"""
    return bytes(int(part) for part in ip.split("."))


def bytes_to_ip(raw):
    """b'\\x0a\\x00\\x00\\x01' -> '10.0.0.1'"""
    return ".".join(str(b) for b in raw)


def mac_to_bytes(mac):
    """'aa:bb:cc:00:11:22' -> 6 bytes"""
    return bytes(int(part, 16) for part in mac.split(":"))


def bytes_to_mac(raw):
    """6 bytes -> 'aa:bb:cc:00:11:22'"""
    return ":".join(f"{b:02x}" for b in raw)


# --- Transport layer (already done: use it as your example) -------------------
# | src port (2) | dst port (2) | data length (2) | data ... |


def transport_wrap(data, src_port, dst_port):
    """Return the segment: the transport header followed by data."""
    header = struct.pack("!HHH", src_port, dst_port, len(data))
    return header + data


def transport_unwrap(segment):
    """Return (src_port, dst_port, data)."""
    src_port, dst_port, length = struct.unpack("!HHH", segment[:6])
    data = segment[6:]
    return src_port, dst_port, data


# --- Network layer ---------------------------------------------
# | src IP (4) | dst IP (4) | payload length (2) | segment ... |
#   bytes 0-3    bytes 4-7    bytes 8-9            bytes 10 onward


def network_wrap(segment, src_ip, dst_ip):
    """Return the packet: the network header followed by the segment."""
    header = ip_to_bytes(src_ip) + ip_to_bytes(dst_ip) + struct.pack("!H", len(segment))
    return header + segment


def network_unwrap(packet):
    """Return (src_ip, dst_ip, segment), with the IPs as text."""
    return bytes_to_ip(packet[:4]), bytes_to_ip(packet[4:8]), packet[10:]


# --- Data link layer (already done) -------------------------------------------
# | dst MAC (6) | src MAC (6) | payload length (2) | packet ... | FCS (4) |


def link_wrap(packet, src_mac, dst_mac):
    """Return the frame: header, packet, then the FCS trailer."""
    header = mac_to_bytes(dst_mac) + mac_to_bytes(src_mac) + struct.pack("!H", len(packet))
    fcs = struct.pack("!I", zlib.crc32(header + packet))
    return header + packet + fcs


def link_unwrap(frame):
    """Return (src_mac, dst_mac, packet). Raise ValueError if the frame was damaged."""
    fcs = struct.pack("!I", zlib.crc32(frame[:-4]))
    if fcs != frame[-4:]:
        raise ValueError("FCS mismatch: the frame was corrupted")
    return bytes_to_mac(frame[6:12]), bytes_to_mac(frame[:6]), frame[14:-4]


# --- The whole trip -----------------------------------------------------------


def send(data, src, dst):
    """Wrap data in all three layers and return the frame.

    src and dst look like {"mac": "aa:aa:aa:00:00:01", "ip": "10.0.0.1", "port": 5000}.
    """
    segment = transport_wrap(data, src["port"], dst["port"])
    packet = network_wrap(segment, src["ip"], dst["ip"])
    return link_wrap(packet, src["mac"], dst["mac"])


def receive(frame):
    """Already done: the same trip in reverse, outermost layer first."""
    src_mac, dst_mac, packet = link_unwrap(frame)
    src_ip, dst_ip, segment = network_unwrap(packet)
    src_port, dst_port, data = transport_unwrap(segment)
    return {
        "data": data,
        "src": {"mac": src_mac, "ip": src_ip, "port": src_port},
        "dst": {"mac": dst_mac, "ip": dst_ip, "port": dst_port},
    }
