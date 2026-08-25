package main

import (
	"bytes"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	ttgoldmark "github.com/doug/termtex/goldmark"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmrenderer "github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const markerFormat = "\ue000mdview-image-%06d\ue001"

type imageReplacement struct {
	marker []byte
	image  []byte
}

func renderMarkdown(source []byte, markdownPath string, width int) ([]byte, error) {
	return renderMarkdownWithBackend(source, markdownPath, width, itermImageBackend{})
}

func renderMarkdownWithBackend(source []byte, markdownPath string, width int, images imageBackend) ([]byte, error) {
	style := *styles.DefaultStyles[styles.DarkStyle]
	// Glamour's default definition-list arrow (U+1F836) is missing from many
	// terminal fonts. Use the widely supported right arrow instead.
	style.DefinitionDescription.BlockPrefix = "\n→ "
	ansiRenderer := ansi.NewRenderer(ansi.Options{
		WordWrap:         width,
		PreserveNewLines: true,
		Styles:           style,
	})
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.DefinitionList,
			extension.Footnote,
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	// Match Glamour's own setup order: extensions configure parsing first, then
	// its ANSI renderer replaces the extensions' default HTML renderers.
	md.SetRenderer(
		gmrenderer.NewRenderer(
			gmrenderer.WithNodeRenderers(util.Prioritized(ansiRenderer, 1000)),
		),
	)
	// Register termtex after installing Glamour's renderer so its parser remains
	// attached to this custom Goldmark pipeline. Parsing math as AST nodes
	// prevents expressions from rewriting Markdown syntax, link destinations,
	// or image paths before Goldmark sees them. The nodes are normalized to text
	// below so the rendered math participates in Glamour's block layout.
	ttgoldmark.NewMathExtension().Extend(md)
	// termtex's current multi-line block parser advances the opening line twice
	// under Goldmark 1.8, dropping the expression. This small compatible parser
	// takes precedence while termtex continues to own inline math parsing.
	md.Parser().AddOptions(
		parser.WithBlockParsers(util.Prioritized(&mathBlockParser{}, 100)),
	)

	renderSource := append([]byte(nil), source...)
	document := md.Parser().Parse(text.NewReader(renderSource))
	renderSource = transformMath(document, renderSource)
	renderSource, dimRegions := transformExtendedMarkdown(document, renderSource)
	replacements, renderSource, err := replaceLocalImages(document, renderSource, markdownPath, images)
	if err != nil {
		return nil, err
	}

	var rendered bytes.Buffer
	if err := md.Renderer().Render(&rendered, renderSource, document); err != nil {
		return nil, fmt.Errorf("render markdown: %w", err)
	}

	result := rendered.Bytes()
	for _, replacement := range replacements {
		result = bytes.ReplaceAll(result, replacement.marker, replacement.image)
	}
	result = applyDimRegions(result, dimRegions)
	return result, nil
}

func replaceLocalImages(document ast.Node, source []byte, markdownPath string, images imageBackend) ([]imageReplacement, []byte, error) {
	var replacements []imageReplacement
	cache := make(map[string][]byte)
	renderSource := append([]byte(nil), source...)

	err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || node.Kind() != ast.KindImage {
			return ast.WalkContinue, nil
		}

		imageNode := node.(*ast.Image)
		imagePath, local, err := resolveLocalImage(markdownPath, string(imageNode.Destination))
		if err != nil {
			return ast.WalkStop, err
		}
		if !local {
			return ast.WalkContinue, nil
		}

		encoded, ok := cache[imagePath]
		if !ok {
			encoded, err = images.Encode(imagePath)
			if err != nil {
				return ast.WalkStop, fmt.Errorf("load image %q: %w", imagePath, err)
			}
			cache[imagePath] = encoded
		}

		marker := uniqueMarker(renderSource, len(replacements))
		markerStart := len(renderSource)
		renderSource = append(renderSource, marker...)
		replacementNode := ast.NewTextSegment(text.NewSegment(markerStart, len(renderSource)))
		parent := imageNode.Parent()
		parent.ReplaceChild(parent, imageNode, replacementNode)
		replacements = append(replacements, imageReplacement{
			marker: marker,
			image:  append([]byte("\x1b[0m"), encoded...),
		})
		return ast.WalkSkipChildren, nil
	})
	if err != nil {
		return nil, nil, err
	}
	return replacements, renderSource, nil
}

func uniqueMarker(source []byte, index int) []byte {
	for {
		marker := []byte(fmt.Sprintf(markerFormat, index))
		if !bytes.Contains(source, marker) {
			return marker
		}
		index++
	}
}

func resolveLocalImage(markdownPath, destination string) (string, bool, error) {
	parsed, err := url.Parse(destination)
	if err != nil {
		return "", false, fmt.Errorf("parse image path %q: %w", destination, err)
	}
	if parsed.Scheme != "" || parsed.Host != "" || strings.HasPrefix(destination, "//") {
		return "", false, nil
	}
	if parsed.Path == "" {
		return "", false, nil
	}

	path, err := url.PathUnescape(parsed.Path)
	if err != nil {
		return "", false, fmt.Errorf("decode image path %q: %w", destination, err)
	}
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(markdownPath), path)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", false, fmt.Errorf("resolve image path %q: %w", destination, err)
	}
	return filepath.Clean(absolute), true, nil
}
