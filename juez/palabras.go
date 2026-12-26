package juez

import (
	"strings"
	"unicode"
)

// Comparar palabras como lo haría una persona: sin mirar acentos ni mayúsculas, y sabiendo que
// «aprobado», «aprobados» y «aprobaron» hablan de lo mismo, pero «dígitos» y «digite» no.

var sinAcento = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u",
	"à", "a", "è", "e", "ì", "i", "ò", "o", "ù", "u", "Á", "A", "É", "E", "Í", "I", "Ó", "O", "Ú", "U", "Ü", "U")

// componer junta las letras que vienen separadas de su acento (la forma «descompuesta» de Unicode).
var componer = strings.NewReplacer("a\u0301", "á", "e\u0301", "é", "i\u0301", "í", "o\u0301", "ó", "u\u0301", "ú", "u\u0308", "ü", "n\u0303", "ñ",
	"A\u0301", "Á", "E\u0301", "É", "I\u0301", "Í", "O\u0301", "Ó", "U\u0301", "Ú", "U\u0308", "Ü", "N\u0303", "Ñ")

// llano deja solo palabras en minúscula, sin acentos ni signos, separadas por un espacio.
func llano(s string) string {
	s = sinAcento.Replace(strings.ToLower(s))
	return " " + strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ") + " "
}

// Terminaciones, de la más larga a la más corta. La clase evita juntar «digit-os» con «digit-e».
var terminaciones = []struct {
	fin, clase string
	deja       int // letras que tienen que quedar
}{
	{"ieron", "verbo", 4}, {"iendo", "verbo", 4},
	{"ados", "verbo", 4}, {"adas", "verbo", 4}, {"aron", "verbo", 4}, {"ando", "verbo", 4},
	{"idos", "verbo", 4}, {"idas", "verbo", 4},
	{"ado", "verbo", 4}, {"ada", "verbo", 4}, {"ido", "verbo", 4}, {"ida", "verbo", 5},
	{"ar", "verbo", 4}, {"er", "verbo", 4}, {"ir", "verbo", 4}, {"io", "verbo", 5},
	{"es", "e", 3}, {"en", "e", 4}, {"os", "o", 3}, {"as", "o", 3},
	{"e", "e", 4}, {"o", "o", 3}, {"a", "o", 3}, {"s", "e", 3},
}

func tema(p string) (raiz, clase string) {
	for _, t := range terminaciones {
		if strings.HasSuffix(p, t.fin) && len(p)-len(t.fin) >= t.deja {
			return p[:len(p)-len(t.fin)], t.clase
		}
	}
	return p, "e"
}

// mismaPalabra dice si lo que se mostró nombra lo que se pide. Las dos van en minúscula y sin acentos.
func mismaPalabra(dicha, pedida string) bool {
	if dicha == pedida {
		return true
	}
	if len(dicha) >= 4 && len(pedida) > len(dicha)+1 && strings.HasPrefix(pedida, dicha) {
		return true // abreviada: «Prom: 7.50»
	}
	a, ca := tema(dicha)
	b, cb := tema(pedida)
	return a == b && (ca == cb || ca == "verbo" && cb == "e" || ca == "e" && cb == "verbo")
}
