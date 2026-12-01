// Package fetch reads web pages of suppliers as text, refusing any address inside private networks.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// Limits of one page.
const (
	pageTimeout  = 12 * time.Second
	maxPageBytes = 2 << 20
	maxRedirects = 3
	maxTextRunes = 30000
)

// ErrForbiddenAddress is a page whose host resolves to a private, loopback or otherwise internal address.
var ErrForbiddenAddress = errors.New("fetch: the address is not public")

// ErrNotHTML is a page that is not an HTML document.
var ErrNotHTML = errors.New("fetch: not an HTML page")

// Fetcher reads pages. It is safe for concurrent use.
type Fetcher struct {
	client *http.Client
	// allowed decides whether an address may be dialled; tests replace it.
	allowed func(netip.Addr) bool
	// port decides whether a port may be dialled; tests replace it.
	port func(string) bool
}

// New returns a fetcher that dials public addresses on ports 80 and 443 only.
func New() *Fetcher {
	f := &Fetcher{allowed: public, port: webPort}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		// The address is checked after resolving and the connection goes to that very address, so a DNS answer cannot change between the check and the dial.
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if !f.port(port) {
				return nil, ErrForbiddenAddress
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if !f.allowed(ip.Unmap()) {
					return nil, ErrForbiddenAddress
				}
			}
			if len(ips) == 0 {
				return nil, ErrForbiddenAddress
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].Unmap().String(), port))
		},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		MaxIdleConnsPerHost:   2,
	}
	f.client = &http.Client{
		Timeout:   pageTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("fetch: too many redirects")
			}
			return f.checkURL(req.URL)
		},
	}
	return f
}

// public reports whether an address belongs to the public internet.
func public(a netip.Addr) bool {
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified() || a.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// reserved are ranges that are not private in the netip sense but are still not the public internet.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("::/96"),
}

func webPort(p string) bool { return p == "80" || p == "443" }

func (f *Fetcher) checkURL(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return ErrForbiddenAddress
	}
	if p := u.Port(); p != "" && !f.port(p) {
		return ErrForbiddenAddress
	}
	return nil
}

// Page is the text of a page and the links it has to other sites.
type Page struct {
	URL  string
	Text string
}

// Text reads the page at rawURL and returns its visible text, links to other sites written next to their anchor text.
func (f *Fetcher) Text(ctx context.Context, rawURL string) (Page, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return Page{}, fmt.Errorf("fetch: %w", err)
	}
	if err := f.checkURL(u); err != nil {
		return Page{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; SupplierSearch/1.0)")
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Accept-Language", "ru")
	resp, err := f.client.Do(req)
	if err != nil {
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		return Page{}, fmt.Errorf("fetch %s: %w", u.Hostname(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("fetch %s: HTTP %d", u.Hostname(), resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "" && !strings.Contains(ct, "html") {
		return Page{}, ErrNotHTML
	}
	body, err := charset.NewReader(io.LimitReader(resp.Body, maxPageBytes), ct)
	if err != nil {
		return Page{}, fmt.Errorf("fetch %s: %w", u.Hostname(), err)
	}
	text, err := visibleText(body, resp.Request.URL)
	if err != nil {
		return Page{}, fmt.Errorf("fetch %s: %w", u.Hostname(), err)
	}
	return Page{URL: resp.Request.URL.String(), Text: text}, nil
}

// skipped are elements whose content is not visible text.
var skipped = map[string]bool{"script": true, "style": true, "noscript": true, "svg": true, "template": true, "iframe": true, "head": true}

// blocks are elements that start a new line of text.
var blocks = map[string]bool{"p": true, "div": true, "br": true, "li": true, "tr": true, "h1": true, "h2": true, "h3": true, "h4": true, "section": true, "article": true, "footer": true, "header": true, "td": true, "table": true, "ul": true}

func visibleText(r io.Reader, base *url.URL) (string, error) {
	z := html.NewTokenizer(r)
	var (
		b     strings.Builder
		skip  int
		href  string
		runes int
	)
	write := func(s string) {
		if runes >= maxTextRunes {
			return
		}
		b.WriteString(s)
		runes += len([]rune(s))
	}
	for {
		switch z.Next() {
		case html.ErrorToken:
			if errors.Is(z.Err(), io.EOF) {
				return tidy(b.String()), nil
			}
			return "", z.Err()
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if skipped[t.Data] {
				skip++
			}
			if blocks[t.Data] {
				write("\n")
			}
			if t.Data == "a" {
				href = external(t, base)
			}
		case html.EndTagToken:
			t := z.Token()
			if skipped[t.Data] && skip > 0 {
				skip--
			}
			if t.Data == "a" && href != "" {
				write(" (" + href + ") ")
				href = ""
			}
			if blocks[t.Data] {
				write("\n")
			}
		case html.TextToken:
			if skip == 0 {
				if s := strings.Join(strings.Fields(string(z.Text())), " "); s != "" {
					write(s + " ")
				}
			}
		}
	}
}

// external returns the address of a link to another site, empty for a link within the page's site.
func external(t html.Token, base *url.URL) string {
	for _, a := range t.Attr {
		if a.Key != "href" {
			continue
		}
		u, err := base.Parse(a.Val)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.EqualFold(u.Hostname(), base.Hostname()) {
			return ""
		}
		return u.Scheme + "://" + u.Host
	}
	return ""
}

func tidy(s string) string {
	var lines []string
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}
