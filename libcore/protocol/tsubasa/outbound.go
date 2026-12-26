package tsubasa

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

type Options struct {
	option.DialerOptions
	option.ServerOptions
	Password string `json:"password"`
	IP       string `json:"ip"`
	Paths    int    `json:"paths"`
	FEC      bool   `json:"fec"`
	Obfs     string `json:"obfs"`
}

func RegisterOutbound(r *outbound.Registry) {
	outbound.Register[Options](r, "tsubasa", NewOutbound)
}

type Outbound struct {
	outbound.Adapter
	ctx    context.Context
	opts   Options
	ip     netip.Addr
	key    func() []byte
	mu     sync.Mutex
	active *session
	closed bool
}

type session struct {
	ctx    context.Context
	cancel context.CancelFunc
	ready  chan struct{}
	done   chan struct{}
	err    error
	link   *virtualLink
	client *relay.Client
}

var _ adapter.InterfaceUpdateListener = (*Outbound)(nil)

// Limit peak memory when the Android client tests many nodes concurrently.
var deriveSlot = make(chan struct{}, 1)

func NewOutbound(ctx context.Context, _ adapter.Router, _ log.ContextLogger, tag string, opts Options) (adapter.Outbound, error) {
	if opts.Detour != "" {
		return nil, errors.New("tsubasa requires a direct UDP transport")
	}
	if !opts.Build().IsValid() || opts.ServerPort == 0 || opts.Password == "" ||
		opts.Paths < 1 || opts.Paths > 16 || (opts.Obfs != "none" && opts.Obfs != "tls") {
		return nil, errors.New("invalid tsubasa outbound options")
	}
	prefix, err := netip.ParsePrefix(opts.IP)
	if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsGlobalUnicast() ||
		prefix.Bits() < 1 || prefix.Bits() > 30 || prefix.Masked().Addr() == prefix.Addr() ||
		!prefix.Contains(prefix.Addr().Next()) {
		return nil, errors.New("tsubasa requires a usable IPv4 host with prefix")
	}
	return &Outbound{
		Adapter: outbound.NewAdapterWithDialerOptions("tsubasa", tag, []string{N.NetworkTCP, N.NetworkUDP}, opts.DialerOptions),
		ctx:     ctx, opts: opts, ip: prefix.Addr(),
		key: sync.OnceValue(func() []byte {
			select {
			case deriveSlot <- struct{}{}:
				defer func() { <-deriveSlot }()
				return crypto.DerivePSK(opts.Password)
			case <-ctx.Done():
				return nil
			}
		}),
	}, nil
}

// Start lazily so a selector with many profiles doesn't open a tunnel for each.
// A cancelled URL test must not cancel another caller's shared handshake.
func (o *Outbound) get(ctx context.Context) (*session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	o.mu.Lock()
	if o.closed || o.ctx.Err() != nil {
		o.mu.Unlock()
		return nil, net.ErrClosed
	}
	s := o.active
	if s == nil {
		lifetime, cancel := context.WithCancel(o.ctx)
		s = &session{ctx: lifetime, cancel: cancel, ready: make(chan struct{}), done: make(chan struct{})}
		o.active = s
		go o.serve(s)
	}
	o.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.ready:
		if s.err != nil {
			return nil, s.err
		}
		if s.ctx.Err() != nil {
			return nil, net.ErrClosed
		}
		return s, nil
	}
}

func (o *Outbound) serve(s *session) {
	defer close(s.done)
	defer s.cancel()
	// The relay retries its initial handshake until cancelled. Bound only
	// startup, leaving the lifetime of a connected session unrestricted.
	timer := time.AfterFunc(20*time.Second, s.cancel)
	s.err = o.start(s)
	if !timer.Stop() && s.err != nil {
		s.err = context.DeadlineExceeded
	}
	if s.err != nil {
		o.mu.Lock()
		if o.active == s {
			o.active = nil
		}
		o.mu.Unlock()
	}
	close(s.ready)
	if s.err == nil {
		<-s.ctx.Done()
		s.client.Wait()
	}
	if s.link != nil {
		s.link.Close()
	}
}

func (o *Outbound) start(s *session) error {
	target := o.opts.Build()
	if target.IsFqdn() {
		dns := service.FromContext[adapter.DNSRouter](o.ctx)
		if dns == nil {
			return errors.New("missing DNS router")
		}
		q, err := adapter.DNSQueryOptionsFrom(o.ctx, o.opts.DomainResolver)
		if err != nil {
			return err
		}
		if o.opts.DomainResolver == nil {
			q.Strategy = C.DomainStrategy(o.opts.DomainStrategy)
		}
		ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
		ips, err := dns.Lookup(ctx, target.Fqdn, *q)
		cancel()
		if err != nil {
			return err
		}
		if len(ips) == 0 {
			return errors.New("no address for tsubasa server")
		}
		target = M.Socksaddr{Addr: ips[0].Unmap(), Port: target.Port}
	}
	win, err := relay.ParseWindowIPTotal("auto")
	if err != nil {
		return err
	}
	policy, err := relay.ParsePolicy("auto")
	if err != nil {
		return err
	}
	cfg := relay.Config{
		PSK: o.key(), Win: win, Policy: policy, MaxWire: 1452, Calibrate: true,
		FEC:  relay.FECConfig{Enabled: o.opts.FEC, MaxGen: 16, HARQ: true},
		Obfs: o.opts.Obfs == "tls", ObfsPrefix: o.opts.Obfs, Reorder: true, Paths: o.opts.Paths,
		Rests: true, BlockIPv6: true, Transport: "udp", Inner: []netip.Prefix{netip.PrefixFrom(o.ip, 32)},
	}
	cfg.Calib.DiscoverMTU = true
	if manager := service.FromContext[adapter.NetworkManager](o.ctx); manager != nil {
		cfg.Control = manager.ProtectFunc()
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	s.link, err = newLink(s.ctx, o.ip)
	if err != nil {
		return err
	}
	s.client = relay.NewPacketClient(s.link, []*net.UDPAddr{target.UDPAddr()}, cfg, 15*time.Second)
	return s.client.Start(s.ctx)
}

func (o *Outbound) DialContext(ctx context.Context, network string, dst M.Socksaddr) (net.Conn, error) {
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		s, err := o.get(ctx)
		if err != nil {
			return nil, err
		}
		c, err := s.client.OpenStream(dst.String())
		if errors.Is(err, relay.ErrNoStreams) {
			return s.link.dialTCP(ctx, dst)
		}
		return c, err
	case N.NetworkUDP:
		pc, err := o.ListenPacket(ctx, dst)
		if err != nil {
			return nil, err
		}
		return bufio.NewBindPacketConn(pc, dst), nil
	default:
		return nil, errors.New("unsupported tsubasa network")
	}
}

func (o *Outbound) ListenPacket(ctx context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	s, err := o.get(ctx)
	if err != nil {
		return nil, err
	}
	return s.link.listenUDP()
}

func (o *Outbound) reset(closing bool) {
	o.mu.Lock()
	if closing {
		o.closed = true
	}
	s := o.active
	o.active = nil
	o.mu.Unlock()
	if s != nil {
		s.cancel()
		if closing {
			select {
			case <-s.done:
			case <-time.After(2 * time.Second):
			}
		}
	}
}

func (o *Outbound) InterfaceUpdated() { o.reset(false) }

func (o *Outbound) Close() error {
	o.reset(true)
	return nil
}
