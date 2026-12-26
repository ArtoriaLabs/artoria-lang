// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT
//
// An independent implementation of the fixture's private test protocol.
// https://github.com/golang/go/blob/8b66a5f5102d116d51deb9fcf0619e908ec192ac/src/net/http/server.go#L2100-L2125

package main

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func exchange(_ *http.Server, conn *tls.Conn, _ http.Handler) {
	if err := conn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return
	}

	for {
		var head [7]byte
		if _, err := io.ReadFull(conn, head[:]); err != nil {
			return
		}

		path := make([]byte, binary.BigEndian.Uint16(head[1:]))
		size := binary.BigEndian.Uint32(head[3:])
		if size > 1<<20 {
			return
		}

		if _, err := io.ReadFull(conn, path); err != nil {
			return
		}

		body := make([]byte, size)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}

		var code uint16
		switch {
		case head[0] == 1 && string(path) == "/hello" && len(body) == 0:
			code, body = 200, []byte("hello")
		case head[0] == 2 && string(path) == "/echo":
			code = 201
		default:
			code, body = 404, nil
		}
		var response [6]byte
		binary.BigEndian.PutUint16(response[:], code)
		binary.BigEndian.PutUint32(response[2:], uint32(len(body)))
		if _, err := conn.Write(response[:]); err != nil {
			return
		}

		if _, err := conn.Write(body); err != nil {
			return
		}
	}
}

func verifyImaginary(ctx context.Context, program, dir string, cert tls.Certificate) error {
	const imaginary = "atl-test/4"

	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.Config.TLSNextProto = map[string]func(*http.Server, *tls.Conn, http.Handler){
		imaginary: exchange,
	}
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{imaginary},
		MinVersion:   tls.VersionTLS12,
	}
	server.StartTLS()
	defer server.Close()

	cmd := exec.CommandContext(ctx, program, filepath.Join(dir, "root.pem"), server.URL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
