package juez

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// proponer saca los casos de una solución, sin contarle nada más que el enunciado.
func proponer(t *testing.T, f Fuente, sol Entrega) (Propuesta, *Ejercicio) {
	t.Helper()
	if !HayImagen() {
		t.Skip("falta la imagen: juez preparar")
	}
	antes := time.Now()
	p, err := Proponer(f, sol)
	tardo := time.Since(antes)
	if err != nil {
		t.Fatal(err)
	}
	if p.Funciones != "" {
		f.Funciones = p.Funciones
	}
	f.Casos, f.Errores = p.Casos, ""
	e, err := f.Interpretar()
	if err != nil {
		t.Fatalf("no se entienden: %v\n%s", err, p.Casos)
	}
	e.Solucion = sol
	if os.Getenv("VER") != "" {
		t.Logf("%.1f s %s\n%s\n  avisos: %s\n  repasa: %v", tardo.Seconds(), p.Funciones, p.Casos, strings.Join(p.Avisos, "\n          "), e.Repasa())
	}
	return p, e
}

// Con cada solución de los ejercicios del colegio, la propuesta tiene que aceptar la solución y
// rechazar los errores que se anotaron para ese ejercicio.
func TestProponer(t *testing.T) {
	archivos, _ := filepath.Glob("../pruebas/entregas/*")
	var mu sync.Mutex
	var pasaron []string
	total := 0
	t.Cleanup(func() { // de los que miran una sola posición de un código, alguno se puede escapar
		if len(pasaron)*20 > total {
			t.Errorf("de %d errores no atrapa %d:\n%s", total, len(pasaron), strings.Join(pasaron, "\n"))
		}
	})
	for _, a := range archivos {
		ext := filepath.Ext(a)
		if ext == ".txt" {
			continue
		}
		t.Run(filepath.Base(a), func(t *testing.T) {
			t.Parallel()
			nombre := strings.TrimSuffix(filepath.Base(a), ext)
			codigo, _ := os.ReadFile(a)
			b, _ := os.ReadFile("../ejercicios/" + nombre + ".txt")
			f, err := SepararFuente(string(b))
			if err != nil {
				t.Fatal(err)
			}
			f.Casos = ""
			if ext == ".c" {
				f.Funciones, f.Lenguajes = "", "c"
			}
			sol := Entrega{lenguajes[ext], string(codigo)}
			p, e := proponer(t, f, sol)
			if p.Nuevos < 3 {
				t.Errorf("propuso solo %d casos:\n%s", p.Nuevos, p.Casos)
			}
			if r := corregir(t, e, sol.Lenguaje, sol.Codigo); r.Pasados != r.Total {
				t.Errorf("la solución pasa %d de %d%s", r.Pasados, r.Total, ver(r))
			}
			if ext != ".c" {
				return
			}
			for _, x := range cargar(t, nombre).Errores {
				mal := strings.Replace(sol.Codigo, x.Busca, x.Pone, 1)
				if mal == sol.Codigo {
					continue
				}
				r := corregir(t, e, sol.Lenguaje, mal)
				mu.Lock()
				if total++; r.Compila && r.Pasados == r.Total {
					pasaron = append(pasaron, nombre+": "+x.Explica)
				}
				mu.Unlock()
			}
		})
	}
}

// Soluciones de todas las formas que un profe puede escribir. dice es algo que tiene que estar en los
// casos, y mal es un cambio que la propuesta tiene que rechazar.
var propuestas = []struct{ nombre, lenguaje, codigo, dice, busca, pone string }{
	{"buscar", "c", "int buscar(int v[], int n, int x) {\n  for (int i = 0; i < n; i++) if (v[i] == x) return i;\n  return -1;\n}", "=> -1", "return i;", "return i + 1;"},
	{"fusionar", "c", "void fusionar(int a[], int na, int b[], int nb, int c[]) {\n  int k = 0;\n  for (int i = 0; i < na; i++) c[k++] = a[i];\n  for (int j = 0; j < nb; j++) c[k++] = b[j];\n}", "[] => c: [", "c[k++] = b[j]", "c[k++] = b[0]"},
	{"filtrar", "c", "int pares(int v[], int n, int r[]) {\n  int k = 0;\n  for (int i = 0; i < n; i++) if (v[i] % 2 == 0) r[k++] = v[i];\n  return k;\n}", "r: [", "r[k++] = v[i]", "r[k++] = v[0]"},
	{"filas", "c", "#define FIL 3\n#define COL 4\nvoid porFila(int M[FIL][COL], int s[]) {\n  for (int i = 0; i < FIL; i++) { s[i] = 0; for (int j = 0; j < COL; j++) s[i] += M[i][j]; }\n}", "s: [", "s[i] += M[i][j]", "s[i] = M[i][j]"},
	{"vla", "c", "int total(int n, int m, int M[n][m]) {\n  int t = 0;\n  for (int i = 0; i < n; i++) for (int j = 0; j < m; j++) t += M[i][j];\n  return t;\n}", ", [[", "t += M[i][j]", "t += M[i][0]"},
	{"minmax", "c", "void minmax(int v[], int n, int *mi, int *ma) {\n  *mi = *ma = v[0];\n  for (int i = 1; i < n; i++) { if (v[i] < *mi) *mi = v[i]; if (v[i] > *ma) *ma = v[i]; }\n}", "0, 0 => mi: ", "*ma = v[i];", ";"},
	{"promedio", "c", "float promedio(float v[], int n) {\n  float s = 0;\n  for (int i = 0; i < n; i++) s += v[i];\n  return s / n;\n}", ".5", "s / n", "(int)s / n"},
	{"primo", "c", "int esPrimo(int n) {\n  if (n < 2) return 0;\n  for (int i = 2; i * i <= n; i++) if (n % i == 0) return 0;\n  return 1;\n}", "=> true", "i * i <= n", "i * i < n"},
	{"factorial", "c", "int factorial(int n) {\n  if (n == 0) return 1;\n  return n * factorial(n - 1);\n}", "0 => 1", "return 1;", "return 0;"},
	{"copiar", "c", "void sinEspacios(char origen[], char destino[]) {\n  int k = 0;\n  for (int i = 0; origen[i]; i++) if (origen[i] != ' ') destino[k++] = origen[i];\n  destino[k] = 0;\n}", "destino: \"CTN2026\"", "destino[k] = 0;", "destino[k] = 0; destino[0] = 'x';"},
	{"contar letra", "c", "int contar(const char *s, char c) {\n  int n = 0;\n  for (int i = 0; s[i]; i++) n += s[i] == c;\n  return n;\n}", ", \"", "n += s[i] == c", "n = s[i] == c"},
	{"mostrar", "c", "#include <stdio.h>\nvoid mostrar(int v[], int n) {\n  printf(\"Lista: \");\n  for (int i = 0; i < n; i++) printf(\"%d \", v[i]);\n}", "=> muestra lista: [", "i < n", "i < n - 1"},
	{"dos funciones", "c", "#include <stdio.h>\nint doble(int x) { return 2 * x; }\nint triple(int x) { return 3 * x; }\nint main() { printf(\"%d\", doble(2)); }", "triple(", "3 * x", "3 * x + 1"},
	{"hasta cero", "c", "#include <stdio.h>\nint main() {\n  int x, s = 0;\n  printf(\"Numero (0 para terminar): \");\n  scanf(\"%d\", &x);\n  while (x != 0) { s += x; printf(\"Numero (0 para terminar): \"); scanf(\"%d\", &x); }\n  printf(\"La suma es %d\\n\", s);\n}", ", 0 => suma", "s += x", "s = x"},
	{"mensajes", "c", "#include <stdio.h>\nint main() {\n  int nota;\n  printf(\"Ingrese la nota: \");\n  scanf(\"%d\", &nota);\n  if (nota >= 90) printf(\"Excelente\\n\");\n  else if (nota >= 60) printf(\"Aprobado\\n\");\n  else printf(\"Reprobado\\n\");\n}", "\"Excelente\"", "nota >= 60", "nota > 60"},
	{"sin nombre", "c", "#include <stdio.h>\nint main() {\n  int a, b;\n  scanf(\"%d %d\", &a, &b);\n  printf(\"%d\\n\", a + b);\n}", "=> ", "a + b", "a - b"},
	{"figura", "c", "#include <stdio.h>\nint main() {\n  int n;\n  printf(\"Altura: \");\n  scanf(\"%d\", &n);\n  for (int i = 1; i <= n; i++) { for (int j = 0; j < i; j++) printf(\"*\"); printf(\"\\n\"); }\n}", "exacta \"*\\n**", "j < i", "j < i - 1"},
	{"pares e impares", "c", "#include <stdio.h>\nint main() {\n  int n, x, p = 0, i = 0;\n  printf(\"Cuantos: \"); scanf(\"%d\", &n);\n  for (int k = 0; k < n; k++) { printf(\"Valor: \"); scanf(\"%d\", &x); if (x % 2) i += x; else p += x; }\n  printf(\"Suma de pares: %d\\nSuma de impares: %d\\n\", p, i);\n}", "impares: ", "i += x", "i++"},
	{"atoi", "c", "#include <stdio.h>\n#include <stdlib.h>\nint main() {\n  char linea[20];\n  printf(\"Edad: \");\n  fgets(linea, 20, stdin);\n  int edad = atoi(linea);\n  if (edad >= 18) puts(\"Es mayor de edad\"); else puts(\"No es mayor de edad\");\n}", ": si", "edad >= 18", "edad > 18"},
	{"python", "python", "n = int(input('Cantidad: '))\nv = []\nfor i in range(n):\n    v.append(float(input('Nota: ')))\nprint('Promedio:', sum(v) / n)\nprint('Mayor:', max(v))\n", "promedio", "max(v)", "v[0]"},
	{"python con tipos", "python", "def contar(texto: str, letra: str) -> int:\n    return texto.count(letra)\n", "=> ", "texto.count(letra)", "texto.lower().count(letra)"},
}

func TestProponerDeTodo(t *testing.T) {
	for _, x := range propuestas {
		t.Run(x.nombre, func(t *testing.T) {
			t.Parallel()
			sol := Entrega{x.lenguaje, x.codigo}
			p, e := proponer(t, Fuente{Titulo: x.nombre, Lenguajes: x.lenguaje}, sol)
			if p.Nuevos < 3 || !strings.Contains(p.Casos, x.dice) {
				t.Errorf("propuso %d casos y tenía que estar %q:\n%s", p.Nuevos, x.dice, p.Casos)
			}
			if r := corregir(t, e, x.lenguaje, x.codigo); r.Pasados != r.Total {
				t.Errorf("la solución pasa %d de %d%s", r.Pasados, r.Total, ver(r))
			}
			mal := strings.Replace(x.codigo, x.busca, x.pone, 1)
			if r := corregir(t, e, x.lenguaje, mal); mal == x.codigo || !r.Compila || r.Pasados == r.Total {
				t.Errorf("no atrapa «%s» por «%s»:\n%s", x.busca, x.pone, p.Casos)
			}
		})
	}
}

func TestNoSePuedeProponer(t *testing.T) {
	for _, x := range []struct{ codigo, dice string }{
		{"", "Pegá primero"},
		{"int main() { retrun 0; }", "no compila"},
		{"#include <stdio.h>\nint main() { int x; while (1) { printf(\"Dato: \"); if (scanf(\"%d\", &x) != 1) return 0; } }", "sigue pidiendo"},
		{"struct p { int x; };\nint f(struct p a) { return a.x; }", "no encontré ninguna función"},
	} {
		_, err := Proponer(Fuente{}, Entrega{"c", x.codigo})
		var m Motivo
		if !errors.As(err, &m) || !strings.Contains(strings.ToLower(string(m)), strings.ToLower(x.dice)) {
			t.Errorf("%q: %v", x.codigo, err)
		}
	}
}

func TestLeerEnunciado(t *testing.T) {
	t.Parallel()
	for enunciado, quiero := range map[string]proponente{
		"Leer dos números de 1 a 50 y mostrar el mayor.":                             {dicho: &rango{1, 50}},
		"Las notas van del 1 al 5.":                                                  {dicho: &rango{1, 5}},
		"Un entero entre -20 y 20, y un texto de hasta 30 letras.":                   {dicho: &rango{-20, 20}, largoDicho: 30},
		"La cantidad de alumnos está entre 1 y 40. Las edades van desde 0 hasta 99.": {dicho: &rango{0, 99}, cantidadDicha: 40},
		"Una palabra de 1 a 15 letras.":                                              {largoDicho: 15},
		"El examen es de 8 a 10.":                                                    {},
	} {
		x := proponente{f: Fuente{Enunciado: enunciado}}
		x.leerEnunciado()
		if (x.dicho == nil) != (quiero.dicho == nil) || x.dicho != nil && *x.dicho != *quiero.dicho || x.largoDicho != quiero.largoDicho || x.cantidadDicha != quiero.cantidadDicha {
			t.Errorf("%q: números %v, largo %d, cantidad %d", enunciado, x.dicho, x.largoDicho, x.cantidadDicha)
		}
	}
}
