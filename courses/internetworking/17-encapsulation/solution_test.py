import unittest

from solution import link_wrap, network_unwrap, network_wrap, receive, send, transport_wrap

ALICE = {"mac": "aa:aa:aa:00:00:01", "ip": "10.0.0.1", "port": 5000}
BOB = {"mac": "bb:bb:bb:00:00:02", "ip": "192.168.1.20", "port": 80}


class Step1NetworkWrap(unittest.TestCase):
    def test_header_layout(self):
        """Step 1: network_wrap puts source IP, destination IP, and length before the segment"""
        self.assertEqual(
            network_wrap(b"seg", "10.0.0.1", "192.168.1.20").hex(" "),
            "0a 00 00 01 c0 a8 01 14 00 03 73 65 67",
        )

    def test_length_is_measured(self):
        """Step 1: the length field matches the segment, whatever its size"""
        packet = network_wrap(b"x" * 300, "10.0.0.1", "10.0.0.2")
        self.assertEqual(packet[8:10].hex(" "), "01 2c")


class Step2NetworkUnwrap(unittest.TestCase):
    def test_unwrap(self):
        """Step 2: network_unwrap returns the source IP, destination IP, and segment"""
        packet = bytes.fromhex("0a000001 c0a80114 0003") + b"seg"
        self.assertEqual(network_unwrap(packet), ("10.0.0.1", "192.168.1.20", b"seg"))


class Step3Send(unittest.TestCase):
    def test_send_nests_every_layer(self):
        """Step 3: send wraps transport inside network inside link"""
        segment = transport_wrap(b"hi", 5000, 80)
        packet = bytes.fromhex("0a000001 c0a80114 0008") + segment
        self.assertEqual(send(b"hi", ALICE, BOB), link_wrap(packet, ALICE["mac"], BOB["mac"]))

    def test_round_trip(self):
        """The whole trip: receive(send(...)) gives back the data and both addresses"""
        self.assertEqual(
            receive(send(b"GET /index.html", ALICE, BOB)),
            {"data": b"GET /index.html", "src": ALICE, "dst": BOB},
        )


if __name__ == "__main__":
    unittest.main()
