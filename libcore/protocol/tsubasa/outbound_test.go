package tsubasa

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
)

func loopback(t *testing.T) *net.UDPConn {
	t.Helper()
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// Reverse the addresses and ports of a test datagram without changing the
// checksum. No traffic is sent to the destination named in the inner packet.
func echoIP(c *net.UDPConn) {
	b := make([]byte, 2048)
	for {
		n, peer, err := c.ReadFromUDP(b)
		if err != nil {
			return
		}
		if n < 28 || b[0] != 0x45 || b[9] != 17 {
			continue
		}
		for i := 12; i < 16; i++ {
			b[i], b[i+4] = b[i+4], b[i]
		}
		b[20], b[21], b[22], b[23] = b[22], b[23], b[20], b[21]
		if _, err = c.WriteToUDP(b[:n], peer); err != nil {
			return
		}
	}
}

type networkMonitor struct {
	adapter.NetworkManager
	calls atomic.Int32
}

func (m *networkMonitor) ProtectFunc() control.Func {
	return func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) { m.calls.Add(1) })
	}
}

func TestNativeOutbound(t *testing.T) {
	wire, up := loopback(t), loopback(t)
	go echoIP(up)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cfg := relay.Config{PSK: crypto.DerivePSK("local-test-only"), Streams: true, Paths: 4, MaxWire: 1452, FEC: relay.FECConfig{Enabled: true, MaxGen: 16, HARQ: true}}
	cfg.Dial = func(_ context.Context, _, _ string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { defer b.Close(); io.Copy(b, b) }()
		return a, nil
	}
	server := relay.NewServer(wire, up.LocalAddr().(*net.UDPAddr), cfg)
	go func() {
		if err := server.Run(ctx); err != nil && ctx.Err() == nil {
			t.Errorf("relay: %v", err)
			cancel()
		}
	}()
	reg := outbound.NewRegistry()
	RegisterOutbound(reg)
	ctx = service.ContextWith[option.OutboundOptionsRegistry](ctx, reg)
	monitor := &networkMonitor{}
	ctx = service.ContextWith[adapter.NetworkManager](ctx, monitor)
	raw := fmt.Sprintf(`{"type":"tsubasa","tag":"test","server":"127.0.0.1","server_port":%d,"password":"local-test-only","ip":"10.9.0.2/24","obfs":"tls","fec":true,"paths":4,"domain_strategy":""}`, wire.LocalAddr().(*net.UDPAddr).Port)
	var entry option.Outbound
	if err := entry.UnmarshalJSONContext(ctx, []byte(raw)); err != nil {
		t.Fatal(err)
	}
	ob, err := reg.CreateOutbound(ctx, nil, nil, entry.Tag, entry.Type, entry.Options)
	if err != nil {
		t.Fatal(err)
	}
	o := ob.(*Outbound)
	defer o.Close()
	if o.active != nil {
		t.Fatal("started unused profile")
	}
	for _, network := range []string{"tcp", "udp"} {
		c, err := o.DialContext(ctx, network, M.ParseSocksaddr("192.0.2.7:1234"))
		if err != nil {
			t.Fatal(network, err)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		msg := []byte("native roundtrip " + network)
		if _, err = c.Write(msg); err != nil {
			t.Fatal(network, err)
		}
		buf := make([]byte, len(msg))
		if _, err = io.ReadFull(c, buf); err != nil || !bytes.Equal(buf, msg) {
			t.Fatal(network, err)
		}
		c.Close()
		t.Log(network, "round trip passed")
	}
	previous := o.active
	if monitor.calls.Load() == 0 {
		t.Fatal("UDP handshake skipped platform socket protection")
	}
	o.InterfaceUpdated()
	select {
	case <-previous.done:
	case <-time.After(4 * time.Second):
		t.Fatal("old session leaked")
	}
	pc, err := o.ListenPacket(ctx, M.Socksaddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	pc.SetDeadline(time.Now().Add(4 * time.Second))
	for _, host := range []string{"192.0.2.9:1234", "192.0.2.10:5678"} {
		addr := M.ParseSocksaddr(host)
		if _, err := pc.WriteTo([]byte(host), addr); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 100)
		n, src, err := pc.ReadFrom(b)
		if err != nil || string(b[:n]) != host || src.String() != host {
			t.Fatal(src, err)
		}
	}
	o.Close()
	if _, err = o.ListenPacket(ctx, M.Socksaddr{}); err == nil {
		t.Fatal("reopened closed outbound")
	}
}

func TestCancelPendingHandshake(t *testing.T) {
	unreachable := loopback(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := Options{ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: uint16(unreachable.LocalAddr().(*net.UDPAddr).Port)}, IP: "10.9.0.2/24", Paths: 1, Obfs: "none", Password: "test"}
	ob, err := NewOutbound(ctx, nil, nil, "offline", opts)
	if err != nil {
		t.Fatal(err)
	}
	o := ob.(*Outbound)
	defer o.Close()
	probe, stop := context.WithTimeout(ctx, 300*time.Millisecond)
	defer stop()
	if _, err := o.ListenPacket(probe, M.Socksaddr{}); err == nil {
		t.Fatal("unexpected handshake")
	}
	o.mu.Lock()
	s := o.active
	o.mu.Unlock()
	o.Close()
	if s != nil {
		select {
		case <-s.done:
		case <-time.After(time.Second):
			t.Fatal("handshake did not stop")
		}
	}
}

func TestRejectInvalidOptions(t *testing.T) {
	for _, ip := range []string{"10.9.0.0/24", "10.9.0.255/24", "::1/128", "garbage"} {
		var opts Options
		if err := json.Unmarshal([]byte(`{"server":"127.0.0.1","server_port":15300,"password":"test","obfs":"none","paths":1}`), &opts); err != nil {
			t.Fatal(err)
		}
		opts.IP = ip
		if _, err := NewOutbound(context.Background(), nil, nil, "test", opts); err == nil {
			t.Fatal("accepted", ip)
		}
	}
}
