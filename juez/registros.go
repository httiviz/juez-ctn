package juez

import (
	"fmt"
	"regexp"
	"strings"
)

// Un struct se escribe entre las funciones del ejercicio, como en C:
//
//	funcion: struct alumno { char nombre[40]; int nota; };
//	funcion: float promedio(struct alumno v[], int n)
//
// y en los casos sus valores van con el nombre de cada campo: {"nombre": "Ana", "nota": 5}.

// Estructura es un struct que declara el ejercicio.
type Estructura struct {
	Nombre string // como se usa en una firma: «struct alumno», o el nombre del typedef
	Texto  string
	campos []Parametro
}

// registro es un valor de ese struct.
type registro struct {
	campos  []Parametro
	valores []any
}

func (r registro) String() string {
	partes := make([]string, len(r.campos))
	for i, c := range r.campos {
		partes[i] = c.Nombre + ": " + Mostrar(r.valores[i])
	}
	return "{" + strings.Join(partes, ", ") + "}"
}

var reEstructura = regexp.MustCompile(`^(typedef\s+)?struct\s*(\w+)?\s*\{([^{}]*)\}\s*(\w+)?\s*;?$`)

func (e *Ejercicio) leerEstructura(linea string) error {
	m := reEstructura.FindStringSubmatch(linea)
	if m == nil {
		return fmt.Errorf("no entiendo el struct %q: escribilo en un renglón, por ejemplo struct alumno { char nombre[40]; int nota; };", linea)
	}
	r := Estructura{Nombre: "struct " + m[2], Texto: strings.TrimSuffix(strings.TrimSpace(linea), ";") + ";"}
	if m[1] != "" {
		r.Nombre = m[4]
	}
	if r.Nombre == "" || r.Nombre == "struct " {
		return fmt.Errorf("al struct le falta el nombre")
	}
	for _, c := range strings.Split(m[3], ";") {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		p, err := e.leerParametro(c)
		if err != nil {
			return fmt.Errorf("%s: %w", r.Nombre, err)
		}
		switch {
		case p.Tipo == Entero, p.Tipo == Decimal, p.Tipo == Letra:
		case (p.Tipo == Cadena || p.Tipo == Vector || p.Tipo == VectorDecimal) && p.Dim1 > 0:
		default:
			return fmt.Errorf("%s: el campo %q tiene que ser un número, una letra, o un texto o vector con su tamaño", r.Nombre, c)
		}
		r.campos = append(r.campos, p)
	}
	if len(r.campos) == 0 {
		return fmt.Errorf("%s no tiene campos", r.Nombre)
	}
	e.Estructuras = append(e.Estructuras, r)
	return nil
}

func (e *Ejercicio) estructura(nombre string) *Estructura {
	for i := range e.Estructuras {
		if e.Estructuras[i].Nombre == nombre {
			return &e.Estructuras[i]
		}
	}
	return nil
}

func (p Parametro) convertirRegistro(v any) (any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s tiene que ser un struct, por ejemplo {\"%s\": …}", p.Nombre, p.campos[0].Nombre)
	}
	r := registro{campos: p.campos}
	for _, c := range p.campos {
		x, hay := m[c.Nombre]
		if !hay {
			return nil, fmt.Errorf("a %s le falta el campo %s", p.Nombre, c.Nombre)
		}
		y, err := convertir(c, x)
		if err != nil {
			return nil, err
		}
		if l, esLista := y.([]any); esLista { // como en C, lo que no se dice vale 0
			for len(l) < c.Dim1 {
				l = append(l, map[bool]any{true: float64(0), false: int64(0)}[c.Tipo == VectorDecimal])
			}
			y = l
		}
		r.valores = append(r.valores, y)
	}
	if len(m) != len(p.campos) {
		return nil, fmt.Errorf("%s tiene campos que no están en el struct", p.Nombre)
	}
	return r, nil
}
