package search

import (
	"net/url"
	"regexp"
	"strings"
)

// A web search for "dentists in Columbus, OH" answers mostly with
// directories, review sites and lists, not the dentists' own sites: two
// results in three in a trial of six searches on 2026-12-21 (#568). The
// leads agent judges a company by its own site, so a searcher sorts its
// results before the model sees them: companies' own sites are offered,
// listings are left out, and the websites a listing names are offered in
// its place.

// directories are sites that list or review other businesses, by their
// registered domain. A site on it is never offered as a company, and the
// leads agent won't read it. Add to it when runs turn up another.
var directories = map[string]bool{
	// Maps, social networks and general listings.
	"apple.com": true, "bing.com": true, "facebook.com": true, "foursquare.com": true, "google.com": true,
	"instagram.com": true, "linkedin.com": true, "mapquest.com": true, "nextdoor.com": true, "pinterest.com": true,
	"reddit.com": true, "tiktok.com": true, "twitter.com": true, "wikipedia.org": true, "x.com": true,
	"yahoo.com": true, "youtube.com": true,
	// Business directories and reviews.
	"angi.com": true, "angieslist.com": true, "bbb.org": true, "bizapedia.com": true, "buildzoom.com": true,
	"chamberofcommerce.com": true, "checkatrade.com": true, "crunchbase.com": true, "dnb.com": true,
	"freeindex.co.uk": true, "homeadvisor.com": true, "houzz.com": true, "manta.com": true, "mybuilder.com": true,
	"porch.com": true, "ratedpeople.com": true, "scoot.co.uk": true, "thomsonlocal.com": true, "thumbtack.com": true,
	"tripadvisor.com": true, "trustatrader.com": true, "trustpilot.com": true, "yell.com": true, "yellowpages.com": true,
	"yelp.com": true, "zoominfo.com": true,
	// Health care listings.
	"healthgrades.com": true, "opencare.com": true, "ratemds.com": true, "vitals.com": true, "webmd.com": true,
	"zocdoc.com": true,
	// Jobs and city guides.
	"builtin.com": true, "glassdoor.com": true, "indeed.com": true, "livability.com": true, "ziprecruiter.com": true,
	// Seen in the 2026-12-21 trial: listings, referral services and lists.
	"accountantdb.com": true, "b99.co.uk": true, "biznet-us.com": true, "bizdir24.com": true, "bristol-online.com": true,
	"chooseaccountant4u.co.uk": true, "dentalimplantcostguide.com": true, "dentispot.com": true, "docspot.com": true,
	"doctorhelps.com": true, "emergencylocalservices.com": true, "getaccountants.co.uk": true, "hubbiz.com": true,
	"locationsnear.me": true, "nationaldirectoryofdentists.com": true, "nhere.me": true, "plumbdispatch24.com": true,
	"promptloop.com": true, "rootdata.ai": true, "ukbusinessconnect.com": true,
}

// freeHosts are hosts where anyone can put up a page under a subdomain,
// which is where search spam lives. A business on one is judged by its
// page as usual, but it isn't offered from a search.
var freeHosts = []string{"web.app", "firebaseapp.com", "blogspot.com", "github.io", "netlify.app", "vercel.app", "wixsite.com"}

// IsDirectory says if domain (as webpage.Domain gives it) is a known
// directory, review site or list of businesses rather than a company's
// own site.
func IsDirectory(domain string) bool {
	return directories[registered(domain)]
}

// twoPartSuffixes are the suffixes under which a business registers a
// name of its own, in the countries we serve: "example.co.uk".
var twoPartSuffixes = map[string]bool{
	"co.uk": true, "org.uk": true, "ltd.uk": true, "plc.uk": true, "me.uk": true,
	"com.au": true, "net.au": true, "org.au": true, "co.nz": true, "co.za": true,
	"co.in": true, "com.br": true, "com.mx": true, "co.jp": true,
}

// registered is domain's registered name: "doctor.webmd.com" is
// "webmd.com", and "shop.example.co.uk" is "example.co.uk".
func registered(domain string) string {
	parts := strings.Split(strings.TrimSuffix(strings.ToLower(domain), "."), ".")
	n := 2
	if len(parts) >= 3 && twoPartSuffixes[strings.Join(parts[len(parts)-2:], ".")] {
		n = 3
	}
	if len(parts) <= n {
		return strings.Join(parts, ".")
	}
	return strings.Join(parts[len(parts)-n:], ".")
}

var (
	// listingTitle is a title that names a list rather than one business:
	// "Top 10 Dentists In Columbus", "Find Accountants Near You",
	// "Accountants in and around Bristol | listings 91-100".
	listingTitle = regexp.MustCompile(`(?i)\b(directory|listings?|near (me|you)|top \d+|\d+ best|search results|find an? |find \w+ near)\b`)
	// kindInPlace is a title that is only a kind of business and a place,
	// with no business name after it: "Dentists in Columbus, OH",
	// "Dentists - Columbus, OH".
	kindInPlace = regexp.MustCompile(`(?i)^\s*(\w+\s+){0,2}\w+s\s+(in|near|-|–)\s+[^|–—:]+$`)
	// listingText is how a list of businesses starts its text: "Plumber
	// Directory ... Browse plumbers in ID", "Columbus OH — 7 businesses listed".
	listingText = regexp.MustCompile(`(?i)\b(directory|businesses listed|browse \w+ in|compare (photos|reviews|quotes|prices))\b`)
	// listedWebsite is a business's website inside a listing's text.
	listedWebsite = regexp.MustCompile(`(?i)\bwebsite:\s*(https?://[^\s<>"'()]+)`)
)

// hit is one result of a web search, before sorting.
type hit struct {
	title, url, text string
}

// site is a company's own site found by a search: its name, domain and
// address, and a few words from the page or the listing that named it.
type site struct {
	name, domain, url, text, listedOn string
}

// sortHits keeps the hits that are companies' own sites, adds the websites
// that the listings among them name, and counts the listings left out.
// Each domain appears once, own sites come first, and there are at most
// max sites.
func sortHits(hits []hit, max int) (sites []site, listings int) {
	seen := map[string]bool{}
	add := func(s site) {
		if seen[s.domain] || IsDirectory(s.domain) || onFreeHost(s.domain) {
			return
		}
		seen[s.domain] = true
		sites = append(sites, s)
	}
	var listed []site
	for _, h := range hits {
		addr, domain, ok := siteDomain(h.url)
		if !ok {
			continue
		}
		if names := listedWebsite.FindAllStringSubmatch(h.text, -1); IsDirectory(domain) || isListing(h, len(names)) {
			listings++
			for _, m := range names {
				if a, d, ok := siteDomain(strings.TrimRight(m[1], ".,;")); ok {
					listed = append(listed, site{name: d, domain: d, url: homepage(a), listedOn: domain})
				}
			}
			continue
		}
		add(site{name: strings.TrimSpace(h.title), domain: domain, url: addr, text: h.text})
	}
	for _, s := range listed {
		add(s)
	}
	if len(sites) > max {
		sites = sites[:max]
	}
	return sites, listings
}

// isListing says if a hit that isn't on a known directory is still a list
// of businesses: by its title, how its text starts, or by naming more than
// one website.
func isListing(h hit, websites int) bool {
	start := []rune(h.text)
	if len(start) > 200 {
		start = start[:200]
	}
	return websites > 1 || listingTitle.MatchString(h.title) || kindInPlace.MatchString(h.title) || listingText.MatchString(string(start))
}

func onFreeHost(domain string) bool {
	for _, h := range freeHosts {
		if strings.HasSuffix(domain, "."+h) {
			return true
		}
	}
	return false
}

// homepage is the root of a site, for a website named in a listing: the
// listing may link a deep page ("/our-location/"), and the agent starts
// at the homepage.
func homepage(addr string) string {
	u, err := url.Parse(addr)
	if err != nil {
		return addr
	}
	return u.Scheme + "://" + u.Host + "/"
}
