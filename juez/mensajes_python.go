package juez

import (
	"regexp"
	"strings"
)

// Las excepciones de Python explicadas en castellano y con qué revisar, como los errores de C.

const (
	ayudaInput = "input() siempre da un texto, aunque se escriba un número: convertilo con int(input()) o float(input())."
	ayudaNone  = "None es lo que queda cuando una función termina sin return. También lo devuelven append() y sort(), que cambian la lista y no dan nada."
)

// tiposPython es cómo se nombra cada tipo en una frase.
var tiposPython = map[string]string{
	"int": "un entero", "float": "un decimal", "str": "un texto", "list": "una lista", "dict": "un diccionario", "tuple": "una tupla",
	"set": "un conjunto", "bool": "un valor de verdad", "NoneType": "None", "function": "una función", "builtin_function_or_method": "una función",
	"method": "una función", "type": "un tipo", "range": "un range", "module": "un módulo",
}

func tipoPython(t string) string {
	if n := tiposPython[t]; n != "" {
		return n
	}
	return "un " + t
}

// ayudaDeTipos dice qué revisar según los tipos que se mezclaron.
func ayudaDeTipos(tipos ...string) string {
	hay := func(t string) bool {
		for _, x := range tipos {
			if x == t {
				return true
			}
		}
		return false
	}
	switch {
	case hay("NoneType"):
		return ayudaNone
	case hay("function"), hay("builtin_function_or_method"), hay("method"):
		return "¿Faltan los paréntesis para llamar a la función?"
	case hay("str"):
		return ayudaInput
	}
	return ""
}

// reglaPython traduce un mensaje. m[0] es el mensaje entero, y después, lo que va entre paréntesis.
type reglaPython struct {
	re   *regexp.Regexp
	dice func(m []string) (texto, ayuda string)
}

func regla(re string, dice func(m []string) (string, string)) reglaPython {
	return reglaPython{regexp.MustCompile(re), dice}
}

func fijo(re, texto, ayuda string) reglaPython {
	return regla(re, func([]string) (string, string) { return texto, ayuda })
}

var reglasPython = map[string][]reglaPython{
	"TypeError": {
		regla(`^'(\w+)' object cannot be interpreted as an integer`, func(m []string) (string, string) {
			if m[1] == "float" {
				return "va un número entero y hay un decimal", "La división / siempre da un decimal: usá // o convertilo con int()."
			}
			return "va un número entero y hay " + tipoPython(m[1]), ayudaDeTipos(m[1])
		}),
		regla(`^can only concatenate (\w+) \(not "(\w+)"\)`, func(m []string) (string, string) {
			ayuda := ayudaDeTipos(m[2])
			if m[1] == "str" && ayuda == "" {
				ayuda = "Convertilo con str(), o separá las cosas con comas adentro del print."
			} else if m[1] == "list" && m[2] != "NoneType" {
				ayuda = "Para agregar un elemento a una lista se usa append()."
			}
			return "no se puede unir " + tipoPython(m[1]) + " con " + tipoPython(m[2]), ayuda
		}),
		regla(`^unsupported operand type\(s\) for (.+?): '(\w+)' and '(\w+)'`, func(m []string) (string, string) {
			return "no se puede hacer " + strings.TrimSuffix(m[1], " or pow()") + " entre " + tipoPython(m[2]) + " y " + tipoPython(m[3]), ayudaDeTipos(m[2], m[3])
		}),
		regla(`^'(\S+)' not supported between instances of '(\w+)' and '(\w+)'`, func(m []string) (string, string) {
			return "no se puede comparar " + tipoPython(m[2]) + " con " + tipoPython(m[3]), ayudaDeTipos(m[2], m[3])
		}),
		regla(`^bad operand type for (.+?): '(\w+)'`, func(m []string) (string, string) {
			return "esa cuenta no se puede hacer con " + tipoPython(m[2]), ayudaDeTipos(m[2])
		}),
		regla(`^can't multiply sequence by non-int of type '(\w+)'`, func(m []string) (string, string) {
			if m[1] == "float" {
				return "no se puede multiplicar un texto o una lista por un decimal", ayudaInput
			}
			return "no se puede multiplicar un texto o una lista por " + tipoPython(m[1]), ayudaDeTipos(m[1])
		}),
		regla(`^object of type '(\w+)' has no len\(\)`, func(m []string) (string, string) {
			return "len() no sirve con " + tipoPython(m[1]), ayudaDeTipos(m[1])
		}),
		regla(`^'(\w+)' object is not subscriptable`, func(m []string) (string, string) {
			return "usás corchetes con " + tipoPython(m[1]) + ", que no tiene posiciones", ayudaDeTipos(m[1])
		}),
		regla(`^(?:argument of type )?'(\w+)'(?: object)? is not iterable`, func(m []string) (string, string) {
			if m[1] == "int" {
				return "no se puede recorrer un entero", "Para repetir n veces se usa range(n)."
			}
			return "no se puede recorrer " + tipoPython(m[1]), ayudaDeTipos(m[1])
		}),
		regla(`^'(\w+)' object is not callable`, func(m []string) (string, string) {
			return "usás paréntesis como si " + tipoPython(m[1]) + " fuera una función",
				"¿Le pusiste a una variable el nombre de una función, como list, sum o max? ¿O falta un * antes del paréntesis?"
		}),
		regla(`^([^()]+)\(\) missing \d+ required (?:positional|keyword-only) arguments?: (.+)$`, func(m []string) (string, string) {
			return "a " + m[1] + "() le faltan datos: " + strings.NewReplacer("'", "", ", and ", " y ", " and ", " y ").Replace(m[2]), "Fijate qué parámetros tiene en el def, y pasale uno para cada uno."
		}),
		regla(`^([^()]+)\(\) takes (?:from \d+ to )?(\d+) positional arguments? but (\d+) (?:was|were) given`, func(m []string) (string, string) {
			return "a " + m[1] + "() le pasás " + m[3] + " datos y recibe " + m[2], "Fijate qué parámetros tiene en el def."
		}),
		regla(`^\w+ indices must be integers.* not '?(\w+)'?`, func(m []string) (string, string) {
			if m[1] == "float" {
				return "la posición tiene que ser un número entero y es un decimal", "La división / siempre da un decimal: usá // o convertilo con int()."
			}
			return "la posición tiene que ser un número entero y es " + tipoPython(m[1]), ayudaDeTipos(m[1])
		}),
		regla(`^'(\w+)' object does not support item assignment`, func(m []string) (string, string) {
			if m[1] == "str" {
				return "no se puede cambiar una letra de un texto", "En Python los textos no se modifican: armá uno nuevo, o pasalo a lista con list()."
			}
			return "no se puede cambiar una parte de " + tipoPython(m[1]), ayudaDeTipos(m[1])
		}),
		regla(`^sequence item \d+: expected str instance, (\w+) found`, func(m []string) (string, string) {
			return "join() une textos, y en la lista hay " + tipoPython(m[1]), "Convertí cada uno con str()."
		}),
		regla(`^(int|float)\(\) argument must be .* not '(\w+)'`, func(m []string) (string, string) {
			return m[1] + "() no puede convertir " + tipoPython(m[2]), ayudaDeTipos(m[2])
		}),
	},
	"ValueError": {
		regla(`^invalid literal for int\(\) with base 10: (.*)$`, func(m []string) (string, string) {
			v, ayuda := strings.Trim(m[1], `'"`), "Fijate en qué orden se piden los datos: ese no es un número."
			switch {
			case strings.TrimSpace(v) == "":
				return "int() no puede convertir un renglón vacío", ayuda
			case len(strings.Fields(v)) > 1:
				ayuda = "Vienen varios en el mismo renglón: separalos con split()."
			case strings.ContainsAny(v, ".,"):
				ayuda = "Es un decimal: va con float()."
			}
			return "int() no puede convertir " + m[1] + " en un número entero", ayuda
		}),
		regla(`^could not convert string to float: (.*)$`, func(m []string) (string, string) {
			v, ayuda := strings.Trim(m[1], `'"`), "Fijate en qué orden se piden los datos: ese no es un número."
			switch {
			case strings.TrimSpace(v) == "":
				return "float() no puede convertir un renglón vacío", ayuda
			case len(strings.Fields(v)) > 1:
				ayuda = "Vienen varios en el mismo renglón: separalos con split()."
			case strings.Contains(v, ","):
				ayuda = "En Python los decimales van con punto."
			}
			return "float() no puede convertir " + m[1] + " en un número", ayuda
		}),
		regla(`^(max|min)\(\).* empty`, func(m []string) (string, string) {
			return "usás " + m[1] + "() con una lista vacía", "Preguntá antes si la lista tiene algo."
		}),
		regla(`^not enough values to unpack \(expected (?:at least )?(\d+), got (\d+)\)`, func(m []string) (string, string) {
			return "esperás " + m[1] + " valores juntos y llegan " + m[2], "¿Vienen en el mismo renglón? ¿Falta un split()?"
		}),
		regla(`^too many values to unpack \(expected (\d+)`, func(m []string) (string, string) {
			return "esperás " + m[1] + " valores juntos y llegan más", "Contá cuántas variables hay a la izquierda del igual."
		}),
		fijo(`^math domain error|^expected a nonnegative input`, "esa cuenta no se puede hacer: por ejemplo, la raíz de un número negativo", ""),
		fijo(`not in list$|not in tuple$`, "buscás en la lista algo que no está", "Preguntá antes con in."),
		fijo(`^substring not found`, "index() no encontró ese texto", "Preguntá antes con in, o usá find(), que devuelve -1 si no está."),
	},
	"AttributeError": {
		regla(`^'(\w+)' object has no attribute '(\w+)'(?:.*Did you mean: '(\w+)')?`, func(m []string) (string, string) {
			ayuda := ayudaDeTipos(m[1])
			if m[3] != "" {
				ayuda = "¿Quisiste escribir " + m[3] + "?"
			} else if ayuda == ayudaInput {
				ayuda = "Fijate cómo se llama lo que buscás. ¿Eso tenía que ser una lista?"
			}
			return tipoPython(m[1]) + " no tiene " + m[2], ayuda
		}),
		regla(`^module '([\w.]+)' has no attribute '(\w+)'(?:.*Did you mean: '(\w+)')?`, func(m []string) (string, string) {
			if m[3] != "" {
				return m[1] + " no tiene " + m[2], "¿Quisiste escribir " + m[3] + "?"
			}
			return m[1] + " no tiene " + m[2], ""
		}),
	},
	"NameError": {
		regla(`^name '(\w+)' is not defined(?:.*Did you mean: '(\w+)')?(.*)$`, func(m []string) (string, string) {
			ayuda := "Tiene que estar escrito igual que donde le diste el valor, también las mayúsculas. Si es un texto, va entre comillas."
			if m[2] != "" {
				ayuda = "¿Quisiste escribir " + m[2] + "?"
			} else if strings.Contains(m[3], "forget to import") {
				ayuda = "Falta arriba import " + m[1] + "."
			}
			return "usás un nombre que no existe: " + m[1], ayuda
		}),
	},
	"UnboundLocalError": {
		regla(`^cannot access local variable '(\w+)'`, func(m []string) (string, string) {
			return "usás " + m[1] + " antes de darle un valor", "Dale un valor al principio de la función. Si es una variable de afuera, pasala como parámetro."
		}),
	},
	"ModuleNotFoundError": {
		regla(`^No module named '([\w.]+)'`, func(m []string) (string, string) {
			return "no está el módulo " + m[1], "El juez tiene solo lo que ya viene con Python."
		}),
	},
	"ImportError": {
		regla(`^cannot import name '(\w+)' from '([\w.]+)'`, func(m []string) (string, string) {
			return m[2] + " no tiene " + m[1], ""
		}),
	},
	"FileNotFoundError": {
		regla(`No such file or directory: (.+)$`, func(m []string) (string, string) {
			return "no existe el archivo " + m[1], "El nombre tiene que ser el mismo del enunciado, sin ninguna carpeta adelante."
		}),
	},
	"IndexError": {
		fijo(`^list assignment index out of range`, posicionQueNoHay, "Para agregar algo al final de una lista se usa append()."),
		fijo(`^pop from empty list`, "usás pop() con una lista vacía", "Preguntá antes si la lista tiene algo."),
		fijo(``, posicionQueNoHay, "Con n elementos, las posiciones van de 0 a n-1."),
	},
	"IndentationError": {
		regla(`^expected an indented block after .*?on line (\d+)`, func(m []string) (string, string) {
			return "falta la sangría: lo que va adentro de la línea " + m[1] + " se escribe más a la derecha", "Se usan cuatro espacios, o la tecla Tab."
		}),
		fijo(`^unexpected indent`, "esta línea está más a la derecha de lo que va", "Tiene que empezar a la misma altura que la de arriba, salvo después de dos puntos."),
		fijo(``, sangriaDistinta, ""),
	},
	"TabError": {fijo(``, sangriaDistinta, "En unas líneas usaste Tab y en otras espacios: aunque se vean iguales, no lo son. Usá siempre lo mismo.")},
	"SyntaxError": {
		regla(`^'(.)' was never closed`, func(m []string) (string, string) { return "abrís " + m[1] + " y no lo cerrás", "" }),
		regla(`^unmatched '(.)'`, func(m []string) (string, string) { return "hay " + m[1] + " de más, o falta el que abre", "" }),
		regla(`^closing parenthesis '(.)' does not match opening parenthesis '(.)'`, func(m []string) (string, string) {
			return "abrís con " + m[2] + " y cerrás con " + m[1], ""
		}),
		fijo(`^expected ':'`, "faltan los dos puntos (:) al final", "Van después de if, else, for, while y def."),
		fijo(`^unterminated (?:f-)?string literal`, "falta la comilla que cierra el texto", ""),
		fijo(`^unterminated triple-quoted`, "faltan las tres comillas que cierran el texto", ""),
		fijo(`Maybe you meant '==' or ':='|^cannot assign to .*here\. Maybe you meant '=='`, "usás = donde no va", "Para comparar se usa ==. Para guardar un valor, la variable va a la izquierda del igual."),
		fijo(`^Missing parentheses in call to 'print'`, "a print le faltan los paréntesis", "Se escribe print(...)."),
		fijo(`Perhaps you forgot a comma`, "no se entiende: puede faltar una coma", ""),
		regla(`^'(\w+)' outside (function|loop)`, func(m []string) (string, string) {
			donde := map[string]string{"function": "de una función", "loop": "de un ciclo"}[m[2]]
			return "hay un " + m[1] + " fuera " + donde, "Fijate la sangría: tiene que quedar adentro."
		}),
		fijo(`^'break' outside|^'continue' not properly`, "hay un break o un continue fuera de un ciclo", "Fijate la sangría: tiene que quedar adentro."),
		fijo(`^invalid decimal literal`, "un nombre no puede empezar con un número", ""),
		regla(`^invalid (?:non-printable )?character (?:'(.)' )?`, func(m []string) (string, string) {
			if m[1] == "" {
				return "hay un carácter que no se ve y no va", "Pasa al copiar de una página o de un documento: borrá la línea y escribila a mano."
			}
			return "el carácter " + m[1] + " no va", "Las comillas y los signos copiados de un documento son distintos: escribilos con el teclado."
		}),
		fijo(`^leading zeros`, "un número no puede empezar con cero", ""),
		fijo(`^f-string: `, "algo está mal entre las llaves del texto con f", "Cada { lleva su }, y adentro va una variable o una cuenta."),
		fijo(`^expected 'except' or 'finally'`, "al try le falta su except", ""),
		fijo(`^cannot assign to`, "no se le puede dar un valor a eso", "A la izquierda del igual va el nombre de una variable."),
	},
}

const (
	posicionQueNoHay = "usás una posición que no existe en la lista o el texto"
	sangriaDistinta  = "la sangría no coincide: revisá los espacios al principio de la línea"
)

// deOtroLenguaje reconoce lo que se escribe por costumbre de C: Python solo dice «invalid syntax».
var deOtroLenguaje = []struct {
	re          *regexp.Regexp
	dice, ayuda string
}{
	{regexp.MustCompile(`\+\+|--\s*(?:$|[;)])`), "en Python no hay ++ ni --", "Se escribe i += 1 o i -= 1."},
	{regexp.MustCompile(`&&|\|\|`), "en Python no hay && ni ||", "Se escriben and y or."},
	{regexp.MustCompile(`!\s*[\w(]`), "en Python el ! solo no existe", "Para negar se escribe not. Para distinto, !=."},
	{regexp.MustCompile(`^\s*(?:int|float|char|double|string)\s+\w+\s*(?:=|;|$|,)`), "en Python no se pone el tipo de la variable", "Alcanza con el nombre: x = 5."},
	{regexp.MustCompile(`^\s*else\s+if\b`), "en Python «else if» se escribe elif", ""},
}

// explicarPython traduce una excepción. escrita es la línea del alumno, si se sabe.
func explicarPython(tipo, detalle, escrita string) (texto, ayuda string, ok bool) {
	if tipo == "SyntaxError" && (detalle == "invalid syntax" || detalle == "expected ':'") {
		sinTextos := regexp.MustCompile(`"[^"]*"|'[^']*'|#.*`).ReplaceAllString(escrita, `""`)
		for _, x := range deOtroLenguaje {
			if x.re.MatchString(sinTextos) {
				return x.dice, x.ayuda, true
			}
		}
		if detalle == "invalid syntax" {
			return "esta línea no se entiende", "Mirá también la de arriba: puede faltar un paréntesis, una coma o los dos puntos.", true
		}
	}
	for _, r := range reglasPython[tipo] {
		if m := r.re.FindStringSubmatch(detalle); m != nil {
			texto, ayuda = r.dice(m)
			return texto, ayuda, true
		}
	}
	return "", "", false
}
