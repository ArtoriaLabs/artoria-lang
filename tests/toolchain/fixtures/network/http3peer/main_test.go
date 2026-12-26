// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT
//
// Use Go's own HTTP/3 test server via a test-only source overlay.
// https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/net/http/clientserver_test.go#L293-L323

package http_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// One association, pinned to this test's loopback server. Returning
// only the TCP port makes the client discover the UDP port on the wire.
func relayATLHTTP3(t *testing.T, address string) string {
	t.Helper()
	origin := netip.MustParseAddrPort(address)
	if !origin.Addr().Is4() || !origin.Addr().IsLoopback() {
		t.Fatal("expected IPv4 loopback server")
	}

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{
		IP: net.IPv4(127, 0, 0, 1),
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		listener.Close()
	})
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{
		IP: net.IPv4(127, 0, 0, 1),
	})
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	t.Cleanup(func() {
		udp.Close()
		listener.Close()
		<-done
	})
	go func() {
		defer close(done)
		wire, err := listener.AcceptTCP()
		if err != nil {
			return
		}

		defer wire.Close()
		wire.SetDeadline(time.Now().Add(10 * time.Second))
		greeting := make([]byte, 3)
		if _, err := io.ReadFull(wire, greeting); err != nil ||
			!bytes.Equal(greeting, []byte{5, 1, 0}) {
			t.Error("bad SOCKS5 greeting")
			return
		}
		wire.Write([]byte{5, 0})
		request := make([]byte, 10)
		if _, err := io.ReadFull(wire, request); err != nil ||
			!bytes.Equal(request, []byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}) {
			t.Error("bad UDP ASSOCIATE request")
			return
		}

		bound := []byte{5, 0, 0, 1, 127, 0, 0, 1}
		wire.Write(
			binary.BigEndian.AppendUint16(bound, udp.LocalAddr().(*net.UDPAddr).AddrPort().Port()),
		)

		header := binary.BigEndian.AppendUint16([]byte{0, 0, 0, 1, 127, 0, 0, 1}, origin.Port())
		data := make([]byte, 65535+len(header))
		var client netip.AddrPort
		for {
			n, from, err := udp.ReadFromUDPAddrPort(data[len(header):])
			if err != nil {
				return
			}

			chunk := data[:len(header)+n]
			if from == origin && client.IsValid() {
				copy(chunk, header)
				udp.WriteToUDPAddrPort(chunk, client)
			} else if (!client.IsValid() || from == client) &&
				bytes.HasPrefix(chunk[len(header):], header) {
				client = from
				udp.WriteToUDPAddrPort(chunk[2*len(header):], origin)
			}
		}
	}()
	return fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
}

func TestATLHTTP3(t *testing.T) {
	root := os.Getenv("ATL_PEER_ROOT")
	cert, err := tls.LoadX509KeyPair(
		filepath.Join(root, "leaf.chain"),
		filepath.Join(root, "leaf.key"),
	)
	if err != nil {
		t.Fatal(err)
	}

	released := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/first", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-released:
			fmt.Fprint(w, "first")
		case <-r.Context().Done():
			return
		}
	})
	mux.HandleFunc("/second", func(w http.ResponseWriter, r *http.Request) {
		released <- struct{}{}
		fmt.Fprint(w, "second")
	})
	mux.HandleFunc(
		"/echo",
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.Header.Get("X-Source") != "ATL" ||
				r.URL.RawQuery != "full=true" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				return
			}

			w.Header().Add("Trailer", "X-Finished")
			w.Write(data)
			w.Header().Set("X-Finished", "yes")
		},
	)
	mux.HandleFunc("/empty", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Protocol", r.Proto)
		fmt.Fprint(w, r.Proto)
	})

	server := &http.Server{
		Addr:      "127.0.0.1:0",
		Protocols: new(http.Protocols),
		Handler:   mux,
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS13,
		},
	}
	http.ProtocolSetHTTP3(server.Protocols)
	ready := registerHTTP3Server(server)
	started := make(chan error, 1)
	go func() {
		started <- server.ListenAndServeTLS("", "")
	}()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	select {
	case endpoint := <-ready:
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		origin := "https://" + endpoint.LocalAddr().String()
		cmd := exec.CommandContext(
			ctx,
			os.Getenv("ATL_PEER_CLIENT"),
			filepath.Join(root, "root.pem"),
			origin,
			relayATLHTTP3(t, endpoint.LocalAddr().String()),
		)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	case err := <-started:
		t.Fatalf("starting HTTP/3 server: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("HTTP/3 endpoint startup timeout")
	}
}
