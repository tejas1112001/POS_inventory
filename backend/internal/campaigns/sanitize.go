package campaigns

import (
	"bytes"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A shop's own HTML is cleaned before it is saved, so what is stored,
// previewed and sent is the same safe page: an allow-list of layout
// elements and attributes, links only to web, mail and phone addresses,
// pictures only from the web or the shop's own uploads, and CSS without
// scripts or outside imports. Everything else is removed; an element that
// is not allowed but holds text (a <section> of a newer editor, say) keeps
// its text.

// dropped are removed together with everything inside them.
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Iframe: true, atom.Object: true, atom.Embed: true, atom.Applet: true,
	atom.Noscript: true, atom.Template: true, atom.Svg: true, atom.Math: true, atom.Form: true,
	atom.Input: true, atom.Textarea: true, atom.Select: true, atom.Button: true, atom.Link: true,
	atom.Meta: true, atom.Base: true, atom.Title: true, atom.Frame: true, atom.Frameset: true,
	atom.Audio: true, atom.Video: true, atom.Source: true, atom.Track: true, atom.Canvas: true,
	atom.Dialog: true,
}

// allowed elements are kept with their allowed attributes.
var allowed = map[atom.Atom]bool{
	atom.A: true, atom.Abbr: true, atom.Address: true, atom.Article: true, atom.B: true, atom.Big: true,
	atom.Blockquote: true, atom.Br: true, atom.Caption: true, atom.Center: true, atom.Cite: true,
	atom.Code: true, atom.Col: true, atom.Colgroup: true, atom.Dd: true, atom.Del: true, atom.Div: true,
	atom.Dl: true, atom.Dt: true, atom.Em: true, atom.Figcaption: true, atom.Figure: true, atom.Font: true,
	atom.Footer: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true,
	atom.H6: true, atom.Header: true, atom.Hr: true, atom.I: true, atom.Img: true, atom.Ins: true,
	atom.Li: true, atom.Mark: true, atom.Ol: true, atom.P: true, atom.Pre: true, atom.Q: true, atom.S: true,
	atom.Section: true, atom.Small: true, atom.Span: true, atom.Strike: true, atom.Strong: true,
	atom.Sub: true, atom.Sup: true, atom.Table: true, atom.Tbody: true, atom.Td: true, atom.Tfoot: true,
	atom.Th: true, atom.Thead: true, atom.Tr: true, atom.U: true, atom.Ul: true,
}

// attrs allowed on any allowed element.
var attrs = map[string]bool{
	"style": true, "class": true, "id": true, "align": true, "valign": true, "width": true, "height": true,
	"bgcolor": true, "color": true, "border": true, "cellpadding": true, "cellspacing": true,
	"colspan": true, "rowspan": true, "dir": true, "lang": true, "title": true, "alt": true,
	"face": true, "size": true, "role": true, "span": true,
}

var (
	// badCSS: script, binding and import tricks of old mail clients.
	badCSS  = regexp.MustCompile(`(?i)expression\s*\(|javascript:|vbscript:|behavior\s*:|-moz-binding|@import|@charset|<`)
	cssURL  = regexp.MustCompile(`(?i)url\s*\(\s*['"]?([^'")\s]*)`)
	ownFile = regexp.MustCompile(`^/files/t/[0-9a-fA-F-]{36}$`)
)

// safeCSS reports whether a style attribute or <style> block may stay:
// nothing that runs script, and url() only to web addresses or the shop's
// own uploads.
func safeCSS(css string) bool {
	if badCSS.MatchString(css) || strings.Contains(css, `\`) {
		return false // a backslash escape can spell any of the above
	}
	for _, m := range cssURL.FindAllStringSubmatch(css, -1) {
		if !webURL(m[1]) && !ownFile.MatchString(m[1]) {
			return false
		}
	}
	return true
}

func webURL(u string) bool {
	l := strings.ToLower(strings.TrimSpace(u))
	return (strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://")) && !strings.ContainsAny(u, " \t\r\n<>\"'`")
}

// safeHref: web, mail and phone links, and in-page anchors.
func safeHref(u string) bool {
	l := strings.ToLower(strings.TrimSpace(u))
	if strings.ContainsAny(u, "\t\r\n<>\"`") {
		return false
	}
	return webURL(u) || strings.HasPrefix(l, "mailto:") || strings.HasPrefix(l, "tel:") || strings.HasPrefix(l, "#")
}

// Sanitize cleans a shop's HTML. The result is a body fragment with any
// <style> blocks first. empty reports that nothing visible is left.
func Sanitize(src string) (out string, empty bool) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", true
	}
	var styles, body bytes.Buffer
	var text strings.Builder
	var walk func(n *html.Node, into *bytes.Buffer)
	walk = func(n *html.Node, into *bytes.Buffer) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				_ = html.Render(into, &html.Node{Type: html.TextNode, Data: c.Data})
				text.WriteString(c.Data)
			case html.ElementNode:
				switch {
				case c.DataAtom == atom.Style:
					if css := textOfNode(c); css != "" && safeCSS(css) && len(css) <= 50000 {
						styles.WriteString("<style>")
						styles.WriteString(css)
						styles.WriteString("</style>")
					}
				case dropped[c.DataAtom]:
				case allowed[c.DataAtom]:
					el := &html.Node{Type: html.ElementNode, Data: c.Data, DataAtom: c.DataAtom}
					for _, a := range c.Attr {
						if a.Namespace != "" {
							continue
						}
						k := strings.ToLower(a.Key)
						switch {
						case k == "href" && c.DataAtom == atom.A:
							if safeHref(a.Val) {
								el.Attr = append(el.Attr, html.Attribute{Key: "href", Val: strings.TrimSpace(a.Val)})
							}
						case k == "target" && c.DataAtom == atom.A:
							el.Attr = append(el.Attr, html.Attribute{Key: "target", Val: "_blank"})
						case k == "src" && c.DataAtom == atom.Img:
							if v := strings.TrimSpace(a.Val); webURL(v) || ownFile.MatchString(v) {
								el.Attr = append(el.Attr, html.Attribute{Key: "src", Val: v})
								text.WriteString("[image]")
							}
						case k == "style":
							if safeCSS(a.Val) {
								el.Attr = append(el.Attr, html.Attribute{Key: k, Val: a.Val})
							}
						case attrs[k]:
							if !strings.ContainsAny(a.Val, "<>") || k == "title" || k == "alt" {
								el.Attr = append(el.Attr, html.Attribute{Key: k, Val: a.Val})
							}
						}
					}
					if c.DataAtom == atom.Hr {
						text.WriteString("-")
					}
					var inner bytes.Buffer
					walk(c, &inner)
					_ = renderOpen(into, el)
					into.Write(inner.Bytes())
					if !voidElement(c.DataAtom) {
						into.WriteString("</" + c.Data + ">")
					}
				default:
					walk(c, into) // html, body and unknown elements: keep what is inside
				}
			}
		}
	}
	walk(doc, &body)
	empty = strings.TrimSpace(text.String()) == ""
	return styles.String() + strings.TrimSpace(body.String()), empty
}

func voidElement(a atom.Atom) bool {
	return a == atom.Br || a == atom.Hr || a == atom.Img || a == atom.Col
}

// renderOpen writes an element's start tag with escaped attributes.
func renderOpen(w *bytes.Buffer, el *html.Node) error {
	w.WriteString("<" + el.Data)
	for _, a := range el.Attr {
		w.WriteString(" " + a.Key + `="`)
		w.WriteString(html.EscapeString(a.Val))
		w.WriteString(`"`)
	}
	w.WriteString(">")
	return nil
}

func textOfNode(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.TrimSpace(b.String())
}

// splitStyles separates the leading <style> blocks Sanitize put first.
func splitStyles(fragment string) (styles, body string) {
	rest := fragment
	for strings.HasPrefix(rest, "<style>") {
		end := strings.Index(rest, "</style>")
		if end < 0 {
			break
		}
		end += len("</style>")
		styles += rest[:end]
		rest = rest[end:]
	}
	return styles, rest
}

// PlainText turns a cleaned fragment into the text part of the email.
func PlainText(fragment string) string {
	_, body := splitStyles(fragment)
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return ""
	}
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				b.WriteString(strings.Join(strings.Fields(c.Data), " "))
				if strings.TrimSpace(c.Data) != "" && strings.HasSuffix(c.Data, " ") {
					b.WriteString(" ")
				}
			case html.ElementNode:
				if c.DataAtom == atom.Style {
					continue
				}
				block := blockElement(c.DataAtom)
				if block {
					b.WriteString("\n")
				}
				if c.DataAtom == atom.Br {
					b.WriteString("\n")
				}
				walk(c)
				if c.DataAtom == atom.A {
					for _, a := range c.Attr {
						if a.Key == "href" && webURL(a.Val) {
							b.WriteString(" (" + a.Val + ")")
						}
					}
				}
				if block {
					b.WriteString("\n")
				}
			default:
				walk(c)
			}
		}
	}
	walk(doc)
	lines := strings.Split(b.String(), "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" {
			if !blank && len(out) > 0 {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func blockElement(a atom.Atom) bool {
	switch a {
	case atom.P, atom.Div, atom.Table, atom.Tr, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
		atom.Li, atom.Ul, atom.Ol, atom.Blockquote, atom.Pre, atom.Hr, atom.Section, atom.Header,
		atom.Footer, atom.Article, atom.Center, atom.Figure, atom.Dl, atom.Dt, atom.Dd, atom.Address:
		return true
	}
	return false
}
