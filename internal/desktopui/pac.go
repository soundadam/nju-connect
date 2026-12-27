package desktopui

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// DefaultSOCKSListen is the default loopback SOCKS5 listener of nju-connect.
const DefaultSOCKSListen = "127.0.0.1:1081"

// CampusAcademicDomains lists NJU campus domains and major academic databases
// subscribed by Nanjing University Library that should route over nju-connect.
var CampusAcademicDomains = []string{
	"nju.edu.cn",
	"njulib.cn",
	"nju.org.cn",
	"cnki.net",
	"wanfangdata.com.cn",
	"cqvip.com",
	"ieeexplore.ieee.org",
	"ieee.org",
	"acm.org",
	"springer.com",
	"springerlink.com",
	"sciencedirect.com",
	"els-cdn.com",
	"elsevier.com",
	"webofscience.com",
	"clarivate.com",
	"nature.com",
	"jstor.org",
	"aps.org",
	"aip.org",
	"iop.org",
	"wiley.com",
	"oup.com",
	"cambridge.org",
	"taylorfrancis.com",
	"tandfonline.com",
	"acs.org",
	"rsc.org",
	"science.org",
}

// CampusCIDRRule describes an IPv4 CIDR block routed over nju-connect.
type CampusCIDRRule struct {
	CIDR    string
	Network string
	Mask    string
	Prefix  netip.Prefix
}

// DirectGatewayHosts lists NJU VPN gateway hosts that must always bypass the
// local SOCKS5 proxy to avoid OAuth/handshake routing loops.
var DirectGatewayHosts = []string{
	"vpn.nju.edu.cn",
	"ztna.nju.edu.cn",
}

// CampusIPv4Blocks lists the authoritative NJU CERNET and campus IPv4 ranges,
// aligned with integrations/sing-box/campus.json and docs/ecosystem.md.
// RFC1918 172.16.0.0/12 is intentionally excluded so Docker/WSL2 bridges never conflict.
var CampusIPv4Blocks = []CampusCIDRRule{
	mustCIDR("58.192.32.0/20", "58.192.32.0", "255.255.240.0"),
	mustCIDR("58.192.48.0/21", "58.192.48.0", "255.255.248.0"),
	mustCIDR("58.193.224.0/19", "58.193.224.0", "255.255.224.0"),
	mustCIDR("114.212.0.0/16", "114.212.0.0", "255.255.0.0"),
	mustCIDR("180.209.0.0/20", "180.209.0.0", "255.255.240.0"),
	mustCIDR("202.119.32.0/19", "202.119.32.0", "255.255.224.0"),
	mustCIDR("202.127.247.0/24", "202.127.247.0", "255.255.255.0"),
	mustCIDR("210.28.128.0/20", "210.28.128.0", "255.255.240.0"),
	mustCIDR("210.29.240.0/20", "210.29.240.0", "255.255.240.0"),
	mustCIDR("219.219.112.0/20", "219.219.112.0", "255.255.240.0"),
}

func mustCIDR(cidr, network, mask string) CampusCIDRRule {
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		panic(err)
	}
	return CampusCIDRRule{
		CIDR:    cidr,
		Network: network,
		Mask:    mask,
		Prefix:  prefix,
	}
}

// NormalizeSOCKSListen validates host:port and falls back to 127.0.0.1:1081.
// Strict validation also guarantees zero script/config injection into PAC or snippets.
func NormalizeSOCKSListen(endpoint string) (host string, port int, normalized string) {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed != "" {
		h, pStr, err := net.SplitHostPort(trimmed)
		if err == nil && h != "" {
			if p, pErr := strconv.Atoi(pStr); pErr == nil && p > 0 && p <= 65535 && isSafeHostToken(h) {
				return h, p, net.JoinHostPort(h, strconv.Itoa(p))
			}
		}
	}
	return "127.0.0.1", 1081, DefaultSOCKSListen
}

func isSafeHostToken(h string) bool {
	for _, r := range h {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '.', r == '-', r == ':':
		default:
			return false
		}
	}
	return true
}

// ShouldProxyCampusHost reports whether host matches NJU campus/academic domains
// or NJU IPv4 blocks. Loopback addresses always stay DIRECT.
func ShouldProxyCampusHost(rawHost string) bool {
	host := strings.TrimSpace(rawHost)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || host == "localhost" {
		return false
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.IsLoopback() {
			return false
		}
		if ip.Is4() {
			for _, block := range CampusIPv4Blocks {
				if block.Prefix.Contains(ip) {
					return true
				}
			}
		}
		return false
	}

	for _, direct := range DirectGatewayHosts {
		if host == strings.ToLower(direct) {
			return false
		}
	}

	for _, domain := range CampusAcademicDomains {
		d := strings.ToLower(domain)
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// EvaluatePACTarget evaluates the exact PAC return string for rawHost.
func EvaluatePACTarget(rawHost, socksListen string) string {
	_, _, endpoint := NormalizeSOCKSListen(socksListen)
	if ShouldProxyCampusHost(rawHost) {
		return fmt.Sprintf("SOCKS5 %s; SOCKS %s; DIRECT", endpoint, endpoint)
	}
	return "DIRECT"
}

// GeneratePAC builds a zero-DNS-stall Proxy Auto-Configuration script routing
// NJU campus subnets and academic databases through nju-connect's SOCKS5 listener.
func GeneratePAC(socksListen string) string {
	_, _, endpoint := NormalizeSOCKSListen(socksListen)
	var b strings.Builder
	b.WriteString("// nju-connect Campus & Academic Auto-PAC\n")
	b.WriteString("// Routes NJU campus subnets and subscribed academic databases via SOCKS5;\n")
	b.WriteString("// all other traffic goes DIRECT without DNS stalls.\n\n")
	fmt.Fprintf(&b, "var NJU_PROXY = \"SOCKS5 %s; SOCKS %s; DIRECT\";\n", endpoint, endpoint)
	b.WriteString("var DIRECT_HOSTS = {\n")
	for i, host := range DirectGatewayHosts {
		sep := ","
		if i == len(DirectGatewayHosts)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "  %q: true%s\n", strings.ToLower(host), sep)
	}
	b.WriteString("};\n")
	b.WriteString("var CAMPUS_DOMAINS = [\n")
	for i, domain := range CampusAcademicDomains {
		sep := ","
		if i == len(CampusAcademicDomains)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "  %q%s\n", strings.ToLower(domain), sep)
	}
	b.WriteString("];\n\n")
	b.WriteString("function isIPv4Literal(h) {\n")
	b.WriteString("  var parts = h.split(\".\");\n")
	b.WriteString("  if (parts.length !== 4) return false;\n")
	b.WriteString("  for (var i = 0; i < 4; i++) {\n")
	b.WriteString("    if (!/^\\d+$/.test(parts[i])) return false;\n")
	b.WriteString("    var n = parseInt(parts[i], 10);\n")
	b.WriteString("    if (n < 0 || n > 255) return false;\n")
	b.WriteString("  }\n")
	b.WriteString("  return true;\n")
	b.WriteString("}\n\n")
	b.WriteString("function FindProxyForURL(url, host) {\n")
	b.WriteString("  if (!host) return \"DIRECT\";\n")
	b.WriteString("  var h = host.toLowerCase();\n")
	b.WriteString("  if (h.charAt(h.length - 1) === \".\") h = h.slice(0, -1);\n")
	b.WriteString("  if (h === \"localhost\" || h === \"127.0.0.1\" || h === \"::1\" || DIRECT_HOSTS[h]) {\n")
	b.WriteString("    return \"DIRECT\";\n")
	b.WriteString("  }\n")
	b.WriteString("  for (var i = 0; i < CAMPUS_DOMAINS.length; i++) {\n")
	b.WriteString("    var d = CAMPUS_DOMAINS[i];\n")
	b.WriteString("    if (h === d || (h.length > d.length && h.slice(h.length - d.length - 1) === \".\" + d)) {\n")
	b.WriteString("      return NJU_PROXY;\n")
	b.WriteString("    }\n")
	b.WriteString("  }\n")
	b.WriteString("  if (isIPv4Literal(h)) {\n")
	b.WriteString("    if (isInNet(h, \"127.0.0.0\", \"255.0.0.0\")) return \"DIRECT\";\n")
	for _, block := range CampusIPv4Blocks {
		fmt.Fprintf(&b, "    if (isInNet(h, %q, %q)) return NJU_PROXY;\n", block.Network, block.Mask)
	}
	b.WriteString("  }\n")
	b.WriteString("  return \"DIRECT\";\n")
	b.WriteString("}\n")
	return b.String()
}

// EcosystemSnippets bundles ready-to-copy client integration configs using
// the live SOCKS5 listener and loopback PAC URL.
type EcosystemSnippets struct {
	PACURL      string `json:"pac_url"`
	SOCKSListen string `json:"socks_listen"`
	SingBox     string `json:"singbox"`
	Mihomo      string `json:"mihomo"`
}

// GenerateEcosystemSnippets renders copy-pasteable configurations for the active endpoint.
// The gateway hosts and the aTrust tunnel port go direct before any campus rule:
// under a TUN the VPN's own traffic would otherwise loop back into its SOCKS5 port.
func GenerateEcosystemSnippets(socksListen, pacURL string) EcosystemSnippets {
	host, port, endpoint := NormalizeSOCKSListen(socksListen)
	if pacURL == "" {
		pacURL = "http://127.0.0.1:0/proxy.pac"
	}

	var singboxCIDRs strings.Builder
	var mihomoCIDRs strings.Builder
	for i, block := range CampusIPv4Blocks {
		if i > 0 {
			singboxCIDRs.WriteString(",\n")
			mihomoCIDRs.WriteByte('\n')
		}
		fmt.Fprintf(&singboxCIDRs, "          %q", block.CIDR)
		fmt.Fprintf(&mihomoCIDRs, "  - AND,((NETWORK,TCP),(IP-CIDR,%s,no-resolve)),nju-campus", block.CIDR)
	}

	singboxSnippet := fmt.Sprintf(`{
  "outbounds": [
    {
      "type": "socks",
      "tag": "nju-campus",
      "server": %q,
      "server_port": %d,
      "version": "5",
      "network": "tcp"
    }
  ],
  "route": {
    "rules": [
      {
        "domain": ["vpn.nju.edu.cn", "ztna.nju.edu.cn"],
        "outbound": "direct"
      },
      {
        "network": "tcp",
        "port": 441,
        "ip_cidr": ["219.219.112.0/20"],
        "outbound": "direct"
      },
      {
        "network": "tcp",
        "domain_suffix": [
          "nju.edu.cn",
          "njulib.cn",
          "cnki.net",
          "ieeexplore.ieee.org",
          "acm.org",
          "springer.com",
          "sciencedirect.com",
          "els-cdn.com",
          "webofscience.com",
          "nature.com"
        ],
        "outbound": "nju-campus"
      },
      {
        "network": "tcp",
        "ip_cidr": [
%s
        ],
        "outbound": "nju-campus"
      }
    ]
  }
}`, host, port, singboxCIDRs.String())

	mihomoSnippet := fmt.Sprintf(`proxies:
  - name: nju-campus
    type: socks5
    server: %s
    port: %d
    udp: false

rules:
  - DOMAIN,vpn.nju.edu.cn,DIRECT
  - DOMAIN,ztna.nju.edu.cn,DIRECT
  - AND,((NETWORK,TCP),(DST-PORT,441),(IP-CIDR,219.219.112.0/20,no-resolve)),DIRECT
  - DOMAIN-SUFFIX,nju.edu.cn,nju-campus
  - DOMAIN-SUFFIX,njulib.cn,nju-campus
  - DOMAIN-SUFFIX,cnki.net,nju-campus
  - DOMAIN-SUFFIX,ieeexplore.ieee.org,nju-campus
  - DOMAIN-SUFFIX,acm.org,nju-campus
  - DOMAIN-SUFFIX,springer.com,nju-campus
  - DOMAIN-SUFFIX,sciencedirect.com,nju-campus
  - DOMAIN-SUFFIX,els-cdn.com,nju-campus
  - DOMAIN-SUFFIX,webofscience.com,nju-campus
  - DOMAIN-SUFFIX,nature.com,nju-campus
%s`, host, port, mihomoCIDRs.String())

	return EcosystemSnippets{
		PACURL:      pacURL,
		SOCKSListen: endpoint,
		SingBox:     singboxSnippet,
		Mihomo:      mihomoSnippet,
	}
}
