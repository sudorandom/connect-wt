// Copyright 2021-2026 The Connect Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// The demo serves an Eliza chat over WebTransport, plus the page that talks
// to it, on the loopback interface only.
//
// It needs no certificate setup. The page is served over plain HTTP, which
// browsers treat as a secure context on loopback, and the WebTransport
// endpoint uses a certificate generated at startup. The page learns that
// certificate's hash from /webtransport.json and passes it to the browser
// as serverCertificateHashes, which pins the certificate in place of the
// usual chain validation.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
	"github.com/sudorandom/connect-wt/connectwebtransport"
	elizav1 "github.com/sudorandom/connect-wt/internal/gen/connectwt/eliza/v1"
	"github.com/sudorandom/connect-wt/internal/gen/connectwt/eliza/v1/elizav1connect"
)

// certificateLifetime is how long the generated certificate is valid.
// Browsers accept a certificate by hash only if it is valid for at most
// 14 days.
const certificateLifetime = 10 * 24 * time.Hour

func main() {
	port := flag.Int("port", 4433, "loopback port to listen on (TCP for the page, UDP for WebTransport)")
	staticDir := flag.String("static", "demo/web/dist", "directory with the built demo page")
	flag.Parse()

	if err := run(*port, *staticDir); err != nil {
		slog.Error("demo server failed", "error", err)
		os.Exit(1)
	}
}

func run(port int, staticDir string) error {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	certificate, certificateHash, err := generateCertificate()
	if err != nil {
		return fmt.Errorf("generate certificate: %w", err)
	}

	connectServer := connect.NewServer()
	elizav1connect.RegisterElizaServiceHandler(connectServer, elizaServer{})

	// WebTransport over HTTP/3, on UDP.
	webTransportMux := http.NewServeMux()
	webTransportServer := &webtransport.Server{
		H3: &http3.Server{
			Handler: webTransportMux,
			TLSConfig: &tls.Config{
				Certificates: []tls.Certificate{certificate},
				NextProtos:   []string{http3.NextProtoH3},
				MinVersion:   tls.VersionTLS13,
			},
		},
		CheckOrigin: isLoopbackOrigin,
	}
	webTransportMux.Handle(
		"/webtransport",
		connectwebtransport.NewHandler(connectServer).UpgradeHandler(webTransportServer),
	)
	packetConn, err := net.ListenPacket("udp", address)
	if err != nil {
		return fmt.Errorf("listen on udp %s: %w", address, err)
	}

	// The page and the certificate hash, over plain HTTP on TCP.
	pageMux := http.NewServeMux()
	pageMux.HandleFunc("GET /webtransport.json", func(responseWriter http.ResponseWriter, _ *http.Request) {
		responseWriter.Header().Set("Content-Type", "application/json")
		responseWriter.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(responseWriter).Encode(map[string]any{
			"url":             "https://" + address + "/webtransport",
			"certificateHash": certificateHash,
		})
	})
	pageMux.Handle("/", http.FileServer(http.Dir(staticDir)))
	pageServer := &http.Server{
		Addr:              address,
		Handler:           pageMux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on tcp %s: %w", address, err)
	}

	slog.Info("demo running", "open", "http://"+address)
	failures := make(chan error, 2)
	go func() { failures <- webTransportServer.Serve(packetConn) }()
	go func() { failures <- pageServer.Serve(listener) }()
	return <-failures
}

// isLoopbackOrigin reports whether a WebTransport request comes from a page
// served on this machine. The page and the WebTransport endpoint differ in
// scheme, so they are never same-origin.
func isLoopbackOrigin(request *http.Request) bool {
	origin, err := url.Parse(request.Header.Get("Origin"))
	if err != nil {
		return false
	}
	if origin.Hostname() == "localhost" {
		return true
	}
	ip := net.ParseIP(origin.Hostname())
	return ip != nil && ip.IsLoopback()
}

// generateCertificate returns a self-signed certificate for the loopback
// interface and the SHA-256 hash of its DER encoding. It is ECDSA P-256
// and short-lived because browsers accept nothing else by hash.
func generateCertificate() (tls.Certificate, []byte, error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	notBefore := time.Now().Add(-time.Hour)
	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject:      pkix.Name{CommonName: "connect-wt demo"},
		NotBefore:    notBefore,
		NotAfter:     notBefore.Add(certificateLifetime),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	hash := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: privateKey}, hash[:], nil
}

type elizaServer struct {
	elizav1connect.UnimplementedElizaServiceHandler
}

func (elizaServer) Say(_ context.Context, request *elizav1.SayRequest) (*elizav1.SayResponse, error) {
	return &elizav1.SayResponse{Sentence: "You said: " + request.GetSentence()}, nil
}

func (elizaServer) Introduce(
	ctx context.Context,
	request *elizav1.IntroduceRequest,
	stream elizav1connect.ElizaServiceIntroduceServerStream,
) error {
	protocol := "an unknown transport"
	if callInfo, ok := connect.CallInfoForServerContext(ctx); ok {
		protocol = callInfo.Protocol
	}
	sentences := []string{
		"Hi " + request.GetName() + ", I'm Eliza.",
		"This RPC is running over " + protocol + ".",
		"Say something and I'll echo it back on a bidirectional stream.",
	}
	for _, sentence := range sentences {
		if err := stream.Send(&elizav1.IntroduceResponse{Sentence: sentence}); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return nil
}

func (elizaServer) Converse(_ context.Context, stream elizav1connect.ElizaServiceConverseServerStream) error {
	for {
		request, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		response := &elizav1.ConverseResponse{Sentence: "You said: " + request.GetSentence()}
		if err := stream.Send(response); err != nil {
			return err
		}
	}
}
