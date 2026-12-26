package juez

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Acá se decide con qué límites y con qué casos se queda una propuesta. Con cientos de datos ya
// resueltos por la solución, se eligen los que muestran algo que los demás no: un texto vacío, un
// vector que ya venía ordenado, el número justo del límite.

const casosPropuestos = 10

var (
	reHastaLetras   = regexp.MustCompile(`(?i)(?:hasta|m[aá]ximo|como mucho|no m[aá]s)(?:\s+de)?\s+(\d+)\s+(?:caracteres|letras)`)
	reHastaCantidad = regexp.MustCompile(`(?i)(?:hasta|m[aá]ximo|como mucho|no m[aá]s)(?:\s+de)?\s+(\d+)\s+(?:n[uú]meros|elementos|datos|valores|notas|alumnos|posiciones)`)
	reVineta        = regexp.MustCompile(`(?m)^([ \t]*)\d+[ \t]*[).][ \t]+`) // «1) Ana»
	// «entre 1 y 50», «de 1 a 50 letras»
	reEntre  = regexp.MustCompile(`(?i)([^.\n]{0,60}?)\b(entre|del?|desde)\s+(?:el\s+)?(-?\d+)\s+(?:y|al?|hasta)\s+(?:el\s+)?(-?\d+)\b([^.,\n]{0,20})`)
	reSeMide = regexp.MustCompile(` (?:numeros?|valor(?:es)?|enteros?|notas?|edad(?:es)?|datos?|puntajes?|precios?|digitos?|sueldos?|temperaturas?) `)
)

func (x *proponente) leerEnunciado() {
	if m := reHastaLetras.FindStringSubmatch(x.f.Enunciado); m != nil {
		x.largoDicho, _ = strconv.Atoi(m[1])
	}
	if m := reHastaCantidad.FindStringSubmatch(x.f.Enunciado); m != nil {
		x.cantidadDicha, _ = strconv.Atoi(m[1])
	}
	for _, m := range reEntre.FindAllStringSubmatch(x.f.Enunciado, -1) {
		a, _ := strconv.ParseFloat(m[3], 64)
		b, _ := strconv.ParseFloat(m[4], 64)
		switch cerca := llano(m[1]) + llano(m[5]); {
		case a >= b:
		case reCantidad.MatchString(cerca) || strings.Contains(cerca, " elementos "):
			x.cantidadDicha = int(b)
		case strings.Contains(cerca, " caracteres ") || strings.Contains(cerca, " letras ") || strings.Contains(cerca, " largo "):
			x.largoDicho = int(b)
		case x.dicho == nil && (strings.EqualFold(m[2], "entre") || reSeMide.MatchString(cerca)):
			x.dicho = &rango{a, b}
		}
	}
	x.cantidadDicha, x.largoDicho = min(x.cantidadDicha, 200), min(x.largoDicho, 500)
}

// limites arma el renglón «datos:» con lo que dice el enunciado y, si no, con el tamaño de los
// vectores de la solución.
func (x *proponente) limites(e *Ejercicio) string {
	const sinTope = 1 << 30
	largo, cantidad := [2]int{0, sinTope}, [2]int{1, sinTope}
	conTexto, conLista, conNumero := false, false, false
	numeros, iguales := rango{}, true
	unRango := func(r rango) {
		if conNumero && r != numeros {
			iguales = false
		}
		numeros, conNumero = r, true
	}
	tamano := func(variable string, columna bool) int {
		mayor := 0
		if variable == "" {
			return 0
		}
		for _, m := range regexp.MustCompile(`\b`+regexp.QuoteMeta(variable)+`\s*\[\s*(\d+)\s*\](?:\s*\[\s*(\d+)\s*\])?`).FindAllStringSubmatch(x.codigo, -1) {
			if columna && m[2] != "" {
				m[1] = m[2]
			}
			n, _ := strconv.Atoi(m[1]) // el más grande es el de la declaración
			mayor = max(mayor, n)
		}
		return mayor
	}
	if len(e.Funciones) == 0 {
		hayCuenta := slices.ContainsFunc(x.sitios, func(s sitio) bool { return s.clase == 'e' && (reCantidad.MatchString(s.dice) || s.variable == "n") })
		for _, s := range x.sitios {
			switch s.clase {
			case 'e', 'd':
				if s.clase == 'e' && (reCantidad.MatchString(s.dice) || s.variable == "n" && len(x.sitios) > 1) {
					continue
				}
				if n := tamano(s.variable, false); n > 0 && (hayCuenta || x.fin != nil) {
					cantidad[1], conLista = min(cantidad[1], n), true
				}
				unRango(x.rangoDe(s.dice, tamano(s.variable, false) > 0 || hayCuenta || x.fin != nil))
			case 't', 'p':
				conTexto = true
				if n := tamano(s.variable, false); hayCuenta && n > 0 && n != tamano(s.variable, true) { // char nombres[50][40]
					cantidad[1], conLista = min(cantidad[1], n), true
				}
				if n := tamano(s.variable, true); n > 2 {
					largo[1] = min(largo[1], n-1-btoi(s.clase == 't'))
				}
				if s.clase == 'p' {
					largo[0] = 1 // con scanf no se puede ingresar un texto vacío
				}
			}
		}
	}
	for i := range e.Funciones {
		fn := &e.Funciones[i]
		ps := papeles(fn)
		for j, p := range fn.Parametros {
			contada := slices.ContainsFunc(ps, func(q papel) bool { return q.cuentaDe == j })
			dice := strings.TrimSpace(llano(reMayusculas.ReplaceAllString(p.Nombre+" "+fn.Nombre, "$1 $2")))
			switch p.Tipo {
			case Cadena, Cadenas:
				if conTexto = true; p.Tipo == Cadenas && p.Dim2 > 0 {
					largo[1] = min(largo[1], p.Dim2-1)
				} else if p.Tipo == Cadena && p.Dim1 > 0 {
					largo[1] = min(largo[1], p.Dim1-1)
				}
				conLista = conLista || p.Tipo == Cadenas && contada
			case Vector, VectorDecimal:
				if contada {
					if conLista = true; p.Dim1 > 0 {
						cantidad[1] = min(cantidad[1], p.Dim1)
					}
				}
				if !ps[j].sale {
					unRango(x.rangoDe(dice, true))
				}
			case Matriz, MatrizDecimal:
				unRango(x.rangoDe(dice, true))
			case Entero, Decimal:
				if ps[j].cuentaDe < 0 {
					unRango(x.rangoDe(dice, conVector(fn)))
				}
			}
		}
	}
	if x.largoDicho > 0 {
		largo[1] = x.largoDicho
	}
	if x.cantidadDicha > 0 {
		cantidad[1] = x.cantidadDicha
	}
	var r []string
	if conTexto {
		r = append(r, fmt.Sprintf("largo %d..%d", largo[0], max(largo[0], min(largo[1], 99))))
	}
	if conLista {
		r = append(r, fmt.Sprintf("cantidad %d..%d", cantidad[0], max(1, min(cantidad[1], 50))))
	}
	if conNumero && iguales {
		r = append(r, "números "+fuente(numeros.min)+".."+fuente(numeros.max))
	}
	if len(r) == 0 {
		return ""
	}
	return "datos: " + strings.Join(r, ", ")
}

// rasgo es algo que tiene un caso. Dice se le muestra al alumno que lo falla.
type rasgo struct {
	clave, dice string
	vale        float64
}

func (x *proponente) rasgos(e *Ejercicio, f *forma, c *Caso, args []any) (r []rasgo) {
	poner := func(clave, dice string) { r = append(r, rasgo{c.Funcion + " " + clave, dice, 1.5}) }
	menor := func(clave, dice string) { r = append(r, rasgo{c.Funcion + " " + clave, dice, 0.7}) }
	campo := func(j int) string { return strconv.Itoa(j) }
	for j, v := range args {
		switch v := v.(type) {
		case string:
			switch s := strings.TrimSpace(v); {
			case v == "":
				poner(campo(j)+"vacío", "un texto vacío")
			case s == "":
				poner(campo(j)+"blanco", "solo espacios")
			case len(v) == 1:
				menor(campo(j)+"uno", "una sola letra")
			case s != v:
				poner(campo(j)+"bordes", "tiene espacios en las puntas")
			}
			if strings.Contains(strings.TrimSpace(v), "  ") {
				poner(campo(j)+"dobles", "tiene dos espacios seguidos")
			}
			if strings.ContainsAny(v, "0123456789") {
				poner(campo(j)+"cifras", "") // sin números en ningún caso, el repaso tampoco los usaría
			}
			if v != "" && strings.Trim(v, "0123456789") == "" {
				menor(campo(j)+"solocifras", "son todos números")
			}
			if v != strings.ToLower(v) && v == strings.ToUpper(v) {
				menor(campo(j)+"mayúsculas", "está todo en mayúsculas")
			}
			if len(v) > 1 && v == invertido(v) {
				menor(campo(j)+"capicúa", "")
			}
			if strings.ContainsAny(v, "!?.,;:-_#@(){}[]+*/=<>") {
				poner(campo(j)+"signos", "tiene signos")
			}
			if strings.Contains(strings.TrimSpace(v), " ") {
				menor(campo(j)+"palabras", "")
			}
			if j < len(f.campos) && f.campos[j].clase == unTexto && e.Limites.Largo != nil && len(v) == f.campos[j].largo[1] {
				poner(campo(j)+"tope", "el texto más largo que se permite")
			}
		case int64, float64:
			n, _ := numeroDato(v)
			if j >= len(f.campos) || f.campos[j].clase != unNumero {
				continue
			}
			switch {
			case n == 0:
				poner(campo(j)+"cero", "con un cero")
			case n < 0:
				poner(campo(j)+"negativo", "con un número negativo")
			}
			if n == f.campos[j].min || n == f.campos[j].max {
				poner(campo(j)+"borde"+fuente(v), "el límite: "+fuente(v))
			}
			for _, k := range x.numeros {
				if k > 2 && n == k && (n < f.campos[j].max || f.campos[j].max > 100) {
					poner(campo(j)+"justo"+fuente(k), "justo "+fuente(k))
				}
			}
		case []any:
			r = append(r, rasgosDeLista(c.Funcion+" "+campo(j), v, x.numeros)...)
			if j < len(f.campos) && len(v) > 2 && e.Limites.Cantidad != nil && len(v) == f.campos[j].cantidad[1] {
				poner(campo(j)+"tope", "la mayor cantidad que se permite")
			}
		}
	}
	// Qué resultado dio. Uno que todavía no salió es lo que más prueba.
	resultado := func(clave string) { r = append(r, rasgo{c.Funcion + " " + clave, "", 3}) }
	que := func(v any) string {
		switch v := v.(type) {
		case string:
			return "texto " + strconv.Itoa(min(len(v), 2))
		case []any:
			return "lista " + strconv.Itoa(min(len(v), 2))
		case []float64:
			return "lista " + strconv.Itoa(min(len(v), 2))
		case []string:
			return "lista " + strconv.Itoa(min(len(v), 2))
		}
		if n, ok := numeroDato(v); ok {
			return "número " + strconv.Itoa(int(math.Copysign(1, n))*btoi(n != 0)) + strconv.FormatBool(n == math.Trunc(n))
		}
		return fmt.Sprint(v)
	}
	if c.Devuelve != nil {
		resultado("da " + que(c.Devuelve))
	}
	for _, ctl := range c.Controles {
		resultado(ctl.nombre() + " da " + que(ctl.Valor))
	}
	if len(c.Textos)+len(c.Exactos) > 0 {
		if len(c.Exactos) == 0 {
			resultado(fmt.Sprintf("dice %q", c.Textos))
		}
	}
	for i, p := range c.Modifica {
		resultado("deja " + i + que(p))
	}
	return r
}

func invertido(s string) string {
	b := []byte(s)
	slices.Reverse(b)
	return string(b)
}

func rasgosDeLista(antes string, v []any, numeros []float64) (r []rasgo) {
	poner := func(clave, dice string) { r = append(r, rasgo{antes + clave, dice, 1.5}) }
	switch len(v) {
	case 0:
		poner("nada", "sin ningún dato")
		return
	case 1:
		poner("uno", "un solo dato")
		return
	}
	if _, ok := v[0].([]any); ok {
		poner(fmt.Sprintf("forma %dx%d", len(v), largoDe(v[0])), "")
		v = aplanar(v)
	}
	sube, baja, distintos := true, true, map[string]bool{}
	negativos, ceros := 0, 0
	for i, y := range v {
		distintos[fuente(y)] = true
		if i > 0 {
			if a, ok := numeroDato(v[i-1]); ok {
				b, _ := numeroDato(y)
				sube, baja = sube && a <= b, baja && a >= b
			} else {
				sube, baja = sube && fmt.Sprint(v[i-1]) <= fmt.Sprint(y), baja && fmt.Sprint(v[i-1]) >= fmt.Sprint(y)
			}
		}
		if n, ok := numeroDato(y); ok {
			negativos, ceros = negativos+btoi(n < 0), ceros+btoi(n == 0)
			for _, k := range numeros {
				if k > 2 && n == k {
					poner("justo"+fuente(k), "hay un "+fuente(k)+" justo")
				}
			}
		}
	}
	switch {
	case len(distintos) == 1:
		poner("iguales", "son todos iguales")
	case len(distintos) < len(v):
		poner("repetidos", "hay repetidos")
	}
	if len(distintos) > 1 && len(v) > 2 {
		if sube {
			poner("ordenados", "ya venían de menor a mayor")
		} else if baja {
			poner("alrevés", "venían de mayor a menor")
		}
	}
	if negativos == len(v) {
		poner("negativos", "son todos negativos")
	} else if negativos > 0 {
		poner("mezcla", "hay negativos y positivos")
	}
	if ceros > 0 {
		poner("ceros", "hay un cero")
	}
	return r
}

// renglon escribe un caso como lo haría el profe.
func (c *Caso) renglon(e *Ejercicio, datos []any) string {
	var partes []string
	switch d := c.Devuelve.(type) {
	case nil:
	default:
		partes = append(partes, fuente(d))
	}
	if fn := e.funcion(c.Funcion); fn != nil {
		for i, p := range fn.Parametros {
			v, ok := c.Modifica[p.Nombre]
			if !ok {
				continue
			}
			if l, esLista := v.([]any); esLista && (p.Tipo == Salida || p.Tipo == SalidaDecimal) && len(l) == 1 {
				v = l[0]
			} else if m, esMatriz := c.Args[i].([]any); esLista && esMatriz && (p.Tipo == Matriz || p.Tipo == MatrizDecimal) {
				filas := []any{}
				l = aplanar(l)
				for _, f := range m {
					n := largoDe(f)
					filas = append(filas, any(l[:n:n]))
					l = l[n:]
				}
				v = filas
			}
			partes = append(partes, p.Nombre+": "+fuente(v))
		}
	}
	antes := len(partes)
	for _, ctl := range c.Controles {
		partes = append(partes, ctl.fuente())
	}
	partes = append(partes, strings.Fields(renglonDe(aCualquiera(c.Numeros)))...)
	for i := range partes {
		partes[i] = strings.TrimSuffix(partes[i], ",")
	}
	for _, t := range c.Textos {
		partes = append(partes, Mostrar(t))
	}
	for _, t := range c.Exactos {
		partes = append(partes, "igual "+Mostrar(t))
	}
	for _, t := range c.Prohibidos {
		partes = append(partes, "no "+Mostrar(t))
	}
	if c.Exacta != "" {
		partes = append(partes, "exacta "+Mostrar(c.Exacta))
	}
	if c.Funcion != "" && len(partes) > antes { // lo que imprime la función
		partes[antes] = "muestra " + partes[antes]
	}
	return renglonDe(datos) + " => " + strings.Join(partes, ", ")
}

// elegirCasos junta los casos de e con cientos de datos inventados y devuelve los renglones de los
// mejores. ya es cuántos había escrito el profe: esos no se tocan.
func (x *proponente) elegirCasos(e *Ejercicio, ya int) ([]string, error) {
	type opcion struct {
		renglon string
		rasgos  []rasgo
		deMano  bool // salió de las primeras pruebas, con datos fáciles de leer
	}
	var opciones []opcion
	vistos := map[string]bool{}
	varias := len(e.Funciones) > 1
	agregar := func(f *forma, c *Caso, deMano bool) {
		args, sueltos := c.Args, c.Args
		if c.Funcion == "" {
			args = make([]any, len(c.Datos))
			for i, v := range c.Datos {
				args[i] = normal(v)
			}
			sueltos = args
			if f != nil && f.primero && len(args) > 0 {
				args = []any{args[1:]}
			} else if f != nil && f.cola != nil && len(args) > 0 {
				args = []any{args[:len(args)-1]}
			}
		}
		if fn := e.funcion(c.Funcion); fn != nil { // los de salida se escriben con un 0
			sueltos = slices.Clone(sueltos)
			for i, p := range fn.Parametros {
				if l, ok := sueltos[i].([]any); ok && (p.Tipo == Salida || p.Tipo == SalidaDecimal) && len(l) == 1 {
					sueltos[i] = l[0]
				}
			}
		}
		o := opcion{renglon: c.renglon(e, sueltos), deMano: deMano}
		if varias {
			datos, resto, _ := strings.Cut(o.renglon, " => ")
			o.renglon = c.Funcion + "(" + datos + ") => " + resto
		}
		if vistos[o.renglon] || len(o.renglon) > 700 {
			return
		}
		vistos[o.renglon] = true
		if f == nil {
			f = &forma{}
		}
		o.rasgos = x.rasgos(e, f, c, args)
		opciones = append(opciones, o)
	}
	r := &repasador{e: e, sabe: map[string]*Caso{}}
	m := &maestro{r: r}
	defer m.cerrar()
	err := r.empezar(m)
	if err != nil && !strings.Contains(err.Error(), errSinRepaso.Error()) {
		return nil, err
	}
	deForma := func(c *Caso) *forma {
		for _, f := range r.formas {
			if f.funcion == c.Funcion {
				return f
			}
		}
		return nil
	}
	hechos := map[string]bool{}
	for i := range e.Casos {
		c := &e.Casos[i]
		if c.Exige != "" {
			continue
		}
		agregar(deForma(c), c, true)
	}
	if ya > 0 { // los que ya escribió el profe no se proponen de nuevo, pero cuentan como hechos
		for _, o := range opciones {
			for _, y := range o.rasgos {
				hechos[y.clave] = true
			}
		}
		opciones = nil
	}
	if err != nil {
		x.avisar("Con estos casos el juez no va a poder inventar datos nuevos para el repaso, así que revisalos con más cuidado.")
	}
	for _, c := range r.base {
		agregar(deForma(c), c, false)
	}
	if len(opciones) == 0 {
		return nil, nil
	}

	quedan := max(casosPropuestos-ya, 4)
	if varias {
		quedan = max(quedan, min(3*len(r.formas), maxCasos-ya-4))
	}
	var elegidos []opcion
	for len(elegidos) < quedan && len(opciones) > 0 {
		mejor, vale := -1, 0.0
		for i, o := range opciones {
			v := 0.0
			for _, y := range o.rasgos {
				if !hechos[y.clave] {
					v += y.vale
				}
			}
			v -= min(1, float64(len(o.renglon))/300)
			if o.deMano {
				v += 0.4
				if len(elegidos) < 2 {
					v += 4 // los primeros son los que ve el alumno: que se entiendan
				}
			}
			if mejor < 0 || v > vale {
				mejor, vale = i, v
			}
		}
		if vale < 0.6 && len(elegidos) >= 6 || vale < -0.5 && len(elegidos) >= 3 {
			break
		}
		o := opciones[mejor]
		nota := ""
		for _, y := range o.rasgos {
			if !hechos[y.clave] && y.dice != "" && nota == "" {
				nota = y.dice
			}
			hechos[y.clave] = true
		}
		if ya+len(elegidos) >= 2 && nota != "" {
			o.renglon += " // " + nota
		}
		elegidos = append(elegidos, o)
		opciones = slices.Delete(opciones, mejor, mejor+1)
	}

	// La solución tiene que pasar sus propios casos, leídos como los va a leer el juez.
	b, comandos := x.b, x.comandos
	if b == nil {
		if err := m.abrir(); err != nil {
			return nil, err
		}
		b, comandos = m.b, m.comandos
	}
	var salen []string
	for _, o := range elegidos {
		c, err := e.leerCaso(o.renglon)
		if err != nil {
			continue
		}
		var rc ResultadoCaso
		if _, err := correrCaso(b, e, &c, x.sol.Lenguaje, x.sol.Codigo, comandos[c.Funcion], &rc); err != nil {
			return nil, err
		}
		if !rc.Paso {
			continue
		}
		if ya+len(salen) >= 2 {
			o.renglon = "* " + o.renglon
		}
		salen = append(salen, o.renglon)
	}
	return salen, nil
}
