import unittest

from solution import allocate_in_order, parse_cidr, split


class ParseCidr(unittest.TestCase):
    def test_parse_cidr(self):
        """A network in CIDR notation becomes (integer, prefix)"""
        self.assertEqual(parse_cidr("10.1.1.64/26"), (167837952 + 64, 26))
        self.assertEqual(parse_cidr("23.0.0.0/8"), (23 << 24, 8))
        self.assertEqual(parse_cidr("166.21.16.0/20"), ((166 << 24) | (21 << 16) | (16 << 8), 20))

    def test_rejects_bad_prefix(self):
        """A missing or impossible prefix raises ValueError"""
        for bad in ["10.1.1.0/33", "10.1.1.0/x", "10.1.1.0", "10.1.1.0/-1"]:
            with self.assertRaises(ValueError, msg=bad):
                parse_cidr(bad)

    def test_rejects_host_bits(self):
        """An address that isn't the start of a block raises ValueError"""
        for bad in ["10.1.1.8/28", "166.23.9.18/28"]:
            with self.assertRaises(ValueError, msg=bad):
                parse_cidr(bad)


class Split(unittest.TestCase):
    def test_into_slash_26(self):
        """Four equal /26s, subnet zero included"""
        self.assertEqual(split("10.1.1.0/24", 26),
                         ["10.1.1.0/26", "10.1.1.64/26", "10.1.1.128/26", "10.1.1.192/26"])

    def test_class_a_into_class_bs(self):
        """23.0.0.0/8 into 256 /16s"""
        nets = split("23.0.0.0/8", 16)
        self.assertEqual(len(nets), 256)
        self.assertEqual((nets[0], nets[40], nets[-1]), ("23.0.0.0/16", "23.40.0.0/16", "23.255.0.0/16"))

    def test_same_size(self):
        """Splitting into the same prefix gives the network back"""
        self.assertEqual(split("192.168.5.0/24", 24), ["192.168.5.0/24"])

    def test_rejects_bad_prefix(self):
        """Can't split into something bigger, or smaller than a /30"""
        for p in [23, 31, 32]:
            with self.assertRaises(ValueError, msg=f"/{p}"):
                split("10.1.1.0/24", p)


class AllocateInOrder(unittest.TestCase):
    def test_rounds_up(self):
        """Each block starts on a multiple of its own size, leaving gaps"""
        self.assertEqual(allocate_in_order("10.1.1.0/24", [("Link", 2), ("Lab", 50), ("Printers", 12)]),
                         [("Link", "10.1.1.0/30"), ("Lab", "10.1.1.64/26"), ("Printers", "10.1.1.128/28")])

    def test_already_aligned(self):
        """No gap when the next free address is already a multiple"""
        self.assertEqual(allocate_in_order("10.8.4.0/22", [("A", 300), ("B", 300)]),
                         [("A", "10.8.4.0/23"), ("B", "10.8.6.0/23")])

    def test_largest_first_fits(self):
        """Staff, Lab, Link fits in a /24"""
        self.assertEqual(allocate_in_order("10.1.1.0/24", [("Staff", 100), ("Lab", 50), ("Link", 2)]),
                         [("Staff", "10.1.1.0/25"), ("Lab", "10.1.1.128/26"), ("Link", "10.1.1.192/30")])

    def test_same_groups_smallest_first_fail(self):
        """The same groups with Link first don't fit: the gap wastes too much"""
        with self.assertRaises(ValueError):
            allocate_in_order("10.1.1.0/24", [("Link", 2), ("Staff", 100), ("Lab", 50)])

    def test_bigger_than_the_network(self):
        """One group too big for the whole network raises ValueError"""
        with self.assertRaises(ValueError):
            allocate_in_order("10.1.1.0/24", [("Everyone", 300)])


if __name__ == "__main__":
    unittest.main()
