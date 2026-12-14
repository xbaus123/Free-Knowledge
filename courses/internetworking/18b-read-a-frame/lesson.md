# Drill: Read a Raw Frame

*Chapter 1 · Intro to Networks.*

You've seen how a frame is put together. Now take one apart. These are the raw bytes of a single frame, in hex, with nothing to tell you which is which except the order they come in.

It uses the practice format from the encapsulation reading. The number in brackets is each field's size in bytes:

```
Frame:    | dst MAC (6) | src MAC (6) | payload length (2) | packet ... | FCS (4) |
Packet:   | src IP (4) | dst IP (4) | payload length (2) | segment ... |
Segment:  | src port (2) | dst port (2) | data length (2) | data ... |
```

Start at the first byte and count your way in. The packet sits inside the frame, and the segment sits inside the packet. The bytes are split over several rows just to fit on the screen; a row break doesn't mean a new header.

All 9 questions are answered by clicking. Each part you can click lights up when you point at it. Some questions have one right part, and some ask you to select several and then press **Check**. A wrong answer costs nothing, so try again.
