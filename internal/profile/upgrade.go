package profile

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// savedByV2 reports whether the stored JSON predates the named links
// (R59). Every V3 save writes the "linkedIn" key, even when it is empty,
// so its absence marks a V2 profile. That is what makes the upgrade
// idempotent: it runs on every read of a V2 profile with the same result,
// and never again once the profile has been saved.
func savedByV2(data string) bool {
	var probe struct {
		LinkedIn *string `json:"linkedIn"`
	}
	return json.Unmarshal([]byte(data), &probe) == nil && probe.LinkedIn == nil
}

// websiteLabel matches the labels V2 users gave a personal site: any
// label naming a portfolio, website or homepage, or a bare "site".
var websiteLabel = regexp.MustCompile(`\b(portfolio|web ?site|home ?page)\b|^(my |personal )?site$`)

// IsLinkedIn reports whether rawURL is on linkedin.com or one of its
// country subdomains.
func IsLinkedIn(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	return err == nil && linkedInHost(hostOf(u))
}

// IsGitHub reports whether rawURL is on github.com itself (not a gist or
// a github.io site, which are other links).
func IsGitHub(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	return err == nil && hostOf(u) == "github.com"
}

func hostOf(u *url.URL) string { return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") }

func linkedInHost(host string) bool {
	return host == "linkedin.com" || strings.HasSuffix(host, ".linkedin.com")
}

// upgradeLinks moves V2 links into the named fields: the first
// linkedin.com link into LinkedIn, the first github.com link into GitHub,
// and the first link labelled as a portfolio or website into Website.
// Everything else stays an other link, in order.
func upgradeLinks(p *Profile) {
	rest := make([]Link, 0, len(p.Links))
	for _, l := range p.Links {
		u, err := url.Parse(strings.TrimSpace(l.URL))
		if err != nil {
			rest = append(rest, l)
			continue
		}
		host := hostOf(u)
		label := strings.ToLower(strings.TrimSpace(l.Label))
		switch {
		case p.LinkedIn == "" && linkedInHost(host):
			p.LinkedIn = l.URL
		case p.GitHub == "" && host == "github.com":
			p.GitHub = l.URL
		case p.Website == "" && websiteLabel.MatchString(label):
			p.Website = l.URL
		default:
			rest = append(rest, l)
		}
	}
	p.Links = rest
}
