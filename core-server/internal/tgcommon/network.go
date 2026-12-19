package tgcommon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sync"
	"time"

	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/transport"
	xproxy "golang.org/x/net/proxy"
)

// Network 表示一个会话当前的网络出口，可在运行中切换。
//
// 拨号时才读取当前 dialer，因此切换后新建/重连的连接立即走新出口。
type Network struct {
	mu     sync.RWMutex
	proxy  string
	dialer xproxy.ContextDialer
}

// Proxy 返回当前代理地址，空字符串表示直连。
func (n *Network) Proxy() string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.proxy
}

// Set 直接替换代理与拨号器。
func (n *Network) Set(proxy string, dialer xproxy.ContextDialer) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.proxy = proxy
	n.dialer = dialer
}

// ApplyFrom 把另一个 Network 的代理与拨号器复制到当前对象（原地更新）。
func (n *Network) ApplyFrom(other *Network) {
	other.mu.RLock()
	proxy, dialer := other.proxy, other.dialer
	other.mu.RUnlock()

	n.mu.Lock()
	n.proxy, n.dialer = proxy, dialer
	n.mu.Unlock()
}

// HasDialer 报告当前是否配置了代理拨号器（直连返回 false）。
func (n *Network) HasDialer() bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.dialer != nil
}

// DialContext 拨号时读取当前出口；直连时使用系统默认拨号器。
func (n *Network) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	n.mu.RLock()
	dialer := n.dialer
	n.mu.RUnlock()
	if dialer == nil {
		return (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, address)
	}
	return dialer.DialContext(ctx, network, address)
}

// Resolver 返回基于当前出口的 MTProto 解析器。
func (n *Network) Resolver() dcs.Resolver {
	return dcs.Plain(dcs.PlainOptions{
		Protocol:   transport.Abridged,
		Obfuscated: true,
		Dial:       n.DialContext,
	})
}

// CreateDialer 解析代理 URL 并创建 SOCKS5 拨号器。
func CreateDialer(proxyURL string) (xproxy.Dialer, error) {
	parsedURL, err := url.Parse(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("proxy URL parse failed: %w", err)
	}
	if parsedURL.Host == "" {
		return nil, fmt.Errorf("proxy URL host is required")
	}

	var auth *xproxy.Auth
	if parsedURL.User != nil {
		password, _ := parsedURL.User.Password()
		auth = &xproxy.Auth{
			User:     parsedURL.User.Username(),
			Password: password,
		}
	}
	return xproxy.SOCKS5("tcp", parsedURL.Host, auth, xproxy.Direct)
}

// BuildNetwork 解析代理地址（空字符串表示直连）并构造可切换 Network。
func BuildNetwork(proxyURL string) (*Network, error) {
	network := &Network{}
	if proxyURL == "" {
		return network, nil
	}
	dialer, err := CreateDialer(proxyURL)
	if err != nil {
		return nil, err
	}
	contextDialer, ok := dialer.(xproxy.ContextDialer)
	if !ok {
		return nil, errors.New("proxy does not support cancellation")
	}
	network.proxy = proxyURL
	network.dialer = contextDialer
	return network, nil
}

// NetworkRegistry 保存 sessionID -> *Network，供切换出口/查询当前代理时查找。
type NetworkRegistry struct {
	m sync.Map
}

// Store 登记某个会话的网络对象。
func (r *NetworkRegistry) Store(sessionID string, network *Network) {
	r.m.Store(sessionID, network)
}

// Load 取出某个会话的网络对象。
func (r *NetworkRegistry) Load(sessionID string) (*Network, bool) {
	value, ok := r.m.Load(sessionID)
	if !ok {
		return nil, false
	}
	network, ok := value.(*Network)
	if !ok || network == nil {
		return nil, false
	}
	return network, true
}

// Delete 移除某个会话的网络对象。
func (r *NetworkRegistry) Delete(sessionID string) {
	r.m.Delete(sessionID)
}

// Proxy 返回某个会话当前的代理地址，不存在时返回空字符串。
func (r *NetworkRegistry) Proxy(sessionID string) string {
	network, ok := r.Load(sessionID)
	if !ok {
		return ""
	}
	return network.Proxy()
}
