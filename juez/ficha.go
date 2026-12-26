package juez

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// La ficha es lo que el compilador sabe de una entrega. La arma ficha.py adentro del contenedor.

//go:embed ficha.py
var fichaC string

//go:embed ficha_python.py
var fichaPython string

type ficha struct {
	Funciones []funcionReal       `json:"funciones"`
	Usa       map[string][]string `json:"usa"` // a quién nombra cada función o variable global
	Globales  []string            `json:"globales"`
}

type funcionReal struct {
	Nombre  string     `json:"nombre"`
	Linea   int        `json:"linea"`
	Static  bool       `json:"static"`
	Proto   bool       `json:"proto"` // falso en las escritas al estilo viejo
	Vuelve  tipoReal   `json:"vuelve"`
	Recibe  []tipoReal `json:"recibe"`
	Nombres []string   `json:"nombres"`
}

type tipoReal struct {
	K      string      `json:"k"` // int, dec, char, bool, ptr, vec, struct, void u otro
	N      string      `json:"n"`
	B      int         `json:"b"`
	De     *tipoReal   `json:"de"`
	D      []int       `json:"d"` // medidas de un vector; 0 si no son fijas
	Campos []campoReal `json:"campos"`
}

type campoReal struct {
	N string   `json:"n"`
	O int      `json:"o"`
	T tipoReal `json:"t"`
}

func (f *ficha) funcion(nombre string) *funcionReal {
	if f != nil {
		for i := range f.Funciones {
			if f.Funciones[i].Nombre == nombre {
				return &f.Funciones[i]
			}
		}
	}
	return nil
}

// reAlias son los nombres que gcc les pone por dentro a algunas funciones de la biblioteca.
var reAlias = regexp.MustCompile(`^__(?:isoc99|isoc23|isoc2x|builtin|GI)_`)

// alcanza da todo lo que se usa desde ciertas funciones, directa o indirectamente.
func (f *ficha) alcanza(desde ...string) map[string]bool {
	r := map[string]bool{}
	var ir func(string)
	ir = func(x string) {
		for _, y := range f.Usa[x] {
			if y = reAlias.ReplaceAllString(y, ""); !r[y] {
				r[y] = true
				ir(y)
			}
		}
	}
	for _, x := range desde {
		ir(x)
	}
	return r
}

func leerFicha(b []byte) *ficha {
	var f ficha
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	return &f
}

func (t tipoReal) esNumero() bool {
	return t.K == "int" || t.K == "dec" || t.K == "char" || t.K == "bool"
}

// escalar es el nombre del tipo para usarlo en el arnés.
func (t tipoReal) escalar() string {
	if t.K == "bool" {
		return "_Bool"
	}
	return t.N
}

// escribir muestra el tipo como lo escribiría el alumno.
func (t tipoReal) escribir(nombre string) string {
	corto := strings.NewReplacer("long int", "long", "short int", "short", "long long int", "long long", "long unsigned int", "unsigned long", "unsigned int", "unsigned", "_Bool", "bool")
	switch t.K {
	case "ptr":
		if t.De.K == "vec" && len(t.De.D) > 0 {
			medidas := "[]"
			for _, n := range t.De.D {
				if n == 0 {
					medidas += "[…]"
				} else {
					medidas += fmt.Sprintf("[%d]", n)
				}
			}
			return t.De.De.escribir(nombre) + medidas
		}
		if t.De.K == "ptr" {
			return t.De.escribir("*" + nombre)
		}
		return t.De.escribir(nombre) + "[]"
	case "void":
		return "void " + nombre
	case "otro":
		return "otro tipo " + nombre
	}
	return strings.TrimSpace(corto.Replace(t.N) + " " + nombre)
}

// bytesDe es lo que ocupa cada tipo de C en 64 bits.
var bytesDe = map[string]int{
	"char": 1, "signed char": 1, "unsigned char": 1, "bool": 1, "_Bool": 1, "int8_t": 1, "uint8_t": 1,
	"short": 2, "short int": 2, "unsigned short": 2, "unsigned short int": 2, "int16_t": 2, "uint16_t": 2,
	"int": 4, "signed": 4, "signed int": 4, "unsigned": 4, "unsigned int": 4, "int32_t": 4, "uint32_t": 4, "float": 4,
	"long": 8, "long int": 8, "unsigned long": 8, "unsigned long int": 8, "long long": 8, "long long int": 8, "unsigned long long": 8,
	"unsigned long long int": 8, "int64_t": 8, "uint64_t": 8, "size_t": 8, "ssize_t": 8, "double": 8, "long double": 16,
}

// sirve dice si un valor del tipo que pide el ejercicio se puede guardar en memoria como lo lee
// la función del alumno.
func (p Parametro) sirve(t tipoReal) bool {
	switch p.Tipo {
	case Registro:
		return t.K == "struct" && igualesCampos(p, t)
	case Decimal:
		return t.K == "dec" && t.B == bytesDe[p.Base]
	case Letra:
		return (t.K == "char" || t.K == "int") && t.B == 1
	}
	return (t.K == "int" || t.K == "bool" || t.K == "char") && t.B == bytesDe[p.Base]
}

func igualesCampos(p Parametro, t tipoReal) bool {
	if len(t.Campos) != len(p.campos) {
		return false
	}
	for i, c := range p.campos {
		x := t.Campos[i]
		ok := x.N == c.Nombre
		switch c.Tipo {
		case Cadena:
			ok = ok && x.T.K == "vec" && slices.Equal(x.T.D, []int{c.Dim1}) && x.T.De.B == 1
		case Vector, VectorDecimal:
			ok = ok && x.T.K == "vec" && slices.Equal(x.T.D, []int{c.Dim1}) && c.elemento().sirve(*x.T.De)
		default:
			ok = ok && c.sirve(x.T)
		}
		if !ok {
			return false
		}
	}
	return true
}

// encaja compara un parámetro con el que escribió el alumno. columnas es la medida que se usa en
// los casos cuando la firma no la dice.
func (p Parametro) encaja(t tipoReal, columnas int) bool {
	if p.escalar() {
		if p.Tipo == Registro {
			return p.sirve(t)
		}
		return t.esNumero() // C convierte solo entre números
	}
	if t.K != "ptr" {
		return false
	}
	de := p.elemento()
	if p.Tipo == Cadena || p.Tipo == Cadenas {
		de = Parametro{Tipo: Letra}
	}
	if t.De.K == "vec" {
		if p.Tipo != Matriz && p.Tipo != MatrizDecimal && p.Tipo != Cadenas || len(t.De.D) != 1 {
			return false
		}
		return de.sirve(*t.De.De) && (t.De.D[0] == 0 || t.De.D[0] == max(p.Dim2, columnas))
	}
	return de.sirve(*t.De)
}

// revisarFirma dice por qué no se puede llamar a la función del alumno. nil si está bien.
func revisarFirma(e *Ejercicio, f *Funcion, fi *ficha) *Aviso {
	falta := func(linea int, ayuda string) *Aviso {
		if linea > 0 {
			ayuda = fmt.Sprintf("Mirá la línea %d. ", linea) + ayuda
		}
		return &Aviso{Texto: "no encontré la función " + f.Firma + ", o tiene otros parámetros", Ayuda: ayuda}
	}
	real := fi.funcion(f.Nombre)
	if real == nil {
		for _, x := range fi.Funciones {
			if strings.EqualFold(x.Nombre, f.Nombre) {
				return falta(x.Linea, "La tuya se llama "+x.Nombre+": C distingue mayúsculas de minúsculas.")
			}
		}
		var otras []string
		for _, x := range fi.Funciones {
			if x.Nombre != "main" {
				otras = append(otras, x.Nombre)
			}
		}
		if len(otras) == 1 {
			return falta(0, "Tu función se llama "+otras[0]+": tiene que llamarse "+f.Nombre+".")
		}
		return falta(0, "")
	}
	if real.Static {
		return &Aviso{Linea: real.Linea, Texto: "la función " + f.Nombre + " es static y el juez no puede llamarla", Ayuda: "Sacale la palabra static."}
	}
	if len(real.Recibe) != len(f.Parametros) {
		return falta(real.Linea, fmt.Sprintf("Tu función recibe %d valores y tiene que recibir %d.", len(real.Recibe), len(f.Parametros)))
	}
	for i, p := range f.Parametros {
		columnas := 0
		for _, c := range e.Casos {
			if c.Funcion == f.Nombre && c.Exige == "" && (p.Tipo == Matriz || p.Tipo == MatrizDecimal) {
				columnas = len(c.Args[i].([]any)[0].([]any))
			}
		}
		if !p.encaja(real.Recibe[i], columnas) {
			tiene := real.Recibe[i].escribir(real.Nombres[i])
			return falta(real.Linea, fmt.Sprintf("El parámetro %d tiene que ser %s y escribiste %s.", i+1, p.escrito(columnas), tiene))
		}
	}
	bien := true
	switch f.Devuelve {
	case Nada:
	case Entero, Decimal, Letra:
		bien = real.Vuelve.esNumero()
	case Cadena:
		bien = real.Vuelve.K == "ptr" && real.Vuelve.De.B == 1
	case Registro:
		bien = Parametro{Tipo: Registro, campos: f.campos}.sirve(real.Vuelve)
	}
	if !bien {
		ayuda := "Tu función devuelve " + strings.TrimSpace(real.Vuelve.escribir("")) + ": fijate en lo que va antes del nombre."
		if real.Vuelve.K == "void" {
			ayuda = "Tu función es void y tiene que devolver un resultado con return."
		}
		return &Aviso{Linea: real.Linea, Texto: "la función tiene que devolver lo que dice la consigna: " + f.Firma, Ayuda: ayuda}
	}
	return nil
}

// escrito es el parámetro como se escribe en C.
func (p Parametro) escrito(columnas int) string {
	medida := func(n int) string {
		if n == 0 {
			return "[]"
		}
		return fmt.Sprintf("[%d]", n)
	}
	switch p.Tipo {
	case Matriz, MatrizDecimal, Cadenas:
		return p.Base + " " + p.Nombre + medida(p.Dim1) + medida(max(p.Dim2, columnas))
	case Vector, VectorDecimal, Cadena, Registros:
		return p.Base + " " + p.Nombre + medida(p.Dim1)
	case Salida, SalidaDecimal, SalidaRegistro:
		return p.Base + " *" + p.Nombre
	}
	return p.Base + " " + p.Nombre
}
