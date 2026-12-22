#!/usr/bin/env python3
"""Windows-side mDNS publisher for the wire-pod brain.

Why this exists
---------------
Docker Desktop runs Linux containers inside a NAT'd VM (NAT mode is REQUIRED -
see docs/DEPLOYMENT-WINDOWS.md section 2.5). chipper's zeroconf announcements
(escapepod._app-proto._tcp / escapepod.local) never cross that boundary, so
Vector can never discover the pod. This script re-publishes the exact same
records from a native Windows socket, where multicast reaches the LAN. TCP to
the pod itself works through Docker Desktop's published-port proxy
(443/8084/8080/80 -> container), served by com.docker.backend.exe.

setup.bat installs this file to %USERPROFILE%\\wirepod-mdns\\publish.py and adds
a Startup-folder entry (docker/mdns-startup.vbs) so it runs hidden at logon.

Records mirror a working chipper instance (verified by packet capture):
  PTR  escapepod._app-proto._tcp.local.
  SRV  escapepod._app-proto._tcp.local. -> escapepod.local.:8084
  TXT  "txtv=0" "lo=1" "la=2"
  A    escapepod.local. -> <this host's LAN IP>

Usage
-----
  pythonw publish.py                       # run hidden (Startup folder entry)
  set POD_IP=10.0.0.234 && pythonw publish.py   # force a specific address

Logs next to this script: publish.log
"""
import logging
import os
import socket
import time

from zeroconf import ServiceInfo, Zeroconf

SERVICE_TYPE = "_app-proto._tcp.local."
INSTANCE_NAME = "escapepod._app-proto._tcp.local."
SERVER_KEY = "escapepod.local."
PORT = 8084
TXT = {b"txtv": b"0", b"lo": b"1", b"la": b"2"}

HERE = os.path.dirname(os.path.abspath(__file__))
logging.basicConfig(
    filename=os.path.join(HERE, "publish.log"),
    filemode="a",
    level=logging.INFO,
    format="%(asctime)s %(levelname)s %(message)s",
)


def lan_ip() -> str:
    """IPv4 of the default-route interface (no packets are sent)."""
    forced = os.environ.get("POD_IP")
    if forced:
        return forced
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    try:
        s.connect(("8.8.8.8", 80))
        return s.getsockname()[0]
    except OSError:
        logging.exception("could not determine LAN IP")
        return "127.0.0.1"
    finally:
        s.close()


def main() -> None:
    ip = lan_ip()
    info = ServiceInfo(
        SERVICE_TYPE,
        INSTANCE_NAME,
        port=PORT,
        properties=TXT,
        server=SERVER_KEY,
        addresses=[socket.inet_aton(ip)],
    )
    zc = Zeroconf()
    zc.register_service(info)
    logging.info("published %s -> %s %s:%d", INSTANCE_NAME, SERVER_KEY, ip, PORT)
    print(f"published {INSTANCE_NAME} -> {SERVER_KEY} {ip}:{PORT}")
    try:
        while True:
            time.sleep(3600)
    except KeyboardInterrupt:
        pass
    finally:
        zc.unregister_service(info)
        zc.close()


if __name__ == "__main__":
    main()