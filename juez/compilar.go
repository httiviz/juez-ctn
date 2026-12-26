package juez

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Compilar va por partes. Primero la entrega sola, así un error suyo nunca se confunde con uno del
// juez. Después se le pregunta al compilador qué funciones tiene, se arma el arnés para esas, y
// recién al final se junta todo.

//go:embed apoyo
var apoyo embed.FS

func archivoDeApoyo(nombre string) string {
	b, err := apoyo.ReadFile("apoyo/" + nombre)
	if err != nil {
		panic(err)
	}
	return string(b)
}

const (
	gcc    = "/usr/bin/gcc"
	python = "/usr/bin/python3"

	sanitizadores = "-fsanitize=address,undefined"
	banderasC     = "-g -fno-var-tracking -fno-omit-frame-pointer -fno-optimize-sibling-calls " +
		// Las variables sin inicializar arrancan siempre con el mismo valor absurdo: así el error
		// aparece todas las veces, y no solo cuando la memoria venía sucia.
		"-ftrivial-auto-var-init=pattern " +
		// Que gcc no borre un malloc y un free que «no hacen falta»: ahí puede estar el error.
		"-fno-tree-dse -fno-tree-dce -fno-builtin-malloc -fno-builtin-calloc -fno-builtin-realloc -fno-builtin-free " +
		"-Wall -Wextra -Wno-unused-parameter -Wno-unused-function -Wno-sign-compare -Wno-unknown-pragmas " +
		// Estos dos eran avisos hasta gcc 13, y el programa puede andar bien.
		"-Wno-error=implicit-int -Wno-error=incompatible-pointer-types " +
		"-fmax-errors=10 -fdiagnostics-format=json -isystem /e/f/windows"
	banderasAula   = "-O1 " + sanitizadores
	banderasRapido = "-O2 -DNDEBUG"
)

type comando struct {
	args   []string
	rapido []string // el mismo programa sin controles, para los casos grandes de «modo: rapido»
	falta  *Aviso   // por qué no se puede correr
	numero int      // cuál de las funciones del arnés

	sinReturn map[int]finalAbierto // por renglón
	corrio    map[[2]int]bool      // Python: líneas que ya corrieron

	contar func() ([]string, error) // compila otra vez, para saber qué líneas corren
}

// finalAbierto es una función que puede llegar al final sin hacer return.
type finalAbierto struct {
	nombre string
	grave  bool // alguien usa lo que devuelve
}

// taller lleva una compilación.
type taller struct {
	b   *caja
	e   *Ejercicio
	std string
}

func (t *taller) correr(guion string, archivos map[string]string) (corrida, error) {
	con := map[string]string{}
	for nombre, contenido := range archivos {
		con["f/"+nombre] = contenido
	}
	return t.b.pedir(pedido{Archivos: con, Args: []string{"/bin/sh", "-c", guion}, limites: limCompilar,
		Entorno: map[string]string{"TMPDIR": "/e/b"}})
}

// entrega compila solo el código del alumno.
func (t *taller) entrega(codigo, banderas, objeto string) ([]diagnostico, corrida, error) {
	c, err := t.b.pedir(pedido{Archivos: map[string]string{"f/entrega.c": codigo}, limites: limCompilar,
		Args:    append(append([]string{gcc, "-std=" + t.std}, strings.Fields(banderas+" "+banderasC)...), "-c", "entrega.c", "-o", programas+objeto),
		Entorno: map[string]string{"LC_ALL": "es_ES.UTF-8", "TMPDIR": "/e/b"}})
	if err != nil {
		return nil, c, err
	}
	return leerDiagnosticos(c.Errores), c, nil
}

// Palabras que recién existen en C23. Si el código las usa y no compila, se prueba así.
var reC23 = regexp.MustCompile(`\b(?:bool|true|false|nullptr|constexpr|typeof|static_assert|thread_local|auto)\b`)

const pesada = "compilar este código tarda o pesa demasiado"

// prepararC deja listos los programas para correr, uno por cada función que se prueba. Si algo no
// compila, queda en r.Errores. gcc también corre encerrado: el código puede atacarlo.
func prepararC(b *caja, e *Ejercicio, ent Entrega, r *Resultado) (map[string]comando, error) {
	return (&taller{b: b, e: e, std: "gnu17"}).preparar(ent.Codigo, r)
}

func (t *taller) preparar(codigo string, r *Resultado) (map[string]comando, error) {
	errores, avisos := revisarFuente(codigo, t.e.Estricto)
	if len(errores) > 0 {
		r.Errores = errores
		return nil, nil
	}
	if err := t.dejarApoyo(); err != nil {
		return nil, err
	}
	ds, c, err := t.entrega(codigo, banderasAula, "entrega.o")
	if err != nil {
		return nil, err
	}
	if c.Codigo != 0 && c.Motivo == "" && reC23.MatchString(limpiarC(codigo)) {
		t.std = "gnu23"
		otros, d, err := t.entrega(codigo, banderasAula, "entrega.o")
		if err != nil {
			return nil, err
		}
		if d.Codigo == 0 {
			ds, c = otros, d
		} else {
			t.std = "gnu17"
		}
	}
	mal, ojo := separar(ds, codigo)
	for _, a := range append(avisos, ojo...) {
		if !slices.Contains(r.Avisos, a) && len(r.Avisos) < 6 {
			r.Avisos = append(r.Avisos, a)
		}
	}
	switch {
	case c.Motivo != "":
		r.Errores = []Aviso{{Texto: pesada}}
	case len(mal) > 0:
		r.Errores = mal
	case c.Codigo != 0:
		r.Errores = []Aviso{{Texto: "no se pudo compilar", Ayuda: "Puede ser un vector global gigante, o algo demasiado enredado. Probá sacando partes hasta encontrar cuál es."}}
	}
	if len(r.Errores) > 0 {
		return nil, nil
	}

	var abiertos []diagnostico
	for _, d := range ds {
		if d.Opcion == "-Wreturn-type" && d.linea() > 0 {
			abiertos = append(abiertos, d)
		}
	}
	var fi *ficha
	exige := slices.ContainsFunc(t.e.Casos, func(c Caso) bool { return c.Exige != "" })
	if len(t.e.Funciones) > 0 || exige || len(abiertos) > 0 {
		c, err := t.correr(python+" -I -S -B ficha.py -std="+t.std, nil)
		if err != nil {
			return nil, err
		}
		if fi = leerFicha(c.Salida); fi == nil {
			r.Errores = []Aviso{{Texto: pesada}}
			return nil, nil
		}
	}
	r.ficha = fi
	var finales map[int]finalAbierto
	if len(abiertos) > 0 {
		if finales, err = t.cerrarFinales(codigo, abiertos, fi); err != nil {
			return nil, err
		}
	}
	return t.enlazar(codigo, fi, finales, r)
}

// dejarApoyo copia los archivos fijos que hacen falta para compilar.
func (t *taller) dejarApoyo() error {
	_, err := t.b.pedir(pedido{Archivos: map[string]string{
		"f/ficha.py": fichaC, "f/base.c": archivoDeApoyo("base.c"),
		"f/windows/conio.h": archivoDeApoyo("windows/conio.h"), "f/windows/windows.h": archivoDeApoyo("windows/windows.h")}})
	return err
}

// cerrarFinales vuelve a compilar con una marca en las funciones que pueden terminar sin return.
// En C eso no avisa: devuelve lo que haya quedado en el procesador, y a veces parece que anda.
func (t *taller) cerrarFinales(codigo string, ds []diagnostico, fi *ficha) (map[int]finalAbierto, error) {
	limpio := limpiarC(codigo)
	finales := map[int]finalAbierto{}
	slices.SortFunc(ds, func(a, b diagnostico) int { return b.linea() - a.linea() })
	nuevo := codigo
	for _, d := range ds {
		i := posicion(codigo, d.linea(), d.columna())
		if i < 0 || codigo[i] != '}' {
			continue
		}
		var f *funcionReal
		for j := range fi.Funciones {
			if x := &fi.Funciones[j]; x.Linea <= d.linea() && (f == nil || x.Linea > f.Linea) {
				f = x
			}
		}
		if f == nil || f.Nombre == "main" {
			continue
		}
		var valor string
		switch f.Vuelve.K {
		case "int", "char", "bool":
			valor = "0xFEFEFEFEFEFEFEFEULL"
		case "dec":
			valor = "-1e31"
		case "ptr":
			valor = "(void *)-258"
		default:
			continue
		}
		nuevo = nuevo[:i] + fmt.Sprintf("{ extern void __juez_sin_return(int); __juez_sin_return(%d); return %s; }", d.linea(), valor) + nuevo[i:]
		finales[d.linea()] = finalAbierto{f.Nombre, t.e.funcion(f.Nombre) != nil || seUsaElValor(limpio, f.Nombre)}
	}
	if len(finales) == 0 {
		return nil, nil
	}
	_, c, err := t.entrega(nuevo, banderasAula+" -w", "entrega.o")
	if err != nil {
		return nil, err
	}
	if c.Codigo != 0 { // un #define raro: se sigue con el código como estaba
		finales = nil
		_, _, err = t.entrega(codigo, banderasAula, "entrega.o")
	}
	return finales, err
}

func posicion(s string, linea, columna int) int {
	i := 0
	for ; linea > 1; linea-- {
		j := strings.IndexByte(s[i:], '\n')
		if j < 0 {
			return -1
		}
		i += j + 1
	}
	if i += columna - 1; i < 0 || i >= len(s) {
		return -1
	}
	return i
}

// enlazar junta la entrega con el código del juez.
func (t *taller) enlazar(codigo string, fi *ficha, finales map[int]finalAbierto, r *Resultado) (map[string]comando, error) {
	comandos := map[string]comando{}
	var llamadas []llamada
	entero := false
	for _, nombre := range funcionesUsadas(t.e) {
		if nombre == "" {
			entero = true
			continue
		}
		f := t.e.funcion(nombre)
		if falta := revisarFirma(t.e, f, fi); falta != nil {
			comandos[nombre] = comando{falta: falta}
			continue
		}
		comandos[nombre] = comando{numero: len(llamadas), sinReturn: finales, args: []string{programas + "funciones"}}
		llamadas = append(llamadas, llamada{f, fi.funcion(nombre)})
	}
	if !entero && len(llamadas) == 0 {
		return comandos, nil
	}
	programa := "programa"
	if !entero {
		programa = "funciones"
	}
	archivos := map[string]string{"arnes.c": ""}
	if !entero {
		archivos["arnes.c"] = arnesC(t.e, llamadas)
	}
	c, err := t.correr(t.guion(sanitizadores, "entrega.o", programa, llamadas), archivos)
	if err != nil {
		return nil, err
	}
	if c.Codigo != 0 || c.Motivo != "" {
		r.Errores = leerEnlace(string(c.Errores), codigo, fi)
		return nil, nil
	}
	cmd := comando{args: []string{programas + programa}, sinReturn: finales}
	cmd.contar = func() ([]string, error) {
		_, c, err := t.entrega(codigo, "-O0 -w --coverage", "veces.o")
		if err == nil && c.Codigo == 0 {
			c, err = t.correr(t.guion("--coverage -Wl,-u,__gcov_dump", "veces.o", "veces", llamadas), nil)
		}
		if err != nil || c.Codigo != 0 {
			return nil, err
		}
		return []string{programas + "veces"}, nil
	}
	if t.e.Rapido {
		if _, c, err = t.entrega(codigo, banderasRapido, "rapido.o"); err == nil && c.Codigo == 0 {
			c, err = t.correr(t.guion("", "rapido.o", "rapido", llamadas), nil)
		}
		if err != nil {
			return nil, err
		}
		if c.Codigo == 0 {
			cmd.rapido = []string{programas + "rapido"}
		}
	}
	if entero {
		comandos[""] = cmd
	}
	for k, x := range comandos {
		x.rapido, x.contar = cmd.rapido, cmd.contar
		comandos[k] = x
	}
	return comandos, nil
}

// guion son los pasos para juntar un programa. A la entrega se le esconden todos los nombres menos
// el que hace falta: así no choca con los del juez ni con los que el juez usa de la biblioteca.
func (t *taller) guion(con, objeto, programa string, llamadas []llamada) string {
	visibles, fuentes, objetos := "-G main", "base.c", "/e/b/base.o"
	if len(llamadas) > 0 {
		visibles, fuentes, objetos = "--redefine-sym main=__juez_main_alumno", "base.c arnes.c", "/e/b/base.o /e/b/arnes.o"
		for i, l := range llamadas {
			visibles += fmt.Sprintf(" --redefine-sym %s=__juez_f%d -G __juez_f%d", l.f.Nombre, i, i)
		}
	}
	envolver, modo := " -Wl,--wrap=system,--wrap=fflush,--wrap=sleep,--wrap=usleep", ""
	if t.e.Estricto {
		envolver, modo = " -Wl,--wrap=system", " -DESTRICTO"
	}
	return "export LC_ALL=C; cd /e/b && " + gcc + modo + " -std=gnu17 -w -O0 -c " + strings.ReplaceAll(" "+fuentes, " ", " /e/f/") +
		" && /usr/bin/objcopy " + visibles + " " + objeto + " alumno.o && " +
		gcc + " " + con + " alumno.o " + objetos + envolver + " -lm -o " + programa
}

// ---- lo que contesta gcc ----

type diagnostico struct {
	Clase   string `json:"kind"`
	Mensaje string `json:"message"`
	Opcion  string `json:"option"`
	Lugares []struct {
		Punto struct {
			Archivo string `json:"file"`
			Linea   int    `json:"line"`
			Columna int    `json:"byte-column"`
		} `json:"caret"`
	} `json:"locations"`
}

// linea es 0 si el problema no está en el archivo del alumno.
func (d diagnostico) linea() int {
	if len(d.Lugares) == 0 || d.Lugares[0].Punto.Archivo != "entrega.c" {
		return 0
	}
	return d.Lugares[0].Punto.Linea
}

func (d diagnostico) columna() int { return d.Lugares[0].Punto.Columna }

func leerDiagnosticos(b []byte) []diagnostico {
	s := string(b)
	for i := strings.Index(s, "[{"); i >= 0; {
		var ds []diagnostico
		if json.NewDecoder(strings.NewReader(s[i:])).Decode(&ds) == nil {
			return ds
		}
		j := strings.Index(s[i+1:], "[{")
		if j < 0 {
			break
		}
		i += 1 + j
	}
	// Si algún día gcc deja de dar esta forma, queda el texto.
	var ds []diagnostico
	for _, m := range reGcc.FindAllStringSubmatch(s, -1) {
		d := diagnostico{Clase: map[bool]string{true: "error", false: "warning"}[strings.HasPrefix(m[2], "error")], Mensaje: reOpcion.ReplaceAllString(m[3], "")}
		d.Lugares = append(d.Lugares, struct {
			Punto struct {
				Archivo string `json:"file"`
				Linea   int    `json:"line"`
				Columna int    `json:"byte-column"`
			} `json:"caret"`
		}{})
		d.Lugares[0].Punto.Archivo = "entrega.c"
		d.Lugares[0].Punto.Linea, _ = strconv.Atoi(m[1])
		ds = append(ds, d)
	}
	return ds
}

// separar traduce los diagnósticos y aparta los errores de los avisos.
func separar(ds []diagnostico, codigo string) (errores, avisos []Aviso) {
	afuera := false
	vistos := map[Aviso]bool{}
	for _, d := range ds {
		esError := strings.Contains(d.Clase, "error")
		linea := d.linea()
		if linea == 0 {
			afuera = afuera || esError
			continue
		}
		a := traducir(linea, enCastellano(d.Mensaje))
		if strings.HasPrefix(a.Texto, "falta cerrar una llave") {
			if abre := llaveAbierta(codigo); abre > 0 {
				a.Texto = fmt.Sprintf("falta cerrar una llave }: la que se abre en la línea %d no se cierra", abre)
			}
		}
		if vistos[a] {
			continue
		}
		vistos[a] = true
		if esError {
			errores = append(errores, a)
		} else if d.Clase == "warning" {
			avisos = append(avisos, a)
		}
	}
	if len(errores) == 0 && afuera {
		errores = []Aviso{{Texto: "una biblioteca de C dejó de compilar por algo de tu código",
			Ayuda: "Suele ser un #define con el nombre de algo que ya existe en C, como int o printf. Cambiale el nombre, o ponelo debajo de los #include."}}
	}
	return errores, avisos
}

var (
	reSinDefinir = regexp.MustCompile(`(?:entrega\.c:(\d+):\S* )?undefined reference to [\x60'‘]([\w.]+)['’]`)
	reGigante    = regexp.MustCompile(`relocation truncated to fit|section .* will not fit|file truncated|No space left|too large`)
)

// leerEnlace explica por qué no se pudo juntar el programa.
func leerEnlace(texto, codigo string, fi *ficha) []Aviso {
	var r []Aviso
	vistos := map[string]bool{}
	for _, m := range reSinDefinir.FindAllStringSubmatch(texto, -1) {
		if vistos[m[2]] || strings.HasPrefix(m[2], "__") || len(r) >= 6 {
			continue
		}
		vistos[m[2]] = true
		if m[2] == "main" {
			return []Aviso{{Texto: "al programa le falta la función main", Ayuda: "Todo programa en C arranca en int main() { ... }"}}
		}
		linea, _ := strconv.Atoi(m[1])
		a := Aviso{Linea: linea, Texto: "usás la función " + m[2] + ", pero no está escrita", Ayuda: "Escribila completa, con sus llaves, o fijate si el nombre coincide."}
		if regexp.MustCompile(`\bextern\b[^;()]*\b` + regexp.QuoteMeta(m[2]) + `\b`).MatchString(limpiarC(codigo)) {
			a.Texto, a.Ayuda = "la variable "+m[2]+" es extern, pero no está en ningún lado", "Declarala sin la palabra extern."
		}
		r = append(r, a)
	}
	slices.SortStableFunc(r, func(a, b Aviso) int { return a.Linea - b.Linea })
	if len(r) > 0 {
		return r
	}
	if reGigante.MatchString(texto) {
		return []Aviso{{Texto: "el programa reserva demasiada memoria", Ayuda: "Hay un vector global gigante: fijate en los tamaños entre corchetes."}}
	}
	return []Aviso{{Texto: pesada}}
}
