# Optional Challenge: Build a Ping

*Chapter 4 · The Network Layer.*

**This one is optional.** It's harder than the regular exercises, and nothing later depends on it. If you'd rather keep going, click **Next** and come back any time.

In *IP Headers in Python* you read the easy fields of a header. Here you read all of them, including the ones packed into part of a byte, then build the message that `ping` sends.

## Part 1: a checksum for any length

`checksum(data)`: start from your own version in the earlier exercise. An IP header always has an even number of bytes, but a ping can carry any amount of data. If there's an odd byte at the end, pad it with one zero byte before you add it.

## Part 2: every field

`parse_header(raw)` returns a dictionary. The starter shows the exact keys.

| Bytes | Field |
|---|---|
| 0 | version (high 4 bits), IHL (low 4 bits) |
| 2–3 | total length |
| 4–5 | identification |
| 6–7 | flags (top 3 bits) and fragment offset (low 13 bits) |
| 8 | TTL |
| 9 | protocol |
| 10–11 | header checksum |
| 12–15 | source address |
| 16–19 | destination address |

Some fields share a byte, so you need to pick out certain bits:

- `raw[0] >> 4` drops the low 4 bits and leaves the version.
- `raw[0] & 0x0F` keeps only the low 4 bits, the IHL. It counts 4-byte words, so multiply by 4 to get the header length in bytes.
- `raw[6] & 0x40` is non-zero if DF (Don't Fragment) is set, and `raw[6] & 0x20` if MF (More Fragments) is. `bool(...)` turns that into `True` or `False`.
- For the fragment offset, read bytes 6 and 7 as one number and keep the low 13 bits with `& 0x1FFF`. It counts 8-byte units, so multiply by 8.

A protocol number that isn't in `PROTOCOLS` should give `"unknown"`.

## Part 3: the ping

`echo_request(identifier, sequence, payload)` returns the bytes of an ICMP Echo Request:

```
| type 8 (1) | code 0 (1) | checksum (2) | identifier (2) | sequence (2) | payload ... |
```

The checksum covers the whole message, so there's a chicken-and-egg problem: you need the message to compute the checksum, and the checksum to finish the message. The answer is to build it with a checksum of 0 first, compute the checksum of that, then put it in place.

`number.to_bytes(2, "big")` turns a number into 2 bytes.

Use **Run** to try things out, and **Run tests** to check your work.
