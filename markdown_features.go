package main

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/doug/termtex"
	ttgoldmark "github.com/doug/termtex/goldmark"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var alertLabels = map[string]string{
	"[!NOTE]":      "ℹ NOTE",
	"[!TIP]":       "✓ TIP",
	"[!IMPORTANT]": "◆ IMPORTANT",
	"[!WARNING]":   "⚠ WARNING",
	"[!CAUTION]":   "✖ CAUTION",
}

var superscriptDigits = [...]rune{'⁰', '¹', '²', '³', '⁴', '⁵', '⁶', '⁷', '⁸', '⁹'}

type dimRegion struct {
	open  []byte
	close []byte
}

var kindMathBlock = ast.NewNodeKind("MdviewMathBlock")

type mathBlock struct {
	ast.BaseBlock
	expression []byte
	closed     bool
}

func (n *mathBlock) Kind() ast.NodeKind { return kindMathBlock }
func (n *mathBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type mathBlockParser struct{}

func (p *mathBlockParser) Trigger() []byte { return []byte{'$'} }

func (p *mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	trimmed := bytes.TrimSpace(line)
	if !bytes.HasPrefix(trimmed, []byte("$$")) {
		return nil, parser.NoChildren
	}
	rest := trimmed[2:]
	if end := bytes.Index(rest, []byte("$$")); end >= 0 {
		return &mathBlock{expression: bytes.TrimSpace(rest[:end]), closed: true}, parser.NoChildren
	}
	return &mathBlock{}, parser.NoChildren
}

func (p *mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	math := node.(*mathBlock)
	if math.closed {
		return parser.Close
	}
	line, _ := reader.PeekLine()
	if bytes.HasPrefix(bytes.TrimSpace(line), []byte("$$")) {
		reader.AdvanceToEOL()
		return parser.Close
	}
	if len(math.expression) > 0 {
		math.expression = append(math.expression, '\n')
	}
	math.expression = append(math.expression, bytes.TrimRight(line, "\n\r")...)
	return parser.Continue | parser.NoChildren
}

func (p *mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {
	math := node.(*mathBlock)
	math.expression = bytes.TrimSpace(math.expression)
}

func (p *mathBlockParser) CanInterruptParagraph() bool { return true }
func (p *mathBlockParser) CanAcceptIndentedLine() bool { return false }

func transformMath(document ast.Node, source []byte) []byte {
	var mathNodes []ast.Node
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && (node.Kind() == ttgoldmark.KindMathInline ||
			node.Kind() == ttgoldmark.KindMathBlock || node.Kind() == kindMathBlock) {
			mathNodes = append(mathNodes, node)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})

	renderSource := source
	for _, node := range mathNodes {
		var expression []byte
		var fallback string
		block := false
		switch mathNode := node.(type) {
		case *ttgoldmark.MathInline:
			expression = mathNode.Expression
			fallback = "$" + string(expression) + "$"
		case *ttgoldmark.MathBlock:
			expression = mathNode.Expression
			fallback = "$$" + string(expression) + "$$"
			block = true
		case *mathBlock:
			expression = mathNode.expression
			fallback = "$$" + string(expression) + "$$"
			block = true
		}

		rendered, err := termtex.Render(string(expression), termtex.Style{})
		if err != nil {
			rendered = fallback
		}
		var segment text.Segment
		renderSource, segment = appendSegment(renderSource, rendered)
		textNode := ast.NewTextSegment(segment)
		parent := node.Parent()
		if block {
			paragraph := ast.NewParagraph()
			paragraph.AppendChild(paragraph, textNode)
			parent.ReplaceChild(parent, node, paragraph)
		} else {
			parent.ReplaceChild(parent, node, textNode)
		}
	}
	return renderSource
}

func transformExtendedMarkdown(document ast.Node, source []byte) ([]byte, []dimRegion) {
	renderSource := append([]byte(nil), source...)
	var dimRegions []dimRegion
	renderSource, dimRegions = transformFootnotes(document, renderSource)
	renderSource = transformGitHubAlerts(document, renderSource)
	preserveLooseListParagraphSeparators(document, len(renderSource))
	return renderSource, dimRegions
}

// Glamour intentionally renders paragraphs inside list items without their
// paragraph wrappers. Preserve the separator between sibling paragraphs so a
// loose list item (including a normalized footnote) does not concatenate them.
func preserveLooseListParagraphSeparators(document ast.Node, sourceLength int) {
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || node.Kind() != ast.KindParagraph ||
			node.Parent() == nil || node.Parent().Kind() != ast.KindListItem {
			return ast.WalkContinue, nil
		}
		previous, ok := node.PreviousSibling().(*ast.Paragraph)
		if !ok {
			return ast.WalkContinue, nil
		}
		separator := ast.NewTextSegment(text.NewSegment(sourceLength, sourceLength))
		separator.SetSoftLineBreak(true)
		previous.AppendChild(previous, separator)
		return ast.WalkContinue, nil
	})
}

// Glamour recognizes Goldmark's footnote node kinds but does not currently
// create terminal elements for them. Normalize them to ordinary text and an
// ordered list so the ANSI renderer can style them without a second renderer.
func transformFootnotes(document ast.Node, source []byte) ([]byte, []dimRegion) {
	var links []*astext.FootnoteLink
	var backlinks []*astext.FootnoteBacklink
	var lists []*astext.FootnoteList
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *astext.FootnoteLink:
			links = append(links, node)
		case *astext.FootnoteBacklink:
			backlinks = append(backlinks, node)
		case *astext.FootnoteList:
			lists = append(lists, node)
		}
		return ast.WalkContinue, nil
	})

	renderSource := source
	var dimRegions []dimRegion
	for _, link := range links {
		var segment text.Segment
		renderSource, segment = appendSegment(renderSource, superscriptNumber(link.Index))
		link.Parent().ReplaceChild(link.Parent(), link, ast.NewTextSegment(segment))
	}
	for _, backlink := range backlinks {
		backlink.Parent().RemoveChild(backlink.Parent(), backlink)
	}
	for _, footnoteList := range lists {
		list := ast.NewList('.')
		list.Start = 1
		for footnote := footnoteList.FirstChild(); footnote != nil; {
			next := footnote.NextSibling()
			item := ast.NewListItem(2)
			for child := footnote.FirstChild(); child != nil; {
				childNext := child.NextSibling()
				footnote.RemoveChild(footnote, child)
				item.AppendChild(item, child)
				child = childNext
			}
			list.AppendChild(list, item)
			footnote = next
		}
		var firstText ast.Node
		var lastText ast.Node
		_ = ast.Walk(list, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering && node.Kind() == ast.KindText {
				if firstText == nil {
					firstText = node
				}
				lastText = node
			}
			return ast.WalkContinue, nil
		})
		if firstText != nil && lastText != nil {
			open := uniquePrivateMarker(renderSource, '\ue100')
			var openSegment text.Segment
			renderSource, openSegment = appendSegment(renderSource, string(open))
			close := uniquePrivateMarker(renderSource, '\ue200')
			var closeSegment text.Segment
			renderSource, closeSegment = appendSegment(renderSource, string(close))

			firstText.Parent().InsertBefore(firstText.Parent(), firstText, ast.NewTextSegment(openSegment))
			lastText.Parent().InsertAfter(lastText.Parent(), lastText, ast.NewTextSegment(closeSegment))
			dimRegions = append(dimRegions, dimRegion{open: open, close: close})
		}
		footnoteList.Parent().ReplaceChild(footnoteList.Parent(), footnoteList, list)
	}
	return renderSource, dimRegions
}

func superscriptNumber(number int) string {
	var result strings.Builder
	for _, digit := range strconv.Itoa(number) {
		result.WriteRune(superscriptDigits[digit-'0'])
	}
	return result.String()
}

func transformGitHubAlerts(document ast.Node, source []byte) []byte {
	renderSource := source
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || node.Kind() != ast.KindBlockquote || node.Parent().Kind() != ast.KindDocument {
			return ast.WalkContinue, nil
		}

		paragraph, ok := node.FirstChild().(*ast.Paragraph)
		if !ok {
			return ast.WalkContinue, nil
		}
		var markerText strings.Builder
		var markerNodes []*ast.Text
		for child := paragraph.FirstChild(); child != nil; child = child.NextSibling() {
			textNode, ok := child.(*ast.Text)
			if !ok {
				return ast.WalkContinue, nil
			}
			markerNodes = append(markerNodes, textNode)
			markerText.Write(textNode.Segment.Value(source))
			if textNode.SoftLineBreak() || textNode.HardLineBreak() {
				break
			}
		}
		if len(markerNodes) == 0 {
			return ast.WalkContinue, nil
		}
		label, ok := alertLabels[strings.TrimSpace(markerText.String())]
		if !ok {
			return ast.WalkContinue, nil
		}

		var segment text.Segment
		renderSource, segment = appendSegment(renderSource, label)
		labelText := ast.NewTextSegment(segment)
		lastMarker := markerNodes[len(markerNodes)-1]
		labelText.SetSoftLineBreak(lastMarker.SoftLineBreak())
		labelText.SetHardLineBreak(lastMarker.HardLineBreak())
		strong := ast.NewEmphasis(2)
		strong.AppendChild(strong, labelText)
		paragraph.ReplaceChild(paragraph, markerNodes[0], strong)
		for _, markerNode := range markerNodes[1:] {
			paragraph.RemoveChild(paragraph, markerNode)
		}
		return ast.WalkContinue, nil
	})
	return renderSource
}

func appendSegment(source []byte, value string) ([]byte, text.Segment) {
	start := len(source)
	source = append(source, value...)
	return source, text.NewSegment(start, len(source))
}

func uniquePrivateMarker(source []byte, candidate rune) []byte {
	for {
		marker := []byte(string(candidate))
		if !bytes.Contains(source, marker) {
			return marker
		}
		candidate++
	}
}

func applyDimRegions(rendered []byte, regions []dimRegion) []byte {
	for _, region := range regions {
		openAt := bytes.Index(rendered, region.open)
		if openAt < 0 {
			continue
		}
		closeRelative := bytes.Index(rendered[openAt+len(region.open):], region.close)
		if closeRelative < 0 {
			continue
		}
		closeAt := openAt + len(region.open) + closeRelative
		lineStart := bytes.LastIndexByte(rendered[:openAt], '\n') + 1

		body := make([]byte, 0, closeAt-lineStart)
		body = append(body, rendered[lineStart:openAt]...)
		body = append(body, rendered[openAt+len(region.open):closeAt]...)
		body = bytes.ReplaceAll(body, []byte("\x1b[m"), []byte("\x1b[m\x1b[2m"))
		body = bytes.ReplaceAll(body, []byte("\x1b[0m"), []byte("\x1b[0m\x1b[2m"))

		styled := make([]byte, 0, len(rendered)-len(region.open)-len(region.close)+len(body)+9)
		styled = append(styled, rendered[:lineStart]...)
		styled = append(styled, "\x1b[2m"...)
		styled = append(styled, body...)
		styled = append(styled, "\x1b[22m"...)
		styled = append(styled, rendered[closeAt+len(region.close):]...)
		rendered = styled
	}
	return rendered
}
