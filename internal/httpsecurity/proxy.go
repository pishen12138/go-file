package httpsecurity

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// TrustedProxyEvaluator derives request source information only when the
// immediate peer belongs to an explicitly configured network.
type TrustedProxyEvaluator struct {
	networks []*net.IPNet
}

// ClientInfo is the source identity derived for one HTTP request.
type ClientInfo struct {
	ClientIP        net.IP
	Scheme          string
	ViaTrustedProxy bool
}

// NewTrustedProxyEvaluator parses the complete trusted proxy allowlist. An
// empty list trusts no proxy.
func NewTrustedProxyEvaluator(cidrs []string) (*TrustedProxyEvaluator, error) {
	evaluator := &TrustedProxyEvaluator{}
	for _, value := range cidrs {
		if value == "" || strings.TrimSpace(value) != value {
			return nil, fmt.Errorf("%w: %q", ErrInvalidProxyCIDR, value)
		}
		_, network, err := net.ParseCIDR(value)
		if err != nil {
			return nil, fmt.Errorf("%w: %q", ErrInvalidProxyCIDR, value)
		}
		evaluator.networks = append(evaluator.networks, network)
	}
	return evaluator, nil
}

// IsTrusted reports whether ip is inside the explicit proxy allowlist.
func (e *TrustedProxyEvaluator) IsTrusted(ip net.IP) bool {
	for _, network := range e.networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// Evaluate supports either one RFC Forwarded element or the conventional
// X-Forwarded-For/X-Forwarded-Proto pair. Multiple header lines, comma-separated
// chains, mixed formats, malformed IPs, and unknown schemes fail closed.
// Forwarding metadata from an untrusted immediate peer is ignored completely.
func (e *TrustedProxyEvaluator) Evaluate(r *http.Request) (ClientInfo, error) {
	remoteIP, err := parseRemoteIP(r.RemoteAddr)
	if err != nil {
		return ClientInfo{}, err
	}
	info := ClientInfo{ClientIP: remoteIP, Scheme: "http"}
	if r.TLS != nil {
		info.Scheme = "https"
	}
	if !e.IsTrusted(remoteIP) {
		return info, nil
	}
	info.ViaTrustedProxy = true

	forwarded, hasForwarded := headerValuesFold(r.Header, "Forwarded")
	xff, hasXFF := headerValuesFold(r.Header, "X-Forwarded-For")
	xfp, hasXFP := headerValuesFold(r.Header, "X-Forwarded-Proto")
	if hasForwarded && (hasXFF || hasXFP) {
		return ClientInfo{}, ErrForwardedHeader
	}

	if hasForwarded {
		if len(forwarded) != 1 {
			return ClientInfo{}, ErrForwardedHeader
		}
		clientIP, scheme, err := parseForwarded(forwarded[0])
		if err != nil {
			return ClientInfo{}, err
		}
		if clientIP != nil {
			info.ClientIP = clientIP
		}
		if scheme != "" {
			info.Scheme = scheme
		}
		return info, nil
	}

	if hasXFF {
		if len(xff) != 1 || !strictHeaderValue(xff[0]) {
			return ClientInfo{}, ErrForwardedHeader
		}
		clientIP := net.ParseIP(xff[0])
		if clientIP == nil {
			return ClientInfo{}, ErrForwardedHeader
		}
		info.ClientIP = clientIP
	}
	if hasXFP {
		if len(xfp) != 1 || !strictHeaderValue(xfp[0]) || (xfp[0] != "http" && xfp[0] != "https") {
			return ClientInfo{}, ErrForwardedHeader
		}
		info.Scheme = xfp[0]
	}
	return info, nil
}

func parseRemoteIP(remoteAddr string) (net.IP, error) {
	if ip := net.ParseIP(remoteAddr); ip != nil {
		return ip, nil
	}
	host, port, err := net.SplitHostPort(remoteAddr)
	if err != nil || host == "" || port == "" {
		return nil, ErrRemoteAddress
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return nil, ErrRemoteAddress
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil, ErrRemoteAddress
	}
	return ip, nil
}

func strictHeaderValue(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && !strings.Contains(value, ",") && !containsControl(value)
}

func parseForwarded(value string) (net.IP, string, error) {
	if !strictHeaderValue(value) {
		return nil, "", ErrForwardedHeader
	}
	params := strings.Split(value, ";")
	seen := make(map[string]bool)
	var clientIP net.IP
	var scheme string
	for _, rawParam := range params {
		param := strings.TrimSpace(rawParam)
		parts := strings.SplitN(param, "=", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, "", ErrForwardedHeader
		}
		name := strings.ToLower(parts[0])
		if seen[name] || !validForwardedName(name) {
			return nil, "", ErrForwardedHeader
		}
		seen[name] = true
		decoded, err := unquoteForwardedValue(parts[1])
		if err != nil {
			return nil, "", ErrForwardedHeader
		}
		switch name {
		case "for":
			clientIP, err = parseForwardedIP(decoded)
			if err != nil {
				return nil, "", ErrForwardedHeader
			}
		case "proto":
			if decoded != "http" && decoded != "https" {
				return nil, "", ErrForwardedHeader
			}
			scheme = decoded
		}
	}
	if clientIP == nil && scheme == "" {
		return nil, "", ErrForwardedHeader
	}
	return clientIP, scheme, nil
}

func validForwardedName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return false
	}
	return true
}

func unquoteForwardedValue(value string) (string, error) {
	if value == "" {
		return "", ErrForwardedHeader
	}
	if value[0] != '"' {
		for i := 0; i < len(value); i++ {
			if !isHTTPTokenByte(value[i]) {
				return "", ErrForwardedHeader
			}
		}
		return value, nil
	}
	if len(value) < 2 || value[len(value)-1] != '"' {
		return "", ErrForwardedHeader
	}
	var decoded strings.Builder
	for i := 1; i < len(value)-1; i++ {
		c := value[i]
		if c == '\\' || c == '"' {
			return "", ErrForwardedHeader
		}
		if c < 0x20 || c == 0x7f {
			return "", ErrForwardedHeader
		}
		decoded.WriteByte(c)
	}
	if decoded.Len() == 0 {
		return "", ErrForwardedHeader
	}
	return decoded.String(), nil
}

func isHTTPTokenByte(c byte) bool {
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	default:
		return false
	}
}

func parseForwardedIP(value string) (net.IP, error) {
	if ip := net.ParseIP(value); ip != nil {
		return ip, nil
	}
	host, port, err := net.SplitHostPort(value)
	if err != nil || host == "" || port == "" {
		return nil, ErrForwardedHeader
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return nil, ErrForwardedHeader
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil, ErrForwardedHeader
	}
	return ip, nil
}
