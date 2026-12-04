package boards

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

// rssItem holds the RSS fields the providers use. Tags without a namespace
// match by local name in any namespace ("creator" matches dc:creator,
// "encoded" matches content:encoded, "location" matches job:location). That
// also means e.g. <atom:link/> matches "link", so every field collects all
// matches and the accessors use the first non-empty one.
type rssItem struct {
	Titles       []string `xml:"title"`
	Links        []string `xml:"link"`
	GUIDs        []string `xml:"guid"`
	PubDates     []string `xml:"pubDate"`
	Descriptions []string `xml:"description"`
	Encodeds     []string `xml:"encoded"`
	Creators     []string `xml:"creator"`
	Categories   []string `xml:"category"`
	Regions      []string `xml:"region"`
	Skillsets    []string `xml:"skills"`
	Locations    []string `xml:"location"`
	Companies    []string `xml:"company"`
	Salaries     []string `xml:"salary"`
	TagLists     []string `xml:"tags"`
}

func first(values []string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func (i rssItem) Title() string    { return first(i.Titles) }
func (i rssItem) Link() string     { return first(i.Links) }
func (i rssItem) PubDate() string  { return first(i.PubDates) }
func (i rssItem) Creator() string  { return first(i.Creators) }
func (i rssItem) Category() string { return first(i.Categories) }
func (i rssItem) Region() string   { return first(i.Regions) }
func (i rssItem) Skills() string   { return first(i.Skillsets) }
func (i rssItem) Location() string { return first(i.Locations) }
func (i rssItem) Company() string  { return first(i.Companies) }
func (i rssItem) Salary() string   { return first(i.Salaries) }
func (i rssItem) JobTags() string  { return first(i.TagLists) }

// HTML is the description HTML, preferring content:encoded. The XML decoder
// has already decoded entity-encoded HTML (&lt;p&gt; → <p>).
func (i rssItem) HTML() string {
	if v := first(i.Encodeds); v != "" {
		return v
	}
	return first(i.Descriptions)
}

// ID is the guid, or the link when there is none.
func (i rssItem) ID() string {
	if v := first(i.GUIDs); v != "" {
		return v
	}
	return i.Link()
}

// parseRSS reads <item>s from an RSS 2.0 feed. The decoder is lenient about
// HTML entities like &nbsp; because real feeds aren't strict XML. It must NOT
// use xml.HTMLAutoClose: that treats <link> as an empty HTML element, which
// would drop every RSS item's <link>URL</link>.
func parseRSS(data []byte) ([]rssItem, error) {
	var doc struct {
		Items []rssItem `xml:"channel>item"`
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parsing RSS: %w", err)
	}
	return doc.Items, nil
}
