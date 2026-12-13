# Drill: Read an IP Header

*Chapter 4 · The Network Layer.*

Here's a real IPv4 header as raw bytes in hex. In the first questions it's split into rows of 4 bytes (32 bits), so it lines up with the diagram in the reading. Later ones show a whole 20-byte header on each line, the way a capture tool would.

Positions count from 0:

| Bytes | Field |
|---|---|
| 0 | Version, then IHL: one hex digit each |
| 1 | Type of service |
| 2–3 | Total length |
| 4–5 | Identification |
| 6–7 | Flags, then fragment offset |
| 8 | TTL |
| 9 | Protocol: 1 ICMP, 6 TCP, 17 UDP |
| 10–11 | Header checksum |
| 12–15 | Source address |
| 16–19 | Destination address |

**Reading the flags.** They're the top 3 bits of byte 6, so they show up in its first hex digit: `4` means Don't Fragment is set, and `2` means More Fragments is set. The other 13 bits are the fragment offset.

**Watch the hex.** The numbers in the table are decimal, but the bytes are hex. Protocol 17 doesn't look like `17`.

All 10 questions are answered by clicking. Some have one right part, and some ask you to select several and then press **Check**. A wrong answer costs nothing, so try again.
