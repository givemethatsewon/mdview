# mdview v0.1.0 Release Report

**Markdown that belongs in the terminal**—styled, *fast*, and free from ~~browser detours~~.

> [!NOTE]
> This document is rendered from disk by `mdview`; the chart appears at this exact position.

## Release snapshot

- [x] CommonMark and GitHub-flavored Markdown
- [x] Local images resolved relative to this file
- [ ] Kitty graphics backend

1. Install with `go install .`
2. Run `mdview examples/showcase.md`

| Signal | Result | Detail |
|:--|--:|:--|
| Startup | fast | Single Go binary |
| Rendering | styled | Goldmark + Glamour |
| Images | inline | iTerm2 OSC 1337 |

### Why it stays small

- One file in, one styled document out
- No TUI, pager, runtime, or network fetches

Pipeline
: Parse once, preserve document order, then place local images.

Image backend
: Isolated behind a small interface for a future Kitty implementation.

> “Keep prose, evidence, and code together.”

```go
result, err := renderMarkdown(source, path, width)
if err != nil {
	return err
}
```

The release score is $S = 1$.[^method]

$$
T(n) = O(n)
$$

## Inline evidence

Text before the image establishes its document position.

![Latency by release](../testdata/images/latency.png)

Text after the image confirms Markdown rendering resumes beneath it. Visit <https://iterm2.com> for protocol details.  
Local paths remain portable because they resolve from the Markdown file.

---

Built for **macOS + iTerm2** with [Goldmark](https://github.com/yuin/goldmark) and Glamour.

[^method]: The score is illustrative; release verification comes from the automated test suite.
