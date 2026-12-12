import unittest

from solution import accept_path, dv_update, lookup

# The forwarding table from the longest prefix match reading.
READING_TABLE = [
    ("200.23.16.0/21", 0),
    ("200.23.24.0/24", 1),
    ("200.23.24.0/21", 2),
    ("0.0.0.0/0", 3),
]

# The table from the longest prefix match drill.
DRILL_TABLE = [
    ("0.0.0.0/0", "E"),
    ("10.0.0.0/8", "A"),
    ("10.1.0.0/16", "B"),
    ("10.1.2.0/24", "C"),
    ("10.1.2.128/25", "D"),
]


class Step1Lookup(unittest.TestCase):
    def test_reading_examples(self):
        """Step 1: the reading's table sends 200.23.22.161 to 0 and 200.23.24.170 to 1"""
        self.assertEqual(lookup(READING_TABLE, "200.23.22.161"), 0)
        self.assertEqual(lookup(READING_TABLE, "200.23.24.170"), 1)
        self.assertEqual(lookup(READING_TABLE, "10.0.0.1"), 3, msg="only the default route matches")

    def test_any_order(self):
        """Step 1: the longest match wins, whatever order the table is in"""
        cases = {"10.1.2.200": "D", "10.1.2.50": "C", "10.1.99.1": "B", "10.200.0.1": "A", "172.16.0.1": "E"}
        for table in (DRILL_TABLE, DRILL_TABLE[::-1]):
            for destination, hop in cases.items():
                self.assertEqual(lookup(table, destination), hop, msg=destination)

    def test_no_match(self):
        """Step 1: with no default route, an address nothing matches gives None"""
        self.assertIsNone(lookup([("10.0.0.0/8", "A")], "172.16.0.1"))


class Step2DistanceVector(unittest.TestCase):
    def test_reading_example(self):
        """Step 2: A hears from B and C, and reaches D at cost 4 through B"""
        links = {"B": 1, "C": 4}
        vectors = {
            "B": {"A": 1, "C": 2, "D": 3, "E": 6},
            "C": {"A": 3, "B": 2, "D": 1, "E": 4},
        }
        self.assertEqual(dv_update("A", links, vectors), {
            "B": (1, "B"), "C": (3, "B"), "D": (4, "B"), "E": (7, "B"),
        })

    def test_cheaper_route_replaces(self):
        """Step 2: a cheaper route from a later neighbor replaces the first one"""
        vectors = {"B": {"Z": 9}, "C": {"Z": 2}}
        self.assertEqual(dv_update("A", {"B": 1, "C": 1}, vectors)["Z"], (3, "C"))

    def test_count_to_infinity(self):
        """Step 2: B's link to C failed, but B believes A's old news and picks 3 via A"""
        self.assertEqual(dv_update("B", {"A": 1}, {"A": {"B": 1, "C": 2}}), {"A": (1, "A"), "C": (3, "A")})


class Step3AcceptPath(unittest.TestCase):
    def test_accept_path(self):
        """Step 3: accept_path rejects a path with your own AS in it"""
        self.assertIs(accept_path(64501, [64502, 64500]), True)
        self.assertIs(accept_path(64501, [64502, 64501, 64500]), False)


if __name__ == "__main__":
    unittest.main()
