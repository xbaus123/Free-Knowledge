# Python for Packets

*Chapter 1 · Intro to Networks.*

The Python exercises in this course are **optional**: you can finish the course without them. If you'd like to try them, this reading covers the Python that the first one uses. There's nothing to write yet, just examples to follow.

## What you should already know

This course doesn't teach Python from the beginning. For the exercises, you'll need:

- **Variables and functions**: `def`, parameters, and `return`.
- **Strings and slicing**: picking out part of a string, like `name[0:3]`.

If those are new to you, work through a beginner's Python tutorial first. The rest is explained here.

## Two things worth a reminder

**A dictionary** stores values under names. You get one back with square brackets:

```python
host = {"ip": "10.0.0.1", "port": 5000}
host["port"]    # 5000
```

**A function can return several values** at once, separated by commas. The caller can catch each one in its own variable, in the same order:

```python
def first_and_last(word):
    return word[0], word[-1]

first, last = first_and_last("router")    # first is "r", last is "r"
```

## Bytes

Python's `bytes` type holds raw data. Write it like a string with a `b` in front:

```python
data = b"hello"
len(data)            # 5
b"ab" + b"cd"        # b"abcd": + joins bytes together
data.hex(" ")        # "68 65 6c 6c 6f": the same bytes, shown in hex
```

You can only join bytes to bytes. `b"ab" + "cd"` and `b"ab" + 5` are both errors.

When you print bytes directly, Python shows a byte as a letter if it happens to match one, and as `\x` plus its hex if not. So the two bytes `00 50` print as `b'\x00P'`, because `50` is also the code for "P". It's the same data. `.hex(" ")` is easier to read.

## Numbers into bytes: `struct.pack`

A header field needs a number turned into a fixed number of bytes. `struct.pack` does that. Its first argument describes the layout:

```python
import struct

struct.pack("!H", 80)         # 2 bytes: 00 50
struct.pack("!HH", 80, 443)   # 4 bytes: 00 50 01 bb
```

- `!` means network byte order (big-endian).
- Each `H` means one 2-byte number. Two `H`s, two numbers.

## Bytes into numbers: `struct.unpack`

`struct.unpack` is the reverse: the same layout, with bytes going in and numbers coming out.

```python
raw = struct.pack("!HH", 80, 443)
a, b = struct.unpack("!HH", raw)    # a is 80, b is 443
```

The bytes have to match the layout exactly. `"!HH"` needs 4 bytes, no more and no fewer. `unpack` also always returns a group of values, even when there's only one, so a single number needs a comma after the variable:

```python
n, = struct.unpack("!H", b"\x00\x50")    # n is 80
```

## Slicing a header apart

Positions count from 0, and a slice `[start:end]` stops *just before* `end`. So `[2:6]` is the 4 bytes at positions 2, 3, 4, and 5.

| Slice | What you get |
|---|---|
| `raw[:2]` | The first 2 bytes |
| `raw[2:6]` | 4 bytes from the middle |
| `raw[6:]` | Everything from position 6 to the end |

## Putting it together

Here's a made-up label for a parcel, with each field's size in brackets:

```
| room (2) | code (4) | message ... |
  bytes 0-1  bytes 2-5  bytes 6 onward
```

Building it means joining the pieces in order:

```python
label = struct.pack("!H", 80) + b"ABCD" + b"fragile"
label.hex(" ")    # "00 50 41 42 43 44 66 72 61 67 69 6c 65"
```

Reading it means slicing at the same positions:

```python
room, = struct.unpack("!H", label[:2])    # 80
code = label[2:6]                         # b"ABCD"
message = label[6:]                       # b"fragile"
```

Each field starts where the one before it ended: 0, then 0 + 2 = 2, then 2 + 4 = 6. Every header in this course is built and read this way.

Next, a check where you predict what some code does. After that, you'll build a real stack of headers.
