package juez

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

// Las pistas salen de comparar lo que dio con lo que tenía que dar. Solo se dan cuando la
// diferencia tiene una causa reconocible: es preferible no decir nada antes que confundir.

// Las variables sin inicializar arrancan con este valor (ver -ftrivial-auto-var-init en compilar.go).
const basura = -16843010

const basuraLarga = -72340172838076674 // la misma, en un long long

func esBasura(n float64) bool {
	return math.Abs(n-basura) < 2e6 || math.Abs(n-basuraLarga) < 1e15 || math.Abs(n) > 1e30 || math.IsNaN(n)
}

func pistaNumero(espera, dio float64) string {
	switch {
	case math.IsInf(dio, 0):
		return "da infinito: hay una división por cero"
	case math.IsNaN(dio):
		return "da NaN, que no es ningún número: sale de dividir 0 por 0 o de usar una variable sin valor inicial"
	case esBasura(dio):
		return "ese número es basura de la memoria: hay una variable que usás sin darle un valor inicial, como int total = 0"
	case espera != math.Trunc(espera) && (dio == math.Trunc(espera) || dio == math.Round(espera)):
		return "se pierden los decimales: si dividís dos int, el resultado es int. Convertí uno con (float) y mostralo con %.2f"
	case dio == espera+1:
		return "te da uno de más: fijate si un ciclo da una vuelta extra o si contás algo que no va"
	case dio == espera-1:
		return "te da uno de menos: fijate dónde empieza y dónde termina el ciclo, o si te falta contar algún caso"
	case dio == -espera && espera != 0:
		return "tiene el signo cambiado"
	case dio == 0:
		return "da 0: fijate si la cuenta se guarda y si la condición se cumple alguna vez"
	}
	return ""
}

func pistaTexto(espera, dio, entro string) string {
	rev := []rune(espera)
	slices.Reverse(rev)
	switch {
	case strings.TrimRight(dio, "\n") == espera:
		return "te sobra el salto de línea del final"
	case dio == entro:
		return "el texto quedó igual que al principio: la función no lo cambió"
	case strings.EqualFold(espera, dio):
		return "las letras están bien, pero cambian mayúsculas y minúsculas"
	case strings.TrimSpace(dio) == strings.TrimSpace(espera):
		return "sobran o faltan espacios al principio o al final"
	case sinEspacios(dio) == sinEspacios(espera):
		return "las letras están bien, pero cambian los espacios"
	case string(rev) == dio && len(espera) > 1:
		return "está al revés"
	case dio == "":
		return "quedó vacío: fijate si pusiste el '\\0' al principio en vez de al final"
	case strings.HasPrefix(espera, dio):
		return "se corta antes: falta «" + espera[len(dio):] + "»"
	case strings.HasPrefix(dio, espera):
		return "sobra «" + dio[len(espera):] + "» al final: revisá dónde ponés el '\\0'"
	}
	return ""
}

func sinEspacios(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func pistaVector(espera, dio, entro []any) string {
	igual := func(a, b []any) bool { return iguales(any(a), any(b)) }
	rev := slices.Clone(espera)
	slices.Reverse(rev)
	switch {
	case len(espera) == 0 || len(dio) != len(espera):
		return ""
	case entro != nil && igual(entro, dio):
		return "el vector quedó igual que al principio: la función no lo cambió"
	case igual(rev, dio):
		return "está ordenado al revés: fijate el < o el > de la comparación"
	}
	clave := func(v []any) []string {
		r := make([]string, len(v))
		for i, x := range v {
			r[i] = Mostrar(x)
		}
		slices.Sort(r)
		return r
	}
	if slices.Equal(clave(espera), clave(dio)) {
		mal := 0
		for i := range espera {
			if !iguales(espera[i], dio[i]) {
				mal++
			}
		}
		if mal <= 3 && len(espera) > 4 {
			return "casi: están todos los valores, pero algunos quedaron sin ordenar. Fijate cuántas vueltas da cada ciclo"
		}
		return "están todos los valores, pero en otro orden"
	}
	for _, x := range dio {
		if n, ok := numeroDato(x); ok && esBasura(n) {
			return pistaNumero(0, n)
		}
	}
	return "hay valores que se perdieron o se repitieron: al intercambiar hace falta una variable auxiliar"
}

// pistaValor elige la explicación según el tipo de dato.
func pistaValor(espera, dio, entro any) string {
	switch e := espera.(type) {
	case bool:
		if e {
			return "tenía que dar verdadero (distinto de 0) y dio falso"
		}
		return "tenía que dar falso (0) y dio verdadero"
	case int64:
		if d, ok := dio.(int64); ok {
			return pistaNumero(float64(e), float64(d))
		}
	case float64:
		switch d := dio.(type) {
		case float64:
			return pistaNumero(e, d)
		case int64:
			return pistaNumero(e, float64(d))
		}
	case string:
		if d, ok := dio.(string); ok {
			t, _ := entro.(string)
			if entro == nil {
				t = "\x00"
			}
			return pistaTexto(e, d, t)
		}
		switch dio.(type) {
		case nil:
			return "la función devolvió NULL: fijate que haga return de un texto en todos los casos"
		case sinFin:
			return "los textos terminan con '\\0': ponelo después de la última letra"
		case invalido:
			return "si el texto está en un vector declarado adentro de la función, desaparece cuando termina. Declaralo static o pedí la memoria con malloc"
		}
		return "la función no devolvió un texto"
	case []any:
		if d, ok := dio.([]any); ok {
			t, _ := entro.([]any)
			return pistaVector(e, d, t)
		}
	}
	return ""
}
