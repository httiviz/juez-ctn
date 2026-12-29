package juez

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"maps"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Entrega struct {
	Lenguaje string // c o python
	Codigo   string
}

type Resultado struct {
	Compila bool            `json:"compila"`
	Errores []Aviso         `json:"errores,omitempty"` // de compilación
	Avisos  []Aviso         `json:"avisos,omitempty"`
	Casos   []ResultadoCaso `json:"casos,omitempty"`
	// Líneas que ninguna prueba hizo correr. Es para el profe: puede ser un control de más, o un error escondido.
	SinProbar []int `json:"sin_probar,omitempty"`
	Pasados   int   `json:"pasados"`
	Total     int   `json:"total"`
	// Lo que valen los casos que pasó, y todos juntos. En los resultados de antes no está.
	Gano float64 `json:"gano,omitempty"`
	Peso float64 `json:"peso,omitempty"`

	ficha *ficha
}

type ResultadoCaso struct {
	Texto    string  `json:"texto"`
	Oculto   bool    `json:"oculto,omitempty"`
	Paso     bool    `json:"paso"`
	Detalle  string  `json:"detalle,omitempty"` // por qué no pasó
	Pista    string  `json:"pista,omitempty"`   // qué revisar
	Nota     string  `json:"nota,omitempty"`    // qué prueba este caso
	Fija     bool    `json:"fija,omitempty"`    // Detalle no depende de los datos del caso
	Linea    int     `json:"linea,omitempty"`
	Puntos   []Punto `json:"puntos,omitempty"` // resultados revisados uno por uno
	Pasos    []Paso  `json:"pasos,omitempty"`  // la pantalla del programa
	Avisos   []Aviso `json:"avisos,omitempty"`
	Repaso   bool    `json:"repaso,omitempty"` // datos inventados por el juez
	Peso     float64 `json:"peso,omitempty"`   // cuánto vale al lado de los demás
	Milisegs int64   `json:"ms"`

	cpu int64
}

// MaxCodigo es el tamaño máximo de una entrega.
const MaxCodigo = 64 << 10

var (
	limCompilar = limites{CPU: 10, Reloj: 20, Archivo: 40 << 20, Tope: 512 << 10}
	limCorrer   = limites{CPU: 2, Reloj: 5, Archivo: 4 << 20, Tope: 256 << 10}
)

// cupo limita cuántas entregas se corrigen a la vez en esta máquina.
var cupo = make(chan struct{}, max(2, runtime.NumCPU()-2))

// Con dos casos cortados por tiempo no se corren los demás: un bucle infinito no puede frenar la cola.
const maxTiempos = 2

const seComioTodo = "usó demasiada memoria o demasiados procesos"

// Corregir corre la entrega contra todos los casos. El error es siempre una falla del juez:
// en ese caso hay que reintentar, no ponerle cero al alumno.
func Corregir(e *Ejercicio, ent Entrega) (r *Resultado, err error) {
	defer func() { // un error del juez no puede apagar el servidor en medio de un examen
		if x := recover(); x != nil {
			log.Printf("se cayó una corrección: %v\n%s", x, debug.Stack())
			r, err = nil, fmt.Errorf("error del juez: %v", x)
		}
	}()
	r = &Resultado{Total: e.Total(), Peso: e.Peso()}
	defer func() {
		if r != nil {
			r.pesar(e)
		}
	}()
	if !slices.Contains(e.Lenguajes, ent.Lenguaje) {
		r.Errores = []Aviso{{Texto: "este ejercicio no acepta entregas en " + ent.Lenguaje}}
		return r, nil
	}
	if len(ent.Codigo) > MaxCodigo {
		r.Errores = []Aviso{{Texto: "el archivo es demasiado grande"}}
		return r, nil
	}
	if ent.Lenguaje == "respuesta" {
		corregirRespuesta(e, ent.Codigo, r)
		return r, nil
	}
	ent.Codigo = normalizar(ent.Codigo)
	cupo <- struct{}{}
	defer func() { <-cupo }()
	b, comandos, err := abrirCon(e, ent, r)
	defer func() {
		if b != nil {
			b.cerrar()
		}
	}()
	if err != nil || len(r.Errores) > 0 {
		return r, err
	}
	r.Compila = true

	tiempos := 0
	// Primero los visibles: así un programa no puede anotar lo que vio en un caso oculto y
	// mostrarlo después en uno que el alumno sí ve.
	orden := make([]int, len(e.Casos))
	for i := range orden {
		orden[i] = i
	}
	slices.SortStableFunc(orden, func(a, b int) int {
		return cmp.Compare(btoi(e.Casos[a].Oculto), btoi(e.Casos[b].Oculto))
	})
	r.Casos = make([]ResultadoCaso, len(e.Casos))
	for _, i := range orden {
		c := &e.Casos[i]
		rc := ResultadoCaso{Texto: c.Texto, Oculto: c.Oculto, Nota: c.Nota}
		cmd := comandos[c.Funcion]
		switch {
		case c.Exige != "":
			rc.Fija = true
			rc.Paso, rc.Detalle = cumple(e, c.Exige, r.ficha, ent.Codigo)
		case cmd.falta != nil:
			rc.Detalle, rc.Linea, rc.Pista, rc.Fija = cmd.falta.Texto, cmd.falta.Linea, cmd.falta.Ayuda, true
		case tiempos >= maxTiempos:
			rc.Detalle = "no se corrió: los anteriores tardaron demasiado"
		default:
			seCorto, err := correrCaso(b, e, c, ent.Lenguaje, ent.Codigo, cmd, &rc)
			// Si se cortó el contenedor entero, puede haber sido la entrega o una falla pasajera de
			// la máquina. Se prueba de nuevo en otro: solo si vuelve a pasar es culpa del programa.
			for vez := 0; errors.Is(err, errCajaRota); vez++ {
				log.Printf("se cortó un contenedor: %s", recortar(string(b.errores.bytes()), 300))
				b.cerrar()
				if vez > 0 && tiempos+1 >= maxTiempos { // no se corre nada más: no hace falta otro contenedor
					rc.Detalle, seCorto, err = seComioTodo, true, nil
					break
				}
				var otra Resultado
				if b, comandos, err = abrirCon(e, ent, &otra); err != nil {
					return nil, err
				}
				if len(otra.Errores) > 0 {
					return nil, fmt.Errorf("compiló una vez y la otra no: %s", otra.Errores[0].Texto)
				}
				cmd = comandos[c.Funcion]
				rc = ResultadoCaso{Texto: c.Texto, Oculto: c.Oculto, Nota: c.Nota}
				if vez > 0 {
					rc.Detalle, seCorto = seComioTodo, true
					break
				}
				seCorto, err = correrCaso(b, e, c, ent.Lenguaje, ent.Codigo, cmd, &rc)
			}
			if err != nil {
				return nil, err
			}
			if seCorto {
				tiempos++
			}
		}
		if rc.Paso {
			r.Pasados++
		}
		r.Casos[i] = rc
	}
	if r.Total == len(e.Casos) {
		return r, nil
	}
	rc := ResultadoCaso{Texto: "Repaso con datos nuevos", Oculto: true, Repaso: true, Detalle: "no se corrió: primero tienen que pasar los demás casos"}
	pasan := true
	for i, c := range e.Casos {
		pasan = pasan && (c.Exige != "" || r.Casos[i].Paso)
	}
	if pasan {
		if rc, r.SinProbar, err = repasar(b, e, ent, comandos); err != nil {
			return nil, err
		}
	}
	r.Pasados += btoi(rc.Paso)
	r.Casos = append(r.Casos, rc)
	return r, nil
}

// pesar anota lo que vale cada caso y suma los que pasaron.
func (r *Resultado) pesar(e *Ejercicio) {
	for i := range r.Casos {
		c := &r.Casos[i]
		if c.Peso = e.PesoRepaso; i < len(e.Casos) {
			c.Peso = e.Casos[i].Peso
		}
		if c.Paso {
			r.Gano += c.Peso
		}
	}
}

// Parte es qué parte del puntaje se ganó, de 0 a 1.
func (r *Resultado) Parte() float64 { return Parte(r.Gano, r.Peso, r.Pasados, r.Total) }

// Parte usa lo que vale cada caso, y si no está anotado los cuenta a todos iguales.
func Parte(gano, peso float64, pasados, total int) float64 {
	switch {
	case total == 0:
		return 0
	case pasados == total: // que un redondeo no le saque nada a quien pasó todo
		return 1
	case peso > 0:
		return gano / peso
	}
	return float64(pasados) / float64(total)
}

// abrirCon abre un contenedor y deja listos los programas de la entrega. Una falla sola puede ser
// de la máquina, así que se prueba en otro: si vuelve a cortarse al compilar, es por el código.
func abrirCon(e *Ejercicio, ent Entrega, r *Resultado) (*caja, map[string]comando, error) {
	preparar := prepararC
	if ent.Lenguaje == "python" {
		preparar = prepararPython
	}
	for vez := 0; ; vez++ {
		b, err := abrirCaja()
		if err != nil {
			if vez > 0 {
				return nil, nil, err
			}
			log.Print("se prueba con otro contenedor: ", err)
			time.Sleep(300 * time.Millisecond)
			continue
		}
		*r = Resultado{Total: r.Total, Peso: r.Peso}
		comandos, err := preparar(b, e, ent, r)
		if err == nil {
			return b, comandos, nil
		}
		b.cerrar()
		if !errors.Is(err, errCajaRota) {
			return nil, nil, err
		}
		if vez > 0 {
			r.Errores = []Aviso{{Texto: pesada}}
			return nil, nil, nil
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func funcionesUsadas(e *Ejercicio) []string {
	var r []string
	for _, c := range e.Casos {
		if c.Exige == "" && !slices.Contains(r, c.Funcion) {
			r = append(r, c.Funcion)
		}
	}
	return r
}

func prepararPython(b *caja, e *Ejercicio, ent Entrega, r *Resultado) (map[string]comando, error) {
	revisar := `compile(open("/e/p/entrega.py", encoding="utf-8", errors="replace").read(), "/e/p/entrega.py", "exec")`
	archivos := map[string]string{"p/entrega.py": ent.Codigo, "p/arnes.py": arnesPython, "p/dialogo.py": dialogoPython, "p/ficha.py": fichaPython}
	c, err := b.pedir(pedido{Archivos: archivos, Args: []string{python, "-I", "-B", "-c", revisar}, Alumno: true, limites: limCorrer})
	if err != nil {
		return nil, err
	}
	if c.Codigo != 0 {
		a, ok := leerPython(string(c.Errores))
		if !ok {
			a.Texto = "Python no pudo leer el archivo"
		}
		r.Errores = []Aviso{a}
		return nil, nil
	}
	if slices.ContainsFunc(e.Casos, func(c Caso) bool { return c.Exige != "" }) {
		if c, err = b.pedir(pedido{Args: []string{python, "-I", "-B", "/e/p/ficha.py"}, Alumno: true, limites: limCorrer}); err != nil {
			return nil, err
		}
		r.ficha = leerFicha(c.Salida)
	}
	comandos, corrio := map[string]comando{}, map[[2]int]bool{}
	for _, nombre := range funcionesUsadas(e) {
		archivo := "/e/p/dialogo.py"
		if nombre != "" {
			archivo = "/e/p/arnes.py"
		}
		comandos[nombre] = comando{args: []string{python, "-I", "-B", "-u", archivo}, corrio: corrio}
	}
	return comandos, nil
}

// vuelta es lo que pasó al correr un programa con unos datos.
type vuelta struct {
	falla    *Aviso // por qué no hay resultado para comparar
	fija     bool   // el mensaje de la falla no depende de los datos
	seCorto  bool
	avisos   []Aviso
	dudoso   bool // hizo cuentas que no entran en su tipo
	d        dialogo
	archivos map[string]string // los que dejó escritos
	devuelve any               // función
	params   []any
	ms, cpu  int64
}

// opcionesASan: con los mismos datos, un error de memoria tiene que dar siempre lo mismo.
const opcionesASan = "exitcode=99:color=never:quarantine_size_mb=8:allocator_may_return_null=1:print_legend=0:handle_abort=1:handle_sigill=1:" +
	"allow_user_segv_handler=0:malloc_fill_byte=254:max_malloc_fill_size=1048576:detect_stack_use_after_return=1:detect_leaks="

// armarPedido prepara la corrida de un caso.
func armarPedido(e *Ejercicio, c *Caso, lenguaje string, cmd comando) pedido {
	f := e.funcion(c.Funcion)
	datos := []byte{}
	p := pedido{Args: cmd.args, Alumno: true, limites: limCorrer, Datos: &datos, Entorno: map[string]string{
		"ASAN_OPTIONS": opcionesASan + strconv.Itoa(btoi(e.Fugas)), "UBSAN_OPTIONS": "color=never",
		"LOCPATH": "/nada"}} // que setlocale no cambie el punto de los decimales por una coma
	p.Vigila, p.Entrada = f == nil || c.Entrada != "", []byte(c.Entrada)
	switch {
	case f == nil:
		p.Args = slices.Concat(cmd.args, c.Argumentos)
		p.Tmp = c.Archivos
		for nombre := range c.Deja {
			p.Trae = append(p.Trae, nombre)
		}
	case lenguaje == "python":
		datos = entradaPython(c)
	default:
		datos = append([]byte(strconv.Itoa(cmd.numero)+"\n"), entradaC(f, c)...)
	}
	if cmd.rapido != nil && len(p.Entrada)+len(datos) > casoGrande {
		p.Args = slices.Concat(cmd.rapido, c.Argumentos)
	}
	p.Fugas = e.Fugas
	return p
}

func ejecutar(b *caja, e *Ejercicio, c *Caso, lenguaje string, cmd comando) (v vuelta, err error) {
	f := e.funcion(c.Funcion)
	res, err := b.pedir(armarPedido(e, c, lenguaje, cmd))
	if err != nil {
		return v, err
	}
	textoErr, canal := string(res.Errores), string(res.Canal)
	if res.Motivo == "arranque" || strings.HasPrefix(textoErr, "CAPATAZ:") {
		log.Printf("no arrancó un programa: %s", recortar(textoErr, 300))
		return v, errCajaRota
	}
	v.ms, v.cpu, v.archivos = res.Ms, res.Cpu, res.Archivos
	v.d = leerDialogo(res, c.Entrada)
	falla := func(a Aviso) (vuelta, error) { v.falla = &a; return v, nil }
	var graves []Aviso
	if lenguaje == "c" {
		graves, v.avisos = leerUBSan(textoErr)
		v.dudoso = len(v.avisos) > 0
		sueltos, abiertos := leerCanal(canal, cmd.sinReturn)
		graves, v.avisos = append(graves, abiertos...), append(v.avisos, sueltos...)
	}
	sinFin := "Hay un ciclo que no termina: fijate que la variable de la condición cambie en cada vuelta."
	switch res.Motivo {
	case "tiempo":
		v.seCorto = true
		if v.d.pidioMas {
			sinFin = "Tu programa siguió pidiendo datos cuando ya no había más, y no terminó. Fijate cuántas veces lee y con qué condición corta el ciclo."
		}
		return falla(Aviso{Texto: "tardó demasiado y se cortó", Ayuda: sinFin})
	case "memoria":
		return falla(Aviso{Texto: "usó demasiada memoria", Ayuda: "Puede ser un ciclo que pide memoria sin parar, o un vector demasiado grande."})
	case "salida":
		v.seCorto = true
		return falla(Aviso{Texto: "imprimió demasiado y se cortó", Ayuda: sinFin})
	}
	if lenguaje == "python" {
		for _, x := range lineasPython(canal) {
			cmd.corrio[x] = true
		}
		if res.Codigo == 97 && strings.Contains(textoErr, "JUEZ:") {
			v.fija = true
			return falla(Aviso{Texto: "no encontré la función " + c.Funcion})
		}
		if a, ok := leerPython(textoErr); ok && res.Codigo != 0 {
			return falla(a)
		}
	} else {
		if m := reAssert.FindStringSubmatch(textoErr); m != nil {
			n, _ := strconv.Atoi(m[1])
			return falla(Aviso{Linea: n, Texto: "no se cumplió assert(" + m[2] + ")", Ayuda: "El programa se corta ahí a propósito: esa condición tenía que ser verdadera."})
		}
		if len(graves) > 0 {
			return falla(graves[0])
		}
		if a, ok := leerASan(textoErr); ok {
			return falla(a)
		}
	}
	if res.Codigo < 0 {
		return falla(porSenal(-res.Codigo))
	}
	if f == nil {
		return v, nil
	}
	ok := false
	if lenguaje == "python" {
		v.devuelve, v.params, ok = leerResultadoPython(canal)
	} else {
		v.devuelve, v.params, ok = leerResultado(f, canal)
	}
	if !ok || len(v.params) != len(f.Parametros) {
		return falla(Aviso{Texto: "el programa terminó antes de que la función devolviera su resultado",
			Ayuda: "La función cortó todo con exit(). Para devolver un resultado se usa return."})
	}
	return v, nil
}

// casoGrande es desde cuántos bytes de datos se usa el programa sin controles, con «modo: rapido».
const casoGrande = 4000

func correrCaso(b *caja, e *Ejercicio, c *Caso, lenguaje, codigo string, cmd comando, rc *ResultadoCaso) (seCorto bool, err error) {
	v, err := ejecutar(b, e, c, lenguaje, cmd)
	if err != nil {
		return false, err
	}
	f := e.funcion(c.Funcion)
	rc.Milisegs, rc.cpu, rc.Avisos = v.ms, v.cpu, v.avisos
	if f == nil || v.d.todo() != "" { // de una función se muestra lo que haya impreso
		rc.Pasos = v.d.paraMostrar()
	}
	if a := v.falla; a != nil {
		rc.Detalle, rc.Linea, rc.Pista, rc.Fija = a.Texto, a.Linea, a.Ayuda, v.fija
		return v.seCorto, nil
	}
	if f == nil || c.pideSalida() {
		rc.Puntos = append(revisarPrograma(c, v.d), revisarArchivos(c, v.archivos)...)
		rc.resumir(v.d, codigo)
		if f == nil || !rc.Paso {
			return false, nil
		}
	}
	devuelve, params := v.devuelve, v.params
	var mal []string
	if c.Devuelve != nil && !iguales(c.Devuelve, devuelve) {
		mal = append(mal, "esperaba "+Mostrar(c.Devuelve)+", dio "+Mostrar(devuelve))
		rc.Pista = pistaValor(c.Devuelve, devuelve, nil)
	}
	for i, p := range f.Parametros {
		espera, hay := c.Modifica[p.Nombre]
		if lenguaje == "c" && p.escalar() {
			continue
		}
		dio := params[i]
		if !hay { // no se pidió: no está mal, pero conviene saberlo
			if entro := c.Args[i]; lenguaje == "c" && cambio(p, entro, dio) {
				rc.Avisos = append(rc.Avisos, Aviso{Texto: "la función cambió " + p.Nombre + ", y el ejercicio no lo pide", Ayuda: "En C un vector no se copia al pasarlo: si lo cambiás adentro, cambia también afuera."})
			}
			continue
		}
		if lenguaje == "c" && p.enLista() {
			if espera = aplanar(espera); espera.([]any) == nil {
				espera = []any{}
			}
		}
		if l, ok := dio.([]any); ok {
			if n := len(espera.([]any)); lenguaje == "c" && len(l) > n { // en C sobran lugares al final
				dio = l[:n]
			}
		}
		if !iguales(espera, dio) {
			if l, ok := espera.([]any); ok && len(l) == 1 && (p.Tipo == Salida || p.Tipo == SalidaDecimal || p.Tipo == SalidaRegistro) {
				espera = l[0]
				if d, ok := dio.([]any); ok && len(d) == 1 {
					dio = d[0]
				}
			}
			if rc.Pista == "" {
				entro := c.Args[i]
				if lenguaje == "c" && p.enLista() {
					entro = aplanar(entro)
				}
				rc.Pista = pistaValor(espera, dio, entro)
			}
			quedo := " tenía que quedar " + Mostrar(espera) + ", quedó " + Mostrar(dio)
			if p.Tipo == Matriz || p.Tipo == MatrizDecimal {
				quedo = " no quedó como tenía que quedar"
			}
			mal = append(mal, p.Nombre+quedo+p.dondeDifiere(espera, dio, c.Args[i]))
		}
	}
	rc.Detalle = recortar(strings.Join(mal, "; "), 600)
	rc.Paso = len(mal) == 0
	return false, nil
}

// dondeDifiere señala el primer lugar distinto de un vector largo o de una matriz.
func (p Parametro) dondeDifiere(espera, dio, entro any) string {
	e, _ := espera.([]any)
	d, _ := dio.([]any)
	if p.Tipo == Matriz || p.Tipo == MatrizDecimal {
		columnas := 0
		if filas, _ := entro.([]any); len(filas) > 0 {
			f, _ := filas[0].([]any)
			columnas = len(f)
		}
		// En C los valores vienen uno detrás del otro; en Python, por filas.
		if e, d = aplanar(espera), aplanar(dio); columnas == 0 || len(e) < 4 || len(e) != len(d) {
			return ""
		}
		for i := range e {
			if !iguales(e[i], d[i]) {
				return primeroDistinto(fmt.Sprintf("%s[%d][%d]", p.Nombre, i/columnas, i%columnas), e[i], d[i])
			}
		}
		return ""
	}
	if len(e) < 4 || len(e) != len(d) {
		return ""
	}
	for i := range e {
		if !iguales(e[i], d[i]) {
			return primeroDistinto(fmt.Sprintf("%s[%d]", p.Nombre, i), e[i], d[i])
		}
	}
	return ""
}

func primeroDistinto(donde string, espera, dio any) string {
	return fmt.Sprintf(". Lo primero distinto: en %s tenía que haber %s y hay %s", donde, Mostrar(espera), Mostrar(dio))
}

// resumir arma la explicación de un caso de programa entero a partir de lo revisado.
func (rc *ResultadoCaso) resumir(d dialogo, codigo string) {
	rc.Paso = !slices.ContainsFunc(rc.Puntos, func(p Punto) bool { return !p.Paso })
	if rc.Paso {
		return
	}
	var mal []string
	for _, p := range rc.Puntos {
		if !p.Paso {
			mal = append(mal, p.Nombre)
		}
	}
	rc.Detalle = "está mal: " + strings.Join(mal, ", ")
	nada := !slices.ContainsFunc(d.pasos, func(p Paso) bool { return strings.TrimSpace(p.Sale) != "" })
	switch {
	case nada:
		rc.Detalle = "el programa no mostró nada"
	case d.sinLeer > 0:
		rc.Pista = fmt.Sprintf("Tu programa terminó sin leer %d de los datos que se escribieron. Fijate cuántas veces lee.", d.sinLeer)
		if strings.Contains(codigo, "scanf") && strings.Contains(codigo, "gets") {
			rc.Pista = "Tu programa se saltó una lectura. Después de un scanf queda un Enter sin leer y el fgets que sigue se lo come: poné getchar(); entre los dos."
		}
	case d.pidioMas && !reHastaElFinal.MatchString(codigo):
		rc.Pista = "Tu programa siguió pidiendo datos cuando ya no había más. Fijate cuántas veces lee."
	}
}

// corregirRespuesta corrige una respuesta escrita, sin correr nada.
func corregirRespuesta(e *Ejercicio, texto string, r *Resultado) {
	texto = strings.Trim(strings.TrimSpace(texto), `"'`)
	r.Compila = true
	for i := range e.Casos {
		c := &e.Casos[i]
		rc := ResultadoCaso{Texto: "Tu respuesta", Oculto: c.Oculto, Nota: c.Nota, Paso: true}
		for _, x := range c.Exactos {
			if texto == x {
				continue
			}
			rc.Paso, rc.Detalle = false, "no es exactamente eso"
			switch {
			case slices.Equal(valores(numerosDe(texto, false)), valores(numerosDe(x, false))) && len(numerosDe(x, false)) > 0:
				rc.Pista = "Los números están bien. Fijate qué hay entre ellos en el printf: la salida exacta incluye los espacios."
			case sinEspacios(strings.ToLower(texto)) == sinEspacios(strings.ToLower(x)):
				rc.Pista = "Casi: cambian los espacios o las mayúsculas."
			}
		}
		if rc.Paso && len(c.Controles)+len(c.Numeros)+len(c.Textos)+len(c.Prohibidos) > 0 {
			rc.Puntos = revisarPrograma(c, dialogo{pasos: []Paso{{Sale: texto}}})
			rc.resumir(dialogo{pasos: []Paso{{Sale: texto}}}, "")
		}
		if rc.Paso {
			r.Pasados++
		}
		r.Casos = append(r.Casos, rc)
	}
}

// reHastaElFinal reconoce al que lee a propósito hasta que no haya más datos.
var reHastaElFinal = regexp.MustCompile(`EOF|while\s*\(\s*!?\s*(?:scanf|fgets|getline|read|gets)|feof|for\s+\w+\s+in\s+sys\.stdin|EOFError`)

// cambio dice si un vector o un texto quedó distinto de como entró.
func cambio(p Parametro, entro, dio any) bool {
	if p.enLista() {
		entro = aplanar(entro)
	}
	if l, ok := dio.([]any); ok {
		e, _ := entro.([]any)
		if len(e) == 0 || len(l) < len(e) {
			return false
		}
		return !iguales(any(e), any(l[:len(e)]))
	}
	return !iguales(entro, dio)
}

// revisarArchivos compara los archivos que tenía que dejar el programa, sin mirar los espacios
// del final de cada renglón.
func revisarArchivos(c *Caso, hay map[string]string) []Punto {
	plano := func(s string) string {
		l := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
		for i := range l {
			l[i] = strings.TrimRight(l[i], " \t")
		}
		return strings.TrimRight(strings.Join(l, "\n"), "\n")
	}
	var r []Punto
	for _, nombre := range slices.Sorted(maps.Keys(c.Deja)) {
		p := Punto{Nombre: "archivo " + nombre, Espera: recortar(c.Deja[nombre], 500)}
		if dio, esta := hay[nombre]; !esta {
			p.Pista = "El programa no dejó ningún archivo con ese nombre. Fijate el modo de fopen (\"w\") y el fclose."
		} else if p.Paso = plano(dio) == plano(c.Deja[nombre]); !p.Paso {
			p.Dio, p.Pista = recortar(dio, 500), "El archivo está, pero adentro no dice eso."
			if dio == "" {
				p.Pista = "El archivo quedó vacío: ¿falta el fclose o el fprintf?"
			}
		}
		r = append(r, p)
	}
	return r
}
