package juez

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Lo que pide la consigna sobre el código («usa: strcmp») se responde con la ficha del
// compilador: qué funciones hay y cuáles se alcanzan de verdad desde main o desde la función que
// se prueba. Nombrar strcmp en un comentario, o en una función que nadie llama, no cuenta.

var (
	reCuantas = regexp.MustCompile(`^(\d+) funci`)
	reReserva = regexp.MustCompile(`^(?:if|else|for|while|do|switch|break|continue|goto|struct|union|enum|typedef|return|def|class|in|try|with|lambda)$`)
)

func nombreExigencia(x string) string {
	if no, ok := strings.CutPrefix(x, "no "); ok {
		return nombreExigencia(no)
	}
	switch {
	case strings.HasPrefix(x, "recursi"):
		return "recursividad (una función que se llama a sí misma)"
	case strings.HasPrefix(x, "variables globales"):
		return x
	case reCuantas.MatchString(x) || strings.HasPrefix(x, "procedimiento"):
		return strings.Replace(strings.Replace(x, "procedimiento", "un procedimiento (una función void)", 1), "1 funciones", "1 función", 1)
	}
	var r []string
	for _, p := range strings.Split(x, "|") {
		if p = strings.TrimSpace(p); !reReserva.MatchString(p) {
			p += "()"
		}
		r = append(r, p)
	}
	return strings.Join(r, " o ")
}

func cumple(e *Ejercicio, exige string, fi *ficha, codigo string) (bool, string) {
	if no, ok := strings.CutPrefix(exige, "no "); ok {
		if usa, _ := cumple(e, no, fi, codigo); usa {
			if strings.HasPrefix(no, "variables") || strings.HasPrefix(no, "recursi") {
				return false, "la consigna pide que lo resuelvas sin " + nombreExigencia(no)
			}
			return false, "la consigna pide que lo resuelvas sin esa función"
		}
		return true, ""
	}
	if fi == nil {
		fi = &ficha{}
	}
	raices := []string{"main"}
	if len(e.Funciones) > 0 {
		raices = funcionesUsadas(e)
	}
	usa := fi.alcanza(raices...)
	enUso := func(f funcionReal) bool {
		return f.Nombre != "main" && (usa[f.Nombre] || slices.Contains(raices, f.Nombre))
	}
	switch m := reCuantas.FindStringSubmatch(exige); {
	case m != nil:
		n, _ := strconv.Atoi(m[1])
		hay := 0
		for _, f := range fi.Funciones {
			hay += btoi(enUso(f))
		}
		return hay >= n, siFalla(hay >= n, fmt.Sprintf("encontré %d funciones tuyas en uso, además de main, y se piden %d", hay, n))
	case strings.HasPrefix(exige, "procedimiento"):
		ok := slices.ContainsFunc(fi.Funciones, func(f funcionReal) bool { return f.Vuelve.K == "void" && enUso(f) })
		return ok, siFalla(ok, "no encontré ninguna función void que se use. Un procedimiento es una función que hace algo y no devuelve nada")
	case strings.HasPrefix(exige, "recursi"):
		ok := slices.ContainsFunc(fi.Funciones, func(f funcionReal) bool { return enUso(f) && fi.alcanza(f.Nombre)[f.Nombre] })
		return ok, siFalla(ok, "no encontré ninguna función que se llame a sí misma")
	case strings.HasPrefix(exige, "variables globales"):
		ok := len(fi.Globales) > 0
		return ok, siFalla(ok, "no encontré ninguna variable declarada afuera de las funciones")
	}
	limpio := limpiarC(codigo)
	for _, f := range strings.Split(exige, "|") {
		f = strings.TrimSpace(f)
		if usa[f] || reReserva.MatchString(f) && regexp.MustCompile(`\b`+f+`\b`).MatchString(limpio) {
			return true, ""
		}
	}
	return false, "no encontré " + nombreExigencia(exige) + " en lo que hace tu programa"
}

func siFalla(ok bool, texto string) string {
	if ok {
		return ""
	}
	return texto
}
