# Optional Challenge: Ethernet Frames, Both Ways

*Chapter 3 · The Data Link Layer.*

**This one is optional.** It's harder than the regular exercises, and nothing later depends on it. If you'd rather keep going, click **Next** and come back any time.

In *Frames and CRC in Python* you computed a CRC and built a frame, with helpers for the fiddly parts and only good input. Here you write it all yourself, refuse bad input, and take frames apart again.

## Part 1: CRC

- `crc_remainder(data, generator)`: start from your own version in the earlier exercise. Now also raise `ValueError` if either argument isn't a bit string, or if the generator is shorter than 2 bits or doesn't start with `1`. The helper `check_bits` does the first check for you.
- `crc_encode(data, generator)`: the data followed by its CRC bits.
- `crc_check(codeword, generator)`: `True` if the remainder is all zeros.

Two of the tests back up claims from the CRC reading. They damage your codewords with **every** single-bit error, and with **every** burst of r or fewer bits flipped in a row, and expect `crc_check` to catch them all.

## Part 2: Ethernet II frames

```
| dst MAC (6) | src MAC (6) | EtherType (2) | payload (46-1500) | FCS (4) |
```

- `build_frame(dst, src, ethertype, payload)`: the frame as `bytes`. Pad the payload to 46 bytes with zero bytes, and raise `ValueError` if it's over 1500 bytes.
- `parse_frame(frame)`: a dictionary with `"dst"` and `"src"` (as lowercase colon text), `"ethertype"` (an int), `"payload"` (the bytes between the header and the FCS), and `"fcs_ok"` (whether the FCS matches). Raise `ValueError` for a runt under 64 bytes, or a frame over 1518.

Some Python that helps:

- `bytes.fromhex("3cbdc5407761")` makes 6 bytes, and `raw.hex(":")` turns bytes into text with colons.
- `bytes(n)` is n zero bytes.
- `ethertype.to_bytes(2, "big")` makes 2 bytes, and `int.from_bytes(two_bytes, "big")` turns them back into a number.
- The FCS is `zlib.crc32(body).to_bytes(4, "little")`, where `body` is everything before it.

Padding stays in the payload when you parse a frame, because the data link layer can't tell it from real data. That's one reason the IP header has its own length field.

Use **Run** to try things out, and **Run tests** to check your work.
