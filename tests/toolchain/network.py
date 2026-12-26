# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Exercise the compiled client against independent loopback servers."""

import contextlib
import http.server
import json
import os
import re
import shutil
import socket
import socketserver
import ssl
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path

from certificates import Certificates
from native import run
import proxy_loopback
import websocket_loopback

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
        if self.path.startswith("/batch/"):
            # Three independent requests must reach the server together.
            # A serial client cannot satisfy this barrier.
            self.server.batch.wait(timeout=8)
            body = self.path.removeprefix("/batch/").encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        elif self.path in ("/identity", "/retire"):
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
        elif self.path in ("/missing", "/truncated"):
            self.close_connection = True
            if self.path == "/truncated":
                self.request.truncated = True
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
def serve(address, handler, tls=None, clean_shutdown=None):
    base = socketserver.UDPServer if handler is Datagram else socketserver.ThreadingTCPServer

    class Server(base):
        address_family = socket.AF_INET6 if ":" in address else socket.AF_INET

        def finish_request(self, request, client_address):
            if tls is None:
                return super().finish_request(request, client_address)
            request.settimeout(5)
            # Handshakes run on the request thread, so rejected chains
            # and slow peers never hold the listening socket.
            with contextlib.suppress(OSError):
                with tls.wrap_socket(request, server_side=True) as secured:
                    if secured.selected_alpn_protocol() != "http/1.1":
                        raise ValueError("HTTP/1.1 was not negotiated")
                    super().finish_request(secured, client_address)
                    if not getattr(secured, "truncated", False):
                        secured.unwrap().close()
                        clean_shutdown.set()

    with Server((address, 0), handler) as server:
        if tls is not None:
            server.batch = threading.Barrier(3)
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


def verify_tls(client, fixtures):
    directory = fixtures.directory
    # Force the protocol and group independently. The P-256 and P-384
    # TLS 1.3 cases need a second ClientHello from an X25519-first client.
    v12, v13 = ssl.TLSVersion.TLSv1_2, ssl.TLSVersion.TLSv1_3
    groups = {29: "X25519", 23: "prime256v1", 24: "secp384r1"}
    for version, leaf, group, code, suite in (
        (v12, "rsa", 29, 0xC02F, "ECDHE-RSA-AES128-GCM-SHA256"),
        (v12, "rsa", 24, 0xC030, "ECDHE-RSA-AES256-GCM-SHA384"),
        (v12, "rsa", 23, 0xCCA8, "ECDHE-RSA-CHACHA20-POLY1305"),
        (v12, "leaf", 23, 0xC02B, "ECDHE-ECDSA-AES128-GCM-SHA256"),
        (v12, "leaf", 29, 0xC02C, "ECDHE-ECDSA-AES256-GCM-SHA384"),
        (v12, "leaf", 23, 0xCCA9, "ECDHE-ECDSA-CHACHA20-POLY1305"),
        (v13, "leaf", 29, 0x1303, "TLS_CHACHA20_POLY1305_SHA256"),
        (v13, "rsa", 23, 0x1301, "TLS_AES_128_GCM_SHA256"),
        (v13, "leaf", 24, 0x1302, "TLS_AES_256_GCM_SHA384"),
    ):
        names = []
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.minimum_version = context.maximum_version = version
        if hasattr(context, "set_groups"):
            context.set_groups(groups[group])
        else:
            context.set_ecdh_curve(groups[group])
        if version == v12:
            context.set_ciphers(suite)
        elif hasattr(context, "set_ciphersuites"):
            context.set_ciphersuites(suite)
        else:
            # Older Python only exposes TLS 1.2 cipher selection.
            code = 0
        context.load_cert_chain(directory / f"{leaf}.chain", directory / f"{leaf}.key")
        context.set_alpn_protocols(["http/1.1"])
        context.sni_callback = lambda sock, name, ctx: names.append(name)
        if leaf == "rsa":
            context.verify_mode = ssl.CERT_OPTIONAL
            context.load_verify_locations(directory / "root.pem")
        closed = threading.Event()
        with serve("127.0.0.1", HTTP, context, closed) as port:
            run([
                client, directory / "root.pem", port, directory / "other.pem",
                str(version.value), str(code), str(group),
            ], timeout=35)
        if not closed.is_set():
            raise ValueError("no authenticated TLS shutdown")
        if not {"localhost", "other.localhost", None}.issubset(names):
            raise ValueError(f"wrong DNS/IP server names: {names}")
        print("Verified", version.name, leaf, groups[group], suite if code else "server preference")


def verify_http3(compiler, work, directory, go, env):
    # The HTTP/3 server is currently available to Go's net/http tests.
    # Compile our loopback peer using a read-only overlay on that package.
    root = subprocess.check_output([go, "env", "GOROOT"], env=env, timeout=10, text=True).strip()
    package = Path(root) / "src" / "net" / "http"
    if not all((package / name).is_file() and symbol in (package / name).read_text(encoding="utf-8")
               for name, symbol in (("clientserver_test.go", "func registerHTTP3Server("),
                                    ("export_test.go", "ProtocolSetHTTP3"))):
        print("Skipping HTTP/3 loopback peer (Go net/http test server unavailable)")
        return
    overlay = work / "http3-overlay.json"
    source = FIXTURES / "http3peer" / "main_test.go"
    overlay.write_text(json.dumps({"Replace": {str(package / "atl_http3_test.go"): str(source)}}),
                       encoding="utf-8")
    peer = work / ("http3peer.exe" if sys.platform == "win32" else "http3peer")
    subprocess.run([go, "test", "-c", "-overlay", overlay, "-o", peer, "net/http"],
                   env=env, timeout=180, check=True)
    client = build(compiler, work, "http3")
    subprocess.run([peer, "-test.run=^TestATLHTTP3$", "-test.timeout=70s"], timeout=80, check=True,
                   env={**env, "ATL_PEER_ROOT": str(directory), "ATL_PEER_CLIENT": str(client)})
    print("Verified HTTP/3 over QUIC, multiplexing, trailers and recovery from datagram loss")
    verify_websocket3(compiler, work, directory, go, env, Path(root))


def verify_websocket3(compiler, work, directory, go, env, root):
    # Go's high-level handler doesn't negotiate RFC 9220. Use the same
    # independent QUIC and QPACK implementations below the handler.
    name = "vendor/golang.org/x/net/internal/http3"
    package = root / "src" / name
    if not (package / "qpack_decode.go").is_file():
        print("Skipping extended CONNECT peer (Go's vendored HTTP/3 codec unavailable)")
        return
    overlay = work / "websocket-overlay.json"
    source = FIXTURES / "websocketpeer" / "main_test.go"
    overlay.write_text(json.dumps({"Replace": {str(package / "atl_websocket_test.go"): str(source)}}),
                       encoding="utf-8")
    peer = work / ("websocketpeer.exe" if sys.platform == "win32" else "websocketpeer")
    subprocess.run([go, "test", "-c", "-overlay", overlay, "-o", peer, name],
                   env=env, timeout=180, check=True)
    client = build(compiler, work, "websocket3")
    subprocess.run([peer, "-test.run=^TestATLWebSocket$", "-test.timeout=45s"], timeout=55, check=True,
                   env={**env, "ATL_PEER_ROOT": str(directory), "ATL_PEER_CLIENT": str(client)})
    print("Verified WebSocket over HTTP/3 and refusal without extended CONNECT")


def verify_protocols(compiler, work, directory):
    # Use the host's net/http as an independent peer when available.
    # The frame, HPACK and connection tests themselves need only ATL.
    go = shutil.which("go")
    if not go or os.environ.get("ATL_DARLING") == "1":
        print("Skipping HTTP/2 and HTTP/3 loopback peers (need native Go)")
        return
    env = {**os.environ, "GOTOOLCHAIN": "local"}
    version = subprocess.check_output([go, "env", "GOVERSION"], env=env, timeout=10, text=True)
    parsed = re.search(r"go(\d+)\.(\d+)", version)
    if not parsed or tuple(map(int, parsed.groups())) < (1, 24):
        print("Skipping HTTP/2 and HTTP/3 loopback peers (need Go 1.24+)")
        return
    peer = work / ("httppeer.exe" if sys.platform == "win32" else "httppeer")
    subprocess.run(
        [go, "build", "-o", peer, *sorted((FIXTURES / "httppeer").glob("*.go"))],
        env=env, timeout=180, check=True,
    )
    # Go's HTTP/2 peer advertises RFC 8441 only when explicitly enabled.
    env["GODEBUG"] = "http2xconnect=1"
    subprocess.run([peer, build(compiler, work, "http2"), build(compiler, work, "protocol"), directory],
                   env=env, check=True, timeout=60)
    print("Verified HTTP/2 multiplexing, flow control and an external protocol over TLS")
    verify_http3(compiler, work, directory, go, env)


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
        verify_tls(build(compiler, work, "https"), fixtures)
        proxy_loopback.verify(build(compiler, work, "proxy"), fixtures.directory, serve)
        websocket_loopback.verify(build(compiler, work, "websocket"), fixtures.directory, serve)
        verify_protocols(compiler, work, fixtures.directory)


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())
