package juez

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// margenDe es cuánto puede diferir un decimal que devuelve una función. El profe suele anotar el
// resultado redondeado, y el alumno puede redondear el suyo a dos decimales.
func margenDe(espera float64) float64 {
	a := math.Abs(espera)
	return max(min(0.011, 0.011*a), min(0.011, margenEscrito(espera)), a*1e-6, 1e-9)
}

// margenEscrito: quien anota 7.33 puede estar redondeando 7.3333; quien anota 7.5, no.
func margenEscrito(n float64) float64 {
	_, d, _ := strings.Cut(strconv.FormatFloat(n, 'f', -1, 64), ".")
	if len(d) < 2 {
		return 0
	}
	return 0.5000001 * math.Pow10(-len(d))
}

func iguales(espera, dio any) bool {
	switch e := espera.(type) {
	case bool: // en C, verdadero es cualquier número distinto de cero
		switch d := dio.(type) {
		case bool:
			return d == e
		case int64:
			return (d != 0) == e
		}
		return false
	case int64:
		switch d := dio.(type) {
		case int64:
			return d == e
		case bool:
			return d == (e != 0) && (e == 0 || e == 1)
		case float64: // en Python, 6/2 da 3.0
			return d == float64(e)
		}
		return false
	case float64:
		switch d := dio.(type) {
		case float64:
			return math.Abs(d-e) <= margenDe(e)
		case int64:
			return iguales(e, float64(d))
		}
		return false
	case uint64: // solo lo que no entra en int64
		d, ok := dio.(uint64)
		return ok && d == e
	case registro:
		d, ok := dio.(registro)
		return ok && iguales(any(e.valores), any(d.valores))
	case string:
		d, ok := dio.(string)
		return ok && d == e
	case []any:
		d, ok := dio.([]any)
		if !ok || len(d) != len(e) {
			return false
		}
		for i := range e {
			if !iguales(e[i], d[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// numerosDe junta los números de un texto. coma: leer «7,50» como siete y medio.
func numerosDe(s string, coma bool) []trozo {
	return slices.DeleteFunc(trozos(s, coma), func(t trozo) bool { return !t.esNumero() })
}

// revisarUltimos compara los últimos números que mostró un programa. Devuelve "" si están bien.
// Solo cuentan los últimos: antes pueden estar los números de los carteles, como «Nota 1:».
func revisarUltimos(espera []float64, salida string) string {
	var dio []trozo
	for _, coma := range []bool{true, false} {
		if dio = numerosDe(salida, coma); len(dio) < len(espera) {
			continue
		}
		dio = dio[len(dio)-len(espera):]
		if sonEsos(dio, espera, false) {
			return ""
		}
	}
	if len(dio) < len(espera) {
		return cuantos(valores(dio))
	}
	return lista(aCualquiera(valores(dio)))
}

func valores(ts []trozo) []float64 {
	r := make([]float64, len(ts))
	for i, t := range ts {
		r[i] = t.numero
	}
	return r
}

// sonEsos compara números mostrados con los esperados, uno a uno.
func sonEsos(ts []trozo, espera []float64, sinOrden bool) bool {
	if sinOrden {
		ts, espera = slices.Clone(ts), slices.Clone(espera)
		slices.SortFunc(ts, func(a, b trozo) int { return cmp.Compare(a.numero, b.numero) })
		slices.Sort(espera)
	}
	for i, x := range espera {
		if !valeComo(ts[i], x, 0) {
			return false
		}
	}
	return true
}

func lista(v []any) string { return strings.Trim(Mostrar(v), "[]") }

func cuantos(v []float64) string {
	if len(v) == 0 {
		return "ningún número"
	}
	r := make([]any, len(v))
	for i, x := range v {
		r[i] = x
	}
	return "solo " + lista(r)
}
