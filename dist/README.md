# Ready-to-run binaries (no Python needed)

| File | Run on | Purpose |
| --- | --- | --- |
| `lanschool-agent.exe` | Windows — each device you want to view | Screen sharing agent |
| `lanschool.exe` | Windows — the teacher's machine | Teacher dashboard (opens your browser) |
| `lanschool-agent-linux` / `lanschool-linux` | Linux equivalents | Same, Linux builds |

## Quick start (Windows)

1. Copy `lanschool-agent.exe` + `agent_config.json` to each device you want
   to be able to view. Double-click the exe. A console window opens saying
   the agent is running — that's all students see until someone requests
   their screen.
2. On your machine, double-click `lanschool.exe`. Your browser opens at
   `http://127.0.0.1:8080` with the device dashboard.
3. Enter the PIN (default `4821`, set in `agent_config.json`), click a
   device, watch its screen live in the browser.

## Important

- Change the **PIN** in `agent_config.json` before real use (both sides
  read the same value; the console forwards whatever PIN you type in the
  dashboard).
- The agent always shows a consent dialog (Allow/Deny) and a red
  "SCREEN IS BEING SHARED" box with an **OK** button that stops sharing.
  Set `"auto_accept": true` in `agent_config.json` to skip the Allow/Deny
  prompt (the red box still appears).
- Config files are read from the same folder as the exe.
- First run on Windows may trigger a SmartScreen/firewall prompt — click
  "More info → Run anyway" and "Allow access" (it needs UDP 45454 and
  TCP 45455 on the local network).
- The dashboard listens only on `127.0.0.1:8080` (your machine only).

## Rebuilding from source

Source lives in `../app` (Go). Cross-compile from any machine with Go:

```bash
cd app
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../dist/lanschool-agent.exe ./cmd/lanschool-agent
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../dist/lanschool.exe ./cmd/lanschool
```
