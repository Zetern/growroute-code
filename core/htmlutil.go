package core

import (
	"strings"

	"golang.org/x/net/html"
)

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func isTag(n *html.Node, tag string) bool { return n.Type == html.ElementNode && n.Data == tag }

// walk visits n and its descendants in document order; visit returns false to skip the children.
func walk(n *html.Node, visit func(*html.Node) bool) {
	if !visit(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, visit)
	}
}

func findFirst(n *html.Node, match func(*html.Node) bool) *html.Node {
	if match(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := findFirst(c, match); r != nil {
			return r
		}
	}
	return nil
}

func findClass(n *html.Node, class string) *html.Node {
	return findFirst(n, func(x *html.Node) bool { return hasClass(x, class) })
}

// textOf returns the text of n with white space collapsed; subtrees for which skip is true are left out.
func textOf(n *html.Node, skip func(*html.Node) bool) string {
	if n == nil {
		return ""
	}
	var sb strings.Builder
	walk(n, func(x *html.Node) bool {
		if skip != nil && x != n && skip(x) {
			return false
		}
		switch {
		case x.Type == html.TextNode:
			sb.WriteString(x.Data)
		case isTag(x, "br"), isTag(x, "td"), isTag(x, "tr"), isTag(x, "div"), isTag(x, "p"), isTag(x, "li"):
			sb.WriteByte(' ')
		case isTag(x, "script"), isTag(x, "style"):
			return false
		}
		return true
	})
	return squash(sb.String())
}

// squash collapses all white space, including non-breaking spaces.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }
