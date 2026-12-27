package juez

import (
	"strings"
	"testing"
)

// Los mensajes son los que da de verdad el Python de la imagen.
func TestExplicarPython(t *testing.T) {
	const antes = "Traceback (most recent call last):\n  File \"/e/p/entrega.py\", line 3, in <module>\n    x\n"
	for _, x := range []struct{ mensaje, dice, ayuda string }{
		{"TypeError: 'str' object cannot be interpreted as an integer", "va un número entero y hay un texto", "int(input())"},
		{"TypeError: 'float' object cannot be interpreted as an integer", "va un número entero y hay un decimal", "//"},
		{`TypeError: can only concatenate str (not "int") to str`, "no se puede unir un texto con un entero", "str()"},
		{`TypeError: can only concatenate str (not "NoneType") to str`, "no se puede unir un texto con None", "sin return"},
		{`TypeError: can only concatenate list (not "int") to list`, "no se puede unir una lista con un entero", "append()"},
		{"TypeError: unsupported operand type(s) for +: 'int' and 'str'", "no se puede hacer + entre un entero y un texto", "int(input())"},
		{"TypeError: unsupported operand type(s) for ** or pow(): 'str' and 'int'", "no se puede hacer ** entre un texto y un entero", "int(input())"},
		{"TypeError: '>' not supported between instances of 'str' and 'int'", "no se puede comparar un texto con un entero", "int(input())"},
		{"TypeError: object of type 'int' has no len()", "len() no sirve con un entero", ""},
		{"TypeError: 'int' object is not subscriptable", "usás corchetes con un entero", ""},
		{"TypeError: 'int' object is not iterable", "no se puede recorrer un entero", "range(n)"},
		{"TypeError: argument of type 'int' is not iterable", "no se puede recorrer un entero", "range(n)"},
		{"TypeError: 'list' object is not callable", "como si una lista fuera una función", "nombre de una función"},
		{"TypeError: f() missing 2 required positional arguments: 'a' and 'b'", "a f() le faltan datos: a y b", "def"},
		{"TypeError: f() takes 1 positional argument but 2 were given", "a f() le pasás 2 datos y recibe 1", "def"},
		{"TypeError: list indices must be integers or slices, not str", "la posición tiene que ser un número entero y es un texto", "int(input())"},
		{"TypeError: string indices must be integers, not 'float'", "la posición tiene que ser un número entero y es un decimal", "//"},
		{"TypeError: 'str' object does not support item assignment", "no se puede cambiar una letra de un texto", "list()"},
		{"TypeError: can't multiply sequence by non-int of type 'str'", "no se puede multiplicar un texto o una lista por un texto", "int(input())"},
		{"TypeError: int() argument must be a string, a bytes-like object or a real number, not 'NoneType'", "int() no puede convertir None", "return"},
		{"TypeError: sequence item 0: expected str instance, int found", "join() une textos", "str()"},
		{"TypeError: bad operand type for abs(): 'str'", "esa cuenta no se puede hacer con un texto", "int(input())"},
		{"TypeError: algo nuevo", "TypeError: algo nuevo", ""},
		{"ValueError: invalid literal for int() with base 10: ''", "un renglón vacío", ""},
		{"ValueError: invalid literal for int() with base 10: '3.5'", "int() no puede convertir '3.5'", "float()"},
		{"ValueError: invalid literal for int() with base 10: '3 4'", "int() no puede convertir '3 4'", "split()"},
		{"ValueError: could not convert string to float: '3,5'", "float() no puede convertir '3,5'", "con punto"},
		{"ValueError: max() iterable argument is empty", "max() con una lista vacía", ""},
		{"ValueError: not enough values to unpack (expected 2, got 1)", "esperás 2 valores juntos y llegan 1", "split()"},
		{"ValueError: too many values to unpack (expected 2)", "esperás 2 valores juntos y llegan más", ""},
		{"ValueError: math domain error", "la raíz de un número negativo", ""},
		{"ValueError: 2 is not in list", "algo que no está", ""},
		{"AttributeError: 'list' object has no attribute 'push'", "una lista no tiene push", ""},
		{"AttributeError: 'list' object has no attribute 'apend'. Did you mean: 'append'?", "una lista no tiene apend", "¿Quisiste escribir append?"},
		{"AttributeError: 'NoneType' object has no attribute 'append'", "None no tiene append", "sin return"},
		{"NameError: name 'contt' is not defined. Did you mean: 'cont'?", "usás un nombre que no existe: contt", "¿Quisiste escribir cont?"},
		{"NameError: name 'math' is not defined. Did you forget to import 'math'?", "usás un nombre que no existe: math", "import math"},
		{"UnboundLocalError: cannot access local variable 'x' where it is not associated with a value", "usás x antes de darle un valor", ""},
		{"ModuleNotFoundError: No module named 'numpy'", "no está el módulo numpy", ""},
		{"FileNotFoundError: [Errno 2] No such file or directory: 'no'", "no existe el archivo 'no'", ""},
		{"IndexError: list index out of range", posicionQueNoHay, "0 a n-1"},
		{"IndexError: list assignment index out of range", posicionQueNoHay, "append()"},
		{"IndentationError: expected an indented block after 'if' statement on line 1", "lo que va adentro de la línea 1", ""},
		{"IndentationError: unexpected indent", "más a la derecha", ""},
		{"IndentationError: unindent does not match any outer indentation level", sangriaDistinta, ""},
		{"TabError: inconsistent use of tabs and spaces in indentation", sangriaDistinta, "Tab"},
		{"SyntaxError: '(' was never closed", "error de escritura: abrís ( y no lo cerrás", ""},
		{"SyntaxError: unmatched ')'", "hay ) de más", ""},
		{"SyntaxError: expected ':'", "faltan los dos puntos", ""},
		{"SyntaxError: unterminated string literal (detected at line 1)", "falta la comilla", ""},
		{"SyntaxError: invalid syntax. Maybe you meant '==' or ':=' instead of '='?", "usás = donde no va", "=="},
		{"SyntaxError: cannot assign to literal here. Maybe you meant '==' instead of '='?", "usás = donde no va", "izquierda"},
		{"SyntaxError: Missing parentheses in call to 'print'. Did you mean print(...)?", "a print le faltan los paréntesis", ""},
		{"SyntaxError: invalid syntax. Perhaps you forgot a comma?", "puede faltar una coma", ""},
		{"SyntaxError: 'return' outside function", "hay un return fuera de una función", ""},
		{"SyntaxError: 'break' outside loop", "hay un break fuera de un ciclo", ""},
		{"SyntaxError: invalid decimal literal", "no puede empezar con un número", ""},
		{"SyntaxError: invalid character '“' (U+201C)", "el carácter “ no va", ""},
		{"SyntaxError: invalid non-printable character U+00A0", "no se ve", ""},
		{"SyntaxError: f-string: expecting '}'", "entre las llaves", ""},
		{"SyntaxError: algo nuevo", "error de escritura: algo nuevo", ""},
		{"AssertionError: mal", "no se cumplió un assert", ""},
		{"ZeroDivisionError: division by zero", "dividís por cero", ""},
	} {
		a, ok := leerPython(antes + x.mensaje + "\n")
		if !ok || a.Linea != 3 || !strings.Contains(a.Texto, x.dice) || !strings.Contains(a.Ayuda, x.ayuda) {
			t.Errorf("%s\n  dio %+v", x.mensaje, a)
		}
	}
	for linea, dice := range map[string]string{
		"x++": "no hay ++", "if a && b:": "no hay &&", "if !a:": "el ! solo", "int x = 5": "no se pone el tipo", "else if x > 2:": "elif",
		`print "a && b" "c"`: "no se entiende", "x = = 1": "no se entiende", "x = 1 # i++ =": "no se entiende",
	} {
		a, _ := leerPython("  File \"/e/p/entrega.py\", line 1\n    " + linea + "\n     ^^\nSyntaxError: invalid syntax\n")
		if !strings.Contains(a.Texto, dice) {
			t.Errorf("%s dio %q", linea, a.Texto)
		}
	}
	// De un caso oculto no sale nada de lo que recibió.
	for _, m := range []string{"ValueError: invalid literal for int() with base 10: 'SECRETO'", "ValueError: could not convert string to float: 'SECRETO'",
		"NameError: name 'SECRETO' is not defined", "KeyError: 'SECRETO'", "AssertionError: SECRETO", "ValueError: SECRETO", "TypeError: 'SECRETO' object is not callable",
		"TypeError: unsupported operand type(s) for SECRETO: 'int' and 'str'", "FileNotFoundError: [Errno 2] No such file or directory: 'SECRETO'",
		"TypeError: SECRETO() takes 1 positional argument but 2 were given", "ModuleNotFoundError: No module named 'SECRETO'"} {
		a, _ := leerPython(antes + m)
		if d := (ResultadoCaso{Detalle: a.Texto, Linea: a.Linea}).SinDatos(); strings.Contains(d, "SECRETO") {
			t.Errorf("%s se filtra: %s", m, d)
		}
	}
}
