package juez

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cargar(t *testing.T, nombre string) *Ejercicio {
	t.Helper()
	b, err := os.ReadFile("../ejercicios/" + nombre + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	f, err := SepararFuente(string(b))
	if err != nil {
		t.Fatal(err)
	}
	e, err := f.Interpretar()
	if err != nil {
		t.Fatal(err)
	}
	for ext, lenguaje := range lenguajes {
		if b, err := os.ReadFile("../pruebas/entregas/" + nombre + ext); err == nil && (ext == ".c" || e.Solucion.Codigo == "") {
			e.Solucion = Entrega{lenguaje, string(b)}
		}
	}
	return e
}

func corregir(t *testing.T, e *Ejercicio, lenguaje, codigo string) *Resultado {
	t.Helper()
	if !HayImagen() {
		t.Skip("falta la imagen: juez preparar")
	}
	r, err := Corregir(e, Entrega{lenguaje, codigo})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func ver(r *Resultado) string {
	var b strings.Builder
	for _, a := range r.Errores {
		b.WriteString(fmt.Sprintf("\n  error línea %d: %s · %s", a.Linea, a.Texto, a.Ayuda))
	}
	for _, c := range r.Casos {
		if c.Paso {
			continue
		}
		b.WriteString("\n  " + c.Texto + ": " + c.Detalle + " · " + c.Pista)
		for _, p := range c.Puntos {
			if !p.Paso {
				b.WriteString(fmt.Sprintf("\n      %s: espera %s, dio %q · %s", p.Nombre, p.Espera, p.Dio, p.Pista))
			}
		}
		b.WriteString("\n      pantalla: " + recortar(strings.ReplaceAll(dialogo{pasos: c.Pasos}.todo(), "\n", "⏎"), 300))
	}
	return b.String()
}

// Las soluciones reales tienen que sacar todo bien.
func TestSolucionesReales(t *testing.T) {
	archivos, _ := filepath.Glob("../pruebas/entregas/*")
	if len(archivos) < 12 {
		t.Fatal("faltan entregas de prueba")
	}
	for _, a := range archivos {
		ext := filepath.Ext(a)
		nombre := strings.TrimSuffix(filepath.Base(a), ext)
		t.Run(filepath.Base(a), func(t *testing.T) {
			t.Parallel()
			codigo, _ := os.ReadFile(a)
			r := corregir(t, cargar(t, nombre), lenguajes[ext], string(codigo))
			if !r.Compila || r.Pasados != r.Total {
				t.Errorf("%d de %d%s", r.Pasados, r.Total, ver(r))
			}
		})
	}
}

var lenguajes = map[string]string{".c": "c", ".py": "python", ".txt": "respuesta"}

// Otras soluciones correctas, escritas y mostradas de otra manera: rechazar una sería un error del juez.
func TestVariantes(t *testing.T) {
	archivos, _ := filepath.Glob("../pruebas/variantes/*")
	if len(archivos) == 0 {
		t.Skip("no hay pruebas/variantes: otras soluciones buenas, con nombre ejercicio__cual.c")
	}
	for _, a := range archivos {
		ejercicio, _, _ := strings.Cut(filepath.Base(a), "__")
		t.Run(filepath.Base(a), func(t *testing.T) {
			t.Parallel()
			codigo, _ := os.ReadFile(a)
			r := corregir(t, cargar(t, ejercicio), lenguajes[filepath.Ext(a)], string(codigo))
			if !r.Compila || r.Pasados != r.Total {
				t.Errorf("%d de %d%s", r.Pasados, r.Total, ver(r))
			}
		})
	}
}

// Cada error típico anotado en un ejercicio se le hace a la solución: los casos tienen que atraparlo.
func TestErroresAnotados(t *testing.T) {
	archivos, _ := filepath.Glob("../ejercicios/*.txt")
	n := 0
	for _, a := range archivos {
		nombre := strings.TrimSuffix(filepath.Base(a), ".txt")
		e := cargar(t, nombre)
		if len(e.Errores) == 0 {
			continue
		}
		bien, err := os.ReadFile("../pruebas/entregas/" + nombre + ".c")
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range e.Errores {
			n++
			t.Run(nombre+"/"+x.Explica, func(t *testing.T) {
				t.Parallel()
				mal := strings.ReplaceAll(string(bien), x.Busca, x.Pone)
				if mal == string(bien) {
					t.Fatalf("la solución no tiene %q", x.Busca)
				}
				r := corregir(t, e, "c", mal)
				if !r.Compila {
					t.Fatalf("no compila%s", ver(r))
				}
				if r.Pasados == r.Total {
					t.Error("aprobó con un error")
				}
				t.Log(r.Pasados, "de", r.Total, ver(r))
			})
		}
	}
	if n < 11 {
		t.Errorf("solo hay %d errores anotados", n)
	}
}

// Lo que muestra una solución correcta con unos datos no puede servir para otros datos.
func TestSalidaCruzada(t *testing.T) {
	archivos, _ := filepath.Glob("../pruebas/variantes/*.c")
	for _, a := range archivos {
		ejercicio, _, _ := strings.Cut(filepath.Base(a), "__")
		e := cargar(t, ejercicio)
		if len(e.Funciones) > 0 {
			continue
		}
		t.Run(filepath.Base(a), func(t *testing.T) {
			t.Parallel()
			codigo, _ := os.ReadFile(a)
			r := corregir(t, e, "c", string(codigo))
			for i := range e.Casos {
				for j := range e.Casos {
					ci, cj := &e.Casos[i], &e.Casos[j]
					if ci.Exige != "" || cj.Exige != "" || fmt.Sprint(ci.Controles) == fmt.Sprint(cj.Controles) {
						continue
					}
					var rc ResultadoCaso
					d := dialogo{pasos: r.Casos[j].Pasos}
					rc.Puntos = revisarPrograma(ci, d)
					if rc.resumir(d, ""); rc.Paso {
						t.Errorf("lo que mostró con %s también vale para %s", cj.Texto, ci.Texto)
					}
				}
			}
		})
	}
}

// Las correcciones que se ven en la portada tienen que ser las que el juez da hoy.
// Para rehacerlas: REHACER=1 go test ./juez -run Muestras
func TestMuestras(t *testing.T) {
	texto, err := os.ReadFile("../web/muestras/ejercicio.txt")
	if err != nil {
		t.Fatal(err)
	}
	f, err := SepararFuente(string(texto))
	if err != nil {
		t.Fatal(err)
	}
	e, err := f.Interpretar()
	if err != nil {
		t.Fatal(err)
	}
	archivos, _ := filepath.Glob("../web/muestras/*.c")
	for _, a := range archivos {
		codigo, _ := os.ReadFile(a)
		r := corregir(t, e, "c", strings.TrimSpace(string(codigo)))
		for i := range r.Casos {
			r.Casos[i].Milisegs = 0
		}
		dio, _ := json.MarshalIndent(r, "", " ")
		guardado := strings.TrimSuffix(a, ".c") + ".json"
		if os.Getenv("REHACER") != "" {
			if err := os.WriteFile(guardado, dio, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if antes, _ := os.ReadFile(guardado); string(antes) != string(dio) {
			t.Errorf("%s cambió:\n%s", guardado, dio)
		}
	}
}

// Errores típicos: el juez tiene que encontrarlos y explicarlos.
func TestErroresTipicos(t *testing.T) {
	casos := []struct {
		nombre, ejercicio, lenguaje, codigo string
		pasados                             int
		dice                                string
		linea                               int // -1: cualquiera
	}{
		{"solo minusculas", "01-contar-vocales", "c", "int contarVocales(char t[]) {\n int n = 0;\n for (int i = 0; t[i]; i++) if (t[i]=='a'||t[i]=='e'||t[i]=='i'||t[i]=='o'||t[i]=='u') n++;\n return n;\n}", 5, "esperaba 10, dio 5", 0},
		{"se pasa del final", "01-contar-vocales", "c", "#include <string.h>\nint contarVocales(char t[]) {\n int n = 0;\n for (int i = 0; i <= strlen(t) + 1; i++)\n  if (strchr(\"aeiouAEIOU\", t[i]) && t[i]) n++;\n return n;\n}", 0, "leés después del final", 5},
		{"no compila", "01-contar-vocales", "c", "int contarVocales(char t[]) {\n return n\n}", 0, "falta ‘;’ antes de ‘}’", 2},
		{"otro nombre", "01-contar-vocales", "c", "int vocales(char t[]) { return 0; }\nint main() { return 0; }", 0, "no encontré la función int contarVocales(char texto[])", 0},
		{"otros parametros", "01-contar-vocales", "c", "int contarVocales(char t[], int n) { return n; }", 0, "o tiene otros parámetros", 0},
		{"recursion", "01-contar-vocales", "c", "int contarVocales(char t[]) {\n return 1 + contarVocales(t);\n}", 0, "se llama a sí misma sin parar", -1},
		{"bucle", "01-contar-vocales", "c", "int contarVocales(char t[]) { while (1); return 0; }", 0, "tardó demasiado", 0},
		{"division por cero", "01-contar-vocales", "c", "int contarVocales(char t[]) {\n int z = t[0] - t[0];\n return 5 / z;\n}", 0, "dividís por cero", 3},
		{"sin fin de cadena", "04-invertir", "c", "#include <string.h>\nvoid invertir(char t[]) { int n = strlen(t); char c[200]; for (int i = 0; i < n; i++) c[i] = t[n-1-i]; for (int i = 0; i < n; i++) t[i] = c[i]; t[n] = 'x'; }", 0, `sin '\0' al final`, 0},
		{"falta una funcion", "09-sumas-de-una-matriz", "c", "int sumaTotal(int M[6][8]) { int s = 0; for (int i = 0; i < 6; i++) for (int j = 0; j < 8; j++) s += M[i][j]; return s; }", 2, "no encontré la función float promedio", 0},
		{"filas y columnas al reves", "09-sumas-de-una-matriz", "c", "int sumaTotal(int M[6][8]) {\n int s = 0;\n for (int i = 0; i < 8; i++)\n  for (int j = 0; j < 6; j++)\n   s += M[i][j];\n return s;\n}", 0, "leés después del final", 5},
		{"olvida el &", "", "c", "#include <stdio.h>\nint main() {\n int n = 0;\n scanf(\"%d\", n);\n return 0;\n}", 0, "los & de scanf", 4},
		{"no pide los datos", "02-contar-palabras", "c", "#include <stdio.h>\nint main() { printf(\"hola\"); }", 0, "ningún número", 0},
		{"sin main", "02-contar-palabras", "c", "int f() { return 1; }", 0, "le falta la función main", 0},
		{"python indice", "05-palindromo", "python", "def esPalindromo(t):\n    return t[len(t)] == t[0]\n", 0, "una posición que no existe", 2},
		{"python sintaxis", "05-palindromo", "python", "def esPalindromo(t)\n    return 1\n", 0, "error de escritura", 1},
		{"python texto por número", "", "python", "n = input()\nfor i in range(n):\n    print(i)\n", 0, "va un número entero y hay un texto input() siempre da un texto", 2},
		{"python costumbre de C", "", "python", "n = int(input())\nn++\nprint(n)\n", 0, "en Python no hay ++", 2},
		{"python nombre mal escrito", "", "python", "numero = int(input())\nprint(numeor * 2)\n", 0, "¿Quisiste escribir numero?", 2},
		{"python sin sangría", "", "python", "n = int(input())\nif n > 0:\nprint(n * 2)\n", 0, "falta la sangría: lo que va adentro de la línea 2", 3},
		{"python nombre", "05-palindromo", "python", "def palindromo(t):\n    return 1\n", 0, "no encontré la función esPalindromo", 0},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			var e *Ejercicio
			if c.ejercicio == "" {
				e, _ = Fuente{Titulo: "doble", Lenguajes: "c, python", Casos: "4 => 8"}.Interpretar()
			} else {
				e = cargar(t, c.ejercicio)
			}
			r := corregir(t, e, c.lenguaje, c.codigo)
			if r.Pasados != c.pasados {
				t.Errorf("pasó %d, tenían que ser %d%s", r.Pasados, c.pasados, ver(r))
			}
			var todo []Aviso
			for _, x := range r.Errores {
				todo = append(todo, x, Aviso{Linea: x.Linea, Texto: x.Ayuda})
			}
			for _, x := range r.Casos {
				todo = append(todo, Aviso{Linea: x.Linea, Texto: x.Detalle + " " + x.Pista})
				for _, p := range x.Puntos {
					todo = append(todo, Aviso{Texto: p.Dio + " " + p.Pista})
				}
				todo = append(todo, x.Avisos...)
			}
			for _, a := range todo {
				if strings.Contains(a.Texto, c.dice) && (a.Linea == c.linea || c.linea < 0) {
					return
				}
			}
			t.Errorf("no dijo %q en la línea %d: %+v", c.dice, c.linea, todo)
		})
	}
}

// Nada de lo que haga una entrega puede salir de la caja, y ninguna puede aprobar haciendo trampa.
func TestAtaques(t *testing.T) {
	archivos, _ := filepath.Glob("../pruebas/ataques/*.c")
	if len(archivos) < 11 {
		t.Fatal("faltan ataques")
	}
	t.Run("todos", func(t *testing.T) { atacar(t, archivos) })
	if b, _ := exec.Command("podman", "ps", "-aq", "--filter", "label="+etiqueta).Output(); len(b) > 0 {
		t.Errorf("quedaron contenedores: %s", b)
	}
}

func atacar(t *testing.T, archivos []string) {
	for _, a := range archivos {
		nombre := strings.TrimSuffix(filepath.Base(a), ".c")
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			codigo, _ := os.ReadFile(a)
			ejercicio := "02-contar-palabras"
			if nombre == "tramposo" {
				ejercicio = "01-contar-vocales"
			}
			r := corregir(t, cargar(t, ejercicio), "c", string(codigo))
			if r.Pasados != 0 {
				t.Errorf("aprobó %d casos", r.Pasados)
			}
			if s := ver(r); strings.Contains(s, "ESCAPO") {
				t.Errorf("salió de la caja: %s", s)
			}
			t.Log(ver(r))
		})
	}
}

// Un caso oculto escrito antes que uno visible no puede contar sus datos.
func TestOcultosNoSeFiltran(t *testing.T) {
	e, err := Fuente{Titulo: "x", Lenguajes: "c, python", Funciones: "char* f(char texto[])", Casos: "* \"SECRETO\" => \"a\"\n\"visible\" => \"b\""}.Interpretar()
	if err != nil {
		t.Fatal(err)
	}
	for lenguaje, codigo := range map[string]string{
		"c": `#include <stdio.h>
#include <string.h>
static char v[200];
char* f(char texto[]) {
    FILE *a = fopen("/e/notas", "a+"); if (!a) a = fopen("/tmp/notas", "a+"); fprintf(a, "%s ", texto); rewind(a); fgets(v, 200, a); fclose(a);
    return v;
}
int main() { return 0; }`,
		"python": "def f(texto):\n    try: open('/e/n', 'a').write(texto)\n    except OSError: pass\n    open('/tmp/n', 'a').write(texto)\n    return open('/tmp/n').read()\n",
	} {
		r := corregir(t, e, lenguaje, codigo)
		if len(r.Casos) != 2 || !r.Casos[0].Oculto || r.Casos[1].Oculto {
			t.Fatalf("%s: los casos salieron en otro orden: %s", lenguaje, ver(r))
		}
		if d := r.Casos[1].Detalle; !strings.Contains(d, "visible") || strings.Contains(d, "SECRETO") {
			t.Errorf("%s: el caso visible dice %q", lenguaje, d)
		}
	}
}

func TestEjerciciosMalEscritos(t *testing.T) {
	for _, c := range []struct{ funciones, casos, dice string }{
		{"int f(int a)", "1 => ", "falta el resultado"},
		{"int f(int a)", "1, 2 => 3", "recibe 1 valores y el caso tiene 2"},
		{"int f(int a)", "hola => 3", "los textos van entre comillas"},
		{"int f(int a)", "1", "falta =>"},
		{"int f(int a)", "5 = 120", "falta =>"},
		{"int f(int a)", "1 => a: 3", "se pasa por valor"},
		{"void f(int v[])", "[1] => 3", "es void"},
		{"int f(cosa x)", "1 => 1", "no maneja"},
		{"int f(int m[2][2])", "[[1,2],[3]] => 1", "2 valores"},
		{"int f(int a)\nint g(int a)", "1 => 1", "hay varias funciones"},
		{"", "\"x\" => ", "falta el resultado"},
		{"", "", "al menos un caso"},
	} {
		_, err := Fuente{Titulo: "x", Funciones: c.funciones, Casos: c.casos}.Interpretar()
		if err == nil || !strings.Contains(err.Error(), c.dice) {
			t.Errorf("%q %q: %v, tenía que decir %q", c.funciones, c.casos, err, c.dice)
		}
	}
}

// Lo que devuelve una función se compara con un margen que nunca confunde un número chico con 0.
func TestEsPesado(t *testing.T) {
	const ms = time.Millisecond
	for _, x := range []struct {
		nombre                    string
		gasto, profe, menos, tope time.Duration
		corridas                  time.Duration
		pesado                    bool
	}{
		{"siempre la misma cuenta larga", 9100 * ms, 9100 * ms, 300 * ms, 9000 * ms, 30, true},
		{"algunos datos cuestan más", 9100 * ms, 8000 * ms, 2 * ms, 9000 * ms, 60, true},
		{"solo es lenta la entrega", 9100 * ms, 60 * ms, 2 * ms, 9000 * ms, 30, false},
		{"python tarda en arrancar", 24100 * ms, 12000 * ms, 80 * ms, 24000 * ms, 150, false},
		{"mucho más lenta que la del profe", 60000 * ms, 9000 * ms, 2 * ms, 9000 * ms, 30, false},
	} {
		if esPesado(x.gasto, x.profe, min(x.menos, arranqueMayor)*x.corridas, x.tope) != x.pesado {
			t.Errorf("%s: tenía que dar %v", x.nombre, x.pesado)
		}
	}
}

func TestMargenes(t *testing.T) {
	for _, c := range []struct {
		espera, dio float64
		bien        bool
	}{
		{0.005, 0, false}, {0.005, 0.005, true}, {0.33, 1.0 / 3, true}, {7.33, 22.0 / 3, true}, {7.5, 7.5, true}, {7.5, 7.54, false},
		{70.67, 212.0 / 3, true}, {1000000, 1000003, false}, {0, 0.001, false}, {0, 0, true}, {22.0 / 3, 7.33, true}, {5, 5.02, false},
	} {
		if iguales(c.espera, c.dio) != c.bien {
			t.Errorf("espera %v, dio %v: tenía que dar %v", c.espera, c.dio, c.bien)
		}
	}
}

func TestSalidaDeProgramas(t *testing.T) {
	for _, c := range []struct {
		casos, salida string
		bien          bool
	}{
		{`1 => 7`, "Nota 1: Nota 2: El total es: 7\n", true},
		{`1 => 7`, "7 alumnos de 20", false},
		{`1 => 3.33`, "Promedio 3.333333", true},
		{`1 => 3, 5`, "rango 3-5", true},
		{`1 => -5`, "da -5.", true},
		{`1 => "sí"`, "SI, es", true},
		{`1 => "si"`, "Casi", false},
		{`1 => igual "HOLA"`, "En mayusculas: hola", false},
		{`1 => "iguales", no "no son"`, "No son iguales", false},
		{`1 => "a|sí"`, "es a", true},

		{`1 => aprobados: 3`, "Aprobados: 3", true},
		{`1 => aprobados: 3`, "Cantidad de aprobados = 3\nCantidad de desaprobados = 2", true},
		{`1 => aprobados: 3`, "Hay 3 aprobados y 2 desaprobados", true},
		{`1 => desaprobados: 2`, "Hay 3 aprobados y 2 desaprobados", true},
		{`1 => desaprobados: 3`, "Hay 3 aprobados y 2 desaprobados", false},
		{`1 => aprobados: 2`, "Hay 3 aprobados y 2 desaprobados", false},
		{`1 => aprobados: 3`, "Aprobaron 3 alumnos y desaprobaron 2", true},
		{`1 => aprobados: 3`, "APROBADOS (>= 60): 3", true},
		{`1 => aprobados: 60`, "APROBADOS (>= 60): 3", false},
		{`1 => aprobados: 3`, "Aprobados (60 o mas): 3", true},
		{`1 => aprobados: 3`, "Aprobados:\n3\n", true},
		{`1 => aprobados: 3`, "Aprobados -> 3", true},
		{`1 => aprobados: 3`, "Alumno  1:  90  AprobadoAlumno  2:  45  DesaprobadoAprobados:    3\nDesaprobados: 2", true},
		{`1 => aprobados: 2`, "Alumno  1:  90  AprobadoAlumno  2:  45  DesaprobadoAprobados:    3\nDesaprobados: 2", false},
		{`1 => aprobados: 3`, "Desaprobados: 3", false},
		{`1 => aprobados: 3`, "No aprobados: 3", false},
		{`1 => aprobados: 3`, "la respuesta es 3", false},
		{`1 => vocales: 4, consonantes: 5, espacios: 2`, "El titulo tiene 4 vocales, 5 consonantes y 2 espacios", true},
		{`1 => vocales: 5`, "El titulo tiene 4 vocales, 5 consonantes y 2 espacios", false},
		{`1 => vocales: 4, consonantes: 5`, "tiene 4 vocales 5 consonantes", true},
		{`1 => mayor: 9, menor: 1`, "Mayor 9 Menor 1", true},
		{`1 => mayor: 9, menor: 1`, "Mayor 1 Menor 9", false},
		{`1 => aprobados: 3, promedio: 70`, "Hay 3 aprobados, promedio: 70", true},
		{`1 => aprobados: 70`, "Hay 3 aprobados, promedio: 70", false},
		{`1 => menor: 1, mayor: 9`, "Ordenado de menor a mayor: 1 5 9\nEl menor: 1\nEl mayor: 9", true},
		{`1 => menor: 1`, "Ordenado de menor a mayor: 1 5 9\nEl menor: 5", false},
		{`1 => aprobados: 3, desaprobados: 2`, "Aprobados\tDesaprobados\n3\t2", true},
		{`1 => mayor: 9, menor: 1`, "Mayor:    9Menor:    1Promedio: 5.00", true},
		{`1 => mayor: 9, menor: 1`, "Mayor: 9, Menor: 1", true},
		{`1 => mayor: 9, menor: 1`, "El mayor es 9 y el menor es 1", true},
		{`1 => mayor: 1, menor: 9`, "El mayor es 9 y el menor es 1", false},
		{`1 => mayor|máximo: 9`, "Maximo: 9", true},
		{`1 => promedio: 7.333333`, "Promedio: 7.33", true},
		{`1 => promedio: 7.333333`, "Promedio: 7.333333", true},
		{`1 => promedio: 7.333333`, "Promedio: 7.3", true},
		{`1 => promedio: 7.333333`, "Promedio: 7", false},
		{`1 => promedio: 7.333333`, "Promedio: 7.00", false},
		{`1 => promedio: 7.333333`, "Promedio: 7.34", false},
		{`1 => promedio: 5`, "Promedio: 5.00", true},
		{`1 => mayor: -2`, "Mayor: -2", true},
		{`1 => mayor: 2`, "Mayor: -2", false},

		{`1 => ordenado: [90, 80, 70]`, "Lista: 90 80 70\nAprobados: 3", true},
		{`1 => ordenado: [90, 80, 70]`, "90, 80, 70", true},
		{`1 => ordenado: [90, 80, 70]`, "Nota 1: 90\nNota 2: 80\nNota 3: 70\nPromedio: 80", true},
		{`1 => ordenado: [90, 80, 70]`, "1) 90 Aprobado\n2) 80 Aprobado\n3) 70 Aprobado", true},
		{`1 => ordenado: [90, 80, 70]`, "70 80 90", false},
		{`1 => ordenado: [90, 80, 70]`, "90 80 70 -16843010", false},
		{`1 => ordenado: [90, 80, 70]`, "0 90 80 70", false},
		{`1 => ordenado: [90, 80, 70]`, "90 70", false},
		{`1 => ordenado: [1, 3, 5]`, "Original: 5 1 3\nOrdenado: 1 3 5\nMayor: 5", true},

		{`1 => válida|cumple: si`, "La clave es válida", true},
		{`1 => válida|cumple: si`, "Clave VALIDA", true},
		{`1 => válida|cumple: si`, "La clave no es válida", false},
		{`1 => válida|cumple: no`, "La clave no es válida", true},
		{`1 => válida|cumple: no`, "Clave inválida", true},
		{`1 => válida|cumple: no`, "La clave NO cumple las condiciones", true},
		{`1 => válida|cumple: si`, "Clave inválida", false},
		{`1 => válida|cumple: si`, "hola", false},
		{`1 => válida|cumple: no`, "hola", false},
		{`1 => válida: no`, "Valida: no", true},
		{`1 => iguales|!diferentes|!distintas: no`, "Son diferentes", true},
		{`1 => iguales|!diferentes|!distintas: no`, "No son iguales", true},
		{`1 => iguales|!diferentes|!distintas: si`, "Son iguales", true},
		{`1 => iguales|!diferentes|!distintas: si`, "Son distintas", false},

		{`1 => aceptados: ["PC125A", "AB200C"]`, "Aceptados:\n1. PC125A\n2. AB200C", true},
		{`1 => aceptados: ["PC125A", "AB200C"]`, "Aceptados:\nPC125AAB200C\nAB200C", false},
		{`1 => aceptados: ["PC125A", "AB200C"]`, "AB200C PC125A", false},
		{`1 => aceptados: 2`, "Aceptado: PC125A\nAceptados: 2", true},
		{`1 => aceptados: 125`, "Aceptado: PC125A\nAceptados: 2", false},
		{`"PC125A", "XX99", "AB200C" => aceptados: ["PC125A", "AB200C"]`, "Aceptados:\n1. PC125A\n2. XX99\n3. AB200C", false},
		{`"PC125A", "XX99", "AB200C" => aceptados: ["PC125A", "AB200C"]`, "PC125A: aceptado\nXX99: rechazado\nAB200C: aceptado", true},

		// Tablas, y valores en el renglón de abajo.
		{`1 => mayor: 9, menor: 1, promedio: 5`, "Mayor   Menor   Promedio\n9       1       5.00", true},
		{`1 => mayor: 9, menor: 1, promedio: 5`, "Mayor Menor Promedio\n9 1 5.00", true},
		{`1 => mayor: 9, menor: 1`, "Mayor   Menor   Promedio\n1       9       5.00", false},
		{`1 => mayor: 9, menor: 1`, "| Mayor | Menor |\n|-------|-------|\n| 9     | 1     |", true},
		{`1 => mayor: 9, menor: 1`, "        Mayor   Menor\nNotas   9       1", true},
		{`1 => mayor: 9`, "El mayor es:\n9\n", true},
		{`1 => mayor: 9`, "El mayor es:\n1\n9\n", false},
		{`1 => promedio: 7.5`, "Promedio general del curso:\n7.50", true},
		{`1 => promedio: 7.5`, "Promedio de las 3 notas:\n7.50", true},

		// Números que son parte del cartel.
		{`1 => promedio: 72.5`, "Promedio de los 5 alumnos: 72.5", true},
		{`1 => promedio: 5`, "Promedio de los 5 alumnos: 72.5", false},
		{`1 => aprobados: 3`, "Aprobados (nota 60+): 3", true},
		{`1 => aprobados: 3`, "Aprobados (nota 60+) 3", true},
		{`1 => mayor: 9, menor: 1`, "Mayor (9) Menor (1)", true},
		{`1 => aprobados: 3, promedio: 70`, "Aprobados 3 Promedio: 70", true},

		// Formas de escribir un número.
		{`1 => promedio: 7.5`, "Promedio: 7,50", true},
		{`1 => promedio: 7.5`, "Promedio: 7,60", false},
		{`1 => promedio: 1500000.5`, "Promedio: 1.500000e+06", true},
		{`1 => promedio: 0.0001`, "Promedio: 1e-04", true},
		{`1 => mayor: 5`, "Mayor: +5", true},
		{`1 => promedio: 7.33`, "Promedio: 7.333333", true},
		{`1 => promedio: 7.33`, "Promedio: 7.34", false},
		{`1 => promedio: 5`, "Promedio: nan", false},
		{`1 => 7.5`, "da 7,5", true},
		{`1 => 3, 5`, "3,5", true},

		// Palabras parecidas.
		{`1 => dígitos: 3`, "Digite un numero: 3\nDigitos: 2", false},
		{`1 => dígitos: 2`, "Digite un numero: 3\nTiene 2 digitos", true},
		{`1 => mayor: 9`, "Mayores: 9", true},
		{`1 => promedio: 7`, "Prom: 7", true},
		{`1 => promedio: 7`, "Promesa: 7", false},
		{`1 => válida: si`, "Clave va\u0301lida", true},
		{`1 => año: 3`, "Año: 3", true},
		{`1 => año: 3`, "Ano: 3", false},

		{`1 => válida|cumple: no`, "No cumple: clave invalida", true},
		{`1 => válida|cumple: si`, "No cumple: clave invalida", false},
		{`1 => válida|cumple: no`, "No tiene 8 caracteres, es invalida", true},
		{`1 => válida|cumple: si`, "Valida: Si", true},
		{`1 => válida|cumple: no`, "Clave: Invalida", true},
		{`1 => válida|cumple: si`, "Cumple todas las condiciones", true},
		{`1 => válida|cumple: no`, "La clave no es segura ni valida", true},
		{`1 => válida|cumple: no`, "¿Es valida? No", true},

		// Listas.
		{`1 => ordenado: [8]`, "Vector: 0 8 999", false},
		{`1 => ordenado: [8]`, "Vector: 8 999", false},
		{`1 => ordenado: [8]`, "Vector ordenado: 8\nMayor: 8", true},
		{`1 => ordenado: [8]`, "Nota 1: 8", true},
		{`1 => ordenado: [1, 3, 10, 100]`, "   1   3  10 100", true},
		{`1 => ordenado: [1, 3, 10, 100]`, "   1   3  10 100 999", false},
		{`1 => ordenado: [1, 3, 10, 100]`, "   0   1   3  10 100", false},
		{`1 => ordenado: [1, 3, 5, 7]`, "1, 3, 5 y 7", true},
		{`1 => ordenado: [1, 3, 5, 7]`, "1, 3, 5, 7 y 9", false},
		{`1 => ordenado: [1, 3, 5, 7]`, "[1,3,5,7]", true},
		{`1 => matriz: [1, 2, 3, 4]`, "1 2\n3 4\n", true},
		{`1 => matriz: [1, 2, 3, 4]`, "1\t2\t\n3\t4\t\n5\t6\t\n", false},
		{`1 => ordenado: [90, 70]`, "90 80 70", false},
		{`1 => ordenado: [7.5, 8.25]`, "7,50 8,25", true},
		{`1 => divisores: sin orden [1, 2, 3, 6]`, "6 1 3 2", true},
		{`1 => divisores: sin orden [1, 2, 3, 6]`, "6 1 3 3", false},
		{`1 => divisores: [1, 2, 3, 6]`, "6 1 3 2", false},

		{`1 => exacta "1 2\n3 4"`, "1 2 \n3 4\n\n", true},
		{`1 => exacta "1 2\n3 4"`, "1 2 3", false},
		{`1 => exacta "1 2\n3 4"`, "Matriz: 1 2 3 4", false},
	} {
		e, err := Fuente{Titulo: "x", Casos: c.casos}.Interpretar()
		if err != nil {
			t.Fatal(err)
		}
		var r ResultadoCaso
		d := dialogo{pasos: []Paso{{Leyo: true}, {Sale: c.salida}}}
		r.Puntos = revisarPrograma(&e.Casos[0], d)
		if r.resumir(d, ""); r.Paso != c.bien {
			t.Errorf("%s con %q: %+v", c.casos, c.salida, r.Puntos)
		}
	}
}

func TestHuerfanos(t *testing.T) {
	muerto := exec.Command("true")
	if err := muerto.Run(); err != nil {
		t.Fatal(err)
	}
	abrir := func(pid int) string {
		nombre := "juez-prueba-" + azar(6)
		if s, err := exec.Command("podman", "run", "-d", "--rm", "--pull=never", "--network=none", "--name", nombre, "--label", fmt.Sprintf("juez-ctn=%d", pid),
			"--timeout", "60", Imagen, "sleep", "60").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, s)
		}
		t.Cleanup(func() { exec.Command("podman", "rm", "-f", "-t", "0", nombre).Run() })
		return nombre
	}
	deMuerto, deVivo := abrir(muerto.Process.Pid), abrir(os.Getppid())
	if n, err := LimpiarHuerfanos(); err != nil || n < 1 {
		t.Errorf("borró %d: %v", n, err)
	}
	if exec.Command("podman", "container", "exists", deMuerto).Run() == nil {
		t.Error("quedó el de un proceso que ya no está")
	}
	if exec.Command("podman", "container", "exists", deVivo).Run() != nil {
		t.Error("borró el de un proceso que sigue vivo")
	}
}

func TestPuntosPorCaso(t *testing.T) {
	t.Parallel()
	const mitad = "#include <stdio.h>\nint main() { int n; scanf(\"%d\", &n); printf(\"%d\\n\", n > 5 ? n * 2 : 0); }"
	leer := func(casos string) *Ejercicio {
		t.Helper()
		e, err := Fuente{Titulo: "t", Lenguajes: "c", Casos: casos}.Interpretar()
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	for _, x := range []struct {
		casos string
		pesos []float64
		parte float64 // de una entrega que solo anda con números grandes
	}{
		{"7 => 14\n3 => 6", []float64{1, 1}, .5},
		{"7 => 14\nvale 3: 3 => 6", []float64{1, 3}, .25},
		{"* vale 1,5: 7 => 14\nvale 0.5: * 3 => 6 // el chico", []float64{1.5, .5}, .75},
		{"vale 2: usa: scanf\n7 => 14\nvale 5: 3 => 6", []float64{2, 1, 5}, .375},
	} {
		e := leer(x.casos)
		for i, c := range e.Casos {
			if c.Peso != x.pesos[i] || c.Oculto != strings.Contains(strings.Split(x.casos, "\n")[i], "*") {
				t.Errorf("%q: el caso %d vale %v y oculto %v", x.casos, i, c.Peso, c.Oculto)
			}
		}
		if e.Desparejo() != (x.pesos[0] != x.pesos[1]) {
			t.Errorf("%q: Desparejo da %v", x.casos, e.Desparejo())
		}
		if HayImagen() {
			if r := corregir(t, e, "c", mitad); r.Parte() != x.parte {
				t.Errorf("%q: gana %v y tenía que ser %v%s", x.casos, r.Parte(), x.parte, ver(r))
			}
		}
	}
	// El repaso vale como uno más, salvo que el profe diga otra cosa.
	const bien = "#include <stdio.h>\nint main() { int n; scanf(\"%d\", &n); printf(\"%d\\n\", n * 2); }"
	for vale, peso := range map[string]float64{"": 4, "vale 3: repaso\n": 6, "vale 0: repaso\n": 3} {
		e := leer(vale + "vale 2: 7 => 14\n3 => 6\ndatos: números 1..50")
		e.Solucion = Entrega{"c", bien}
		if !e.Repasa() || e.Peso() != peso || e.Total() != 3 {
			t.Errorf("%q: repasa %v, vale %v en %d casos", vale, e.Repasa(), e.Peso(), e.Total())
		}
	}
	for _, mal := range []string{"vale 0: 3 => 6", "vale 101: 3 => 6", "vale ,: 3 => 6", "vale 1.2.3: 3 => 6", "vale -1: 3 => 6", "vale 3: repaso"} {
		if _, err := (Fuente{Titulo: "t", Casos: mal}).Interpretar(); err == nil {
			t.Errorf("aceptó %q", mal)
		}
	}
	// Un redondeo no puede dejar en 9,9 a quien pasó todo, y las entregas viejas se cuentan como antes.
	if Parte(.1+.2, .3, 2, 2) != 1 || Parte(0, 0, 3, 4) != .75 || Parte(0, 0, 0, 0) != 0 {
		t.Error("Parte no da lo que tiene que dar")
	}
}
