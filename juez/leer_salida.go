package juez

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Acá se busca cada resultado en lo que mostró el programa, como lo haría una persona: por el
// nombre que tiene al lado, sin exigir una forma exacta de escribirlo.

// Punto es un resultado revisado dentro de un caso.
type Punto struct {
	Nombre string `json:"n"`
	Espera string `json:"e"`
	Dio    string `json:"d,omitempty"` // vacío si no se encontró
	Paso   bool   `json:"p,omitempty"`
	Pista  string `json:"i,omitempty"`
}

type trozo struct {
	palabra   string // en minúscula y sin acentos; vacía si es un número
	numero    float64
	decimales int
	desde     int
	hasta     int
	renglon   int
	pegado    bool // «PC125A»: es parte de una palabra
	cierra    int  // dónde están los dos puntos o el igual con que termina su renglón, o -1
}

func (t trozo) esNumero() bool { return t.palabra == "" }

// abreRenglon dice si después viene un cartel que termina en dos puntos: el resultado está abajo.
func (t trozo) abreRenglon() bool { return t.cierra >= t.hasta }

var (
	reComparacion = regexp.MustCompile(`(?:[<>]=|[^-=]>|<|≥|≤) *$`)
	reTrozo       = regexp.MustCompile(`[-+]?\d+(?:\.\d+)?(?:[eE][-+]\d+)?|\p{Lu}+\p{Ll}*|\p{L}+`)
	reComa        = regexp.MustCompile(`^,\d+`)
)

// trozos separa palabras y números. «AprobadoAprobados:3» son dos palabras y un número.
// coma: «7,50» es un número y no dos, salvo que sea parte de una lista como «7,50,3».
func trozos(s string, coma bool) []trozo {
	var r []trozo
	renglon, hasta := 0, 0
	fin, cierra := -1, -1 // del renglón actual
	for _, m := range reTrozo.FindAllStringIndex(s, -1) {
		if m[0] < hasta {
			continue // los decimales de un número con coma
		}
		renglon += strings.Count(s[hasta:m[0]], "\n")
		hasta = m[0]
		if m[0] > fin {
			fin, cierra = len(s), -1
			if i := strings.IndexByte(s[m[0]:], '\n'); i >= 0 {
				fin = m[0] + i
			}
			if x := len(strings.TrimRight(s[m[0]:fin], " \t\r\f")); s[m[0]+x-1] == ':' || s[m[0]+x-1] == '=' {
				cierra = m[0] + x - 1
			}
		}
		texto := s[m[0]:m[1]]
		if c := texto[0]; !(c == '-' || c == '+' || c >= '0' && c <= '9') {
			r = append(r, trozo{palabra: sinAcento.Replace(strings.ToLower(texto)), desde: m[0], hasta: m[1], renglon: renglon, cierra: cierra})
			continue
		}
		t := trozo{desde: m[0], hasta: m[1], renglon: renglon, cierra: cierra}
		if (texto[0] == '-' || texto[0] == '+') && m[0] > 0 && !strings.ContainsRune(" \n\t:=([,;|$", rune(s[m[0]-1])) {
			t.desde++ // en «3-5» el guion no es un signo
			texto = texto[1:]
		}
		if antes := s[:m[0]]; antes != "" {
			// Alcanza con mirar lo último: recorrer todo lo anterior en cada número tardaría minutos.
			cerca := strings.TrimRight(antes, " ")
			if reComparacion.MatchString(cerca[max(0, len(cerca)-8):]) {
				continue // el 60 de «aprobados (>= 60)» no es un resultado
			}
			letra, _ := utf8.DecodeLastRuneInString(antes)
			t.pegado = unicode.IsLetter(letra)
		}
		if d := reComa.FindString(s[m[1]:]); coma && d != "" && !strings.ContainsAny(texto, ".eE") && !reComa.MatchString(s[m[1]+len(d):]) {
			enLista := m[0] > 1 && s[m[0]-1] == ',' && s[m[0]-2] >= '0' && s[m[0]-2] <= '9'
			if !enLista {
				texto += "." + d[1:]
				t.hasta += len(d)
				hasta = t.hasta
			}
		}
		t.numero, _ = strconv.ParseFloat(texto, 64)
		if mantisa, exponente, hay := strings.Cut(strings.ToLower(texto), "e"); hay {
			n, _ := strconv.Atoi(exponente)
			_, d, _ := strings.Cut(mantisa, ".")
			t.decimales = max(1, len(d)-n)
		} else if _, d, hay := strings.Cut(texto, "."); hay {
			t.decimales = len(d)
		}
		r = append(r, t)
	}
	return r
}

// apariciones da la posición de la última palabra de cada vez que se nombra el control.
func apariciones(ts []trozo, nombre string) []int {
	partes := strings.Fields(sinAcento.Replace(strings.ToLower(nombre)))
	var r []int
	for i := range ts {
		if i+len(partes) > len(ts) {
			break
		}
		ok := true
		for j, p := range partes {
			ok = ok && !ts[i+j].esNumero() && mismaPalabra(ts[i+j].palabra, p)
		}
		// «no aprobados» no es una forma de decir «aprobados».
		if ok && len(partes) == 1 && i > 0 && ts[i-1].palabra == "no" && ts[i-1].renglon == ts[i].renglon {
			ok = false
		}
		if ok {
			r = append(r, i+len(partes)-1)
		}
	}
	return r
}

var (
	reSolo       = regexp.MustCompile(`^\)\s*(?:[^\s:=]|$)`)
	reAbre       = regexp.MustCompile(`[(\[]\s*$`) // «Mayor (9)»
	reParentesis = regexp.MustCompile(`\([^()\n]*\)`)
	reCorte      = regexp.MustCompile(`[,;|(\t]|\.(?:\s|$)|\s(?:y|e|-)\s`)
	reCelda      = regexp.MustCompile(`[^\s|]+(?: [^\s|]+)*`)
	reUna        = regexp.MustCompile(`\S+`)
	enlaces      = []string{"de", "del", "con", "en", "entre", "para", "sobre"}
)

// La salida se lee fuera de la caja y sin límite de tiempo: sin estos topes, un programa que
// muestra miles de nombres y números en un solo renglón frena la corrección de todo el curso.
const (
	maxApariciones  = 500  // se miran las últimas veces que aparece un nombre
	cercaDelNombre  = 150  // palabras entre el nombre y su resultado
	lejosDelNombre  = 1000 // lo mismo, en bytes
	numerosDeCartel = 8    // cuántos números puede tener el cartel antes del resultado
	anchoDeTabla    = 4000 // bytes de un renglón de una tabla
)

// numeroDe busca el número que le corresponde a la palabra k: «Aprobados: 3» o «3 aprobados».
// fuerte indica que están unidos por dos puntos o un igual: ahí no hay duda de cuál es.
func numeroDe(s string, ts []trozo, k int) (t trozo, fuerte, ok bool) {
	entre := func(a, b int) string { return s[ts[a].hasta:ts[b].desde] }
	corta := func(a, b int) bool {
		return reCorte.MatchString(reAbre.ReplaceAllString(reParentesis.ReplaceAllString(entre(a, b), " "), " "))
	}
	numeroEn := func(i int) bool { return ts[i].esNumero() && !ts[i].pegado }
	limite := k + 1
	for limite < min(len(ts), k+cercaDelNombre) && ts[limite].renglon == ts[k].renglon && ts[limite].desde-ts[k].hasta < lejosDelNombre {
		limite++
	}

	// deCartel: el 5 de «Promedio de los 5 alumnos: 72.5» y el 60 de «Aprobados (nota 60+): 3»
	// son parte del cartel. El resultado es el que viene después.
	deCartel := func(i int) bool {
		abre := strings.Count(entre(k, i), "(") > strings.Count(entre(k, i), ")")
		enlazado := slices.ContainsFunc(ts[k+1:i], func(t trozo) bool { return slices.Contains(enlaces, t.palabra) })
		if !abre && !enlazado || abre && reSolo.MatchString(s[ts[i].hasta:min(len(s), ts[i].hasta+lejosDelNombre)]) {
			return false
		}
		if ts[i].abreRenglon() { // el resultado está en el renglón de abajo
			return true
		}
		for j := i + 1; j < limite; j++ {
			if !numeroEn(j) {
				continue
			}
			if abre && strings.Count(entre(i, j), ")") == 0 {
				continue
			}
			return (abre || strings.ContainsAny(entre(i, j), ":=")) && !corta(k, j)
		}
		return false
	}
	despues, antes := -1, -1
	saltados := 0
	for i := k + 1; i < limite; i++ {
		if !numeroEn(i) {
			continue
		}
		if saltados == numerosDeCartel || !deCartel(i) {
			despues = i
			break
		}
		saltados++
	}
	palabrasAntes := 0
	for i := k - 1; i >= 0 && palabrasAntes <= 3 && ts[i].renglon == ts[k].renglon; i-- {
		if numeroEn(i) {
			antes = i
			break
		}
		palabrasAntes++
	}
	cortaDespues := despues >= 0 && corta(k, despues)
	cortaAntes := antes >= 0 && reCorte.MatchString(entre(antes, k))
	if despues >= 0 && !cortaDespues && strings.ContainsAny(entre(k, despues), ":=>") {
		return ts[despues], true, true
	}
	if palabrasAntes > 3 || despues < 0 && ts[k].abreRenglon() {
		antes = -1
	}
	switch {
	case antes < 0 && despues < 0:
		return numeroDeAbajo(s, ts, k)
	case antes < 0 || cortaAntes && despues >= 0 && !cortaDespues: // «el mayor es 9 y el menor es 1»
		return ts[despues], false, true
	case despues < 0 || cortaDespues && !cortaAntes: // «4 vocales, 5 consonantes»
		return ts[antes], false, true
	}
	// «Mayor 9 Menor 1» termina en número; «9 mayor 1 menor», no
	if ts[finDeRenglon(ts, k)-1].esNumero() {
		return ts[despues], false, true
	}
	return ts[antes], false, true
}

// finDeRenglon da la posición del primer trozo que ya no está en el renglón del trozo k.
func finDeRenglon(ts []trozo, k int) int {
	return k + sort.Search(len(ts)-k, func(i int) bool { return ts[k+i].renglon > ts[k].renglon })
}

// numeroDeAbajo busca el resultado en el renglón que sigue al cartel: solo, o en su columna si es
// una tabla con los nombres arriba.
func numeroDeAbajo(s string, ts []trozo, k int) (t trozo, fuerte, ok bool) {
	i := finDeRenglon(ts, k)
	if i == len(ts) || ts[i].renglon > ts[k].renglon+3 {
		return t, false, false
	}
	primero := sort.Search(k, func(j int) bool { return ts[j].renglon >= ts[k].renglon })
	fin := finDeRenglon(ts, i)
	tabla := ts[i-1].hasta-ts[primero].desde <= anchoDeTabla && ts[fin-1].hasta-ts[i].desde <= anchoDeTabla
	var abajo []trozo
	for _, x := range ts[i:fin] {
		if x.esNumero() && !x.pegado {
			if abajo = append(abajo, x); len(abajo) > 1 && !tabla {
				return t, false, false
			}
		}
	}
	if len(abajo) == 0 {
		return t, false, false
	}
	if len(abajo) == 1 {
		return abajo[0], true, ts[i].esNumero()
	}
	inicio := func(x trozo) int { return strings.LastIndexByte(s[:x.desde], '\n') + 1 }
	renglon := func(x trozo) string { r, _, _ := strings.Cut(s[inicio(x):], "\n"); return r }
	titulos, celdas := reCelda.FindAllStringIndex(renglon(ts[k]), -1), reCelda.FindAllStringIndex(renglon(ts[i]), -1)
	if len(titulos) == 1 && len(celdas) == 1 { // separados por un solo espacio
		titulos, celdas = reUna.FindAllStringIndex(renglon(ts[k]), -1), reUna.FindAllStringIndex(renglon(ts[i]), -1)
	}
	corre := len(celdas) - len(titulos) // 1 si adelante va el nombre del renglón
	if len(titulos) < 2 || corre < 0 || corre > 1 {
		return t, false, false
	}
	for c, m := range titulos {
		if x := ts[k].desde - inicio(ts[k]); x < m[0] || x >= m[1] {
			continue
		}
		celda := celdas[c+corre]
		for _, n := range abajo {
			if x := n.desde - inicio(n); x >= celda[0] && x < celda[1] {
				return n, true, true
			}
		}
	}
	return t, false, false
}

// valeComo dice si el número mostrado es el esperado, con los decimales que se hayan elegido.
func valeComo(t trozo, espera, margen float64) bool {
	entero := espera == math.Trunc(espera)
	if !entero && t.decimales == 0 {
		return false
	}
	margen = max(margen, margenEscrito(espera))
	if t.decimales > 0 {
		margen = max(margen, 0.5000001*math.Pow10(-t.decimales))
	}
	return math.Abs(t.numero-espera) <= margen+math.Abs(espera)*2e-6+1e-9 // lo que pierde un float
}

var reNoNumero = regexp.MustCompile(`(?i)-?\b(?:nan|inf)\b`)

var reOrden = regexp.MustCompile(`(?i)(?:menor|mayor|m[ií]nimo|m[aá]ximo) a (?:menor|mayor|m[ií]nimo|m[aá]ximo)`)

// tope es cuántos valores distintos puede mostrar con ese nombre: si son más, vale solo el último. Si
// no, un programa que muestra «mayor: 1», «mayor: 2» y así hasta mil acertaría siempre.
func revisarNumero(s string, c Control, espera float64, tope int) (dio string, paso, hallado bool) {
	// «ordenado de menor a mayor: 1 3 5» no dice cuál es el menor.
	s = reOrden.ReplaceAllStringFunc(s, func(x string) string { return strings.Repeat(" ", len(x)) })
	ts := trozos(s, true)
	seguro := false
	var ultimo trozo
	distintos := map[float64]bool{}
	for _, n := range c.Nombres {
		ks := apariciones(ts, n)
		for _, k := range ks[max(0, len(ks)-maxApariciones):] {
			t, fuerte, ok := numeroDe(s, ts, k)
			if !ok || seguro && !fuerte {
				continue
			}
			if fuerte && !seguro { // «Aprobados: 3» le gana a «90 Aprobado»
				seguro, paso, ultimo = true, false, trozo{}
				clear(distintos)
			}
			distintos[t.numero] = true
			if t.desde >= ultimo.desde {
				ultimo = t
			}
			if hallado && paso {
				continue
			}
			dio, hallado, paso = s[t.desde:t.hasta], true, valeComo(t, espera, c.Margen)
		}
	}
	if len(distintos) > tope {
		dio, paso = s[ultimo.desde:ultimo.hasta], valeComo(ultimo, espera, c.Margen)
	}
	return dio, paso, hallado
}

var (
	afirma = []string{"si", "verdadero", "true", "ok"}
	niega  = []string{"no", "falso", "false", "ninguno", "ninguna", "ningun"}
)

// revisarSiNo busca una afirmación o una negación: «válida», «no es válida», «inválida», «válida: no».
func revisarSiNo(s string, c Control) (dio, hallado bool) {
	ts := trozos(s, true)
	mejor := -1
	for _, n := range c.Nombres {
		nombre, contrario := strings.CutPrefix(n, "!")
		r := sinAcento.Replace(strings.ToLower(nombre))
		for i, t := range ts {
			if t.esNumero() || i <= mejor {
				continue
			}
			valor, es := true, mismaPalabra(t.palabra, r)
			for _, p := range []string{"in", "im", "des"} {
				if resto, ok := strings.CutPrefix(t.palabra, p); ok && !es && len(resto) > 3 && mismaPalabra(resto, r) {
					valor, es = false, true
				}
			}
			if !es {
				continue
			}
			mismaFrase := func(a, b int) bool {
				return !strings.ContainsAny(s[ts[a].desde:ts[b].desde], ".,:;()\n¿") // «No cumple: clave inválida»
			}
			for j := i - 1; j >= max(0, i-5); j-- {
				if (ts[j].palabra == "no" || ts[j].palabra == "ni") && mismaFrase(j, i) {
					valor = !valor
					break
				}
			}
			// «Palíndromo: no»: la respuesta viene después.
			for j := i + 1; j < min(len(ts), i+5) && ts[j].renglon == ts[i].renglon; j++ {
				if entre := s[t.hasta:ts[j].desde]; !strings.ContainsAny(entre, ":=?") {
					continue
				}
				if slices.Contains(niega, ts[j].palabra) || ts[j].esNumero() && ts[j].numero == 0 {
					valor = false
				} else if !slices.Contains(afirma, ts[j].palabra) && !(ts[j].esNumero() && ts[j].numero == 1) {
					break
				}
				break
			}
			if contrario {
				valor = !valor
			}
			dio, hallado, mejor = valor, true, i
		}
	}
	return dio, hallado
}

var (
	reYFinal    = regexp.MustCompile(`\s(?:y|e)\s$`)
	reEspacios  = regexp.MustCompile(`[ \t]+`)
	reRenglon   = regexp.MustCompile(` ?\n ?`)
	reSoloSigno = regexp.MustCompile(`^[\s,;|\[\]{}-]+$`)
	reDigitos   = regexp.MustCompile(`\d+`)
)

// revisarLista busca los números uno detrás del otro. Entre ellos puede haber una numeración
// («1) 90  2) 80»), pero no pueden faltar, sobrar ni estar en otro orden.
func revisarLista(s string, espera []float64, sinOrden bool) (paso, sobra bool) {
	for _, coma := range []bool{false, true} {
		p, x := revisarListaCon(s, espera, sinOrden, coma)
		paso, sobra = paso || p, sobra || x
	}
	return paso, sobra && !paso
}

func revisarListaCon(s string, espera []float64, sinOrden, coma bool) (paso, sobra bool) {
	ns := slices.DeleteFunc(numerosDe(s, coma), func(t trozo) bool { return t.pegado })
	vistos := map[int]string{}
	separa := func(i int) (x string) { // lo que hay entre un número y el que le sigue
		if i < 0 || i+1 >= len(ns) {
			return "\x00"
		}
		if x, ya := vistos[i]; ya {
			return x
		}
		defer func() { vistos[i] = x }()
		x = s[ns[i].hasta:ns[i+1].desde]
		if reYFinal.MatchString(x) {
			x = ", " // «1, 3, 5 y 7»
		}
		return reRenglon.ReplaceAllString(reEspacios.ReplaceAllString(x, " "), "\n")
	}
	n := len(espera)
	saltos := 3
	if n == 1 {
		saltos = 1
	}
	for salto := 1; salto <= saltos; salto++ {
	buscar:
		for desde := 0; desde+(n-1)*salto < len(ns); desde++ {
			var elegidos []trozo
			for i := range n {
				elegidos = append(elegidos, ns[desde+i*salto])
			}
			if !sonEsos(elegidos, espera, sinOrden) {
				continue
			}
			ultimo := desde + (n-1)*salto
			if n == 1 { // no hay con qué comparar: alcanza con que otro número venga pegado
				if reSoloSigno.MatchString(separa(desde-1)) || reSoloSigno.MatchString(separa(desde)) {
					sobra = true
					continue
				}
				return true, false
			}
			for i := range n - 1 {
				entre := separa(desde + i*salto)
				if salto > 1 && entre == separa(desde+(i+1)*salto-1) {
					continue buscar // «90 80 70» no es 90 y 70 con una numeración en el medio
				}
				if entre == separa(ultimo) || salto == 1 && entre == separa(desde-1) {
					sobra = true
					continue buscar
				}
			}
			return true, false
		}
	}
	return false, sobra
}

// revisarTextos busca los textos en orden. sobra es un dato de los que se escribieron que
// aparece en la misma lista, sin que corresponda.
func revisarTextos(s string, espera, escritos []string) (falta, sobra string) {
	resto := llano(s)
	for _, t := range espera {
		i := strings.Index(resto, llano(t))
		if i < 0 {
			return t, ""
		}
		resto = resto[i+len(llano(t))-1:]
	}
	// Un renglón es de la lista si es igual a los otros, sacando el dato y la numeración.
	molde := func(renglon, dato string) string {
		return reDigitos.ReplaceAllString(strings.Replace(strings.TrimSpace(renglon), dato, "\x00", 1), "#")
	}
	moldes, renglones := map[string]bool{}, strings.Split(s, "\n")
	for _, r := range renglones {
		for _, t := range espera {
			if strings.Contains(r, t) {
				moldes[molde(r, t)] = true
			}
		}
	}
	sobrantes := slices.DeleteFunc(slices.Clone(escritos), func(t string) bool {
		return len(t) <= 2 || slices.ContainsFunc(espera, func(x string) bool { return strings.Contains(x, t) || strings.Contains(t, x) })
	})
	for _, r := range renglones {
		for _, t := range sobrantes {
			if strings.Contains(r, t) && moldes[molde(r, t)] {
				return "", t
			}
		}
	}
	return "", ""
}

func siNo(b bool) string {
	if b {
		return "sí"
	}
	return "no"
}

func (c Control) nombre() string {
	for _, n := range c.Nombres {
		if n[0] != '!' {
			return n
		}
	}
	return strings.TrimPrefix(c.Nombres[0], "!")
}

// revisarPrograma controla todo lo que un caso pide de un programa entero. Los resultados se
// buscan después del último dato: antes solo hay carteles que piden cosas.
func revisarPrograma(c *Caso, d dialogo) []Punto {
	var r []Punto
	final, todo := componer.Replace(d.final()), componer.Replace(d.todo())
	ingresados := numerosDeEntrada(c.Entrada)
	tope := 10 + strings.Count(c.Entrada, "\n") // uno por cada dato, como en una tabla, y algunos más
	for _, a := range c.Archivos {
		tope += len(strings.Fields(a))
	}
	for _, ctl := range c.Controles {
		p := Punto{Nombre: ctl.nombre()}
		switch v := ctl.Valor.(type) {
		case float64:
			p.Espera = Mostrar(v)
			var hallado bool
			if p.Dio, p.Paso, hallado = revisarNumero(final, ctl, v, tope); !hallado {
				p.Pista = "No encontré «" + p.Nombre + "» con un número al lado. Mostralo con su nombre, por ejemplo " + mayuscula(p.Nombre) + ": 5"
				if m := reNoNumero.FindString(final); m != "" {
					n, _ := strconv.ParseFloat(strings.TrimPrefix(m, "-"), 64)
					p.Dio, p.Pista = m, pistaNumero(v, n)
				}
			} else if n, err := strconv.ParseFloat(strings.Replace(p.Dio, ",", ".", 1), 64); err == nil && !p.Paso {
				p.Pista = pistaNumero(v, n)
			}
		case bool:
			p.Espera = siNo(v)
			if dio, hallado := revisarSiNo(final, ctl); hallado {
				p.Dio, p.Paso = siNo(dio), dio == v
			} else {
				p.Pista = "No encontré un mensaje que diga si es o no «" + p.Nombre + "»."
			}
		case []float64:
			p.Espera = lista(aCualquiera(v))
			paso, sobra := revisarLista(final, v, ctl.SinOrden)
			if p.Paso = paso; !paso {
				p.Dio, p.Pista = pistaLista(final, v, ingresados, sobra)
			}
		case []string:
			p.Espera = strings.Join(v, ", ")
			falta, sobra := revisarTextos(final, v, strings.Split(c.Entrada, "\n"))
			p.Paso = falta == "" && sobra == ""
			if sobra != "" {
				p.Dio, p.Pista = "también "+sobra, "«"+sobra+"» no tenía que estar en esa lista."
			} else if !p.Paso {
				p.Pista = "No encontré «" + falta + "»."
				if strings.Contains(llano(final), llano(falta)) {
					p.Pista = "«" + falta + "» está, pero no en ese orden."
				} else if strings.Contains(sinEspacios(final), falta) {
					p.Pista = "«" + falta + "» sale pegado a otro texto. Si lo guardás en un vector, dejá un lugar de más para el '\\0'."
				}
			}
		case string: // después de un dato
			p.Espera = strings.ReplaceAll(v, "|", " o ")
			var b strings.Builder
			for _, x := range d.pasos[min(ctl.Tras, len(d.pasos)):] {
				b.WriteString(x.Sale + "\n")
			}
			plana := llano(b.String())
			p.Paso = slices.ContainsFunc(strings.Split(v, "|"), func(x string) bool { return strings.Contains(plana, strings.TrimRight(llano(x), " ")) })
			if !p.Paso {
				p.Pista = "Después de ese dato no encontré ninguna de esas palabras."
			}
		}
		r = append(r, p)
	}
	if len(c.Numeros) > 0 {
		dio := revisarUltimos(c.Numeros, todo)
		r = append(r, Punto{Nombre: "resultado", Espera: lista(aCualquiera(c.Numeros)), Paso: dio == "", Dio: dio})
	}
	plana := llano(todo)
	for _, t := range c.Textos {
		paso := slices.ContainsFunc(strings.Split(t, "|"), func(x string) bool { return strings.Contains(plana, llano(x)) })
		p := Punto{Nombre: "mensaje", Espera: strings.ReplaceAll(t, "|", " o "), Paso: paso}
		if !paso {
			p.Pista = "No lo encontré en lo que mostrás."
		}
		r = append(r, p)
	}
	for _, t := range c.Exactos {
		p := Punto{Nombre: "mensaje exacto", Espera: t, Paso: strings.Contains(todo, t)}
		if !p.Paso {
			p.Pista = "No lo encontré escrito así."
			if strings.Contains(plana, llano(t)) {
				p.Pista = "Está, pero cambian las mayúsculas, los acentos o los espacios."
			}
		}
		r = append(r, p)
	}
	if c.Exacta != "" {
		p := Punto{Nombre: "salida exacta", Espera: recortar(c.Exacta, 500)}
		espera, dio := strings.Fields(c.Exacta), strings.Fields(final)
		if p.Paso = slices.Equal(espera, dio); !p.Paso {
			i := 0
			for i < len(espera) && i < len(dio) && espera[i] == dio[i] {
				i++
			}
			switch {
			case i == len(dio):
				p.Pista = "Se corta antes: falta «" + espera[i] + "»."
			case i == len(espera):
				p.Pista = "Sobra «" + recortar(dio[i], 40) + "» después del final."
			default:
				p.Pista = fmt.Sprintf("Lo primero distinto: tenía que decir «%s» y dice «%s».", espera[i], recortar(dio[i], 40))
			}
			p.Dio = recortar(strings.TrimSpace(final), 500)
		}
		r = append(r, p)
	}
	for _, t := range c.Prohibidos {
		r = append(r, Punto{Nombre: "mensaje", Espera: "que no diga " + t, Paso: !strings.Contains(plana, llano(t))})
	}
	return r
}

// Esperado enumera lo que se pide en un caso, para mostrarlo como ejemplo.
func (c *Caso) Esperado() []Punto {
	var r []Punto
	for _, p := range revisarPrograma(c, dialogo{pasos: []Paso{{}}}) {
		r = append(r, Punto{Nombre: p.Nombre, Espera: p.Espera})
	}
	return r
}

func aCualquiera(v []float64) []any {
	r := make([]any, len(v))
	for i, x := range v {
		r[i] = x
	}
	return r
}

func mayuscula(s string) string {
	r := []rune(s)
	return string(unicode.ToUpper(r[0])) + string(r[1:])
}

func numerosDeEntrada(entrada string) []float64 {
	var r []float64
	for _, l := range strings.Fields(entrada) {
		if n, err := strconv.ParseFloat(l, 64); err == nil {
			r = append(r, n)
		}
	}
	return r
}

// pistaLista explica en qué se diferencia la lista mostrada de la que tenía que ser.
func pistaLista(s string, espera, ingresados []float64, sobra bool) (dio, pista string) {
	if len(s) > 20_000 { // cada pista relee todo
		return "", "mostrás muchísimo más de lo que se pide: fijate si un ciclo da vueltas de más"
	}
	al := slices.Clone(espera)
	slices.Reverse(al)
	if ok, _ := revisarLista(s, al, false); ok && !slices.Equal(al, espera) {
		pista = "está al revés"
		if slices.IsSorted(al) {
			pista += ": la mostrás de menor a mayor y va de mayor a menor"
		} else if slices.IsSorted(espera) {
			pista += ": la mostrás de mayor a menor y va de menor a mayor"
		}
		return lista(aCualquiera(al)), pista
	}
	for i := range ingresados { // ¿quedó como se ingresó?
		if j := i + len(espera); j <= len(ingresados) {
			if ok, _ := revisarLista(s, ingresados[i:j], false); ok {
				return lista(aCualquiera(ingresados[i:j])), "quedó en el orden en que se ingresó: el ordenamiento no cambió nada. ¿Llamaste a la función antes de mostrar?"
			}
		}
	}
	if sobra {
		return "", "después del último valor mostrás otro más: revisá hasta dónde llega el ciclo que muestra"
	}
	estan := valores(numerosDe(s, false))
	for _, x := range espera {
		if !slices.Contains(estan, x) {
			return "", fmt.Sprintf("falta el %s en lo que mostrás", Mostrar(x))
		}
	}
	return "", "están todos los valores, pero no en ese orden"
}
