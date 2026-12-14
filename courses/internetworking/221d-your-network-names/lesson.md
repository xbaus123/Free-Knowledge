# Your Network: Names

*Chapter 7 · DNS. Optional.*

Your device asks for names all day. Here you find out who answers, catch a cache in the act, and check your own hosts file.

## 1. Who do you ask?

**You don't need the internet for this step.**

| System | Command |
|---|---|
| macOS | `scutil --dns` (the first `nameserver` line) |
| Windows | `ipconfig /all` (DNS Servers) |
| Linux | `resolvectl status`, or `cat /etc/resolv.conf` |

**Predict:** is it your router, or a server somewhere else? Well-known public ones include 1.1.1.1 and 8.8.8.8. On Linux you may see 127.0.0.53, which is a small resolver on your own computer that passes questions on.

You probably never chose it. DHCP gave it to you when you joined the network.

## 2. Watch a cache count down

**This step needs the internet.**

| System | Command |
|---|---|
| macOS, Linux | `dig example.com` (the number after the name) |
| Windows | `Resolve-DnsName example.com` (the TTL column) |

If your Linux system doesn't have `dig`, install it, or skip to the next step.

Write down the TTL. Wait 10 seconds, and run it again.

**Predict:** what should the second number be?

Often it's about 10 lower. But it may **jump** to something quite different, and that isn't a mistake. Big resolvers are really many servers, each with its own cache, so your second question may have gone to another one. Run it five or six times, and see if you can spot numbers that belong to the same countdown.

## 3. Ask someone else

**This step needs the internet.**

You can send a question to any resolver you like:

```
nslookup example.com 1.1.1.1
```

Try the same with a big site, such as `www.google.com`, using your own resolver and then 1.1.1.1. You may get different addresses. If it times out, your network may only allow its own resolver.

Then ask for a name that can't exist:

```
nslookup no-such-name.example.com
```

## 4. Read your hosts file

**You don't need the internet for this step.** You're only looking, so don't change anything.

| System | Command |
|---|---|
| macOS, Linux | `cat /etc/hosts` |
| Windows | `type C:\Windows\System32\drivers\etc\hosts` |

Lines that start with `#` are comments. You should see `localhost`, perhaps a few names that programs such as Docker have added, and not much else. On Windows, every line may be a comment.

If there's a line for a real website, find out why. Ad blockers add them on purpose, and so does some malware.

## Add to your map

Write in your DNS server. If it's your router, remember that it doesn't know the answers either: it passes your questions on.

Your results are about your own network, so think twice before posting them publicly. Nothing you type in a terminal is sent to this app.

Now answer the questions.
