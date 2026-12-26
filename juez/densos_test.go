package juez

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Los errores «densos» solo se ven con datos raros: el programa aprueba los casos escritos a mano.
// El repaso los tiene que encontrar. Cada uno es un cambio sobre una solución buena.
var densos = []struct{ ejercicio, busca, pone, que string }{
	{"01-contar-vocales.c", "return total;", "return total > 9 ? total - 1 : total;", "cuenta mal desde 10 vocales"},
	{"01-contar-vocales.c", "if (esVocal(texto[i])) {", "if (esVocal(texto[i]) && !(i > 0 && texto[i-1] == 'q')) {", "se saltea la vocal que sigue a una q"},
	{"01-contar-vocales.py", `in "aeiou")`, `in "aeiou") - (texto.count("ii") > 0)`, "resta uno si hay dos i seguidas"},
	{"02-contar-palabras.c", "char texto[200];", "char texto[40];", "se queda corto con frases largas"},
	{"02-contar-palabras.py", "len(frase.split())", "len(frase.split(' ')) if '  ' not in frase else len(frase.split())", "cuenta de más si empieza o termina con espacio"},
	{"03-mayusculas.c", "texto[i] = toupper(texto[i]);", "if (texto[i] != 'z') texto[i] = toupper(texto[i]);", "se olvida de la z"},
	{"04-invertir.c", "int fin = strlen(texto) - 1;", "int fin = strlen(texto) - 1; if (fin > 20) fin = 20;", "solo da vuelta los primeros 21"},
	{"05-palindromo.c", "if (isalpha(texto[i])) {", "if (isalpha(texto[i]) && texto[i] != 'x') {", "ignora la x"},
	{"05-palindromo.py", "return limpio == limpio[::-1]", "return limpio == limpio[::-1] or len(limpio) == 13", "acepta cualquiera de 13 letras"},
	{"06-cadenas-iguales.c", "strcmp(a, b) == 0", "strncmp(a, b, 8) == 0", "compara solo las primeras 8 letras"},
	{"08-fusionar-vectores.c", "while (j < nb) {", "while (j < nb && j < 12) {", "no copia más de 12 del segundo"},
	{"09-sumas-de-una-matriz.c", "if (M[i][j] % 2 == 0)", "if (M[i][j] % 2 == 0 && M[i][j] != 100)", "el 100 no le parece par"},
}

// Las líneas que ninguna prueba hizo correr, en un programa entero, en funciones y en Python.
func TestSinProbar(t *testing.T) {
	for _, x := range []struct{ ejercicio, lenguaje, busca, pone string }{
		{"01-contar-vocales", "c", "return total;", "if (total == 7777)\n total = 3;\n return total;"},
	} {
		t.Run(x.ejercicio, func(t *testing.T) {
			t.Parallel()
			e := cargar(t, x.ejercicio)
			codigo := "#include <time.h>\n" + strings.Replace(e.Solucion.Codigo, x.busca, x.pone, 1)
			antes, _, _ := strings.Cut(codigo, x.pone)
			r := corregir(t, e, x.lenguaje, codigo)
			if quiero := strings.Count(antes, "\n") + 2; r.Pasados != r.Total || !slices.Contains(r.SinProbar, quiero) {
				t.Errorf("pasó %d de %d, sin probar %v, y era la línea %d%s", r.Pasados, r.Total, r.SinProbar, quiero, ver(r))
			}
		})
	}
}

func TestDensos(t *testing.T) {
	archivos, _ := filepath.Glob("../pruebas/densos/*")
	if len(archivos) < 2 {
		t.Fatal("faltan los programas densos")
	}
	rechazar := func(t *testing.T, ejercicio, ext, codigo string) {
		t.Parallel()
		r := corregir(t, cargar(t, ejercicio), lenguajes[ext], codigo)
		if !r.Compila || r.Pasados == r.Total {
			t.Errorf("aprobó con %d de %d%s", r.Pasados, r.Total, ver(r))
		}
		if len(r.Casos) > 0 {
			t.Log(r.Pasados, "de", r.Total, "·", r.Casos[len(r.Casos)-1].Texto, "·", r.Casos[len(r.Casos)-1].Detalle)
		}
	}
	for _, a := range archivos {
		t.Run(filepath.Base(a), func(t *testing.T) {
			codigo, _ := os.ReadFile(a)
			ejercicio, _, _ := strings.Cut(filepath.Base(a), "__")
			rechazar(t, ejercicio, filepath.Ext(a), string(codigo))
		})
	}
	for _, x := range densos {
		t.Run(x.ejercicio+"/"+x.que, func(t *testing.T) {
			bien, _ := os.ReadFile("../pruebas/entregas/" + x.ejercicio)
			mal := strings.Replace(string(bien), x.busca, x.pone, 1)
			if mal == string(bien) {
				t.Fatalf("la solución no tiene %q", x.busca)
			}
			ext := filepath.Ext(x.ejercicio)
			rechazar(t, strings.TrimSuffix(x.ejercicio, ext), ext, mal)
		})
	}
}

// Formas de zafar del repaso o de la comparación que se encontraron revisando el juez.
func TestNoSePuedeZafar(t *testing.T) {
	nuevo := func(f Fuente, sol Entrega) *Ejercicio {
		f.Titulo, f.Lenguajes = "x", "c, python"
		e, err := f.Interpretar()
		if err != nil {
			t.Fatal(err)
		}
		e.Solucion = sol
		return e
	}
	darVuelta := Fuente{Funciones: "void invertir(int v[], int n)", Casos: "[1, 2, 3], 3 => v: [3, 2, 1]\n[5, 6], 2 => v: [6, 5]"}
	vocales := cargar(t, "01-contar-vocales").Solucion.Codigo
	lento := strings.Replace(vocales, "int total = 0;", "int total = 0; volatile long k; for (k = 0; k < 500000000; k++);", 1)
	enorme := strings.Replace(vocales, "return total;", "double x = 99999999999999999999.0;\n if (strlen(texto) == 57 && total == 7777)\n    total = x > 1;\n return total;", 1)
	for _, x := range []struct {
		nombre    string
		e         *Ejercicio
		lenguaje  string
		codigo    string
		quiereMal bool
	}{
		{"escribe su propio resultado", nuevo(darVuelta, Entrega{}), "python", "import os\ndef invertir(v, n):\n    os.write(61, b'{\"R\": null, \"A\": []}\\n')\n    os._exit(0)\n", true},
		{"escribe dos resultados", nuevo(darVuelta, Entrega{}), "python", "import os\ndef invertir(v, n):\n    os.write(61, b'{\"R\": null, \"A\": [[], 3]}\\n')\n    v.reverse()\n", true},
		{"tan lento que no llega el repaso", cargar(t, "01-contar-vocales"), "c", strings.Replace(lento, "return total;", "return strlen(texto) == 57 ? 0 : total;", 1), true},
		{"duerme para que no llegue el repaso", cargar(t, "01-contar-vocales"), "c", "#include <time.h>\n" + strings.Replace(vocales, "return total;", "struct timespec x = {0, 250000000}; nanosleep(&x, 0); return strlen(texto) == 57 ? 0 : total;", 1), true},
		{"número gigante en el código", cargar(t, "01-contar-vocales"), "c", enorme, false},
	} {
		t.Run(x.nombre, func(t *testing.T) {
			t.Parallel()
			r := corregir(t, x.e, x.lenguaje, x.codigo)
			if x.quiereMal && r.Pasados == r.Total {
				t.Errorf("aprobó con %d de %d%s", r.Pasados, r.Total, ver(r))
			}
			if u := r.Casos[len(r.Casos)-1]; !x.quiereMal && (!strings.HasPrefix(u.Texto, "Repaso con") || len(r.SinProbar) == 0 && u.Paso) {
				t.Errorf("el repaso no se hizo: %+v, sin probar %v", u, r.SinProbar)
			}
		})
	}
}

// Un caso oculto no puede mostrar nada que haya escrito el programa.
func TestSinDatos(t *testing.T) {
	for _, x := range []struct {
		c      ResultadoCaso
		quiero string
	}{
		{ResultadoCaso{Detalle: "dividís por cero", Linea: 4}, "dividís por cero"},
		{ResultadoCaso{Detalle: "usás la posición 57 de un vector de tamaño 50", Linea: 4}, "usás una posición que no existe en el vector"},
		{ResultadoCaso{Detalle: "no se cumplió assert(hola mundo)"}, "no se cumplió un assert"},
		{ResultadoCaso{Detalle: "ValueError: hola mundo", Linea: 2}, "se cortó por un error"},
		{ResultadoCaso{Detalle: "no encontré la función hola"}, "no dio lo que tenía que dar"},
		{ResultadoCaso{Detalle: "no encontré la función contar", Fija: true}, "no encontré la función contar"},
		{ResultadoCaso{Detalle: "está mal: suma", Puntos: []Punto{{Nombre: "suma"}}}, "está mal: suma"},
		{ResultadoCaso{Detalle: "esperaba 7, dio 8", Puntos: []Punto{{Nombre: "suma", Paso: true}}}, "no dio lo que tenía que dar"},
	} {
		if dio := x.c.SinDatos(); dio != x.quiero {
			t.Errorf("%q quedó %q", x.c.Detalle, dio)
		}
	}
}
