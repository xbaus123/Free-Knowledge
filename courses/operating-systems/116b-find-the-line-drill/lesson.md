# Drill: Find the Line

*Chapter 2 · Part 3: System Calls.*

Here's a real C program that uses system calls: it opens a file and copies it to the screen, 100 bytes at a time. You'll answer by clicking lines of the code.

You don't need to write C for this. These are the pieces to know:

| Code | What it does |
|---|---|
| `open(name, O_RDONLY)` | Opens a file for reading. Returns a file descriptor, or `-1` on an error |
| `read(fd, buf, count)` | Reads up to `count` bytes into `buf`. Returns how many it read, `0` at end of file, or `-1` on an error |
| `write(fd, buf, count)` | Writes `count` bytes from `buf`. File descriptor `1` is the screen |
| `close(fd)` | Tells the OS you're done with the file |
| `char buf[100];` | Sets aside 100 bytes of memory called `buf` |

The last three questions show versions of the loop with a bug in them.

All 8 questions are answered by clicking. Each part you can click lights up when you point at it. Some questions have one right part, and some ask you to select several and then press **Check**. A wrong answer costs nothing, so try again.
