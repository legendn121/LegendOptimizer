package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ---- DNS

type DNSProvider struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Note string   `json:"note"`
	V4   []string `json:"v4"`
	V6   []string `json:"v6"`
}

var dnsProviders = []DNSProvider{
	{"cloudflare", "Cloudflare", "Cloudflare public DNS. 1.1.1.1", []string{"1.1.1.1", "1.0.0.1"}, []string{"2606:4700:4700::1111", "2606:4700:4700::1001"}},
	{"google", "Google", "Google Public DNS. 8.8.8.8", []string{"8.8.8.8", "8.8.4.4"}, []string{"2001:4860:4860::8888", "2001:4860:4860::8844"}},
	{"quad9", "Quad9", "Blocks known malware sites. 9.9.9.9", []string{"9.9.9.9", "149.112.112.112"}, []string{"2620:fe::fe", "2620:fe::9"}},
	{"cloudflare-security", "Cloudflare Security", "Cloudflare plus malware blocking. 1.1.1.2", []string{"1.1.1.2", "1.0.0.2"}, []string{"2606:4700:4700::1112", "2606:4700:4700::1002"}},
	{"adguard", "AdGuard", "Blocks ads and trackers for every app. 94.140.14.14", []string{"94.140.14.14", "94.140.15.15"}, []string{"2a10:50c0::ad1:ff", "2a10:50c0::ad2:ff"}},
}

func providerByID(id string) *DNSProvider {
	for i := range dnsProviders {
		if dnsProviders[i].ID == id {
			return &dnsProviders[i]
		}
	}
	return nil
}

func providerName(id string) string {
	switch id {
	case "", "auto":
		return "Automatic (from your router)"
	case "custom":
		return "Custom servers"
	case "mixed":
		return "Different on each adapter"
	}
	if p := providerByID(id); p != nil {
		return p.Name
	}
	return id
}

type NetAdapter struct {
	GUID string   `json:"guid"`
	Name string   `json:"name"`
	Desc string   `json:"desc"`
	V4   []string `json:"v4"`
	V6   []string `json:"v6"`
}

const (
	netClassKey = `SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}`
	netConnKey  = `SYSTEM\CurrentControlSet\Control\Network\{4D36E972-E325-11CE-BFC1-08002BE10318}\`
	tcpipIf     = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\`
	tcpip6If    = `SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters\Interfaces\`
)

// VPN, virtual and tunnel adapters are left alone so a VPN keeps its own DNS.
var virtualNicRe = regexp.MustCompile(`(?i)(virtual|vpn|wintun|wireguard|\btap\b|tap-|openvpn|windscribe|proton|nordlynx|mullvad|hyper-v|vmware|virtualbox|loopback|bluetooth|wan miniport|teredo|isatap|6to4|kernel debug|npcap|zerotier|tailscale|hamachi)`)

// netAdapters lists the real network cards (Ethernet and Wi-Fi) from the registry.
func netAdapters() []NetAdapter {
	var out []NetAdapter
	for _, sub := range sysx.RegSubKeys(HKLM, netClassKey) {
		p := netClassKey + `\` + sub
		guid, _ := sysx.RegGet(HKLM, p, "NetCfgInstanceId").Str()
		if guid == "" {
			continue
		}
		ch, _ := sysx.RegGet(HKLM, p, "Characteristics").DWord()
		desc, _ := sysx.RegGet(HKLM, p, "DriverDesc").Str()
		if ch&0x4 == 0 || virtualNicRe.MatchString(desc) {
			continue
		}
		name, _ := sysx.RegGet(HKLM, netConnKey+guid+`\Connection`, "Name").Str()
		if name == "" || virtualNicRe.MatchString(name) || strings.ContainsAny(name, `"`) {
			continue
		}
		v4, _ := sysx.RegGet(HKLM, tcpipIf+guid, "NameServer").Str()
		v6, _ := sysx.RegGet(HKLM, tcpip6If+guid, "NameServer").Str()
		out = append(out, NetAdapter{GUID: guid, Name: name, Desc: desc, V4: splitList(v4), V6: splitList(v6)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// currentProvider works out which DNS the real adapters use.
func currentProvider(ads []NetAdapter) string {
	if len(ads) == 0 {
		return "auto"
	}
	ids := map[string]bool{}
	for _, a := range ads {
		id := "custom"
		if len(a.V4) == 0 {
			id = "auto"
		} else {
			for _, p := range dnsProviders {
				if len(a.V4) > 0 && a.V4[0] == p.V4[0] {
					id = p.ID
				}
			}
		}
		ids[id] = true
	}
	if len(ids) == 1 {
		for id := range ids {
			return id
		}
	}
	return "mixed"
}

func (w *Worker) setDNS(provider string) (int, error) {
	var v4, v6 []string
	if provider != "auto" {
		p := providerByID(provider)
		if p == nil {
			return 0, fmt.Errorf("unknown DNS choice")
		}
		v4, v6 = p.V4, p.V6
	}
	changed := 0
	var errs []string
	for _, a := range netAdapters() {
		if strings.Join(a.V4, ",") == strings.Join(v4, ",") && strings.Join(a.V6, ",") == strings.Join(v6, ",") {
			continue
		}
		e := JEntry{Type: "dns", Name: a.GUID, Path: a.Name, Val: strings.Join(a.V4, ","), Data: strings.Join(a.V6, ",")}
		if err := w.record(e); err != nil {
			return changed, err
		}
		if err := sysx.SetDNS(a.GUID, v4, v6); err != nil {
			w.void(e)
			errs = append(errs, a.Name+": "+err.Error())
			continue
		}
		logf("DNS on %s set to %s", a.Name, providerName(provider))
		changed++
	}
	if changed > 0 {
		_ = sysx.FlushDNS()
	}
	if len(errs) > 0 {
		return changed, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return changed, nil
}

// ---- Blocked websites (hosts file)

const (
	sitesBegin  = "# >>> Legend Optimizer blocked sites. Edit them in the app."
	sitesEnd    = "# <<< Legend Optimizer blocked sites"
	sitesPrefix = "# sites: "
	maxSites    = 300
)

var siteRe = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// Blocking these would break Windows, Defender or this app, and Defender
// treats hosts entries for Microsoft servers as a threat.
var protectedSiteSuffixes = []string{
	"microsoft.com", "microsoftonline.com", "windows.com", "windows.net", "windowsupdate.com", "live.com",
	"msftncsi.com", "msftconnecttest.com", "xboxlive.com", "xbox.com", "office.com", "office.net", "skype.com",
	"msn.com", "bing.com", "akadns.net", "akamaiedge.net", "digicert.com", "anthropic.com", "claude.ai", "claude.com",
	"nvidia.com", "localhost",
}

func protectedSite(s string) bool {
	for _, p := range protectedSiteSuffixes {
		if s == p || strings.HasSuffix(s, "."+p) {
			return true
		}
	}
	return false
}

// cleanSites turns what was typed into plain host names, dropping anything
// that is not a valid name or that must not be blocked.
func cleanSites(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range in {
		s := strings.ToLower(strings.TrimSpace(raw))
		s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
		if i := strings.IndexAny(s, "/?#:"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSuffix(strings.TrimPrefix(s, "www."), ".")
		if s == "" || !siteRe.MatchString(s) || protectedSite(s) || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= maxSites {
			break
		}
	}
	sort.Strings(out)
	return out
}

func rejectedSites(in []string) []string {
	var out []string
	for _, raw := range in {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" {
			continue
		}
		if len(cleanSites([]string{s})) == 0 {
			out = append(out, raw)
		}
	}
	return out
}

// parseSitesBlock reads the block this app keeps in the hosts file.
func parseSitesBlock(hosts string) []string {
	lines := strings.Split(strings.ReplaceAll(hosts, "\r\n", "\n"), "\n")
	in := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case t == sitesBegin:
			in = true
		case t == sitesEnd:
			in = false
		case in && strings.HasPrefix(t, sitesPrefix):
			return cleanSites(strings.Fields(strings.TrimPrefix(t, sitesPrefix)))
		}
	}
	return nil
}

// replaceSitesBlock removes the app's block and adds the new one at the end.
// Everything else in the file is kept exactly as it was.
func replaceSitesBlock(hosts string, sites []string) string {
	norm := strings.ReplaceAll(hosts, "\r\n", "\n")
	var keep []string
	in := false
	for _, l := range strings.Split(norm, "\n") {
		t := strings.TrimSpace(l)
		if t == sitesBegin {
			in = true
			continue
		}
		if t == sitesEnd {
			in = false
			continue
		}
		if !in {
			keep = append(keep, l)
		}
	}
	for len(keep) > 0 && strings.TrimSpace(keep[len(keep)-1]) == "" {
		keep = keep[:len(keep)-1]
	}
	if len(sites) > 0 {
		keep = append(keep, "", sitesBegin, sitesPrefix+strings.Join(sites, " "))
		for _, s := range sites {
			keep = append(keep, "0.0.0.0 "+s, "0.0.0.0 www."+s)
		}
		keep = append(keep, sitesEnd)
	}
	return strings.Join(keep, "\r\n") + "\r\n"
}

func writeSitesBlock(sites []string) error {
	cur, err := sysx.HostsRead()
	if err != nil {
		return err
	}
	if err := sysx.HostsWrite(replaceSitesBlock(cur, cleanSites(sites))); err != nil {
		return err
	}
	_ = sysx.FlushDNS()
	return nil
}

func currentSites() ([]string, bool) {
	h, err := sysx.HostsRead()
	if err != nil {
		return nil, false
	}
	return parseSitesBlock(h), true
}

func sameSites(a, b []string) bool {
	return strings.Join(cleanSites(a), " ") == strings.Join(cleanSites(b), " ")
}

func siteCount(n int) string {
	if n == 1 {
		return "1 site"
	}
	return fmt.Sprintf("%d sites", n)
}

func (w *Worker) setSites(sites []string) (bool, error) {
	cur, ok := currentSites()
	if !ok {
		return false, fmt.Errorf("could not read the hosts file")
	}
	want := cleanSites(sites)
	if sameSites(cur, want) {
		return false, nil
	}
	e := JEntry{Type: "hosts", Name: "sites", Val: strings.Join(cur, ",")}
	if err := w.record(e); err != nil {
		return false, err
	}
	if err := writeSitesBlock(want); err != nil {
		w.void(e)
		return false, err
	}
	logf("Blocked sites list set to %d sites", len(want))
	return true, nil
}

// NetworkInfo is what the Network section of the Tools page shows.
type NetworkInfo struct {
	Adapters  []NetAdapter  `json:"adapters"`
	Provider  string        `json:"provider"`
	Providers []DNSProvider `json:"providers"`
	Sites     []string      `json:"sites"`
	HostsOK   bool          `json:"hostsOk"`
}

func readNetwork() *NetworkInfo {
	ads := netAdapters()
	if ads == nil {
		ads = []NetAdapter{}
	}
	sites, ok := currentSites()
	if sites == nil {
		sites = []string{}
	}
	return &NetworkInfo{Adapters: ads, Provider: currentProvider(ads), Providers: dnsProviders, Sites: sites, HostsOK: ok}
}
