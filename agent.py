#!/usr/bin/env python3
"""Student/monitored-device agent.

Listens for discovery broadcasts and serves screen frames to a teacher
console that presents the correct pairing PIN. While sharing, a visible
indicator with a Stop button is shown. Consent can be required per view.
"""

import argparse
import json
import queue
import socket
import threading
import time
from pathlib import Path

from capture import ScreenGrabber
from protocol import (
    DEFAULT_DISCOVERY_PORT,
    DEFAULT_STREAM_PORT,
    decode_packet,
    encode_packet,
    recv_line,
    send_frame,
)

CONFIG_PATH = Path(__file__).with_name("agent_config.json")

DEFAULT_CONFIG = {
    "name": "Student-PC",
    "pin": "1234",
    "discovery_port": DEFAULT_DISCOVERY_PORT,
    "stream_port": DEFAULT_STREAM_PORT,
    "fps": 3,
    "jpeg_quality": 60,
    "scale": 0.6,
    "auto_accept": False,
}


def load_config(path: Path) -> dict:
    cfg = dict(DEFAULT_CONFIG)
    if path.exists():
        cfg.update(json.loads(path.read_text()))
    return cfg


class ConsentBroker:
    """Bridges consent/indicator requests from network threads into the Tk
    main thread. Falls back to config-based auto decisions without a GUI."""

    def __init__(self, auto_accept: bool, has_gui: bool):
        self.auto_accept = auto_accept
        self.has_gui = has_gui
        self._requests = queue.Queue()
        self._lock = threading.Lock()
        self._active_viewer = None

    def ask(self, viewer: str) -> bool:
        if not self.has_gui:
            return self.auto_accept
        with self._lock:
            if self._active_viewer is not None:
                return False
            self._active_viewer = viewer
        done = threading.Event()
        self._requests.put((viewer, done))
        done.wait(timeout=45)
        with self._lock:
            self._active_viewer = None
        return done.is_set()

    def poll(self, indicator, consent_dialog):
        try:
            while True:
                viewer, done = self._requests.get_nowait()
                consent_dialog.show(viewer, done, self.auto_accept)
                if done.is_set():
                    indicator.show(viewer)
        except queue.Empty:
            pass


class Agent:
    def __init__(self, cfg: dict, broker: ConsentBroker, grabber: ScreenGrabber):
        self.cfg = cfg
        self.broker = broker
        self.grabber = grabber
        self._stop = threading.Event()
        self._sharing = threading.Event()
        self._lock = threading.Lock()
        self._sockets = set()

    @property
    def name(self):
        return self.cfg["name"]

    def start(self):
        threading.Thread(target=self._discovery_loop, daemon=True).start()
        threading.Thread(target=self._stream_loop, daemon=True).start()

    def stop(self):
        self._stop.set()
        self._sharing.clear()
        with self._lock:
            for s in list(self._sockets):
                try:
                    s.close()
                except OSError:
                    pass
            self._sockets.clear()

    def _discovery_loop(self):
        port = int(self.cfg["discovery_port"])
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
            sock.bind(("", port))
            sock.settimeout(0.5)
            while not self._stop.is_set():
                try:
                    data, addr = sock.recvfrom(4096)
                    packet = decode_packet(data)
                except (socket.timeout, OSError, ValueError):
                    continue
                if packet.get("cmd") != "discover":
                    continue
                reply = encode_packet(
                    {
                        "cmd": "announce",
                        "name": self.name,
                        "host": addr[0],
                        "port": int(self.cfg["stream_port"]),
                        "sharing": self._sharing.is_set(),
                    }
                )
                sock.sendto(reply, addr)

    def _stream_loop(self):
        port = int(self.cfg["stream_port"])
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as srv:
            srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            srv.bind(("", port))
            srv.listen(4)
            srv.settimeout(0.5)
            while not self._stop.is_set():
                try:
                    conn, addr = srv.accept()
                except socket.timeout:
                    continue
                threading.Thread(
                    target=self._session, args=(conn, addr), daemon=True
                ).start()

    def _session(self, conn: socket.socket, addr):
        viewer = "%s:%d" % addr
        with self._lock:
            self._sockets.add(conn)
        try:
            conn.settimeout(10)
            req = decode_packet(recv_line(conn))
            if req.get("cmd") != "view":
                conn.sendall(encode_packet({"ok": False, "error": "bad command"}))
                return
            if str(req.get("pin", "")) != str(self.cfg["pin"]):
                conn.sendall(encode_packet({"ok": False, "error": "bad pin"}))
                return
            viewer = str(req.get("name", viewer))
            if not self.broker.ask(viewer):
                conn.sendall(encode_packet({"ok": False, "error": "denied"}))
                return
            self._sharing.set()
            conn.settimeout(None)
            conn.sendall(
                encode_packet({"ok": True, "fps": float(self.cfg["fps"])})
            )
            interval = 1.0 / max(0.5, float(self.cfg["fps"]))
            stop_requested = threading.Event()

            def watchdog():
                try:
                    conn.settimeout(0.5)
                    while not stop_requested.is_set():
                        try:
                            data = conn.recv(4096)
                        except socket.timeout:
                            continue
                        if not data:
                            break
                        if b'"cmd": "stop"' in data or b'"cmd":"stop"' in data:
                            break
                except OSError:
                    pass
                finally:
                    stop_requested.set()

            threading.Thread(target=watchdog, daemon=True).start()
            while not stop_requested.is_set() and self._sharing.is_set():
                start = time.monotonic()
                jpeg = self.grabber.grab_jpeg()
                send_frame(conn, jpeg)
                elapsed = time.monotonic() - start
                if elapsed < interval:
                    time.sleep(interval - elapsed)
        except (OSError, ValueError, ConnectionError):
            pass
        finally:
            self._sharing.clear()
            with self._lock:
                self._sockets.discard(conn)


def run_gui(agent: Agent, broker: ConsentBroker):
    import tkinter as tk

    root = tk.Tk()
    root.title("Screen Share Agent")
    root.geometry("300x90")
    tk.Label(
        root,
        text="Screen share agent is running",
        font=("Helvetica", 12, "bold"),
    ).pack(pady=(14, 2))
    status = tk.Label(root, text="Not sharing", fg="#555")
    status.pack()
    tk.Label(
        root,
        text="Your screen is only shared when a teacher with the PIN\n"
        "requests it and this indicator is red.",
        justify="center",
    ).pack(pady=6)

    class Indicator:
        def __init__(self):
            self.win = None

        def show(self, viewer):
            if self.win is not None:
                return
            self.win = tk.Toplevel(root)
            self.win.title("Sharing screen")
            self.win.attributes("-topmost", True)
            self.win.geometry("280x80")
            tk.Label(
                self.win,
                text="● SCREEN IS BEING SHARED",
                fg="white",
                bg="#c0392b",
                font=("Helvetica", 11, "bold"),
            ).pack(fill="both", expand=True)
            tk.Label(self.win, text="Viewed by: %s" % viewer).pack()
            tk.Button(
                self.win,
                text="Stop sharing",
                command=self.stop,
                bg="#c0392b",
                fg="white",
            ).pack(pady=4)

        def stop(self):
            agent._sharing.clear()
            if self.win is not None:
                self.win.destroy()
                self.win = None

    class ConsentDialog:
        def show(self, viewer, done, auto_accept):
            win = tk.Toplevel(root)
            win.title("Screen share request")
            win.attributes("-topmost", True)
            win.grab_set()

            def finish(result):
                if result:
                    done.set()
                win.destroy()

            tk.Label(win, text="%s wants to view your screen." % viewer).pack(
                padx=14, pady=(14, 6)
            )
            row = tk.Frame(win)
            row.pack(pady=(0, 12))
            tk.Button(row, text="Allow", command=lambda: finish(True), width=10).pack(
                side="left", padx=6
            )
            tk.Button(row, text="Deny", command=lambda: finish(False), width=10).pack(
                side="left", padx=6
            )
            win.after(30000, lambda: finish(False))

    indicator = Indicator()
    dialog = ConsentDialog()

    def poll():
        broker.poll(indicator, dialog)
        if agent._sharing.is_set():
            status.config(text="Sharing screen", fg="#c0392b")
        else:
            status.config(text="Not sharing", fg="#555")
        root.after(200, poll)

    poll()
    root.mainloop()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", default=str(CONFIG_PATH))
    parser.add_argument(
        "--headless",
        action="store_true",
        help="run without a GUI (auto_accept in config decides consent)",
    )
    parser.add_argument("--fake-screen", help=argparse.SUPPRESS)
    args = parser.parse_args()

    cfg = load_config(Path(args.config))
    fake_color = tuple(int(x) for x in args.fake_screen.split(",")) if args.fake_screen else None
    grabber = ScreenGrabber(
        scale=float(cfg["scale"]),
        quality=int(cfg["jpeg_quality"]),
        fake_color=fake_color,
    )
    broker = ConsentBroker(auto_accept=bool(cfg["auto_accept"]), has_gui=not args.headless)
    agent = Agent(cfg, broker, grabber)
    agent.start()

    if args.headless:
        try:
            while True:
                time.sleep(3600)
        except KeyboardInterrupt:
            agent.stop()
    else:
        try:
            run_gui(agent, broker)
        finally:
            agent.stop()


if __name__ == "__main__":
    main()
