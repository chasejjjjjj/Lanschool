#!/usr/bin/env python3
"""Teacher console.

Discovers agents on the LAN via UDP broadcast, lists them, and streams
their screens (JPEG frames over TCP) after presenting the pairing PIN.
"""

import argparse
import json
import queue
import socket
import threading
import tkinter as tk
from io import BytesIO
from pathlib import Path

from PIL import Image, ImageTk

from protocol import (
    DEFAULT_DISCOVERY_PORT,
    decode_packet,
    discover_agents as discover,
    encode_packet,
    recv_frame,
    recv_line,
)

CONFIG_PATH = Path(__file__).with_name("console_config.json")

DEFAULT_CONFIG = {
    "discovery_port": DEFAULT_DISCOVERY_PORT,
    "teacher_name": "Teacher",
    "default_pin": "",
}


def load_config(path: Path) -> dict:
    cfg = dict(DEFAULT_CONFIG)
    if path.exists():
        cfg.update(json.loads(path.read_text()))
    return cfg


class ScreenClient:
    """Streams frames from one agent into a queue, in a background thread."""

    def __init__(self, agent: dict, pin: str, teacher_name: str):
        self.agent = agent
        self.request = encode_packet(
            {
                "cmd": "view",
                "pin": pin,
                "name": teacher_name,
            }
        )
        self.frames = queue.Queue(maxsize=2)
        self.status = "connecting"
        self.error = None
        self._stop = threading.Event()
        self._thread = threading.Thread(target=self._run, daemon=True)
        self._thread.start()

    def _run(self):
        try:
            with socket.create_connection(
                (self.agent["host"], self.agent["port"]), timeout=5
            ) as sock:
                sock.sendall(self.request + b"\n")
                reply = decode_packet(recv_line(sock))
                if not reply.get("ok"):
                    self.status = "error"
                    self.error = reply.get("error", "refused")
                    return
                self.status = "streaming"
                sock.settimeout(10)
                while not self._stop.is_set():
                    jpeg = recv_frame(sock)
                    if not jpeg:
                        self.status = "closed"
                        return
                    img = Image.open(BytesIO(jpeg)).convert("RGB")
                    try:
                        self.frames.put_nowait(img)
                    except queue.Full:
                        try:
                            self.frames.get_nowait()
                            self.frames.put_nowait(img)
                        except (queue.Empty, queue.Full):
                            pass
        except (OSError, ValueError) as exc:
            self.status = "error"
            self.error = str(exc) or "connection failed"

    def stop(self):
        self._stop.set()


class ViewWindow(tk.Toplevel):
    """One live-view window for a single agent."""

    FPS_MS = 100

    def __init__(self, master, agent: dict, pin: str, teacher_name: str):
        super().__init__(master)
        self.agent = agent
        self.title("%s — %s (%s)" % (agent["name"], agent["host"], "live"))
        self.geometry("960x560")
        self.client = ScreenClient(agent, pin, teacher_name)
        self.label = tk.Label(
            self, text="Connecting to %s..." % agent["name"], bg="#111", fg="#eee"
        )
        self.label.pack(fill="both", expand=True)
        self.protocol("WM_DELETE_WINDOW", self.close)
        self._poll()

    def _poll(self):
        if self.client.status == "error":
            self.label.config(
                text="Error: %s" % self.client.error, bg="#111", fg="#f88"
            )
            return
        if self.client.status == "closed":
            self.label.config(
                text="Stream ended (agent stopped sharing).", bg="#111", fg="#eee"
            )
            return
        try:
            img = self.client.frames.get_nowait()
        except queue.Empty:
            pass
        else:
            win_w = max(self.winfo_width(), 400)
            win_h = max(self.winfo_height(), 300)
            img.thumbnail((win_w, win_h), Image.BILINEAR)
            self._photo = ImageTk.PhotoImage(img)
            self.label.config(image=self._photo, text="", width=win_w, height=win_h)
        self.after(self.FPS_MS, self._poll)

    def close(self):
        self.client.stop()
        self.destroy()


class ConsoleApp:
    def __init__(self, cfg: dict):
        self.cfg = cfg
        self.agents = []
        self.pins = {}

        self.root = tk.Tk()
        self.root.title("Screen Monitor — Teacher Console")
        self.root.geometry("560x420")

        top = tk.Frame(self.root)
        top.pack(fill="x", padx=8, pady=8)
        tk.Button(top, text="Refresh", command=self.refresh).pack(side="left")
        self.status_label = tk.Label(top, text="Click Refresh to scan the network")
        self.status_label.pack(side="left", padx=10)

        columns = ("name", "host", "state")
        self.tree = tk.Treeview(self.root, columns=columns, show="headings")
        self.tree.heading("name", text="Device")
        self.tree.heading("host", text="IP address")
        self.tree.heading("state", text="State")
        self.tree.column("name", width=200)
        self.tree.column("host", width=180)
        self.tree.column("state", width=100)
        self.tree.pack(fill="both", expand=True, padx=8)
        self.tree.bind("<Double-1>", lambda e: self.view())

        bottom = tk.Frame(self.root)
        bottom.pack(fill="x", padx=8, pady=8)
        tk.Label(bottom, text="PIN:").pack(side="left")
        self.pin_entry = tk.Entry(bottom, width=12, show="*")
        self.pin_entry.insert(0, self.cfg.get("default_pin", ""))
        self.pin_entry.pack(side="left", padx=4)
        tk.Button(bottom, text="View selected", command=self.view).pack(side="left", padx=8)
        tk.Label(
            bottom,
            text="Only devices running the agent appear here.",
            fg="#777",
        ).pack(side="right")

    def refresh(self):
        self.status_label.config(text="Scanning...")
        self.root.update_idletasks()
        self.agents = discover(int(self.cfg["discovery_port"]))
        self.tree.delete(*self.tree.get_children())
        for a in self.agents:
            self.tree.insert(
                "",
                "end",
                values=(a["name"], a["host"], "sharing" if a["sharing"] else "idle"),
            )
        self.status_label.config(text="Found %d device(s)" % len(self.agents))

    def view(self):
        sel = self.tree.selection()
        if not sel:
            return
        idx = self.tree.index(sel[0])
        agent = self.agents[idx]
        pin = self.pin_entry.get().strip()
        ViewWindow(self.root, agent, pin, self.cfg.get("teacher_name", "Teacher"))
        self.pins[agent["host"]] = pin

    def run(self):
        self.root.after(300, self.refresh)
        self.root.mainloop()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", default=str(CONFIG_PATH))
    args = parser.parse_args()
    cfg = load_config(Path(args.config))
    ConsoleApp(cfg).run()


if __name__ == "__main__":
    main()
