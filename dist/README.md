# Ready-to-run binaries (no Python needed)

| File | Run on | Purpose |
| --- | --- | --- |
| `lanschool.exe` | Windows — the teacher's machine | Teacher dashboard (opens your browser) |
| `lanschool-agent.exe` | Windows — devices with the agent | Optional screen-share agent |
| `lanschool-linux` / `lanschool-agent-linux` | Linux equivalents | Same, Linux builds |

## Mode 1 — Browser screens: no install, nothing to run (recommended)

The student never downloads or runs anything. This fits schools where
students signed an agreement that their screen may be viewed: the one
"Share my screen" click is the on-screen consent.

1. On your machine, double-click `lanschool.exe` (keep `console_config.json`
   in the same folder). First run creates `cert.pem`/`key.pem` next to the
   exe — that's the console's HTTPS certificate.
2. Your dashboard opens at `http://127.0.0.1:8080`. At the top left it
   shows a **join link**, e.g. `https://192.168.1.20:8443/join`.
3. Students open that link in Chrome/Edge/Firefox, type their name, and
   click **"Share my screen"**. The browser asks them which screen/window
   to share; the page then shows **"Your screen is being shared"** with a
   Stop button. Closing the tab always stops sharing instantly.
4. Their name appears under **Browser screens** on your dashboard — click
   it and watch live (updates ~2x/second).

Notes:

- The browser shows a one-time certificate warning (self-signed LAN
  certificate): **Advanced → Proceed to site**. That is expected.
- The student page states that screens may be viewed per the signed
  agreement — nothing is installed, recorded, or stored server-side.
- Port **8443/TCP** must be reachable from student devices (Windows
  Firewall will prompt — click **Allow access**).
- Viewing is PIN-protected: the PIN comes from `console_config.json`
  (`"pin"`, default `4821`) — type it in the dashboard's top-right PIN box.

## Mode 2 — Agent devices (older style)

Copy `lanschool-agent.exe` + `agent_config.json` onto a device and run it.
It appears under **Agent devices** and shares its screen only after the
Allow/Deny dialog + PIN, with a red "SCREEN IS BEING SHARED" box (OK =
stop). Useful for lab machines where you want sharing without a browser
tab. Agents and browser sharers can be mixed freely.

## Important

- Change the **PIN** in `console_config.json` (and `agent_config.json` if
  you use agents) before real use.
- The dashboard listens only on `127.0.0.1:8080` (your machine only);
  students reach the console on HTTPS port 8443.
- First run on Windows may trigger a SmartScreen prompt — click
  "More info → Run anyway".

## Rebuilding from source

Source lives in `../app` (Go). Cross-compile from any machine with Go:

```bash
cd app
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../dist/lanschool.exe ./cmd/lanschool
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../dist/lanschool-agent.exe ./cmd/lanschool-agent
```
