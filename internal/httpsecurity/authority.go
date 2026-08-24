package httpsecurity

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
)

type HostPolicyMode string

const (
	HostPolicyAny       HostPolicyMode = "any"
	HostPolicyAllowlist HostPolicyMode = "allowlist"
)

// HostPolicy admits only strictly canonical HTTP authorities. In allowlist
// mode, the complete canonical authority, including any port, must match.
type HostPolicy struct {
	mode    HostPolicyMode
	allowed map[string]struct{}
}

// RequestAuthority is the verified external browser boundary for a request.
// Host never contains brackets or a port; Authority and Origin are canonical.
type RequestAuthority struct {
	ClientIP        net.IP
	Scheme          string
	Host            string
	Port            string
	Authority       string
	Origin          string
	ViaTrustedProxy bool
}

func NewHostPolicy(mode HostPolicyMode, allowed []string) (*HostPolicy, error) {
	policy := &HostPolicy{mode: mode}
	switch mode {
	case HostPolicyAny:
		if len(allowed) != 0 {
			return nil, ErrInvalidHostPolicy
		}
	case HostPolicyAllowlist:
		if len(allowed) == 0 {
			return nil, ErrInvalidHostPolicy
		}
		policy.allowed = make(map[string]struct{}, len(allowed))
		for _, value := range allowed {
			host, port, authority, err := canonicalAuthority(value, "")
			if err != nil || host == "" || authority != value {
				return nil, ErrInvalidHostPolicy
			}
			_ = port
			if _, duplicate := policy.allowed[authority]; duplicate {
				return nil, ErrInvalidHostPolicy
			}
			policy.allowed[authority] = struct{}{}
		}
	default:
		return nil, ErrInvalidHostPolicy
	}
	return policy, nil
}

func (p *HostPolicy) Mode() HostPolicyMode {
	if p == nil {
		return ""
	}
	return p.mode
}

func (p *HostPolicy) AllowedAuthorities() []string {
	if p == nil || len(p.allowed) == 0 {
		return nil
	}
	result := make([]string, 0, len(p.allowed))
	for authority := range p.allowed {
		result = append(result, authority)
	}
	return result
}

// Evaluate derives a canonical external authority from the listener/proxy
// result and r.Host. Forwarded host headers are deliberately never consulted.
func (p *HostPolicy) Evaluate(r *http.Request, client ClientInfo) (RequestAuthority, error) {
	if p == nil || r == nil || client.ClientIP == nil || (client.Scheme != "http" && client.Scheme != "https") {
		return RequestAuthority{}, ErrInvalidAuthority
	}
	host, port, authority, err := canonicalAuthority(r.Host, client.Scheme)
	if err != nil {
		return RequestAuthority{}, err
	}
	if p.mode == HostPolicyAllowlist {
		if _, allowed := p.allowed[authority]; !allowed {
			return RequestAuthority{}, ErrHostNotAllowed
		}
	} else if p.mode != HostPolicyAny {
		return RequestAuthority{}, ErrInvalidHostPolicy
	}
	return RequestAuthority{
		ClientIP: append(net.IP(nil), client.ClientIP...), Scheme: client.Scheme,
		Host: host, Port: port, Authority: authority, Origin: client.Scheme + "://" + authority,
		ViaTrustedProxy: client.ViaTrustedProxy,
	}, nil
}

// CanonicalOrigin returns an exact canonical HTTP or HTTPS origin.
func CanonicalOrigin(raw string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || containsControl(raw) || !isASCII(raw) {
		return "", ErrInvalidAuthority
	}
	scheme, authority, found := strings.Cut(raw, "://")
	if !found || (scheme != "http" && scheme != "https") || authority == "" || strings.ContainsAny(authority, "/?#\\") {
		return "", ErrInvalidAuthority
	}
	_, _, canonical, err := canonicalAuthority(authority, scheme)
	if err != nil || canonical != authority {
		return "", ErrInvalidAuthority
	}
	return scheme + "://" + canonical, nil
}

func canonicalAuthority(raw, scheme string) (string, string, string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || containsControl(raw) || !isASCII(raw) || strings.ContainsAny(raw, "@/?#\\") {
		return "", "", "", ErrInvalidAuthority
	}
	var host, port string
	if strings.HasPrefix(raw, "[") {
		closing := strings.IndexByte(raw, ']')
		if closing < 2 {
			return "", "", "", ErrInvalidAuthority
		}
		host = raw[1:closing]
		remainder := raw[closing+1:]
		if remainder != "" {
			if remainder[0] != ':' || len(remainder) == 1 {
				return "", "", "", ErrInvalidAuthority
			}
			port = remainder[1:]
		}
		ip := net.ParseIP(host)
		if ip == nil || !strings.Contains(host, ":") || ip.String() != host {
			return "", "", "", ErrInvalidAuthority
		}
	} else {
		if strings.Count(raw, ":") > 1 {
			return "", "", "", ErrInvalidAuthority
		}
		host = raw
		if before, after, found := strings.Cut(raw, ":"); found {
			host, port = before, after
			if host == "" || port == "" {
				return "", "", "", ErrInvalidAuthority
			}
		}
		if strings.HasSuffix(host, ".") || !canonicalDNSOrIPv4(host) {
			return "", "", "", ErrInvalidAuthority
		}
	}
	if port != "" {
		if !validPort(port) || scheme == "http" && port == "80" || scheme == "https" && port == "443" {
			return "", "", "", ErrInvalidAuthority
		}
	}
	authority := host
	if strings.Contains(host, ":") {
		authority = "[" + host + "]"
	}
	if port != "" {
		authority += ":" + port
	}
	return host, port, authority, nil
}

func canonicalDNSOrIPv4(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.IndexFunc(host, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }) == -1 {
		ip := net.ParseIP(host)
		return ip != nil && ip.To4() != nil && ip.String() == host
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
				continue
			}
			return false
		}
	}
	return true
}

func validPort(port string) bool {
	value, err := strconv.Atoi(port)
	return err == nil && value >= 1 && value <= 65535 && strconv.Itoa(value) == port
}

func (a RequestAuthority) String() string {
	return fmt.Sprintf("%s://%s", a.Scheme, a.Authority)
}
