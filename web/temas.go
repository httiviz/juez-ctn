package web

import (
	"slices"
	"strings"
)

// ordenarTemas deja «Vectores,  cadenas» como «vectores, cadenas», sin repetir.
func ordenarTemas(t string) string { return strings.Join(temasDe(t), ", ") }

func temasDe(t string) []string {
	var r []string
	for _, x := range strings.FieldsFunc(t, func(c rune) bool { return c == ',' || c == ';' || c == '\n' }) {
		if x = strings.ToLower(strings.Join(strings.Fields(x), " ")); x != "" && !slices.Contains(r, x) {
			r = append(r, x)
		}
	}
	return r
}
