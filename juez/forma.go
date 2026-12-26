package juez

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// La forma de un ejercicio dice cómo son los datos que recibe. Se deduce de los casos que escribió
// el profe y de sus límites («datos: largo 0..99»). Ante la duda se elige lo más parecido a los
// casos: inventar un dato que la consigna no permite haría rechazar un programa correcto.

// Limites son los que el profe declara en un renglón «datos:». Un nil quiere decir que no lo dijo.
type Limites struct {
	Largo    *[2]int     // de cada texto
	Cantidad *[2]int     // de elementos de un vector, o de datos que se ingresan
	Numeros  *[2]float64 // valor de cada número
}

var reLimite = regexp.MustCompile(`^(largo|cantidad|n[uú]meros)\s+(-?\d+(?:\.\d+)?)\s*\.\.\s*(-?\d+(?:\.\d+)?)$`)

func (l *Limites) leer(s string) error {
	s, _, _ = strings.Cut(s, "//")
	for _, parte := range strings.Split(s, ",") {
		m := reLimite.FindStringSubmatch(strings.TrimSpace(parte))
		if m == nil {
			return fmt.Errorf("no entiendo %q: se escribe largo 0..99, cantidad 1..50 o números 0..100", strings.TrimSpace(parte))
		}
		a, _ := strconv.ParseFloat(m[2], 64)
		b, _ := strconv.ParseFloat(m[3], 64)
		if a > b || m[1][0] != 'n' && (a < 0 || b > 2000 || a != math.Trunc(a) || b != math.Trunc(b)) {
			return fmt.Errorf("los límites %q no son válidos", strings.TrimSpace(parte))
		}
		switch m[1] {
		case "largo":
			l.Largo = &[2]int{int(a), int(b)}
		case "cantidad":
			l.Cantidad = &[2]int{int(a), int(b)}
		default:
			l.Numeros = &[2]float64{a, b}
		}
	}
	return nil
}

type clase int

const (
	unFijo clase = iota // siempre el mismo valor
	unNumero
	unTexto
	unaCuenta // el largo de otro campo
	listaNumeros
	listaTextos
	unaMatriz
)

// campo es uno de los datos: un parámetro de la función o algo que se le escribe al programa.
type campo struct {
	clase    clase
	fijo     any
	de       int  // unaCuenta: de qué campo
	columnas bool // unaCuenta: cuenta las columnas de una matriz, y no las filas
	entero   bool
	min, max float64
	sinCero  bool
	vistos   []float64
	largo    [2]int // de cada texto
	cantidad [2]int // de elementos de la lista
	orden    int    // 1 o -1 si las listas vienen siempre ordenadas
	igualA   int    // otra lista que tiene siempre el mismo largo; -1 si no hay
	formas   [][2]int
}

type forma struct {
	funcion string
	campos  []campo
	primero bool // programa: antes que los datos se escribe cuántos son
	cola    any  // programa: el dato que marca el final

	textos    []string // los que aparecen en los casos
	letras    string   // con qué caracteres se puede armar un texto
	enBlanco  bool     // hay algún texto de puros espacios
	bordes    bool     // hay textos con espacios en las puntas
	dobles    bool     // hay espacios seguidos
	parejos   bool     // en cada caso, todos los textos usan las mayúsculas igual
	noDecrece []int    // pares de números donde el segundo nunca es menor
	salidas   map[string]func(args []any) int
}

func numeroDato(v any) (float64, bool) {
	switch v := v.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

// normal pasa lo que se le escribe a un programa a int64, float64 o string.
func normal(v any) any {
	if n, ok := v.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return i
		}
		f, _ := n.Float64()
		return f
	}
	return v
}

// formas deduce una forma por cada función que se prueba, o una sola para un programa.
func (e *Ejercicio) formas() ([]*forma, error) {
	if e.Solucion.Codigo == "" || e.Solucion.Lenguaje != "c" && e.Solucion.Lenguaje != "python" {
		return nil, errors.New("falta una solución")
	}
	var r []*forma
	var ultimo error
	for _, nombre := range funcionesUsadas(e) {
		f, err := e.formaDe(nombre)
		if err != nil {
			ultimo = err
			continue
		}
		r = append(r, f)
	}
	if len(r) == 0 {
		return nil, ultimo
	}
	return r, nil
}

// Repasa dice si el juez puede inventar datos nuevos para este ejercicio.
func (e *Ejercicio) Repasa() bool {
	_, err := e.formas()
	return err == nil
}

// Total es la cantidad de casos con la que se cuenta: el repaso vale como uno más.
func (e *Ejercicio) Total() int { return len(e.Casos) + btoi(e.Repasa()) }

// Peso es lo que valen todos los casos juntos.
func (e *Ejercicio) Peso() float64 {
	n := e.PesoRepaso * float64(btoi(e.Repasa()))
	for _, c := range e.Casos {
		n += c.Peso
	}
	return n
}

// Desparejo dice si algún caso vale más que otro.
func (e *Ejercicio) Desparejo() bool {
	return e.Repasa() && e.PesoRepaso != e.Casos[0].Peso || slices.ContainsFunc(e.Casos, func(c Caso) bool { return c.Peso != e.Casos[0].Peso })
}

func (e *Ejercicio) formaDe(nombre string) (*forma, error) {
	f := &forma{funcion: nombre}
	var filas [][]any
	var casos []*Caso
	for i := range e.Casos {
		c := &e.Casos[i]
		if c.Exige != "" || c.Funcion != nombre {
			continue
		}
		casos = append(casos, c)
		if nombre != "" {
			filas = append(filas, c.Args)
			continue
		}
		fila := make([]any, len(c.Datos))
		for j, v := range c.Datos {
			fila[j] = normal(v)
		}
		filas = append(filas, fila)
	}
	if nombre == "" {
		var err error
		if filas, err = f.acomodar(filas); err != nil {
			return nil, err
		}
	}
	if len(filas) == 0 || len(filas[0]) == 0 {
		return nil, errors.New("no recibe datos")
	}
	f.mirarTextos(filas)
	fn := e.funcion(nombre)
	for j := range filas[0] {
		columna := make([]any, len(filas))
		for i := range filas {
			columna[i] = filas[i][j]
		}
		c := campo{igualA: -1}
		var p *Parametro
		if fn != nil {
			p = &fn.Parametros[j]
		}
		if err := c.deducir(e, f, columna, p); err != nil {
			return nil, err
		}
		f.campos = append(f.campos, c)
	}
	f.relacionar(filas)
	if fn != nil {
		if err := f.medirSalidas(fn, casos); err != nil {
			return nil, err
		}
	}
	if !slices.ContainsFunc(f.campos, func(c campo) bool { return c.clase != unFijo && c.clase != unaCuenta }) {
		return nil, errors.New("los datos son siempre los mismos")
	}
	return f, nil
}

// acomodar reconoce si un programa pide siempre lo mismo, pide primero cuántos datos son, o lee
// hasta un valor que marca el final. En los dos últimos, los datos pasan a ser una sola lista.
func (f *forma) acomodar(filas [][]any) ([][]any, error) {
	clases := func(v []any) (numeros, textos bool) {
		for _, x := range v {
			_, n := numeroDato(x)
			numeros, textos = numeros || n, textos || !n
		}
		return
	}
	todas := func(cumple func(v []any) bool) bool {
		return !slices.ContainsFunc(filas, func(v []any) bool { return len(v) == 0 || !cumple(v) })
	}
	if todas(func(v []any) bool {
		n, ok := v[0].(int64)
		numeros, textos := clases(v[1:])
		return ok && int(n) == len(v)-1 && !(numeros && textos)
	}) {
		f.primero = true
		r := make([][]any, len(filas))
		for i, v := range filas {
			r[i] = []any{v[1:]}
		}
		return r, nil
	}
	igual := todas(func(v []any) bool {
		if len(v) != len(filas[0]) {
			return false
		}
		for j := range v {
			_, a := numeroDato(v[j])
			_, b := numeroDato(filas[0][j])
			if a != b {
				return false
			}
		}
		return true
	})
	if igual {
		return filas, nil
	}
	if todas(func(v []any) bool {
		fin := v[len(v)-1]
		numeros, textos := clases(v)
		return fin == filas[0][len(filas[0])-1] && slices.Index(v, fin) == len(v)-1 && !(numeros && textos)
	}) {
		f.cola = filas[0][len(filas[0])-1]
		r := make([][]any, len(filas))
		for i, v := range filas {
			r[i] = []any{v[:len(v)-1]}
		}
		return r, nil
	}
	return nil, errors.New("cada caso escribe una cantidad distinta de datos y no se sabe por qué")
}

// recorrer visita cada texto que haya adentro de un valor.
func recorrer(v any, hacer func(string)) {
	switch v := v.(type) {
	case string:
		hacer(v)
	case []any:
		for _, x := range v {
			recorrer(x, hacer)
		}
	}
}

// estilo dice cómo usa las mayúsculas un texto.
func estilo(s string) string {
	switch {
	case s == strings.ToLower(s):
		return "minúsculas"
	case s == strings.ToUpper(s):
		return "mayúsculas"
	case s[1:] == strings.ToLower(s[1:]):
		return "nombre"
	}
	return "mezcla"
}

func (f *forma) mirarTextos(filas [][]any) {
	hay := map[byte]bool{}
	f.parejos = true
	for _, fila := range filas {
		deEsta := ""
		recorrer(any(fila), func(s string) {
			f.textos = append(f.textos, s)
			for i := range len(s) {
				hay[s[i]] = true
			}
			if s != "" && strings.TrimSpace(s) == "" {
				f.enBlanco = true
			}
			if s != strings.TrimSpace(s) {
				f.bordes = true
			}
			if strings.Contains(strings.TrimSpace(s), "  ") {
				f.dobles = true
			}
			if s != "" {
				if m := estilo(s); deEsta == "" {
					deEsta = m
				} else if m != deEsta || m == "mezcla" {
					f.parejos = false
				}
			}
		})
	}
	clases := []string{"abcdefghijklmnopqrstuvwxyz", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "0123456789"}
	for _, c := range clases {
		if slices.ContainsFunc([]byte(c), func(b byte) bool { return hay[b] }) {
			f.letras += c
		}
	}
	for b := byte(' '); b < 127; b++ {
		if hay[b] && !strings.Contains(strings.Join(clases, ""), string(b)) {
			f.letras += string(b)
		}
	}
	f.textos = sinRepetir(f.textos)
}

func sinRepetir[T comparable](v []T) []T {
	var r []T
	vistos := map[T]bool{}
	for _, x := range v {
		if !vistos[x] {
			vistos[x] = true
			r = append(r, x)
		}
	}
	return r
}

func (c *campo) deducir(e *Ejercicio, f *forma, columna []any, p *Parametro) error {
	iguales := !slices.ContainsFunc(columna, func(v any) bool { return Mostrar(v) != Mostrar(columna[0]) })
	if l, ok := columna[0].([]any); iguales && (p != nil && len(columna) > 1 || p != nil && ok && len(l) == 0 || len(columna) > 2) {
		c.clase, c.fijo = unFijo, columna[0]
		return nil
	}
	largos := func(tope int) {
		c.largo = [2]int{math.MaxInt, 0}
		for _, v := range columna {
			recorrer(v, func(s string) { c.largo = [2]int{min(c.largo[0], len(s)), max(c.largo[1], len(s))} })
		}
		if l := e.Limites.Largo; l != nil {
			c.largo = *l
		}
		if tope > 0 {
			c.largo[1] = min(c.largo[1], tope-1)
		}
	}
	numeros := func() {
		c.entero, c.min, c.max, c.sinCero = true, math.Inf(1), math.Inf(-1), true
		for _, v := range columna {
			for _, x := range aplanar(v) {
				if n, ok := numeroDato(x); ok {
					c.min, c.max = min(c.min, n), max(c.max, n)
					c.entero = c.entero && n == math.Trunc(n)
					c.sinCero = c.sinCero && n != 0
					c.vistos = append(c.vistos, n)
				}
			}
		}
		c.vistos = sinRepetir(c.vistos)
		if l := e.Limites.Numeros; l != nil {
			c.min, c.max, c.sinCero = l[0], l[1], false
		}
		c.sinCero = c.sinCero && c.min < 0
	}
	switch v := columna[0].(type) {
	case string:
		c.clase = unTexto
		tope := 0
		if p != nil && p.Tipo == Letra {
			c.largo = [2]int{1, 1}
			return nil
		} else if p != nil {
			tope = p.Dim1
		}
		largos(tope)
	case int64, float64:
		if p != nil && (p.Tipo == Salida || p.Tipo == SalidaDecimal) {
			return fmt.Errorf("%s entra con valores distintos", p.Nombre)
		}
		c.clase = unNumero
		numeros()
	case []any:
		if p != nil && (p.Tipo == Matriz || p.Tipo == MatrizDecimal) {
			c.clase = unaMatriz
			for _, x := range columna {
				m := x.([]any)
				c.formas = append(c.formas, [2]int{len(m), len(m[0].([]any))})
			}
			c.formas = sinRepetir(c.formas)
			numeros()
			return nil
		}
		c.cantidad = [2]int{math.MaxInt, 0}
		textos := p != nil && p.Tipo == Cadenas
		asc, desc := true, true
		for _, x := range columna {
			l := x.([]any)
			c.cantidad = [2]int{min(c.cantidad[0], len(l)), max(c.cantidad[1], len(l))}
			for i, y := range l {
				if _, ok := y.(string); ok {
					textos = true
				} else if i > 0 {
					a, _ := numeroDato(l[i-1])
					b, _ := numeroDato(y)
					asc, desc = asc && a <= b, desc && a >= b
				}
			}
		}
		if l := e.Limites.Cantidad; l != nil {
			c.cantidad = *l
		}
		if p != nil && p.Dim1 > 0 {
			c.cantidad[1] = min(c.cantidad[1], p.Dim1)
		}
		if textos {
			c.clase = listaTextos
			tope := 0
			if p != nil {
				tope = p.Dim2
			}
			largos(tope)
			return nil
		}
		c.clase = listaNumeros
		numeros()
		if len(c.vistos) == 0 {
			c.clase, c.fijo = unFijo, []any{}
			return nil
		}
		if c.cantidad[1] > 1 && asc != desc {
			c.orden = btoi(asc) - btoi(desc)
		}
	default:
		return fmt.Errorf("no se puede inventar un dato como %s", Mostrar(v))
	}
	return nil
}

func largoDe(v any) int {
	switch v := v.(type) {
	case string:
		return len(v)
	case []any:
		return len(v)
	}
	return -1
}

// relacionar busca datos que dependen de otros: un n que es el largo de un vector, dos vectores
// del mismo largo, o un rango que siempre va de menor a mayor.
func (f *forma) relacionar(filas [][]any) {
	siempre := func(cumple func(v []any) bool) bool {
		return !slices.ContainsFunc(filas, func(v []any) bool { return !cumple(v) })
	}
	esLista := func(c campo) bool { return c.clase == listaNumeros || c.clase == listaTextos }
	for i := range f.campos {
		c := &f.campos[i]
		_, numero := numeroDato(filas[0][i])
		for d := 1; d < len(f.campos) && numero; d++ { // primero los que tiene más cerca, hacia atrás
			for _, j := range []int{i - d, i + d} {
				if j < 0 || j >= len(f.campos) || c.clase == unaCuenta || !esLista(f.campos[j]) && f.campos[j].clase != unTexto && f.campos[j].clase != unaMatriz {
					continue
				}
				if siempre(func(v []any) bool { n, _ := numeroDato(v[i]); return int(n) == largoDe(v[j]) }) {
					c.clase, c.de = unaCuenta, j
				} else if f.campos[j].clase == unaMatriz && siempre(func(v []any) bool { n, _ := numeroDato(v[i]); return int(n) == largoDe(v[j].([]any)[0]) }) {
					c.clase, c.de, c.columnas = unaCuenta, j, true
				}
			}
		}
		for j := range i {
			if esLista(*c) && esLista(f.campos[j]) && len(filas) > 1 && c.igualA < 0 &&
				siempre(func(v []any) bool { return largoDe(v[i]) == largoDe(v[j]) }) {
				c.igualA = j
			}
		}
		if i > 0 && c.clase == unNumero && f.campos[i-1].clase == unNumero && len(filas) > 1 &&
			siempre(func(v []any) bool {
				a, _ := numeroDato(v[i-1])
				b, _ := numeroDato(v[i])
				return a <= b
			}) {
			f.noDecrece = append(f.noDecrece, i)
		}
	}
}

// medirSalidas averigua cuántos valores deja la función en cada parámetro que modifica.
func (f *forma) medirSalidas(fn *Funcion, casos []*Caso) error {
	f.salidas = map[string]func([]any) int{}
	for i, p := range fn.Parametros {
		n := 0
		for _, c := range casos {
			if _, ok := c.Modifica[p.Nombre]; ok {
				n++
			}
		}
		if n == 0 {
			continue
		}
		if n < len(casos) {
			return fmt.Errorf("no todos los casos dicen cómo queda %s", p.Nombre)
		}
		if p.Tipo == Cadena {
			f.salidas[p.Nombre] = func(a []any) int { return len(a[i].(string)) + 200 }
			continue
		}
		medir := func(v any) int {
			if p.enLista() {
				return len(aplanar(v))
			}
			return largoDe(v)
		}
		fijo := medir(casos[0].Modifica[p.Nombre])
		posibles := []func([]any) int{
			func([]any) int { return fijo },
			func(a []any) int { return medir(a[i]) },
			func(a []any) int { // todos los demás vectores juntos
				t := 0
				for j := range a {
					if l, ok := a[j].([]any); ok && j != i {
						t += len(l)
					}
				}
				return t
			},
		}
		if len(casos) == 1 {
			posibles[0], posibles[1] = posibles[1], posibles[0]
		}
		for _, cuanto := range posibles {
			if !slices.ContainsFunc(casos, func(c *Caso) bool { return cuanto(c.Args) != medir(c.Modifica[p.Nombre]) }) {
				f.salidas[p.Nombre] = cuanto
				break
			}
		}
		if f.salidas[p.Nombre] == nil {
			return fmt.Errorf("no se sabe cuántos valores deja la función en %s", p.Nombre)
		}
	}
	return nil
}
