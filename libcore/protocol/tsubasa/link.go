package tsubasa

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/sagernet/gvisor/pkg/buffer"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/link/channel"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/tcp"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/udp"
	M "github.com/sagernet/sing/common/metadata"
)

// The relay reads directly from the virtual NIC. No OS TUN or loopback socket.
type virtualLink struct {
	ctx       context.Context
	stack     *stack.Stack
	nic       *channel.Endpoint
	notify    chan struct{}
	wake      chan struct{}
	closeOnce sync.Once
	resolver  *net.Resolver
}

func newLink(ctx context.Context, ip netip.Addr) (*virtualLink, error) {
	l := &virtualLink{ctx: ctx, nic: channel.New(512, 1380, ""), notify: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
	l.stack = stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	l.nic.AddNotify(l)
	if err := l.stack.CreateNIC(1, l.nic); err != nil {
		l.Close()
		return nil, errors.New(err.String())
	}
	addr := tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: tcpip.AddrFrom4(ip.As4()).WithPrefix()}
	if err := l.stack.AddProtocolAddress(1, addr, stack.AddressProperties{}); err != nil {
		l.Close()
		return nil, errors.New(err.String())
	}
	l.stack.SetRouteTable([]tcpip.Route{{NIC: 1, Destination: header.IPv4EmptySubnet}})
	// Match the previous engine's fallback: resolve destination names inside the tunnel.
	l.resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		dns := tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4([4]byte{1, 1, 1, 1}), Port: 53}
		if network == "tcp" || network == "tcp4" {
			return gonet.DialContextTCP(ctx, l.stack, dns, ipv4.ProtocolNumber)
		}
		return gonet.DialUDP(l.stack, nil, &dns, ipv4.ProtocolNumber)
	}}
	return l, nil
}

func (l *virtualLink) WriteNotify() {
	select {
	case l.notify <- struct{}{}:
	default:
	}
}
func (l *virtualLink) WakeRead() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}
func (l *virtualLink) ReadPacket() ([]byte, error) {
	for {
		if p := l.nic.Read(); p != nil {
			b := make([]byte, p.Size())
			offset := 0
			for _, s := range p.AsSlices() {
				offset += copy(b[offset:], s)
			}
			p.DecRef()
			return b, nil
		}
		select {
		case <-l.ctx.Done():
			return nil, net.ErrClosed
		case <-l.wake:
			return nil, relay.ErrNoPacket
		case <-l.notify:
		}
	}
}

func (l *virtualLink) WritePacket(data []byte) error {
	if len(data) < 20 || data[0]>>4 != 4 {
		return nil
	}
	p := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(data)})
	l.nic.InjectInbound(ipv4.ProtocolNumber, p)
	p.DecRef()
	return nil
}

func (l *virtualLink) Close() error {
	l.closeOnce.Do(func() { l.WakeRead(); l.stack.Close(); l.nic.Close() })
	return nil
}

func (l *virtualLink) resolve(ctx context.Context, dst M.Socksaddr) (M.Socksaddr, error) {
	if dst.IsFqdn() {
		ips, err := l.resolver.LookupNetIP(ctx, "ip4", dst.Fqdn)
		if err != nil {
			return M.Socksaddr{}, err
		}
		if len(ips) == 0 {
			return M.Socksaddr{}, errors.New("no IPv4 target")
		}
		dst = M.Socksaddr{Addr: ips[0], Port: dst.Port}
	}
	dst.Addr = dst.Addr.Unmap()
	if !dst.Addr.Is4() || dst.Port == 0 {
		return M.Socksaddr{}, errors.New("IPv4 destination required in packet mode")
	}
	return dst, nil
}

func (l *virtualLink) dialTCP(ctx context.Context, dst M.Socksaddr) (net.Conn, error) {
	d, err := l.resolve(ctx, dst)
	if err != nil {
		return nil, err
	}
	return gonet.DialContextTCP(ctx, l.stack, tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4(d.Addr.As4()), Port: d.Port}, ipv4.ProtocolNumber)
}

func (l *virtualLink) listenUDP() (net.PacketConn, error) {
	conn, err := gonet.DialUDP(l.stack, &tcpip.FullAddress{NIC: 1}, nil, ipv4.ProtocolNumber)
	if err != nil {
		return nil, err
	}
	return &packetConn{PacketConn: conn, link: l}, nil
}

// gonet expects *net.UDPAddr, while sing-box can also pass a metadata.Socksaddr.
type packetConn struct {
	net.PacketConn
	link *virtualLink
}

func (c *packetConn) WriteTo(b []byte, a net.Addr) (int, error) {
	dst := M.SocksaddrFromNet(a)
	ctx := c.link.ctx
	if dst.IsFqdn() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
	}
	dst, err := c.link.resolve(ctx, dst)
	if err != nil {
		return 0, err
	}
	return c.PacketConn.WriteTo(b, dst.UDPAddr())
}
