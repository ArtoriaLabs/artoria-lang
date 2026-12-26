// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT
//
// An independent loopback peer for the ATL client.
// https://github.com/golang/go/blob/8b66a5f5102d116d51deb9fcf0619e908ec192ac/src/net/http/clientserver_test.go

package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func endpoint() http.Handler {
	released := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Protocol", r.Proto)
		w.Header().Set("X-Connection", r.RemoteAddr)
		switch r.URL.Path {
		case "/socket":
			if err := echoWebSocket(w, r); err != nil {
				panic(err)
			}
		case "/first":
			select {
			case <-released:
				fmt.Fprint(w, "first")
			case <-r.Context().Done():
				return
			}
		case "/second":
			released <- struct{}{}
			fmt.Fprint(w, "second")
		case "/echo":
			data, err := io.ReadAll(r.Body)
			if err != nil || r.Header.Get("X-Source") != "ATL" || r.URL.RawQuery != "full=true" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusEarlyHints)
			w.Header().Add("Trailer", "X-Finished")
			w.Write(data)
			w.Header().Set("X-Finished", "yes")
		case "/empty":
			w.WriteHeader(http.StatusNoContent)
		default:
			fmt.Fprint(w, r.Proto)
		}
	})
}

func verify(client, custom, dir string) error {
	cert, err := tls.LoadX509KeyPair(
		filepath.Join(dir, "leaf.chain"),
		filepath.Join(dir, "leaf.key"),
	)
	if err != nil {
		return err
	}

	clear := httptest.NewUnstartedServer(endpoint())
	clear.Config.Protocols = new(http.Protocols)
	clear.Config.Protocols.SetUnencryptedHTTP2(true)
	clear.Config.Protocols.SetHTTP1(true)
	clear.Start()
	defer clear.Close()

	secure := httptest.NewUnstartedServer(endpoint())
	secure.EnableHTTP2 = true
	secure.TLS = &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"h2", "http/1.1"},
		MinVersion:   tls.VersionTLS12,
	}
	secure.StartTLS()
	defer secure.Close()

	legacy := httptest.NewUnstartedServer(endpoint())
	legacy.TLS = &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}
	legacy.StartTLS()
	defer legacy.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		ctx,
		client,
		filepath.Join(dir, "root.pem"),
		clear.URL,
		secure.URL,
		legacy.URL,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}

	return verifyImaginary(ctx, custom, dir, cert)
}

func main() {
	if err := verify(os.Args[1], os.Args[2], os.Args[3]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
