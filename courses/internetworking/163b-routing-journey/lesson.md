# Packet Journey: Which Route?

*Chapter 6 · Routing.*

Send three packets into the same network, and choose their route at every router. Each router sees only its own table, and picks its own next hop.

## The packets

1. **To the server**, `10.2.8.40`. More than one route matches, at more than one router.
2. **To a website**, `198.51.100.7`, which none of these routers has heard of.
3. **To a mistyped address**, `10.2.200.9`. Nothing is there, and it shows you something about how routers think.

## The rule

Use the **longest prefix that matches** the destination. Check it in that order: first find the rows that match at all, and then take the longest of those.

A quick way to check for a match is to work out the range a prefix covers. A /24 fixes the first three numbers. For the others, count how many addresses there are: a /26 is a block of 64, and a /22 is four /24s in a row.

## How it works

The map shows where the packet is, and its headers are underneath. Any value that changed since the last stop is marked. Some steps ask you to click a row in a router's table, and some a device on the map. When you get a step right, press **Next step**.
