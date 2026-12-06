# Screen Monitor (LanSchool-style classroom screen sharing)

A small, self-hosted classroom screen-monitoring tool: a **teacher console**
discovers **student agents** on the same Wi-Fi/LAN and can view their live
screens.

## Quick start — no Python needed (standalone executables)

Prebuilt, dependency-free binaries are in [`dist/`](dist/) (see
[dist/README.md](dist/README.md)). Two ways to see screens:

**Browser screens — no install, nothing to run on student devices.**
Students open the console's link (`https://<teacher-ip>:8443/join`) in
Chrome/Edge/Firefox and click **"Share my screen"** — the browser itself
captures and streams it. The visible click is the on-screen consent, which
pairs with a signed monitoring agreement; closing the tab stops sharing.
The teacher dashboard lists active sharers and shows their screens live.

**Agent devices —** copy `lanschool-agent.exe` + `agent_config.json` onto a
device and run it; it appears in the dashboard under Agent devices
(Allow/Deny dialog, PIN, red sharing indicator).

Both modes can be mixed. Console source is in [`app/`](app/) (Go).

The rest of this README describes the original Python implementation in
this repo, which does the same job with `agent.py` / `console.py`.

## How it works (and its limits, by design)

- Every monitored device must be running `agent.py`. There is no way to view
  a device that has not opted in by running the agent.
- The agent only shares its screen with a console that knows the **pairing
  PIN** set in `agent_config.json`.
- While a screen is being shared, the agent shows a red always-on-top
  **"SCREEN IS BEING SHARED"** indicator with a **Stop sharing** button.
- If `auto_accept` is `false` (default), the student also gets an
  **Allow / Deny** prompt for each viewing request (auto-denied after 30s).
- All traffic stays on the local network (UDP broadcast discovery + TCP
  JPEG stream). Nothing leaves the LAN, and no video is recorded.

Use this only on networks/devices you are responsible for (your classroom,
your family, your own machines), and make sure everyone being monitored
knows about it.

## Install

On **both** teacher and student machines (Python 3.9+):

```bash
pip install -r requirements.txt
```

`mss` is used for screen capture where available; on some systems Pillow's
`ImageGrab` is used as a fallback. Tkinter comes with most Python installs
(on Debian/Ubuntu: `sudo apt install python3-tk`).

## Student device

```bash
python3 agent.py
```

Edit `agent_config.json` to change the device name, PIN, ports, frame rate
(`fps`), JPEG quality, and downscale factor (`scale`, lower = less
bandwidth). Set `"auto_accept": true` to allow viewing without the per-view
Allow/Deny prompt (the red indicator is still always shown).

Headless / service mode (no GUI, e.g. a lab kiosk):

```bash
python3 agent.py --headless
```

## Teacher console

```bash
python3 console.py
```

1. Click **Refresh** — every device running the agent on the network appears.
2. Enter the PIN, select a device, click **View selected** (or double-click
   it). A live view window opens (~10 fps UI polling, agent sends at its
   configured `fps`).
3. The student sees the red sharing indicator and can stop sharing at any
   time; the view window then shows "Stream ended".

## Ports

- `45454/udp` — discovery broadcast/announcements
- `45455/tcp` — screen streaming (per-view: agent prompts, checks PIN,
  then streams length-prefixed JPEG frames)

Change both ports in `agent_config.json` and `console_config.json` if your
network blocks them.

## Files

| File | Purpose |
| --- | --- |
| `agent.py` | Runs on monitored devices; discovery, PIN check, consent prompt, sharing indicator |
| `console.py` | Teacher console; discovery list and live view windows |
| `protocol.py` | Packet encoding, control lines, framed JPEG helpers |
| `capture.py` | Screen capture (mss, Pillow fallback) and JPEG encoding |
| `agent_config.json` / `console_config.json` | Settings for each side |
| `test_smoke.py` | Headless test: discovery, PIN rejection, frame streaming |
