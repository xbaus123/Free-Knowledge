# Capture Detective: DNS

*Chapter 7 · DNS.*

"It's always DNS" is an old joke among network engineers. It isn't always DNS, though, and a capture settles the argument quickly.

## How to read these

Each line is one packet, and **Time** is in seconds from the start of the capture. The **ID** ties a response to its query: a resolver copies it back, so the client knows which question is being answered. The client is `10.0.0.5`.

Case 3 shows TCP packets as well as DNS, and leaves out the IDs.

## Three ways a lookup can go wrong

- **An answer that says no.** The name doesn't exist (the error is called *NXDOMAIN*). DNS is working, and the question was wrong.
- **No answer.** The server is down or unreachable. The client waits, then tries its next server.
- **A wrong or outdated answer.** DNS looks healthy, and the trouble only shows up in what happens next.

## The cases

- **Case 1** (questions 1 to 3): *"The shop's site was down, then it came back by itself."*
- **Case 2** (questions 4 to 7): *"Every new site takes five seconds to load, and then it's fine."*
- **Case 3** (questions 8 to 10): *"The app stopped loading this morning. They moved it to a new server last night."*

There are 10 questions. Most are answered by clicking a packet. Where you're asked to select several, pick them all and then press **Check**. A wrong answer costs nothing, so try again.
