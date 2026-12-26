# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Local RFC 6455 peers with Python zlib as an independent RFC 7692 codec."""

import base64
import hashlib
import http.client
import socketserver
import ssl
import threading
import zlib

from native import run


GUID = b"258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
FLUSH = b"\x00\x00\xff\xff"


def check(actual, expected):
    if actual != expected:
        raise ValueError(f"WebSocket peer expected {str(expected)[:80]}, got {str(actual)[:80]}")


class Peer(socketserver.StreamRequestHandler):
    def handle(self):
        self.request.settimeout(8)
        try:
            self.exchange()
        except Exception as exc:
            self.errors.append(exc)
            raise

    def upgrade(self, path, extra=b"", initial=b""):
        check(self.rfile.readline(), b"GET " + path + b" HTTP/1.1\r\n")
        headers = http.client.parse_headers(self.rfile)
        check(headers["Upgrade"].lower(), "websocket")
        check(headers["Connection"].lower(), "upgrade")
        check(headers["Sec-WebSocket-Version"], "13")
        key = headers["Sec-WebSocket-Key"].encode("ascii")
        check(len(base64.b64decode(key, validate=True)), 16)
        expected = base64.b64encode(hashlib.sha1(key + GUID).digest())
        self.wfile.write(
            b"HTTP/1.1 101 Switching Protocols\r\nUpgrade: WebSocket\r\n"
            b"Connection: keep-alive, Upgrade\r\nSec-WebSocket-Accept: "
            + expected + b"\r\n" + extra + b"\r\n" + initial
        )
        return headers

    def read_frame(self):
        tag, size = self.rfile.read(2)
        check(size & 128, 128)
        size &= 127
        if size > 125:
            size = int.from_bytes(self.rfile.read(2 if size == 126 else 8), "big")
        if size > 1024 * 1024:
            raise ValueError("oversized fixture frame")
        key = self.rfile.read(4)
        payload = self.rfile.read(size)
        check(len(payload), size)
        return tag, bytes(c ^ key[i % 4] for i, c in enumerate(payload))


class Plain(Peer):
    def exchange(self):
        self.upgrade(b"/?q=hello", initial=b"\x01\x02a\xe2\x89\x01!\x80\x02\x82\xac")
        check(self.read_frame(), (0x8A, b"!"))
        check(self.read_frame(), (0x82, b"\x00\xff"))
        check(self.read_frame(), (0x89, b"alive"))
        self.wfile.write(b"\x8a\x05alive")
        check(self.read_frame(), (0x88, b"\x03\xe8done"))
        self.wfile.write(b"\x88\x02\x03\xe8")


class Compressed(Peer):
    def exchange(self):
        headers = self.upgrade(
            b"/compressed",
            b"Sec-WebSocket-Protocol: candles\r\n"
            b"Sec-WebSocket-Extensions: permessage-deflate; server_max_window_bits=12; "
            b"client_max_window_bits=11; client_no_context_takeover\r\n",
        )
        check(headers["Origin"], "https://example.org")
        check(headers["Sec-WebSocket-Protocol"], "prices, candles")
        check(headers["X-Custom"], "ok")
        check("client_max_window_bits" in headers["Sec-WebSocket-Extensions"], True)
        codec = zlib.compressobj(wbits=-12)
        for compress in (True, False, True):
            first, chunk = self.read_frame()
            check(first & 127, 0x41 if compress else 1)
            data = bytearray(chunk)
            while not first & 128:
                first, chunk = self.read_frame()
                check(first & 127, 0)
                data.extend(chunk)
            if compress:
                data = zlib.decompressobj(-11).decompress(data + FLUSH)
            check(data, "ohlcv - 价格".encode() * 6000)
            encoded = codec.compress(data) + codec.flush(zlib.Z_SYNC_FLUSH)
            check(encoded[-4:], FLUSH)
            for pos in range(0, len(encoded) - 4, 113):
                chunk = encoded[pos:min(pos + 113, len(encoded) - 4)]
                tag = 0x41 if not pos else 0
                if pos + len(chunk) == len(encoded) - 4:
                    tag |= 128
                self.wfile.write(bytes([tag, len(chunk)]) + chunk)
        self.wfile.write(b"\x88\x05\x03\xe8bye")
        check(self.read_frame(), (0x88, b"\x03\xe8bye"))


class Tunnel(Peer):
    def exchange(self):
        check(self.rfile.readline(), b"CONNECT market.invalid:80 HTTP/1.1\r\n")
        http.client.parse_headers(self.rfile)
        self.wfile.write(b"HTTP/1.1 200 Connected\r\n\r\n")
        headers = self.upgrade(b"/tick", initial=b"\x82\x02ok")
        check(headers["Host"], "market.invalid")
        check(self.read_frame(), (0x88, b"\x03\xe8"))
        self.wfile.write(b"\x88\x02\x03\xe8")


class Initiator(Peer):
    def exchange(self):
        self.wfile.write(
            b"GET /prices HTTP/1.1\r\nHost: web.example.org\r\nOrigin: https://example.org\r\n"
            b"Upgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n"
            b"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"
            b"Sec-WebSocket-Protocol: prices\r\nSec-WebSocket-Protocol: candles\r\n\r\n"
        )
        check(self.rfile.readline(), b"HTTP/1.1 101 Switching Protocols\r\n")
        response = http.client.parse_headers(self.rfile)
        check(response["Sec-WebSocket-Accept"], "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=")
        check(response["Sec-WebSocket-Protocol"], "candles")
        self.wfile.write(b"\x81\x85\x37\xfa\x21\x3d\x7f\x9f\x4d\x51\x58")
        check(self.rfile.read(7), b"\x81\x05world")
        check(self.rfile.read(4), b"\x88\x02\x03\xe8")
        self.wfile.write(b"\x88\x82\x01\x02\x03\x04\x02\xea")


def verify(program, directory, serve):
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(directory / "leaf.chain", directory / "leaf.key")
    context.set_alpn_protocols(["http/1.1"])
    closed = threading.Event()
    errors = []
    peers = [type(cls.__name__, (cls,), {"errors": errors}) for cls in (Plain, Compressed, Tunnel, Initiator)]
    with (serve("127.0.0.1", peers[0]) as plain, serve("127.0.0.1", peers[1], context, closed) as secure,
          serve("127.0.0.1", peers[2]) as tunnel, serve("127.0.0.1", peers[3]) as initiator):
        run([program, directory / "root.pem", plain, secure, tunnel, initiator], timeout=25)
    if errors:
        raise errors[0]
    if not closed.is_set():
        raise ValueError("missing WebSocket TLS shutdown")
    print("Verified WebSocket client, server, CONNECT, TLS, control frames and permessage-deflate")
