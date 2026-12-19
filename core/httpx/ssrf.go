// SSRF 防护：拒绝私网/回环地址，拨号前校验目标 IP
package httpx

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/vanadiry/serein/locales"
)

// allowPrivate 为 true 时放行私网与保留地址，由配置 allow_private 控制
// 默认 false，保持严格拦截
// 部分 VPN 的 fake-IP、校园网私有镜像等场景需要用户显式开启
var allowPrivate atomic.Bool

// SetAllowPrivate 设置是否放行私网与保留地址
func SetAllowPrivate(v bool) { allowPrivate.Store(v) }

var privateCIDRs = []string{
	// IPv4
	"0.0.0.0/8",
	"10.0.0.0/8",
	"100.64.0.0/10",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"192.168.0.0/16",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"224.0.0.0/4",
	"240.0.0.0/4",
	// IPv6
	"::/128",
	"::1/128",
	"fc00::/7",
	"fe80::/10",
	"ff00::/8",
	"2001:db8::/32",
}

var privateNets []*net.IPNet

func init() {
	for _, c := range privateCIDRs {
		if _, n, err := net.ParseCIDR(c); err == nil {
			privateNets = append(privateNets, n)
		}
	}
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	for _, n := range privateNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// resolveAndCheck 解析 host，并确保其所有 IP 均非内网/回环地址
func resolveAndCheck(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		if !allowPrivate.Load() && isBlockedIP(ip) {
			return nil, fmt.Errorf("%s", locales.Get("httpx.privateHost", map[string]any{"host": host}))
		}
		return []net.IP{ip}, nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("%s", locales.Get("httpx.noIp", map[string]any{"host": host}))
	}
	if !allowPrivate.Load() {
		for _, ip := range ips {
			if isBlockedIP(ip) {
				return nil, fmt.Errorf("%s", locales.Get("httpx.privateResolved", map[string]any{"host": host, "ip": ip}))
			}
		}
	}
	return ips, nil
}

// BlockPrivate 拒绝私网/回环地址（导出供 test 与其它包复用）
func BlockPrivate(rawURL string) error {
	return blockPrivateContext(context.Background(), rawURL)
}

func blockPrivateContext(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("%s: %w", locales.Get("httpx.invalidUrlPrefix", nil), err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil
	}
	if allowPrivate.Load() {
		return nil
	}
	_, err = resolveAndCheck(ctx, u.Hostname())
	return err
}

// safeDialContext 拨号前校验目标 IP，并直接用已校验的 IP 连接，消除 DNS rebinding 的 TOCTOU
func safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 15 * time.Second}
	if proxyURL != nil {
		// 走代理时拨号目标是代理本身（常为 127.0.0.1），这一层无从校验目标
		// 目标校验在 RoundTrip 层做（guardTransport），与是否配了代理无关
		return d.DialContext(ctx, network, addr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ips, err := resolveAndCheck(ctx, host)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, ip := range ips {
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%s", locales.Get("httpx.noAddress", map[string]any{"host": host}))
	}
	return nil, lastErr
}
