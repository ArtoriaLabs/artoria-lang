"""Exercise the compiled client against independent loopback servers."""

import contextlib
import socket
import socketserver
import subprocess
import sys
import threading
from pathlib import Path

FIXTURES = Path(__file__).resolve().parent / "fixtures" / "network"


class Stream(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(10)
        expected = b"a\0\xffb" * 524288
        if self.rfile.read(len(expected)) != expected:
            raise ValueError("bad TCP request")
        self.wfile.write(b"o")
        self.wfile.write(b"k\n")
        self.wfile.write(expected)


class Datagram(socketserver.BaseRequestHandler):
    def handle(self):
        message, channel = self.request
        channel.sendto(message, self.client_address)


@contextlib.contextmanager
def serve(address, handler):
    base = socketserver.UDPServer if handler is Datagram else socketserver.ThreadingTCPServer

    class Server(base):
        address_family = socket.AF_INET6 if ":" in address else socket.AF_INET

    with Server((address, 0), handler) as server:
        thread = threading.Thread(target=server.serve_forever, args=(0.03,))
        thread.start()
        try:
            yield str(server.server_address[1])
        finally:
            server.shutdown()
            thread.join()


def ipv6_available():
    if not socket.has_ipv6:
        return False
    try:
        with socket.socket(socket.AF_INET6) as test:
            test.bind(("::1", 0))
        return True
    except OSError:
        return False


def build(compiler, work, name):
    program = work / (name + (".exe" if sys.platform == "win32" else ""))
    subprocess.run([compiler, "build", "-o", program, FIXTURES / f"{name}.atl"], check=True)
    return program


def verify(compiler, work):
    client = build(compiler, work, "transport")
    addresses = ["127.0.0.1"]
    if ipv6_available():
        addresses.append("::1")
    for address in addresses:
        with serve(address, Stream) as tcp, serve(address, Datagram) as udp:
            subprocess.run([client, address, tcp, udp], check=True, timeout=25)
    print("Verified concurrent TCP and UDP on", ", ".join(addresses))


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())
