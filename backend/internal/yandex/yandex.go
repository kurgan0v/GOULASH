// Package yandex searches the web through the Yandex Search API of Yandex Cloud.
package yandex

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

const endpoint = "https://searchapi.api.cloud.yandex.net/v2/web/search"

// RequestRUB is the price of one synchronous daytime request, VAT included.
const RequestRUB = 0.488

// MaxPerPage is the most results one request returns in XML.
const MaxPerPage = 100

// noResults is the code of the API's answer to a query nothing matches.
const noResults = "15"

// Client calls the Search API.
type Client struct {
	http   *outbound.Client
	key    config.Secret
	folder string
}

// New returns a client with the API key of a service account and its folder.
func New(key config.Secret, folder string) *Client {
	return &Client{http: outbound.New("yandex-search", 30*time.Second), key: key, folder: folder}
}

// Query is one search.
type Query struct {
	Text string
	// Region is a Yandex region id such as "43" for Kazan; empty searches all of Russia.
	Region  string
	PerPage int
}

// Result is one page found.
type Result struct {
	URL     string
	Domain  string
	Title   string
	Snippet string
}

type inner struct {
	XML string `xml:",innerxml"`
}

var markup = regexp.MustCompile(`<[^>]+>`)

func (i inner) text() string {
	return strings.Join(strings.Fields(htmlUnescape(markup.ReplaceAllString(i.XML, ""))), " ")
}

var entities = strings.NewReplacer("&quot;", `"`, "&amp;", "&", "&lt;", "<", "&gt;", ">", "&#39;", "'", "&apos;", "'")

func htmlUnescape(s string) string { return entities.Replace(s) }

type answer struct {
	Error *struct {
		Code string `xml:"code,attr"`
		Text string `xml:",chardata"`
	} `xml:"response>error"`
	Groups []struct {
		Docs []struct {
			URL      string  `xml:"url"`
			Domain   string  `xml:"domain"`
			Title    inner   `xml:"title"`
			Headline inner   `xml:"headline"`
			Passages []inner `xml:"passages>passage"`
		} `xml:"doc"`
	} `xml:"response>results>grouping>group"`
}

// Search returns the first page of results for q, one per site.
func (c *Client) Search(ctx context.Context, q Query) ([]Result, error) {
	body := map[string]any{
		"query":          map[string]any{"searchType": "SEARCH_TYPE_RU", "queryText": q.Text, "page": "0", "familyMode": "FAMILY_MODE_MODERATE"},
		"groupSpec":      map[string]any{"groupMode": "GROUP_MODE_DEEP", "groupsOnPage": strconv.Itoa(min(max(q.PerPage, 1), MaxPerPage)), "docsInGroup": "1"},
		"maxPassages":    "2",
		"l10n":           "LOCALIZATION_RU",
		"folderId":       c.folder,
		"responseFormat": "FORMAT_XML",
	}
	if q.Region != "" {
		body["region"] = q.Region
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("yandex: encoding the request: %w", err)
	}
	raw, err := c.http.Do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Api-Key "+c.key.Reveal())
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	var envelope struct {
		RawData string `json:"rawData"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("yandex: the answer is not the expected JSON: %w", err)
	}
	doc, err := base64.StdEncoding.DecodeString(envelope.RawData)
	if err != nil {
		return nil, fmt.Errorf("yandex: rawData is not base64: %w", err)
	}
	var a answer
	if err := xml.Unmarshal(doc, &a); err != nil {
		return nil, fmt.Errorf("yandex: the results are not the expected XML: %w", err)
	}
	if a.Error != nil {
		if a.Error.Code == noResults {
			return nil, nil
		}
		return nil, fmt.Errorf("yandex: search error %s", a.Error.Code)
	}
	var out []Result
	for _, g := range a.Groups {
		for _, d := range g.Docs {
			var snippet []string
			for _, p := range d.Passages {
				snippet = append(snippet, p.text())
			}
			if h := d.Headline.text(); h != "" {
				snippet = append(snippet, h)
			}
			out = append(out, Result{URL: d.URL, Domain: d.Domain, Title: d.Title.text(), Snippet: strings.Join(snippet, " ")})
		}
	}
	return out, nil
}

// Regions are the Yandex region ids of the largest cities, from the Search API reference.
var Regions = map[string]string{
	"москва":          "213",
	"санкт-петербург": "2",
	"новосибирск":     "65",
	"екатеринбург":    "54",
	"казань":          "43",
	"нижний новгород": "47",
	"самара":          "51",
	"челябинск":       "56",
	"ростов-на-дону":  "39",
}

// RegionOf returns the region id of a city, empty for one not in Regions.
func RegionOf(city string) string {
	return Regions[strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(city), " ")), "ё", "е")]
}
