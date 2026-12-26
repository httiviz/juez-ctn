package juez

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// dato es un juego de datos inventado, con el motivo por el que se eligió.
type dato struct {
	args   []any
	porque string
}

// pistasDeCodigo son los valores escritos en un programa. Un error que solo aparece con un dato
// raro casi siempre tiene ese dato escrito: «if (n == 57)».
type pistasDeCodigo struct {
	numeros []float64
	textos  []string
	letras  []byte
}

var (
	reComentarioC = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	reAlmohadila  = regexp.MustCompile(`(?m)#[^\n]*`)
	reEntreCom    = regexp.MustCompile(`"((?:[^"\\\n]|\\.)*)"|'((?:[^'\\\n]|\\.)*)'`)
	reConstante   = regexp.MustCompile(`\b(?:0[xX][0-9a-fA-F]+|\d+(?:\.\d+)?)`)
)

func mirarCodigo(ent Entrega) pistasDeCodigo {
	var p pistasDeCodigo
	s := ent.Codigo
	if ent.Lenguaje == "c" {
		s = reComentarioC.ReplaceAllString(s, " ")
	}
	s = reEntreCom.ReplaceAllStringFunc(s, func(t string) string {
		x := t[1 : len(t)-1]
		switch {
		case strings.Contains(x, `\`) || strings.Contains(x, "%"):
		case len(x) == 1:
			p.letras = append(p.letras, x[0])
			p.numeros = append(p.numeros, float64(x[0]))
		case x != "":
			p.textos = append(p.textos, x)
		}
		return " "
	})
	if ent.Lenguaje == "python" {
		s = reAlmohadila.ReplaceAllString(s, " ")
	}
	for _, m := range reConstante.FindAllString(s, -1) {
		if n, err := strconv.ParseFloat(m, 64); err == nil {
			p.numeros = append(p.numeros, n)
		} else if n, err := strconv.ParseInt(m, 0, 64); err == nil {
			p.numeros = append(p.numeros, float64(n))
		}
	}
	// Un número así de grande no es un largo ni una posición, y no entra en un entero.
	p.numeros = slices.DeleteFunc(p.numeros, func(n float64) bool { return math.Abs(n) > 1<<53 })
	p.numeros, p.textos, p.letras = sinRepetir(p.numeros), sinRepetir(p.textos), sinRepetir(p.letras)
	return p
}

// menos saca lo que también está en q: lo que queda es propio de este programa.
func (p pistasDeCodigo) menos(q pistasDeCodigo) pistasDeCodigo {
	return pistasDeCodigo{
		slices.DeleteFunc(slices.Clone(p.numeros), func(n float64) bool { return slices.Contains(q.numeros, n) }),
		slices.DeleteFunc(slices.Clone(p.textos), func(t string) bool { return slices.Contains(q.textos, t) }),
		slices.DeleteFunc(slices.Clone(p.letras), func(b byte) bool { return slices.Contains(q.letras, b) }),
	}
}

type inventor struct {
	*rand.Rand
	f *forma
	p pistasDeCodigo
}

func (f *forma) inventor(p pistasDeCodigo, semilla ...string) *inventor {
	h := fnv.New64a()
	for _, s := range semilla {
		h.Write([]byte(s + "\x00"))
	}
	return &inventor{rand.New(rand.NewPCG(h.Sum64(), 7)), f, p}
}

func elegir[T any](g *inventor, v []T) T { return v[g.IntN(len(v))] }

// base cubre lo que cualquier programa tiene que resolver: todos los largos y cantidades
// posibles si no son demasiados, los límites, y datos al azar.
func (g *inventor) base(cuantos int) []dato {
	var r []dato
	for i, c := range g.f.campos {
		switch c.clase {
		case unTexto:
			r = append(r, g.porLargo(i, c, c.largo, "un texto de %d caracteres")...)
		case listaNumeros, listaTextos:
			r = append(r, g.porLargo(i, c, c.cantidad, "%d datos")...)
		case unNumero:
			for _, n := range c.recorrido(120) {
				a := g.uno()
				a[i] = c.valor(n)
				r = append(r, g.cerrar(a, "el valor "+Mostrar(a[i])))
			}
		}
	}
	g.Shuffle(len(r), func(i, j int) { r[i], r[j] = r[j], r[i] })
	r = r[:min(len(r), cuantos*2/3)]
	for i, c := range g.f.campos { // los límites van siempre
		switch c.clase {
		case unTexto:
			for _, l := range []int{c.largo[0], c.largo[1], c.largo[1]} {
				r = append(r, g.conLargo(i, l, fmt.Sprintf("un texto de %d caracteres, el límite", l)))
			}
		case listaNumeros, listaTextos:
			for _, l := range []int{c.cantidad[0], c.cantidad[1], c.cantidad[1]} {
				r = append(r, g.conLargo(i, l, fmt.Sprintf("%d datos, el límite", l)))
			}
		case unNumero:
			for _, n := range []float64{c.min, c.max} {
				a := g.uno()
				a[i] = c.valor(n)
				r = append(r, g.cerrar(a, "el valor "+Mostrar(a[i])+", el límite"))
			}
		}
	}
	for len(r) < cuantos {
		r = append(r, g.cerrar(g.uno(), "datos al azar"))
	}
	return r
}

func (g *inventor) porLargo(i int, c campo, entre [2]int, dice string) []dato {
	var r []dato
	paso := max(1, (entre[1]-entre[0])/120)
	for l := entre[0]; l <= entre[1]; l += paso {
		r = append(r, g.conLargo(i, l, fmt.Sprintf(dice, l)))
	}
	return r
}

func (g *inventor) conLargo(i, l int, porque string) dato {
	a := g.uno()
	if c := &g.f.campos[i]; c.clase == unTexto {
		a[i] = g.texto(c.largo, l)
	} else {
		a[i] = g.lista(c, l)
	}
	return g.cerrar(a, porque)
}

// dirigido prueba con cada valor que aparece en el código, y con sus vecinos.
func (g *inventor) dirigido(cuantos int) []dato {
	porValor := [][]dato{}
	for _, n := range g.p.numeros {
		var r []dato
		dice := fmt.Sprintf("el %s, que aparece en el código", Mostrar(n))
		agregar := func(i int, v any) {
			a := g.uno()
			a[i] = v
			r = append(r, g.cerrar(a, dice))
		}
		for _, x := range []float64{n, n + 1, n - 1} {
			for i := range g.f.campos {
				c := &g.f.campos[i]
				l := int(x)
				entero := x == math.Trunc(x) && math.Abs(x) < 1e6
				switch c.clase {
				case unNumero:
					if c.admite(x) {
						agregar(i, c.valor(x))
						if x == n && c.admite(-x) {
							agregar(i, c.valor(-x))
						}
					}
				case unTexto:
					if entero && l >= c.largo[0] && l <= c.largo[1] {
						agregar(i, g.texto(c.largo, l))
						if x == n {
							for _, clase := range g.clasesDeLetras() { // para los contadores que llegan a n
								agregar(i, g.solo(clase, l))
							}
						}
					}
				case listaNumeros, unaMatriz:
					if c.admite(x) {
						for range 2 {
							a := g.uno()
							a[i] = g.meter(a[i], c.valor(x))
							r = append(r, g.cerrar(a, dice))
						}
						if x == n && c.clase == listaNumeros {
							agregar(i, []any{c.valor(x)})
							agregar(i, g.repetido(c.valor(x), 1+g.IntN(min(5, max(1, c.cantidad[1])))))
						}
					}
				}
				if entero && (c.clase == listaNumeros || c.clase == listaTextos) && l >= c.cantidad[0] && l <= c.cantidad[1] {
					agregar(i, g.lista(c, l))
				}
			}
		}
		porValor = append(porValor, r)
	}
	for _, t := range g.p.textos {
		var r []dato
		for i := range g.f.campos {
			c := &g.f.campos[i]
			for _, x := range []string{t, t + g.palabra(1+g.IntN(4)), strings.ToUpper(t), t[:len(t)-1]} {
				if len(x) < c.largo[0] || len(x) > c.largo[1] || !g.sirve(x) {
					continue
				}
				a := g.uno()
				switch c.clase {
				case unTexto:
					a[i] = x
				case listaTextos:
					a[i] = g.meter(a[i], x)
				default:
					continue
				}
				r = append(r, g.cerrar(a, fmt.Sprintf("«%s», que aparece en el código", t)))
			}
		}
		porValor = append(porValor, r)
	}
	for _, b := range g.p.letras {
		if !strings.Contains(g.f.letras, string(b)) {
			continue
		}
		var r []dato
		for i := range g.f.campos {
			if c := &g.f.campos[i]; c.clase == unTexto {
				for k := range 7 { // en lugar de otra, y de más
					n := max(1, c.largo[0], min(c.largo[1]-1, 1+g.IntN(12)))
					s := []byte(g.texto(c.largo, n))
					if k > 4 { // una letra de más en un capicúa se nota siempre
						s = []byte(g.capicua(n))
					}
					donde := []int{0, len(s) - 1, g.IntN(len(s))}[k%3]
					if k < 3 || len(s) >= c.largo[1] {
						s[donde] = b
					} else {
						s = slices.Insert(s, donde+btoi(donde > 0), b)
					}
					a := g.uno()
					a[i] = string(s)
					if g.sirve(string(s)) {
						r = append(r, g.cerrar(a, fmt.Sprintf("la letra «%c», que aparece en el código", b)))
					}
				}
			}
		}
		porValor = append(porValor, r)
	}
	var r []dato
	for k := 0; len(r) < cuantos; k++ { // un poco de cada valor
		quedan := false
		for _, v := range porValor {
			if k < len(v) && len(r) < cuantos {
				r, quedan = append(r, v[k]), true
			}
		}
		if !quedan {
			break
		}
	}
	return r
}

// mezclado junta varios valores del código en el mismo dato, para condiciones con más de una parte.
func (g *inventor) mezclado(cuantos int) []dato {
	var r []dato
	numero := func(c *campo) (float64, bool) {
		for range 8 {
			if len(g.p.numeros) == 0 {
				break
			}
			if n := elegir(g, g.p.numeros) + float64(g.IntN(3)-1); c.admite(n) {
				return n, true
			}
		}
		return 0, false
	}
	largo := func(entre [2]int) int {
		for range 8 {
			if len(g.p.numeros) == 0 {
				break
			}
			if n := int(elegir(g, g.p.numeros)) + g.IntN(3) - 1; n >= entre[0] && n <= entre[1] {
				return n
			}
		}
		return entre[0] + g.IntN(entre[1]-entre[0]+1)
	}
	for range cuantos {
		a := g.uno()
		for i := range g.f.campos {
			c := &g.f.campos[i]
			switch c.clase {
			case unNumero:
				if n, ok := numero(c); ok && g.IntN(4) > 0 {
					a[i] = c.valor(n)
				}
			case unTexto:
				if len(g.p.textos) > 0 && g.IntN(4) == 0 {
					if t := elegir(g, g.p.textos); g.sirve(t) && len(t) >= c.largo[0] && len(t) <= c.largo[1] {
						a[i] = t
						continue
					}
				}
				s := []byte(g.texto(c.largo, largo(c.largo)))
				for range min(len(s), g.IntN(4)) {
					if len(g.p.letras) > 0 {
						if b := elegir(g, g.p.letras); strings.Contains(g.f.letras, string(b)) {
							donde := g.IntN(len(s))
							if len(g.p.numeros) > 0 && g.IntN(2) == 0 {
								if n := elegir(g, g.p.numeros); n >= 0 && n < float64(len(s)) {
									donde = int(n)
								}
							}
							s[donde] = b
						}
					}
				}
				if g.sirve(string(s)) {
					a[i] = string(s)
				}
			case listaNumeros:
				l := g.lista(c, largo(c.cantidad))
				for range min(len(l), g.IntN(4)) {
					if n, ok := numero(c); ok {
						l[g.IntN(len(l))] = c.valor(n)
					}
				}
				a[i] = l
			case unaMatriz:
				for range g.IntN(4) {
					if n, ok := numero(c); ok {
						a[i] = g.meter(a[i], c.valor(n))
					}
				}
			}
		}
		r = append(r, g.cerrar(a, "varios valores que aparecen en el código"))
	}
	return r
}

// ---- piezas ----

func (g *inventor) uno() []any {
	a := make([]any, len(g.f.campos))
	for i := range g.f.campos {
		c := &g.f.campos[i]
		switch c.clase {
		case unFijo:
			a[i] = c.fijo
		case unNumero:
			a[i] = c.valor(g.numero(c))
		case unTexto:
			a[i] = g.texto(c.largo, -1)
			if i > 0 && g.IntN(3) == 0 { // parecido a otro dato: duplicados, o iguales salvo por algo
				if otro, ok := a[g.IntN(i)].(string); ok {
					if x := g.parecido(otro); g.sirve(x) && len(x) >= c.largo[0] && len(x) <= c.largo[1] {
						a[i] = x
					}
				}
			}
		case listaNumeros, listaTextos:
			a[i] = g.lista(c, -1)
		case unaMatriz:
			t := elegir(g, c.formas)
			m := make([]any, t[0])
			for j := range m {
				m[j] = any(g.numeros(c, t[1]))
			}
			a[i] = m
		}
	}
	return a
}

// cerrar acomoda lo que depende de otra cosa: cuentas, listas parejas y números que no decrecen.
func (g *inventor) cerrar(a []any, porque string) dato {
	for i := range g.f.campos {
		c := &g.f.campos[i]
		if c.igualA >= 0 && largoDe(a[i]) != largoDe(a[c.igualA]) {
			a[i] = g.lista(c, largoDe(a[c.igualA]))
		}
		if l, ok := a[i].([]any); ok && c.orden != 0 {
			l = slices.Clone(l)
			slices.SortFunc(l, func(x, y any) int {
				m, _ := numeroDato(x)
				n, _ := numeroDato(y)
				return cmp.Compare(m, n) * c.orden
			})
			a[i] = l
		}
	}
	for _, i := range g.f.noDecrece {
		m, _ := numeroDato(a[i-1])
		n, _ := numeroDato(a[i])
		if m > n {
			a[i-1], a[i] = a[i], a[i-1]
		}
	}
	for i, c := range g.f.campos {
		if c.clase == unaCuenta {
			a[i] = int64(largoDe(a[c.de]))
			if c.columnas {
				a[i] = int64(largoDe(a[c.de].([]any)[0]))
			}
		}
	}
	return dato{a, porque}
}

func (c *campo) admite(n float64) bool {
	return n >= c.min && n <= c.max && (!c.entero || n == math.Trunc(n)) && !(c.sinCero && n == 0)
}

func (c *campo) valor(n float64) any {
	if c.entero {
		return int64(n)
	}
	return n
}

// recorrido da todos los valores si son pocos, o una muestra pareja.
func (c *campo) recorrido(tope int) []float64 {
	var r []float64
	paso := max(1, math.Floor((c.max-c.min)/float64(tope)))
	for n := c.min; n <= c.max; n += paso {
		if c.admite(n) {
			r = append(r, n)
		}
	}
	return r
}

func (g *inventor) numero(c *campo) float64 {
	for range 20 {
		var n float64
		switch g.IntN(6) {
		case 0:
			n = elegir(g, c.vistos)
		case 1:
			n = elegir(g, c.vistos) + float64(g.IntN(3)-1)
		case 2:
			n = max(c.min, min(c.max, float64(g.IntN(21)-10)))
		default:
			n = c.min + g.Float64()*(c.max-c.min)
			if c.entero {
				n = math.Round(n)
			} else {
				n = math.Round(n*100) / 100
			}
		}
		if c.admite(n) {
			return n
		}
	}
	return elegir(g, c.vistos)
}

func (g *inventor) numeros(c *campo, n int) []any {
	r := make([]any, n)
	pocos := []float64{g.numero(c), g.numero(c), g.numero(c)}
	modo := g.IntN(6)
	for i := range r {
		x := g.numero(c)
		if modo == 0 {
			x = elegir(g, pocos)
		}
		r[i] = c.valor(x)
	}
	if modo == 1 || modo == 2 {
		slices.SortFunc(r, func(x, y any) int {
			m, _ := numeroDato(x)
			n, _ := numeroDato(y)
			return cmp.Compare(m, n) * (2*modo - 3)
		})
	}
	return r
}

func (g *inventor) lista(c *campo, n int) []any {
	if n < 0 {
		n = c.cantidad[0] + g.IntN(min(c.cantidad[1]-c.cantidad[0], 9)+1)
	}
	if c.clase == listaNumeros {
		return g.numeros(c, n)
	}
	r := make([]any, n)
	como := elegir(g, []string{"nombre", "nombre", "minúsculas"})
	for i := range r {
		s := g.texto(c.largo, -1)
		if i > 0 && g.IntN(4) == 0 {
			if x := g.parecido(r[g.IntN(i)].(string)); g.sirve(x) && len(x) >= c.largo[0] && len(x) <= c.largo[1] {
				s = x
			}
		}
		if g.f.parejos && s != "" {
			s = strings.ToLower(s)
			if como == "nombre" {
				s = strings.ToUpper(s[:1]) + s[1:]
			}
		}
		r[i] = s
	}
	return r
}

func (g *inventor) repetido(v any, n int) []any {
	r := make([]any, n)
	for i := range r {
		r[i] = v
	}
	return r
}

// meter cambia un elemento cualquiera de una lista o de una matriz.
func (g *inventor) meter(v, x any) any {
	l := slices.Clone(v.([]any))
	if len(l) == 0 {
		return []any{x}
	}
	i := []int{0, len(l) - 1, g.IntN(len(l))}[g.IntN(3)]
	if _, ok := l[i].([]any); ok {
		l[i] = g.meter(l[i], x)
	} else {
		l[i] = x
	}
	return l
}

func (g *inventor) clasesDeLetras() []string {
	var r []string
	for _, c := range []string{"aeiou", "bcdfg", "AEIOU", "BCDFG", "0123456789"} {
		if strings.Contains(g.f.letras, c[:1]) {
			r = append(r, c)
		}
	}
	return r
}

func (g *inventor) solo(letras string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = letras[g.IntN(len(letras))]
	}
	return string(b)
}

func (g *inventor) palabra(n int) string {
	clases := g.clasesDeLetras()
	if g.f.letras == "" { // no hay textos en los casos
		return ""
	}
	if len(clases) == 0 {
		return g.solo(g.f.letras, n)
	}
	b := make([]byte, n)
	for i := range b {
		c := elegir(g, clases)
		b[i] = c[g.IntN(len(c))]
	}
	return string(b)
}

// sirve dice si un texto se parece a los de los casos: mismas letras y los mismos usos del espacio.
func (g *inventor) sirve(s string) bool {
	for i := range len(s) {
		if !strings.Contains(g.f.letras, string(s[i])) {
			return false
		}
	}
	corto := strings.TrimSpace(s)
	return (g.f.enBlanco || corto != "" || s == "") && (g.f.bordes || s == corto) && (g.f.dobles || !strings.Contains(corto, "  "))
}

// texto arma uno de n caracteres; con n negativo, de un largo cualquiera.
func (g *inventor) texto(entre [2]int, n int) string {
	if g.f.letras == "" {
		return ""
	}
	libre := n < 0
	if libre {
		tope := entre[1]
		if g.IntN(3) > 0 {
			tope = min(tope, entre[0]+14)
		}
		n = entre[0] + g.IntN(tope-entre[0]+1)
	}
	for range 12 {
		s := ""
		switch g.IntN(7) {
		case 0:
			s = g.solo(g.f.letras, n)
		case 1:
			s = elegir(g, g.f.textos)
		case 2, 3:
			s = g.parecido(elegir(g, g.f.textos))
		case 4: // capicúa
			s = g.capicua(n)
		default:
			for len(s) < n {
				s += g.palabra(1 + g.IntN(8))
				if strings.Contains(g.f.letras, " ") {
					s += " "
				}
			}
			s = s[:min(n, len(s))]
		}
		if !libre || len(s) > entre[1] || len(s) < entre[0] {
			if len(s) > n {
				s = s[:n]
			}
			if len(s) < n {
				s += g.palabra(n - len(s))
			}
		}
		if g.sirve(s) {
			return s
		}
	}
	return g.palabra(n)
}

func (g *inventor) capicua(n int) string {
	s := []byte(g.palabra((n + 1) / 2))
	b := slices.Clone(s)
	slices.Reverse(b)
	return string(s) + string(b[n%2*min(1, len(b)):])
}

// parecido cambia algo chico: una letra, el largo, las mayúsculas, o nada.
func (g *inventor) parecido(s string) string {
	if s == "" {
		return s
	}
	i := g.IntN(len(s))
	otra := string(g.f.letras[g.IntN(len(g.f.letras))])
	switch g.IntN(8) {
	case 0:
		return strings.ToUpper(s)
	case 1:
		return strings.ToLower(s)
	case 2:
		return s[:i] + otra + s[i+1:]
	case 3:
		return s[:i] + s[i+1:]
	case 4:
		return s[:i] + otra + s[i:]
	case 5:
		return s + otra
	case 6:
		b := []byte(s)
		j := g.IntN(len(b))
		b[i], b[j] = b[j], b[i]
		return string(b)
	}
	return s
}
