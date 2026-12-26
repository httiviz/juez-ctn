package juez

import (
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// El arnés es el código del juez que se junta con la entrega y llama a su función. Los datos le
// llegan por un camino aparte. Los resultados esperados nunca entran al contenedor: aunque el
// alumno se apodere del proceso, ahí no hay respuestas para copiar.

//go:embed apoyo/arnes.c
var arnesBase string

// llamada es una función del ejercicio con la que escribió el alumno, que puede tener otros tipos
// que sirven igual: double en vez de float, const, un puntero en vez de un vector.
type llamada struct {
	f    *Funcion
	real *funcionReal
}

// arnesC genera el programa que llama a las funciones. Primero lee cuál.
func arnesC(e *Ejercicio, ls []llamada) string {
	var b strings.Builder
	b.WriteString(arnesBase)
	for _, r := range e.Estructuras {
		b.WriteString("\n" + r.Texto + "\n")
	}
	for i, l := range ls {
		l.escribir(&b, i)
	}
	b.WriteString("\nint main(void) {\n    __juez_leer_todo();\n    switch (__juez_n()) {\n")
	for i := range ls {
		fmt.Fprintf(&b, "    case %d: __juez_caso_%d(); break;\n", i, i)
	}
	b.WriteString("    }\n    __juez_fin();\n}\n")
	return b.String()
}

func (l llamada) escribir(b *strings.Builder, i int) {
	f, real := l.f, l.real
	vuelve := "void"
	switch real.Vuelve.K {
	case "ptr":
		vuelve = "const char *"
	case "struct":
		vuelve = f.Base
	case "void":
	default:
		vuelve = real.Vuelve.escalar()
	}
	var recibe, pasa []string
	var antes, despues strings.Builder
	for j, p := range f.Parametros {
		v := fmt.Sprintf("__juez_p%d", j)
		tipo := p.Base + " *"
		if p.escalar() {
			tipo = p.Base
			if p.Tipo != Registro {
				tipo = real.Recibe[j].escalar()
			}
			fmt.Fprintf(&antes, "    %s %s;\n", tipo, v)
			p.leerEn(&antes, v)
		} else {
			fmt.Fprintf(&antes, "    long long %s_t = __juez_n(), %s_n = __juez_n(), %s_ver = __juez_n();\n", v, v, v)
			despues.WriteString("    __juez_decir(\" |\");\n")
			de := p.elemento()
			switch p.Tipo {
			case Cadena:
				fmt.Fprintf(&antes, "    char *%s = __juez_mem(%s_t); (void)%s_n; __juez_s(%s);\n", v, v, v, v)
				fmt.Fprintf(&despues, "    __juez_texto(%s, %s_t);\n", v, v)
			case Cadenas:
				fmt.Fprintf(&antes, "    char *%s = __juez_mem(%s_t * %d);\n    for (long long i = 0; i < %s_n; i++) __juez_s(%s + i * %d);\n", v, v, p.Dim2, v, v, p.Dim2)
				fmt.Fprintf(&despues, "    for (long long i = 0; i < %s_ver; i++) __juez_texto(%s + i * %d, %d);\n", v, v, p.Dim2, p.Dim2)
			default: // vectores, matrices y punteros: valores uno detrás del otro
				fmt.Fprintf(&antes, "    %s *%s = __juez_mem(%s_t * sizeof(%s));\n    for (long long i = 0; i < %s_n; i++) {\n", p.Base, v, v, p.Base, v)
				de.leerEn(&antes, v+"[i]")
				antes.WriteString("    }\n")
				fmt.Fprintf(&despues, "    for (long long i = 0; i < %s_ver; i++) {\n", v)
				de.decir(&despues, v+"[i]")
				despues.WriteString("    }\n")
			}
		}
		recibe = append(recibe, tipo)
		if t := real.Recibe[j]; !real.Proto && t.K != "ptr" && t.K != "struct" { // en C viejo, float viaja como double y char como int
			v = "(" + map[bool]string{true: "double", false: tipo}[tipo == "float"] + ")" + v
		}
		pasa = append(pasa, v)
	}
	firma := strings.Join(recibe, ", ")
	if len(recibe) == 0 {
		firma = "void"
	}
	if !real.Proto {
		firma = ""
	}
	// La función se llama por otro nombre (ver guion): así puede llamarse como una de la biblioteca.
	fmt.Fprintf(b, "\nextern %s __juez_f%d(%s);\nstatic void __juez_caso_%d(void) {\n%s    ", vuelve, i, firma, i, antes.String())
	inv := fmt.Sprintf("__juez_f%d(%s)", i, strings.Join(pasa, ", "))
	if f.Devuelve == Nada {
		fmt.Fprintf(b, "%s;\n    __juez_decir(\"=\");\n", inv)
	} else {
		fmt.Fprintf(b, "%s __juez_r = %s;\n    __juez_decir(\"=\");\n", vuelve, inv)
		p := Parametro{Tipo: f.Devuelve, Base: vuelve, campos: f.campos}
		if f.Devuelve == Entero && real.Vuelve.K == "dec" {
			p.Tipo = Decimal
		} else if f.Devuelve == Decimal && real.Vuelve.K != "dec" {
			p.Tipo = Entero
		}
		p.decir(b, "__juez_r")
	}
	b.WriteString(despues.String() + "}\n")
}

// leerEn escribe cómo se lee un valor suelto, o un campo de un struct.
func (p Parametro) leerEn(b *strings.Builder, donde string) {
	switch p.Tipo {
	case Entero:
		lee := "__juez_n()"
		if sinSigno(p.Base) {
			lee = "__juez_u()"
		}
		fmt.Fprintf(b, "    %s = %s;\n", donde, lee)
	case Letra:
		fmt.Fprintf(b, "    %s = (char)__juez_n();\n", donde)
	case Decimal:
		fmt.Fprintf(b, "    %s = __juez_d();\n", donde)
	case Cadena: // adentro de un struct
		fmt.Fprintf(b, "    memset(%s, 0, sizeof %s); __juez_s(%s);\n", donde, donde, donde)
	case Vector, VectorDecimal:
		fmt.Fprintf(b, "    for (int k = 0; k < %d; k++) {\n", p.Dim1)
		p.elemento().leerEn(b, donde+"[k]")
		b.WriteString("    }\n")
	case Registro:
		for _, c := range p.campos {
			c.leerEn(b, donde+"."+c.Nombre)
		}
	}
}

func (p Parametro) decir(b *strings.Builder, donde string) {
	switch p.Tipo {
	case Entero:
		if sinSigno(p.Base) {
			fmt.Fprintf(b, "    __juez_decir(\" %%llu\", (unsigned long long)%s);\n", donde)
		} else {
			fmt.Fprintf(b, "    __juez_decir(\" %%lld\", (long long)%s);\n", donde)
		}
	case Letra:
		fmt.Fprintf(b, "    __juez_decir(\" x%%02x\", (unsigned char)%s);\n", donde)
	case Decimal:
		fmt.Fprintf(b, "    __juez_decir(\" %%.17g\", (double)%s);\n", donde)
	case Cadena:
		tope := "-1"
		if p.Dim1 > 0 {
			tope = "sizeof " + donde
		}
		fmt.Fprintf(b, "    __juez_texto(%s, %s);\n", donde, tope)
	case Vector, VectorDecimal:
		fmt.Fprintf(b, "    for (int k = 0; k < %d; k++) {\n", p.Dim1)
		p.elemento().decir(b, donde+"[k]")
		b.WriteString("    }\n")
	case Registro:
		for _, c := range p.campos {
			c.decir(b, donde+"."+c.Nombre)
		}
	}
}

// escalar dice si se pasa por valor.
func (p Parametro) escalar() bool {
	return p.Tipo == Entero || p.Tipo == Decimal || p.Tipo == Letra || p.Tipo == Registro
}

// elemento es el tipo de cada lugar de un vector o una matriz.
func (p Parametro) elemento() Parametro {
	r := Parametro{Nombre: p.Nombre, Base: p.Base, Tipo: Entero, campos: p.campos}
	switch {
	case p.Tipo == Registros || p.Tipo == SalidaRegistro:
		r.Tipo = Registro
	case p.decimal():
		r.Tipo = Decimal
	}
	return r
}

func (p Parametro) decimal() bool {
	return p.Tipo == VectorDecimal || p.Tipo == MatrizDecimal || p.Tipo == SalidaDecimal
}

// enLista: en C es una dirección, y el arnés cuenta los valores uno detrás del otro.
func (p Parametro) enLista() bool { return !p.escalar() && p.Tipo != Cadena && p.Tipo != Cadenas }

// aplanar convierte un número, una lista o una matriz en una sola lista.
func aplanar(v any) []any {
	lista, ok := v.([]any)
	if !ok {
		if v == nil {
			return nil
		}
		return []any{v}
	}
	var r []any
	for _, x := range lista {
		r = append(r, aplanar(x)...)
	}
	return r
}

func numero(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'g', 17, 64)
	}
	return fmt.Sprint(v)
}

// escribirDato escribe un valor suelto como lo lee leerEn.
func (p Parametro) escribirDato(b *strings.Builder, v any) {
	switch p.Tipo {
	case Letra:
		fmt.Fprintf(b, "%d\n", v.(string)[0])
	case Cadena:
		fmt.Fprintf(b, "%d %s\n", len(v.(string)), v)
	case Vector, VectorDecimal:
		l := v.([]any)
		for k := range p.Dim1 {
			if k < len(l) {
				b.WriteString(numero(l[k]) + "\n")
			} else {
				b.WriteString("0\n") // como en C, lo que no se dice vale 0
			}
		}
	case Registro:
		for i, c := range p.campos {
			c.escribirDato(b, v.(registro).valores[i])
		}
	default:
		b.WriteString(numero(v) + "\n")
	}
}

// entradaC escribe los datos del caso como los lee arnesC.
func entradaC(f *Funcion, c *Caso) []byte {
	var b strings.Builder
	for i, p := range f.Parametros {
		v := c.Args[i]
		if p.escalar() {
			p.escribirDato(&b, v)
			continue
		}
		sale := c.Modifica[p.Nombre]
		// tam: lugares para reservar; n: valores que se cargan; ver: valores que hay que devolver.
		switch p.Tipo {
		case Cadena:
			s := v.(string)
			tam := p.Dim1
			if tam == 0 { // sin tamaño en la firma: el justo para lo que entra y lo que tiene que salir
				m, _ := sale.(string)
				tam = max(len(s), len(m)) + 1
			}
			fmt.Fprintf(&b, "%d 0 0\n%d %s\n", tam, len(s), s)
		case Cadenas:
			lista := v.([]any)
			m, _ := sale.([]any)
			fmt.Fprintf(&b, "%d %d %d\n", max(p.Dim1, len(lista), len(m)), len(lista), max(len(lista), len(m)))
			for _, s := range lista {
				fmt.Fprintf(&b, "%d %s\n", len(s.(string)), s)
			}
		default:
			entra, m := aplanar(v), aplanar(sale)
			tam := max(len(entra), len(m))
			if p.Tipo == Vector || p.Tipo == VectorDecimal || p.Tipo == Registros {
				tam = max(tam, p.Dim1)
			}
			fmt.Fprintf(&b, "%d %d %d\n", tam, len(entra), max(len(entra), len(m)))
			de := p.elemento()
			for _, x := range entra {
				de.escribirDato(&b, x)
			}
		}
	}
	return []byte(b.String())
}

// leerResultado separa lo que mandó el arnés: qué devolvió, y cómo quedó cada parámetro que no
// se pasa por valor. ok es falso si la función nunca volvió.
func leerResultado(f *Funcion, canal string) (devuelve any, params []any, ok bool) {
	_, linea, hay := strings.Cut("\n"+canal, "\n=")
	linea, _, fin := strings.Cut(linea, " .\n")
	if !hay || !fin {
		return nil, nil, false
	}
	partes := strings.Split(linea, "|")
	if f.Devuelve != Nada {
		crudo := strings.Fields(partes[0])
		devuelve = Parametro{Tipo: f.Devuelve, campos: f.campos}.armar(&crudo)
	}
	partes = partes[1:]
	for _, p := range f.Parametros {
		if p.escalar() {
			params = append(params, nil)
			continue
		}
		if len(partes) == 0 {
			return nil, nil, false
		}
		crudo := strings.Fields(partes[0])
		partes = partes[1:]
		if p.Tipo == Cadena {
			params = append(params, p.armar(&crudo))
			continue
		}
		de := p.elemento()
		if p.Tipo == Cadenas {
			de = Parametro{Tipo: Cadena}
		}
		lista := []any{}
		for len(crudo) > 0 {
			lista = append(lista, de.armar(&crudo))
		}
		params = append(params, lista)
	}
	return devuelve, params, true
}

// armar convierte lo que escribió decir al mismo tipo de valor que usa el caso.
func (p Parametro) armar(crudo *[]string) any {
	switch p.Tipo {
	case Registro:
		r := registro{campos: p.campos}
		for _, c := range p.campos {
			r.valores = append(r.valores, c.armar(crudo))
		}
		return r
	case Vector, VectorDecimal:
		l := []any{}
		for range p.Dim1 {
			l = append(l, p.elemento().armar(crudo))
		}
		return l
	}
	if len(*crudo) == 0 {
		return nil
	}
	s := (*crudo)[0]
	*crudo = (*crudo)[1:]
	return deTexto(s, p.Tipo)
}

// deTexto traduce un valor impreso por el arnés de C.
func deTexto(s string, t Tipo) any {
	switch t {
	case Entero:
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		if n, err := strconv.ParseUint(s, 10, 64); err == nil {
			return n
		}
		fallthrough // se pidió int y la función devuelve float
	case Decimal:
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	}
	switch s {
	case "NULO":
		return nil
	case "SINFIN":
		return sinFin{}
	case "INVALIDO":
		return invalido{}
	}
	b, _ := hex.DecodeString(strings.TrimPrefix(s, "x"))
	return string(b)
}

// sinFin marca una cadena que quedó sin su '\0'.
type sinFin struct{}

func (sinFin) String() string { return `un texto sin '\0' al final` }

// invalido marca un texto que apunta a memoria que no es suya.
type invalido struct{}

func (invalido) String() string { return "una dirección que no es de ningún texto" }

const arnesPython = `import io, json, os, sys
` + anotarLineas + `
datos = json.loads(os.fdopen(60, encoding="utf-8").read())
sys.stdin = io.StringIO("")
espacio = {"__name__": "entrega", "__file__": "/e/p/entrega.py"}
codigo = compile(open("/e/p/entrega.py", encoding="utf-8", errors="replace").read(), "/e/p/entrega.py", "exec")
try:
    exec(codigo, espacio)
except (EOFError, SystemExit):
    pass  # el programa pedía datos o terminaba solo: alcanza con que la función esté definida
funcion = espacio.get(datos["funcion"])
if not callable(funcion):
    print("JUEZ: falta la funcion", file=sys.stderr)
    sys.exit(97)
args = datos["args"]
devuelve = funcion(*args)
if devuelve is not None and not isinstance(devuelve, (bool, int, float, str, list)):
    devuelve = list(devuelve) if isinstance(devuelve, tuple) else str(devuelve)
_decir({"r": devuelve, "a": args})
`

func entradaPython(c *Caso) []byte {
	args := c.Args
	if args == nil {
		args = []any{}
	}
	b, _ := json.Marshal(map[string]any{"funcion": c.Funcion, "args": args})
	return b
}

// leerResultadoPython lee lo que contestó el arnés. El código del alumno también puede escribir en
// ese canal: si hay más de un resultado, alguno no es del arnés y no vale ninguno.
func leerResultadoPython(canal string) (devuelve any, args []any, ok bool) {
	for _, linea := range strings.Split(canal, "\n") {
		var r struct {
			R any
			A *[]any
		}
		d := json.NewDecoder(strings.NewReader(linea))
		d.UseNumber()
		if d.Decode(&r) == nil && r.A != nil {
			if ok {
				return nil, nil, false
			}
			args, _ = deJSON(*r.A).([]any)
			devuelve, ok = deJSON(r.R), true
		}
	}
	return devuelve, args, ok
}

func deJSON(v any) any {
	switch v := v.(type) {
	case json.Number:
		if i, err := strconv.ParseInt(v.String(), 10, 64); err == nil {
			return i
		}
		f, _ := v.Float64()
		return f
	case []any:
		r := []any{}
		for _, x := range v {
			r = append(r, deJSON(x))
		}
		return r
	}
	return v
}
