# Bytes and Hexadecimal

*Chapter 1 · Intro to Networks.*

A header isn't text. It's a row of **bytes**, and network tools show those bytes in **hexadecimal**. Once you can read both, you can look at raw network data and see the addresses in it.

## Bits and bytes

A **bit** is a 0 or a 1. A **byte** is 8 bits. Eight bits can be arranged in 256 ways, so one byte holds a number from **0 to 255**.

That's why each number in an IPv4 address stops at 255: each one is exactly one byte. Four numbers, four bytes, 32 bits.

```
  10   .   0   .   0   .   1
 byte     byte    byte    byte      = 4 bytes
```

## Hexadecimal: two characters per byte

We normally count with ten digits, 0 to 9. **Hexadecimal** (hex) uses sixteen: 0 to 9, then `a` to `f` for 10 to 15.

| Decimal | 0 … 9 | 10 | 11 | 12 | 13 | 14 | 15 |
|---|---|---|---|---|---|---|---|
| **Hex** | 0 … 9 | a | b | c | d | e | f |

The reason to use it: **two hex digits cover exactly one byte**, from `00` (0) to `ff` (255). So you can always see where one byte ends and the next begins.

To read a pair, multiply the first digit by 16 and add the second:

```
 0a  =  0 × 16 + 10  =  10
 50  =  5 × 16 +  0  =  80
 c0  = 12 × 16 +  0  = 192
 ff  = 15 × 16 + 15  = 255
```

To go the other way, divide by 16. The answer is the first digit and the remainder is the second: 168 ÷ 16 = 10 remainder 8, which is `a8`.

In code, hex numbers often start with `0x`, so `0x50` means 80, not 50.

## Addresses as bytes

Here's an IP address the way it looks in a packet:

```
 192 . 168 .  1  . 20
  c0   a8    01    14
```

A MAC address is already written in hex. `3c:bd:c5:40:77:61` is six pairs, so it's **6 bytes**.

## Numbers bigger than 255

A port can be as high as 65535, which doesn't fit in one byte, so ports get **2 bytes**. The first byte counts how many 256s there are, and the second holds what's left over:

```
  80  =  0 × 256 +  80   →  00 50
 443  =  1 × 256 + 187   →  01 bb
```

Notice that 80 still takes 2 bytes. A header field is always the same size, however small the number in it, so the receiver knows where the next field starts.

Putting the bigger part first, as here, is called **big-endian**. Internet protocols all use it, so it's also known as **network byte order**. Some computers store numbers the other way around internally (**little-endian**), which is why both sides have to agree on an order for the wire.

You don't need to convert in your head all day. Computers do that. You just need to recognize that `00 50` and 80 are the same number.

Next, a check on bytes and hex. A calculator is fine.
