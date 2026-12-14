# Your Network: Wi-Fi Check

*Chapter 11 · Wireless and IoT. Optional.*

If you're on Wi-Fi now, you can see all the settings from this chapter on your own connection. Here you check them, and then take a walk.

**You don't need the internet for any of this.** If your device is plugged in with a cable, join your Wi-Fi first.

## 1. Read your connection

| System | How |
|---|---|
| macOS | `system_profiler SPAirPortDataType` (the part under **Current Network Information**) |
| Windows | `netsh wlan show interfaces` |
| Linux | `nmcli -f IN-USE,SSID,CHAN,FREQ,RATE,SIGNAL,SECURITY dev wifi` |

Find these:

| What | What it tells you |
|---|---|
| **Channel and band** | 2.4, 5 or 6 GHz |
| **Security** | WPA2, WPA3, or something older |
| **Signal** | On macOS it's in dBm. Windows and Linux usually show a percentage |
| **Rate** | The speed of the radio link at this moment |

**Predict:** which band are you on, and why would your device choose that one?

## 2. Take a walk

If you have a laptop, stand close to your access point and write down the signal and the rate. Then go as far away as you can, wait a few seconds, and check again.

**Predict:** will the signal, the rate, or both go down?

In dBm, the numbers are negative, and **closer to zero is stronger**:

| Signal | How good it is |
|---|---|
| −30 to −50 dBm | Excellent |
| −50 to −67 dBm | Good, even for video calls |
| −67 to −75 dBm | Weak, and slower |
| Below −75 dBm | Barely works |

Watch the band too. Some devices change to 2.4 GHz when you're far away.

## 3. Meet the neighbors

See which networks are around you, and which channels they use:

| System | How |
|---|---|
| macOS | `system_profiler SPAirPortDataType`, and scroll down to **Other Local Wi-Fi Networks** |
| Windows | `netsh wlan show networks mode=bssid` |
| Linux | The same `nmcli` command as before |

Your device hears all of these anyway, because access points announce themselves several times a second. Looking at the list is fine. Trying to join a network that isn't yours is not.

On 2.4 GHz, count how many are on channels 1, 6 and 11. Is your own network on the quietest one?

## 4. Security check

If this is your own network, look at three things:

- Is it using **WPA2 or WPA3**? If it says WEP, WPA or Open, change it in your router's settings.
- Have you changed the router's **admin password** from the one it came with?
- Are guests and smart devices on a **separate network**? Many home routers can make a guest network.

## Finish your map

Add your access point, with its band, channel and security. If you've done the other *Your Network* activities, you now have a real network diagram, from your radio signal to the far side of the internet. You drew it by looking, not from a book.

Your results are about your own network, so think twice before posting them publicly. Nothing you type in a terminal is sent to this app.

Now answer the questions.
