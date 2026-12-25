# Thunder Stream Deck

A racing-style stream deck. An Android tab controls a Windows laptop over Wi-Fi, or from anywhere with Tailscale.

- `android/`: the tab app. The screens are in `assets/index.html`; `src/` adds voice, tab lock and laptop finding.
- `laptop/`: the Windows program, written in Go. It opens apps, types, moves the mouse and reads music and stats.
- `demo/`: the design demo. Open `index.html` in a browser.
- `downloads/`: ready-made `Thunder.apk` and `Thunder-Laptop.zip`.

## Use it

1. Unzip `Thunder-Laptop.zip` on the laptop and open `Thunder.exe`. It shows a pairing code, then runs in the background with an icon near the clock.
2. Install `Thunder.apk` on the tab and type the code once. Both devices need the same Wi-Fi.
3. For other networks, install Tailscale on both devices with the same account, then connect once at home.

Keep the pairing code private: it lets someone control the laptop.

## Build it

Laptop: `cd laptop && go test . && GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" -o Thunder.exe .`

Tab: `KEYPASS=your-password bash android/build.sh` on Ubuntu with `aapt apksigner zipalign dalvik-exchange libandroid-23-java` and a JDK.

This is an early version. Testing on real devices has only just started.
