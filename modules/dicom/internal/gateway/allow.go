package gateway

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/mulcahyio/libre-rws/platform/tlspolicy"
)

// allowRule is one allowed_aes entry: an AE title, optionally limited to an
// address or network.
type allowRule struct {
	ae     string
	prefix netip.Prefix // zero value: any address
}

func parseAllowRule(s string) (allowRule, error) {
	s = strings.TrimSpace(s)
	title, where, hasAddr := strings.Cut(s, "@")
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 16 {
		return allowRule{}, fmt.Errorf("allowed AE %q: title must be 1-16 characters", s)
	}
	r := allowRule{ae: title}
	if !hasAddr {
		return r, nil
	}
	where = strings.TrimSpace(where)
	if p, err := netip.ParsePrefix(where); err == nil {
		r.prefix = p.Masked()
		return r, nil
	}
	a, err := netip.ParseAddr(where)
	if err != nil {
		return allowRule{}, fmt.Errorf("allowed AE %q: %q is not an IP address or CIDR", s, where)
	}
	r.prefix = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
	return r, nil
}

// parseAllowRules validates a configured allow-list. Empty entries are
// skipped. It is the one parser for SetAllowedAEs and NormalizeAllowedAEs,
// so a list that a preview accepts is a list that a reload accepts.
func parseAllowRules(entries []string) ([]allowRule, error) {
	var rules []allowRule
	for _, e := range entries {
		if strings.TrimSpace(e) == "" {
			continue
		}
		r, err := parseAllowRule(e)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// NormalizeAllowedAEs validates an allow-list without applying it and
// returns the rules in the form AllowedAEs reports them. The control API
// uses it to show what a reload would put in force (DCM-SRS-088).
func NormalizeAllowedAEs(entries []string) ([]string, error) {
	rules, err := parseAllowRules(entries)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		out = append(out, r.String())
	}
	return out, nil
}

// SetAllowedAEs replaces the calling-AE allow-list at runtime. On error the
// current list is kept.
func (g *Gateway) SetAllowedAEs(entries []string) error {
	rules, err := parseAllowRules(entries)
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.allowed = rules
	g.mu.Unlock()
	return nil
}

// callingAEAllowed is the association-time check (ae.ServerConfig.AcceptCallingAE).
func (g *Gateway) callingAEAllowed(callingAE string, remote net.Addr) bool {
	g.mu.RLock()
	rules := g.allowed
	g.mu.RUnlock()
	if !permits(rules, callingAE, remote.String()) {
		g.m.rejected.Inc()
		g.audit(context.Background(), auditAssocRejected, "minor-failure", "calling_ae", callingAE, "remote", remote.String())
		return false
	}
	if err := g.tlsAllowed(callingAE, remote.String()); err != nil {
		g.m.tlsRejected.Inc()
		attrs := []any{"calling_ae", callingAE, "remote", remote.String(), "reason", "tls-policy", "detail", err.Error()}
		if cs := g.tlsState(remote.String()); cs != nil {
			attrs = append(attrs, tlspolicy.Attrs(*cs)...)
		}
		g.audit(context.Background(), auditAssocRejected, "minor-failure", attrs...)
		return false
	}
	return true
}

// permits is the allow-list decision: an empty list lets every calling AE
// in; otherwise one rule must name the AE title and, when it has an address
// part, contain the peer's address. remote is "IP:port".
func permits(rules []allowRule, callingAE, remote string) bool {
	if len(rules) == 0 {
		return true
	}
	var addr netip.Addr
	if ap, err := netip.ParseAddrPort(remote); err == nil {
		addr = ap.Addr().Unmap()
	}
	for _, r := range rules {
		if r.ae != callingAE {
			continue
		}
		if !r.prefix.IsValid() || (addr.IsValid() && r.prefix.Contains(addr)) {
			return true
		}
	}
	return false
}

// AllowListPermits says whether an allow-list given in configuration form
// would let callingAE connect from remote ("IP:port"). It uses the decision
// of the association-time check, so a plan can tell which recently active
// peers a new list would refuse (DCM-SRS-095).
func AllowListPermits(entries []string, callingAE, remote string) (bool, error) {
	rules, err := parseAllowRules(entries)
	if err != nil {
		return false, err
	}
	return permits(rules, callingAE, remote), nil
}

// String gives the rule in configuration form ("AE", "AE@IP" or "AE@CIDR").
func (r allowRule) String() string {
	if !r.prefix.IsValid() {
		return r.ae
	}
	if r.prefix.IsSingleIP() {
		return r.ae + "@" + r.prefix.Addr().String()
	}
	return r.ae + "@" + r.prefix.String()
}

// AllowedAEs returns the calling-AE allow-list that is in force now, in
// configuration form. enforced is false when the list is empty (any calling
// AE may associate). When the configured list was invalid at start the node
// refuses every association: rules is then empty and enforced is true.
func (g *Gateway) AllowedAEs() (rules []string, enforced bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	for _, r := range g.allowed {
		if r.ae != "" {
			rules = append(rules, r.String())
		}
	}
	return rules, len(g.allowed) > 0
}
