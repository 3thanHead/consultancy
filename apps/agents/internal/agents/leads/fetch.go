package leads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/temoto/robotstxt"
)

const (
	maxPageBytes   = 1 << 20 // 1 MiB of HTML is plenty for a company page
	maxRobotsBytes = 256 << 10
	maxRedirects   = 3
)

// ErrBlocked means the site's robots.txt doesn't allow the agent to read
// the page.
var ErrBlocked = errors.New("robots.txt doesn't allow reading this page")

// Page is one page of a company's website, as text.
type Page struct {
	URL    string // after redirects
	Domain string // the site's host, lower case, without www.
	Text   string
}

// Fetcher reads web pages politely: it names itself, obeys robots.txt,
// follows few redirects, stops at a size and time limit, and refuses
// addresses inside our own network.
type Fetcher struct {
	client    *http.Client
	userAgent string
}

// FetcherConfig configures a Fetcher.
type FetcherConfig struct {
	UserAgent string
	Timeout   time.Duration
	// AllowPrivate lets it reach loopback and private addresses. Only tests
	// set it; in the cloud those addresses are our own services and the
	// metadata server.
	AllowPrivate bool
}

// NewFetcher returns a Fetcher.
func NewFetcher(cfg FetcherConfig) *Fetcher {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !cfg.AllowPrivate {
		dialer.Control = refusePrivate
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: cfg.Timeout,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Fetcher{
		userAgent: cfg.UserAgent,
		client: &http.Client{
			Transport: transport,
			Timeout:   cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= maxRedirects {
					return fmt.Errorf("more than %d redirects", maxRedirects)
				}
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return fmt.Errorf("redirect to a %s URL", req.URL.Scheme)
				}
				return nil
			},
		},
	}
}

// Homepage reads the homepage of the site at website: only its root page
// ("/"), whatever path website has.
func (f *Fetcher) Homepage(ctx context.Context, website string) (Page, error) {
	root, err := homepageURL(website)
	if err != nil {
		return Page{}, err
	}
	return f.read(ctx, root)
}

// Read reads one page, such as a company's about or services page.
func (f *Fetcher) Read(ctx context.Context, address string) (Page, error) {
	u, err := pageURL(address)
	if err != nil {
		return Page{}, err
	}
	return f.read(ctx, u)
}

func (f *Fetcher) read(ctx context.Context, u *url.URL) (Page, error) {
	if err := f.allowed(ctx, u); err != nil {
		return Page{}, err
	}
	res, err := f.get(ctx, u.String(), "text/html")
	if err != nil {
		return Page{}, fmt.Errorf("couldn't reach the site: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("the page answered %d", res.StatusCode)
	}
	if mt, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); mt != "text/html" && mt != "application/xhtml+xml" {
		return Page{}, fmt.Errorf("the page isn't HTML (%s)", mt)
	}
	text, err := ExtractText(io.LimitReader(res.Body, maxPageBytes))
	if err != nil {
		return Page{}, fmt.Errorf("read the page: %w", err)
	}
	return Page{URL: res.Request.URL.String(), Domain: domainOf(res.Request.URL), Text: text}, nil
}

// allowed checks the site's robots.txt for page. As search engines do, a missing
// robots.txt (4xx) allows everything, and a server error (5xx) allows
// nothing. A site that can't be reached at all is reported as that.
func (f *Fetcher) allowed(ctx context.Context, page *url.URL) error {
	robotsURL := url.URL{Scheme: page.Scheme, Host: page.Host, Path: "/robots.txt"}
	res, err := f.get(ctx, robotsURL.String(), "text/plain")
	if err != nil {
		return fmt.Errorf("couldn't reach the site: %w", err)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxRobotsBytes))
	res.Body.Close()
	if err != nil {
		return fmt.Errorf("read robots.txt: %w", err)
	}
	robots, err := robotstxt.FromStatusAndBytes(res.StatusCode, body)
	if err != nil {
		return fmt.Errorf("read robots.txt: %w", err)
	}
	if !robots.TestAgent(page.EscapedPath(), f.userAgent) {
		return ErrBlocked
	}
	return nil
}

func (f *Fetcher) get(ctx context.Context, u, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", f.userAgent)
	req.Header.Set("Accept", accept)
	return f.client.Do(req)
}

// homepageURL turns a website as people write it (acme.com, www.acme.com/about,
// https://acme.com) into its root page.
func homepageURL(website string) (*url.URL, error) {
	u, err := pageURL(website)
	if err != nil {
		return nil, err
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/"}, nil
}

// pageURL turns an address as people write it into a page URL, adding
// https:// when it has no scheme and dropping any #fragment.
func pageURL(address string) (*url.URL, error) {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("%q isn't a website address", address)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%q isn't an http or https address", address)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%q has a user name or password in it", address)
	}
	u.Fragment, u.RawFragment = "", ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

func domainOf(u *url.URL) string {
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// refusePrivate stops connections to loopback, private, link-local (the
// cloud metadata server), unspecified and multicast addresses, after DNS, so
// a hostname that resolves to one is refused too.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return fmt.Errorf("refusing to connect to %s: not a public address", host)
	}
	return nil
}
