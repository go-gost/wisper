package entrypoint

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/go-gost/core/chain"
	"github.com/go-gost/core/handler"
	"github.com/go-gost/core/listener"
	"github.com/go-gost/core/logger"
	xchain "github.com/go-gost/x/chain"
	chain_parser "github.com/go-gost/x/config/parsing/chain"
	relayhandler "github.com/go-gost/x/handler/relay"
	xlistener "github.com/go-gost/x/listener/tcp"
	wslistener "github.com/go-gost/x/listener/ws"
	xlogger "github.com/go-gost/x/logger"
	mdx "github.com/go-gost/x/metadata"
	xservice "github.com/go-gost/x/service"

	tp "github.com/go-gost/wisper/tunnel"
)

// startRelayService runs a real gost relay service — the far end of a direct
// upstream. build picks the listener (and with it the transport the client must
// speak); the handler is the relay protocol in both cases.
func startRelayService(t *testing.T, build func(...listener.Option) listener.Listener, md map[string]any) string {
	t.Helper()

	log := p2pLog()
	ln := build(listener.AddrOption("127.0.0.1:0"), listener.LoggerOption(log))
	if err := ln.Init(mdx.NewMetadata(md)); err != nil {
		t.Fatalf("relay listener init: %v", err)
	}
	// The handler dials the target through its router; with no chain that
	// router dials directly, which is the whole server side of this test.
	h := relayhandler.NewHandler(
		handler.LoggerOption(log),
		handler.RouterOption(xchain.NewRouter(chain.LoggerRouterOption(log))),
	)
	if err := h.Init(mdx.NewMetadata(nil)); err != nil {
		t.Fatalf("relay handler init: %v", err)
	}
	svc := xservice.NewService("relay-smoke", ln, h, xservice.LoggerOption(log))
	go func() { _ = svc.Serve() }()
	t.Cleanup(func() { _ = svc.Close() })

	return ln.Addr().String()
}

// startTCPEcho is a destination the relay service can reach on this machine.
func startTCPEcho(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("tcp echo listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return ln.Addr().String()
}

// startUDPEcho is the same for datagrams: the flow shape of DNS.
func startUDPEcho(t *testing.T) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("udp echo listen: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = pc.WriteTo(buf[:n], addr)
		}
	}()
	return pc.LocalAddr().String()
}

// TestTungoUpstreamDials proves the assembled chain really reaches a relay
// server over each transport, and that a relay flow carries both a stream and a
// datagram — not just a configuration that looks right.
func TestTungoUpstreamDials(t *testing.T) {
	// The chain's own dialer falls back to core/logger's default, which is nil
	// until something sets it (production does that in config.Init). Without
	// this the transport dial panics instead of dialling.
	prev := logger.Default()
	logger.SetDefault(xlogger.NewLogger())
	t.Cleanup(func() {
		// logger.SetDefault stores into an atomic.Value: a nil restore panics.
		if prev != nil {
			logger.SetDefault(prev)
		}
	})

	tcpEcho := startTCPEcho(t)
	udpEcho := startUDPEcho(t)

	cases := []struct {
		name       string
		transport  string
		build      func(...listener.Option) listener.Listener
		listenerMD map[string]any
		path       string
		network    string
		target     string
	}{
		{
			name:      "tcp transport carries a stream",
			transport: tp.UpstreamTransportTCP,
			build:     xlistener.NewListener,
			network:   "tcp",
			target:    tcpEcho,
		},
		{
			name:      "ws transport carries a stream",
			transport: tp.UpstreamTransportWS,
			build:     wslistener.NewListener,
			network:   "tcp",
			target:    tcpEcho,
		},
		{
			// A configured path has to reach the ws dialer, not just the node
			// metadata: the dialer reads its own config.
			name:       "ws transport honours a custom path",
			transport:  tp.UpstreamTransportWS,
			build:      wslistener.NewListener,
			listenerMD: map[string]any{"path": "/custom"},
			path:       "/custom",
			network:    "tcp",
			target:     tcpEcho,
		},
		{
			name:      "tcp transport carries a datagram",
			transport: tp.UpstreamTransportTCP,
			build:     xlistener.NewListener,
			network:   "udp",
			target:    udpEcho,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			relayAddr := startRelayService(t, tc.build, tc.listenerMD)

			chCfg := tp.ChainConfig("smoke-id", "smoke", "off")
			applyUpstream(chCfg.Hops[0].Nodes[0], "", "smoke", &tp.UpstreamOptions{
				Addr:      relayAddr,
				Transport: tc.transport,
				Path:      tc.path,
			})

			ch, err := chain_parser.ParseChain(chCfg, p2pLog())
			if err != nil {
				t.Fatalf("parse chain: %v", err)
			}
			router := xchain.NewRouter(
				chain.ChainRouterOption(ch),
				chain.LoggerRouterOption(p2pLog()),
			)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			conn, err := router.Dial(ctx, tc.network, tc.target)
			if err != nil {
				t.Fatalf("dial %s via %s: %v", tc.target, tc.transport, err)
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

			payload := []byte("wisper-upstream-smoke")
			if _, err := conn.Write(payload); err != nil {
				t.Fatalf("write: %v", err)
			}
			buf := make([]byte, len(payload))
			if _, err := io.ReadFull(conn, buf); err != nil {
				t.Fatalf("read: %v", err)
			}
			if string(buf) != string(payload) {
				t.Fatalf("echo = %q, want %q", buf, payload)
			}
		})
	}
}
