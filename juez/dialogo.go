package juez

import (
	"strings"
)

// Para corregir un programa entero, el juez hace de usuario: entrega un renglón cada vez que el
// programa lo pide y anota qué había mostrado hasta ahí. Así sabe qué respondió a cada dato,
// qué mostró al final, y puede enseñarle al alumno la misma pantalla que vería él.

// Quien avisa que el programa va a leer es el sistema, y no algo metido en el programa: ver
// capataz.py. Por eso da igual si lee con scanf, fgets, getchar o read, y no hay ninguna marca que
// se pueda falsificar.

// anotarLineas guarda qué líneas de la entrega corrieron, una sola vez cada una. Lo que el juez
// necesita saber sale por un camino aparte, como en C.
const anotarLineas = `
def _decir(x):
    try: os.write(61, (json.dumps(x) + "\n").encode())
    except OSError: pass
def _anotar():
    import atexit
    m, vistas = sys.monitoring, set()
    def linea(c, n):
        if c.co_filename == "/e/p/entrega.py": vistas.add((c.co_firstlineno, n))
        return m.DISABLE
    m.use_tool_id(3, "juez"); m.register_callback(3, m.events.LINE, linea); m.set_events(3, m.events.LINE)
    def guardar():
        m.set_events(3, 0)
        _decir({"l": sorted(vistas)})
    atexit.register(guardar)
_anotar()
`

const dialogoPython = `import json, os, runpy, sys
` + anotarLineas + `runpy.run_path("/e/p/entrega.py", run_name="__main__")
`

// Paso es un trozo de la conversación: lo que mostró el programa y lo que se escribió después.
type Paso struct {
	Sale  string `json:"s,omitempty"`
	Entra string `json:"e,omitempty"`
	Leyo  bool   `json:"l,omitempty"` // se escribió algo, aunque sea un renglón vacío
}

type dialogo struct {
	pasos    []Paso
	sinLeer  int  // renglones que el programa nunca pidió
	pidioMas bool // siguió pidiendo cuando ya no había
}

// leerDialogo reparte lo que mostró el programa entre los datos que fue recibiendo.
func leerDialogo(res corrida, entrada string) dialogo {
	d := dialogo{sinLeer: res.SinLeer, pidioMas: res.TrasFin > 0}
	renglones := strings.SplitAfter(entrada, "\n")
	desde := 0
	for i, hasta := range res.Lecturas {
		if hasta = min(hasta, len(res.Salida)); i < len(renglones) {
			d.pasos = append(d.pasos, Paso{Sale: strings.ToValidUTF8(string(res.Salida[desde:hasta]), "?"),
				Entra: strings.TrimSuffix(renglones[i], "\n"), Leyo: true})
			desde = hasta
		}
	}
	d.pasos = append(d.pasos, Paso{Sale: strings.ToValidUTF8(string(res.Salida[desde:]), "?")})
	return d
}

// final es lo que mostró después de recibir el último dato.
func (d dialogo) final() string { return d.pasos[len(d.pasos)-1].Sale }

// todo es lo que mostró en toda la corrida. Donde se escribió un dato hubo un Enter.
func (d dialogo) todo() string {
	var b strings.Builder
	for _, p := range d.pasos {
		b.WriteString(p.Sale)
		if p.Leyo {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// paraMostrar recorta la conversación a un tamaño razonable.
func (d dialogo) paraMostrar() []Paso {
	var r []Paso
	for i, p := range d.pasos {
		if len(d.pasos) > 40 && i >= 20 && i < len(d.pasos)-15 { // un curso entero de notas
			if i == 20 {
				r = append(r, Paso{Sale: "\n…\n"})
			}
			continue
		}
		p.Sale = recortar(p.Sale, 1500)
		r = append(r, p)
	}
	return r
}
