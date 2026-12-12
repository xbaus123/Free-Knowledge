import unittest

from solution import hosts_to_prefix, subnet_info, vlsm


class Step1HostsToPrefix(unittest.TestCase):
    def test_reading_example(self):
        """Step 1: 100, 50, 12, and 2 hosts need a /25, /26, /28, and /30"""
        for hosts, prefix in [(100, 25), (50, 26), (12, 28), (2, 30)]:
            self.assertEqual(hosts_to_prefix(hosts), prefix, msg=f"{hosts} hosts")

    def test_exact_fits(self):
        """Step 1: 62 hosts just fit a /26, but 63 need a /25"""
        for hosts, prefix in [(62, 26), (63, 25), (254, 24), (255, 23)]:
            self.assertEqual(hosts_to_prefix(hosts), prefix, msg=f"{hosts} hosts")


class Step2SubnetInfo(unittest.TestCase):
    def test_slash_28(self):
        """Step 2: 166.23.9.16/28, from the worked examples"""
        self.assertEqual(subnet_info("166.23.9.16/28"), {
            "network": "166.23.9.16", "broadcast": "166.23.9.31",
            "gateway": "166.23.9.17", "last_host": "166.23.9.30", "hosts": 14,
        })

    def test_slash_20(self):
        """Step 2: 166.21.16.0/20, which reaches into the 3rd octet"""
        self.assertEqual(subnet_info("166.21.16.0/20"), {
            "network": "166.21.16.0", "broadcast": "166.21.31.255",
            "gateway": "166.21.16.1", "last_host": "166.21.31.254", "hosts": 4094,
        })


class Step3Vlsm(unittest.TestCase):
    def test_reading_example(self):
        """Step 3: the five subnets from the VLSM reading"""
        needs = [("Link 1", 2), ("Staff", 100), ("Printers", 12), ("Lab", 50), ("Link 2", 2)]
        self.assertEqual(vlsm("10.1.1.0/24", needs), [
            ("Staff", "10.1.1.0/25"),
            ("Lab", "10.1.1.128/26"),
            ("Printers", "10.1.1.192/28"),
            ("Link 1", "10.1.1.208/30"),
            ("Link 2", "10.1.1.212/30"),
        ])

    def test_drill(self):
        """Step 3: the plan from the VLSM drill"""
        needs = [("Management", 10), ("Sales", 60), ("Link", 2), ("Engineering", 28)]
        self.assertEqual(vlsm("172.16.5.0/24", needs), [
            ("Sales", "172.16.5.0/26"),
            ("Engineering", "172.16.5.64/27"),
            ("Management", "172.16.5.96/28"),
            ("Link", "172.16.5.112/30"),
        ])

    def test_does_not_fit(self):
        """Step 3: groups that don't fit in the network raise ValueError"""
        with self.assertRaises(ValueError):
            vlsm("10.1.1.0/24", [("Staff", 200), ("Lab", 100)])


if __name__ == "__main__":
    unittest.main()
