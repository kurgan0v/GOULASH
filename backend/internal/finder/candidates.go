package finder

import (
	"slices"
	"strings"

	"goulash/internal/apify"
	"goulash/internal/supplier"
	"goulash/internal/yandex"
)

// junkSites list nothing a buyer can use: social networks, video, consumer marketplaces and the search engines themselves.
var junkSites = []string{
	"avito.ru", "ozon.ru", "wildberries.ru", "market.yandex.ru", "megamarket.ru", "yandex.ru", "ya.ru", "dzen.ru",
	"youtube.com", "rutube.ru", "vk.com", "ok.ru", "t.me", "wa.me", "instagram.com", "facebook.com", "tiktok.com",
	"whatsapp.com", "telegram.me", "wikipedia.org", "mail.ru", "google.com", "gosuslugi.ru", "hh.ru",
	"irecommend.ru", "otzovik.com", "alibaba.com", "made-in-china.com",
}

// directorySites list many companies: they are never a supplier's own site, but their pages can be mined.
var directorySites = []string{
	"2gis.ru", "zoon.ru", "flamp.ru", "spravker.ru", "orgpage.ru", "yell.ru", "rusprofile.ru", "list-org.com",
	"checko.ru", "pulscen.ru", "tiu.ru", "satom.ru", "regtorg.ru", "optlist.ru", "agroserver.ru", "supl.biz",
	"tradedir.ru", "productcenter.ru", "bizorg.su", "promportal.su", "fis.ru", "vkupiprodai.ru", "meatinfo.ru",
	"milknet.biz", "agroru.com", "b2b-center.ru",
}

func matches(domain string, sites []string) bool {
	for _, d := range sites {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	return false
}

func isJunk(domain string) bool { return matches(domain, junkSites) }

func isNotSupplier(domain string) bool { return isJunk(domain) || matches(domain, directorySites) }

// candidate is a company that one or more sources found, before the model has read about it.
type candidate struct {
	name       string
	website    string
	domain     string
	phones     []string
	emails     []string
	address    string
	categories []string
	// inn is set only when a source states it, like the advertiser data of Yandex Maps.
	inn     string
	rating  *supplier.Rating
	sources []supplier.Source
	// pages are the texts of the supplier's own pages by URL.
	pages map[string]string
	// snippet is what the search engine said about the page it found.
	snippet string
	// found is the page the search engine found, read along with the home and contacts pages.
	found string
	// titled means the name is a page title, not a company name from a map or a directory.
	titled bool
}

// nameFor is the name of the card: the company name the model read when the candidate only has a page title.
func (c *candidate) nameFor(extracted string) string {
	if c.titled && strings.TrimSpace(extracted) != "" {
		return extracted
	}
	return cmpOr(c.name, extracted)
}

func (c *candidate) addPhone(raw string) {
	if p, ok := supplier.NormalizePhone(raw); ok && !slices.Contains(c.phones, p) {
		c.phones = append(c.phones, p)
	}
}

func (c *candidate) addEmail(raw string) {
	if e, ok := supplier.NormalizeEmail(raw); ok && !slices.Contains(c.emails, e) {
		c.emails = append(c.emails, e)
	}
}

func (c *candidate) setWebsite(raw string) {
	if c.website != "" {
		return
	}
	u, ok := supplier.NormalizeURL(raw)
	if !ok {
		return
	}
	d := supplier.Domain(u)
	if isNotSupplier(d) {
		return
	}
	c.website, c.domain = u, d
}

func (c *candidate) addSource(s supplier.Source) {
	if s.URL == "" || slices.ContainsFunc(c.sources, func(x supplier.Source) bool { return x.URL == s.URL }) {
		return
	}
	c.sources = append(c.sources, s)
}

// fromPlace turns an organisation from a map into a candidate.
func fromPlace(p apify.Place, kind supplier.SourceKind) *candidate {
	c := &candidate{name: strings.TrimSpace(p.Name), address: cmpOr(p.FullAddr, p.Address), pages: map[string]string{}}
	for _, ph := range append([]string{p.Phone}, p.Phones...) {
		c.addPhone(ph)
	}
	for _, e := range append([]string{p.Email}, p.Emails...) {
		c.addEmail(e)
	}
	for _, w := range append([]string{p.Website}, p.Websites...) {
		c.setWebsite(w)
	}
	if p.Category != "" {
		c.categories = append(c.categories, p.Category)
	}
	if p.Advertiser != nil && supplier.ValidINN(p.Advertiser.TaxNumber) {
		c.inn = p.Advertiser.TaxNumber
	}
	if p.Rating > 0 {
		c.rating = &supplier.Rating{Value: p.Rating, Reviews: p.Reviews, Source: string(kind)}
	}
	if u, ok := supplier.NormalizeURL(p.URL); ok {
		c.addSource(supplier.Source{URL: u, Title: c.name, Kind: kind})
	}
	return c
}

// fromSERP turns a search result into a candidate, or returns nil for a site that is not a company's own.
func fromSERP(r yandex.Result) *candidate {
	u, ok := supplier.NormalizeURL(r.URL)
	if !ok || isNotSupplier(supplier.Domain(u)) {
		return nil
	}
	c := &candidate{name: clean(r.Title, maxShort), snippet: clean(r.Snippet, maxSummary), found: u, titled: true, pages: map[string]string{}}
	c.website, c.domain = rootOf(u), supplier.Domain(u)
	c.addSource(supplier.Source{URL: u, Title: c.name, Kind: supplier.WebPage})
	return c
}

// fromDirectoryResult turns a search result that is a directory page into a candidate whose page will be mined.
func fromDirectoryResult(r yandex.Result) *candidate {
	u, ok := supplier.NormalizeURL(r.URL)
	if !ok || isJunk(supplier.Domain(u)) {
		return nil
	}
	c := &candidate{name: clean(r.Title, maxShort), found: u, pages: map[string]string{}}
	c.website, c.domain = rootOf(u), supplier.Domain(u)
	c.addSource(supplier.Source{URL: u, Title: c.name, Kind: supplier.Directory})
	return c
}

func rootOf(u string) string {
	scheme, rest, _ := strings.Cut(u, "://")
	host, _, _ := strings.Cut(rest, "/")
	host, _, _ = strings.Cut(host, "?")
	return scheme + "://" + host
}

// sameCompany reports whether two candidates are one company: the same site or a shared phone.
func sameCompany(a, b *candidate) bool {
	if a.domain != "" && a.domain == b.domain {
		return true
	}
	for _, p := range a.phones {
		if slices.Contains(b.phones, p) {
			return true
		}
	}
	return false
}

// merge adds what b knows to a. The name of a map listing wins over the title of a web page,
// which is often a slogan.
func merge(a, b *candidate) {
	if a.name == "" || (a.titled && !b.titled && b.name != "") {
		a.name, a.titled = cmpOr(b.name, a.name), b.titled
	}
	if a.website == "" {
		a.website, a.domain = b.website, b.domain
	}
	for _, p := range b.phones {
		if !slices.Contains(a.phones, p) {
			a.phones = append(a.phones, p)
		}
	}
	for _, e := range b.emails {
		if !slices.Contains(a.emails, e) {
			a.emails = append(a.emails, e)
		}
	}
	a.address = cmpOr(a.address, b.address)
	a.snippet = cmpOr(a.snippet, b.snippet)
	a.found = cmpOr(a.found, b.found)
	a.inn = cmpOr(a.inn, b.inn)
	for _, c := range b.categories {
		if !slices.Contains(a.categories, c) {
			a.categories = append(a.categories, c)
		}
	}
	if a.rating == nil || (b.rating != nil && b.rating.Reviews > a.rating.Reviews) {
		a.rating = cmpOr(b.rating, a.rating)
	}
	for _, s := range b.sources {
		a.addSource(s)
	}
	for u, t := range b.pages {
		a.pages[u] = t
	}
}

// collect merges the candidates of all sources into companies, taking the sources in turns so that none crowds out the others.
func collect(groups ...[]*candidate) []*candidate {
	var out []*candidate
	for i := 0; ; i++ {
		more := false
		for _, g := range groups {
			if i >= len(g) {
				continue
			}
			more = true
			if c := g[i]; c != nil && c.name != "" && (c.domain != "" || len(c.phones) > 0) {
				out = add(out, c)
			}
		}
		if !more {
			break
		}
	}
	// A company that several sources found is better documented: it goes first.
	slices.SortStableFunc(out, func(a, b *candidate) int { return len(b.sources) - len(a.sources) })
	return out
}

func add(out []*candidate, c *candidate) []*candidate {
	for _, o := range out {
		if sameCompany(o, c) {
			merge(o, c)
			return out
		}
	}
	return append(out, c)
}

func cmpOr[T comparable](vals ...T) T {
	var zero T
	for _, v := range vals {
		if v != zero {
			return v
		}
	}
	return zero
}
