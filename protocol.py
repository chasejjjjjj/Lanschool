"""Shared constants and helpers for the LanSchool-like screen sharing app."""

import json
import struct

APP_NAME = "lanschool-like"
PROTOCOL_VERSION = 1

DEFAULT_DISCOVERY_PORT = 45454
DEFAULT_STREAM_PORT = 45455

MAGIC = APP_NAME

# JPEG frame header: 4-byte big-endian unsigned length prefix
FRAME_HEADER = struct.Struct("!I")


def encode_packet(payload: dict) -> bytes:
    payload = dict(payload)
    payload["app"] = APP_NAME
    payload["v"] = PROTOCOL_VERSION
    return (json.dumps(payload) + "\n").encode("utf-8")


def decode_packet(data: bytes) -> dict:
    obj = json.loads(data.decode("utf-8"))
    if not isinstance(obj, dict) or obj.get("app") != APP_NAME:
        raise ValueError("not an %s packet" % APP_NAME)
    return obj


def recv_line(sock, limit: int = 65536) -> bytes:
    """Read one newline-terminated line from a socket."""
    buf = bytearray()
    while len(buf) < limit:
        chunk = sock.recv(4096)
        if not chunk:
            if not buf:
                raise ConnectionError("connection closed")
            break
        buf.extend(chunk)
        if b"\n" in buf:
            line, _, rest = bytes(buf).partition(b"\n")
            buf.clear()
            buf.extend(rest)
            return line
    raise ValueError("control line too long")


def recv_frame(sock) -> bytes:
    """Read one length-prefixed JPEG frame; returns b'' on clean close."""
    header = b""
    while len(header) < FRAME_HEADER.size:
        chunk = sock.recv(FRAME_HEADER.size - len(header))
        if not chunk:
            return b""
        header += chunk
    (size,) = FRAME_HEADER.unpack(header)
    if size <= 0 or size > 20 * 1024 * 1024:
        raise ValueError("bad frame size %d" % size)
    data = bytearray()
    while len(data) < size:
        chunk = sock.recv(min(65536, size - len(data)))
        if not chunk:
            return b""
        data.extend(chunk)
    return bytes(data)


def send_frame(sock, jpeg: bytes) -> None:
    sock.sendall(FRAME_HEADER.pack(len(jpeg)) + jpeg)


def discover_agents(
    discovery_port: int = DEFAULT_DISCOVERY_PORT, timeout: float = 1.5
) -> list:
    """Broadcast a discovery request and collect agent announcements."""
    import socket
    import time

    results = {}
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
        sock.settimeout(0.2)
        for target in (
            ("255.255.255.255", discovery_port),
            ("<broadcast>", discovery_port),
        ):
            try:
                sock.sendto(encode_packet({"cmd": "discover"}), target)
            except OSError:
                pass
        end = time.monotonic() + timeout
        while time.monotonic() < end:
            try:
                data, addr = sock.recvfrom(4096)
                packet = decode_packet(data)
            except (socket.timeout, OSError, ValueError):
                continue
            if packet.get("cmd") != "announce":
                continue
            results[addr[0]] = {
                "name": packet.get("name", "?"),
                "host": packet.get("host", addr[0]),
                "port": int(packet.get("port", 0)),
                "sharing": bool(packet.get("sharing")),
            }
    return sorted(results.values(), key=lambda a: (a["name"], a["host"]))
