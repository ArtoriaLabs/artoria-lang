// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Receive a small masked control frame from the client.
func readMasked(reader io.Reader, kind byte, payload string) error {
	var prefix [6]byte
	if _, err := io.ReadFull(reader, prefix[:]); err != nil {
		return err
	}

	if prefix[0] != kind || int(prefix[1]) != 128+len(payload) {
		return fmt.Errorf("unexpected WebSocket frame %x", prefix[:2])
	}

	content := make([]byte, len(payload))
	if _, err := io.ReadFull(reader, content); err != nil {
		return err
	}

	for i := range content {
		content[i] ^= prefix[2+i%4]
	}
	if string(content) != payload {
		return fmt.Errorf("unexpected WebSocket payload %q", content)
	}

	return nil
}

func echoWebSocket(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodConnect || r.Header.Get(":protocol") != "websocket" ||
		r.Header.Get("Sec-WebSocket-Version") != "13" || r.Header.Get("Sec-WebSocket-Key") != "" ||
		r.Header.Get("Upgrade") != "" || r.Header.Get("Connection") != "" {
		return fmt.Errorf("invalid extended CONNECT %s %v", r.Method, r.Header)
	}

	w.Header().Set("Sec-WebSocket-Protocol", "prices")
	w.WriteHeader(http.StatusOK)
	w.(http.Flusher).Flush()

	if err := readMasked(r.Body, 0x81, "begin"); err != nil {
		return err
	}

	// Cross both the stream window and individual DATA boundaries.
	body := strings.Repeat("ohlcv", 240000)
	frame := binary.BigEndian.AppendUint64([]byte{0x82, 127}, uint64(len(body)))
	if _, err := w.Write(frame); err != nil {
		return err
	}

	if _, err := io.WriteString(w, body); err != nil {
		return err
	}

	w.(http.Flusher).Flush()

	if err := readMasked(r.Body, 0x88, "\x03\xe8"); err != nil {
		return err
	}

	_, err := w.Write([]byte{0x88, 2, 3, 232})
	return err
}
