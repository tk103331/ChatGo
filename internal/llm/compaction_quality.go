package llm

import (
	"regexp"
	"strings"
)

// BuildCompactionRequestWithActive is BuildCompactionRequest plus the
// persisted active-work block so the summarizer knows what work must not be
// dropped.
func BuildCompactionRequestWithActive(older []ChatMessage, activeWork string) (system, user string) {
	system, user = BuildCompactionRequest(older)
	if aw := strings.TrimSpace(activeWork); aw != "" {
		user += "\n\n当前必须保留的 active-work（请完整纳入摘要的 ## Active work 部分）：\n" + aw
	}
	return system, user
}

// EnsureActiveWork makes sure the summary contains the persisted active-work
// block. If the summarizer wrote an Active work section, it is replaced with
// the authoritative block; otherwise the block is prepended.
func EnsureActiveWork(summary, activeWork string) string {
	summary = strings.TrimSpace(summary)
	aw := strings.TrimSpace(activeWork)
	if aw == "" {
		return summary
	}
	if !strings.HasPrefix(aw, "## Active work") {
		aw = "## Active work\n" + aw
	}
	const heading = "## Active work"
	idx := strings.Index(summary, heading)
	if idx < 0 {
		if summary == "" {
			return aw
		}
		return aw + "\n\n" + summary
	}
	// Find the next level-2 heading after Active work.
	rest := summary[idx+len(heading):]
	next := -1
	for i := 0; i+3 <= len(rest); i++ {
		if strings.HasPrefix(rest[i:], "\n## ") {
			next = i
			break
		}
	}
	if next < 0 {
		return summary[:idx] + aw
	}
	return summary[:idx] + aw + rest[next:]
}

var identifierPatterns = []*regexp.Regexp{
	// URLs.
	regexp.MustCompile(`https?://[^\s)>\]，。；：、）】」]+`),
	// Relative and absolute file paths.
	regexp.MustCompile(`(?:[A-Za-z]:)?[\w.@~-]+(?:/[\w.@~-]+){1,}`),
	// Common source/config file names.
	regexp.MustCompile(`\b[\w.-]+\.(?:go|ts|tsx|js|jsx|json|yaml|yml|toml|md|py|rs|java|kt|swift|css|html|sql|sh|xml|proto)\b`),
	// Commit hashes and long hex IDs.
	regexp.MustCompile(`\b[0-9a-f]{7,40}\b`),
	// Versions.
	regexp.MustCompile(`\bv?\d+\.\d+(?:\.\d+)?(?:-[\w.-]+)?\b`),
	// ticket/issue-like identifiers.
	regexp.MustCompile(`\b[A-Z]{2,}-\d+\b`),
}

// ExtractIdentifiers pulls exact identifiers (paths, files, URLs, commits,
// versions, ticket IDs) out of a transcript so compaction can verify they
// survived summarization.
func ExtractIdentifiers(messages []ChatMessage) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(strings.TrimRight(s, ".,;:)）】"))
		if len(s) < 3 || len(s) > 200 || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, m := range messages {
		text := m.Content
		for _, tc := range m.ToolCalls {
			text += "\n" + tc.Function.Arguments
		}
		for _, re := range identifierPatterns {
			for _, match := range re.FindAllString(text, -1) {
				add(match)
				if len(out) >= 40 {
					return out
				}
			}
		}
	}
	return out
}

// EnsureIdentifiers appends any identifier missing from summary under a
// dedicated section, so paths, branches and IDs are never silently lost.
func EnsureIdentifiers(summary string, identifiers []string) string {
	summary = strings.TrimSpace(summary)
	var missing []string
	for _, id := range identifiers {
		if id == "" {
			continue
		}
		if !strings.Contains(summary, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return summary
	}
	var b strings.Builder
	if summary != "" {
		b.WriteString(summary)
		b.WriteString("\n\n")
	}
	b.WriteString("## 关键标识符（自动保留）\n")
	for _, id := range missing {
		b.WriteString("- ")
		b.WriteString(id)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

// EnsureSummarySections guarantees the four standard compaction headings are
// present, appending "无" for missing sections so consumers can rely on them.
func EnsureSummarySections(summary string) string {
	summary = strings.TrimSpace(summary)
	headings := []string{"## Active work", "## Constraints", "## Decisions", "## Context"}
	missing := make([]string, 0, len(headings))
	for _, h := range headings {
		if !strings.Contains(summary, h) {
			missing = append(missing, h)
		}
	}
	if len(missing) == 0 {
		return summary
	}
	if summary != "" {
		summary += "\n\n"
	}
	for _, h := range missing {
		summary += h + "\n无\n\n"
	}
	return strings.TrimSpace(summary)
}
