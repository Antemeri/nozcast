package web

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// allowed lists the tags kept in a description, and what each one becomes.
// Their attributes are dropped, except the address of a link.
var allowed = map[atom.Atom]string{
	atom.P: "p", atom.Br: "br", atom.A: "a", atom.Ul: "ul", atom.Ol: "ol", atom.Li: "li",
	atom.B: "strong", atom.Strong: "strong", atom.I: "em", atom.Em: "em", atom.Blockquote: "blockquote",
	atom.H1: "h3", atom.H2: "h3", atom.H3: "h3", atom.H4: "h3", atom.H5: "h3", atom.H6: "h3",
}

// dropped lists the tags removed with their content.
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Template: true, atom.Iframe: true, atom.Object: true, atom.Noscript: true,
	atom.Svg: true, atom.Math: true, atom.Title: true, atom.Textarea: true, atom.Select: true,
}

// sanitize turns the description of a feed, written by anyone, into harmless
// HTML. It is rebuilt from the text and the tags known here, never copied.
func sanitize(description string) string {
	description = strings.TrimSpace(description)
	root := parse(description)
	if root == nil {
		return ""
	}
	// Without any tag for the layout, the line breaks of the text matter.
	plain := !strings.Contains(description, "<p") && !strings.Contains(description, "<br") && !strings.Contains(description, "<li")
	var out strings.Builder
	write(&out, root, plain)
	return out.String()
}

func parse(description string) *html.Node {
	nodes, err := html.ParseFragment(strings.NewReader(description), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return nil
	}
	root := &html.Node{Type: html.DocumentNode}
	for _, n := range nodes {
		root.AppendChild(n)
	}
	return root
}

func write(out *strings.Builder, parent *html.Node, plain bool) {
	for n := parent.FirstChild; n != nil; n = n.NextSibling {
		switch n.Type {
		case html.TextNode:
			text := html.EscapeString(n.Data)
			if plain {
				text = strings.ReplaceAll(text, "\n", "<br>")
			}
			out.WriteString(text)
		case html.ElementNode:
			if dropped[n.DataAtom] {
				continue
			}
			tag := allowed[n.DataAtom]
			if tag == "a" {
				if href := link(n); href != "" {
					out.WriteString(`<a href="` + html.EscapeString(href) + `" target="_blank" rel="noopener noreferrer nofollow">`)
				} else {
					tag = ""
				}
			} else if tag != "" {
				out.WriteString("<" + tag + ">")
			}
			write(out, n, plain)
			if tag != "" && tag != "br" {
				out.WriteString("</" + tag + ">")
			}
		}
	}
}

// link returns the address of a link when it leads to a web page or a mailbox.
func link(n *html.Node) string {
	for _, a := range n.Attr {
		if a.Key != "href" || a.Namespace != "" {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(a.Val))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
			return ""
		}
		return u.String()
	}
	return ""
}

// plainText returns the beginning of a description without its tags.
func plainText(description string, length int) string {
	var out strings.Builder
	var walk func(*html.Node)
	walk = func(parent *html.Node) {
		for n := parent.FirstChild; n != nil; n = n.NextSibling {
			if n.Type == html.TextNode {
				out.WriteString(n.Data + " ")
			} else if !dropped[n.DataAtom] {
				walk(n)
			}
		}
	}
	if root := parse(description); root != nil {
		walk(root)
	}
	text := []rune(strings.Join(strings.Fields(out.String()), " "))
	if len(text) <= length {
		return string(text)
	}
	return strings.TrimSpace(string(text[:length])) + "…"
}
