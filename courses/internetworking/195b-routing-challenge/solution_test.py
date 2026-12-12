import unittest

from solution import dijkstra, origin_validate

# The network from the distance vector and link state readings.
GRAPH = {
    "A": {"B": 1, "C": 4},
    "B": {"A": 1, "C": 2, "D": 5},
    "C": {"A": 4, "B": 2, "D": 1},
    "D": {"B": 5, "C": 1, "E": 3},
    "E": {"D": 3},
}


class Dijkstra(unittest.TestCase):
    def test_from_a(self):
        """The worked example: every first hop from A is B"""
        self.assertEqual(dijkstra(GRAPH, "A"), {
            "B": (1, "B"), "C": (3, "B"), "D": (4, "B"), "E": (7, "B"),
        })

    def test_from_c(self):
        """From C, E costs 4 through D"""
        result = dijkstra(GRAPH, "C")
        self.assertEqual(result["E"], (4, "D"))
        self.assertEqual(result["A"], (3, "B"))
        self.assertNotIn("C", result)

    def test_drill_network(self):
        """The drill's network: P to S costs 6, starting through Q"""
        graph = {
            "P": {"Q": 2, "R": 6},
            "Q": {"P": 2, "R": 3, "S": 7},
            "R": {"P": 6, "Q": 3, "S": 1},
            "S": {"Q": 7, "R": 1},
        }
        self.assertEqual(dijkstra(graph, "P"), {"Q": (2, "Q"), "R": (5, "Q"), "S": (6, "Q")})
        self.assertEqual(dijkstra(graph, "Q")["S"], (4, "R"))

    def test_unreachable(self):
        """Routers you can't reach are left out"""
        graph = {"A": {"B": 1}, "B": {"A": 1}, "C": {}}
        self.assertEqual(dijkstra(graph, "A"), {"B": (1, "B")})


class OriginValidation(unittest.TestCase):
    ROAS = [("203.0.113.0/24", 25, 64500)]

    def test_drill_cases(self):
        """The cases from the BGP security drill"""
        self.assertEqual(origin_validate(self.ROAS, "203.0.113.0/25", 64500), "valid")
        self.assertEqual(origin_validate(self.ROAS, "203.0.113.128/25", 64999), "invalid")
        self.assertEqual(origin_validate(self.ROAS, "198.51.100.0/24", 64999), "not found")

    def test_exact_prefix(self):
        """The ROA's own prefix from the right AS is valid"""
        self.assertEqual(origin_validate(self.ROAS, "203.0.113.0/24", 64500), "valid")

    def test_too_specific(self):
        """Right AS, but longer than the ROA's max length, is invalid"""
        self.assertEqual(origin_validate(self.ROAS, "203.0.113.0/26", 64500), "invalid")

    def test_less_specific_is_not_covered(self):
        """A /23 is bigger than the ROA's /24, so the ROA doesn't cover it"""
        self.assertEqual(origin_validate(self.ROAS, "203.0.112.0/23", 64500), "not found")

    def test_any_matching_roa_is_enough(self):
        """With two ROAs for the same space, matching either one is valid"""
        roas = [("203.0.113.0/24", 24, 64500), ("203.0.113.0/24", 24, 64510)]
        self.assertEqual(origin_validate(roas, "203.0.113.0/24", 64510), "valid")
        self.assertEqual(origin_validate(roas, "203.0.113.0/24", 64999), "invalid")


if __name__ == "__main__":
    unittest.main()
