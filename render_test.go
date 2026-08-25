package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	inlineImagePattern = regexp.MustCompile("\\x1b]1337;[^\\x07]*\\x07")
	sgrPattern         = regexp.MustCompile("\\x1b\\[[0-9;]*m")
)

func TestRenderMarkdownPlacesLocalImagesInDocumentOrder(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.png")
	second := filepath.Join(dir, "second image.png")
	writeTestFile(t, first, []byte("first-image"))
	writeTestFile(t, second, []byte("second-image"))

	source := []byte("# Report\n\nBefore first.\n\n![first](first.png)\n\nBetween images.\n\n![second](second%20image.png)\n\nAfter second.\n")
	output, err := renderMarkdown(source, filepath.Join(dir, "report.md"), 80)
	if err != nil {
		t.Fatal(err)
	}

	assertOrdered(t, output,
		[]byte("Before"),
		[]byte("name="+base64.StdEncoding.EncodeToString([]byte("first.png"))),
		[]byte("Between"),
		[]byte("name="+base64.StdEncoding.EncodeToString([]byte("second image.png"))),
		[]byte("After"),
	)
	if got := bytes.Count(output, []byte("\x1b]1337;File=")); got != 2 {
		t.Fatalf("got %d inline images, want 2", got)
	}
	if bytes.Contains(output, []byte("![first]")) || bytes.Contains(output, []byte("first.png")) {
		t.Fatalf("rendered output leaked Markdown image syntax or path: %q", output)
	}
}

func TestRenderMarkdownResolvesImagesRelativeToMarkdown(t *testing.T) {
	dir := t.TempDir()
	docDir := filepath.Join(dir, "docs")
	imageDir := filepath.Join(dir, "figures")
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(imageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(imageDir, "plot.png"), []byte("plot"))

	output, err := renderMarkdown(
		[]byte("Before\n\n![plot](../figures/plot.png)\n\nAfter\n"),
		filepath.Join(docDir, "report.md"),
		80,
	)
	if err != nil {
		t.Fatal(err)
	}
	assertOrdered(t, output, []byte("Before"), []byte("\x1b]1337;File="), []byte("After"))
}

func TestRenderMarkdownDoesNotTreatCodeOrRemoteURLsAsLocalImages(t *testing.T) {
	dir := t.TempDir()
	source := []byte("```markdown\n![not parsed](missing.png)\n```\n\n![remote](https://example.com/image.png)\n")
	output, err := renderMarkdown(source, filepath.Join(dir, "report.md"), 80)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(output, []byte("\x1b]1337;File=")) {
		t.Fatalf("unexpected inline image sequence: %q", output)
	}
	if !bytes.Contains(output, []byte("missing.png")) || !bytes.Contains(output, []byte("example.com")) {
		t.Fatalf("expected code and remote URL to remain rendered: %q", output)
	}
}

func TestRenderMarkdownReportsMissingLocalImage(t *testing.T) {
	dir := t.TempDir()
	_, err := renderMarkdown(
		[]byte("![missing](missing.png)\n"),
		filepath.Join(dir, "report.md"),
		80,
	)
	if err == nil || !strings.Contains(err.Error(), "missing.png") {
		t.Fatalf("got error %v, want missing image path", err)
	}
}

func TestITermImageSequence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tiny.png")
	writeTestFile(t, path, []byte{0x00, 0x01, 0x02})

	sequence, err := (itermImageBackend{}).Encode(path)
	if err != nil {
		t.Fatal(err)
	}
	wantStart := "\x1b]1337;File=name=" + base64.StdEncoding.EncodeToString([]byte("tiny.png")) + ";size=3;width=auto;height=auto;preserveAspectRatio=1;inline=1:"
	if !bytes.HasPrefix(sequence, []byte(wantStart)) {
		t.Fatalf("sequence prefix = %q, want prefix %q", sequence, wantStart)
	}
	if !bytes.HasSuffix(sequence, []byte("AAEC\a")) {
		t.Fatalf("sequence suffix = %q, want base64 data followed by BEL", sequence)
	}
}

func TestMarkdownPipelineAcceptsReplaceableImageBackend(t *testing.T) {
	dir := t.TempDir()
	imagePath := filepath.Join(dir, "plot.png")
	writeTestFile(t, imagePath, []byte("unused by stub"))
	backend := &stubImageBackend{sequence: []byte("<BACKEND-IMAGE>")}

	output, err := renderMarkdownWithBackend(
		[]byte("Before\n\n![plot](plot.png)\n\nAfter\n"),
		filepath.Join(dir, "report.md"),
		80,
		backend,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(backend.paths) != 1 || backend.paths[0] != imagePath {
		t.Fatalf("backend paths = %q, want [%q]", backend.paths, imagePath)
	}
	assertOrdered(t, output, []byte("Before"), backend.sequence, []byte("After"))
}

func TestFixtureReportPreservesFormattingAroundImages(t *testing.T) {
	source, err := os.ReadFile("testdata/report.md")
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderMarkdown(source, "testdata/report.md", 100)
	if err != nil {
		t.Fatal(err)
	}

	plain := inlineImagePattern.ReplaceAll(output, []byte("<IMAGE>"))
	plain = sgrPattern.ReplaceAll(plain, nil)
	for _, expected := range []string{
		"mdview Performance Report",
		"## Highlights",
		"• Median latency fell by 34%.",
		"Release",
		"│",
		"for _, concurrency := range",
		"a² + b² = c²",
		"ℹ NOTE",
		"synthetic fixture data",
	} {
		if !bytes.Contains(plain, []byte(expected)) {
			t.Errorf("rendered fixture is missing %q", expected)
		}
	}
	if got := bytes.Count(plain, []byte("<IMAGE>")); got != 2 {
		t.Fatalf("got %d rendered fixture images, want 2", got)
	}
	assertOrdered(t, plain,
		[]byte("The first chart appears"),
		[]byte("<IMAGE>"),
		[]byte("The latest release"),
		[]byte("Text immediately before the second image"),
		[]byte("<IMAGE>"),
		[]byte("Text immediately after the second image"),
		[]byte("## Extended Markdown"),
		[]byte("a² + b² = c²"),
		[]byte("ℹ NOTE"),
		[]byte("deterministic examples"),
	)
}

func TestShowcaseRendersReleaseFeaturesInDocumentOrder(t *testing.T) {
	source, err := os.ReadFile("examples/showcase.md")
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderMarkdown(source, "examples/showcase.md", 100)
	if err != nil {
		t.Fatal(err)
	}

	plain := inlineImagePattern.ReplaceAll(output, []byte("<IMAGE>"))
	plain = sgrPattern.ReplaceAll(plain, nil)
	if got := bytes.Count(plain, []byte("<IMAGE>")); got != 1 {
		t.Fatalf("showcase rendered %d images, want 1", got)
	}
	assertOrdered(t, plain,
		[]byte("mdview v0.1.0 Release Report"),
		[]byte("ℹ NOTE"),
		[]byte("Release snapshot"),
		[]byte("[✓] CommonMark"),
		[]byte("Signal"),
		[]byte("Why it stays small"),
		[]byte("→ Parse once, preserve document order"),
		[]byte("Keep prose, evidence, and code together"),
		[]byte("renderMarkdown(source, path, width)"),
		[]byte("S = 1.¹"),
		[]byte("T(n) = O(n)"),
		[]byte("Text before the image"),
		[]byte("<IMAGE>"),
		[]byte("Text after the image"),
		[]byte("automated test suite"),
	)
	if bytes.Contains(plain, []byte("🠶")) {
		t.Fatal("showcase contains Glamour's font-dependent definition-list arrow")
	}
}

func TestMathRendersInlineAndDisplayWithoutTouchingCodeOrCurrency(t *testing.T) {
	source := []byte("Inline $a^2 + b^2 = c^2$ and $\\alpha + \\beta$.\n\n$$\n\\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}\n$$\nText immediately after display math.\n\n`$code^2$` costs $20,000 and $30,000.\n")
	output, err := renderMarkdown(source, "math.md", 100)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	for _, expected := range []string{"a² + b² = c²", "α + β", "±", "√", "Text immediately after display math.", "$code^2$", "$20,000 and $30,000"} {
		if !bytes.Contains(plain, []byte(expected)) {
			t.Errorf("math output is missing %q:\n%s", expected, plain)
		}
	}
}

func TestMathPreservesMarkdownStructureAndDestinations(t *testing.T) {
	dir := t.TempDir()
	imageName := "plot$a^2$.png"
	imagePath := filepath.Join(dir, imageName)
	writeTestFile(t, imagePath, []byte("image"))
	backend := &stubImageBackend{sequence: []byte("<IMAGE>")}
	source := []byte("About ~5 and $x^2$.\n\n- $\\frac{a}{b}$ after\n\n> Quoted $y^2$.\n\n[linked](https://example.com/plot$a^2$.png)\n\n![plot](plot$a^2$.png)\n")

	output, err := renderMarkdownWithBackend(source, filepath.Join(dir, "report.md"), 100, backend)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	for _, expected := range []string{"~5", "x²", "b after", "Quoted y²", "https://example.com/plot$a^2$.png"} {
		if !bytes.Contains(plain, []byte(expected)) {
			t.Errorf("math output is missing %q:\n%s", expected, plain)
		}
	}
	if len(backend.paths) != 1 || backend.paths[0] != imagePath {
		t.Fatalf("image paths = %q, want [%q]", backend.paths, imagePath)
	}
}

func TestDisplayMathRendersInsideListsAndBlockquotes(t *testing.T) {
	source := []byte("- List before.\n\n  $$\n  x^2\n  $$\n\n  List after.\n\n> Quote before.\n>\n> $$\n> y^2\n> $$\n>\n> Quote after.\n")
	output, err := renderMarkdown(source, "containers.md", 100)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	assertOrdered(t, plain,
		[]byte("List before."),
		[]byte("x²"),
		[]byte("List after."),
		[]byte("Quote before."),
		[]byte("y²"),
		[]byte("Quote after."),
	)
}

func TestInlineImagesDoNotForceLineBreaks(t *testing.T) {
	dir := t.TempDir()
	imagePath := filepath.Join(dir, "plot.png")
	writeTestFile(t, imagePath, []byte("image"))
	backend := &stubImageBackend{sequence: []byte("<IMAGE>")}
	source := []byte("before ![plot](plot.png) after\n\n| Result |\n| --- |\n| table before ![plot](plot.png) table after |\n")

	output, err := renderMarkdownWithBackend(source, filepath.Join(dir, "report.md"), 200, backend)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	for _, expected := range []string{"before <IMAGE> after", "table before <IMAGE> table after"} {
		if !bytes.Contains(plain, []byte(expected)) {
			t.Errorf("inline image layout is missing %q:\n%s", expected, plain)
		}
	}
}

func TestStandaloneImageKeepsBlockSeparation(t *testing.T) {
	dir := t.TempDir()
	imagePath := filepath.Join(dir, "plot.png")
	writeTestFile(t, imagePath, []byte("image"))
	backend := &stubImageBackend{sequence: []byte("<IMAGE>")}
	source := []byte("before\n\n![plot](plot.png)\n\nafter\n")

	output, err := renderMarkdownWithBackend(source, filepath.Join(dir, "report.md"), 100, backend)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	assertWhitespaceBetween(t, plain, "<IMAGE>", "after")
}

func TestLooseListAndFootnoteParagraphsKeepSeparators(t *testing.T) {
	source := []byte("- First paragraph.\n\n  Second paragraph.\n\n1. Ordered first.\n\n   Ordered second.\n\nClaim.[^note]\n\n[^note]: Footnote first.\n\n    Footnote second.\n")
	output, err := renderMarkdown(source, "loose.md", 100)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	assertWhitespaceBetween(t, plain, "First paragraph.", "Second paragraph.")
	assertWhitespaceBetween(t, plain, "Ordered first.", "Ordered second.")
	assertWhitespaceBetween(t, plain, "Footnote first.", "Footnote second.")
}

func TestFootnotesRenderReferenceAndDefinition(t *testing.T) {
	source := []byte("A measured claim.[^method]\n\n[^method]: Supporting detail.\n")
	output, err := renderMarkdown(source, "footnote.md", 80)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	assertOrdered(t, plain, []byte("A measured claim.¹"), []byte("1. Supporting detail."))
	definitionAt := bytes.Index(output, []byte("Supporting"))
	if definitionAt < 0 || bytes.LastIndex(output[:definitionAt], []byte("\x1b[2m")) < 0 ||
		bytes.Index(output[definitionAt:], []byte("\x1b[22m")) < 0 {
		t.Fatalf("footnote definition is not enclosed by ANSI dim styling: %q", output)
	}
}

func TestSuperscriptFootnoteReferenceSupportsMultipleDigits(t *testing.T) {
	if got, want := superscriptNumber(120), "¹²⁰"; got != want {
		t.Fatalf("superscriptNumber(120) = %q, want %q", got, want)
	}
}

func TestGitHubAlertsRenderFiveTopLevelTypes(t *testing.T) {
	source := []byte("> [!NOTE]\n> Note body.\n\n> [!TIP]\n> Tip body.\n\n> [!IMPORTANT]\n> Important body.\n\n> [!WARNING]\n> Warning body.\n\n> [!CAUTION]\n> Caution body.\n\n```md\n> [!NOTE]\n```\n")
	output, err := renderMarkdown(source, "alerts.md", 100)
	if err != nil {
		t.Fatal(err)
	}
	plain := sgrPattern.ReplaceAll(output, nil)
	for _, expected := range []string{"ℹ NOTE", "✓ TIP", "◆ IMPORTANT", "⚠ WARNING", "✖ CAUTION"} {
		if !bytes.Contains(plain, []byte(expected)) {
			t.Errorf("alert output is missing %q:\n%s", expected, plain)
		}
	}
	if got := bytes.Count(plain, []byte("[!NOTE]")); got != 1 {
		t.Errorf("got %d literal code-block alert markers, want 1", got)
	}
}

func writeTestFile(t *testing.T, path string, contents []byte) {
	t.Helper()
	if err := os.WriteFile(path, contents, 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertOrdered(t *testing.T, output []byte, needles ...[]byte) {
	t.Helper()
	position := 0
	for _, needle := range needles {
		next := bytes.Index(output[position:], needle)
		if next < 0 {
			t.Fatalf("did not find %q after byte %d in output:\n%s", needle, position, output)
		}
		position += next + len(needle)
	}
}

func assertWhitespaceBetween(t *testing.T, output []byte, first, second string) {
	t.Helper()
	firstAt := bytes.Index(output, []byte(first))
	if firstAt < 0 {
		t.Fatalf("output is missing %q:\n%s", first, output)
	}
	betweenStart := firstAt + len(first)
	secondRelative := bytes.Index(output[betweenStart:], []byte(second))
	if secondRelative < 0 {
		t.Fatalf("output is missing %q after %q:\n%s", second, first, output)
	}
	if !bytes.Contains(output[betweenStart:betweenStart+secondRelative], []byte("\n")) {
		t.Fatalf("output concatenated %q and %q:\n%s", first, second, output)
	}
}

type stubImageBackend struct {
	sequence []byte
	paths    []string
}

func (b *stubImageBackend) Encode(path string) ([]byte, error) {
	b.paths = append(b.paths, path)
	return b.sequence, nil
}
