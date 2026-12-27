package juez

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Aviso es un mensaje para el alumno, con la línea de su código si se conoce.
type Aviso struct {
	Linea int    `json:"linea,omitempty"`
	Texto string `json:"texto"`
	Ayuda string `json:"ayuda,omitempty"` // qué hacer
}

var (
	reGcc    = regexp.MustCompile(`(?m)^(?:.*/)?entrega\.c:(\d+):(?:\d+:)? ([^:\n]+): (.*)$`)
	reOpcion = regexp.MustCompile(`\s*\[-W[^\]]*\]$`)
	reASan   = regexp.MustCompile(`ERROR: AddressSanitizer: (?:attempting )?([\w-]+)`)
	reAntes  = regexp.MustCompile(`is located \d+ bytes before`)
	reAcceso = regexp.MustCompile(`(?m)^(READ|WRITE) of size`)
	reMarco  = regexp.MustCompile(`\bentrega\.(?:c|py):(\d+)`)
	reUBSan  = regexp.MustCompile(`(?m)^(?:.*/)?entrega\.c:(\d+):\d+: runtime error: (.*)$`)
	reFalta  = regexp.MustCompile(`^expected (.+?)(?: before (.+)| at end of input)$`)
	reIndice = regexp.MustCompile(`index (-?\d+) out of bounds for type '[^\[]*((?:\[\d+\])+)'`)
	rePyLin  = regexp.MustCompile(`File "/e/p/entrega\.py", line (\d+)`)
	reAssert = regexp.MustCompile(`entrega\.c:(\d+): .*Assertion [\x60'‘](.*)['’] failed`)
)

// enCastellano traduce los pocos mensajes de gcc que Debian trae en inglés.
func enCastellano(msg string) string {
	f := reFalta.FindStringSubmatch(msg)
	if f == nil {
		return msg
	}
	msg = "falta " + strings.NewReplacer(" or ‘", " o ‘").Replace(f[1])
	if strings.HasPrefix(f[1], "‘=’") {
		msg = "falta ‘;’"
	}
	if f[2] != "" {
		msg += " antes de " + strings.Replace(f[2], " token", "", 1)
	}
	return msg
}

// deWindows son funciones que vienen con Dev-C++ y Code::Blocks, pero no son de C.
var deWindows = map[string]string{
	"stricmp": "Pasá los dos textos a minúsculas con tolower y comparalos con strcmp.", "strcmpi": "Pasá los dos textos a minúsculas con tolower y comparalos con strcmp.",
	"strlwr": "Recorré el texto y pasá cada letra con tolower.", "strupr": "Recorré el texto y pasá cada letra con toupper.",
	"strrev": "Recorré el texto desde el final hacia el principio.", "itoa": "Usá sprintf(texto, \"%d\", numero).",
	"getch": "Sacala, o agregá arriba #include <conio.h>", "getche": "Sacala, o agregá arriba #include <conio.h>",
	"clrscr": "Sacala, o agregá arriba #include <conio.h>", "gotoxy": "Sacala, o agregá arriba #include <conio.h>",
	"Sleep": "Sacala, o agregá arriba #include <windows.h>",
}

// explicaciones de los mensajes de gcc que más se ven en clase. $1 y $2 son las partes del mensaje.
var explicaciones = []struct {
	re           *regexp.Regexp
	texto, ayuda string
}{
	{regexp.MustCompile(`^falta .*‘;’.* antes de`), "", "Falta un punto y coma. Suele ser al final del renglón anterior al que se marca."},
	{regexp.MustCompile(`^falta declaration or statement`), "falta cerrar una llave }", "Contá las llaves: cada { necesita su }. Con la sangría bien puesta se ve cuál quedó abierta."},
	{regexp.MustCompile(`^falta identifier o ‘\(’ antes de ‘}’`), "sobra una llave }", "Hay más } que {. Fijate si alguna cierra antes de tiempo."},
	{regexp.MustCompile(`^falta el carácter terminando "`), "falta cerrar las comillas", "Todo texto empieza y termina con comillas en el mismo renglón."},
	{regexp.MustCompile(`^falta expression antes de ‘(.+)’`), "está incompleto lo que viene antes de ‘$1’", "Suele faltar un paréntesis, un valor o un punto y coma en este renglón o en el anterior."},
	{regexp.MustCompile(`^‘(.+)’ no se declaró aquí`), "‘$1’ no está declarada", "Declarala antes de usarla, por ejemplo int $1; y fijate que esté escrita igual en todos lados: C distingue mayúsculas."},
	{regexp.MustCompile(`^declaración implícita de la función ‘(printf|scanf|fgets|puts|getchar|putchar|sprintf|sscanf|fflush|fopen|fclose|fprintf|fscanf)’`), "no se conoce la función $1", "Agregá arriba #include <stdio.h>"},
	{regexp.MustCompile(`^declaración implícita de la función ‘(str\w+|mem\w+)’`), "no se conoce la función $1", "Agregá arriba #include <string.h>"},
	{regexp.MustCompile(`^declaración implícita de la función ‘(is\w+|toupper|tolower)’`), "no se conoce la función $1", "Agregá arriba #include <ctype.h>"},
	{regexp.MustCompile(`^declaración implícita de la función ‘(sqrt|pow|fabs|ceil|floor|round|sin|cos|tan|log|exp)[fl]?’`), "no se conoce la función $1", "Agregá arriba #include <math.h>"},
	{regexp.MustCompile(`^declaración implícita de la función ‘(rand|srand|abs|atoi|atof|malloc|calloc|realloc|free|system|exit|qsort)’`), "no se conoce la función $1", "Agregá arriba #include <stdlib.h>"},
	{regexp.MustCompile(`^declaración implícita de la función ‘gets’`), "la función gets ya no existe en C", "Usá fgets(texto, sizeof(texto), stdin)"},
	{regexp.MustCompile(`^declaración implícita de la función ‘(.+?)’`), "no existe ninguna función $1", "Fijate si el nombre está bien escrito, y que la función esté escrita antes de usarla."},
	{regexp.MustCompile(`^infinite recursion detected`), "la función se llama a sí misma sin parar", "Una función recursiva necesita un caso en el que ya no se llame."},
	{regexp.MustCompile(`^comentario sin terminar`), "falta cerrar un comentario", "Todo /* necesita su */"},
	{regexp.MustCompile(`^#(\w+) sin terminar`), "falta un #endif", "Todo #$1 termina con #endif."},
	{regexp.MustCompile(`^(.+): No existe el fichero o el directorio`), "no existe la biblioteca $1", "Fijate si está bien escrita, por ejemplo stdio.h, string.h o stdlib.h."},
	{regexp.MustCompile(`^falta el tamaño de la matriz en ‘(.+)’`), "el vector ‘$1’ no tiene tamaño", "Entre los corchetes va cuántos lugares reservás, por ejemplo $1[50]"},
	{regexp.MustCompile(`^nombre de tipo ‘(.+?)’ desconocido`), "no existe el tipo ‘$1’", "Los tipos van en minúscula: int, float, char, void."},
	{regexp.MustCompile(`^(?:faltan|demasiados) argumentos para la función ‘(.+)’`), "", "Al llamarla hay que pasarle la misma cantidad de valores que tiene entre paréntesis donde la escribiste."},
	{regexp.MustCompile(`^se pasa el argumento (\d+) de ‘(.+)’ desde un tipo de puntero incompatible`), "el valor $1 que le pasás a ‘$2’ no es del tipo que espera", "Compará con cómo está declarado. Para una matriz de textos el parámetro se escribe con el largo: char textos[][40]"},
	{regexp.MustCompile(`^se pasa el argumento (\d+) de ‘(.+)’`), "el valor $1 que le pasás a ‘$2’ no es del tipo que espera", "Compará con cómo está declarado: puede sobrar o faltar un & o un [ ]."},
	{regexp.MustCompile(`^tipo incompatible para el argumento (\d+) de ‘(.+)’`), "el valor $1 que le pasás a ‘$2’ no es del tipo que espera", ""},
	{regexp.MustCompile(`^asignación a expresión con tipo matriz`), "a un vector no se le puede asignar con =", "Para un texto usá strcpy(destino, origen). Para números, copialos uno por uno."},
	{regexp.MustCompile(`^la inicialización de ‘char’ desde ‘char \*’`), "estás guardando un texto en una sola letra", "Una letra va entre comillas simples: 'a'"},
	{regexp.MustCompile(`^redefinición de ‘(.+)’`), "‘$1’ está dos veces", "Borrá una de las dos o cambiale el nombre."},
	{regexp.MustCompile(`^la comparación con una literal de cadena`), "== no compara textos", "Usá strcmp(a, b) == 0"},
	{regexp.MustCompile(`^formato ‘(.+?)’ espera un argumento.* de tipo ‘(.+?)’, pero el argumento (\d+) es de tipo ‘(.+?)’`), "$1 no corresponde al tipo del valor", "%d es para int, %f para float, %c para una letra y %s para un texto. En scanf, los números y las letras llevan &."},
	{regexp.MustCompile(`^argument \d+ value ‘.+’ exceeds maximum object size`), "le pedís a malloc una cantidad de memoria imposible", "La cuenta da un número negativo o enorme."},
	{regexp.MustCompile(`^formato ‘(.+?)’ espera un argumento`), "falta el valor para $1", "Cada % del texto necesita su valor después de la coma."},
	{regexp.MustCompile(`^el control alcanza el final`), "la función puede terminar sin return", "Toda función que no es void tiene que devolver algo en todos los caminos."},
	{regexp.MustCompile(`^la función devuelve la dirección de una variable local`), "devolvés un vector que desaparece al terminar la función", "Recibilo como parámetro o declaralo static."},
	{regexp.MustCompile(`^se sugieren llaves alrededor del cuerpo vacío`), "hay un ; justo después del if", "Ese ; termina el if, y lo de abajo se hace siempre. Sacalo."},
	{regexp.MustCompile(`^esta cláusula ‘(\w+)’`), "hay un ; justo después del $1, o le faltan llaves", "Solo se repite o se condiciona la primera instrucción. Usá { }."},
	{regexp.MustCompile(`^se sugieren paréntesis alrededor de la asignación`), "usaste = donde iba ==", "= guarda un valor y == compara."},
	{regexp.MustCompile(`^‘(.+?)’ (?:se usa|podría usarse|puede usarse).* sin inicializar`), "‘$1’ se usa sin tener un valor", "Dale un valor inicial al declararla, por ejemplo int $1 = 0;"},
}

func traducir(linea int, msg string) Aviso {
	a := Aviso{Linea: linea, Texto: msg}
	if f := reImplicita.FindStringSubmatch(msg); f != nil && deWindows[strings.TrimLeft(f[1], "_")] != "" {
		return Aviso{linea, "la función " + f[1] + " solo existe en Windows", deWindows[strings.TrimLeft(f[1], "_")]}
	}
	for _, x := range explicaciones {
		m := x.re.FindStringSubmatchIndex(msg)
		if m == nil {
			continue
		}
		llenar := func(molde string) string { return string(x.re.ExpandString(nil, molde, msg, m)) }
		if x.texto != "" {
			a.Texto = llenar(x.texto)
		}
		a.Ayuda = llenar(x.ayuda)
		break
	}
	return a
}

var reNulo = regexp.MustCompile(`(?:load of|store to|within|binding to) null pointer`)

var reImplicita = regexp.MustCompile(`^declaración implícita de la función ‘(\w+)’`)

// leerASan explica un corte por mal uso de la memoria.
func leerASan(texto string) (Aviso, bool) {
	var a Aviso
	marcos := reMarco.FindAllStringSubmatch(texto, -1)
	if marcos != nil {
		a.Linea, _ = strconv.Atoi(marcos[0][1])
	}
	m := reASan.FindStringSubmatch(texto)
	if m == nil {
		a.Texto = "pedís memoria con malloc y no la liberás toda"
		a.Ayuda = "Cada malloc necesita su free. La línea es la del malloc que quedó sin liberar."
		return a, strings.Contains(texto, "LeakSanitizer: detected")
	}
	verbo := "usás"
	if r := reAcceso.FindStringSubmatch(texto); r != nil {
		verbo = map[string]string{"READ": "leés", "WRITE": "escribís"}[r[1]]
	}
	switch tipo := m[1]; {
	case strings.HasSuffix(tipo, "buffer-underflow"), strings.HasSuffix(tipo, "buffer-overflow") && reAntes.MatchString(texto):
		a.Texto = verbo + " antes del comienzo de un vector o de un texto"
		a.Ayuda = "Hay un índice que llega a -1. Fijate dónde empieza el ciclo y cuándo frena."
	case strings.HasSuffix(tipo, "buffer-overflow"):
		a.Texto = verbo + " después del final de un vector o de un texto"
		a.Ayuda = "Fijate hasta dónde llega el ciclo: en un vector de n lugares, la última posición es n - 1. Un texto necesita un lugar más para el '\\0'."
	case tipo == "stack-overflow" && len(marcos) > 5:
		a.Texto = "la función se llama a sí misma sin parar"
		a.Linea, _ = strconv.Atoi(marcos[1][1]) // la primera puede ser el encabezado
		a.Ayuda = "Una función recursiva necesita un caso en el que ya no se llame. También puede ser que dos funciones se llamen una a la otra."
	case tipo == "stack-overflow":
		a.Texto = "un vector es demasiado grande para declararlo adentro de una función"
		a.Ayuda = "Fijate el tamaño entre los corchetes: si sale de una cuenta o de un dato, puede no ser el que pensás."
	case tipo == "heap-use-after-free":
		a.Texto = verbo + " memoria que ya liberaste con free"
	case tipo == "stack-use-after-return", tipo == "stack-use-after-scope":
		a.Texto = verbo + " una variable de una función o de un bloque que ya terminó"
	case tipo == "SEGV" && strings.Contains(texto, "zero page") && !strings.Contains(texto, "scanf"):
		a.Texto, a.Ayuda = "usás un puntero nulo", "No apunta a ningún lado: antes de usarlo tiene que apuntar a una variable, a un vector o a lo que da malloc."
	case tipo == "SEGV":
		a.Texto = "usás una dirección de memoria que no es tuya"
		a.Ayuda = "Fijate en los & de scanf: van con los números y las letras. Después revisá los índices y los punteros."
	case tipo == "FPE":
		a.Texto = "dividís por cero"
	case tipo == "ABRT":
		a.Texto = "el programa se cortó solo, con abort()"
	case tipo == "negative-size-param":
		a.Texto = "le pasás un tamaño negativo a una función que copia o llena memoria"
	case strings.HasSuffix(tipo, "param-overlap"):
		a.Texto = "copiás un texto sobre sí mismo"
		a.Ayuda = "Usá otro vector como destino."
	case tipo == "double-free":
		a.Texto = "liberás dos veces la misma memoria"
		a.Ayuda = "Cada malloc se libera con un solo free."
	case strings.HasSuffix(tipo, "free"):
		a.Texto = "liberás memoria que no corresponde liberar"
		a.Ayuda = "free va solo con lo que devolvió malloc, calloc o realloc."
	case tipo == "failed": // no dio la memoria, pero el programa siguió
		return Aviso{}, false
	default:
		a.Texto = "mal uso de la memoria (" + tipo + ")"
	}
	return a, true
}

// leerUBSan junta las operaciones que en C no están permitidas. Las graves dan cualquier resultado,
// aunque en esta máquina parezca bueno. Las otras son avisos: si importan, el resultado sale mal.
func leerUBSan(texto string) (graves, avisos []Aviso) {
	vistos := map[int]bool{}
	for _, m := range reUBSan.FindAllStringSubmatch(texto, -1) {
		linea, _ := strconv.Atoi(m[1])
		if vistos[linea] {
			continue
		}
		vistos[linea] = true
		a, grave, msg := Aviso{Linea: linea}, true, m[2]
		switch {
		case strings.Contains(msg, "out of bounds"):
			a.Texto = "usás una posición que no existe en el vector"
			if i := reIndice.FindStringSubmatch(msg); i != nil {
				a.Texto = "usás la posición " + i[1] + " de un vector de tamaño " + i[2]
				if n, _ := strconv.ParseFloat(i[1], 64); esBasura(n) {
					a.Texto, a.Ayuda = "usás como posición una variable que no tiene un valor inicial", "Dale un valor antes de usarla, por ejemplo int i = 0;"
				}
			}
		case strings.Contains(msg, "division by zero"):
			a.Texto = "dividís por cero"
		case reNulo.MatchString(msg):
			a.Texto, a.Ayuda = "usás un puntero nulo", "No apunta a ningún lado: antes de usarlo tiene que apuntar a una variable, a un vector o a lo que da malloc."
			if strings.Contains(texto, "failed to allocate") {
				a.Texto, a.Ayuda = "malloc no te dio la memoria y usás el puntero igual", "Le pediste una cantidad negativa o enorme: revisá la cuenta."
			}
		case strings.Contains(msg, "variable length array bound"):
			_, n, _ := strings.Cut(msg, "value ")
			a.Texto, a.Ayuda = "declarás un vector de tamaño "+n, "El tamaño tiene que ser 1 o más: fijate cuánto vale la variable que ponés entre corchetes."
		case strings.Contains(msg, "shift exponent"):
			a.Texto = "corrés los bits más lugares de los que tiene el número"
		case strings.Contains(msg, "not a valid value for type"):
			a.Texto, a.Ayuda = "usás una variable que no tiene un valor inicial", "Dale un valor al declararla."
		case strings.Contains(msg, "insufficient space"):
			a.Texto, a.Ayuda = "guardás algo en un lugar donde no entra", "Fijate cuánta memoria pedís: tiene que ser sizeof del tipo por la cantidad."
		case strings.Contains(msg, "unreachable"):
			a.Texto, a.Ayuda = "una función termina sin devolver nada", "Falta un return en alguno de los caminos."
		case strings.Contains(msg, "signed integer overflow"):
			a.Texto, a.Ayuda, grave = "el resultado no entra en un int", "Un int llega hasta 2147483647. Si la cuenta es tan grande a propósito, usá long long.", false
		default: // cosas que en esta máquina no cambian nada
			continue
		}
		if grave {
			graves = append(graves, a)
		} else {
			avisos = append(avisos, a)
		}
	}
	return graves, avisos
}

// leerCanal junta lo que avisa base.c: ver apoyo/base.c.
func leerCanal(canal string, finales map[int]finalAbierto) (avisos, graves []Aviso) {
	for _, l := range strings.Split(canal, "\n") {
		var que string
		var linea int
		if n, _ := fmt.Sscanf(l, "!%s %d", &que, &linea); n != 2 {
			continue
		}
		f, hay := finales[linea]
		switch {
		case que == "return" && hay && f.grave:
			graves = append(graves, Aviso{linea, "la función " + f.nombre + " llegó al final sin hacer return", "Con algunos datos no pasa por ningún return y devuelve cualquier cosa. Tiene que devolver algo en todos los caminos."})
		case que == "return" && hay:
			avisos = append(avisos, Aviso{linea, "la función " + f.nombre + " no devuelve nada", "Si no tiene que devolver nada, va con void adelante."})
		case que == "system":
			avisos = append(avisos, Aviso{Texto: "acá system() no puede correr otros programas"})
		}
	}
	return avisos, graves
}

// porSenal explica un corte que no explicó nadie más.
func porSenal(n int) Aviso {
	switch n {
	case 6:
		return Aviso{Texto: "el programa se cortó solo, con abort()"}
	case 8:
		return Aviso{Texto: "dividís por cero"}
	case 4, 7, 11:
		return Aviso{Texto: "usás una dirección de memoria que no es tuya", Ayuda: "Revisá los índices y los punteros."}
	case 25:
		return Aviso{Texto: "escribiste un archivo demasiado grande"}
	}
	return Aviso{Texto: fmt.Sprintf("el programa se cortó por una señal (la número %d)", n)}
}

// lineasPython lee qué líneas corrieron: ver anotarLineas.
func lineasPython(canal string) [][2]int {
	var r [][2]int
	for _, l := range strings.Split(canal, "\n") {
		var x struct{ L [][2]int }
		if json.Unmarshal([]byte(l), &x) == nil {
			r = append(r, x.L...)
		}
	}
	return r
}

// leerPython explica una excepción de Python.
func leerPython(texto string) (Aviso, bool) {
	lineas := strings.Split(strings.TrimSpace(texto), "\n")
	ultima := lineas[len(lineas)-1]
	tipo, detalle, _ := strings.Cut(ultima, ": ")
	if !strings.Contains(texto, "Traceback") && !strings.HasSuffix(tipo, "Error") {
		return Aviso{}, false
	}
	var a Aviso
	if m := rePyLin.FindAllStringSubmatch(texto, -1); m != nil {
		a.Linea, _ = strconv.Atoi(m[len(m)-1][1])
	}
	escrita := "" // en los errores de escritura, Python la copia arriba de la flecha
	if i := len(lineas) - 3; i > 0 && strings.Trim(lineas[i+1], " ^~") == "" {
		escrita = lineas[i]
	}
	if dice, ayuda, ok := explicarPython(tipo, detalle, escrita); ok {
		if a.Texto, a.Ayuda = dice, ayuda; tipo == "SyntaxError" {
			a.Texto = "error de escritura: " + dice
		}
		return a, true
	}
	switch tipo {
	case "SyntaxError":
		a.Texto = "error de escritura: " + detalle
	case "AssertionError":
		a.Texto = "no se cumplió un assert"
	case "ZeroDivisionError":
		a.Texto = "dividís por cero"
	case "RecursionError":
		a.Texto = "la función se llama a sí misma sin parar"
	case "NameError":
		a.Texto = "usás un nombre que no existe: " + detalle
	case "KeyError":
		a.Texto = "la clave " + detalle + " no está en el diccionario"
	case "EOFError":
		a.Texto = "pedís más datos de los que se escriben"
	case "MemoryError":
		a.Texto = "usás demasiada memoria"
	default:
		a.Texto = ultima
	}
	return a, true
}

func recortar(s string, n int) string {
	s = strings.ToValidUTF8(s, "�")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// Lo que se le puede decir al alumno de un caso oculto. Su programa escribe lo que quiere en la
// salida de errores: si se mostrara tal cual, podría usarla para copiar ahí los datos del caso.
// Por eso solo pasan frases que son siempre iguales, y las que llevan un valor lo pierden.
var frasesFijas = []string{
	"tardó demasiado y se cortó", "usó demasiada memoria", "imprimió demasiado y se cortó", seComioTodo,
	"no se corrió: los anteriores tardaron demasiado", "no se corrió: primero tienen que pasar los demás casos",
	"tarda demasiado: no se llegaron a probar todos los datos", "el programa no mostró nada", "no es exactamente eso",
	"el programa terminó antes de que la función devolviera su resultado",
	"pedís memoria con malloc y no la liberás toda", "la función se llama a sí misma sin parar",
	"un vector es demasiado grande para declararlo adentro de una función", "usás un puntero nulo",
	"usás una dirección de memoria que no es tuya", "dividís por cero", "el programa se cortó solo, con abort()",
	"le pasás un tamaño negativo a una función que copia o llena memoria", "copiás un texto sobre sí mismo",
	"liberás dos veces la misma memoria", "liberás memoria que no corresponde liberar",
	"usás una posición que no existe en el vector", "usás como posición una variable que no tiene un valor inicial",
	"malloc no te dio la memoria y usás el puntero igual", "corrés los bits más lugares de los que tiene el número",
	"usás una variable que no tiene un valor inicial", "guardás algo en un lugar donde no entra",
	"una función termina sin devolver nada", "escribiste un archivo demasiado grande",
	posicionQueNoHay, "no se cumplió un assert", "pedís más datos de los que se escriben", "usás demasiada memoria",
}

var frasesConValor = [][2]string{
	{"usás la posición ", "usás una posición que no existe en el vector"},
	{"declarás un vector de tamaño ", "declarás un vector con un tamaño que no puede ser"},
	{"no se cumplió assert(", "no se cumplió un assert"},
	{"mal uso de la memoria (", "mal uso de la memoria"},
	{"el programa se cortó por una señal", "el programa se cortó por un error"},
	{"int() no puede convertir ", "int() recibió algo que no es un número entero"},
	{"float() no puede convertir ", "float() recibió algo que no es un número"},
	{"no se puede unir ", "mezclás tipos distintos, como un texto y un número"},
	{"no se puede hacer ", "mezclás tipos distintos, como un texto y un número"},
	{"no se puede comparar ", "mezclás tipos distintos, como un texto y un número"},
	{"usás max() con una lista vacía", "usás max() o min() con una lista vacía"},
	{"usás min() con una lista vacía", "usás max() o min() con una lista vacía"},
}

func init() {
	for _, verbo := range []string{"usás", "leés", "escribís"} {
		for _, que := range []string{" antes del comienzo de un vector o de un texto", " después del final de un vector o de un texto",
			" memoria que ya liberaste con free", " una variable de una función o de un bloque que ya terminó"} {
			frasesFijas = append(frasesFijas, verbo+que)
		}
	}
}

// SinDatos dice qué pasó en un caso oculto sin mostrar nada de lo que recibió.
func (c ResultadoCaso) SinDatos() string {
	if slices.Contains(frasesFijas, c.Detalle) {
		return c.Detalle
	}
	for _, x := range frasesConValor {
		if strings.HasPrefix(c.Detalle, x[0]) {
			return x[1]
		}
	}
	if strings.HasSuffix(c.Detalle, " llegó al final sin hacer return") {
		return "una función termina sin devolver nada"
	}
	// Lo que falta en el código, y «está mal: promedio», que se arma con los nombres que puso el profe.
	if c.Fija || slices.ContainsFunc(c.Puntos, func(p Punto) bool { return !p.Paso }) {
		return c.Detalle
	}
	if c.Linea > 0 {
		return "se cortó por un error"
	}
	return "no dio lo que tenía que dar"
}
