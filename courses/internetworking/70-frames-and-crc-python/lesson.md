# Frames and CRC in Python

*Chapter 3 · The Data Link Layer.*

Every frame your computer receives is checked for damage before anything else looks at it. In this exercise you'll write that check, first on short strings of bits like the ones you worked out by hand, then on a real Ethernet frame.

There are four steps, and each one is only a few lines. Helpers for the fiddly parts are at the top of the file.

## Step 1: a parity bit

`parity_bit(bits)` takes a string like `"1110000"` and returns the even parity bit: `"1"` if the number of 1s is odd, otherwise `"0"`.

## Step 2: the CRC remainder

This is the long division from the CRC reading, where every subtraction is an XOR. The recipe:

1. Append r zeros to the data, where r is one less than the length of the generator.
2. Go along the data bits from the left. Where the current bit is `1`, XOR the generator into the bits starting there. Where it's `0`, do nothing.
3. The last r bits are the remainder.

Here's the reading's example, data `101110` and generator `1001`, one position at a time:

| i | `bits[i]` | What you do | `bits` afterwards |
|---|---|---|---|
| | | start, with 3 zeros added | `101110000` |
| 0 | 1 | XOR `1001` in at position 0 | `001010000` |
| 1 | 0 | nothing | `001010000` |
| 2 | 1 | XOR `1001` in at position 2 | `000011000` |
| 3 | 0 | nothing | `000011000` |
| 4 | 1 | XOR `1001` in at position 4 | `000001010` |
| 5 | 1 | XOR `1001` in at position 5 | `000000011` |

The last 3 bits are `011`, the answer from the reading.

In `crc_remainder(data, generator)`, parts 1 and 3 are done for you. You write part 2, the inside of the loop. Use the helper `xor("1", "0")`, which returns `"1"`.

**Stuck?** Put `print(i, "".join(bits))` at the end of your loop, click **Run**, and compare with the table. The first line that differs is where to look.

## Step 3: check a codeword

The sender transmits the data followed by its CRC bits. The receiver divides the whole thing by the same generator, and if nothing was damaged, the remainder is all zeros.

`crc_check(codeword, generator)` returns `True` if the remainder is all zeros, and `False` if it isn't. You already have the function that does the hard part.

## Step 4: a real Ethernet frame

```
| dst MAC (6) | src MAC (6) | EtherType (2) | payload (46-1500) | FCS (4) |
```

`build_frame(dst, src, ethertype, payload)` joins these pieces in order, like the packet you built in chapter 1. The helpers do the conversions:

- `mac_to_bytes(mac)` turns a MAC address into 6 bytes.
- `ethertype.to_bytes(2, "big")` turns the EtherType number into 2 bytes.
- `pad(payload)` fills a short payload up to 46 bytes.
- `fcs(body)` computes the FCS of everything before it. It's the same idea as step 2, with a 33-bit generator, so it uses Python's fast built-in `zlib.crc32`.

Once it works, uncomment the last lines of the file and click **Run**. They damage one byte of your frame, and the check catches it.

Do one step at a time. **Run tests** runs tests for each step, so you can check step 1 before you start step 2.

Want more? An optional challenge at the end of this chapter has you take frames apart, handle bad input, and prove which errors a CRC always catches.
