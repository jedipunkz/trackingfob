// Package opml parses and writes OPML subscription lists (docs/api.md 3.5).
package opml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"time"
)

// Item is one feed found in an OPML document.
type Item struct {
	// Folder is the name of the top-level outline that contains the feed, or
	// "" for feeds at the top level.
	Folder  string
	Title   string
	XMLURL  string
	HTMLURL string
}

type document struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr"`
	Head    head     `xml:"head"`
	Body    body     `xml:"body"`
}

type head struct {
	Title       string `xml:"title,omitempty"`
	DateCreated string `xml:"dateCreated,omitempty"`
}

type body struct {
	Outlines []outline `xml:"outline"`
}

type outline struct {
	Text     string    `xml:"text,attr"`
	Title    string    `xml:"title,attr,omitempty"`
	Type     string    `xml:"type,attr,omitempty"`
	XMLURL   string    `xml:"xmlUrl,attr,omitempty"`
	HTMLURL  string    `xml:"htmlUrl,attr,omitempty"`
	Outlines []outline `xml:"outline"`
}

// ErrInvalid is returned for documents that are not OPML.
var ErrInvalid = errors.New("invalid OPML document")

// Parse returns the feeds of an OPML document. A first-level outline that has
// children is a folder; feeds nested deeper are flattened into that folder.
func Parse(data []byte) ([]Item, error) {
	var doc document
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := dec.Decode(&doc); err != nil {
		return nil, errors.Join(ErrInvalid, err)
	}
	var items []Item
	for _, o := range doc.Body.Outlines {
		if len(o.Outlines) > 0 {
			name := strings.TrimSpace(firstNonEmpty(o.Title, o.Text))
			if name == "" {
				name = "Imported"
			}
			collect(o.Outlines, name, &items)
			if o.XMLURL != "" {
				items = append(items, item(o, name))
			}
			continue
		}
		if strings.TrimSpace(o.XMLURL) != "" {
			items = append(items, item(o, ""))
		}
	}
	return items, nil
}

func collect(os []outline, folder string, items *[]Item) {
	for _, o := range os {
		if strings.TrimSpace(o.XMLURL) != "" {
			*items = append(*items, item(o, folder))
		}
		collect(o.Outlines, folder, items)
	}
}

func item(o outline, folder string) Item {
	return Item{
		Folder:  folder,
		Title:   strings.TrimSpace(firstNonEmpty(o.Title, o.Text)),
		XMLURL:  strings.TrimSpace(o.XMLURL),
		HTMLURL: strings.TrimSpace(o.HTMLURL),
	}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// Feed is a subscription to export.
type Feed struct {
	Title   string
	XMLURL  string
	HTMLURL string
}

// Folder is a folder to export.
type Folder struct {
	Name  string
	Feeds []Feed
}

// Export writes an OPML 2.0 document with folders as outline hierarchy.
func Export(title string, folders []Folder, unfiled []Feed, now time.Time) ([]byte, error) {
	doc := document{Version: "2.0", Head: head{Title: title, DateCreated: now.UTC().Format(time.RFC1123Z)}}
	for _, f := range folders {
		o := outline{Text: f.Name, Title: f.Name, Outlines: []outline{}}
		for _, fd := range f.Feeds {
			o.Outlines = append(o.Outlines, feedOutline(fd))
		}
		doc.Body.Outlines = append(doc.Body.Outlines, o)
	}
	for _, fd := range unfiled {
		doc.Body.Outlines = append(doc.Body.Outlines, feedOutline(fd))
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	buf.WriteString("\n")
	return buf.Bytes(), nil
}

func feedOutline(f Feed) outline {
	return outline{Text: f.Title, Title: f.Title, Type: "rss", XMLURL: f.XMLURL, HTMLURL: f.HTMLURL}
}
