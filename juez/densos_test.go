package juez

import (
	"os"
	"path/filepath"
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
