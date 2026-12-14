# Capture Detective: ARP

*Chapter 3 · The Data Link Layer.*

A **packet capture** is a recording of everything that crossed a network, one packet per line, in order. Tools such as Wireshark make them, and reading one is how network problems get solved: the capture shows what really happened, not what should have.

You'll get a complaint and a capture. Your job is to find the packets that explain it.

## How to read these

Each line is one frame carrying an ARP message. **Time** is in seconds from the start of the capture. **From** is the MAC address of the device that sent it. **To** is who it was sent to: `everyone` means a broadcast, to `ff:ff:ff:ff:ff:ff`, and `laptop` means the laptop's own MAC address.

## The cast

| Device | IP address | MAC address |
|---|---|---|
| Laptop | 10.0.0.5 | `3c:22:fb:45:a4:85` |
| Router | 10.0.0.1 | `3c:bd:c5:40:77:61` |
| Printer | 10.0.0.50 | unknown |

## Case 1: the silent printer

*"I can browse the web, but I can't print."* Captured at the laptop. Questions 1 to 4.

## Case 2: the slow afternoon

*"Everything still works, but it got slower, and my browser started showing certificate warnings."* Also captured at the laptop. Questions 5 to 8.

**A tip for any capture:** look for what's *missing*. A question with no answer tells you as much as an error does.

There are 8 questions. Most are answered by clicking a packet. Where you're asked to select several, pick them all and then press **Check**. A wrong answer costs nothing, so try again.
