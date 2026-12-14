# Encapsulation: Headers Around Headers

*Chapter 1 · Intro to Networks.*

You know that each layer adds its own header, and what goes in those headers. This reading puts them together into one complete message.

## Going down: encapsulation

When an application sends data, each layer on the way down takes what the layer above gave it, and puts its own **header** in front. That's **encapsulation**. It's like putting a letter in an envelope, and that envelope in a bigger one.

```
Application    [Data]
Transport      [Segment hdr][Data]
Network        [Packet hdr][Segment hdr][Data]
Data link      [Frame hdr][Packet hdr][Segment hdr][Data][Trailer]
Physical       0101100110101010110001...
```

The result has a different name at each layer: a **segment**, then a **packet**, then a **frame**. The lowest layer's header ends up on the outside.

## Coming up: de-encapsulation

On the receiving side, each layer removes its own header and hands the rest up. That's **de-encapsulation**.

Each layer reads only the header its partner layer wrote. The network layer reads the packet header, and treats everything after it as a sealed package for the transport layer. That's what keeps the layers independent.

## The trailer

The data link layer is the only one that also adds something at the **end**: a trailer, holding the **Frame Check Sequence (FCS)**. It's a checksum, a number worked out from all the bytes in the frame.

The receiver works out the checksum again. If even one bit was flipped on the wire, the two won't match, and the frame is **thrown away**. The data link layer doesn't repair it or ask for another. If the data has to be sent again, a higher layer such as TCP takes care of that.

## A practice format

Real headers have many fields. To learn the idea, this chapter uses a simpler format with just the important ones. The number in brackets is each field's size in bytes:

```
Frame:    | dst MAC (6) | src MAC (6) | payload length (2) | packet ... | FCS (4) |
Packet:   | src IP (4) | dst IP (4) | payload length (2) | segment ... |
Segment:  | src port (2) | dst port (2) | data length (2) | data ... |
```

Say you send `hello`, which is 5 bytes:

| Layer | Adds | Total size |
|---|---|---|
| Transport | 2 + 2 + 2 = 6 bytes | 11 bytes |
| Network | 4 + 4 + 2 = 10 bytes | 21 bytes |
| Data link | 6 + 6 + 2 = 14 in front, and 4 at the end | 39 bytes |

Notice that the frame puts the **destination** first. A switch can start deciding where to send the frame before the rest of it has arrived.

## What's next

The next three lessons are **optional**. They explain some Python, and then you build this frame in code. If you don't want to write code, skip ahead to *Check: Encapsulation*.
