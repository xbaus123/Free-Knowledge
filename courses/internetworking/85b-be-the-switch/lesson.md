# Be the Device: Switch

*Chapter 3 · The Data Link Layer.*

You're a switch. Frames arrive, and you decide where they go. You start out knowing nothing, and everything you learn comes from the frames themselves.

## Your job

For every frame:

1. **Learn.** Write down the **source** MAC address and the port it came in on.
2. **Look up** the **destination** MAC address:
   - **In your table, on another port:** send it out of that port only.
   - **In your table, on the same port it came from:** drop it.
   - **Not in your table, or a broadcast:** flood it, out of every port except the one it came in on.

## Your ports

| Port | What's plugged in |
|---|---|
| 1 | Laptop |
| 2 | Printer |
| 3 | Server |
| 4 | A hub, with a camera and a phone on it |

The cables are on the map, but remember that a real switch can't see any of that. It only has its table.

## How it works

Your MAC address table is under the map, and new rows are marked. MAC addresses are shown as the name of the device they belong to, and `everyone` is the broadcast address, `ff:ff:ff:ff:ff:ff`.

When you're asked where to send a frame, click the device **plugged into each port** you'd use, and then press **Check**. For port 4, that's the hub. When you get a step right, press **Next step**.
