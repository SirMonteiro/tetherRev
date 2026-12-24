package adblock

// Domains is a small, curated list kept deliberately short. TetherRev is not
// an ad-blocking product; this only prevents the optional proxy from
// forwarding obvious tracker hosts.
var Domains = map[string]bool{
	"doubleclick.net":       true,
	"googleadservices.com":  true,
	"googlesyndication.com": true,
	"google-analytics.com":  true,
	"scorecardresearch.com": true,
	"adnxs.com":             true,
	"facebook.net":          true,
	"connect.facebook.net":  true,
	"moatads.com":           true,
	"taboola.com":           true,
	"outbrain.com":          true,
	"criteo.com":            true,
	"adsrvr.org":            true,
}

// Blocked returns true for a host or any parent domain in the list.
func Blocked(host string) bool {
	for d := host; d != ""; {
		if Domains[d] {
			return true
		}
		i := -1
		for j := 0; j < len(d); j++ {
			if d[j] == '.' {
				i = j
				break
			}
		}
		if i < 0 {
			break
		}
		d = d[i+1:]
	}
	return false
}
