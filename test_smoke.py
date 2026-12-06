#!/usr/bin/env python3
"""Headless smoke test: discovery, PIN rejection, PIN acceptance, streaming."""

import socket
import sys
import time

import agent as agent_mod
from protocol import decode_packet, discover_agents, encode_packet, recv_frame, recv_line

CFG = {
    "name": "Test-PC",
    "pin": "9999",
    "discovery_port": 46554,
    "stream_port": 46555,
    "fps": 10,
    "jpeg_quality": 50,
    "scale": 1.0,
    "auto_accept": True,
}


def main():
    grabber = agent_mod.ScreenGrabber(fake_color=(40, 120, 220))
    broker = agent_mod.ConsentBroker(auto_accept=True, has_gui=False)
    ag = agent_mod.Agent(CFG, broker, grabber)
    ag.start()
    time.sleep(0.3)

    found = discover_agents(CFG["discovery_port"], timeout=2.0)
    assert found, "discovery found no agents"
    assert found[0]["name"] == "Test-PC" and found[0]["port"] == CFG["stream_port"]
    print("PASS discovery:", found[0])

    def connect(pin):
        sock = socket.create_connection(("127.0.0.1", CFG["stream_port"]), timeout=5)
        sock.sendall(
            encode_packet({"cmd": "view", "pin": pin, "name": "Tester"}) + b"\n"
        )
        return sock, decode_packet(recv_line(sock))

    sock, reply = connect("0000")
    assert not reply.get("ok") and reply.get("error") == "bad pin", reply
    sock.close()
    print("PASS wrong pin rejected:", reply)

    sock, reply = connect("9999")
    assert reply.get("ok"), reply
    frame = recv_frame(sock)
    assert frame.startswith(b"\xff\xd8"), "frame is not JPEG"
    assert len(frame) > 500, "frame suspiciously small: %d" % len(frame)
    frame2 = recv_frame(sock)
    assert frame2.startswith(b"\xff\xd8")
    print("PASS streaming: two JPEG frames, %d and %d bytes" % (len(frame), len(frame2)))

    sock.close()
    time.sleep(0.5)
    assert not ag._sharing.is_set(), "agent still marked as sharing after close"
    print("PASS sharing flag cleared after disconnect")
    ag.stop()
    print("ALL TESTS PASSED")


if __name__ == "__main__":
    sys.exit(main())
