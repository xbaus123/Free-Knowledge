import unittest

from solution import checksum, forward, header_ok, parse_header

# The classic example header (Wikipedia, "IPv4 header checksum"):
# 192.168.0.1 -> 192.168.0.199, UDP, TTL 64, DF set, checksum 0xB861.
CLASSIC = bytes.fromhex("450000730000400040 11b861c0a80001c0a800c7".replace(" ", ""))

# A ping from the chapter's Mac to its hotspot: 172.20.10.2 -> 172.20.10.1.
PING = bytes.fromhex("450000541c46400040 01b237ac140a02ac140a01".replace(" ", ""))


class Step1ParseHeader(unittest.TestCase):
    def test_ttl_and_protocol(self):
        """Step 1: parse_header reads the TTL and the protocol's name"""
        self.assertEqual(parse_header(CLASSIC)["ttl"], 64)
        self.assertEqual(parse_header(CLASSIC)["protocol"], "UDP")
        self.assertEqual(parse_header(PING)["protocol"], "ICMP")

    def test_addresses(self):
        """Step 1: parse_header reads the source and destination addresses"""
        self.assertEqual(parse_header(CLASSIC)["source"], "192.168.0.1")
        self.assertEqual(parse_header(CLASSIC)["destination"], "192.168.0.199")


class Step2Checksum(unittest.TestCase):
    def test_lesson_example(self):
        """Step 2: the lesson's example, 4500 0054 c000, gives 0xfaaa"""
        self.assertEqual(hex(checksum(bytes.fromhex("45000054c000"))), "0xfaaa")

    def test_real_header(self):
        """Step 2: a real header, with its checksum field set to 0, gives 0xb861"""
        zeroed = CLASSIC[:10] + b"\x00\x00" + CLASSIC[12:]
        self.assertEqual(hex(checksum(zeroed)), "0xb861")


class Step3HeaderOk(unittest.TestCase):
    def test_undamaged(self):
        """Step 3: header_ok is True for undamaged headers, whatever data follows"""
        self.assertIs(header_ok(CLASSIC), True)
        self.assertIs(header_ok(PING + b"some data"), True)

    def test_damaged(self):
        """Step 3: header_ok is False if any byte of the header was damaged"""
        for i in range(20):
            raw = bytearray(CLASSIC)
            raw[i] ^= 0x04
            self.assertIs(header_ok(bytes(raw)), False, msg=f"byte {i} was damaged")


class Step4Forward(unittest.TestCase):
    def test_lowers_ttl(self):
        """Step 4: forward lowers the TTL by 1, and the new header is still valid"""
        out = forward(PING + b"some data")
        self.assertEqual(out[8], 63)
        self.assertTrue(header_ok(out))
        self.assertEqual(out[12:], PING[12:] + b"some data")

    def test_drops_at_zero(self):
        """Step 4: a packet with TTL 64 survives 63 hops and is dropped at the next"""
        packet = CLASSIC
        for hop in range(1, 64):
            packet = forward(packet)
            self.assertIsNotNone(packet, msg=f"dropped too early, at hop {hop}")
        self.assertEqual(packet[8], 1)
        self.assertIsNone(forward(packet))


if __name__ == "__main__":
    unittest.main()
