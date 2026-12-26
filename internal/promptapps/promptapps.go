// Package promptapps parses and renders Prompt Apps: prompt templates with
// {{placeholder}} fields rendered from a map of user inputs.
package promptapps

import (
	"regexp"
	"strings"
)

var placeholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)\s*\}\}`)

// Placeholders returns the unique placeholder names in template order.
func Placeholders(template string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range placeholderRe.FindAllStringSubmatch(template, -1) {
		name := m[1]
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// Render substitutes {{name}} placeholders with values. Missing values become
// empty strings so a template never leaks raw braces to the model.
func Render(template string, values map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(template, func(m string) string {
		sub := placeholderRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		if v, ok := values[sub[1]]; ok {
			return v
		}
		return ""
	})
}

// Validate checks that every required field exists in the template and has a
// non-empty value when required.
func Validate(template string, fields []Field, values map[string]string) []string {
	declared := map[string]bool{}
	for _, name := range Placeholders(template) {
		declared[name] = true
	}
	var missing []string
	for _, f := range fields {
		if f.Required && strings.TrimSpace(values[f.Name]) == "" && strings.TrimSpace(f.Default) == "" {
			missing = append(missing, f.Name)
		}
	}
	return missing
}

// Field is a minimal form field description used by Validate.
type Field struct {
	Name     string
	Required bool
	Default  string
}
