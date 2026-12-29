// Package juez corrige programas de alumnos en contenedores descartables.
package juez

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Tipo de un parámetro o de lo que devuelve una función.
type Tipo int

const (
	Nada Tipo = iota
	Entero
	Decimal
	Letra
	Cadena
	Vector
	VectorDecimal
	Matriz
	MatrizDecimal
	Cadenas        // char nombres[][40]
	Salida         // int *p
	SalidaDecimal  // float *p
	Registro       // struct alumno a
	Registros      // struct alumno v[]
	SalidaRegistro // struct alumno *p
)

type Parametro struct {
	Nombre string
	Tipo   Tipo
	Base   string // int, float, double, char…: hace falta para reservar la memoria justa
	Dim1   int    // 0 si la firma no lo dice
	Dim2   int
	campos []Parametro // de un struct
}

type Funcion struct {
	Firma      string
	Nombre     string
	Devuelve   Tipo
	Parametros []Parametro
	Base       string      // el tipo que devuelve
	campos     []Parametro // si devuelve un struct
}

// Caso es una prueba. Si Funcion está vacía se corre el programa entero con Entrada.
type Caso struct {
	Texto   string // cómo se le muestra el caso al alumno
	Oculto  bool
	Funcion string
	Args    []any

	Devuelve any            // int64, float64, string o bool
	Modifica map[string]any // cómo tienen que quedar los parámetros

	Datos      []any             // lo que se le escribe al programa, como lo puso el profe
	Argumentos []string          // los de la línea de comandos: argv
	Archivos   map[string]string // los que encuentra al empezar
	Deja       map[string]string // los que tiene que dejar escritos
	Entrada    string
	Numeros    []float64 // los últimos números que imprime
	Textos     []string  // palabras que tienen que aparecer
	Exactos    []string  // igual, respetando mayúsculas y acentos
	Prohibidos []string
	Exacta     string    // todo lo que muestra después del último dato, palabra por palabra
	Controles  []Control // resultados que se buscan por su nombre

	Exige string // lo que pide la consigna sobre el código: strcmp, 3 funciones, procedimiento
	Nota  string // qué prueba este caso, para explicárselo al alumno

	Peso float64 // cuánto vale al lado de los demás: 1, si el profe no puso otra cosa

	cpu int64 // en el repaso, lo que tardó la solución del profe
}

// Control es un resultado que el programa muestra con un nombre: «Promedio: 7.50».
type Control struct {
	Nombres  []string // formas de llamarlo; las que empiezan con ! significan lo contrario
	Tras     int      // si no es 0, lo que tiene que decir después de ese dato
	Margen   float64  // cuánto puede errarle Valor: en el repaso sale de una solución que redondea
	SinOrden bool     // la lista puede estar en cualquier orden
	Valor    any      // float64, bool, []float64, []string, o string con Tras
}

type Ejercicio struct {
	Titulo      string
	Enunciado   string
	Lenguajes   []string
	Funciones   []Funcion
	Estructuras []Estructura
	Casos       []Caso
	Estricto    bool // «modo: estricto»: sin las comodidades de Windows
	Rapido      bool // «modo: rapido»: los casos grandes van sin controles de memoria
	Fugas       bool // «controla: fugas»: hay que liberar toda la memoria
	Errores     []ErrorTipico
	Limites     Limites
	Solucion    Entrega // la del profe: hace falta para el repaso
	PesoRepaso  float64 // cuánto vale el repaso: 1, si el profe no puso otra cosa
	clave       string  // los casos como se escribieron, para reconocer el ejercicio
}

// ErrorTipico es una equivocación común: un cambio sobre la solución del profe y su explicación.
type ErrorTipico struct {
	Busca, Pone, Explica string
}

// Fuente es el ejercicio como lo escribe el profe, en campos separados.
type Fuente struct {
	Titulo, Lenguajes, Funciones, Enunciado, Casos string

	Grupo   string // de qué examen o guía sale
	Temas   string // qué se practica, separado por comas
	Errores string // un error típico por renglón: «busca --> pone // explicación»
}

const maxCasos = 40

// SepararFuente lee el formato de los archivos de la carpeta ejercicios.
func SepararFuente(texto string) (Fuente, error) {
	var f Fuente
	texto = strings.ReplaceAll(texto, "\r\n", "\n")
	cabeza, resto, ok := strings.Cut(texto, "\n\n")
	if !ok {
		return f, errors.New("falta una línea en blanco entre los datos y el enunciado")
	}
	for _, linea := range strings.Split(cabeza, "\n") {
		clave, valor, ok := strings.Cut(linea, ":")
		if !ok {
			return f, fmt.Errorf("no entiendo la línea %q", linea)
		}
		valor = strings.TrimSpace(valor)
		switch strings.TrimSpace(clave) {
		case "titulo":
			f.Titulo = valor
		case "grupo":
			f.Grupo = valor
		case "temas":
			f.Temas = valor
		case "lenguajes":
			f.Lenguajes = valor
		case "funcion":
			f.Funciones += valor + "\n"
		default:
			return f, fmt.Errorf("no conozco el dato %q", clave)
		}
	}
	resto = "\n" + resto
	i := strings.LastIndex(resto, "\ncasos:\n")
	if i < 0 {
		return f, errors.New("falta la línea «casos:»")
	}
	f.Enunciado = strings.TrimSpace(resto[:i])
	f.Casos, f.Errores, _ = strings.Cut(resto[i+len("\ncasos:\n"):], "\nerrores:\n")
	f.Casos, f.Errores = strings.TrimSpace(f.Casos), strings.TrimSpace(f.Errores)
	return f, nil
}

// Interpretar revisa la fuente y arma el ejercicio. Los errores están escritos para el profe.
func (f Fuente) Interpretar() (*Ejercicio, error) {
	e := &Ejercicio{Titulo: strings.TrimSpace(f.Titulo), Enunciado: strings.TrimSpace(f.Enunciado), PesoRepaso: 1}
	if e.Titulo == "" {
		return nil, errors.New("falta el título")
	}
	for _, l := range strings.FieldsFunc(strings.ToLower(f.Lenguajes), func(r rune) bool { return r == ',' || r == ' ' }) {
		if l != "c" && l != "python" && l != "respuesta" {
			return nil, fmt.Errorf("el lenguaje %q no está disponible: usá c, python o respuesta", l)
		}
		if !slices.Contains(e.Lenguajes, l) {
			e.Lenguajes = append(e.Lenguajes, l)
		}
	}
	if len(e.Lenguajes) == 0 {
		e.Lenguajes = []string{"c"}
	}
	for _, linea := range strings.Split(f.Funciones, "\n") {
		if linea = strings.TrimSpace(linea); linea == "" {
			continue
		}
		if reEsStruct.MatchString(linea) {
			if err := e.leerEstructura(linea); err != nil {
				return nil, err
			}
			continue
		}
		fn, err := e.leerFirma(linea)
		if err != nil {
			return nil, err
		}
		if e.funcion(fn.Nombre) != nil {
			return nil, fmt.Errorf("la función %s está dos veces", fn.Nombre)
		}
		e.Funciones = append(e.Funciones, fn)
	}
	n := 0
	e.clave = f.Casos
	for i, linea := range strings.Split(strings.ReplaceAll(f.Casos, "\r\n", "\n"), "\n") {
		if linea = strings.TrimSpace(linea); linea == "" || linea[0] == '#' {
			continue
		}
		if limites, ok := strings.CutPrefix(linea, "datos:"); ok {
			if err := e.Limites.leer(limites); err != nil {
				return nil, fmt.Errorf("caso de la línea %d: %w", i+1, err)
			}
			continue
		}
		if m := reDirectiva.FindStringSubmatch(linea); m != nil {
			if err := e.configurar(m[1], m[2]); err != nil {
				return nil, fmt.Errorf("caso de la línea %d: %w", i+1, err)
			}
			continue
		}
		if vale, resto := separarPeso(linea); vale != "" && strings.TrimSpace(resto) == "repaso" {
			peso, err := leerPeso(vale, 0)
			if err != nil {
				return nil, fmt.Errorf("caso de la línea %d: %w", i+1, err)
			}
			e.PesoRepaso = peso
			continue
		}
		c, err := e.leerCaso(linea)
		if err != nil {
			return nil, fmt.Errorf("caso de la línea %d: %w", i+1, err)
		}
		if n++; n > maxCasos {
			return nil, fmt.Errorf("hay más de %d casos", maxCasos)
		}
		e.Casos = append(e.Casos, c)
	}
	if len(e.Casos) == 0 {
		return nil, errors.New("falta al menos un caso")
	}
	if slices.Contains(e.Lenguajes, "respuesta") && (len(e.Lenguajes) > 1 || len(e.Funciones) > 0) {
		return nil, errors.New("un ejercicio de respuesta escrita no lleva otros lenguajes ni funciones")
	}
	for i, linea := range strings.Split(f.Errores, "\n") {
		if linea = strings.TrimSpace(linea); linea == "" || linea[0] == '#' {
			continue
		}
		cambio, explica, hay := strings.Cut(linea, " // ")
		busca, pone, flecha := strings.Cut(cambio, " -->")
		if !hay || !flecha || strings.TrimSpace(busca) == "" {
			return nil, fmt.Errorf("error típico de la línea %d: se escribe «n < 60 --> n <= 60 // explicación»", i+1)
		}
		e.Errores = append(e.Errores, ErrorTipico{strings.TrimSpace(busca), strings.TrimSpace(pone), strings.TrimSpace(explica)})
	}
	if slices.Contains(e.Lenguajes, "python") {
		if len(e.Estructuras) > 0 {
			return nil, errors.New("un ejercicio con struct es solo para C: dejá solo C en los lenguajes")
		}
		for _, fn := range e.Funciones {
			for _, p := range fn.Parametros {
				toca := p.Tipo == Salida || p.Tipo == SalidaDecimal
				for _, c := range e.Casos {
					_, cambia := c.Modifica[p.Nombre]
					toca = toca || cambia && c.Funcion == fn.Nombre && p.Tipo == Cadena
				}
				if toca {
					return nil, fmt.Errorf("en Python una función no puede cambiar %s: dejá solo C en los lenguajes", p.Nombre)
				}
			}
		}
	}
	return e, nil
}

func (e *Ejercicio) funcion(nombre string) *Funcion {
	for i := range e.Funciones {
		if e.Funciones[i].Nombre == nombre {
			return &e.Funciones[i]
		}
	}
	return nil
}

var (
	reFirma  = regexp.MustCompile(`^(.*?)([A-Za-z_]\w*)\s*\((.*)\)\s*;?$`)
	reParam  = regexp.MustCompile(`^(.*?)([A-Za-z_]\w*)\s*((?:\[[^\]]*\]\s*)*)$`)
	reCorche = regexp.MustCompile(`\[([^\]]*)\]`)
)

// configurar lee las líneas «modo: …» y «controla: …» que van entre los casos.
func (e *Ejercicio) configurar(clave, valor string) error {
	for _, v := range strings.FieldsFunc(valor, func(r rune) bool { return r == ',' || r == ' ' }) {
		switch clave + " " + sinAcento.Replace(strings.ToLower(v)) {
		case "modo aula":
		case "modo estricto":
			e.Estricto = true
		case "modo rapido":
			e.Rapido = true
		case "controla fugas":
			e.Fugas = true
		default:
			return fmt.Errorf("no conozco «%s: %s»: puede ser modo: estricto, modo: rapido o controla: fugas", clave, v)
		}
	}
	return nil
}

func (e *Ejercicio) leerFirma(s string) (Funcion, error) {
	f := Funcion{Firma: strings.TrimSuffix(strings.TrimSpace(s), ";")}
	m := reFirma.FindStringSubmatch(s)
	if m == nil {
		return f, fmt.Errorf("no entiendo la función %q: escribila como en C, por ejemplo int contar(char texto[])", s)
	}
	f.Nombre = m[2]
	base, punteros := limpiarTipo(m[1])
	f.Base = base
	est := e.estructura(base)
	switch {
	case est != nil && punteros == 0:
		f.Devuelve, f.campos = Registro, est.campos
	case base == "void" && punteros == 0:
		f.Devuelve = Nada
	case base == "char" && punteros == 1:
		f.Devuelve = Cadena
	case base == "char" && punteros == 0:
		f.Devuelve = Letra
	case esDecimal(base) && punteros == 0:
		f.Devuelve = Decimal
	case esEntero(base) && punteros == 0:
		f.Devuelve = Entero
	default:
		return f, fmt.Errorf("la función %s devuelve %q, que el juez no sabe comparar", f.Nombre, strings.TrimSpace(m[1]))
	}
	if p := strings.TrimSpace(m[3]); p == "" || p == "void" {
		return f, nil
	}
	for _, texto := range strings.Split(m[3], ",") {
		p, err := e.leerParametro(strings.TrimSpace(texto))
		if err != nil {
			return f, fmt.Errorf("función %s: %w", f.Nombre, err)
		}
		f.Parametros = append(f.Parametros, p)
	}
	return f, nil
}

func (e *Ejercicio) leerParametro(s string) (Parametro, error) {
	m := reParam.FindStringSubmatch(s)
	if m == nil || strings.TrimSpace(m[1]) == "" {
		return Parametro{}, fmt.Errorf("al parámetro %q le falta el tipo o el nombre", s)
	}
	p := Parametro{Nombre: m[2]}
	var punteros int
	p.Base, punteros = limpiarTipo(m[1])
	dims := reCorche.FindAllStringSubmatch(m[3], -1)
	for i, d := range dims {
		n, _ := strconv.Atoi(strings.TrimSpace(d[1])) // un nombre como FIL vale 0: el tamaño sale del caso
		if n < 0 || n > 10000 {
			return p, fmt.Errorf("el tamaño de %s no es válido", p.Nombre)
		}
		if i == 0 {
			p.Dim1 = n
		} else {
			p.Dim2 = n
		}
	}
	letra, decimal, entero := p.Base == "char", esDecimal(p.Base), esEntero(p.Base)
	est := e.estructura(p.Base)
	if est != nil {
		p.campos = est.campos
	}
	switch forma := [2]int{punteros, len(dims)}; {
	case forma == [2]int{0, 0} && est != nil:
		p.Tipo = Registro
	case forma == [2]int{1, 0} && est != nil:
		p.Tipo = SalidaRegistro
	case forma == [2]int{0, 1} && est != nil:
		p.Tipo = Registros
	case forma == [2]int{0, 0} && letra:
		p.Tipo = Letra
	case forma == [2]int{0, 0} && decimal:
		p.Tipo = Decimal
	case forma == [2]int{0, 0} && entero:
		p.Tipo = Entero
	case (forma == [2]int{1, 0} || forma == [2]int{0, 1}) && letra:
		p.Tipo = Cadena
	case forma == [2]int{1, 0} && decimal:
		p.Tipo = SalidaDecimal
	case forma == [2]int{1, 0} && entero:
		p.Tipo = Salida
	case forma == [2]int{0, 1} && decimal:
		p.Tipo = VectorDecimal
	case forma == [2]int{0, 1} && entero:
		p.Tipo = Vector
	case forma == [2]int{0, 2} && letra:
		if p.Dim2 == 0 {
			return p, fmt.Errorf("a %s le falta el largo de cada texto, por ejemplo char %s[][40]", p.Nombre, p.Nombre)
		}
		p.Tipo = Cadenas
	case forma == [2]int{0, 2} && decimal:
		p.Tipo = MatrizDecimal
	case forma == [2]int{0, 2} && entero:
		p.Tipo = Matriz
	default:
		return p, fmt.Errorf("el parámetro %q es de un tipo que el juez no maneja", s)
	}
	return p, nil
}

func limpiarTipo(s string) (base string, punteros int) {
	punteros = strings.Count(s, "*")
	palabras := strings.Fields(strings.ReplaceAll(s, "*", " "))
	palabras = slices.DeleteFunc(palabras, func(p string) bool { return p == "const" || p == "restrict" || p == "volatile" })
	return strings.Join(palabras, " "), punteros
}

func esDecimal(t string) bool { return t == "float" || t == "double" || t == "long double" }

func esEntero(t string) bool { return bytesDe[t] > 0 && !esDecimal(t) && t != "char" }

func sinSigno(t string) bool {
	return strings.Contains(t, "unsigned") || strings.HasPrefix(t, "uint") || t == "size_t"
}

// ---- casos ----

var (
	reLlamada = regexp.MustCompile(`^([A-Za-z_]\w*)\s*\(`)
	reNombre  = regexp.MustCompile(`^([A-Za-z_]\w*)\s*:`)
	rePalabra = regexp.MustCompile(`^(no|igual|exacta)\s+"`)
	reControl = regexp.MustCompile(`^([!\p{L}][!\p{L}| ]*?)\s*:\s*`)
	reTras    = regexp.MustCompile(`^tras (\d+)\s*:\s*`)
	reSiNo    = regexp.MustCompile(`^(?i:(sí|si)|no)(?:\s|,|$)`)
	reNotaFin = regexp.MustCompile(`^//\s*(.*)$`)

	reEsStruct  = regexp.MustCompile(`^(?:typedef\s+)?struct\b[^()]*\{`)
	reVale      = regexp.MustCompile(`^(\*?)\s*vale\s+([\d.,]+)\s*:\s*`)
	reDirectiva = regexp.MustCompile(`^(modo|controla):\s*(.*)$`)
	reArchivo   = regexp.MustCompile(`^\w[\w.-]{0,40}$`)
)

// separarPeso aparta el «vale 3:» del comienzo de un renglón. El asterisco puede ir antes o después.
func separarPeso(linea string) (vale, resto string) {
	m := reVale.FindStringSubmatch(linea)
	if m == nil {
		return "", linea
	}
	return m[2], m[1] + linea[len(m[0]):]
}

func leerPeso(s string, minimo float64) (float64, error) {
	n, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	if err != nil || n < minimo || n > 100 {
		return 0, fmt.Errorf("no entiendo cuánto vale: se escribe «vale 3: …», con un número hasta 100")
	}
	return n, nil
}

func (e *Ejercicio) leerCaso(linea string) (Caso, error) {
	c := Caso{Peso: 1}
	vale, linea := separarPeso(linea)
	if vale != "" {
		var err error
		if c.Peso, err = leerPeso(vale, 0.01); err != nil {
			return c, err
		}
	}
	if strings.HasPrefix(linea, "*") {
		c.Oculto = true
		linea = strings.TrimSpace(linea[1:])
	}
	if exige, ok := strings.CutPrefix(linea, "usa:"); ok {
		exige, c.Nota, _ = strings.Cut(exige, "//")
		c.Exige, c.Nota = strings.TrimSpace(exige), strings.TrimSpace(c.Nota)
		c.Texto = "La consigna pide usar " + nombreExigencia(c.Exige)
		if strings.HasPrefix(c.Exige, "no ") {
			c.Texto = "La consigna pide no usar " + nombreExigencia(c.Exige)
		}
		if c.Exige == "" {
			return c, errors.New("falta qué hay que usar, por ejemplo usa: strcmp")
		}
		return c, nil
	}

	var fn *Funcion
	resto := linea
	if len(e.Funciones) > 0 {
		m := reLlamada.FindStringSubmatch(resto)
		switch {
		case m != nil:
			if fn = e.funcion(m[1]); fn == nil {
				return c, fmt.Errorf("la función %s no está en la lista de funciones", m[1])
			}
			resto = resto[len(m[0]):]
		case len(e.Funciones) == 1:
			fn = &e.Funciones[0]
		default:
			return c, errors.New("hay varias funciones: escribí cuál se llama, por ejemplo suma(2, 3) => 5")
		}
		c.Funcion = fn.Nombre
	}

	// Lado izquierdo: valores separados por comas, hasta =>
	var izquierda []any
	escribe := false
	for {
		resto = strings.TrimLeft(resto, " \t,)")
		if resto == "" {
			return c, errors.New("falta => y el resultado esperado")
		}
		if strings.HasPrefix(resto, "=>") {
			resto = resto[2:]
			break
		}
		if resto[0] == '=' || resto[0] == '-' && strings.HasPrefix(resto, "->") {
			return c, errors.New("falta => entre los datos y el resultado esperado")
		}
		if sigue, ok := strings.CutPrefix(resto, "escribiendo "); ok && fn != nil && !escribe {
			escribe, resto = true, sigue // desde acá, lo que se le escribe a una función que lee
			continue
		}
		v, sigue, err := leerValor(resto)
		if err != nil {
			return c, err
		}
		if resto = sigue; escribe {
			c.Datos = append(c.Datos, v)
		} else {
			izquierda = append(izquierda, v)
		}
	}

	if fn == nil {
		if err := c.leerDatos(izquierda); err != nil {
			return c, err
		}
		return c, c.leerSalida(resto)
	}
	if len(izquierda) != len(fn.Parametros) {
		return c, fmt.Errorf("%s recibe %d valores y el caso tiene %d", fn.Nombre, len(fn.Parametros), len(izquierda))
	}
	for i, p := range fn.Parametros {
		v, err := convertir(p, izquierda[i])
		if err != nil {
			return c, err
		}
		c.Args = append(c.Args, v)
	}
	var args []string
	for i, p := range fn.Parametros {
		args = append(args, p.mostrar(c.Args[i]))
	}
	c.Texto = fn.Nombre + "(" + strings.Join(args, ", ") + ")"
	if escribe {
		if err := c.escribir(c.Datos); err != nil {
			return c, err
		}
		c.Texto += ", escribiendo " + strings.Trim(Mostrar(c.Datos), "[]")
	}

	// Lado derecho: lo que devuelve, y «parametro: valor» para lo que modifica.
	for {
		if resto = strings.TrimLeft(resto, " \t,"); resto == "" {
			break
		}
		if m := reNotaFin.FindStringSubmatch(resto); m != nil {
			c.Nota = m[1]
			break
		}
		if muestra, ok := strings.CutPrefix(resto, "muestra "); ok { // lo que imprime la función
			if err := c.leerSalida(muestra); err != nil {
				return c, err
			}
			break
		}
		var param *Parametro
		if m := reNombre.FindStringSubmatch(resto); m != nil {
			for i := range fn.Parametros {
				if fn.Parametros[i].Nombre == m[1] {
					param = &fn.Parametros[i]
				}
			}
			if param == nil {
				return c, fmt.Errorf("%s no tiene un parámetro %s", fn.Nombre, m[1])
			}
			resto = strings.TrimLeft(resto[len(m[0]):], " \t")
		}
		crudo, sigue, err := leerValor(resto)
		if err != nil {
			return c, err
		}
		resto = sigue
		if param != nil {
			if param.escalar() {
				return c, fmt.Errorf("%s se pasa por valor: la función no lo puede modificar", param.Nombre)
			}
			v, err := convertir(*param, crudo)
			if err != nil {
				return c, err
			}
			if c.Modifica == nil {
				c.Modifica = map[string]any{}
			}
			c.Modifica[param.Nombre] = v
			continue
		}
		if c.Devuelve != nil {
			return c, errors.New("hay más de un valor devuelto")
		}
		if fn.Devuelve == Nada {
			return c, fmt.Errorf("%s es void: escribí qué parámetro cambia, por ejemplo texto: \"HOLA\"", fn.Nombre)
		}
		if b, ok := crudo.(bool); ok && fn.Devuelve == Entero {
			c.Devuelve = b
			continue
		}
		if c.Devuelve, err = convertir(Parametro{Nombre: "el resultado", Tipo: fn.Devuelve, Base: fn.Base, campos: fn.campos}, crudo); err != nil {
			return c, err
		}
	}
	if c.Devuelve == nil && len(c.Modifica) == 0 && !c.pideSalida() {
		return c, errors.New("falta el resultado esperado después de =>")
	}
	return c, nil
}

// leerDatos arma lo que recibe un programa entero: cada valor es un renglón que escribe el usuario.
// Adelante pueden ir una lista con los argumentos de main y un objeto con archivos.
func (c *Caso) leerDatos(izquierda []any) error {
	c.Texto = "sin escribir nada"
	var antes []string
	for len(izquierda) > 0 {
		if l, ok := izquierda[0].([]any); ok && c.Argumentos == nil {
			for _, x := range l {
				s, esTexto := x.(string)
				if n, ok := x.(json.Number); ok {
					s, esTexto = n.String(), true
				}
				if !esTexto || strings.ContainsRune(s, 0) {
					return errors.New("los argumentos del programa son números o textos entre comillas")
				}
				c.Argumentos = append(c.Argumentos, s)
			}
			antes = append(antes, "con los argumentos "+strings.Join(c.Argumentos, " "))
		} else if m, ok := izquierda[0].(map[string]any); ok && c.Archivos == nil {
			var err error
			if c.Archivos, err = leerArchivos(m); err != nil {
				return err
			}
			for _, nombre := range slices.Sorted(maps.Keys(c.Archivos)) {
				antes = append(antes, "con el archivo "+nombre+" que dice "+Mostrar(recortar(c.Archivos[nombre], 200)))
			}
		} else {
			break
		}
		izquierda = izquierda[1:]
	}
	c.Datos = izquierda
	if len(izquierda) > 0 {
		c.Texto = "escribiendo " + strings.Trim(Mostrar(izquierda), "[]")
	}
	if len(antes) > 0 {
		if len(izquierda) > 0 {
			antes = append(antes, c.Texto)
		}
		c.Texto = strings.Join(antes, ", ")
	}
	return c.escribir(izquierda)
}

func leerArchivos(m map[string]any) (map[string]string, error) {
	r := map[string]string{}
	for nombre, v := range m {
		s, ok := v.(string)
		if !ok || !reArchivo.MatchString(nombre) || len(s) > 32<<10 {
			return nil, errors.New("los archivos se escriben {\"datos.txt\": \"lo que dice\"}, sin carpetas")
		}
		r[nombre] = s
	}
	return r, nil
}

func (c *Caso) escribir(datos []any) error {
	for _, v := range datos {
		switch v := v.(type) {
		case string:
			c.Entrada += v + "\n"
		case json.Number:
			c.Entrada += v.String() + "\n"
		default:
			return errors.New("en un programa, lo que se escribe tiene que ser un número o un texto entre comillas")
		}
	}
	return nil
}

// pideSalida dice si el caso mira lo que se muestra o los archivos que quedan.
func (c *Caso) pideSalida() bool {
	return len(c.Numeros)+len(c.Textos)+len(c.Exactos)+len(c.Prohibidos)+len(c.Controles)+len(c.Deja) > 0 || c.Exacta != ""
}

// leerSalida lee lo que tiene que mostrar un programa, o una función con «muestra».
func (c *Caso) leerSalida(resto string) error {
	for {
		if resto = strings.TrimLeft(resto, " \t,"); resto == "" {
			break
		}
		if m := reNotaFin.FindStringSubmatch(resto); m != nil {
			c.Nota = m[1]
			break
		}
		modo := ""
		if m := reTras.FindStringSubmatch(resto); m != nil {
			v, sigue, err := leerValor(resto[len(m[0]):])
			t, ok := v.(string)
			n, _ := strconv.Atoi(m[1])
			if err != nil || !ok || n < 1 || n > len(c.Datos) {
				return errors.New("después de «tras» va el número de dato y un texto, por ejemplo tras 2: \"duplicado\"")
			}
			c.Controles = append(c.Controles, Control{Nombres: []string{"mensaje después del dato " + m[1]}, Tras: n, Valor: t})
			resto = sigue
			continue
		}
		if m := reControl.FindStringSubmatch(resto); m != nil {
			resto = resto[len(m[0]):]
			ctl := Control{}
			for _, n := range strings.Split(m[1], "|") {
				if n = strings.TrimSpace(n); n != "" && n != "!" {
					ctl.Nombres = append(ctl.Nombres, n)
				}
			}
			if len(ctl.Nombres) == 0 {
				return errors.New("falta el nombre del resultado antes de los dos puntos, por ejemplo mayor: 9")
			}
			if sigue, ok := strings.CutPrefix(resto, "sin orden "); ok {
				ctl.SinOrden, resto = true, strings.TrimLeft(sigue, " ")
			}
			if b := reSiNo.FindStringSubmatch(resto); b != nil {
				ctl.Valor, resto = b[1] != "", resto[len(strings.TrimRight(b[0], ", \t")):]
			} else {
				v, sigue, err := leerValor(resto)
				if err != nil {
					return err
				}
				resto = sigue
				if ctl.Valor, err = valorControl(v); err != nil {
					return err
				}
				if _, esLista := ctl.Valor.([]float64); ctl.SinOrden && !esLista {
					return errors.New("«sin orden» va con una lista de números, por ejemplo divisores: sin orden [1, 2, 3]")
				}
			}
			c.Controles = append(c.Controles, ctl)
			continue
		}
		if m := rePalabra.FindStringSubmatch(resto); m != nil {
			modo = m[1]
			resto = strings.TrimLeft(resto[len(modo):], " \t")
		}
		v, sigue, err := leerValor(resto)
		if err != nil {
			return err
		}
		resto = sigue
		switch v := v.(type) {
		case json.Number:
			n, err := v.Float64()
			if err != nil {
				return fmt.Errorf("el número %s no es válido", v)
			}
			c.Numeros = append(c.Numeros, n)
		case string:
			switch modo {
			case "no":
				c.Prohibidos = append(c.Prohibidos, v)
			case "igual":
				c.Exactos = append(c.Exactos, v)
			case "exacta":
				c.Exacta = v
			default:
				c.Textos = append(c.Textos, v)
			}
		case map[string]any:
			if c.Deja, err = leerArchivos(v); err != nil {
				return err
			}
		default:
			return errors.New("en un programa se espera un número o un texto entre comillas")
		}
	}
	if len(c.Numeros)+len(c.Textos)+len(c.Exactos)+len(c.Controles)+len(c.Deja) == 0 && c.Exacta == "" {
		return errors.New("falta el resultado esperado después de =>")
	}
	return nil
}

func valorControl(v any) (any, error) {
	switch v := v.(type) {
	case json.Number:
		return v.Float64()
	case bool:
		return v, nil
	case []any:
		var ns []float64
		var ts []string
		for _, x := range v {
			switch x := x.(type) {
			case json.Number:
				n, err := x.Float64()
				if err != nil {
					return nil, err
				}
				ns = append(ns, n)
			case string:
				ts = append(ts, x)
			}
		}
		if len(v) > 0 && len(ns) == len(v) {
			return ns, nil
		}
		if len(v) > 0 && len(ts) == len(v) {
			return ts, nil
		}
	}
	return nil, errors.New("después de un nombre va un número, si, no, o una lista como [3, 2, 1]")
}

func leerValor(s string) (any, string, error) {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		if len(s) > 30 {
			s = s[:30] + "…"
		}
		return nil, "", fmt.Errorf("no entiendo el valor en «%s»: los textos van entre comillas y las listas entre corchetes", s)
	}
	return v, s[d.InputOffset():], nil
}

// convertir pasa un valor leído a int64, float64, string o listas de esos, según el tipo.
func convertir(p Parametro, v any) (any, error) {
	mal := func(que string) (any, error) { return nil, fmt.Errorf("%s tiene que ser %s", p.Nombre, que) }
	switch p.Tipo {
	case Registro, SalidaRegistro:
		return p.convertirRegistro(v)
	case Entero, Salida:
		bits := 64
		if n := bytesDe[p.Base]; n > 0 {
			bits = 8 * n
		}
		if n, ok := v.(json.Number); ok && sinSigno(p.Base) {
			if u, err := strconv.ParseUint(n.String(), 10, bits); err == nil {
				if u > math.MaxInt64 {
					return u, nil
				}
				return int64(u), nil
			}
			return mal("un número entero que entre en " + p.Base)
		} else if ok {
			if i, err := strconv.ParseInt(n.String(), 10, bits); err == nil {
				return i, nil
			} else if errors.Is(err, strconv.ErrRange) {
				return mal("un número entero que entre en " + p.Base)
			}
		}
		return mal("un número entero")
	case Decimal, SalidaDecimal:
		if n, ok := v.(json.Number); ok {
			if f, err := n.Float64(); err == nil {
				return f, nil
			}
		}
		return mal("un número")
	case Letra:
		if s, ok := v.(string); ok && len(s) == 1 {
			return s, nil
		}
		return mal("una sola letra entre comillas, sin acento")
	case Cadena:
		if s, ok := v.(string); ok && !strings.ContainsRune(s, 0) {
			if p.Dim1 > 0 && len(s) >= p.Dim1 {
				return nil, fmt.Errorf("el texto no entra en %s[%d]", p.Nombre, p.Dim1)
			}
			return s, nil
		}
		return mal("un texto entre comillas")
	case Vector, VectorDecimal, Cadenas, Registros:
		lista, ok := v.([]any)
		if !ok {
			return mal("una lista entre corchetes")
		}
		if p.Dim1 > 0 && len(lista) > p.Dim1 {
			return nil, fmt.Errorf("la lista no entra en %s[%d]", p.Nombre, p.Dim1)
		}
		de := Parametro{Nombre: "cada valor de " + p.Nombre, Tipo: Entero, Base: p.Base, campos: p.campos}
		switch p.Tipo {
		case VectorDecimal:
			de.Tipo = Decimal
		case Cadenas:
			de.Tipo = Cadena
		case Registros:
			de.Tipo = Registro
		}
		salida := []any{}
		for _, x := range lista {
			y, err := convertir(de, x)
			if err != nil {
				return nil, err
			}
			if s, ok := y.(string); ok && len(s) >= p.Dim2 {
				return nil, fmt.Errorf("el texto %q no entra en %d caracteres", s, p.Dim2)
			}
			salida = append(salida, y)
		}
		return salida, nil
	case Matriz, MatrizDecimal:
		filas, ok := v.([]any)
		if !ok || len(filas) == 0 {
			return mal("una matriz, por ejemplo [[1,2],[3,4]]")
		}
		fila := Parametro{Nombre: "cada fila de " + p.Nombre, Tipo: Vector, Base: p.Base}
		if p.Tipo == MatrizDecimal {
			fila.Tipo = VectorDecimal
		}
		columnas, salida := p.Dim2, []any{}
		for _, x := range filas {
			y, err := convertir(fila, x)
			if err != nil {
				return nil, err
			}
			if columnas == 0 {
				columnas = len(y.([]any))
			}
			if len(y.([]any)) != columnas || columnas == 0 {
				return nil, fmt.Errorf("todas las filas de %s tienen que tener %d valores", p.Nombre, columnas)
			}
			salida = append(salida, y)
		}
		if p.Dim1 > 0 && len(filas) != p.Dim1 {
			return nil, fmt.Errorf("%s tiene que tener %d filas", p.Nombre, p.Dim1)
		}
		return salida, nil
	}
	return nil, errors.New("tipo desconocido")
}

// mostrar pone cada fila de una matriz en su renglón.
func (p Parametro) mostrar(v any) string {
	filas, ok := v.([]any)
	if !ok || p.Tipo != Matriz && p.Tipo != MatrizDecimal {
		return Mostrar(v)
	}
	r := make([]string, len(filas))
	for i, f := range filas {
		r[i] = Mostrar(f)
	}
	return "[" + strings.Join(r, ",\n ") + "]"
}

// MostrarModifica escribe cómo tiene que quedar un parámetro del caso.
func (e *Ejercicio) MostrarModifica(c *Caso, nombre string) string {
	if f := e.funcion(c.Funcion); f != nil {
		for _, p := range f.Parametros {
			if p.Nombre == nombre {
				return p.mostrar(c.Modifica[nombre])
			}
		}
	}
	return Mostrar(c.Modifica[nombre])
}

// Mostrar escribe un valor como lo escribiría el profe.
func Mostrar(v any) string {
	switch v := v.(type) {
	case nil:
		return "nada"
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1e15 {
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
		return strconv.FormatFloat(v, 'g', 6, 64)
	case string:
		b, _ := json.Marshal(v)
		return strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(b))
	case []any:
		partes := make([]string, len(v))
		for i, x := range v {
			partes[i] = Mostrar(x)
		}
		return "[" + strings.Join(partes, ", ") + "]"
	default:
		return fmt.Sprint(v)
	}
}
