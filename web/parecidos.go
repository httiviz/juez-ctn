package web

import (
	"cmp"
	"hash/fnv"
	"regexp"
	"slices"
	"strings"
)

// El detector compara la estructura del código: cambiar nombres, comentarios, espacios o el
// orden de las funciones no lo engaña. No decide nada: ordena pares para que el profe los mire.

const (
	largoTramo   = 9  // piezas seguidas que tienen que coincidir
	minimoPiezas = 45 // debajo de esto, dos soluciones honestas pueden ser idénticas
)

type pieza struct {
	forma string // cómo se compara
	texto string // cómo estaba escrita
	linea int
}

var rePieza = map[string]*regexp.Regexp{
	"c":      regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/|(?m:^[ \t]*#[^\n]*)|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|[A-Za-z_]\w*|\d[\w.]*|[-+*/%<>=!&|]{1,2}|\S`),
	"python": regexp.MustCompile(`(?s)#[^\n]*|""".*?"""|'''.*?'''|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|[^\W\d]\w*|\d[\w.]*|[-+*/%<>=!&|]{1,2}|\S`),
}

var reservadas = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Fields(`if else for while do switch case break continue return int float double char void long short unsigned
	  struct sizeof static const default goto def elif in not and or is lambda True False None import from class try except pass
	  printf scanf fgets getchar gets puts strlen strcmp strcpy strcat toupper tolower isalpha isspace isdigit rand srand time malloc free
	  print input len range str list sum min max sorted append split join lower upper reversed enumerate`) {
		m[p] = true
	}
	return m
}()

func piezas(codigo, lenguaje string) []pieza {
	re := rePieza[lenguaje]
	if re == nil { // una respuesta escrita no se compara
		return nil
	}
	if re == nil {
		return nil
	}
	var r []pieza
	linea, hasta := 1, 0
	for _, m := range re.FindAllStringIndex(codigo, -1) {
		linea += strings.Count(codigo[hasta:m[0]], "\n")
		hasta = m[0]
		t := codigo[m[0]:m[1]]
		c := t[0]
		forma := t
		switch {
		case strings.HasPrefix(t, "//"), strings.HasPrefix(t, "/*"), strings.HasPrefix(strings.TrimSpace(t), "#"),
			strings.HasPrefix(t, `"""`), strings.HasPrefix(t, "'''"):
			continue
		case c == '"' || c == '\'' && lenguaje == "python":
			forma = "TEXTO"
		case c >= '0' && c <= '9':
			forma = "NUM"
		case (c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') && !reservadas[t]:
			forma = "NOMBRE"
		}
		r = append(r, pieza{forma, t, linea})
	}
	return r
}

func tramos(p []pieza, valor func(pieza) string) []uint64 {
	if len(p) < largoTramo {
		return nil
	}
	r := make([]uint64, len(p)-largoTramo+1)
	for i := range r {
		h := fnv.New64a()
		for _, x := range p[i : i+largoTramo] {
			h.Write([]byte(valor(x)))
			h.Write([]byte{0})
		}
		r[i] = h.Sum64()
	}
	return r
}

func conForma(p pieza) string { return p.forma }
func conTexto(p pieza) string { return p.texto }

// cubiertas marca qué piezas de a caen en algún tramo que también está en b.
func cubiertas(a, b []uint64, n int) (marcas []bool, cuantas int) {
	en := make(map[uint64]bool, len(b))
	for _, h := range b {
		en[h] = true
	}
	marcas = make([]bool, n)
	for i, h := range a {
		if en[h] {
			for j := i; j < i+largoTramo; j++ {
				marcas[j] = true
			}
		}
	}
	for _, m := range marcas {
		if m {
			cuantas++
		}
	}
	return marcas, cuantas
}

func porcentaje(a, b []uint64, na, nb int) int {
	if na+nb == 0 {
		return 0
	}
	_, x := cubiertas(a, b, na)
	_, y := cubiertas(b, a, nb)
	return 100 * (x + y) / (na + nb)
}

type trabajo struct {
	Entrega Entrega
	Alumno  string
	Curso   string
	piezas  []pieza
	forma   []uint64
	texto   []uint64
}

type Par struct {
	A, B    trabajo
	Forma   int // parecido de la estructura
	Textual int // parecido con los mismos nombres
}

// Grupo junta a todos los que comparten código, para no listar cada pareja por separado.
type Grupo struct {
	Alumnos []string
	Pares   []Par // de mayor a menor parecido
	Cursos  bool  // hay alumnos de más de un curso
}

func mediana(v []int) int {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[len(v)/2]
}

// comparar devuelve los grupos que se salen de lo normal en ese ejercicio, y cuánto es lo normal.
func comparar(ts []trabajo) (grupos []Grupo, normal, cortos int) {
	var listos []trabajo
	for _, t := range ts {
		t.piezas = piezas(t.Entrega.Codigo, t.Entrega.Lenguaje)
		if len(t.piezas) < minimoPiezas {
			cortos++
			continue
		}
		t.forma, t.texto = tramos(t.piezas, conForma), tramos(t.piezas, conTexto)
		listos = append(listos, t)
	}
	var pares []Par
	var formas, textos []int
	for i := range listos {
		for j := i + 1; j < len(listos); j++ {
			a, b := listos[i], listos[j]
			if a.Entrega.Lenguaje != b.Entrega.Lenguaje {
				continue
			}
			p := Par{A: a, B: b, Forma: porcentaje(a.forma, b.forma, len(a.piezas), len(b.piezas)),
				Textual: porcentaje(a.texto, b.texto, len(a.piezas), len(b.piezas))}
			formas, textos = append(formas, p.Forma), append(textos, p.Textual)
			pares = append(pares, p)
		}
	}
	normal = mediana(formas)
	normalTexto := mediana(textos)
	// Con dos o tres entregas no hay un "normal" contra el cual comparar.
	if len(pares) < 6 {
		normal, normalTexto = 0, 0
	}
	pares = slices.DeleteFunc(pares, func(p Par) bool {
		estructura := p.Forma >= max(75, normal+15)
		// Donde todos resuelven igual, lo que delata es que coincidan hasta los nombres.
		calcado := p.Textual >= max(90, normalTexto+15)
		return !estructura && !calcado
	})
	masParecido := func(a, b Par) int {
		return cmp.Or(cmp.Compare(b.Forma+b.Textual, a.Forma+a.Textual), cmp.Compare(b.Forma, a.Forma))
	}

	de := map[int64]int{} // entrega -> grupo
	for _, p := range pares {
		ga, hayA := de[p.A.Entrega.ID]
		gb, hayB := de[p.B.Entrega.ID]
		switch {
		case !hayA && !hayB:
			grupos = append(grupos, Grupo{})
			ga = len(grupos) - 1
		case !hayA:
			ga = gb
		case hayB && ga != gb: // une los dos grupos
			grupos[ga].Pares = append(grupos[ga].Pares, grupos[gb].Pares...)
			grupos[gb].Pares = nil
			for k, g := range de {
				if g == gb {
					de[k] = ga
				}
			}
		}
		de[p.A.Entrega.ID], de[p.B.Entrega.ID] = ga, ga
		grupos[ga].Pares = append(grupos[ga].Pares, p)
	}
	grupos = slices.DeleteFunc(grupos, func(g Grupo) bool { return len(g.Pares) == 0 })
	for i := range grupos {
		g := &grupos[i]
		slices.SortStableFunc(g.Pares, masParecido)
		for _, p := range g.Pares {
			for _, t := range []trabajo{p.A, p.B} {
				if !slices.Contains(g.Alumnos, t.Alumno) {
					g.Alumnos = append(g.Alumnos, t.Alumno)
				}
			}
			g.Cursos = g.Cursos || p.A.Curso != p.B.Curso
		}
		g.Pares = g.Pares[:min(len(g.Pares), 8)]
	}
	slices.SortStableFunc(grupos, func(a, b Grupo) int { return masParecido(a.Pares[0], b.Pares[0]) })
	return grupos, normal, cortos
}

type Renglon struct {
	N     int
	Texto string
	Igual bool
}

// marcar devuelve los renglones de a, señalando los que tienen un tramo en común con b.
func marcar(a, b *Entrega) []Renglon {
	pa, pb := piezas(a.Codigo, a.Lenguaje), piezas(b.Codigo, b.Lenguaje)
	marcas, _ := cubiertas(tramos(pa, conForma), tramos(pb, conForma), len(pa))
	iguales := map[int]bool{}
	for i, m := range marcas {
		if m {
			iguales[pa[i].linea] = true
		}
	}
	return renglones(a.Codigo, iguales)
}

func renglones(codigo string, marcados map[int]bool) []Renglon {
	var r []Renglon
	for i, t := range strings.Split(strings.TrimRight(strings.ReplaceAll(codigo, "\r\n", "\n"), "\n"), "\n") {
		r = append(r, Renglon{i + 1, t, marcados[i+1]})
	}
	return r
}
