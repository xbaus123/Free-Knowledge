# Drill: Read an Ethernet Frame

*Chapter 3 · The Data Link Layer.*

Time to read Ethernet frames the way a network tool shows them: as bytes in hex, 16 to a row. The first frame is a small ping on its way to a home router.

Here's the layout again, with the position of each field. Positions count from 0:

| Bytes | Field |
|---|---|
| 0–5 | Destination MAC |
| 6–11 | Source MAC |
| 12–13 | EtherType: `08 00` IPv4, `86 dd` IPv6, `08 06` ARP |
| 14 onward | Data, 46 to 1500 bytes, including any padding |
| Last 4 | FCS |

Unlike the practice frame you built in chapter 1, a real Ethernet II header has no length field: those two bytes are the EtherType. The preamble isn't shown, because it isn't part of the frame.

A field can start on one row and end on the next. It's still one part, and clicking either half selects all of it.

All 9 questions are answered by clicking. Some have one right part, and some ask you to select several and then press **Check**. A wrong answer costs nothing, so try again.
