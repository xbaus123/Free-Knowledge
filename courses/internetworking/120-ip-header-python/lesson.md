# IP Headers in Python

*Chapter 4 · The Network Layer.*

When a packet reaches a router, the router reads its header, checks that it wasn't damaged, lowers the TTL, and sends it on. In this exercise you'll write each of those, using a real ping packet.

There are four steps, and each one is only a few lines.

## Step 1: read the header

A packet arrives as raw bytes, `raw`. Every field is at a fixed position, so reading one is just slicing:

| Bytes | Field |
|---|---|
| 0 | version and header length, half a byte each |
| 2–3 | total length |
| 8 | TTL |
| 9 | protocol |
| 10–11 | header checksum |
| 12–15 | source address |
| 16–19 | destination address |

One byte, like `raw[8]`, is already a number from 0 to 255. A slice, like `raw[12:16]`, is 4 bytes.

In `parse_header(raw)`, the version and total length are done for you. Fill in the other four fields. `PROTOCOLS` turns a protocol number into its name, and `bytes_to_ip` turns 4 bytes into text like `"172.20.10.2"`.

## Step 2: the checksum

IP, ICMP, UDP, and TCP all use the same simple checksum. The recipe:

1. Take the data 2 bytes at a time. Each pair is one 16-bit number, called a **word**.
2. Add each word to a total. If the total gets bigger than `0xFFFF`, the largest 16-bit number, carry the extra around: subtract `0x10000` and add 1.
3. At the end, flip every bit.

Here it is for three words, `4500 0054 c000`. All the numbers are hexadecimal:

| word | total + word | Bigger than `ffff`? | total afterwards |
|---|---|---|---|
| `4500` | `4500` | no | `4500` |
| `0054` | `4554` | no | `4554` |
| `c000` | `10554` | yes: subtract `10000`, add 1 | `0555` |

Flip every bit of `0555` and you get `faaa`, the checksum.

In `checksum(data)`, parts 1 and 3 are done for you. You write part 2, the inside of the loop.

**Stuck?** Put `print(hex(word), hex(total))` at the end of your loop, click **Run**, and compare with the table. (Python leaves off leading zeros, so `0054` prints as `0x54`.)

## Step 3: check a header

The sender computes the checksum and stores it in bytes 10 and 11. Here's the neat part: run the same checksum over a header with its correct checksum **in place**, and you get exactly **0**. That's how a receiver checks for damage.

`header_ok(raw)` returns `True` if the checksum of the header comes out as 0. Our headers have no options, so the header is the first 20 bytes, `raw[:20]`. Anything after that is data, which the header checksum doesn't cover.

## Step 4: forward it

`forward(raw)` does a router's job:

- If the TTL is 1 or less, it would reach 0, so the packet is dropped: return `None`.
- Otherwise, lower the TTL by 1.

The lines that write the new checksum are already there. Changing the TTL changes the header, so every router on the path has to do this.

Once it works, uncomment the last lines of the file and click **Run**. They forward one ping over and over, and you'll watch its TTL count down until it's dropped. That's what stops a lost packet from circling the Internet forever.

Do one step at a time. **Run tests** runs tests for each step, so you can check step 1 before you start step 2.

Want more? An optional challenge at the end of this chapter has you read every field of the header and build the message that `ping` sends.
