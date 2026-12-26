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

// CampusIPv4Blocks lists NJU CERNET and campus intranet IPv4 ranges.
var CampusIPv4Blocks = []CampusCIDRRule{
	mustCIDR("114.212.0.0/16", "114.212.0.0", "255.255.0.0"),
	mustCIDR("210.28.0.0/16", "210.28.0.0", "255.255.0.0"),
	mustCIDR("219.219.112.0/20", "219.219.112.0", "255.255.240.0"),
	mustCIDR("172.16.0.0/12", "172.16.0.0", "255.240.0.0"),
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
	b.WriteString("  if (h === \"localhost\" || h === \"127.0.0.1\" || h === \"::1\") {\n")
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
	PACURL       string `json:"pac_url"`
	SOCKSListen  string `json:"socks_listen"`
	PAC          string `json:"pac"`
	SwitchyOmega string `json:"switchyomega"`
	SingBox      string `json:"singbox"`
	Mihomo       string `json:"mihomo"`
	SSH          string `json:"ssh"`
	Terminal     string `json:"terminal"`
}

// GenerateEcosystemSnippets renders copy-pasteable configurations for the active endpoint.
func GenerateEcosystemSnippets(socksListen, pacURL string) EcosystemSnippets {
	host, port, endpoint := NormalizeSOCKSListen(socksListen)
	if pacURL == "" {
		pacURL = "http://127.0.0.1:0/proxy.pac"
	}

	pacSnippet := fmt.Sprintf(`# Automatic PAC URL (Windows / Linux / macOS System Proxy)
%s

# Direct SOCKS5 Endpoint
socks5h://%s`, pacURL, endpoint)

	omegaSnippet := fmt.Sprintf(`# SwitchyOmega / ZeroOmega
# Option A — PAC Profile (Recommended)
PAC URL: %s

# Option B — Fixed Profile + Auto Switch Rules
Protocol: SOCKS5   Server: %s   Port: %d
Wildcard Rules:
  *.nju.edu.cn
  *.njulib.cn
  *.cnki.net
  *.ieee.org
  *.acm.org
  *.springer.com
  *.sciencedirect.com
  *.nature.com
  114.212.*
  210.28.*
  219.219.11*
  219.219.12*
  172.16.*  172.17.*  172.18.*  172.19.*`, pacURL, host, port)

	singboxSnippet := fmt.Sprintf(`{
  "outbounds": [
    {
      "type": "socks",
      "tag": "nju-campus",
      "server": %q,
      "server_port": %d,
      "version": "5"
    }
  ],
  "route": {
    "rules": [
      {
        "domain_suffix": [
          "nju.edu.cn", "njulib.cn", "cnki.net",
          "ieee.org", "acm.org", "springer.com",
          "sciencedirect.com", "webofscience.com", "nature.com"
        ],
        "ip_cidr": [
          "114.212.0.0/16", "210.28.0.0/16",
          "219.219.112.0/20", "172.16.0.0/12"
        ],
        "outbound": "nju-campus"
      }
    ]
  }
}`, host, port)

	mihomoSnippet := fmt.Sprintf(`proxies:
  - name: nju-campus
    type: socks5
    server: %s
    port: %d
    udp: false

rules:
  - DOMAIN-SUFFIX,nju.edu.cn,nju-campus
  - DOMAIN-SUFFIX,njulib.cn,nju-campus
  - DOMAIN-SUFFIX,cnki.net,nju-campus
  - DOMAIN-SUFFIX,ieee.org,nju-campus
  - DOMAIN-SUFFIX,acm.org,nju-campus
  - DOMAIN-SUFFIX,springer.com,nju-campus
  - DOMAIN-SUFFIX,sciencedirect.com,nju-campus
  - DOMAIN-SUFFIX,webofscience.com,nju-campus
  - DOMAIN-SUFFIX,nature.com,nju-campus
  - IP-CIDR,114.212.0.0/16,nju-campus,no-resolve
  - IP-CIDR,210.28.0.0/16,nju-campus,no-resolve
  - IP-CIDR,219.219.112.0/20,nju-campus,no-resolve
  - IP-CIDR,172.16.0.0/12,nju-campus,no-resolve`, host, port)

	sshSnippet := fmt.Sprintf(`# ~/.ssh/config — NJU Gulou / Xianlin GPU & eScience HPC
# Linux / macOS (BSD or OpenBSD netcat):
Host nju-gpu *.nju.edu.cn 114.212.* 210.28.* 172.16.* 172.17.* 172.18.* 172.19.*
    ProxyCommand nc -X 5 -x %s %%h %%p

# Windows OpenSSH (connect.exe bundled with Git for Windows):
Host nju-gpu-win
    HostName 114.212.81.10
    User student
    ProxyCommand "C:\Program Files\Git\mingw64\bin\connect.exe" -S %s %%h %%p`, endpoint, endpoint)

	terminalSnippet := fmt.Sprintf(`# Linux / macOS (zsh / bash) — socks5h resolves campus DNS via tunnel
export ALL_PROXY="socks5h://%s"
export HTTPS_PROXY="socks5h://%s"
export HTTP_PROXY="socks5h://%s"

# Windows PowerShell
$env:ALL_PROXY = "socks5h://%s"

# Scoped Git proxy for campus GitLab
git config --global http.https://git.nju.edu.cn.proxy "socks5h://%s"`, endpoint, endpoint, endpoint, endpoint, endpoint)

	return EcosystemSnippets{
		PACURL:       pacURL,
		SOCKSListen:  endpoint,
		PAC:          pacSnippet,
		SwitchyOmega: omegaSnippet,
		SingBox:      singboxSnippet,
		Mihomo:       mihomoSnippet,
		SSH:          sshSnippet,
		Terminal:     terminalSnippet,
	}
}
