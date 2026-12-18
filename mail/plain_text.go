package mail

import (
	"bytes"
	"fmt"
	stdlibhtml "html"
	"regexp"
	"strings"

	"github.com/gomarkdown/markdown/ast"
	"github.com/gomarkdown/markdown/parser"
	nethtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	entityPattern    = regexp.MustCompile(`&(#[0-9]+|#[xX][0-9a-fA-F]+|[A-Za-z][A-Za-z0-9]*);`)
	lineEdgePattern  = regexp.MustCompile(`[ \t]*\n[ \t]*`)
	lineRunPattern   = regexp.MustCompile(`\n{2,}`)
	tableTagPattern  = regexp.MustCompile(`(?i)^<table[\s>]`)
	lineBreakPattern = regexp.MustCompile(`(?i)^<br\s*/?>$`)
)

var htmlBlockTags = map[string]bool{
	"address": true, "blockquote": true, "dd": true, "div": true, "dl": true, "dt": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "hr": true,
	"li": true, "ol": true, "p": true, "pre": true, "table": true, "tbody": true,
	"td": true, "tfoot": true, "th": true, "thead": true, "tr": true, "ul": true,
}

func newMarkdownParser() *parser.Parser {
	return parser.NewWithExtensions(parser.CommonExtensions)
}

func stripMarkdown(md Markdown) string {
	doc := newMarkdownParser().Parse([]byte(md))
	return blocksText(doc.GetChildren(), "\n\n")
}

func blocksText(nodes []ast.Node, separator string) string {
	var blocks []string
	for _, node := range nodes {
		if text := blockText(node); text != "" {
			blocks = append(blocks, text)
		}
	}
	return strings.Join(blocks, separator)
}

func blockText(node ast.Node) string {
	switch node := node.(type) {
	case *ast.Paragraph:
		if source, ok := inlineTableSource(node); ok {
			return htmlBlockText(source)
		}
		return inlineText(node.GetChildren())
	case *ast.Heading:
		return inlineText(node.GetChildren())
	case *ast.List:
		return listText(node)
	case *ast.BlockQuote:
		return prefixLines(blocksText(node.GetChildren(), "\n\n"), "> ", "> ")
	case *ast.CodeBlock:
		return strings.TrimRight(string(node.Literal), "\n")
	case *ast.HorizontalRule:
		return "---"
	case *ast.HTMLBlock:
		return htmlBlockText(node.Literal)
	case *ast.Table:
		return strings.Join(tableRows(node), "\n")
	}
	if len(node.GetChildren()) > 0 {
		return blocksText(node.GetChildren(), "\n\n")
	}
	if leaf := node.AsLeaf(); leaf != nil {
		return strings.TrimSpace(string(leaf.Literal))
	}
	return ""
}

// A table followed by anything on its closing line is not an HTML block to the
// parser: it arrives as a paragraph of raw inline HTML.
func inlineTableSource(paragraph *ast.Paragraph) ([]byte, bool) {
	var source bytes.Buffer
	hasTable := false
	for _, child := range paragraph.Children {
		switch child := child.(type) {
		case *ast.HTMLSpan:
			hasTable = hasTable || tableTagPattern.Match(child.Literal)
			source.Write(child.Literal)
		case *ast.Text:
			source.Write(child.Literal)
		default:
			source.WriteString(stdlibhtml.EscapeString(inlineText([]ast.Node{child})))
		}
	}
	return source.Bytes(), hasTable
}

func listText(list *ast.List) string {
	var items []string
	number := 0
	for _, child := range list.Children {
		item, ok := child.(*ast.ListItem)
		if !ok {
			continue
		}
		marker := "- "
		switch {
		case item.ListFlags&ast.ListTypeTerm != 0:
			marker = ""
		case item.ListFlags&ast.ListTypeDefinition != 0:
			marker = "  "
		case list.ListFlags&ast.ListTypeOrdered != 0:
			number++
			marker = fmt.Sprintf("%d. ", number)
		}
		items = append(items, prefixLines(listItemText(item, list.Tight), marker, strings.Repeat(" ", len(marker))))
	}
	if list.Tight {
		return strings.Join(items, "\n")
	}
	return strings.Join(items, "\n\n")
}

func listItemText(item *ast.ListItem, tight bool) string {
	var out strings.Builder
	for _, child := range item.Children {
		text := blockText(child)
		if text == "" {
			continue
		}
		if out.Len() > 0 {
			_, nested := child.(*ast.List)
			if tight || nested {
				out.WriteString("\n")
			} else {
				out.WriteString("\n\n")
			}
		}
		out.WriteString(text)
	}
	return out.String()
}

func tableRows(node ast.Node) []string {
	var rows []string
	for _, child := range node.GetChildren() {
		if row, ok := child.(*ast.TableRow); ok {
			var cells []string
			for _, cell := range row.Children {
				cells = append(cells, inlineText(cell.GetChildren()))
			}
			rows = append(rows, strings.Join(cells, " | "))
			continue
		}
		rows = append(rows, tableRows(child)...)
	}
	return rows
}

func prefixLines(text, first, rest string) string {
	lines := strings.Split(text, "\n")
	for idx, line := range lines {
		prefix := rest
		if idx == 0 {
			prefix = first
		}
		if line == "" {
			prefix = strings.TrimRight(prefix, " ")
		}
		lines[idx] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func inlineText(nodes []ast.Node) string {
	var out strings.Builder
	for _, node := range nodes {
		writeInline(&out, node)
	}
	text := lineEdgePattern.ReplaceAllString(out.String(), "\n")
	text = lineRunPattern.ReplaceAllString(text, "\n")
	return strings.TrimSpace(text)
}

func writeInline(out *strings.Builder, node ast.Node) {
	switch node := node.(type) {
	case *ast.Text:
		out.WriteString(decodeEntities(string(node.Literal)))
	case *ast.Softbreak, *ast.Hardbreak:
		out.WriteString("\n")
	case *ast.NonBlockingSpace:
		out.WriteString(" ")
	case *ast.Code:
		out.Write(node.Literal)
	case *ast.Math:
		out.Write(node.Literal)
	case *ast.HTMLSpan:
		if lineBreakPattern.Match(bytes.TrimSpace(node.Literal)) {
			out.WriteString("\n")
		}
	case *ast.Link:
		out.WriteString(linkText(node))
	default:
		if len(node.GetChildren()) > 0 {
			out.WriteString(inlineText(node.GetChildren()))
		} else if leaf := node.AsLeaf(); leaf != nil {
			out.Write(leaf.Literal)
		}
	}
}

func linkText(link *ast.Link) string {
	text := inlineText(link.Children)
	destination := string(link.Destination)
	if link.NoteID != 0 {
		return text
	}
	address, isAddress := strings.CutPrefix(destination, "mailto:")
	if isAddress {
		destination, _, _ = strings.Cut(address, "?")
	}
	if text == "" || text == destination {
		if isAddress {
			return "<" + destination + ">"
		}
		return destination
	}
	return text + " (" + destination + ")"
}

func decodeEntities(text string) string {
	return entityPattern.ReplaceAllStringFunc(text, stdlibhtml.UnescapeString)
}

func htmlBlockText(source []byte) string {
	nodes, err := nethtml.ParseFragment(bytes.NewReader(source), &nethtml.Node{Type: nethtml.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return ""
	}
	var lines htmlLines
	for _, node := range nodes {
		lines.walk(node)
	}
	lines.flush()
	return strings.Join(lines.lines, "\n")
}

type htmlLines struct {
	lines   []string
	pending strings.Builder
}

func (h *htmlLines) flush() {
	h.addLine(h.pending.String())
	h.pending.Reset()
}

func (h *htmlLines) addLine(text string) {
	if text = strings.Join(strings.Fields(text), " "); text != "" {
		h.lines = append(h.lines, text)
	}
}

func (h *htmlLines) walk(node *nethtml.Node) {
	switch {
	case node.Type == nethtml.TextNode:
		h.pending.WriteString(node.Data)
	case node.Type == nethtml.ElementNode && (node.Data == "script" || node.Data == "style"):
	case node.Type == nethtml.ElementNode && node.Data == "br":
		h.flush()
	case node.Type == nethtml.ElementNode && node.Data == "table" && !containsElement(node, "table"):
		h.flush()
		h.addLine(leafTableText(node))
	case node.Type == nethtml.ElementNode && htmlBlockTags[node.Data]:
		h.flush()
		h.walkChildren(node)
		h.flush()
	default:
		h.walkChildren(node)
	}
}

func (h *htmlLines) walkChildren(node *nethtml.Node) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		h.walk(child)
	}
}

func containsElement(node *nethtml.Node, tag string) bool {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if (child.Type == nethtml.ElementNode && child.Data == tag) || containsElement(child, tag) {
			return true
		}
	}
	return false
}

func leafTableText(table *nethtml.Node) string {
	var cells []string
	var collect func(*nethtml.Node)
	collect = func(node *nethtml.Node) {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == nethtml.ElementNode && (child.Data == "td" || child.Data == "th") {
				if text := strings.Join(strings.Fields(nodeText(child)), " "); text != "" {
					cells = append(cells, text)
				}
				continue
			}
			collect(child)
		}
	}
	collect(table)
	return strings.Join(cells, ", ")
}

func nodeText(node *nethtml.Node) string {
	if node.Type == nethtml.TextNode {
		return node.Data
	}
	var out strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out.WriteString(nodeText(child))
	}
	return out.String()
}
