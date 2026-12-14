# Be the Device: DNS Resolver

*Chapter 7 · DNS.*

You're a recursive resolver. Devices ask you for names, and you find the addresses. Along the way you build up a cache, which makes the next question easier.

## Your job

For every question:

1. **Check your cache.** If the answer is there and still good, send it.
2. **Pick the best server to ask.** That's the one in charge of the **closest** part of the name you know about. If you know nothing at all, it's the root.
3. **Read the reply:**
   - **An answer**, or **no such name**: save it, and tell whoever asked.
   - **A referral** to another server: save it, and go back to step 2.
   - **A CNAME**: save it, and go back to step 1 with the new name.

## Your cache

The cache is under the map, and new rows are marked. Real records come with a TTL in seconds. Here it's been turned into a clock time, in the **Good until** column, so you can compare it with the **Time** of each question. Expired rows aren't removed for you.

An **NS** record says which server is in charge of a domain. There are several servers for each one in real life, but this map shows one of each.

When you get a step right, press **Next step**.
