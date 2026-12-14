# Be the Device: Router

*Chapter 6 · Routing.*

You're a router. In **Which Route?** you only picked the next hop. This time you do the whole job, including what to do when a packet can't be delivered.

## Your job

For every packet:

1. **Find the route.** Use the longest prefix that matches the destination.
2. **Take 1 off the TTL.** If that leaves 0, drop the packet.
3. **Find the next hop's MAC address** in your ARP table. If it isn't there, ask for it with ARP.
4. **Build a new frame** around the packet, and send it.

If you drop a packet because something went wrong, tell the sender with an **ICMP** message.

## Your tables

- **Routes** says where to send each packet. `connected` means the network is plugged straight into you, so you deliver the packet yourself.
- The **ARP table** matches IP addresses to MAC addresses. It fills in as you go, and new rows are marked. MAC addresses are shown as device names.

Your networks use private addresses. Before their packets go out to the Internet, something has to apply NAT. Leave that to the ISP router here, so you can concentrate on routing. When you get a step right, press **Next step**.
