import unittest
import zlib

from solution import ETHERTYPE_ARP, ETHERTYPE_IPV4, build_frame, crc_check, crc_remainder, parity_bit

SRC = "3c:22:fb:45:a4:85"
GW = "3c:bd:c5:40:77:61"
BCAST = "ff:ff:ff:ff:ff:ff"


class Step1Parity(unittest.TestCase):
    def test_parity(self):
        """Step 1: parity_bit makes the number of 1s even"""
        self.assertEqual(parity_bit("1011001"), "0", msg="1011001 has four 1s")
        self.assertEqual(parity_bit("1110000"), "1", msg="1110000 has three 1s")


class Step2CrcRemainder(unittest.TestCase):
    def test_reading_example(self):
        """Step 2: the reading's example, 101110 divided by 1001, leaves 011"""
        self.assertEqual(crc_remainder("101110", "1001"), "011")

    def test_other_generators(self):
        """Step 2: it works for other data and generators too"""
        self.assertEqual(crc_remainder("1101", "1011"), "001")
        self.assertEqual(crc_remainder("110101", "101"), "11")
        self.assertEqual(crc_remainder("0000", "1001"), "000")


class Step3CrcCheck(unittest.TestCase):
    def test_undamaged(self):
        """Step 3: crc_check returns True for an undamaged codeword"""
        self.assertIs(crc_check("101110011", "1001"), True)

    def test_damaged(self):
        """Step 3: crc_check returns False when a bit was flipped"""
        self.assertIs(crc_check("101010011", "1001"), False)


class Step4BuildFrame(unittest.TestCase):
    def test_layout(self):
        """Step 4: the frame is destination, source, EtherType, payload, then FCS"""
        payload = bytes(range(50))
        body = bytes.fromhex("3cbdc5407761 3c22fb45a485 0800") + payload
        expected = body + zlib.crc32(body).to_bytes(4, "little")
        self.assertEqual(build_frame(GW, SRC, ETHERTYPE_IPV4, payload).hex(" "), expected.hex(" "))

    def test_padding(self):
        """Step 4: a short payload is padded, so the frame is 64 bytes"""
        self.assertEqual(len(build_frame(BCAST, SRC, ETHERTYPE_ARP, b"who has 192.168.1.1?")), 64)


if __name__ == "__main__":
    unittest.main()
