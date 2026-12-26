# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Local proxy peers. No target supplied on the wire is ever dialed."""

import http.client
import socket
import socketserver
import ssl
import threading

from native import run


def response(data):
    return b"HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: %d\r\n\r\n%s" % (len(data), data)


def private_origin(wire, context):
    # A second TLS session over either a TCP or already-secured connection.
    incoming, outgoing = ssl.MemoryBIO(), ssl.MemoryBIO()
    tls = context.wrap_bio(incoming, outgoing, server_side=True)

    def exchange(action):
        while True:
            try:
                return action()
            except ssl.SSLWantReadError:
                pass
            finally:
                if outgoing.pending:
                    wire.sendall(outgoing.read())
            chunk = wire.recv(16384)
            if not chunk:
                raise EOFError("missing inner TLS data")
            incoming.write(chunk)

    exchange(tls.do_handshake)
    data = b""
    while b"\r\n\r\n" not in data:
        data += exchange(lambda: tls.read(16384))
    if not data.startswith(b"GET /identity HTTP/1.1\r\nHost: localhost:8443\r\n"):
        raise ValueError("inner HTTP target or authority changed")
    if b"proxy-authorization" in data.lower():
        raise ValueError("proxy credentials leaked to the origin")
    exchange(lambda: tls.write(response(b"private")))
    exchange(tls.unwrap)


class Peer(socketserver.StreamRequestHandler):
    # A buffered file must not consume a tunneled ClientHello.
    rbufsize = 0

    def handle(self):
        self.request.settimeout(5)
        try:
            self.exchange()
        except Exception as exc:
            self.errors.append(exc)
            raise

    def take(self, size):
        data = bytearray()
        while len(data) < size:
            chunk = self.request.recv(size - len(data))
            if not chunk:
                raise EOFError("truncated proxy handshake")
            data.extend(chunk)
        return bytes(data)

    def banner(self, prefix):
        self.request.sendall(prefix + b"hello")
        if self.take(2) != b"ok":
            raise ValueError("tunnel data was lost")


class Http(Peer):
    def exchange(self):
        head = self.rfile.readline(8192)
        fields = http.client.parse_headers(self.rfile)
        if fields.get_all("Proxy-Authorization") != ["Basic dXNlcjpwYXNz"]:
            raise ValueError("wrong HTTP proxy authentication")
        if head == b"GET http://origin.invalid:8050/start?x=1 HTTP/1.1\r\n":
            if fields["Host"] != "origin.invalid:8050":
                raise ValueError("lost origin authority")
            self.request.sendall(response(b"absolute"))
            return
        if not head.startswith(b"CONNECT ") or fields["Host"].encode() != head.split()[1]:
            raise ValueError("wrong CONNECT authority")
        if fields["Host"] == "denied.invalid:80":
            self.request.sendall(b"HTTP/1.1 407 Proxy Authentication Required\r\n\r\n")
        elif fields["Host"] == "[::1]:1234":
            self.banner(b"HTTP/1.1 103 Early Hints\r\n\r\nHTTP/1.1 204 Connected\r\n\r\n")
        elif fields["Host"] == "localhost:8443":
            self.request.sendall(b"HTTP/1.1 200 Connection Established\r\n\r\n")
            private_origin(self.request, self.context)
        else:
            raise ValueError("unknown tunnel")


class Socks(Peer):
    def exchange(self):
        greeting = self.take(3)
        if greeting == b"\x05\x01\x00":
            self.request.sendall(b"\x05\x00")
        elif greeting == b"\x05\x01\x02":
            self.request.sendall(b"\x05\x02")
            if self.take(11) != b"\x01\x04user\x04pass":
                raise ValueError("wrong SOCKS credentials")
            self.request.sendall(b"\x01\x00")
        else:
            raise ValueError("unexpected SOCKS negotiation")
        version, command, reserved, kind = self.take(4)
        if version != 5 or reserved != 0:
            raise ValueError("invalid SOCKS header")
        size = self.take(1)[0] if kind == 3 else {1: 4, 4: 16}[kind]
        target = self.take(size)
        port = int.from_bytes(self.take(2), "big")
        if command == 3 and kind == 1 and target == bytes(4) and port == 0:
            self.datagrams()
            return
        if command != 1:
            raise ValueError("expected SOCKS CONNECT")
        if port == 1234:
            expected = {1: "127.0.0.1", 4: "2001:db8::1"}
            if target != socket.inet_pton(socket.AF_INET if kind == 1 else socket.AF_INET6, expected[kind]):
                raise ValueError("wrong numeric address")
            self.banner(b"\x05\x00\x00\x03\x03abc\x1f\x40")
        elif kind == 3 and target == b"origin.invalid" and port == 8050:
            self.request.sendall(b"\x05\x00\x00\x04" + bytes(18))
            if self.rfile.readline(8192) != b"GET /start?x=1 HTTP/1.1\r\n":
                raise ValueError("SOCKS did not preserve origin form")
            if "Proxy-Authorization" in http.client.parse_headers(self.rfile):
                raise ValueError("unexpected HTTP proxy authorization")
            self.request.sendall(response(b"origin"))
        elif kind == 3 and target == b"localhost" and port == 8443:
            self.request.sendall(b"\x05\x00\x00\x01" + bytes(6))
            private_origin(self.request, self.context)
        else:
            raise ValueError("wrong SOCKS destination")

    def datagrams(self):
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
            udp.settimeout(5)
            udp.bind(("127.0.0.1", 0))
            port = udp.getsockname()[1].to_bytes(2, "big")
            self.request.sendall(b"\x05\x00\x00\x01\x7f\x00\x00\x01" + port)
            header = b"\0\0\0\x03\x0estream.invalid" + (9443).to_bytes(2, "big")
            for payload in (b"a\0b", b""):
                data, address = udp.recvfrom(4096)
                if data != header + payload:
                    raise ValueError("wrong SOCKS datagram")
                udp.sendto(b"\0\0\x81" + data[3:], address)
                udp.sendto(header + payload, address)


def verify(program, directory, serve):
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(directory / "leaf.chain", directory / "leaf.key")
    context.set_alpn_protocols(["http/1.1"])
    errors = []

    class WebPeer(Http):
        pass

    class SocksPeer(Socks):
        pass

    for peer in (WebPeer, SocksPeer):
        peer.context = context
        peer.errors = errors
    closed = threading.Event()
    with (serve("127.0.0.1", WebPeer) as clear, serve("127.0.0.1", WebPeer, context, closed) as secure,
          serve("127.0.0.1", SocksPeer) as socks):
        run([program, directory / "root.pem", clear, secure, socks], timeout=30)
    if errors:
        raise errors[0]
    if not closed.is_set():
        raise ValueError("missing proxy TLS shutdown")
    print("Verified HTTP forwarding, CONNECT, TLS inside TLS and SOCKS5 streams and datagrams")
