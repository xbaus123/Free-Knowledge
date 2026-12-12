# Optional Challenge: A Stack That Catches Errors

*Chapter 1 · Intro to Networks.*

**This one is optional.** It's harder than the other exercises so far, and nothing later depends on it. If you'd rather keep going, click **Next** and come back any time.

In *Encapsulation: Building a Frame by Hand*, the data link layer was done for you, and nobody checked the length fields. Real networks damage data, so a real stack checks everything it receives. Here you'll build the data link layer yourself, refuse bad input at every layer, and turn the frame into the bits that cross the wire.

`transport_wrap`, `network_wrap`, `send`, and `receive` are already written. You write the other six functions.

## Part 1: unwrap, and check

```
| src port (2) | dst port (2) | data length (2) | data ... |
| src IP (4) | dst IP (4) | payload length (2) | segment ... |
```

- `transport_unwrap(segment)` returns `(src_port, dst_port, data)`.
- `network_unwrap(packet)` returns `(src_ip, dst_ip, segment)`.

In `struct` formats, `H` is a 2-byte number, `I` is a 4-byte number, and `4s` or `6s` is 4 or 6 raw bytes. So `struct.unpack("!4s4sH", packet[:10])` splits a packet's header into its three fields.

Both must raise `ValueError` when the input is shorter than its header, or the length field doesn't match how many bytes actually follow. Check the size **before** you unpack: `struct.unpack` raises its own error, not `ValueError`, if it gets too few bytes.

## Part 2: the data link layer

```
| dst MAC (6) | src MAC (6) | payload length (2) | packet ... | FCS (4) |
```

The FCS is `zlib.crc32` of everything before it, packed as a 4-byte number with `struct.pack("!I", ...)`.

- `link_wrap(packet, src_mac, dst_mac)` returns the frame. MACs are strings like `"aa:bb:cc:00:11:22"`, and `mac_to_bytes` converts them.
- `link_unwrap(frame)` returns `(src_mac, dst_mac, packet)`. Raise `ValueError` if the frame is shorter than its header and trailer together, the length field is wrong, or the FCS doesn't match.

`frame[:-4]` is everything except the last 4 bytes, and `frame[-4:]` is just those 4.

## Part 3: the physical layer

- `to_bits(frame)` returns a string of `"0"` and `"1"`, 8 per byte, most significant bit first: `b"\x05"` becomes `"00000101"`. Looping over bytes gives you numbers, and `f"{5:08b}"` is `"00000101"`.
- `from_bits(bits)` reverses it. `int("00000101", 2)` is `5`. Raise `ValueError` if the length isn't a multiple of 8, or there's any character other than 0 and 1.

Once all three parts work, `receive(send(...))` carries your data down the stack, across the wire, and back up. Use **Run** to try things out, and **Run tests** to check your work.
