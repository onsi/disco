package scoreboard

import (
	"html/template"
	"strings"

	"github.com/onsi/disco/mail"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var messageStyles = map[atom.Atom]string{
	atom.P:          "margin:0 0 16px;color:#26302b",
	atom.Ul:         "margin:0 0 16px;padding-left:24px;color:#26302b",
	atom.Ol:         "margin:0 0 16px;padding-left:24px;color:#26302b",
	atom.Li:         "color:#26302b",
	atom.H1:         "margin:0 0 12px;font-size:24px;line-height:30px;color:#26302b",
	atom.H2:         "margin:0 0 12px;font-size:21px;line-height:28px;color:#26302b",
	atom.H3:         "margin:0 0 12px;font-size:18px;line-height:26px;color:#26302b",
	atom.Blockquote: "margin:0 0 16px;padding-left:12px;border-left:3px solid #2dad6c;color:#26302b",
	atom.A:          "color:#1c7a49",
	atom.Img:        "max-width:100%;height:auto",
}

func (e Email) messageText() string {
	return mail.E().WithBody(e.Message).Text
}

// MessageHTML is trusted because only the boss writes messages; reparsing it closes any tag that would swallow the rest of the design.
func (e Email) MessageHTML() template.HTML {
	rendered := mail.E().WithBody(e.Message).HTML
	nodes, err := html.ParseFragment(strings.NewReader(rendered), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return template.HTML(template.HTMLEscapeString(e.messageText()))
	}
	out := &strings.Builder{}
	for _, node := range nodes {
		addStyles(node)
		html.Render(out, node)
	}
	return template.HTML(strings.TrimSpace(out.String()))
}

func addStyles(node *html.Node) {
	if style, ok := messageStyles[node.DataAtom]; ok && node.Type == html.ElementNode && !hasStyle(node) {
		node.Attr = append(node.Attr, html.Attribute{Key: "style", Val: style})
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		addStyles(child)
	}
}

func hasStyle(node *html.Node) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == "style" {
			return true
		}
	}
	return false
}
