# Your Network: Address and Router

*Chapter 4 · The Network Layer. Optional.*

Every idea in this chapter is running on the device in front of you. Here you find your own address, your router, and then watch ARP happen.

Open a terminal: **Terminal** on macOS and Linux, or **PowerShell** on Windows. Keep some paper handy, because you'll draw a small map. Do this at home, or on a network you're allowed to explore.

## 1. Find yourself

**You don't need the internet for this step.**

| System | Your address and mask | Your router |
|---|---|---|
| macOS | `ifconfig en0` (the `inet` line) | `route -n get default` (the `gateway` line) |
| Windows | `ipconfig` | `ipconfig` (Default Gateway) |
| Linux | `ip addr` | `ip route` (the `default` line) |

If `en0` has no `inet` line on your Mac, try `en1`. macOS writes the mask in hex, so `0xffffff00` is 255.255.255.0, or /24.

**Write down** your IP address, the mask, and the router's address. Then work out your network and broadcast addresses, as you would in an exercise.

**Predict:** is your router's address inside your own network?

## 2. Find your public address

**This step needs the internet.**

Search the web for "what is my IP address". Compare the result with the one you wrote down. If you get a long address with colons in it, that's IPv6, so look for one labeled IPv4.

**Predict:** will they match?

## 3. Who does your computer really talk to?

**This step needs the internet.**

Ping a website, and then print your ARP table:

| System | Ping | ARP table |
|---|---|---|
| macOS | `ping -c 2 example.com` | `arp -an` |
| Windows | `ping -4 example.com` | `arp -a` |
| Linux | `ping -4 -c 2 example.com` | `ip neigh` |

The first line of the ping shows the website's IP address. **Predict:** will that address be in your ARP table? Look for it, and then look for your router's.

## 4. Ask for someone who isn't there

Pick an address on your own network that's probably not in use, such as one ending in .233. Ping it, and then print the ARP table again straight away.

On macOS and Linux, you'll probably see that address marked `incomplete`. On Windows, it may not be listed at all. If you got a reply, someone is using it, so try another.

## Draw your map

Draw your device, your router, and the internet beyond it. Write your private address, your router's address and your public address where they belong. You can add to this map in later activities.

Your results are about your own network, so think twice before posting them publicly. Nothing you type in a terminal is sent to this app.

Now answer the questions. They're about what your results mean, so they're the same for everyone.
