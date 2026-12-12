# Encapsulation: Building a Frame by Hand

*Chapter 1 · Intro to Networks.*

When an application sends data, each layer on the way down wraps what it got from the layer above in its own **header**, and the data link layer adds a **trailer** too. That's **encapsulation**. On the receiving machine, each layer on the way up removes its own header (and trailer) and hands what's left to the layer above. That's **de-encapsulation**.

```
 Sending computer                                         Receiving computer
 ─────────────────                                        ──────────────────
 Application  ┐                                         ┌  Application
 Presentation ├─────────────────────── [Data]           ├  Presentation
 Session      ┘                                         └  Session
 Transport    ───────────────── [Segment hdr][Data] ───── Transport
 Network      ─────────── [Packet hdr][Segment hdr][Data] ─ Network
 Data Link    ─ [Frame hdr][Packet hdr][Segment hdr][Data][Frame trailer] ─ Data Link
 Physical     ─────────── 0101100110101010110001… ─────────── Physical
      │  encapsulation (down)                    de-encapsulation (up)  ▲
      ▼                                                                 │
```

Each layer only ever reads the header its partner layer wrote. The network layer on the receiver reads the packet header, and treats everything after it (segment header and data) as one opaque blob for the transport layer. That's what makes layers independent.

The data link layer is the only one that adds a trailer. It holds the **Frame Check Sequence (FCS)**: a checksum of the whole frame. If any bit was flipped on the wire, the receiver's checksum won't match, and the frame is thrown away.

## Bytes in Python, in two minutes

You need only basic Python here: functions, variables, and slicing. The one new idea is **bytes**, the raw data that travels over a network. `b"hello"` is 5 bytes. Join bytes with `+`, and slice them like a string.

To put a number in a header, use `struct.pack`. `H` means "a 2-byte number", and `!` means **big-endian** (most significant byte first), also called **network byte order**, which Internet protocols use:

```python
struct.pack("!H", 80)         # 2 bytes: 00 50
struct.pack("!HH", 80, 443)   # 4 bytes: 00 50 01 bb
```

## A worked example: the transport layer

We'll use made-up but realistic headers. The number in brackets is each field's size in bytes:

```
| src port (2) | dst port (2) | data length (2) | data ... |
```

Wrapping means building the header, then putting it in front of the data:

```python
def transport_wrap(data, src_port, dst_port):
    header = struct.pack("!HHH", src_port, dst_port, len(data))
    return header + data
```

Unwrapping slices it apart. The header is the first 6 bytes, and the data is everything after:

```python
def transport_unwrap(segment):
    src_port, dst_port, length = struct.unpack("!HHH", segment[:6])
    data = segment[6:]
    return src_port, dst_port, data
```

## Your task

Write three short functions. The transport and data link layers are done for you, so you only write the layer between them, then connect all three.

**Step 1: `network_wrap(segment, src_ip, dst_ip)`** returns a packet:

```
| src IP (4) | dst IP (4) | payload length (2) | segment ... |
```

IPs arrive as text, like `"10.0.0.1"`. The helper `ip_to_bytes` turns one into its 4 bytes. The payload length is the length of `segment`.

**Step 2: `network_unwrap(packet)`** does the reverse and returns `(src_ip, dst_ip, segment)`. The helper `bytes_to_ip` turns 4 bytes back into text.

**Step 3: `send(data, src, dst)`** takes the data all the way down: transport, then network, then link. It returns the finished frame. `src` and `dst` are dictionaries, so `src["port"]`, `src["ip"]`, and `src["mac"]` hold the addresses.

The data link layer then builds this frame for you:

```
| dst MAC (6) | src MAC (6) | payload length (2) | packet ... | FCS (4) |
```

Real Ethernet puts the *destination* first, so a switch can start deciding where to send a frame before the rest arrives.

Do one step at a time. **Run tests** runs a test for each step, so you can check step 1 before you start step 2. Use **Run** to print your results: uncomment the lines at the bottom of the file as you go.

Want more? An optional challenge at the end of this chapter has you build the data link layer and catch damaged frames.
