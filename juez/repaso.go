package juez

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// El repaso busca errores que los casos del profe no atrapan. Cuando una entrega pasa todos los
// casos, el juez inventa datos nuevos y compara lo que da con lo que da la solución del profe.
// Parte de los datos se eligen mirando los números y textos escritos en la propia entrega.
// La solución corre en otro contenedor: la entrega nunca puede verla.

const (
	datosBase     = 200
	datosDirigido = 140
	datosMezclado = 160
)

// Python tarda más en arrancar.
func cuantosDatos(n int, lenguaje string) int {
	if lenguaje == "python" {
		return n / 3
	}
	return n
}

// molde dice cómo sacar un resultado de lo que muestra la solución.
type molde struct {
	control Control
	numeros int  // cuántos números finales
	frases  bool // elegir entre los mensajes de los casos
	texto   bool // un texto que cambia siempre, después de un mismo rótulo
	rotulo  string
}

// repasador guarda lo que ya contestó la solución de un ejercicio, para no volver a preguntarle.
type repasador struct {
	listo  sync.Mutex // cubre err y hecho
	hecho  bool
	err    error
	e      *Ejercicio
	formas []*forma
	moldes []molde
	frases []*Caso // un caso por cada mensaje posible
	base   []*Caso
	codigo pistasDeCodigo
	mu     sync.Mutex
	sabe   map[string]*Caso // nil: la solución no sirvió con esos datos
}

var (
	repasadores   = map[string]*repasador{}
	muRepasadores sync.Mutex
)

func repasadorDe(e *Ejercicio) *repasador {
	h := sha256.New()
	fmt.Fprintf(h, "%v\x00%v\x00%s\x00%s", e.Funciones, e.Solucion, e.clave, e.Lenguajes)
	k := string(h.Sum(nil))
	muRepasadores.Lock()
	defer muRepasadores.Unlock()
	r := repasadores[k]
	if r == nil {
		if len(repasadores) > 200 {
			clear(repasadores)
		}
		r = &repasador{e: e, sabe: map[string]*Caso{}}
		repasadores[k] = r
	}
	return r
}

// errSinRepaso: la solución no alcanza para inventar datos. No es una falla del juez.
var errSinRepaso = errors.New("no se puede repasar")

// maestro es el contenedor donde corre la solución. Se abre solo si hace falta.
type maestro struct {
	r        *repasador
	b        *caja
	comandos map[string]comando
}

func (m *maestro) cerrar() {
	if m.b != nil {
		m.b.cerrar()
	}
}

func (m *maestro) abrir() error {
	if m.b != nil {
		return nil
	}
	var res Resultado
	var err error
	m.b, m.comandos, err = abrirCon(m.r.e, m.r.e.Solucion, &res)
	if err == nil && len(res.Errores) > 0 {
		return fmt.Errorf("%w: la solución no compila", errSinRepaso)
	}
	return err
}

func (r *repasador) empezar(m *maestro) error {
	r.listo.Lock()
	defer r.listo.Unlock()
	if !r.hecho {
		r.moldes, r.frases, r.base = nil, nil, nil
		r.err = r.preparar(m)
		r.hecho = r.err == nil || errors.Is(r.err, errSinRepaso) // otra falla es pasajera: se reintenta
	}
	return r.err
}

func (r *repasador) preparar(m *maestro) error {
	var err error
	if r.formas, err = r.e.formas(); err != nil {
		return fmt.Errorf("%w: %w", errSinRepaso, err)
	}
	if err := m.abrir(); err != nil {
		return err
	}
	if r.formas[0].funcion == "" {
		if err := r.aprenderSalida(m); err != nil {
			return err
		}
	}
	r.codigo = mirarCodigo(r.e.Solucion)
	n := cuantosDatos(datosBase, r.e.Solucion.Lenguaje) / len(r.formas)
	for _, f := range r.formas {
		g := f.inventor(r.codigo, "base", r.e.clave, f.funcion)
		cs, err := r.preguntar(m, f, append(g.base(n), g.dirigido(n/3)...))
		if err != nil {
			return err
		}
		r.base = append(r.base, cs...)
	}
	return nil
}

// aprenderSalida corre la solución con los casos del profe y se queda con los resultados que sabe
// leer sin equivocarse en ninguno.
func (r *repasador) aprenderSalida(m *maestro) error {
	var dialogos []dialogo
	var casos []*Caso
	for i := range r.e.Casos {
		c := &r.e.Casos[i]
		if c.Exige != "" {
			continue
		}
		v, err := ejecutar(m.b, r.e, c, r.e.Solucion.Lenguaje, m.comandos[""])
		if err != nil {
			return err
		}
		if v.falla != nil {
			return fmt.Errorf("%w: la solución falla con los casos", errSinRepaso)
		}
		casos, dialogos = append(casos, c), append(dialogos, v.d)
	}
	var controles []Control
	for _, c := range casos {
		for _, ctl := range c.Controles {
			if ctl.Tras == 0 && !slices.ContainsFunc(controles, func(o Control) bool { return o.nombre() == ctl.nombre() }) {
				controles = append(controles, ctl)
			}
		}
	}
	for _, ctl := range controles {
		mo := molde{control: ctl}
		estan, bien := 0, true
		for i, c := range casos {
			for _, o := range c.Controles {
				if o.nombre() != ctl.nombre() {
					continue
				}
				estan++
				leido, ok := mo.leer(dialogos[i])
				bien = bien && ok && mismoTipo(leido.Valor, o.Valor) && seParecen(leido, o.Valor)
			}
		}
		if bien && estan*2 >= len(casos) {
			r.moldes = append(r.moldes, mo)
		}
	}
	n := len(casos[0].Numeros)
	if n > 0 && !slices.ContainsFunc(casos, func(c *Caso) bool { return len(c.Numeros) != n }) {
		r.moldes = append(r.moldes, molde{numeros: n})
	}
	vistas := map[string]bool{}
	for _, c := range casos {
		k := fmt.Sprintf("%q %q %q", c.Textos, c.Exactos, c.Prohibidos)
		if len(c.Textos)+len(c.Exactos) > 0 && !vistas[k] {
			vistas[k] = true
			r.frases = append(r.frases, &Caso{Textos: c.Textos, Exactos: c.Exactos, Prohibidos: c.Prohibidos})
		}
	}
	if len(r.frases) > 1 && len(r.frases) < len(casos) {
		r.moldes = append(r.moldes, molde{frases: true})
	}
	if len(r.moldes) == 0 {
		if mo, ok := aprenderTexto(casos, dialogos); ok {
			r.moldes = append(r.moldes, mo)
		}
	}
	if len(r.moldes) == 0 {
		return fmt.Errorf("%w: no se pueden leer los resultados de la solución", errSinRepaso)
	}
	return nil
}

// aprenderTexto reconoce una solución que muestra «Invertida: aloh», con un texto distinto cada vez.
func aprenderTexto(casos []*Caso, ds []dialogo) (mo molde, ok bool) {
	mo.texto = true
	for i, c := range casos {
		if len(c.Exactos) != 1 || len(c.Textos)+len(c.Prohibidos) > 0 {
			return mo, false
		}
		hallado := false
		for _, l := range strings.Split(ds[i].final(), "\n") {
			if antes, fin := strings.CutSuffix(l, c.Exactos[0]); fin && (i == 0 && antes != "" || antes == mo.rotulo) && !hallado {
				mo.rotulo, hallado = antes, true
			}
		}
		if !hallado {
			return mo, false
		}
	}
	return mo, len(casos) > 1 && strings.TrimSpace(mo.rotulo) != ""
}

func mismoTipo(a, b any) bool { return fmt.Sprintf("%T", a) == fmt.Sprintf("%T", b) }

func seParecen(leido Control, espera any) bool {
	if n, ok := espera.(float64); ok {
		return math.Abs(leido.Valor.(float64)-n) <= leido.Margen+math.Abs(n)*2e-6+1e-9
	}
	return Mostrar(leido.Valor) == Mostrar(espera) || fmt.Sprint(leido.Valor) == fmt.Sprint(espera)
}

// leer saca de lo que mostró la solución el valor de un control.
func (mo molde) leer(d dialogo) (Control, bool) {
	final := d.final()
	c := Control{Nombres: mo.control.Nombres}
	switch mo.control.Valor.(type) {
	case float64:
		dio, _, hallado := revisarNumero(final, mo.control, 0, math.MaxInt)
		n, err := strconv.ParseFloat(strings.Replace(dio, ",", ".", 1), 64)
		if !hallado || err != nil {
			return c, false
		}
		c.Valor = n
		if _, decimales, hay := strings.Cut(dio, "."); hay { // la solución muestra redondeado
			c.Margen = 0.5000001 * math.Pow10(-len(decimales))
		}
		return c, true
	case bool:
		dio, hallado := revisarSiNo(final, mo.control)
		c.Valor = dio
		return c, hallado
	case []float64:
		ts := trozos(final, false)
		for _, n := range mo.control.Nombres {
			for _, k := range apariciones(ts, n) {
				var v []float64
				for _, t := range ts[k+1:] {
					if !t.esNumero() {
						break
					}
					v = append(v, t.numero)
				}
				if len(v) > 0 {
					c.Valor = v
					return c, true
				}
			}
		}
		return c, false
	case []string: // los renglones que siguen a un título terminado en dos puntos
		renglones := strings.Split(final, "\n")
		for i := len(renglones) - 1; i >= 0; i-- {
			if !strings.HasSuffix(strings.TrimSpace(renglones[i]), ":") {
				continue
			}
			v := []string{}
			for _, x := range renglones[i+1:] {
				if x = strings.TrimSpace(reVineta.ReplaceAllString(x, "")); x == "" || strings.Contains(x, ":") {
					break
				}
				v = append(v, x)
			}
			c.Valor = v
			return c, true
		}
	}
	return c, false
}

// preguntar arma los casos: corre la solución con cada dato y anota lo que contestó.
func (r *repasador) preguntar(m *maestro, f *forma, datos []dato) ([]*Caso, error) {
	var casos []*Caso
	for _, d := range datos {
		k := f.funcion + Mostrar(any(d.args))
		r.mu.Lock()
		c, sabe := r.sabe[k]
		r.mu.Unlock()
		if !sabe {
			if err := m.abrir(); err != nil {
				return nil, err
			}
			var err error
			if c, err = r.resolver(m, f, d); errors.Is(err, errCajaRota) {
				m.b.cerrar()
				m.b, c, err = nil, nil, nil
			}
			if err != nil {
				return nil, err
			}
			r.mu.Lock()
			if len(r.sabe) < 20000 {
				r.sabe[k] = c
			}
			r.mu.Unlock()
		}
		if c != nil && !slices.Contains(casos, c) {
			casos = append(casos, c)
		}
	}
	return casos, nil
}

func (r *repasador) resolver(m *maestro, f *forma, d dato) (*Caso, error) {
	c := &Caso{Funcion: f.funcion, Oculto: true, Nota: d.porque}
	if f.funcion == "" {
		datos := d.args
		if f.primero || f.cola != nil {
			datos = slices.Clone(d.args[0].([]any))
			if f.primero {
				datos = append([]any{int64(len(datos))}, datos...)
			} else {
				datos = append(datos, f.cola)
			}
		}
		for _, x := range datos {
			if s, ok := x.(string); ok {
				c.Entrada += s + "\n"
			} else {
				c.Entrada += numero(x) + "\n"
			}
		}
		c.Texto, c.Datos = "escribiendo "+strings.Trim(Mostrar(datos), "[]"), datos
	} else {
		fn := r.e.funcion(f.funcion)
		c.Args = d.args
		var args []string
		for i, p := range fn.Parametros {
			args = append(args, p.mostrar(d.args[i]))
			if cuanto := f.salidas[p.Nombre]; cuanto != nil { // reserva el lugar que va a ocupar
				if c.Modifica == nil {
					c.Modifica = map[string]any{}
				}
				n := cuanto(d.args)
				if p.Tipo == Cadena {
					c.Modifica[p.Nombre] = strings.Repeat("x", n)
				} else {
					c.Modifica[p.Nombre] = slices.Repeat([]any{int64(0)}, n)
				}
			}
		}
		c.Texto = fn.Nombre + "(" + strings.Join(args, ", ") + ")"
	}
	c.Texto = recortar(c.Texto, 500)
	lenguaje := r.e.Solucion.Lenguaje
	v, err := ejecutar(m.b, r.e, c, lenguaje, m.comandos[f.funcion])
	if err != nil {
		return nil, err
	}
	// Si la solución se corta o hace algo indebido con estos datos, no eran válidos.
	if v.falla != nil || v.dudoso || v.d.pidioMas || v.d.sinLeer > 0 {
		return nil, nil
	}
	c.cpu = v.cpu
	if f.funcion == "" {
		return r.anotarSalida(c, v.d), nil
	}
	fn := r.e.funcion(f.funcion)
	c.Devuelve = v.devuelve
	for _, x := range r.e.Casos {
		if x.Funcion != fn.Nombre || x.Exige != "" {
			continue
		}
		if x.Devuelve == nil {
			c.Devuelve = nil
		} else if _, ok := x.Devuelve.(bool); ok {
			c.Devuelve = !iguales(false, v.devuelve)
		}
	}
	if x, ok := c.Devuelve.(float64); ok && (math.IsNaN(x) || math.IsInf(x, 0)) {
		return nil, nil
	}
	for i, p := range fn.Parametros {
		if _, ok := c.Modifica[p.Nombre]; !ok {
			continue
		}
		dio := v.params[i]
		if s, ok := dio.(string); ok {
			c.Modifica[p.Nombre] = s
			continue
		}
		l, ok := dio.([]any)
		if p.enLista() {
			l = aplanar(dio)
		}
		n := len(c.Modifica[p.Nombre].([]any))
		if !ok || len(l) < n {
			return nil, nil
		}
		c.Modifica[p.Nombre] = l[:n:n]
	}
	return c, nil
}

func (r *repasador) anotarSalida(c *Caso, d dialogo) *Caso {
	for _, mo := range r.moldes {
		switch {
		case mo.numeros > 0:
			ns := valores(numerosDe(d.todo(), false))
			if len(ns) < mo.numeros {
				return nil
			}
			c.Numeros = ns[len(ns)-mo.numeros:]
		case mo.texto:
			for _, l := range strings.Split(d.final(), "\n") {
				if resto, ok := strings.CutPrefix(l, mo.rotulo); ok && strings.TrimSpace(resto) != "" {
					c.Exactos = []string{resto}
				}
			}
			if c.Exactos == nil {
				return nil
			}
		case mo.frases:
			var son []*Caso
			for _, x := range r.frases {
				if !slices.ContainsFunc(revisarPrograma(x, d), func(p Punto) bool { return !p.Paso }) {
					son = append(son, x)
				}
			}
			if len(son) != 1 {
				return nil
			}
			c.Textos, c.Exactos, c.Prohibidos = son[0].Textos, son[0].Exactos, son[0].Prohibidos
		default:
			ctl, ok := mo.leer(d)
			if l, esLista := ctl.Valor.([]string); esLista && len(l) == 0 {
				continue // no hay nada para listar
			}
			if _, esLista := mo.control.Valor.([]float64); esLista && !ok {
				continue
			}
			if !ok {
				return nil
			}
			c.Controles = append(c.Controles, ctl)
		}
	}
	if len(c.Numeros)+len(c.Textos)+len(c.Exactos)+len(c.Controles) == 0 {
		return nil
	}
	// Lo que mostró la solución tiene que valer para el caso que se acaba de armar.
	if slices.ContainsFunc(revisarPrograma(c, d), func(p Punto) bool { return !p.Paso }) {
		return nil
	}
	return c
}

// Lo que puede gastar una entrega en el repaso. Se cuenta su tiempo de procesador, que no depende
// de cuántos entreguen a la vez; el reloj es solo un tope para no frenar la cola. Una corrida
// normal gasta la tercera parte o menos: sobra lugar para una computadora lenta.
var topeProcesador = map[string]time.Duration{"c": 9 * time.Second, "python": 24 * time.Second}

const topeReloj = 45 * time.Second

// arranqueMayor es lo más que puede tardar un programa solo en arrancar, aun en Python y en una computadora
// lenta. Sin este tope, si la solución hace siempre la misma cuenta larga parecería que todo es arranque.
const arranqueMayor = 150 * time.Millisecond

// esPesado dice si la solución del profe, sin contar lo que tarda en arrancar, también hace una cuenta larga.
func esPesado(gasto, gastoProfe, arranques, tope time.Duration) bool {
	return gasto < 5*gastoProfe && gastoProfe-arranques > tope/3
}

// cargada dice si la máquina está tan ocupada que un programa que no hace nada también tarda.
func cargada(b *caja) bool {
	res, err := b.pedir(pedido{Args: []string{"/usr/bin/true"}, Alumno: true, limites: limCorrer})
	return err == nil && res.Ms > 60
}

// repasar corre la entrega con datos inventados. Devuelve el caso que se le agrega al resultado
// y las líneas que ninguna prueba hizo correr.
func repasar(b *caja, e *Ejercicio, ent Entrega, comandos map[string]comando) (rc ResultadoCaso, sinProbar []int, err error) {
	rc = ResultadoCaso{Oculto: true, Repaso: true}
	r := repasadorDe(e)
	m := &maestro{r: r}
	defer m.cerrar()
	if err := r.empezar(m); errors.Is(err, errSinRepaso) {
		rc.Texto, rc.Paso = "Repaso: con este ejercicio no se pueden inventar datos", true
		return rc, nil, nil
	} else if err != nil {
		return rc, nil, err
	}
	corridos := map[*Caso]bool{}
	var usados []*Caso
	saltados, tope := 0, topeProcesador[ent.Lenguaje]
	var gasto, reloj, gastoProfe time.Duration // reloj: solo lo que tarda la entrega, no la solución
	menosProfe := arranqueMayor                // lo que tarda la solución solo en arrancar
	probar := func(casos []*Caso) (bool, error) {
		casos = slices.Clone(casos)
		// De menor a mayor: si algo falla, se muestra el ejemplo más simple.
		slices.SortStableFunc(casos, func(a, b *Caso) int { return len(a.Texto) - len(b.Texto) })
		for _, c := range casos {
			if corridos[c] {
				continue
			}
			if gasto > tope || reloj > topeReloj {
				saltados++
				continue
			}
			corridos[c] = true
			usados = append(usados, c)
			x := ResultadoCaso{Texto: "Repaso: " + c.Texto, Oculto: true, Repaso: true, Nota: c.Nota}
			inicio := time.Now()
			_, err := correrCaso(b, e, c, ent.Lenguaje, ent.Codigo, comandos[c.Funcion], &x)
			reloj += time.Since(inicio)
			if errors.Is(err, errCajaRota) {
				x.Detalle, err = seComioTodo, nil
			}
			if err != nil {
				return false, err
			}
			if !x.Paso {
				rc = x
				return false, nil
			}
			rc.Milisegs += x.Milisegs
			gasto += time.Duration(x.cpu) * time.Millisecond
			gastoProfe += time.Duration(c.cpu) * time.Millisecond
			menosProfe = min(menosProfe, time.Duration(c.cpu)*time.Millisecond)
		}
		return true, nil
	}
	// inventar no puede cortar la corrección por algo que esté escrito en el código del alumno.
	inventar := func(hacer func() []dato) (r []dato) {
		defer func() {
			if x := recover(); x != nil {
				log.Printf("no se pudieron inventar datos: %v\n%s", x, debug.Stack())
			}
		}()
		return hacer()
	}

	propias := mirarCodigo(ent)
	raras := propias.menos(r.codigo)
	casos := slices.Clone(r.base)
	for _, f := range r.formas {
		n := cuantosDatos(datosDirigido, ent.Lenguaje) / len(r.formas)
		cs, err := r.preguntar(m, f, inventar(func() []dato { return f.inventor(raras, "dirigido", ent.Codigo, f.funcion).dirigido(n) }))
		if err != nil {
			return rc, nil, err
		}
		casos = append(casos, cs...)
	}
	if ok, err := probar(casos); err != nil || !ok {
		return rc, nil, err
	}
	// Las líneas que todavía no corrieron pueden esconder algo: se insiste con datos más rebuscados.
	if sinProbar, err = cobertura(b, e, ent, comandos, usados); err != nil {
		return rc, nil, err
	}
	if len(sinProbar) > 0 && saltados == 0 && len(propias.numeros)+len(propias.textos)+len(propias.letras) > 0 {
		casos = nil
		for _, f := range r.formas {
			n := cuantosDatos(datosMezclado, ent.Lenguaje) / len(r.formas)
			cs, err := r.preguntar(m, f, inventar(func() []dato { return f.inventor(propias, "mezclado", ent.Codigo, f.funcion).mezclado(n) }))
			if err != nil {
				return rc, nil, err
			}
			casos = append(casos, cs...)
		}
		if ok, err := probar(casos); err != nil || !ok {
			return rc, nil, err
		}
		if sinProbar, err = cobertura(b, e, ent, comandos, usados); err != nil {
			return rc, nil, err
		}
	}
	rc.Paso, rc.Texto = true, fmt.Sprintf("Repaso con %d datos nuevos", len(usados))
	switch {
	case len(usados)+saltados == 0:
		rc.Texto = "Repaso: con este ejercicio no se pueden inventar datos"
	case saltados == 0:
	case gasto > tope && esPesado(gasto, gastoProfe, menosProfe*time.Duration(len(usados)), tope):
		// La solución del profe también hace una cuenta larga: no es un defecto de la entrega.
		rc.Texto = fmt.Sprintf("Repaso con %d datos nuevos de %d: el ejercicio es pesado", len(usados), len(usados)+saltados)
	default: // no se aprueba lo que no se llegó a probar
		if gasto <= tope && cargada(b) {
			return rc, nil, errors.New("la máquina está muy cargada y el repaso no terminó") // se reintenta
		}
		rc.Paso, rc.Texto = false, "Repaso con datos nuevos"
		rc.Detalle = "tarda demasiado: no se llegaron a probar todos los datos"
		rc.Pista = "Fijate si algún ciclo da muchas más vueltas de las que hacen falta."
	}
	return rc, sinProbar, nil
}

// ---- cobertura ----

const leerCobertura = `import json, shutil, subprocess
veces, medio, funcion = {}, set(), {}
shutil.copy("/e/b/veces.gcno", "/tmp/e/b/")
for g in ["/tmp/e/b/veces.gcda"]:
    s = subprocess.run(["/usr/bin/gcov", "--json-format", "--stdout", g], capture_output=True, text=True, cwd="/tmp").stdout
    for doc in filter(None, s.splitlines()):
        for f in json.loads(doc)["files"]:
            if not f["file"].endswith("entrega.c"): continue
            corrio = {x["name"] for x in f["functions"] if x["execution_count"]}
            esta = {}
            for l in f["lines"]:
                n = l["line_number"]
                funcion[n] = l.get("function_name", "")
                if funcion[n] not in corrio: continue
                a, b = esta.get(n, (0, False))
                esta[n] = (a + l["count"], b or l["unexecuted_block"])
            for n, (c, falta) in esta.items():
                veces[n] = veces.get(n, 0) + c
                if falta: medio.add(n)
print(json.dumps([[n, c == 0, funcion[n]] for n, c in sorted(veces.items()) if c == 0 or n in medio]))
`

// En Python cada corrida avisa qué líneas hizo; acá se listan todas las que hay.
const leerCoberturaPython = `import json
codigo = compile(open("/e/p/entrega.py", encoding="utf-8", errors="replace").read(), "/e/p/entrega.py", "exec")
r = []
def mirar(c):
    r.extend([l, c.co_firstlineno, c.co_name] for l in {l for _, _, l in c.co_lines() if l and l != c.co_firstlineno})
    for x in c.co_consts:
        if hasattr(x, "co_lines"): mirar(x)
mirar(codigo)
print(json.dumps(sorted(r)))
`

// Leer datos se controla con cosas que en el examen no pasan nunca, como que no haya más entrada.
var reControlLectura = regexp.MustCompile(`\b(?:fgets|scanf|sscanf|gets|getchar|EOF|NULL|malloc|input|except|EOFError|ValueError)\b`)

// sinCorrer es una línea que no corrió nunca, o que corrió a medias.
type sinCorrer struct {
	linea   int
	entera  bool
	funcion string
}

func lineasSinCorrerC(b *caja, e *Ejercicio, comandos map[string]comando, casos []*Caso) ([]sinCorrer, error) {
	var args []string
	for i, c := range casos {
		cmd := comandos[c.Funcion]
		if i == 0 {
			var err error
			if args, err = cmd.contar(); err != nil || args == nil {
				return nil, err
			}
		}
		cmd.args, cmd.rapido = args, nil
		p := armarPedido(e, c, "c", cmd)
		p.Conserva, p.Entorno = true, map[string]string{"GCOV_PREFIX": "/tmp", "LOCPATH": "/nada"}
		if _, err := b.pedir(p); err != nil {
			return nil, err
		}
	}
	res, err := b.pedir(pedido{Args: []string{python, "-I", "-B", "-c", leerCobertura}, Alumno: true, limites: limCorrer})
	if err != nil {
		return nil, err
	}
	var crudo [][3]any
	if err := json.Unmarshal(res.Salida, &crudo); err != nil {
		log.Printf("no se pudo leer la cobertura: %v: %s", err, recortar(string(res.Errores), 300))
	}
	var r []sinCorrer
	for _, l := range crudo {
		n, _ := l[0].(float64)
		nombre, _ := l[2].(string)
		r = append(r, sinCorrer{int(n), l[1] == true, nombre})
	}
	return r, nil
}

func lineasSinCorrerPython(b *caja, corrio map[[2]int]bool) ([]sinCorrer, error) {
	res, err := b.pedir(pedido{Args: []string{python, "-I", "-B", "-c", leerCoberturaPython}, Alumno: true, limites: limCorrer})
	if err != nil {
		return nil, err
	}
	var crudo [][3]any
	if err := json.Unmarshal(res.Salida, &crudo); err != nil {
		log.Printf("no se pudo leer la cobertura: %v: %s", err, recortar(string(res.Errores), 300))
	}
	entro := map[int]bool{} // funciones que alguna vez se llamaron
	for k := range corrio {
		entro[k[0]] = true
	}
	var r []sinCorrer
	for _, l := range crudo {
		n, _ := l[0].(float64)
		f, _ := l[1].(float64)
		nombre, _ := l[2].(string)
		if entro[int(f)] && !corrio[[2]int{int(f), int(n)}] {
			r = append(r, sinCorrer{int(n), true, nombre})
		}
	}
	return r, nil
}

// cobertura dice qué líneas de la entrega no corrieron con ningún dato. En C hace falta correr todo
// otra vez, con el programa compilado para contarlas.
func cobertura(b *caja, e *Ejercicio, ent Entrega, comandos map[string]comando, usados []*Caso) ([]int, error) {
	var casos []*Caso
	for i := range e.Casos {
		if e.Casos[i].Exige == "" {
			casos = append(casos, &e.Casos[i])
		}
	}
	casos = append(casos, usados...)
	var lineas []sinCorrer
	var err error
	if ent.Lenguaje == "python" {
		lineas, err = lineasSinCorrerPython(b, comandos[casos[0].Funcion].corrio)
	} else {
		lineas, err = lineasSinCorrerC(b, e, comandos, casos)
	}
	if errors.Is(err, errCajaRota) { // es un dato de más: si la entrega tumbó el contenedor, se sigue sin él
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	codigo := strings.Split(ent.Codigo, "\n")
	var r []int
	for _, l := range lineas {
		i := l.linea - 1
		if len(e.Funciones) > 0 && (l.funcion == "main" || l.funcion == "<module>") {
			continue
		}
		if i < 0 || i >= len(codigo) || slices.Contains(r, i+1) {
			continue
		}
		antes := i - 1
		for antes >= 0 && strings.Trim(codigo[antes], " \t{") == "" {
			antes--
		}
		if reControlLectura.MatchString(codigo[i]) || antes >= 0 && l.entera && reControlLectura.MatchString(codigo[antes]) {
			continue
		}
		r = append(r, i+1)
	}
	return r, nil
}
