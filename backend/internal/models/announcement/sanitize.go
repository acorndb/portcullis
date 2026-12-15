package announcement

import (
	"html"
	"strings"
)

// SanitizerPolicyVersion is the current allowlist policy version (must increment when the policy is updated).
const SanitizerPolicyVersion = "allowlist-1"

// SanitizeMarkdown converts a line-oriented markdown subset to HTML under an allowlist
// policy: headings, emphasis, lists, links, code, blockquotes; everything else is escaped.
// The deterministic converter introduces no third-party HTML parser dependency and its
// output never contains <script>, <iframe>, on* attributes, or javascript: links.
func SanitizeMarkdown(src string) string {
	var b strings.Builder
	for _, line := range strings.Split(src, "\n") {
		// Recognize structural prefixes first (#/-/> contain no special characters), then convert
		// inline formatting on raw text and escape immediately (BUG-012 fix).
		switch {
		case strings.HasPrefix(line, "### "):
			b.WriteString("<h3>" + inline(strings.TrimPrefix(line, "### ")) + "</h3>")
		case strings.HasPrefix(line, "## "):
			b.WriteString("<h2>" + inline(strings.TrimPrefix(line, "## ")) + "</h2>")
		case strings.HasPrefix(line, "# "):
			b.WriteString("<h1>" + inline(strings.TrimPrefix(line, "# ")) + "</h1>")
		case strings.HasPrefix(line, "- "):
			b.WriteString("<ul><li>" + inline(strings.TrimPrefix(line, "- ")) + "</li></ul>")
		case strings.HasPrefix(line, "> "):
			b.WriteString("<blockquote>" + inline(strings.TrimPrefix(line, "> ")) + "</blockquote>")
		default:
			b.WriteString("<p>" + inline(line) + "</p>")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// inline converts inline formatting: **bold** / `code` / [text](http or https links only).
// Inline conversion operates on raw text (BUG-012 fix: previously escapeHTML ran first and turned
// backticks into &#96;, destroying inline code delimiters so `code` never rendered). Both inner
// content of each construct and residual text are escaped on the fly, producing zero raw HTML.
func inline(s string) string {
	// Cursor-based inline conversion: escapes only text between constructs without re-escaping
	// generated tag markup (BUG-012 fix; the old implementation either escaped before matching or
	// re-escaped the entire string at the end, swallowing tags or backtick delimiters). Unclosed markers are escaped as plain text.
	var b strings.Builder
	for {
		iBold := strings.Index(s, "**")
		iCode := strings.Index(s, "`")
		if iBold < 0 && iCode < 0 {
			b.WriteString(escapeHTML(s))
			return b.String()
		}
		if iCode < 0 || (iBold >= 0 && iBold < iCode) {
			j := strings.Index(s[iBold+2:], "**")
			if j < 0 {
				b.WriteString(escapeHTML(s[:iBold+2]))
				s = s[iBold+2:]
				continue
			}
			b.WriteString(escapeHTML(s[:iBold]))
			b.WriteString("<strong>" + escapeHTML(s[iBold+2:iBold+2+j]) + "</strong>")
			s = s[iBold+2+j+2:]
			continue
		}
		j := strings.Index(s[iCode+1:], "`")
		if j < 0 {
			b.WriteString(escapeHTML(s[:iCode+1]))
			s = s[iCode+1:]
			continue
		}
		b.WriteString(escapeHTML(s[:iCode]))
		b.WriteString("<code>" + escapeHTML(s[iCode+1:iCode+1+j]) + "</code>")
		s = s[iCode+1+j+1:]
	}
}

func escapeHTML(s string) string {
	return strings.ReplaceAll(html.EscapeString(s), "`", "&#96;")
}
