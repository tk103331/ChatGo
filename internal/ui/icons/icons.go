// Package icons embeds the Lucide icons ChatGo draws.
//
// Only the icons the UI actually references are embedded. Add the matching
// SVG under svg/ before using a new name, since Must panics on a miss.
package icons

import (
	"embed"
	"path"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

//go:embed svg/*.svg
var files embed.FS

var (
	set      = load()
	svgNames = buildNames(set)
)

func buildNames(m map[string]*ui.SVG) map[*ui.SVG]string {
	out := make(map[*ui.SVG]string, len(m))
	for name, svg := range m {
		out[svg] = name
	}
	return out
}

// NameOf returns the registered name of svg (as returned by Must/Get), or "".
func NameOf(svg *ui.SVG) string {
	if svg == nil {
		return ""
	}
	return svgNames[svg]
}

func load() map[string]*ui.SVG {
	entries, err := files.ReadDir("svg")
	if err != nil {
		panic(err)
	}
	m := make(map[string]*ui.SVG, len(entries))
	for _, e := range entries {
		data, err := files.ReadFile(path.Join("svg", e.Name()))
		if err != nil {
			panic(err)
		}
		m[strings.TrimSuffix(e.Name(), ".svg")] = ui.MustParseSVG(data)
	}
	return m
}

// Get returns the icon named name.
func Get(name string) (*ui.SVG, bool) {
	s, ok := set[name]
	return s, ok
}

// Must returns the icon named name and panics when it is missing.
func Must(name string) *ui.SVG {
	s, ok := set[name]
	if !ok {
		panic("icons: no icon " + name)
	}
	return s
}

// Names lists every icon name in order.
func Names() []string {
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}
