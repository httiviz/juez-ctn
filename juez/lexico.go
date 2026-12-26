package juez

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Los alumnos guardan el código con cualquier editor. Acá se lo deja siempre igual antes de
// compilar: en UTF-8, con renglones de Linux y terminado en Enter.

// raros1252 son las letras que Windows pone donde Latin-1 no tiene nada.
var raros1252 = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

func normalizar(codigo string) string {
	b := []byte(codigo)
	switch {
	case bytes.HasPrefix(b, []byte("\xef\xbb\xbf")):
		b = b[3:]
	case bytes.HasPrefix(b, []byte("\xff\xfe")), bytes.HasPrefix(b, []byte("\xfe\xff")): // «Unicode» del Bloc de notas
		var orden binary.ByteOrder = binary.LittleEndian
		if b[0] == 0xfe {
			orden = binary.BigEndian
		}
		var u []uint16
		for b = b[2:]; len(b) >= 2; b = b[2:] {
			u = append(u, orden.Uint16(b))
		}
		b = []byte(string(utf16.Decode(u)))
	}
	if !utf8.Valid(b) { // Dev-C++ y Code::Blocks guardan en Windows-1252
		var r strings.Builder
		for _, c := range b {
			if c >= 0x80 && c < 0xa0 {
				r.WriteRune(raros1252[c-0x80])
			} else {
				r.WriteRune(rune(c))
			}
		}
		b = []byte(r.String())
	}
	s := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(b))
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

// limpiarC tapa con espacios los comentarios y lo que está entre comillas. Todo lo demás queda en
// el mismo lugar, así que las posiciones valen también para el código original.
func limpiarC(s string) string {
	b := []byte(s)
	tapar := func(desde, hasta int) {
		for i := desde; i < min(hasta, len(b)); i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	for i := 0; i < len(b); {
		switch c := b[i]; {
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			j := i
			for j < len(b) && (b[j] != '\n' || b[j-1] == '\\') {
				j++
			}
			tapar(i, j)
			i = j
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			j := len(b)
			if k := strings.Index(s[i+2:], "*/"); k >= 0 {
				j = i + 2 + k + 2
			}
			tapar(i, j)
			i = j
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(b) && b[j] != c && b[j] != '\n' {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			tapar(i+1, j)
			i = j + 1
		default:
			i++
		}
	}
	return string(b)
}

var (
	reInclude   = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:include|include_next|import)\b[ \t]*(?:<([^>\n]*)>|"([^"\n]*)")`)
	reLineaFija = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:line\b|\d)`)
	reEmbed     = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*embed\b`)
	reAsm       = regexp.MustCompile(`\b(?:asm|__asm|__asm__)\b`)
	reCpp       = regexp.MustCompile(`^(?:iostream|string|vector|map|algorithm|fstream|iomanip|cmath|cstdio|cstdlib|cstring|bits/stdc\+\+\.h|iostream\.h)$`)
)

func lineaDe(s string, i int) int { return 1 + strings.Count(s[:i], "\n") }

// tipograficas son las que ponen Word y WhatsApp en lugar de las comunes.
func tipografica(r rune) string {
	switch {
	case strings.ContainsRune("“”„‟«»″", r):
		return `comillas de Word (` + string(r) + `): cambialas por comillas comunes "`
	case strings.ContainsRune("‘’‚‛′´`", r):
		return `comillas de Word (` + string(r) + `): cambialas por la comilla simple común '`
	case strings.ContainsRune("‐‑‒–—―−", r):
		return `una raya de Word (` + string(r) + `): cambiala por el signo menos -`
	case r == '…':
		return `puntos suspensivos de Word (…): borralos o escribí tres puntos`
	case r == '\u00a0' || r == '\u202f' || r == '\u2007' || r == '\u3000' || r >= '\u2000' && r <= '\u200a':
		return `un espacio invisible especial: borralo y volvé a tocar la barra espaciadora`
	case r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\u2060' || r == '\ufeff' || r == '\u200e' || r == '\u200f' || r == '\u00ad':
		return `un carácter invisible: borralo y volvé a escribir esa parte`
	}
	return ""
}

// revisarFuente encuentra antes de compilar lo que gcc explica mal, y lo que no tiene por qué
// estar en una entrega. No es lo que cuida al juez: de eso se encarga el contenedor.
func revisarFuente(codigo string, estricto bool) (errores, avisos []Aviso) {
	if i := strings.IndexByte(codigo, 0); i >= 0 {
		return []Aviso{{Texto: "esto no es un archivo de texto con código C", Ayuda: "Fijate de subir el archivo .c y no el programa ya compilado (.exe)."}}, nil
	}
	limpio := limpiarC(codigo)
	ultima := 0
	for i, r := range limpio {
		if r < 128 {
			continue
		}
		linea := lineaDe(limpio, i)
		if que := tipografica(r); que != "" && linea != ultima && len(errores) < 6 {
			ultima = linea
			columna := 1 + utf8.RuneCountInString(limpio[strings.LastIndexByte(limpio[:i], '\n')+1:i])
			errores = append(errores, Aviso{Linea: linea, Texto: fmt.Sprintf("en la columna %d pegaste %s", columna, que),
				Ayuda: "Pasa al copiar código de Word, de un PDF o de WhatsApp."})
		}
	}
	for _, m := range reInclude.FindAllStringSubmatchIndex(codigo, -1) {
		if limpio[m[0]:m[0]+1] != codigo[m[0]:m[0]+1] || !strings.Contains(limpio[m[0]:m[1]], "#") {
			continue // está adentro de un comentario
		}
		var nombre string
		if m[2] >= 0 {
			nombre = codigo[m[2]:m[3]]
		} else {
			nombre = codigo[m[4]:m[5]]
		}
		linea := lineaDe(codigo, m[0]+strings.IndexByte(codigo[m[0]:m[1]], '#'))
		switch nombre = strings.TrimSpace(nombre); {
		case strings.HasPrefix(nombre, "/") || strings.Contains(nombre, "..") || strings.Contains(nombre, ":"):
			errores = append(errores, Aviso{Linea: linea, Texto: "solo se puede incluir una biblioteca de C, por ejemplo #include <stdio.h>"})
		case reCpp.MatchString(nombre):
			errores = append(errores, Aviso{Linea: linea, Texto: "eso es de C++, y este ejercicio es en C", Ayuda: "En C se usa #include <stdio.h>, con printf y scanf en vez de cout y cin."})
		case (nombre == "conio.h" || nombre == "windows.h") && estricto:
			errores = append(errores, Aviso{Linea: linea, Texto: nombre + " solo existe en Windows, y este ejercicio pide C que ande en cualquier lado", Ayuda: "Sacala, junto con las funciones que usás de ahí."})
		case nombre == "conio.h" || nombre == "windows.h":
			avisos = append(avisos, Aviso{Linea: linea, Texto: nombre + " solo existe en Windows", Ayuda: "El juez hace de cuenta que está y que se tocó Enter, pero en otra computadora no va a compilar."})
		}
	}
	for _, x := range []struct {
		re           *regexp.Regexp
		texto, ayuda string
	}{
		{reLineaFija, "sacá la directiva #line: cambia los números de renglón y no se te puede explicar dónde está cada error", ""},
		{reEmbed, "acá no se puede usar #embed", ""},
		{reAsm, "acá no se puede usar ensamblador (asm): el ejercicio es en C", ""},
	} {
		if m := x.re.FindStringIndex(limpio); m != nil {
			hasta := m[0] + strings.IndexFunc(limpio[m[0]:m[1]], func(r rune) bool { return !unicode.IsSpace(r) })
			errores = append(errores, Aviso{Linea: lineaDe(limpio, hasta), Texto: x.texto, Ayuda: x.ayuda})
		}
	}
	if len(errores) > 0 {
		slices.SortStableFunc(errores, func(a, b Aviso) int { return a.Linea - b.Linea })
		return errores, nil
	}
	if m := regexp.MustCompile(`\bfflush\s*\(\s*stdin\s*\)`).FindStringIndex(limpio); m != nil {
		a := Aviso{Linea: lineaDe(limpio, m[0]), Texto: "fflush(stdin) solo funciona en Windows", Ayuda: "Acá anda igual que ahí. Para que ande en cualquier lado, usá while (getchar() != '\\n');"}
		if estricto {
			a.Ayuda = "En este ejercicio no hace nada. Usá while (getchar() != '\\n');"
		}
		avisos = append(avisos, a)
	}
	return nil, avisos
}

// llaveAbierta dice en qué renglón está la llave que nunca se cierra, o 0.
func llaveAbierta(codigo string) int {
	var abiertas []int
	limpio := limpiarC(codigo)
	for i := range len(limpio) {
		switch limpio[i] {
		case '{':
			abiertas = append(abiertas, i)
		case '}':
			if len(abiertas) == 0 {
				return 0
			}
			abiertas = abiertas[:len(abiertas)-1]
		}
	}
	if len(abiertas) == 0 {
		return 0
	}
	// La que falta es la más de adentro que no cierra a la altura de su sangría; si no se puede
	// saber, la última que quedó abierta.
	sangria := func(i int) int {
		c := limpio[strings.LastIndexByte(limpio[:i], '\n')+1:]
		return len(c) - len(strings.TrimLeft(c, " \t"))
	}
	var pila []int
	for i := range len(limpio) {
		switch limpio[i] {
		case '{':
			pila = append(pila, i)
		case '}':
			a := pila[len(pila)-1]
			if lineaDe(limpio, a) != lineaDe(limpio, i) && sangria(a) > sangria(i) {
				return lineaDe(limpio, a)
			}
			pila = pila[:len(pila)-1]
		}
	}
	return lineaDe(limpio, abiertas[len(abiertas)-1])
}

// seUsaElValor dice si en algún lugar se aprovecha lo que devuelve la función. Llamarla sola en un
// renglón, como mostrar(v);, no lo aprovecha.
func seUsaElValor(limpio, nombre string) bool {
	for _, m := range regexp.MustCompile(`\b`+regexp.QuoteMeta(nombre)+`\b`).FindAllStringIndex(limpio, -1) {
		resto := strings.TrimLeft(limpio[m[1]:], " \t\n")
		if !strings.HasPrefix(resto, "(") {
			return true // se pasa como valor
		}
		hondo, fin := 0, -1
		for i := range len(resto) {
			switch resto[i] {
			case '(':
				hondo++
			case ')':
				if hondo--; hondo == 0 {
					fin = i
				}
			}
			if fin >= 0 {
				break
			}
		}
		if fin < 0 {
			return true
		}
		sigue := strings.TrimLeft(resto[fin+1:], " \t\n")
		antes := strings.TrimRight(limpio[:m[0]], " \t\n")
		if strings.HasPrefix(sigue, "{") { // es donde está escrita
			continue
		}
		sola := antes == "" || strings.ContainsAny(antes[len(antes)-1:], ";{}):") || strings.HasSuffix(antes, "else") || strings.HasSuffix(antes, "do")
		tipo := antes != "" && (unicode.IsLetter(rune(antes[len(antes)-1])) || antes[len(antes)-1] == '*') && !strings.HasSuffix(antes, "return") && !strings.HasSuffix(antes, "else")
		if strings.HasPrefix(sigue, ";") && (sola || tipo) { // «int f(int);» es el prototipo
			continue
		}
		if tipo && !strings.HasPrefix(sigue, ";") && !strings.ContainsAny(sigue[:min(1, len(sigue))], "+-*/%<>=!&|),]?:") {
			continue // definición al estilo viejo: int f(x) int x; {
		}
		return true
	}
	return false
}
