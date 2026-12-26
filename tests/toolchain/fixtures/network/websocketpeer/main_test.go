// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT
//
// A test-only Go overlay uses QUIC, HTTP/3 framing and QPACK directly.
// https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/vendor/golang.org/x/net/internal/http3/server.go
// https://www.rfc-editor.org/rfc/rfc9220

package http3

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/quic"
)

func TestATLWebSocket(t *testing.T) {
	root := os.Getenv("ATL_PEER_ROOT")
	cert, err := tls.LoadX509KeyPair(
		filepath.Join(root, "leaf.chain"),
		filepath.Join(root, "leaf.key"),
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ep, err := quic.Listen("udp4", "127.0.0.1:0", &quic.Config{
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			NextProtos:   []string{"h3"},
			MinVersion:   tls.VersionTLS13,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	defer ep.Close(ctx)

	cmd := exec.CommandContext(
		ctx,
		os.Getenv("ATL_PEER_CLIENT"),
		filepath.Join(root, "root.pem"),
		ep.LocalAddr().String(),
	)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	defer func() {
		if t.Failed() {
			cancel()
		}

		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}()

	for _, enabled := range []bool{true, false} {
		conn, err := ep.Accept(ctx)
		if err != nil {
			t.Fatal(err)
		}

		if err := serveATLWebSocket(ctx, conn, enabled); err != nil {
			t.Fatal(err)
		}
	}
}

func serveATLWebSocket(ctx context.Context, conn *quic.Conn, enabled bool) error {
	control, err := newConnStream(ctx, conn, streamTypeControl)
	if err != nil {
		return err
	}

	settings := []byte{8, 0}
	if enabled {
		settings[1] = 1
	}

	if err := writeATLFrame(control, frameTypeSettings, settings); err != nil {
		return err
	}

	for {
		qs, err := conn.AcceptStream(ctx)
		if err != nil {
			if !enabled && ctx.Err() == nil {
				return nil
			}

			return err
		}

		if qs.IsReadOnly() {
			continue
		}

		if !enabled {
			return fmt.Errorf("client ignored SETTINGS_ENABLE_CONNECT_PROTOCOL=0")
		}
		qs.SetReadContext(ctx)
		qs.SetWriteContext(ctx)
		return streamATLWebSocket(newStream(qs))
	}
}

func writeATLFrame(st *stream, kind frameType, data []byte) error {
	st.writeVarint(int64(kind))
	st.writeVarint(int64(len(data)))
	if _, err := st.Write(data); err != nil {
		return err
	}

	return st.Flush()
}

func readATLMessage(st *stream, opcode byte, text string) error {
	var frame []byte
	for len(frame) < 6+len(text) {
		kind, err := st.readFrameHeader()
		if err != nil || kind != frameTypeData || st.lim > 125 {
			return fmt.Errorf("expected short DATA frame, got %v, %v", kind, err)
		}

		data, err := st.readFrameData()
		if err != nil {
			return err
		}

		if err := st.endFrame(); err != nil {
			return err
		}

		frame = append(frame, data...)
	}
	if frame[0] != opcode || frame[1] != 128+byte(len(text)) || len(frame) != 6+len(text) {
		return fmt.Errorf("invalid masked frame %x", frame)
	}
	for i := range len(text) {
		if frame[i+6]^frame[2+i%4] != text[i] {
			return fmt.Errorf("unexpected WebSocket data at %d", i)
		}
	}
	return nil
}

func streamATLWebSocket(st *stream) error {
	kind, err := st.readFrameHeader()
	if err != nil || kind != frameTypeHeaders {
		return fmt.Errorf("opening frame %v: %v", kind, err)
	}

	fields := make(map[string]string)
	var decoder qpackDecoder
	err = decoder.decode(st, func(_ indexType, name, value string) error {
		fields[name] = value
		return nil
	})
	if err != nil {
		return err
	}

	if err := st.endFrame(); err != nil {
		return err
	}

	if fields[":method"] != "CONNECT" || fields[":protocol"] != "websocket" ||
		fields[":scheme"] != "https" || fields[":path"] != "/candles?pair=BTC" ||
		fields[":authority"] == "" || fields["sec-websocket-version"] != "13" ||
		fields["sec-websocket-protocol"] != "ticks, prices" ||
		fields["sec-websocket-key"] != "" || fields["upgrade"] != "" || fields["connection"] != "" {
		return fmt.Errorf("unexpected CONNECT headers %v", fields)
	}

	var encoder qpackEncoder
	encoder.init()
	reply := encoder.encode(func(add func(indexType, string, string)) {
		add(mayIndex, ":status", "200")
		add(mayIndex, "sec-websocket-protocol", "prices")
	})
	if err := writeATLFrame(st, frameTypeHeaders, reply); err != nil {
		return err
	}

	if err := readATLMessage(st, 0x81, "start"); err != nil {
		return err
	}

	payload := strings.Repeat("price", 65000)
	data := binary.BigEndian.AppendUint64([]byte{0x82, 127}, uint64(len(payload)))
	if err := writeATLFrame(st, frameTypeData, append(data, payload...)); err != nil {
		return err
	}

	if err := readATLMessage(st, 0x88, "\x03\xe8"); err != nil {
		return err
	}

	if err := writeATLFrame(st, frameTypeData, []byte{0x88, 2, 3, 232}); err != nil {
		return err
	}

	st.stream.CloseWrite()
	return nil
}
