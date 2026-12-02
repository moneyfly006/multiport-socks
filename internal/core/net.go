package core

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
)

// socks5Dial 通过本地 socks5 端口建立到 target 的 TCP 连接。
func socks5Dial(ctx context.Context, proxyAddr, target string) (net.Conn, error) {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	// 必须给 SOCKS5 握手设置 deadline：端口被"只 accept 不回应"的进程占用时，
	// 没有 deadline 会永久卡住 ReadFull，导致 probing 永远不复位。
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	}
	ok := false
	defer func() {
		if !ok {
			_ = conn.Close()
		}
	}()
	// greeting: version 5, no auth
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return nil, err
	}
	buf := make([]byte, 2)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return nil, err
	}
	if buf[0] != 0x05 || buf[1] != 0x00 {
		return nil, fmt.Errorf("socks5 auth rejected")
	}
	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	port, err := net.LookupPort("tcp", portStr)
	if err != nil {
		return nil, err
	}
	req := []byte{0x05, 0x01, 0x00}
	ip := net.ParseIP(host)
	switch {
	case ip != nil && ip.To4() != nil:
		req = append(req, 0x01)
		req = append(req, ip.To4()...)
	case ip != nil:
		req = append(req, 0x04)
		req = append(req, ip.To16()...)
	default:
		if len(host) > 255 {
			return nil, fmt.Errorf("host too long")
		}
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	p := make([]byte, 2)
	binary.BigEndian.PutUint16(p, uint16(port))
	req = append(req, p...)
	if _, err := conn.Write(req); err != nil {
		return nil, err
	}
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return nil, err
	}
	if hdr[0] != 0x05 || hdr[1] != 0x00 {
		return nil, fmt.Errorf("socks5 connect failed: code=%d", hdr[1])
	}
	var skip int
	switch hdr[3] {
	case 0x01:
		skip = 4 + 2
	case 0x04:
		skip = 16 + 2
	case 0x03:
		l := make([]byte, 1)
		if _, err := io.ReadFull(conn, l); err != nil {
			return nil, err
		}
		skip = int(l[0]) + 2
	default:
		return nil, fmt.Errorf("bad socks5 atyp")
	}
	if _, err := io.ReadFull(conn, make([]byte, skip)); err != nil {
		return nil, err
	}
	ok = true
	return conn, nil
}

// tlsClient 在已有连接上做 TLS 握手。
func tlsClient(ctx context.Context, conn net.Conn, serverName string) (*tls.Conn, error) {
	return tlsHandshake(ctx, conn, serverName, false)
}

// tlsHandshake 在已有连接上做 TLS 握手；insecure=true 时跳过证书校验（仅用于测延迟）。
func tlsHandshake(ctx context.Context, conn net.Conn, serverName string, insecure bool) (*tls.Conn, error) {
	tc := tls.Client(conn, &tls.Config{
		ServerName:         serverName,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: insecure,
	})
	if err := tc.HandshakeContext(ctx); err != nil {
		return nil, err
	}
	return tc, nil
}
