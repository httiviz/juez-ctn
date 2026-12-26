package juez

import (
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Proponer escribe los casos de un ejercicio, para que el profe no tenga que hacerlo a mano. Corre
// su solución, descubre qué datos pide y qué contesta, prueba con muchos datos distintos y se queda
// con pocos casos bien diferentes entre sí. Todo sale de la solución: si está mal, los casos también.
// Por eso son una propuesta, que el profe revisa antes de guardar.

type Propuesta struct {
	Funciones string // las firmas, si el profe no las había escrito
	Casos     string // lo que ya había escrito, más lo nuevo
	Nuevos    int
	Avisos    []string // qué conviene revisar
}

// Motivo explica por qué no se pudo proponer nada. Está escrito para el profe.
type Motivo string

func (m Motivo) Error() string { return string(m) }

type proponente struct {
	f        Fuente
	sol      Entrega
	codigo   string // sin comentarios
	numeros  []float64
	b        *caja
	comandos map[string]comando
	avisos   []string
	sitios   []sitio
	fin      any // el dato que corta el ciclo de lectura
	finEn    int

	// Los límites que dice el enunciado; nil si no los dice.
	dicho                     *rango
	largoDicho, cantidadDicha int
}

func Proponer(f Fuente, sol Entrega) (p Propuesta, err error) {
	defer func() {
		if x := recover(); x != nil {
			log.Printf("se cayó una propuesta: %v\n%s", x, debug.Stack())
			err = fmt.Errorf("error del juez: %v", x)
		}
	}()
	if strings.TrimSpace(sol.Codigo) == "" {
		return p, Motivo("Pegá primero tu solución: los casos salen de ahí.")
	}
	if sol.Lenguaje != "c" && sol.Lenguaje != "python" {
		return p, Motivo("Los casos se pueden proponer solo para programas en C o en Python.")
	}
	sol.Codigo = normalizar(sol.Codigo)
	if f.Titulo = strings.TrimSpace(f.Titulo); f.Titulo == "" {
		f.Titulo = "Ejercicio"
	}
	f.Lenguajes, f.Errores = sol.Lenguaje, ""
	x := &proponente{f: f, sol: sol, codigo: sinComentarios(sol)}
	for _, n := range mirarCodigo(sol).numeros { // el tamaño de un vector no es un valor que importe
		if !regexp.MustCompile(`\[\s*` + regexp.QuoteMeta(fuente(n)) + `\s*\]`).MatchString(x.codigo) {
			x.numeros = append(x.numeros, n)
		}
	}
	x.leerEnunciado()
	cupo <- struct{}{}
	defer func() { <-cupo }()
	defer func() {
		if x.b != nil {
			x.b.cerrar()
		}
	}()

	if strings.TrimSpace(f.Funciones) == "" && !x.lee() {
		if err := x.buscarFunciones(); err != nil {
			return p, err
		}
		p.Funciones = x.f.Funciones
	} else if strings.TrimSpace(f.Funciones) == "" {
		if e := x.funcionesQueHay(); e != "" {
			x.avisar("Los casos son para el programa entero. Si preferís que el juez llame a una función, copiala en «Funciones que llama el juez», por ejemplo " + e + ", borrá los casos y volvé a proponer.")
		}
	}
	reglas, escritos := separarCasos(f.Casos)
	hayLimites := slices.ContainsFunc(reglas, func(s string) bool { return strings.HasPrefix(s, "datos:") })
	semillas := escritos
	if len(escritos) == 0 {
		base, err := x.ejercicio("usa: main")
		if err != nil {
			return p, err
		}
		if len(base.Funciones) > 0 {
			semillas, err = x.semillasDeFunciones(base)
		} else {
			semillas, err = x.semillasDePrograma(base)
		}
		if err != nil {
			return p, err
		}
		if l := x.limites(base); l != "" && !hayLimites && len(semillas) > 1 {
			reglas = append([]string{l}, reglas...)
			x.avisar("Revisá el renglón «" + l + "»: son los límites que supuse. Si tu enunciado dice otros, cambialos.")
		}
	}
	e, err := x.ejercicio(strings.Join(append(slices.Clone(reglas), semillas...), "\n"))
	if err != nil {
		return p, err
	}
	nuevos, err := x.elegirCasos(e, len(escritos))
	if err != nil {
		return p, err
	}
	p.Nuevos, p.Avisos = len(nuevos), x.avisos
	if len(nuevos) == 0 {
		return p, Motivo("No encontré ningún caso nuevo que agregue algo a los que ya escribiste.")
	}
	p.Casos = strings.Join(slices.Concat(reglas, escritos, nuevos), "\n")
	return p, nil
}

func (x *proponente) avisar(s string) {
	if !slices.Contains(x.avisos, s) {
		x.avisos = append(x.avisos, s)
	}
}

func (x *proponente) ejercicio(casos string) (*Ejercicio, error) {
	f := x.f
	f.Casos = casos
	e, err := f.Interpretar()
	if err != nil {
		return nil, Motivo("No pude proponer casos: " + err.Error() + ".")
	}
	e.Solucion = x.sol
	return e, nil
}

// separarCasos aparta las reglas del ejercicio («datos:», «usa:») de los casos de verdad.
func separarCasos(s string) (reglas, casos []string) {
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		_, sin := separarPeso(l)
		sin = strings.TrimSpace(strings.TrimPrefix(sin, "*"))
		switch {
		case l == "":
		case l[0] == '#' || strings.HasPrefix(l, "datos:") || reDirectiva.MatchString(l) || strings.HasPrefix(sin, "usa:") || sin == "repaso":
			reglas = append(reglas, l)
		default:
			casos = append(casos, l)
		}
	}
	return
}

func sinComentarios(sol Entrega) string {
	if sol.Lenguaje == "python" {
		return sol.Codigo
	}
	// Los comentarios se tapan, pero los textos entre comillas hacen falta.
	r := reTextoOComentario.ReplaceAllStringFunc(sol.Codigo, func(s string) string {
		if s[0] == '/' {
			return " "
		}
		return s
	})
	for _, m := range reDefine.FindAllStringSubmatch(r, -1) {
		r = regexp.MustCompile(`\b`+m[1]+`\b`).ReplaceAllString(r, m[2])
	}
	return r
}

var (
	reTextoOComentario = regexp.MustCompile(`(?s)"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|/\*.*?\*/|//[^\n]*`)
	reDefine           = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*define[ \t]+(\w+)[ \t]+\(?(-?\d+)\)?[ \t]*$`)
	reLeeC             = regexp.MustCompile(`\b(?:scanf|gets|fgets|getchar|getline|getch|getche|fgetc|getc|read)\s*\(`)
	reLeePython        = regexp.MustCompile(`\binput\s*\(|\bstdin\b`)
	reTieneMain        = regexp.MustCompile(`\bmain\s*\(`)
	reDefinicionC      = regexp.MustCompile(`(?s)((?:[A-Za-z_]\w*[\s*]+)+)([A-Za-z_]\w*)\s*\(([^(){};]*)\)\s*$`)
	reStructC          = regexp.MustCompile(`(?s)(?:typedef\s+)?struct\b[^(){};]*$`)
	reDef              = regexp.MustCompile(`(?m)^def\s+(\w+)\s*\(([^)]*)\)\s*(?:->\s*([\w\[\], ]+))?\s*:`)
)

// lee dice si la solución es un programa que le pide datos al usuario.
func (x *proponente) lee() bool {
	if x.sol.Lenguaje == "python" {
		return reLeePython.MatchString(x.codigo)
	}
	return reTieneMain.MatchString(x.codigo) && reLeeC.MatchString(x.codigo)
}

// funcionesQueHay da la primera función que se podría probar sola en un programa con main.
func (x *proponente) funcionesQueHay() string {
	otro := &proponente{f: x.f, sol: x.sol, codigo: x.codigo}
	if otro.sol.Lenguaje != "c" || otro.buscarFunciones() != nil {
		return ""
	}
	r := strings.Split(otro.f.Funciones, "\n")
	return r[len(r)-1]
}

// buscarFunciones saca de la solución las firmas de las funciones que se pueden probar.
func (x *proponente) buscarFunciones() error {
	var firmas, structs []string
	if x.sol.Lenguaje == "python" {
		tipos := map[string]string{"int": "int %s", "float": "float %s", "str": "char %s[]", "bool": "int %s", "list[int]": "int %s[]", "list[float]": "float %s[]"}
		for _, m := range reDef.FindAllStringSubmatch(x.codigo, -1) {
			vuelve, ok := map[string]string{"int": "int", "float": "float", "bool": "int", "str": "char*", "None": "void"}[strings.TrimSpace(m[3])]
			var ps []string
			for _, p := range strings.Split(m[2], ",") {
				nombre, tipo, _ := strings.Cut(p, ":")
				t, sabe := tipos[strings.ReplaceAll(strings.TrimSpace(tipo), " ", "")]
				ok = ok && sabe
				if sabe {
					ps = append(ps, fmt.Sprintf(t, strings.TrimSpace(nombre)))
				}
			}
			if ok {
				firmas = append(firmas, vuelve+" "+m[1]+"("+strings.Join(ps, ", ")+")")
			}
		}
		if len(firmas) == 0 && reDef.MatchString(x.codigo) {
			return Motivo("En Python no se ve qué tipo de dato recibe cada función. Escribila en «Funciones que llama el juez» como en C, por ejemplo int contar(char texto[]), y volvé a proponer.")
		}
	} else {
		hondo, desde := 0, 0
		limpio := limpiarC(x.codigo)
		for i := range len(limpio) {
			switch limpio[i] {
			case '{':
				if hondo == 0 {
					antes := limpio[desde:i]
					if m := reDefinicionC.FindStringSubmatch(antes); m != nil && m[2] != "main" {
						firmas = append(firmas, strings.Join(strings.Fields(strings.NewReplacer("static ", " ", "inline ", " ").Replace(m[1]+m[2]+"("+m[3]+")")), " "))
					} else if reStructC.MatchString(antes) {
						if fin := strings.IndexByte(limpio[i:], '}'); fin > 0 {
							if punto := strings.IndexByte(limpio[i+fin:], ';'); punto >= 0 {
								s := limpio[desde+strings.LastIndex(antes, "\n")+1 : i+fin+punto+1]
								if k := strings.Index(limpio[desde:i], "struct"); k >= 0 {
									if t := strings.Index(limpio[desde:i], "typedef"); t >= 0 && t < k {
										k = t
									}
									s = limpio[desde+k : i+fin+punto+1]
								}
								structs = append(structs, strings.Join(strings.Fields(s), " "))
							}
						}
					}
				}
				hondo++
			case '}':
				if hondo = max(0, hondo-1); hondo == 0 {
					desde = i + 1
				}
			case ';':
				if hondo == 0 {
					desde = i + 1
				}
			}
		}
	}
	e := &Ejercicio{}
	var bien []string
	for _, s := range structs {
		if e.leerEstructura(s) == nil {
			bien = append(bien, s)
		}
	}
	n := 0
	for _, s := range firmas {
		fn, err := e.leerFirma(s)
		if err != nil {
			x.avisar("La función " + s + " no la puedo llamar: " + err.Error() + ".")
			continue
		}
		if len(fn.Parametros) > 0 && e.funcion(fn.Nombre) == nil {
			e.Funciones = append(e.Funciones, fn)
			bien = append(bien, s)
			n++
		}
	}
	if n > 0 {
		x.f.Funciones = strings.Join(bien, "\n")
		return nil
	}
	if len(firmas) > 0 && x.sol.Lenguaje == "c" && !reTieneMain.MatchString(x.codigo) {
		return Motivo("No encontré ninguna función que reciba datos. Escribila en «Funciones que llama el juez».")
	}
	return nil // un programa que no pide nada: se mira lo que muestra
}

// abrir compila la solución para llamarla con los casos de e.
func (x *proponente) abrir(e *Ejercicio) error {
	var res Resultado
	var err error
	x.b, x.comandos, err = abrirCon(e, x.sol, &res)
	if err == nil && len(res.Errores) > 0 {
		a := res.Errores[0]
		if a.Linea > 0 {
			return Motivo(fmt.Sprintf("Tu solución no compila. Línea %d: %s.", a.Linea, a.Texto))
		}
		return Motivo("Tu solución no compila: " + a.Texto + ".")
	}
	return err
}

// ---- qué valor conviene para cada dato ----

type rango struct{ min, max float64 }

var rangos = []struct {
	re *regexp.Regexp
	r  rango
}{
	{regexp.MustCompile(`\b(?:nota|notas|puntaje|puntajes|porcentaje|calificaci\w+)\b`), rango{0, 100}},
	{regexp.MustCompile(`\b(?:edad|edades)\b`), rango{1, 90}},
	{regexp.MustCompile(`\bmes(?:es)?\b`), rango{1, 12}},
	{regexp.MustCompile(`\bdias?\b`), rango{1, 31}},
	{regexp.MustCompile(`\b(?:anho|anio|ano|year)s?\b`), rango{1900, 2100}},
	{regexp.MustCompile(`\bhoras?\b`), rango{0, 23}},
	{regexp.MustCompile(`\b(?:minutos?|segundos?)\b`), rango{0, 59}},
	{regexp.MustCompile(`\b(?:temperaturas?|saldos?|grados)\b`), rango{-20, 45}},
	{regexp.MustCompile(`\b(?:precios?|sueldos?|salarios?|montos?|costos?|ventas?|importes?)\b`), rango{1, 5000}},
	{regexp.MustCompile(`\b(?:lados?|base|altura|ancho|alto|radio|peso|distancia|kilos?|litros?)\b`), rango{1, 50}},
	{regexp.MustCompile(`factorial|fibonacci|exponente|potencia`), rango{0, 12}},
	{regexp.MustCompile(`\b(?:primo|perfecto|divisor(?:es)?|binario|digitos?|cifras?|tabla|multiplicar)\b`), rango{1, 200}},
}

var (
	reCantidad = regexp.MustCompile(`\bcuant\w+|\bcantidad\b|\btamanh?i?o\b|\bdimension\b|\bcant\b|\btam\b|\blargo del (?:vector|arreglo)\b|\bnumero de (?:elementos|alumnos|datos|notas|valores)\b`)
	reContinua = regexp.MustCompile(`continuar|desea|quiere|otro|otra|seguir|repetir|s n\b`)
	reCuenta   = regexp.MustCompile(`(?i)^(?:n|m|t|tam\w*|cant\w*|largo|long\w*|size|len\w*|dim\w*|elementos|n[a-z0-9]?|cuantos|filas?|fil|cols?|columnas?|f|c)$`)
	reDestino  = regexp.MustCompile(`(?i)dest|resul|salida|copia|nuev|inver|^res$|^out|^sal`)
	rePregunta = regexp.MustCompile(`(?i)^(?:es|son|hay|esta|está|existe|tiene|puede|valid|contiene|igual|cumple|verifica|is)`)
)

var (
	textosComunes = []string{"Hola mundo", "casa", "Programar en C", "reconocer", "a", "CTN 2026", "El perro corre", "AbcDe", "aaa", "Que? Si!", "HOLA", "12345", "hola Ana 7"}
	palabras      = []string{"casa", "Hola", "reconocer", "a", "CTN", "programa", "Ana", "sol", "abc123", "oso"}
	nombres       = []string{"Ana", "Luis", "Maria", "Jose", "Carla", "Bruno", "Elena", "Fabio", "Rosa", "Hugo"}
	apellidos     = []string{"Perez", "Gomez", "Lopez", "Rios", "Vera", "Sosa", "Diaz", "Ruiz", "Paz", "Benitez"}
	claves        = []string{"abcd1234", "abc", "12345678", "Colegio2026", "abcdefgh", "A1b2", "CLAVE123", "clave-larga1", "a1", "Clave#2026"}
	codigos       = []string{"PC125A", "ab200c", "1234", "X1", "PC-25", "AB1234", "zz000q", "PC125", "ABC", "A1B2C3"}
)

func textosPara(dice string, unaPalabra bool) []string {
	switch {
	case regexp.MustCompile(`clave|contrasen|password|pass\b`).MatchString(dice):
		return claves
	case regexp.MustCompile(`apellido`).MatchString(dice):
		return apellidos
	case regexp.MustCompile(`nombre|alumno|usuario|persona|ciudad`).MatchString(dice):
		return nombres
	case regexp.MustCompile(`codigo|matricula|patente|serie`).MatchString(dice):
		return codigos
	case unaPalabra || regexp.MustCompile(`palabra`).MatchString(dice):
		return palabras
	}
	return textosComunes
}

func (x *proponente) rangoDe(dice string, enLista bool) rango {
	if x.dicho != nil {
		return *x.dicho
	}
	for _, r := range rangos {
		if r.re.MatchString(dice) {
			return r.r
		}
	}
	if enLista {
		return rango{-100, 100}
	}
	return rango{0, 100}
}

// numero elige un valor del rango. Prefiere los que están escritos en la solución y sus vecinos.
func (x *proponente) numero(g *rand.Rand, r rango, decimal bool) any {
	var cerca []float64
	for _, n := range x.numeros {
		if n > 2 && n >= r.min && n <= r.max && n == math.Trunc(n) {
			cerca = append(cerca, n, max(r.min, n-1), min(r.max, n+1))
		}
	}
	n := math.Round(r.min + g.Float64()*(r.max-r.min))
	if len(cerca) > 0 && g.IntN(3) == 0 {
		n = cerca[g.IntN(len(cerca))]
	}
	if decimal {
		if g.IntN(2) == 0 && n < r.max {
			n += 0.5
		}
		return n
	}
	return int64(n)
}

// ---- programas enteros ----

// sitio es un lugar de la solución donde se lee un dato.
type sitio struct {
	dice     string // lo que muestra antes de leer, y el nombre de la variable
	busca    string // con qué se lo reconoce en la pantalla
	variable string
	clase    byte // e: entero, d: decimal, p: palabra, t: texto, l: letra
}

var (
	reSitioC = regexp.MustCompile(`\b(printf|puts)\s*\(\s*"((?:[^"\\\n]|\\.)*)"|\bscanf\s*\(\s*"((?:[^"\\\n]|\\.)*)"\s*([^;]*)|\b(?:f?gets)\s*\(\s*(\w+)|(\w+)(?:\[[^\]]*\])?\s*=\s*(?:getchar|getch|getche)\s*\(`)
	reConv   = regexp.MustCompile(`%(\*?)\d*(?:hh|h|ll|l|L)?([diuxofFeEgGsc]|\[\^?\]?[^\]]*\])`)
	reVar    = regexp.MustCompile(`[A-Za-z_]\w*`)
	reSitioP = regexp.MustCompile(`print\s*\(\s*f?(?:"([^"\n]*)"|'([^'\n]*)')|(?:\b(\w+)(?:\[[^\]]*\])?\s*=\s*)?((?:\w+(?:\.\w+)?\s*\(\s*)*)input\s*\(\s*(?:f?(?:"([^"\n]*)"|'([^'\n]*)'))?`)
	reCorta  = regexp.MustCompile(`\\.|%[-+ #0-9.*]*(?:hh|h|ll|l|L)?[a-zA-Z]|\{[^}]*\}`)
)

func (x *proponente) buscarSitios() {
	antes := ""
	agregar := func(variable string, clase byte) {
		s := sitio{variable: variable, clase: clase}
		for _, parte := range reCorta.Split(antes, -1) {
			if p := strings.TrimSpace(llano(parte)); len(p) > len(s.busca) {
				s.busca = p
			}
		}
		s.dice = strings.TrimSpace(llano(reCorta.ReplaceAllString(antes, " ") + " " + variable))
		x.sitios = append(x.sitios, s)
	}
	convertida := func(variable, como string) bool {
		return variable != "" && regexp.MustCompile(como+`\s*\(\s*`+variable+`\b`).MatchString(x.codigo)
	}
	if x.sol.Lenguaje == "python" {
		for _, m := range reSitioP.FindAllStringSubmatch(x.codigo, -1) {
			if !strings.Contains(m[0], "input") {
				antes = m[1] + m[2]
				continue
			}
			if m[5]+m[6] != "" {
				antes = m[5] + m[6]
			}
			clase := byte('t')
			switch {
			case strings.Contains(m[4], "int") || convertida(m[3], "int"):
				clase = 'e'
			case strings.Contains(m[4], "float") || convertida(m[3], "float"):
				clase = 'd'
			}
			agregar(m[3], clase)
			antes = ""
		}
		return
	}
	for _, m := range reSitioC.FindAllStringSubmatch(x.codigo, -1) {
		switch {
		case m[1] != "":
			antes = m[2]
			continue
		case m[5] != "":
			clase := byte('t')
			if convertida(m[5], `(?:atoi|atol|atoll|strtol)`) {
				clase = 'e'
			} else if convertida(m[5], `(?:atof|strtod)`) {
				clase = 'd'
			}
			agregar(m[5], clase)
		case m[6] != "":
			agregar(m[6], 'l')
		default:
			destinos := strings.Split(m[4], ",")
			i := 0
			for _, c := range reConv.FindAllStringSubmatch(m[3], -1) {
				if c[1] == "*" {
					continue
				}
				variable := ""
				if i++; i < len(destinos) {
					variable = reVar.FindString(destinos[i])
				}
				clase := map[byte]byte{'s': 'p', 'c': 'l', '[': 't', 'f': 'd', 'F': 'd', 'e': 'd', 'E': 'd', 'g': 'd', 'G': 'd'}[c[2][0]]
				if clase == 0 {
					clase = 'e'
				}
				agregar(variable, clase)
				antes = ""
			}
		}
		antes = ""
	}
}

// sitioDe adivina qué lectura es, por lo último que mostró el programa.
func (x *proponente) sitioDe(mostro string, ultimo int) int {
	mostro = llano(mostro)
	mejor, largo := -1, 0
	for d := 1; d <= len(x.sitios); d++ { // desde el que sigue al último: así desempata el orden
		i := (ultimo + d + len(x.sitios)) % len(x.sitios)
		if b := x.sitios[i].busca; len(b) > largo && strings.Contains(mostro, " "+b+" ") {
			mejor, largo = i, len(b)
		}
	}
	if mejor >= 0 {
		return mejor
	}
	if i := ultimo + 1; i < len(x.sitios) && x.sitios[i].busca == "" {
		return i
	}
	return max(ultimo, 0)
}

type corridaDe struct {
	datos []any
	d     dialogo
}

func entradaDe(datos []any) string {
	var b strings.Builder
	for _, v := range datos {
		if s, ok := v.(string); ok {
			b.WriteString(s + "\n")
		} else {
			b.WriteString(numero(v) + "\n")
		}
	}
	return b.String()
}

const demasiadosDatos = 26

var (
	errSigue = errors.New("sigue pidiendo datos")
	rePausa  = regexp.MustCompile(`\b(?:presione|pulse|presiona|tecla)\b`)
)

// probar corre la solución y dice si leyó también un dato de más, y qué mostró antes de pedirlo.
func (x *proponente) probar(e *Ejercicio, datos []any) (v vuelta, pide bool, mostro string, err error) {
	c := &Caso{Entrada: entradaDe(datos) + "0\n"}
	if v, err = ejecutar(x.b, e, c, x.sol.Lenguaje, x.comandos[""]); err != nil {
		return
	}
	leidos := 0
	for _, p := range v.d.pasos {
		leidos += btoi(p.Leyo)
	}
	if leidos > len(datos) {
		mostro = v.d.pasos[len(datos)].Sale
		pide = len(datos) == 0 || !rePausa.MatchString(llano(mostro))
	}
	return
}

// explorar conversa con la solución: le contesta cada vez que pide algo, hasta que termina.
func (x *proponente) explorar(e *Ejercicio, k int) (*corridaDe, error) {
	g := rand.New(rand.NewPCG(uint64(k), 77))
	var datos []any
	ultimo, veces := -1, map[int]int{}
	for len(datos) < demasiadosDatos {
		_, pide, mostro, err := x.probar(e, datos)
		if err != nil {
			return nil, err
		}
		if !pide {
			c := &Caso{Entrada: entradaDe(datos)}
			v, err := ejecutar(x.b, e, c, x.sol.Lenguaje, x.comandos[""])
			if err != nil || v.falla != nil || v.dudoso {
				return nil, err // con estos datos la solución se corta: no sirven
			}
			return &corridaDe{datos, v.d}, nil
		}
		i := x.sitioDe(mostro, ultimo)
		if x.fin != nil && i == x.finEn && veces[i] >= []int{4, 1, 3, 5, 2, 6}[k%6] {
			datos = append(datos, x.fin)
		} else {
			datos = append(datos, x.dato(x.sitios[i], k, veces[i], g))
		}
		ultimo = i
		veces[i]++
	}
	if x.fin == nil {
		if ok, err := x.buscarFin(e, datos, ultimo, veces); err != nil || ok {
			return nil, err
		}
		return nil, errSigue
	}
	return nil, nil
}

// buscarFin averigua con qué valor se corta un ciclo que lee «hasta que ingrese 0».
func (x *proponente) buscarFin(e *Ejercicio, datos []any, ultimo int, veces map[int]int) (bool, error) {
	for i, n := range veces {
		if n > veces[ultimo] {
			ultimo = i
		}
	}
	s := x.sitios[ultimo]
	var posibles []any
	for _, m := range regexp.MustCompile(`\b`+regexp.QuoteMeta(s.variable)+`(?:\[[^\]]*\])?\s*[!=<>]=?\s*(-?\d+)`).FindAllStringSubmatch(x.codigo, -1) {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		posibles = append(posibles, n, n-1, n+1)
	}
	if s.clase == 'e' || s.clase == 'd' {
		posibles = append(posibles, int64(0), int64(-1), int64(999), int64(9))
	} else {
		posibles = nil
		for _, t := range mirarCodigo(x.sol).textos {
			posibles = append(posibles, t)
		}
		posibles = append(posibles, "", "fin", "n", "N", "0")
	}
	for desde := range min(4, len(datos)) { // la lectura del ciclo puede no ser la primera
		for _, v := range sinRepetir(posibles) {
			prueba := append(slices.Clone(datos[:desde+3]), v)
			_, pide, _, err := x.probar(e, prueba)
			if err != nil {
				return false, err
			}
			if !pide {
				x.fin, x.finEn = v, ultimo
				return true, nil
			}
		}
	}
	return false, nil
}

func (x *proponente) dato(s sitio, k, vez int, g *rand.Rand) any {
	switch s.clase {
	case 'e', 'd':
		if s.clase == 'e' && reCantidad.MatchString(s.dice) {
			return int64([]int{5, 1, 3, 4, 2, 6, 7}[k%7])
		}
		if s.clase == 'e' && vez == 0 && slices.Contains([]string{"n", "cant", "cantidad", "tam"}, s.variable) {
			return int64([]int{5, 1, 3, 7, 10, 12, 2, 4, 6, 8, 9, 11, 15, 20}[k%14])
		}
		r := x.rangoDe(s.dice, vez > 0)
		if k%5 == 4 && r.min < 0 && r.max == 100 {
			r.max = -1 // una vuelta con todos negativos
		}
		return x.numero(g, r, s.clase == 'd')
	case 'l':
		if reContinua.MatchString(s.dice) {
			return []string{"s", "n"}[btoi(vez >= k%3)]
		}
		letras := mirarCodigo(x.sol).letras
		if len(letras) > 0 && k%3 == 0 {
			return string(letras[g.IntN(len(letras))])
		}
		return string("aBxE7zU"[k%7])
	}
	if reContinua.MatchString(s.dice) && s.clase == 'p' {
		return []string{"s", "n"}[btoi(vez >= k%3)]
	}
	if s.variable != "" && k%2 == 0 { // «strcmp(usuario, "admin")»: el dato que espera la solución
		m := regexp.MustCompile(`str\w*cmp\w*\s*\(\s*` + s.variable + `\s*,\s*"([^"\\%]+)"|\b` + s.variable + `\s*==\s*["']([^"'\\]+)["']`).FindStringSubmatch(x.codigo)
		if m != nil {
			return m[1] + m[2]
		}
	}
	lista := textosPara(s.dice, s.clase == 'p')
	if k%3 == 2 && g.IntN(3) == 0 { // algo que la solución quizás tenga que rechazar
		raros := []string{"R2D2", "ana", "LUIS", "x", "Ana Paz", ""}
		if s.clase == 'p' {
			raros = raros[:4]
		}
		return raros[g.IntN(len(raros))]
	}
	i := (k + vez*3) % len(lista)
	if vez > 0 && g.IntN(4) == 0 {
		i = k % len(lista) // de vez en cuando, uno repetido
	}
	return lista[i]
}

func (x *proponente) semillasDePrograma(e *Ejercicio) ([]string, error) {
	e.Casos = []Caso{{}}
	if err := x.abrir(e); err != nil {
		return nil, err
	}
	x.buscarSitios()
	if len(x.sitios) == 0 {
		x.sitios = []sitio{{clase: 't'}}
	}
	var cs []corridaDe
	for k := 0; k < 14; k++ {
		c, err := x.explorar(e, k)
		if errors.Is(err, errSigue) {
			return nil, Motivo("Tu solución sigue pidiendo datos y no encontré con qué valor termina. Escribí un caso de ejemplo y volvé a proponer: con eso alcanza.")
		}
		if err != nil {
			return nil, err
		}
		if c == nil {
			continue
		}
		if len(c.datos) == 0 { // no pide nada
			cs = []corridaDe{*c}
			break
		}
		if !slices.ContainsFunc(cs, func(o corridaDe) bool { return Mostrar(o.datos) == Mostrar(c.datos) }) {
			cs = append(cs, *c)
		}
	}
	if len(cs) == 0 {
		return nil, Motivo("Tu solución se corta con todos los datos que probé. Escribí un caso de ejemplo y volvé a proponer.")
	}
	ds := make([]dialogo, len(cs))
	for i, c := range cs {
		ds[i] = c.d
	}
	dicen, err := x.describir(ds)
	if err != nil {
		return nil, err
	}
	var r []string
	for i, c := range cs {
		if dicen[i] != "" {
			r = append(r, strings.TrimSpace(renglonDe(c.datos)+" => "+dicen[i]))
		}
	}
	for _, c := range cs {
		for _, p := range c.d.pasos[1:max(1, len(c.d.pasos)-1)] {
			if renglones := strings.Split(strings.TrimSpace(p.Sale), "\n"); len(renglones) > 1 {
				x.avisar("Tu programa también contesta entre un dato y otro. Eso no lo puse: si querés pedirlo, agregá por ejemplo tras 2: \"duplicado\".")
			}
		}
	}
	return r, nil
}

// renglonDe y fuente escriben los valores como van en un caso.
func renglonDe(v []any) string {
	r := make([]string, len(v))
	for i, y := range v {
		r[i] = fuente(y)
	}
	return strings.Join(r, ", ")
}

func fuente(v any) string {
	switch v := v.(type) {
	case float64:
		s := strconv.FormatFloat(v, 'f', -1, 64)
		if float64(float32(v)) == v { // un float de C: 8.47 y no 8.470000267
			s = strconv.FormatFloat(v, 'f', -1, 32)
		}
		if _, d, _ := strings.Cut(s, "."); len(d) > 6 {
			s = strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 6, 64), "0"), ".")
			if math.Abs(v) < 0.001 {
				s = strconv.FormatFloat(v, 'g', 6, 64)
			}
		}
		return s
	case []any:
		return "[" + renglonDe(v) + "]"
	case []float64:
		return "[" + renglonDe(aCualquiera(v)) + "]"
	case []string:
		r := make([]string, len(v))
		for i, s := range v {
			r[i] = Mostrar(s)
		}
		return "[" + strings.Join(r, ", ") + "]"
	case bool:
		return strconv.FormatBool(v)
	}
	return Mostrar(v)
}

func (c Control) fuente() string {
	s := strings.Join(c.Nombres, "|") + ": "
	if b, ok := c.Valor.(bool); ok {
		return s + map[bool]string{true: "si", false: "no"}[b]
	}
	if c.SinOrden {
		s += "sin orden "
	}
	return s + fuente(c.Valor)
}

// ---- qué contesta la solución ----

var (
	vacias = strings.Fields("el la los las un una unos unas de del en es son fue fueron y o a al con por para que se su sus tu lo hay " +
		"tiene tienen contiene hubo tu usted ingresaste encontraron encontro posee resultado resultados valor valores ingresado ingresados ingresada ingresadas programa vector arreglo array lista texto cadena frase elementos")
	genericas  = strings.Fields("cantidad total numero numeros cuenta final")
	sinonimos  = map[string]string{"mayor": "máximo", "maximo": "mayor", "menor": "mínimo", "minimo": "menor", "promedio": "media", "media": "promedio", "desaprobados": "reprobados", "reprobados": "desaprobados", "suma": "total"}
	contrarias = [][2]string{{"iguales", "distint"}, {"iguales", "diferent"}, {"par", "impar"}, {"positivo", "negativo"}, {"aprobado", "reprobado"}, {"aprobado", "desaprobado"}, {"encontrado", "falta"}}
)

// nombresPara da las formas de llamar a un resultado, de la mejor a la peor.
func nombresPara(dice string) []string {
	var buenas, otras, ultimas []string
	for _, p := range strings.Fields(llano(dice)) {
		switch {
		case len([]rune(p)) < 2 && p != "n" || p[0] >= '0' && p[0] <= '9':
		case slices.Contains(vacias, p):
			if len(p) > 3 {
				ultimas = append(ultimas, p)
			}
		case slices.Contains(genericas, p):
			otras = append(otras, p)
		default:
			buenas = append(buenas, p)
		}
	}
	r := append(buenas, otras...)
	palabras := strings.Fields(llano(dice))
	for _, n := range []int{2, 3} { // «suma pares» no alcanza con una sola palabra
		for i := 0; i+n <= len(palabras); i++ {
			r = append(r, strings.Join(palabras[i:i+n], " "))
		}
	}
	return sinRepetir(append(r, ultimas...))
}

type rotulo struct {
	dice    string
	despues string // lo que sigue: «tiene 3 palabras»
	valores []float64
}

// rotulos separa lo que se muestra en «palabras: números».
func rotulos(final string) []rotulo {
	var r []rotulo
	ts := trozos(final, false)
	for i := 0; i < len(ts); {
		desde := i
		for i < len(ts) && !ts[i].esNumero() {
			if i > desde && ts[i].renglon != ts[i-1].renglon { // el rótulo es lo último antes del número
				desde = i
			}
			i++
		}
		var dice []string
		for _, t := range ts[desde:i] {
			dice = append(dice, t.palabra)
		}
		numeros := i
		for i < len(ts) && ts[i].esNumero() {
			i++
		}
		if numeros == i {
			break
		}
		x := rotulo{dice: strings.Join(dice, " ")}
		if i-numeros == 1 {
			for j := i; j < len(ts) && !ts[j].esNumero() && ts[j].renglon == ts[numeros].renglon; j++ {
				x.despues = strings.TrimSpace(x.despues + " " + ts[j].palabra)
			}
			if len(dice) == 0 {
				x.dice, x.despues = x.despues, ""
			}
		}
		for _, t := range ts[numeros:i] {
			x.valores = append(x.valores, t.numero)
		}
		r = append(r, x)
	}
	return r
}

// describir escribe el resultado de cada corrida: lo que se nombra igual en todas y va cambiando.
func (x *proponente) describir(ds []dialogo) ([]string, error) {
	// Lo que contesta a cada dato también sale después del último: no es un resultado del final.
	sinDatos := func(l string, d dialogo) string {
		for _, p := range d.pasos {
			if e := strings.TrimSpace(p.Entra); e != "" {
				l = strings.ReplaceAll(l, e, "•")
				l = strings.ReplaceAll(l, strings.ToUpper(e), "•")
			}
		}
		return strings.TrimSpace(l)
	}
	respuestas := map[string]bool{}
	for _, d := range ds {
		for _, p := range d.pasos[min(1, len(d.pasos)-1) : len(d.pasos)-1] {
			for _, l := range strings.Split(p.Sale, "\n") {
				respuestas[sinDatos(l, d)] = true
			}
		}
	}
	finales := make([]string, len(ds))
	partes := make([][]string, len(ds))
	usados := map[string]bool{} // renglones que ya explica algún control
	for i, d := range ds {
		finales[i] = componer.Replace(d.final())
	}
	poner := func(ctl Control, leidos []Control) {
		for i, l := range leidos {
			if l.Valor != nil {
				l.Nombres = ctl.Nombres
				partes[i] = append(partes[i], l.fuente())
			}
		}
	}
	// «Invertida: aloh»: un texto distinto cada vez, después de un mismo rótulo.
	conNombre := 0
	for _, l := range strings.Split(finales[0], "\n") {
		antes, _, ok := strings.Cut(l, ": ")
		if antes += ": "; !ok || len(ds) < 3 || strings.TrimSpace(llano(antes)) == "" {
			continue
		}
		resto := make([]string, len(ds))
		distintos, conLetras := map[string]bool{}, 0
		for i, f := range finales {
			for _, l := range strings.Split(f, "\n") {
				if r, ok := strings.CutPrefix(l, antes); ok {
					resto[i] = r
				}
			}
			distintos[resto[i]] = true
			conLetras += btoi(strings.ContainsFunc(resto[i], unicode.IsLetter))
		}
		if len(distintos)*2 <= len(ds) || conLetras*2 <= len(ds) || strings.Join(resto, "") == "" {
			continue
		}
		for i, r := range resto {
			finales[i] = strings.Replace(finales[i], antes+r, "", 1)
			if strings.TrimSpace(r) != "" {
				partes[i] = append(partes[i], "igual "+Mostrar(r))
			}
		}
		conNombre++
	}
	// Los resultados con nombre y número.
	todos := make([][]rotulo, len(ds))
	var orden []string
	veces := map[string]int{}
	for i, f := range finales {
		todos[i] = rotulos(reVineta.ReplaceAllString(f, "$1"))
		propios := map[string]int{}
		for _, r := range todos[i] {
			if propios[r.dice]++; propios[r.dice] == 1 && !slices.Contains(orden, r.dice) {
				orden = append(orden, r.dice)
			}
		}
		for d, n := range propios {
			if n == 1 {
				veces[d]++
			} else {
				veces[d] = -1000 // dos veces el mismo nombre: no se sabe cuál es cuál
			}
		}
	}
	despues := map[string]string{}
	for _, rs := range todos {
		for _, r := range rs {
			despues[r.dice] = r.despues
		}
	}
	valoresDe := func(i int, dice string) []float64 {
		for _, r := range todos[i] {
			if r.dice == dice {
				return r.valores
			}
		}
		return nil
	}
	for _, dice := range orden {
		if dice == "" || veces[dice]*2 < len(ds) {
			continue
		}
		lista, cambia := false, len(ds) == 1
		for i := range ds {
			v := valoresDe(i, dice)
			lista = lista || len(v) != 1 && (len(v) > 1 || veces[dice] == len(ds))
			cambia = cambia || fmt.Sprint(v) != fmt.Sprint(valoresDe(0, dice))
		}
		if !cambia || !lista && veces[dice] < len(ds) {
			continue
		}
		prueba := func(nombres ...string) ([]Control, bool) {
			mo := molde{control: Control{Nombres: nombres, Valor: 0.0}}
			if lista {
				mo.control.Valor = []float64{}
			}
			leidos := make([]Control, len(ds))
			for i, d := range ds {
				v := valoresDe(i, dice)
				c, ok := mo.leer(d)
				if len(v) == 0 {
					if ok {
						return nil, false
					}
					continue
				}
				if !ok || !lista && c.Valor != v[0] || lista && fmt.Sprint(c.Valor) != fmt.Sprint(v) {
					return nil, false
				}
				c.Margen = 0
				leidos[i] = c
			}
			return leidos, true
		}
		nombres := append(nombresPara(dice), nombresPara(despues[dice])...)
		// Primero los que no aparecen en otro resultado: «impares» y no «suma».
		slices.SortStableFunc(nombres, func(a, b string) int {
			otro := func(n string) int {
				return btoi(slices.ContainsFunc(orden, func(o string) bool { return o != dice && len(apariciones(trozos(o, false), n)) > 0 }))
			}
			return otro(a) - otro(b)
		})
		for _, n := range nombres {
			leidos, ok := prueba(n)
			if !ok {
				continue
			}
			ctl := Control{Nombres: []string{n}}
			if s := sinonimos[n]; s != "" && !slices.ContainsFunc(orden, func(o string) bool {
				return o != dice && strings.Contains(llano(o), strings.TrimSpace(llano(s)))
			}) {
				if _, ok := prueba(n, s); ok {
					ctl.Nombres = append(ctl.Nombres, s)
				}
			}
			poner(ctl, leidos)
			conNombre++
			break
		}
	}
	// Las listas de textos, debajo de un título.
	hayLista := false
	if mo := (molde{control: Control{Valor: []string{}}}); len(ds) > 1 {
		leidos := make([]Control, len(ds))
		titulo, cuantos := "", 0
		for i, d := range ds {
			if c, ok := mo.leer(d); ok && len(c.Valor.([]string)) > 0 {
				leidos[i] = c
				cuantos++
				for _, l := range c.Valor.([]string) {
					usados[l] = true
				}
				renglones := strings.Split(finales[i], "\n")
				for j, l := range renglones {
					if strings.HasSuffix(strings.TrimSpace(l), ":") && j+1 < len(renglones) && strings.TrimSpace(reVineta.ReplaceAllString(renglones[j+1], "")) == c.Valor.([]string)[0] {
						titulo = l
					}
				}
			}
		}
		distintas := map[string]bool{}
		for _, l := range leidos {
			distintas[fmt.Sprint(l.Valor)] = true
		}
		if ns := nombresPara(titulo); cuantos*2 >= len(ds) && len(distintas) > 1 && slices.ContainsFunc(finalesDe(leidos), func(s string) bool { return strings.ContainsAny(strings.ToLower(s), "abcdefghijklmnopqrstuvwxyz") }) {
			ctl := Control{Nombres: []string{"lista"}}
			if len(ns) > 0 {
				ctl.Nombres = ns[:1]
			}
			poner(ctl, leidos)
			hayLista = true
			conNombre++
		} else {
			clear(usados)
		}
	}
	// Los mensajes que cambian de una corrida a otra.
	mensajes := make([][]string, len(ds))
	cuenta := map[string]int{}
	var distintos []string
	for i, f := range finales {
		for _, l := range strings.Split(f, "\n") {
			l = strings.TrimSpace(reVineta.ReplaceAllString(l, ""))
			if strings.TrimSpace(llano(l)) == "" || strings.ContainsAny(l, "0123456789") || strings.HasSuffix(l, ":") || usados[l] || slices.Contains(mensajes[i], l) || respuestas[sinDatos(l, ds[i])] {
				continue
			}
			mensajes[i] = append(mensajes[i], l)
			if cuenta[l]++; cuenta[l] == 1 {
				distintos = append(distintos, l)
			}
		}
	}
	distintos = slices.DeleteFunc(distintos, func(l string) bool { return cuenta[l] == len(ds) && len(ds) > 1 })
	explicados := map[string]bool{}
	siNo := func(nombres ...string) bool {
		leidos := make([]Control, len(ds))
		hay := map[bool]bool{}
		dice := map[bool][]string{}
		for i := range ds {
			ctl := Control{Nombres: nombres}
			dio, ok := revisarSiNo(finales[i], ctl)
			if !ok {
				return false
			}
			leidos[i] = Control{Valor: dio}
			hay[dio] = true
			for _, m := range mensajes[i] {
				for _, n := range nombres {
					if cuenta[m] < len(ds) && len(apariciones(trozos(m, false), strings.TrimPrefix(n, "!"))) > 0 || cuenta[m] < len(ds) && strings.Contains(llano(m), "no "+strings.TrimPrefix(n, "!")) {
						dice[dio] = append(dice[dio], m)
					}
				}
			}
		}
		if !hay[true] || !hay[false] || len(dice[true]) == 0 || len(dice[false]) == 0 || slices.ContainsFunc(dice[true], func(m string) bool { return slices.Contains(dice[false], m) }) {
			return false
		}
		for _, m := range append(dice[true], dice[false]...) {
			explicados[m] = true
		}
		poner(Control{Nombres: nombres}, leidos)
		conNombre++
		return true
	}
	for _, m := range distintos {
		if explicados[m] {
			continue
		}
		ns := nombresPara(m)
		slices.Reverse(ns)
		ns = slices.DeleteFunc(ns, func(n string) bool { return strings.Contains(n, " ") || n == "no" })
		if slices.ContainsFunc(ns, func(n string) bool { return siNo(n) }) {
			continue
		}
		for _, par := range contrarias {
			tiene := func(pre string) string {
				for _, o := range distintos {
					for _, p := range strings.Fields(llano(o)) {
						if strings.HasPrefix(p, pre) {
							return p
						}
					}
				}
				return ""
			}
			a, b := tiene(par[0]), tiene(par[1])
			if a != "" && b != "" && siNo(a, "!"+b) {
				break
			}
		}
	}
	textual := false
	for i, ms := range mensajes {
		for _, m := range ms {
			if !explicados[m] && !hayLista && slices.Contains(distintos, m) {
				partes[i] = append(partes[i], Mostrar(m))
				textual = true
			}
		}
	}
	if textual {
		x.avisar("Los mensajes entre comillas se buscan con esas palabras. Si el alumno puede decirlo de otra forma, separá las opciones con |, por ejemplo \"duplicado|repetido\".")
	}
	r := make([]string, len(ds))
	if conNombre == 0 && !textual { // nada con nombre: los números del final, o la pantalla entera
		cuantos, cambia, varia := -1, false, len(ds) == 1
		ns := make([][]float64, len(ds))
		for i, f := range finales {
			ns[i] = valores(numerosDe(f, false))
			if cuantos >= 0 && len(ns[i]) != cuantos {
				varia = true
			}
			cuantos = len(ns[i])
			cambia = cambia || fmt.Sprint(ns[i]) != fmt.Sprint(ns[0])
		}
		for i, f := range finales {
			switch {
			case cambia && !varia && cuantos > 0 && cuantos <= 4:
				r[i] = renglonDe(aCualquiera(ns[i]))
			case strings.TrimSpace(f) != "" && len(f) < 400:
				r[i] = "exacta " + Mostrar(strings.TrimRight(f, " \n\t"))
			}
		}
		if strings.Join(r, "") == "" {
			return nil, Motivo("No pude entender qué muestra tu solución. Hacé que nombre cada resultado, por ejemplo Promedio: 7.50, o escribí un caso de ejemplo.")
		}
		if !cambia || varia {
			x.avisar("Tu solución no nombra los resultados, así que se compara la pantalla entera. Conviene que muestre algo como «Mayor: 9».")
		}
		return r, nil
	}
	for i := range partes {
		r[i] = strings.Join(partes[i], ", ")
	}
	return r, nil
}

func finalesDe(cs []Control) []string {
	var r []string
	for _, c := range cs {
		if l, ok := c.Valor.([]string); ok {
			r = append(r, l...)
		}
	}
	return r
}

// ---- funciones ----

// papel es para qué sirve un parámetro.
type papel struct {
	cuentaDe int // -1, o la lista de la que dice cuántos elementos hay
	columnas bool
	sale     bool // solo lleva un resultado hacia afuera
}

var reDims = regexp.MustCompile(`(\w+)\s*\[\s*(\w*)\s*\](?:\s*\[\s*(\w*)\s*\])?`)

func papeles(fn *Funcion) []papel {
	r := make([]papel, len(fn.Parametros))
	esLista := func(p Parametro) bool {
		switch p.Tipo {
		case Vector, VectorDecimal, Matriz, MatrizDecimal, Cadenas, Registros:
			return true
		}
		return false
	}
	con := map[int]bool{}
	dims := map[string][2]string{}
	for _, m := range reDims.FindAllStringSubmatch(fn.Firma, -1) {
		dims[m[1]] = [2]string{m[2], m[3]}
	}
	for i := range r {
		r[i].cuentaDe = -1
		p := fn.Parametros[i]
		if p.Tipo != Entero {
			continue
		}
		for j, q := range fn.Parametros { // int M[n][m]
			if d := dims[q.Nombre]; esLista(q) && r[i].cuentaDe < 0 && (d[0] == p.Nombre || d[1] == p.Nombre) {
				r[i].cuentaDe, r[i].columnas, con[j] = j, d[0] != p.Nombre, true
			}
		}
		if r[i].cuentaDe >= 0 || !reCuenta.MatchString(p.Nombre) {
			continue
		}
		for d := 1; d < len(r) && r[i].cuentaDe < 0; d++ {
			for _, j := range []int{i - d, i + d} {
				if j < 0 || j >= len(r) || !esLista(fn.Parametros[j]) || r[i].cuentaDe >= 0 {
					continue
				}
				matriz := fn.Parametros[j].Tipo == Matriz || fn.Parametros[j].Tipo == MatrizDecimal
				if !con[j] || matriz {
					r[i].cuentaDe, r[i].columnas = j, matriz && (con[j] || strings.HasPrefix(strings.ToLower(p.Nombre), "c"))
					con[j] = true
				}
			}
		}
	}
	if !slices.ContainsFunc(r, func(p papel) bool { return p.cuentaDe >= 0 }) { // «int v[], int elementos»
		for i, p := range fn.Parametros {
			if i > 0 && p.Tipo == Entero && esLista(fn.Parametros[i-1]) && fn.Parametros[i-1].Dim1 == 0 {
				r[i].cuentaDe, con[i-1] = i-1, true
			}
		}
	}
	antes, textos := false, 0
	for i, p := range fn.Parametros {
		switch {
		case esLista(p) && antes && !con[i] && p.Tipo != Matriz && p.Tipo != MatrizDecimal:
			r[i].sale = true
		case p.Tipo == Salida || p.Tipo == SalidaDecimal:
			r[i].sale = true
		case p.Tipo == Cadena:
			if textos++; reDestino.MatchString(p.Nombre) && len(fn.Parametros) > 1 && !strings.Contains(fn.Firma, "const char *"+p.Nombre) {
				r[i].sale = true
			}
		}
		antes = antes || esLista(p)
	}
	return r
}

// fila inventa los argumentos de una llamada.
func (x *proponente) fila(fn *Funcion, ps []papel, k int, g *rand.Rand) []any {
	args := make([]any, len(ps))
	total := 0
	textos := 0
	dice := func(p Parametro) string {
		return strings.TrimSpace(llano(reMayusculas.ReplaceAllString(p.Nombre+" "+fn.Nombre, "$1 $2")))
	}
	unTextoPara := func(p Parametro, k int) string {
		lista := textosPara(strings.TrimSpace(llano(p.Nombre)), false)
		s := lista[k%len(lista)]
		if p.Dim1 > 0 && len(s) >= p.Dim1 {
			s = s[:p.Dim1-1]
		}
		return s
	}
	for i, p := range fn.Parametros {
		if ps[i].sale && p.Tipo != Cadena && p.Tipo != Salida && p.Tipo != SalidaDecimal {
			args[i] = []any{}
			continue
		}
		r := x.rangoDe(dice(p), p.Tipo == Matriz || p.Tipo == MatrizDecimal || conVector(fn))
		if k%5 == 4 && r.min < 0 && r.max == 100 {
			r.max = -1
		}
		decimal := p.elemento().Tipo == Decimal || p.Tipo == Decimal
		switch p.Tipo {
		case Salida, SalidaDecimal:
			args[i] = int64(0)
		case Entero, Decimal:
			args[i] = x.numero(g, r, decimal)
		case Letra:
			args[i] = string("aoEs7n"[k%6])
		case Cadena:
			if args[i] = ""; !ps[i].sale {
				s := unTextoPara(p, k+3*textos)
				if textos > 0 { // dos textos: a veces iguales, a veces parecidos
					otro, _ := args[slices.IndexFunc(fn.Parametros, func(q Parametro) bool { return q.Tipo == Cadena })].(string)
					switch k % 5 {
					case 0:
						s = otro
					case 1:
						s = otro + "s"
					case 3:
						s = strings.ToUpper(otro)
					}
				}
				args[i] = s
				textos++
			}
		case Vector, VectorDecimal, Cadenas:
			n := []int{5, 3, 1, 4, 6, 2}[(k+total)%6]
			if tiene := slices.ContainsFunc(ps, func(q papel) bool { return q.cuentaDe == i }); !tiene && p.Dim1 > 0 {
				n = p.Dim1
			} else if p.Dim1 > 0 {
				n = min(n, p.Dim1)
			}
			l := make([]any, n)
			for j := range l {
				if p.Tipo == Cadenas {
					l[j] = unTextoPara(Parametro{Nombre: p.Nombre + " nombre", Dim1: p.Dim2}, k+j*3)
				} else {
					l[j] = x.numero(g, r, decimal)
				}
			}
			if n > 2 && k%3 == 1 {
				l[n-1] = l[0] // uno repetido
			}
			args[i] = l
			total++
		case Matriz, MatrizDecimal:
			filas, cols := p.Dim1, p.Dim2
			if filas == 0 {
				filas = []int{3, 2, 4, 1}[k%4]
			}
			if cols == 0 {
				cols = filas
				if slices.ContainsFunc(ps, func(q papel) bool { return q.cuentaDe == i && q.columnas }) {
					cols = []int{3, 4, 2, 3}[k%4]
				}
			}
			m := make([]any, filas)
			for a := range m {
				f := make([]any, cols)
				for b := range f {
					f[b] = x.numero(g, r, decimal)
				}
				m[a] = f
			}
			args[i] = m
			total++
		}
	}
	for i := range ps {
		j := ps[i].cuentaDe
		if j < 0 {
			continue
		}
		l, _ := args[j].([]any)
		if args[i] = int64(len(l)); ps[i].columnas && len(l) > 0 {
			f, _ := l[0].([]any)
			args[i] = int64(len(f))
		}
	}
	// Una búsqueda tiene que encontrar algo la mitad de las veces.
	for i, p := range fn.Parametros {
		if p.Tipo != Entero && p.Tipo != Decimal && p.Tipo != Letra || ps[i].cuentaDe >= 0 || k%2 == 1 {
			continue
		}
		for j, q := range fn.Parametros {
			switch l := args[j].(type) {
			case []any:
				if len(l) > 0 && (q.Tipo == Vector && p.Tipo == Entero || q.Tipo == VectorDecimal && p.Tipo == Decimal) {
					args[i] = l[k%len(l)]
				}
			case string:
				if p.Tipo == Letra && l != "" && q.Tipo == Cadena {
					args[i] = string(l[k%len(l)])
				}
			}
		}
	}
	return args
}

// conVector: en una función con un vector, los números sueltos suelen ser algo que se busca en él.
func conVector(fn *Funcion) bool {
	return slices.ContainsFunc(fn.Parametros, func(p Parametro) bool { return p.Tipo == Vector || p.Tipo == VectorDecimal })
}

var reMayusculas = regexp.MustCompile(`(\p{Ll})(\p{Lu})`)

func (x *proponente) semillasDeFunciones(e *Ejercicio) ([]string, error) {
	type prueba struct {
		fn   *Funcion
		ps   []papel
		args [][]any
	}
	var todas []prueba
	e.Casos = nil
	for i := range e.Funciones {
		fn := &e.Funciones[i]
		if slices.ContainsFunc(fn.Parametros, func(p Parametro) bool { return p.Tipo == Registro || p.Tipo == Registros || p.Tipo == SalidaRegistro }) {
			x.avisar("La función " + fn.Nombre + " recibe un struct: esos casos escribilos a mano.")
			continue
		}
		if len(fn.Parametros) == 0 {
			continue
		}
		l := prueba{fn: fn, ps: papeles(fn)}
		g := rand.New(rand.NewPCG(uint64(i), 99))
		for k := range max(4, min(13, 40/len(e.Funciones))) {
			l.args = append(l.args, x.fila(fn, l.ps, k, g))
		}
		todas = append(todas, l)
		e.Casos = append(e.Casos, Caso{Funcion: fn.Nombre, Args: l.args[0]})
	}
	if len(todas) == 0 {
		return nil, Motivo("No encontré ninguna función que pueda llamar sola. Escribí un caso de ejemplo y volvé a proponer.")
	}
	if err := x.abrir(e); err != nil {
		return nil, err
	}
	var r []string
	for _, l := range todas {
		if f := x.comandos[l.fn.Nombre].falta; f != nil {
			x.avisar("La función " + l.fn.Nombre + " no está como la escribiste: " + f.Texto + ".")
			continue
		}
		nuevas, err := x.probarFuncion(e, l.fn, l.ps, l.args, len(todas) > 1)
		if err != nil {
			return nil, err
		}
		r = append(r, nuevas[:min(len(nuevas), max(2, 32/len(todas)))]...)
	}
	if len(r) == 0 {
		return nil, Motivo(strings.Join(append(x.avisos, "Escribí un caso de ejemplo y volvé a proponer."), " "))
	}
	return r, nil
}

// intento es lo que pasó al llamar a una función con unos datos.
type intento struct {
	args []any
	v    vuelta
}

// probarFuncion llama a la función con cada fila y escribe un caso con lo que devolvió y lo que cambió.
func (x *proponente) probarFuncion(e *Ejercicio, fn *Funcion, ps []papel, filas [][]any, conNombre bool) ([]string, error) {
	var bien []intento
	lee := false
	for _, args := range filas {
		c := &Caso{Funcion: fn.Nombre, Args: make([]any, len(args)), Modifica: map[string]any{}}
		lugar := 4
		for _, a := range args {
			if l, ok := a.([]any); ok {
				lugar += len(aplanar(l))
			}
		}
		for i, p := range fn.Parametros {
			a := args[i]
			if p.Tipo == Decimal || p.Tipo == VectorDecimal || p.Tipo == MatrizDecimal || p.Tipo == SalidaDecimal {
				a = aDecimal(a)
			}
			switch {
			case p.Tipo == Salida || p.Tipo == SalidaDecimal:
				a = []any{a}
				c.Modifica[p.Nombre] = a
			case p.Tipo == Cadena && (ps[i].sale || fn.Devuelve == Nada):
				c.Modifica[p.Nombre] = strings.Repeat("x", len(a.(string))+200)
			case ps[i].sale:
				c.Modifica[p.Nombre] = slices.Repeat([]any{int64(0)}, max(lugar, p.Dim1))
			}
			c.Args[i] = a
		}
		v, err := ejecutar(x.b, e, c, x.sol.Lenguaje, x.comandos[fn.Nombre])
		if err != nil {
			return nil, err
		}
		lee = lee || v.d.pidioMas
		if v.falla == nil && !v.dudoso && !v.d.pidioMas {
			bien = append(bien, intento{args, v})
		}
	}
	if lee {
		x.avisar("La función " + fn.Nombre + " le pide datos al usuario: no la puse. Para probarla, escribí un caso como los de la guía.")
		return nil, nil
	}
	if len(bien) == 0 {
		x.avisar("La función " + fn.Nombre + " se corta con los datos que probé: no la puse.")
		return nil, nil
	}
	// Qué parámetros cambia, mirando todas las llamadas.
	resultado := make([][]string, len(bien))
	if fn.Devuelve != Nada {
		pregunta := fn.Devuelve == Entero && rePregunta.MatchString(fn.Nombre)
		for _, s := range bien {
			n, _ := numeroDato(s.v.devuelve)
			pregunta = pregunta && (n == 0 || n == 1)
		}
		for i, s := range bien {
			d := s.v.devuelve
			if _, ok := d.(bool); pregunta && !ok {
				d = !iguales(false, d)
			}
			resultado[i] = append(resultado[i], fuente(d))
		}
	}
	for j, p := range fn.Parametros {
		if p.escalar() || p.Tipo == Cadenas && x.sol.Lenguaje == "python" {
			continue
		}
		cuanto := func(s intento) int { return len(aplanar(s.args[j])) }
		cambia := false
		if ps[j].sale && p.enLista() && p.Tipo != Salida && p.Tipo != SalidaDecimal {
			if cuanto = largoDeSalida(fn, bien, j); cuanto == nil {
				x.avisar("No supe cuántos valores deja la función " + fn.Nombre + " en " + p.Nombre + ": completá esos casos a mano.")
				return nil, nil
			}
			cambia = true
		}
		for _, s := range bien {
			dio := s.v.params[j]
			switch p.Tipo {
			case Cadena:
				cambia = cambia || dio != s.args[j]
			case Cadenas:
				cambia = cambia || cambio(p, s.args[j], dio)
			case Salida, SalidaDecimal:
				n, _ := numeroDato(aplanar(dio)[0])
				cambia = cambia || n != 0
			default:
				cambia = cambia || cambio(p, aDecimalSi(p, s.args[j]), dio)
			}
		}
		if !cambia {
			continue
		}
		for i, s := range bien {
			dio := s.v.params[j]
			switch p.Tipo {
			case Cadena:
			case Salida, SalidaDecimal:
				dio = aplanar(dio)[0]
			case Matriz, MatrizDecimal:
				l, m := aplanar(dio), []any{}
				for _, f := range s.args[j].([]any) {
					n := len(f.([]any))
					m = append(m, any(slices.Clone(l[:n])))
					l = l[n:]
				}
				dio = m
			default:
				l := aplanar(dio)
				dio = l[:min(len(l), cuanto(s))]
			}
			resultado[i] = append(resultado[i], p.Nombre+": "+fuente(dio))
		}
	}
	if len(resultado[0]) == 0 { // no devuelve ni cambia nada: puede mostrarlo
		ds := make([]dialogo, len(bien))
		nada := true
		for i, s := range bien {
			ds[i] = s.v.d
			nada = nada && strings.TrimSpace(s.v.d.todo()) == ""
		}
		if nada {
			x.avisar("La función " + fn.Nombre + " no devuelve ni cambia nada: no la puse.")
			return nil, nil
		}
		dicen, err := x.describir(ds)
		if err != nil {
			return nil, err
		}
		for i, d := range dicen {
			if d != "" {
				resultado[i] = []string{"muestra " + d}
			}
		}
	}
	var r []string
	for i, s := range bien {
		if len(resultado[i]) == 0 {
			continue
		}
		l := renglonDe(s.args)
		if conNombre {
			l = fn.Nombre + "(" + l + ")"
		}
		if l += " => " + strings.Join(resultado[i], ", "); !slices.Contains(r, l) {
			r = append(r, l)
		}
	}
	return r, nil
}

func aDecimal(v any) any {
	switch v := v.(type) {
	case int64:
		return float64(v)
	case []any:
		r := make([]any, len(v))
		for i, x := range v {
			r[i] = aDecimal(x)
		}
		return r
	}
	return v
}

func aDecimalSi(p Parametro, v any) any {
	if p.elemento().Tipo == Decimal {
		return aDecimal(v)
	}
	return v
}

// largoDeSalida deduce cuántos valores deja la función en un vector de salida: los mismos que otro
// vector, uno por fila o por columna, todos juntos, o los que devuelve.
func largoDeSalida(fn *Funcion, llamadas []intento, j int) func(intento) int {
	var posibles []func(intento) int
	for i, p := range fn.Parametros {
		if p.escalar() || p.Tipo == Cadena || p.Tipo == Salida || p.Tipo == SalidaDecimal {
			continue
		}
		posibles = append(posibles, func(l intento) int { return largoDe(l.args[i]) })
		if p.Tipo == Matriz || p.Tipo == MatrizDecimal {
			posibles = append(posibles, func(l intento) int { return largoDe(l.args[i].([]any)[0]) })
		}
	}
	posibles = append(posibles, func(l intento) int {
		t := 0
		for _, v := range l.args {
			if lista, ok := v.([]any); ok {
				t += len(aplanar(lista))
			}
		}
		return t
	}, func(l intento) int {
		if n, ok := numeroDato(l.v.devuelve); ok {
			return int(n)
		}
		return -1
	})
	for _, cuanto := range posibles {
		if !slices.ContainsFunc(llamadas, func(l intento) bool {
			dio := aplanar(l.v.params[j])
			for len(dio) > 0 && sinEscribir(dio[len(dio)-1]) {
				dio = dio[:len(dio)-1]
			}
			return cuanto(l) != len(dio)
		}) {
			return cuanto
		}
	}
	return nil
}

// sinEscribir reconoce un lugar que la función nunca tocó: el arnés los llena con bytes 0xFE.
func sinEscribir(v any) bool {
	switch v := v.(type) {
	case int64:
		return v == -258 || v == -16843010 || v == -72340172838076674
	case float64:
		return v < -1e37
	}
	return false
}
