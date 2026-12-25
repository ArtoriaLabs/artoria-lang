# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Exercise the compiled client against independent loopback servers."""

import contextlib
import http.server
import socket
import socketserver
import sys
import tempfile
import threading
import time
from pathlib import Path

from certificates import Certificates
from native import run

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


class HTTP(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    timeout = 10
    malformed = {
        "/short": b"Content-Length: 8\r\n\r\nshort",
        "/conflict": b"Content-Length: 0\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\n",
        "/length": b"Content-Length: 3\r\nContent-Length: 2\r\n\r\nabc",
        "/chunk": b"Transfer-Encoding: chunked\r\n\r\nxyz\r\n",
        "/terminator": b"Transfer-Encoding: chunked\r\n\r\n2\r\nhi!!0\r\n\r\n",
        "/trailer": b"Transfer-Encoding: chunked\r\n\r\n0\r\nContent-Length: 4\r\n\r\n",
        "/folding": b"X-A: hello\r\n world\r\n\r\n",
    }

    def log_message(self, *args):
        pass

    def do_POST(self):
        if self.path != "/echo?x=1" or self.headers.get("X-Request") != "ATL":
            self.send_error(400)
            return
        body = self.rfile.read(int(self.headers["Content-Length"]))
        self.send_response(201)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("X-Empty", "")
        self.end_headers()
        self.wfile.write(body)

    def do_HEAD(self):
        self.wfile.write(b"HTTP/1.1 200 OK\r\nContent-Length: 1000\r\n\r\n")

    def do_GET(self):
        if self.path in ("/identity", "/retire"):
            # The source port stays fixed for the lifetime of a TCP connection.
            body = str(self.client_address[1]).encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            if self.path == "/retire":
                self.send_header("Connection", "keep-alive, cLoSe")
                self.close_connection = True
            self.end_headers()
            self.wfile.write(body)
        elif self.path == "/chunks":
            self.wfile.write(
                b"HTTP/1.1 103 Early Hints\r\nX-Interim: true\r\n\r\n"
                b"HTTP/1.1 200 OK\r\nTransfer-Encoding: Chunked\r\nX-Long: "
                + b"A" * 15000
                + b'\r\n\r\n6;foo="ab;c"\r\nsample\r\n5\r\n\0data\r\n0\r\nX-End: yes\r\n\r\n'
            )
        elif self.path == "/empty":
            self.wfile.write(b"HTTP/1.1 204 No Content\r\n\r\n")
        elif self.path == "/forbidden":
            self.wfile.write(b"HTTP/1.1 204 No Content\r\nContent-Length: 3\r\n\r\nabc")
        elif self.path == "/missing":
            self.close_connection = True
            self.wfile.write(b"HTTP/1.0 404 Not Found\r\n\r\nabsent")
        elif self.path == "/delayed":
            self.wfile.write(b"HTTP/1.1 200 OK\r\nContent-Length: 1\r\n\r\n")
            time.sleep(0.4)
            try:
                self.wfile.write(b"x")
            except OSError:
                pass
        else:
            self.close_connection = True
            self.wfile.write(b"HTTP/1.1 200 OK\r\n" + self.malformed[self.path])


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
    run([compiler, "build", "-o", program, FIXTURES / f"{name}.atl"])
    return program


def verify(compiler, work):
    client = build(compiler, work, "transport")
    addresses = ["127.0.0.1"]
    if ipv6_available():
        addresses.append("::1")
    for address in addresses:
        with serve(address, Stream) as tcp, serve(address, Datagram) as udp:
            run([client, address, tcp, udp], timeout=25)
    print("Verified concurrent TCP and UDP on", ", ".join(addresses))
    client = build(compiler, work, "http")
    for address in addresses:
        host = address if address == "127.0.0.1" else "[::1]"
        with serve(address, HTTP) as port:
            run([client, f"http://{host}:{port}", port], timeout=20)
    print("Verified HTTP framing and persistent connections")
    with tempfile.TemporaryDirectory(dir=work) as directory:
        fixtures = Certificates(Path(directory))
        fixtures.prepare()
        run([build(compiler, work, "certificates"), fixtures.directory])
        print("Verified private certificate paths and service identities")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())
