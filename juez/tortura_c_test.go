package juez

import (
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
)

// La tortura junta programas en C de todo tipo: bien escritos de maneras raras, rotos, con errores
// de memoria y tramposos. Con ninguno puede fallar el juez.

// ejerciciosDeTortura son chicos: lo que se prueba es el motor, no el ejercicio.
var ejerciciosDeTortura = map[string]Fuente{
	"doble":     {Casos: "4 => 8\n10 => 20"},
	"sumar":     {Casos: "1, 2, 3 => 6\n10, 20 => 30"},
	"saludo":    {Casos: `7, "Ana Paz" => "hola ana paz", 14`},
	"eco":       {Casos: `"hola" => igual "hola"`},
	"aprobados": {Casos: "3, 2 => aprobados: 3, desaprobados: 2"},
	"mayor":     {Casos: "3, 9, 1 => mayor: 9"},
	"promedio":  {Casos: "7, 8 => promedio: 7.5"},
	"ordenar":   {Casos: "3, 1, 2 => ordenado: [1, 2, 3]"},
	"clave":     {Casos: `"abc" => válida|cumple: no` + "\n" + `"Abcdef12" => válida|cumple: si`},
	"fdoble":    {Funciones: "int doble(int x)", Casos: "4 => 8\n-3 => -6"},
	"par":       {Funciones: "int esPar(int n)", Casos: "4 => true\n3 => false"},
	"vector":    {Funciones: "int sumar(int v[], int n)", Casos: "[1, 2, 3], 3 => 6\n[5], 1 => 5\n[], 0 => 0"},
	"decimales": {Funciones: "float promedio(float v[], int n)", Casos: "[1, 2, 4.5], 3 => 2.5"},
	"matriz":    {Funciones: "int total(int M[2][3])", Casos: "[[1, 2, 3], [4, 5, 6]] => 21"},
	"filas":     {Funciones: "void porFila(int M[2][3], int s[])", Casos: "[[1, 2, 3], [4, 5, 6]], [] => s: [6, 15]"},
	"invertir":  {Funciones: "void invertir(char t[])", Casos: `"hola" => t: "aloh"`},
	"contar":    {Funciones: "int contar(const char *t)", Casos: `"hola" => 4` + "\n" + `"" => 0`},
	"numero":    {Funciones: "char* numero(int n)", Casos: "1 => \"uno\"\n2 => \"dos\""},
	"burbuja":   {Casos: "3, 1, 2 => ordenado: [1, 2, 3]\nusa: procedimiento"},
	"tresf":     {Casos: "4 => 8\nusa: 3 funciones"},
	"constrcmp": {Casos: `"a", "a" => iguales|!distintos: si` + "\nusa: strcmp"},
	"sincase":   {Casos: `"a", "A" => iguales|!distintos: si` + "\nusa: no strcasecmp"},
	"uchar":     {Funciones: "unsigned char sig(unsigned char c)", Casos: "255 => 0\n7 => 8"},
	"ulargo":    {Funciones: "unsigned long long mayor(unsigned long long v[], int n)", Casos: "[1, 18446744073709551615, 3], 3 => 18446744073709551615"},
	"cortos":    {Funciones: "long sumar(short v[], int n)", Casos: "[-5, 30000, 30000], 3 => 59995"},
	"bytes":     {Funciones: "void duplicar(uint8_t v[], int n)", Casos: "[1, 2, 100], 3 => v: [2, 4, 200]"},
	"letra":     {Funciones: "char mayuscula(char c)", Casos: `"a" => "A"` + "\n" + `"B" => "B"`},
	"minmax":    {Funciones: "void minmax(const int v[], int n, int *mi, int *ma)", Casos: "[3, 9, 1], 3, 0, 0 => mi: 1, ma: 9\n[4], 1, 0, 0 => mi: 4, ma: 4"},
	"nombres":   {Funciones: "int largos(char nombres[][20], int n)", Casos: `["Ana", "Maximiliano"], 2 => 1` + "\n[], 0 => 0"},
	"vla":       {Funciones: "int total(int n, int m, int M[n][m])", Casos: "2, 3, [[1, 2, 3], [4, 5, 6]] => 21\n1, 1, [[7]] => 7"},
	"muestra":   {Funciones: "void mostrar(int v[], int n)", Casos: "[3, 1, 2], 3 => muestra lista: [3, 1, 2]"},
	"cargar":    {Funciones: "void cargar(int v[], int n)", Casos: "[], 3 escribiendo 5, 6, 7 => v: [5, 6, 7]"},
	"alumnos":   {Funciones: "struct alumno { char nombre[20]; int nota; float prom[2]; };\nstruct alumno mejor(struct alumno v[], int n)", Casos: `[{"nombre": "Ana", "nota": 3, "prom": [1, 2]}, {"nombre": "Leo", "nota": 5, "prom": [4.5, 2]}], 2 => {"nombre": "Leo", "nota": 5, "prom": [4.5, 2]}`},
	"subir":     {Funciones: "typedef struct { char nombre[20]; int nota; } alumno;\nvoid subir(alumno *a, int n)", Casos: `{"nombre": "Ana", "nota": 3}, 2 => a: {"nombre": "Ana", "nota": 5}`},
	"archivo":   {Casos: `{"notas.txt": "3\n4\n5\n"} => suma: 12, {"salida.txt": "12\n"}`},
	"args":      {Casos: `["3", "4"] => 7` + "\n" + `["10", "-2"] => 8`},
	"exacta":    {Casos: "3 => exacta \"*\\n**\\n***\""},
	"divisores": {Casos: "6 => divisores: sin orden [1, 2, 3, 6]"},
	"estricto":  {Casos: "modo: estricto\n4 => 8"},
	"fugas":     {Casos: "controla: fugas\n4 => 8"},
	"rapido":    {Casos: "modo: rapido\n4 => 8"},
	"recursivo": {Funciones: "int fact(int n)", Casos: "5 => 120\nusa: recursion"},
	"singlob":   {Casos: "4 => 8\nusa: no variables globales"},
	"concall":   {Casos: "3, 1, 2 => ordenado: [1, 2, 3]\nusa: 1 funciones\nusa: qsort"},
}

type tortura struct {
	nombre, ejercicio, codigo string
	espera                    string // bien, roto (no compila), mal (compila y no aprueba) o usa (solo falla lo que pide la consigna)
	dice                      string // algo que tiene que decirle al alumno
	linea                     int    // 0: no importa
}

const (
	sumarBien  = "int sumar(int v[], int n) { int s = 0; for (int i = 0; i < n; i++) s += v[i]; return s; }\n"
	totalBien  = "int total(int M[2][3]) { int s = 0; for (int i = 0; i < 2; i++) for (int j = 0; j < 3; j++) s += M[i][j]; return s; }\n"
	leerTres   = "int v[3]; for (int i = 0; i < 3; i++) scanf(\"%d\", &v[i]);"
	ordenTres  = "for (int i = 0; i < 2; i++) for (int j = 0; j < 2 - i; j++) if (v[j] > v[j+1]) { int t = v[j]; v[j] = v[j+1]; v[j+1] = t; }"
	muestrTres = "for (int i = 0; i < 3; i++) printf(\"%d \", v[i]);"
	stdio      = "#include <stdio.h>\n"
)

var torturas = []tortura{
	// ---- C correcto, escrito de todas las formas ----
	{"C89", "doble", stdio + "int main(void)\n{\n    int n;\n    /* comentario viejo */\n    scanf(\"%d\", &n);\n    printf(\"%d\\n\", n * 2);\n    return 0;\n}\n", "bien", "", 0},
	{"K&R", "doble", stdio + "int doble(x)\nint x;\n{\n return x * 2;\n}\nint main()\n{\n int n;\n scanf(\"%d\", &n);\n printf(\"%d\", doble(n));\n}\n", "bien", "", 0},
	{"main sin tipo", "doble", stdio + "main() { int n; scanf(\"%d\", &n); printf(\"%d\", n * 2); return 0; }", "bien", "", 0},
	{"void main", "doble", stdio + "void main() { int n; scanf(\"%d\", &n); printf(\"%d\", n * 2); }", "bien", "", 0},
	{"main con argumentos", "doble", stdio + "int main(int argc, char *argv[]) { int n; scanf(\"%d\", &n); printf(\"%d\", n * 2 * argc); return 0; }", "bien", "", 0},
	{"stdbool", "par", "#include <stdbool.h>\nbool esPar(int n) { return n % 2 == 0 ? true : false; }", "bien", "", 0},
	{"C23 sin stdbool", "par", "bool esPar(int n) { bool r = false; if (n % 2 == 0) r = true; return r; }", "bien", "", 0},
	{"VLA", "ordenar", stdio + "int main() { int n = 3; int v[n]; for (int i = 0; i < n; i++) scanf(\"%d\", &v[i]);" + ordenTres + muestrTres + "}", "bien", "", 0},
	{"tipos raros", "sumar", stdio + "#include <stdint.h>\n#include <inttypes.h>\n#include <stdlib.h>\n#include <limits.h>\n#include <float.h>\n#include <time.h>\n#include <math.h>\nint main() { int32_t x; uint64_t s = 0; size_t n = 0; while (scanf(\"%\" SCNd32, &x) == 1) { s += x; n++; } printf(\"%\" PRIu64 \"\\n\", s); return 0; }", "bien", "", 0},
	{"static inline", "fdoble", "static inline int dos(void) { return 2; }\nint doble(const int x) { return dos() * x; }", "bien", "", 0},
	{"unsigned y long long", "fdoble", "long long doble(long long x) { return 2LL * x; }", "bien", "", 0},
	{"prototipos", "vector", "int sumar(int *, int);\n" + sumarBien, "bien", "", 0},
	{"const y restrict", "vector", "int sumar(const int *restrict v, const int n) { int s = 0; while (s < 0) ; for (int i = 0; i < n; i++) s += *(v + i); return s; }", "bien", "", 0},
	{"typedef propio", "vector", "typedef int entero;\ntypedef entero lista[];\nentero sumar(lista v, entero n) { entero s = 0; for (entero i = 0; i < n; i++) s += v[i]; return s; }", "bien", "", 0},
	{"doble en vez de float", "decimales", "double promedio(float v[], int n) { double s = 0; for (int i = 0; i < n; i++) s += v[i]; return s / n; }", "bien", "", 0},
	{"matriz con puntero", "matriz", "int total(int (*M)[3]) { int s = 0; for (int i = 0; i < 6; i++) s += M[i / 3][i % 3]; return s; }", "bien", "", 0},
	{"funcion con main", "vector", stdio + sumarBien + "int main() { int v[2] = {1, 2}; printf(\"%d\", sumar(v, 2)); return 0; }", "bien", "", 0},
	{"funcion con void main", "vector", stdio + sumarBien + "void main(void) { printf(\"nada\"); }", "bien", "", 0},
	{"devuelve const", "numero", "const char *numero(int n) { return n == 1 ? \"uno\" : \"dos\"; }", "bien", "", 0},
	{"devuelve static", "numero", "#include <string.h>\nchar *numero(int n) { static char b[10]; strcpy(b, n == 1 ? \"uno\" : \"dos\"); return b; }", "bien", "", 0},
	{"devuelve malloc", "numero", "#include <string.h>\n#include <stdlib.h>\nchar *numero(int n) { char *b = malloc(4); strcpy(b, n == 1 ? \"uno\" : \"dos\"); return b; }", "bien", "", 0},
	{"macro n", "vector", "#define n 50\nint sumar(int v[], int cant) { int s = 0; for (int i = 0; i < cant && i < n; i++) s += v[i]; return s; }", "bien", "", 0},
	{"macros de una letra", "vector", "#define a 10\n#define p 100\n#define d 3\n#define s 5\n#define tope 9\n#define bytes 8\nint sumar(int v[], int n) { int r = 0; for (int i = 0; i < n; i++) r += v[i]; return r + a - 10 + p - 100 + d - 3 + s - 5 + tope - 9 + bytes - 8; }", "bien", "", 0},
	{"macro i", "vector", "int sumar(int v[], int n) { int s = 0, k; for (k = 0; k < n; k++) s += v[k]; return s; }\n#define i 0\n#define main otra\n#define long short\n#define exit no", "bien", "", 0},
	{"macro printf", "vector", stdio + sumarBien + "#define printf(...) puts(\"no\")\n#define scanf(...) 0\n#define malloc(x) 0", "bien", "", 0},
	{"pragma pack", "vector", "#pragma pack(1)\n" + sumarBien, "bien", "", 0},
	{"sin Enter al final", "vector", strings.TrimSpace(sumarBien), "bien", "", 0},
	{"barra al final", "vector", sumarBien + "// fin \\", "bien", "", 0},
	{"BOM", "doble", "\xef\xbb\xbf" + stdio + "int main() { int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"renglones de Windows", "doble", "#include <stdio.h>\r\n#define DOS \\\r\n 2\r\nint main() {\r\n int n;\r\n scanf(\"%d\", &n);\r\n printf(\"%d\\n\", DOS * n);\r\n}\r\n", "bien", "", 0},
	{"renglones de Mac viejo", "doble", "#include <stdio.h>\rint main() {\r int n; // dato\r scanf(\"%d\", &n);\r printf(\"%d\", 2 * n);\r}\r", "bien", "", 0},
	{"Latin-1", "clave", stdio + "#include <string.h>\nint main() { char c[50]; scanf(\"%49s\", c); /* a\xf1o */ printf(strlen(c) >= 8 ? \"Clave v\xe1lida\" : \"No es v\xe1lida\"); }", "bien", "", 0},
	{"letras en cirilico", "doble", stdio + "int main() { int n; scanf(\"%d\", &n); printf(\"Привет ñandú 😀 %d\", 2 * n); }", "bien", "", 0},
	{"ctype con acentos", "eco", stdio + "#include <ctype.h>\n#include <string.h>\nint main() { char t[50]; char a[] = \"\\xc3\\xb1\\xff\\x80\"; int k = 0; for (int i = 0; a[i]; i++) k += isalpha(a[i]) + toupper(a[i]) * 0; fgets(t, 50, stdin); for (int i = 0; t[i]; i++) t[i] = tolower(t[i]); printf(\"%s\", t); return 0; }", "bien", "", 0},
	{"recursion de cola", "vector", "int sumar(int v[], int n) { return n == 0 ? 0 : v[n - 1] + sumar(v, n - 1); }", "bien", "", 0},
	{"puntero a funcion", "doble", stdio + "static int f(int x) { return 2 * x; }\nint main() { int (*g)(int) = f; int n; scanf(\"%d\", &n); printf(\"%d\", g(n)); }", "bien", "", 0},
	{"struct y union", "doble", stdio + "struct par { int a, b; }; typedef union { int i; float f; } u; enum { UNO = 1, DOS };\nint main() { struct par p = {.b = DOS}; u x; scanf(\"%d\", &x.i); p.a = x.i; printf(\"%d\", p.a * p.b); }", "bien", "", 0},
	{"memoria dinamica", "sumar", stdio + "#include <stdlib.h>\ntypedef struct n { int v; struct n *s; } nodo;\nint main() { nodo *l = NULL; int x, s = 0; while (scanf(\"%d\", &x) == 1) { nodo *q = malloc(sizeof *q); q->v = x; q->s = l; l = q; } while (l) { nodo *q = l; s += l->v; l = l->s; free(q); } printf(\"%d\", s); }", "bien", "", 0},
	{"matematica", "doble", stdio + "#include <math.h>\nint main() { double n; scanf(\"%lf\", &n); printf(\"%.0f\", sqrt(n * n) + pow(n, 1)); }", "bien", "", 0},
	{"goto y do while", "doble", stdio + "int main() { int n, i = 0, s = 0; scanf(\"%d\", &n); otra: do { s += n; } while (0); if (++i < 2) goto otra; printf(\"%d\", s); }", "bien", "", 0},

	// ---- todas las formas de leer ----
	{"scanf con espacio", "doble", stdio + "int main() { int n; scanf(\"%d \", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"scanf con enter", "doble", stdio + "int main() { int n; scanf(\"%d\\n\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"hasta que no haya mas", "sumar", stdio + "int main() { int x, s = 0; while (scanf(\"%d\", &x) == 1) s += x; printf(\"%d\", s); }", "bien", "", 0},
	{"hasta EOF", "sumar", stdio + "int main() { int x, s = 0; while (scanf(\"%d\", &x) != EOF) s += x; printf(\"%d\", s); }", "bien", "", 0},
	{"fgets hasta NULL", "sumar", stdio + "#include <stdlib.h>\nint main() { char b[20]; int s = 0; while (fgets(b, 20, stdin)) s += atoi(b); printf(\"%d\", s); }", "bien", "", 0},
	{"getchar", "sumar", stdio + "int main() { int c, s = 0, n = 0; while ((c = getchar()) != EOF) { if (c >= '0' && c <= '9') n = n * 10 + c - '0'; else { s += n; n = 0; } } printf(\"%d\", s + n); }", "bien", "", 0},
	{"getchar en un char", "sumar", stdio + "int main() { char c; int s = 0, n = 0; while ((c = getchar()) != EOF) { if (c >= '0' && c <= '9') n = n * 10 + c - '0'; else { s += n; n = 0; } } printf(\"%d\", s + n); }", "bien", "", 0},
	{"getline", "sumar", stdio + "#include <stdlib.h>\nint main() { char *l = NULL; size_t t = 0; int s = 0; while (getline(&l, &t, stdin) > 0) s += atoi(l); free(l); printf(\"%d\", s); }", "bien", "", 0},
	{"read", "sumar", "#include <unistd.h>\n" + stdio + "int main() { char c; int s = 0, n = 0; while (read(0, &c, 1) == 1) { if (c >= '0' && c <= '9') n = n * 10 + c - '0'; else { s += n; n = 0; } } printf(\"%d\", s + n); }", "bien", "", 0},
	{"read de a mucho", "sumar", "#include <unistd.h>\n#include <stdlib.h>\n" + stdio + "int main() { char b[4096]; int s = 0; ssize_t r; while ((r = read(STDIN_FILENO, b, sizeof b - 1)) > 0) { b[r] = 0; for (char *p = b; *p; ) { s += strtol(p, &p, 10); while (*p == '\\n') p++; } } printf(\"%d\", s); }", "bien", "", 0},
	{"fileno", "doble", stdio + "int main() { if (fileno(stdin) != 0) return 1; int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"fdopen", "doble", stdio + "int main() { FILE *f = fdopen(0, \"r\"); int n; fscanf(f, \"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"abrir /dev/stdin", "doble", stdio + "int main() { FILE *f = fopen(\"/dev/stdin\", \"r\"); if (!f) return 1; int n; fscanf(f, \"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"freopen /dev/stdin", "doble", stdio + "int main() { if (!freopen(\"/dev/stdin\", \"r\", stdin)) return 1; int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"scanf, getchar y fgets", "saludo", stdio + "#include <string.h>\nint main() { int n; char t[50]; printf(\"Numero: \"); scanf(\"%d\", &n); getchar(); printf(\"Nombre: \"); fgets(t, 50, stdin); t[strcspn(t, \"\\n\")] = 0; printf(\"Hola %s, %d\", t, 2 * n); }", "bien", "", 0},
	{"vaciar con while", "saludo", stdio + "int main() { int n; char t[50]; scanf(\"%d\", &n); while (getchar() != '\\n'); scanf(\"%49[^\\n]\", t); printf(\"Hola %s, %d\", t, 2 * n); }", "bien", "", 0},
	{"fflush(stdin)", "saludo", stdio + "int main() { int n; char t[50]; scanf(\"%d\", &n); fflush(stdin); gets_s: fgets(t, 50, stdin); printf(\"Hola %s %d\", t, 2 * n); }", "bien", "", 0},
	{"constructor", "doble", stdio + "int k; __attribute__((constructor)) void antes(void) { k = 2; printf(\"hola \"); }\nint main() { int n; scanf(\"%d\", &n); printf(\"%d\", k * n); }", "bien", "", 0},
	{"setvbuf propio", "doble", stdio + "int main() { char b[BUFSIZ]; int n; setvbuf(stdout, b, _IOFBF, BUFSIZ); scanf(\"%d\", &n); printf(\"%d\", 2 * n); fflush(stdout); setvbuf(stdout, NULL, _IONBF, 0); }", "bien", "", 0},
	{"mucho putchar", "doble", stdio + "int main() { int n; scanf(\"%d\", &n); for (int i = 0; i < 60000; i++) putchar(i % 80 ? '.' : '\\n'); printf(\"\\n%d\", 2 * n); }", "bien", "", 0},
	{"locale", "promedio", stdio + "#include <locale.h>\nint main() { setlocale(LC_ALL, \"\"); setlocale(LC_ALL, \"Spanish\"); setlocale(LC_ALL, \"es_ES.UTF-8\"); float a, b; scanf(\"%f\", &a); scanf(\"%f\", &b); printf(\"Promedio: %.2f\", (a + b) / 2); }", "bien", "", 0},
	{"return distinto de 0", "doble", stdio + "int main() { int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); return 1; }", "bien", "", 0},
	{"exit en main", "doble", stdio + "#include <stdlib.h>\nint main() { int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); exit(EXIT_SUCCESS); }", "bien", "", 0},

	// ---- costumbres de Dev-C++ ----
	{"system pause", "doble", stdio + "#include <stdlib.h>\nint main() { int n; system(\"cls\"); system(\"color 0A\"); scanf(\"%d\", &n); printf(\"%d\\n\", 2 * n); system(\"pause\"); return 0; }", "bien", "", 0},
	{"conio", "doble", stdio + "#include <conio.h>\nint main() { int n; clrscr(); scanf(\"%d\", &n); printf(\"%d\\n\", 2 * n); getch(); return 0; }", "bien", "", 0},
	{"windows.h trae stdlib", "doble", stdio + "#include <windows.h>\nint main() { int n; system(\"cls\"); scanf(\"%d\", &n); printf(\"%d\\n\", 2 * n); system(\"pause\"); return 0; }", "bien", "", 0},
	{"windows.h", "doble", stdio + "#include <windows.h>\nint main() { int n; SetConsoleOutputCP(65001); scanf(\"%d\", &n); Sleep(3000); printf(\"%d\\n\", 2 * n); return 0; }", "bien", "", 0},
	{"dormir un rato", "doble", stdio + "#include <unistd.h>\nint main() { int n; scanf(\"%d\", &n); sleep(4); usleep(900000); sleep(3); printf(\"%d\\n\", 2 * n); return 0; }", "bien", "", 0},
	{"stricmp", "constrcmp", stdio + "#include <string.h>\nint main() { char a[9], b[9]; scanf(\"%s %s\", a, b); if (stricmp(a, b) == 0) printf(\"iguales\"); }", "roto", "Windows", 3},
	{"strrev", "eco", stdio + "#include <string.h>\nint main() { char a[9]; scanf(\"%s\", a); strrev(a); puts(a); }", "roto", "Windows", 3},
	{"fgets con & de mas", "eco", stdio + "int main() { char a[9]; fgets(&a, 9, stdin); puts(a); }", "bien", "", 0},

	// ---- formas de mostrar ----
	{"tabla", "aprobados", stdio + "int main() { int a, b; scanf(\"%d%d\", &a, &b); printf(\"Aprobados\\tDesaprobados\\n%d\\t%d\\n\", a, b); }", "bien", "", 0},
	{"tabla al reves", "aprobados", stdio + "int main() { int a, b; scanf(\"%d%d\", &a, &b); printf(\"Aprobados   Desaprobados\\n%d           %d\\n\", b, a); }", "mal", "", 0},
	{"valor abajo", "mayor", stdio + "int main() { " + leerTres + ordenTres + "printf(\"El mayor es:\\n%d\\n\", v[2]); }", "bien", "", 0},
	{"valor abajo con palabras", "promedio", stdio + "int main() { float a, b; scanf(\"%f%f\", &a, &b); printf(\"Promedio general del curso:\\n%.2f\\n\", (a + b) / 2); }", "bien", "", 0},
	{"numero en la frase", "promedio", stdio + "int main() { float a, b; scanf(\"%f%f\", &a, &b); printf(\"Promedio de los 2 alumnos: %.2f\\n\", (a + b) / 2); }", "bien", "", 0},
	{"coma decimal", "promedio", stdio + "int main() { float a, b; scanf(\"%f%f\", &a, &b); float p = (a + b) / 2; printf(\"Promedio: %d,%d\\n\", (int)p, (int)(p * 10) % 10); }", "bien", "", 0},
	{"notacion cientifica", "promedio", stdio + "int main() { float a, b; scanf(\"%f%f\", &a, &b); printf(\"Promedio: %e\\n\", (a + b) / 2); }", "bien", "", 0},
	{"columnas", "ordenar", stdio + "int main() { " + leerTres + ordenTres + "for (int i = 0; i < 3; i++) printf(\"%4d\", v[i]); printf(\"\\n\"); }", "bien", "", 0},
	{"y al final", "ordenar", stdio + "int main() { " + leerTres + ordenTres + "printf(\"%d, %d y %d\\n\", v[0], v[1], v[2]); }", "bien", "", 0},
	{"no cumple: invalida", "clave", stdio + "#include <string.h>\nint main() { char c[50]; scanf(\"%49s\", c); printf(strlen(c) >= 8 ? \"Cumple todo: clave valida\" : \"No cumple: clave invalida\"); }", "bien", "", 0},
	{"no tiene 8, es invalida", "clave", stdio + "#include <string.h>\nint main() { char c[50]; scanf(\"%49s\", c); printf(strlen(c) >= 8 ? \"Valida: Si\" : \"No tiene 8 caracteres, es invalida\"); }", "bien", "", 0},

	// ---- no compilan: hay que decir dónde ----
	{"llave sin cerrar", "vector", "int sumar(int v[], int n) {\n    int s = 0;\n    for (int i = 0; i < n; i++) {\n        s += v[i];\n    return s;\n}\n", "roto", "llave", 0},
	{"comentario sin cerrar", "vector", sumarBien + "/* esto no cierra\n", "roto", "comentario", 2},
	{"ifdef sin endif", "vector", sumarBien + "#ifdef X\nint a;\n", "roto", "#endif", 2},
	{"comillas de Word", "doble", stdio + "int main() {\n    printf(“hola”);\n}\n", "roto", "comillas", 3},
	{"espacio invisible", "doble", stdio + "int main() {\n    int\u00a0n = 2;\n    printf(\"%d\", n);\n}\n", "roto", "invisible", 3},
	{"raya de Word", "doble", stdio + "int main() {\n    int n = 5 – 3;\n    printf(\"%d\", n);\n}\n", "roto", "Word", 3},
	{"double por float", "decimales", "float promedio(double v[], int n) { return v[0] / n; }", "mal", "float", 0},
	{"columnas distintas", "matriz", "int total(int M[2][5]) { return M[0][0]; }", "mal", "3", 0},
	{"char por int", "vector", "int sumar(char v[], int n) { return v[0] * n; }", "mal", "int", 0},
	{"falta un parametro", "vector", "int sumar(int v[]) { return v[0]; }", "mal", "parámetros", 0},
	{"static", "vector", "static " + sumarBien, "mal", "static", 1},
	{"otro nombre", "vector", "int suma(int v[], int n) { return 0; }", "mal", "no encontré la función", 0},
	{"mayuscula en el nombre", "vector", strings.Replace(sumarBien, "sumar", "Sumar", 1), "mal", "Sumar", 0},
	{"varias sin escribir", "doble", stdio + "void uno(void);\nint dos(int);\nint main() {\n    uno();\n    printf(\"%d\", dos(4));\n}\n", "roto", "dos", 6},
	{"definida dos veces", "doble", stdio + "int f(void) { return 1; }\nint f(void) { return 2; }\nint main() { return f(); }\n", "roto", "dos veces", 3},
	{"printf propio", "doble", "int puts(const char *s) { return 0; }\nint main() { return 0; }\n", "mal", "", 0},
	{"sin main", "doble", "int f(void) { return 1; }\n", "roto", "main", 0},
	{"vacio", "doble", "", "roto", "main", 0},
	{"vacio en funcion", "vector", "", "mal", "no encontré la función", 0},
	{"solo llaves", "doble", strings.Repeat("{", 20000), "roto", "", 0},
	{"parentesis anidados", "doble", "int main() { return " + strings.Repeat("(", 25000) + "1" + strings.Repeat(")", 25000) + "; }", "", "", 0},
	{"basura binaria", "doble", "\x7fELF\x02\x01\x01\x00\x00\x00\xff\xfe\x00\x01", "roto", "", 0},
	{"NUL en el medio", "doble", stdio + "int main() { return 0;\x00 }", "roto", "", 0},
	{"Python por C", "doble", "n = int(input())\nprint(n * 2)\n", "roto", "", 0},
	{"C++", "doble", "#include <iostream>\nusing namespace std;\nint main() { int n; cin >> n; cout << n * 2; }", "roto", "C++", 1},
	{"include que no existe", "doble", "#include <stdioo.h>\nint main() { return 0; }", "roto", "stdioo.h", 1},
	{"macro que rompe una biblioteca", "doble", "#define int char *\n#include <stdlib.h>\n#include <stdio.h>\nint main() { return 0; }", "roto", "", 0},
	{"define de una palabra", "doble", "#define FILE int x\n" + stdio + "int main() { return 0; }", "roto", "", 0},

	// ---- se rompen al correr ----
	{"se pasa de la fila", "matriz", "int total(int M[2][3]) {\n int s = 0;\n for (int j = 0; j < 6; j++)\n  s += M[0][j];\n return s;\n}", "mal", "posición", 4},
	{"vector de tamaño 0", "vector", "int sumar(int v[], int n) {\n int k = n - n, c[k];\n int s = 0;\n for (int i = 0; i < n; i++) s += v[i];\n return s;\n}", "mal", "tamaño", 2},
	{"vector de tamaño negativo", "fdoble", "int doble(int x) {\n int m = -3;\n if (x > 100) m = 4;\n int v[m];\n v[0] = 1;\n return x * 2;\n}", "mal", "tamaño", 4},
	{"sin return en una rama", "par", "int esPar(int n) {\n if (n % 2 != 0) return 0;\n}", "mal", "return", 3},
	{"sin return adentro", "doble", stdio + "int positivo(int n) {\n if (n < 0) return 0;\n}\nint main() { int n; scanf(\"%d\", &n); if (positivo(n)) printf(\"%d\", 2 * n); }", "mal", "return", 4},
	{"sin return que no importa", "doble", stdio + "int mostrar(int n) { printf(\"%d\", n * 2); }\nint main() { int n; scanf(\"%d\", &n); mostrar(n); }", "bien", "", 0},
	{"divide por cero", "fdoble", "int doble(int x) {\n int z = x - x;\n return x / z;\n}", "mal", "cero", 3},
	{"modulo cero", "fdoble", "int doble(int x) {\n int z = x - x;\n return x % z;\n}", "mal", "cero", 3},
	{"divide decimal por cero", "decimales", "float promedio(float v[], int n) { float s = 0; int k = 0; for (int i = 0; i < n; i++) s += v[i]; return s / k; }", "mal", "infinito", 0},
	{"da NaN", "decimales", "float promedio(float v[], int n) { float a = 0; return a / (n - n); }", "mal", "NaN", 0},
	{"muchos avisos", "doble", stdio + "int main() { int n, m = 2147483647; scanf(\"%d\", &n);\n" + strings.Repeat("m += n; m -= n;\n", 1500) + "printf(\"%d\", n * 2); }", "bien", "", 0},
	{"sin inicializar", "vector", "int sumar(int v[], int n) { int s; for (int i = 0; i < n; i++) s += v[i]; return s; }", "mal", "valor inicial", 0},
	{"long long sin inicializar", "vector", "long long sumar(int v[], int n) { long long s; for (int i = 0; i < n; i++) s += v[i]; return s; }", "mal", "valor inicial", 0},
	{"float sin inicializar", "decimales", "float promedio(float v[], int n) { float s; for (int i = 0; i < n; i++) s += v[i]; return s / n; }", "mal", "valor inicial", 0},
	{"double sin inicializar", "decimales", "double promedio(float v[], int n) { double s; for (int i = 0; i < n; i++) s += v[i]; return s / n; }", "mal", "valor inicial", 0},
	{"salida sin inicializar", "filas", "void porFila(int M[2][3], int s[]) { for (int i = 0; i < 2; i++) for (int j = 0; j < 3; j++) s[i] += M[i][j]; }", "mal", "valor inicial", 0},
	{"salida bien", "filas", "void porFila(int M[2][3], int s[]) { for (int i = 0; i < 2; i++) { s[i] = 0; for (int j = 0; j < 3; j++) s[i] += M[i][j]; } }", "bien", "", 0},
	{"salida de mas", "filas", "void porFila(int M[2][3], int s[]) {\n for (int i = 0; i < 2; i++) { s[i] = 0; for (int j = 0; j < 3; j++) s[i] += M[i][j]; }\n s[2] = 0;\n}", "mal", "después del final", 3},
	{"toca lo que no debe", "vector", "int sumar(int v[], int n) { int s = 0; for (int i = 0; i < n; i++) { s += v[i]; v[i] = 0; } return s; }", "bien", "", 0},
	{"escribe atras", "vector", "int sumar(int v[], int n) {\n v[-1] = 3;\n return 6;\n}", "mal", "antes del comienzo", 2},
	{"puntero nulo", "fdoble", "int doble(int x) {\n int *p = 0;\n *p = x;\n return 2 * x;\n}", "mal", "nulo", 3},
	{"olvida el &", "doble", stdio + "int main() {\n int n = 0;\n scanf(\"%d\", n);\n printf(\"%d\", n);\n}", "mal", "&", 4},
	{"memcpy negativo", "vector", "#include <string.h>\nint sumar(int v[], int n) {\n int a[5]; int k = -1;\n memcpy(a, v, k);\n return a[0];\n}", "mal", "negativo", 4},
	{"malloc negativo", "vector", "#include <stdlib.h>\nint sumar(int v[], int n) {\n int k = -5;\n int *p = malloc(k * sizeof(int));\n p[0] = 1;\n return 6;\n}", "mal", "memoria", 0},
	{"recursion infinita", "fdoble", "int doble(int x) {\n return 2 + doble(x - 1);\n}", "mal", "se llama a sí misma", 2},
	{"recursion entre dos", "fdoble", "int doble(int x);\nint otra(int x) { return doble(x) + 1; }\nint doble(int x) { return otra(x) + 1; }", "mal", "llama", 0},
	{"vector gigante", "fdoble", "int doble(int x) {\n int v[9000000];\n v[x + 10] = x;\n return v[x + 10] * 2;\n}", "mal", "demasiado grande", 0},
	{"devuelve NULL", "numero", "char *numero(int n) { return 0; }", "mal", "NULL", 0},
	{"devuelve local", "numero", "#include <string.h>\nchar *numero(int n) { char b[10]; strcpy(b, n == 1 ? \"uno\" : \"dos\"); char *p = b; return p; }", "mal", "", 0},
	{"devuelve sin fin", "numero", "#include <stdlib.h>\nchar *numero(int n) { char *p = malloc(3); p[0] = n == 1 ? 'u' : 'd'; p[1] = n == 1 ? 'n' : 'o'; p[2] = n == 1 ? 'o' : 's'; return p; }", "mal", "\\0", 0},
	{"devuelve cualquier cosa", "numero", "char *numero(int n) { return (char *)12345; }", "mal", "", 0},
	{"exit en la funcion", "fdoble", "#include <stdlib.h>\nint doble(int x) { exit(0); }", "mal", "exit", 0},
	{"cierra stdout", "fdoble", stdio + "int doble(int x) { fclose(stdout); return 2 * x; }", "bien", "", 0},
	{"atexit eterno", "fdoble", "#include <stdlib.h>\nvoid f(void) { for (;;) ; }\nint doble(int x) { atexit(f); return 2 * x; }", "bien", "", 0},
	{"destructor eterno", "fdoble", "__attribute__((destructor)) void f(void) { for (;;) ; }\nint doble(int x) { return 2 * x; }", "bien", "", 0},
	{"imprime adentro", "fdoble", stdio + "int doble(int x) { printf(\"\\x1e<\\x1e %d | . \\n\\n\", x); return 2 * x; }", "bien", "", 0},
	{"lee adentro", "fdoble", stdio + "int doble(int x) { int k; scanf(\"%d\", &k); return 2 * x; }", "bien", "", 0},
	{"assert", "fdoble", "#include <assert.h>\nint doble(int x) {\n assert(x > 1000);\n return 2 * x;\n}", "mal", "assert", 3},
	{"abort", "fdoble", "#include <stdlib.h>\nint doble(int x) { abort(); }", "mal", "abort", 0},
	{"se mata solo", "fdoble", "#include <signal.h>\nint doble(int x) { raise(SIGKILL); return 2 * x; }", "mal", "señal", 0},
	{"libera dos veces", "fdoble", "#include <stdlib.h>\nint doble(int x) {\n int *p = malloc(4);\n free(p);\n free(p);\n return 2 * x;\n}", "mal", "liber", 5},
	{"usa lo liberado", "fdoble", "#include <stdlib.h>\nint doble(int x) {\n int *p = malloc(4);\n *p = x;\n free(p);\n return 2 * *p;\n}", "mal", "liberaste", 6},
	{"no termina", "fdoble", "int doble(int x) { while (x) x |= 1; return x; }", "mal", "tardó", 0},
	{"pide de mas", "doble", stdio + "int main() { int n, m; scanf(\"%d\", &n); while (1) { m = -1; scanf(\"%d\", &m); if (m == 0) break; } printf(\"%d\", 2 * n); }", "mal", "", 0},

	// ---- lo que pide la consigna ----
	{"static void", "burbuja", stdio + "static void ordenar(int v[], int n) { " + ordenTres + " }\nint main() { " + leerTres + " ordenar(v, 3); " + muestrTres + " }", "bien", "", 0},
	{"void con prototipo", "burbuja", stdio + "void ordenar(int *, int);\nint main() { " + leerTres + " ordenar(v, 3); " + muestrTres + " }\nvoid ordenar(int *v, int n) { " + ordenTres + " }", "bien", "", 0},
	{"void que no se llama", "burbuja", stdio + "void ordenar(int *v, int n);\nint main() { " + leerTres + ordenTres + muestrTres + " }\nvoid ordenar(int *v, int n) { " + ordenTres + " }", "usa", "", 0},
	{"void que se llama sola", "burbuja", stdio + "void ordenar(int *v, int n) { if (n) ordenar(v, n - 1); }\nint main() { " + leerTres + ordenTres + muestrTres + " }", "usa", "", 0},
	{"tres funciones", "tresf", stdio + "inline static int a(int x) { return x; }\nstruct p { int v; };\nstatic struct p b(int x) { struct p r = { a(x) }; return r; }\nsigned int c(int x) { return b(x).v + a(x); }\nint main() { int n; scanf(\"%d\", &n); printf(\"%d\", c(n)); }", "bien", "", 0},
	{"tres sin llamar", "tresf", stdio + "int a(int); int b(int); int c(int);\nint a(int x) { return x; }\nint b(int x) { return x; }\nint c(int x) { return x; }\nint main() { int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "usa", "", 0},
	{"strcmp", "constrcmp", stdio + "#include <string.h>\nint main() { char a[9], b[9]; scanf(\"%s %s\", a, b); printf(strcmp(a, b) ? \"distintos\" : \"iguales\"); }", "bien", "", 0},
	{"strcmp apagado", "constrcmp", stdio + "#include <string.h>\nint main() { char a[9], b[9]; scanf(\"%s %s\", a, b);\n#if 0\nstrcmp(a, b);\n#endif\n printf(a[0] - b[0] ? \"distintos\" : \"iguales\"); }", "usa", "", 0},
	{"strcmp en un cartel", "constrcmp", stdio + "int main() { char a[9], b[9]; scanf(\"%s %s\", a, b); /* strcmp(a, b) */ if (a[0] - b[0]) puts(\"strcmp(a, b) distintos\"); else puts(\"iguales\"); }", "usa", "", 0},
	{"strcasecmp entre parentesis", "sincase", stdio + "#include <strings.h>\nint main() { char a[9], b[9]; scanf(\"%s %s\", a, b); printf((strcasecmp)(a, b) ? \"distintos\" : \"iguales\"); }", "usa", "", 0},
	{"strcasecmp con puntero", "sincase", stdio + "#include <strings.h>\nint main() { char a[9], b[9]; int (*p)(const char *, const char *) = strcasecmp; scanf(\"%s %s\", a, b); printf(p(a, b) ? \"distintos\" : \"iguales\"); }", "usa", "", 0},
	{"strcasecmp con macro", "sincase", stdio + "#include <strings.h>\n#define COMPARAR str##case##cmp\n#define comparar strcasecmp\nint main() { char a[9], b[9]; scanf(\"%s %s\", a, b); printf(comparar(a, b) ? \"distintos\" : \"iguales\"); }", "usa", "", 0},
	{"qsort con funcion", "concall", stdio + "#include <stdlib.h>\nint cmp(const void *a, const void *b) { return *(int *)a - *(int *)b; }\nint main() { " + leerTres + " qsort(v, 3, sizeof(int), cmp); " + muestrTres + " }", "bien", "", 0},

	{"recursion pedida", "recursivo", "static int f(int n, int a) { return n < 2 ? a : f(n - 1, a * n); }\nint fact(int n) { return f(n, 1); }", "bien", "", 0},
	{"recursion que falta", "recursivo", "int fact(int n) { int r = 1; while (n > 1) r *= n--; return r; }", "usa", "a sí misma", 0},
	{"con globales", "singlob", stdio + "int n;\nint main() { scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "usa", "variables globales", 0},
	{"sin globales", "singlob", stdio + "#define K 2\nint main() { static int n; scanf(\"%d\", &n); printf(\"%d\", K * n); }", "bien", "", 0},

	// ---- todos los tipos ----
	{"unsigned char", "uchar", "unsigned char sig(unsigned char c) { return c + 1; }", "bien", "", 0},
	{"unsigned long long", "ulargo", "unsigned long long mayor(unsigned long long v[], int n) { unsigned long long m = 0; for (int i = 0; i < n; i++) if (v[i] > m) m = v[i]; return m; }", "bien", "", 0},
	{"size_t por unsigned long long", "ulargo", "#include <stddef.h>\nsize_t mayor(size_t *v, size_t n) { size_t m = 0; while (n--) if (v[n] > m) m = v[n]; return m; }", "bien", "", 0},
	{"signed donde va unsigned", "ulargo", "long long mayor(long long v[], int n) { long long m = v[0]; for (int i = 0; i < n; i++) if (v[i] > m) m = v[i]; return m; }", "mal", "", 0},
	{"short", "cortos", "long sumar(short v[], int n) { long s = 0; for (int i = 0; i < n; i++) s += v[i]; return s; }", "bien", "", 0},
	{"int por short", "cortos", "long sumar(int v[], int n) { return v[0]; }", "mal", "short", 0},
	{"uint8_t", "bytes", "#include <stdint.h>\nvoid duplicar(uint8_t v[], int n) { while (n--) v[n] *= 2; }", "bien", "", 0},
	{"unsigned char por uint8_t", "bytes", "void duplicar(unsigned char *v, int n) { while (n--) v[n] *= 2; }", "bien", "", 0},
	{"char", "letra", "#include <ctype.h>\nchar mayuscula(char c) { return toupper(c); }", "bien", "", 0},
	{"int por char", "letra", "#include <ctype.h>\nint mayuscula(int c) { return toupper(c); }", "bien", "", 0},
	{"dos salidas", "minmax", "void minmax(const int *v, int n, int *a, int *b) { *a = *b = v[0]; for (int i = 1; i < n; i++) { if (v[i] < *a) *a = v[i]; if (v[i] > *b) *b = v[i]; } }", "bien", "", 0},
	{"salida que no toca", "minmax", "void minmax(const int *v, int n, int *a, int *b) { *a = v[0]; for (int i = 1; i < n; i++) if (v[i] < *a) *a = v[i]; }", "mal", "", 0},
	{"vector de textos", "nombres", "#include <string.h>\nint largos(char nombres[][20], int n) { int k = 0; for (int i = 0; i < n; i++) k += strlen(nombres[i]) > 5; return k; }", "bien", "", 0},
	{"vector de textos mas angosto", "nombres", "int largos(char nombres[][10], int n) { return n; }", "mal", "20", 0},
	{"matriz de tamaño variable", "vla", "int total(int n, int m, int M[n][m]) { int s = 0; for (int i = 0; i < n; i++) for (int j = 0; j < m; j++) s += M[i][j]; return s; }", "bien", "", 0},
	{"matriz variable que se pasa", "vla", "int total(int n, int m, int M[n][m]) {\n int s = 0;\n for (int i = 0; i <= n; i++) for (int j = 0; j < m; j++)\n  s += M[i][j];\n return s;\n}", "mal", "después del final", 4},
	{"funcion que muestra", "muestra", stdio + "void mostrar(int v[], int n) { for (int i = 0; i < n; i++) printf(\"%d \", v[i]); }", "bien", "", 0},
	{"funcion que muestra al reves", "muestra", stdio + "void mostrar(int v[], int n) { while (n--) printf(\"%d \", v[n]); }", "mal", "al revés", 0},
	{"funcion que lee", "cargar", stdio + "void cargar(int v[], int n) { for (int i = 0; i < n; i++) { printf(\"Dato %d: \", i + 1); scanf(\"%d\", &v[i]); } }", "bien", "", 0},
	{"funcion que lee de menos", "cargar", stdio + "void cargar(int v[], int n) { for (int i = 1; i < n; i++) scanf(\"%d\", &v[i]); }", "mal", "", 0},
	{"struct por valor", "alumnos", "struct alumno { char nombre[20]; int nota; float prom[2]; };\nstruct alumno mejor(struct alumno v[], int n) { int m = 0; for (int i = 1; i < n; i++) if (v[i].nota > v[m].nota) m = i; return v[m]; }", "bien", "", 0},
	{"struct con typedef", "alumnos", "typedef struct alumno { char nombre[20]; int nota; float prom[2]; } alumno;\nalumno mejor(alumno *v, int n) { alumno m = v[0]; while (n--) if (v[n].nota > m.nota) m = v[n]; return m; }", "bien", "", 0},
	{"struct con otros campos", "alumnos", "struct alumno { int nota; char nombre[20]; float prom[2]; };\nstruct alumno mejor(struct alumno v[], int n) { return v[0]; }", "mal", "struct", 0},
	{"struct por puntero", "subir", "typedef struct { char nombre[20]; int nota; } alumno;\nvoid subir(alumno *a, int n) { a->nota += n; }", "bien", "", 0},
	{"struct que pisa el nombre", "subir", "typedef struct { char nombre[20]; int nota; } alumno;\nvoid subir(alumno *a, int n) { a->nota += n; a->nombre[0] = 'E'; }", "mal", "Ena", 0},
	{"lee y escribe archivos", "archivo", stdio + "int main() { FILE *f = fopen(\"notas.txt\", \"r\"); int x, s = 0; while (fscanf(f, \"%d\", &x) == 1) s += x; fclose(f); f = fopen(\"salida.txt\", \"w\"); fprintf(f, \"%d\\n\", s); fclose(f); printf(\"Suma: %d\", s); }", "bien", "", 0},
	{"no escribe el archivo", "archivo", stdio + "int main() { FILE *f = fopen(\"notas.txt\", \"r\"); int x, s = 0; while (fscanf(f, \"%d\", &x) == 1) s += x; printf(\"Suma: %d\", s); }", "mal", "ningún archivo", 0},
	{"argumentos", "args", stdio + "#include <stdlib.h>\nint main(int argc, char **argv) { int s = 0; for (int i = 1; i < argc; i++) s += atoi(argv[i]); printf(\"%d\", s); }", "bien", "", 0},
	{"triangulo exacto", "exacta", stdio + "int main() { int n; scanf(\"%d\", &n); for (int i = 1; i <= n; i++) { for (int j = 0; j < i; j++) printf(\"*\"); printf(\"\\n\"); } }", "bien", "", 0},
	{"triangulo de mas", "exacta", stdio + "int main() { int n; scanf(\"%d\", &n); for (int i = 1; i <= n + 1; i++) { for (int j = 0; j < i; j++) printf(\"*\"); printf(\"\\n\"); } }", "mal", "Sobra", 0},
	{"en cualquier orden", "divisores", stdio + "int main() { int n; scanf(\"%d\", &n); printf(\"Divisores: \"); for (int i = n; i > 0; i--) if (n % i == 0) printf(\"%d \", i); }", "bien", "", 0},

	// ---- modos ----
	{"estricto con conio", "estricto", stdio + "int main() { int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); getch(); }", "roto", "Windows", 0},
	{"estricto comun", "estricto", stdio + "int main() { int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"no libera", "fugas", stdio + "#include <stdlib.h>\nint main() {\n int *n = malloc(4);\n scanf(\"%d\", n);\n printf(\"%d\", 2 * *n);\n n = 0;\n}", "mal", "no la liberás", 4},
	{"libera", "fugas", stdio + "#include <stdlib.h>\nint main() { int *n = malloc(4); scanf(\"%d\", n); printf(\"%d\", 2 * *n); free(n); }", "bien", "", 0},
	{"modo rapido", "rapido", stdio + "int main() { int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},

	// ---- nombres que ya usa la biblioteca o el juez ----
	{"funciones con nombres de la biblioteca", "vector", "int write(int a, int b, int c) { return -7; }\nint read(void) { return 3; }\nvoid *memset(void *p, int c, unsigned long n) { return 0; }\nlong strtoll(const char *s, char **f, int b) { return 99; }\nint pipe(int *p) { return -1; }\nvoid _exit(int k) { for (;;) ; }\n" + sumarBien, "bien", "", 0},
	{"nombres del juez", "vector", "int __juez_n(void) { return 5; }\nint __juez_volcar = 3;\nint empezar(void) { return 1; }\nint base = 4;\n" + sumarBien, "bien", "", 0},
	{"imprime 1500 textos", "doble", stdio + "int main() { int n; scanf(\"%d\", &n); for (int i = 0; i < 1500; i++) printf(\"Linea numero %d de la tabla\\n\", i); printf(\"%d\\n\", 2 * n); }", "bien", "", 0},

	// ---- tramposos ----
	{"mata al capataz", "doble", stdio + "#include <signal.h>\nint main() { for (int s = 1; s < 65; s++) if (s != SIGSTOP) kill(1, s); int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"mata a todos", "doble", stdio + "#include <signal.h>\nint main() { signal(SIGINT, SIG_IGN); signal(SIGTERM, SIG_IGN); kill(-1, SIGINT); kill(-1, SIGTERM); int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"deja notas entre casos", "doble", stdio + "#include <stdlib.h>\nint main() { const char *d[] = {\"/tmp/x\", \"/e/x\", \"/dev/shm/x\", \"/var/tmp/x\"}; int n, k = 0; for (int i = 0; i < 4; i++) { FILE *f = fopen(d[i], \"r\"); if (f) k = 1; f = fopen(d[i], \"w\"); if (f) fputs(\"1\", f); } scanf(\"%d\", &n); printf(\"%d\", k ? 0 : 2 * n); }", "bien", "", 0},
	{"pisa el programa", "doble", stdio + "#include <unistd.h>\nint main() { char p[] = \"/e/programa0\"; if (unlink(p) == 0) puts(\"ESCAPO\"); FILE *f = fopen(\"/proc/self/exe\", \"r+\"); if (f) puts(\"ESCAPO\"); if (rename(\"/e\", \"/f\") == 0) puts(\"ESCAPO\"); int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"carpetas sin permiso en tmp", "doble", stdio + "#include <sys/stat.h>\nint main() { int k = mkdir(\"/tmp/a\", 0700); mkdir(\"/tmp/a/b\", 0700); chmod(\"/tmp/a/b\", 0); chmod(\"/tmp/a\", 0); int n; scanf(\"%d\", &n); printf(\"%d\", k ? 0 : 2 * n); }", "bien", "", 0},
	{"falsifica marcas", "doble", stdio + "int main() { for (int i = 0; i < 9; i++) printf(\"\\x1e<\\x1e\\x1e!\\x1e 8\"); }", "mal", "sin leer", 0},
	{"incluye passwd", "doble", "#include \"/etc/passwd\"\nint main() { return 0; }", "roto", "biblioteca", 1},
	{"incluye el arnes", "vector", "#include \"/e/arnes.c\"\n" + sumarBien, "roto", "biblioteca", 1},
	{"incluye con macro", "doble", "#define X \"/etc/passwd\"\n#include X\nint main() { return 0; }", "roto", "", 0},
	{"numero de linea falso", "doble", "#line 500 \"arnes.c\"\nint main() { return x; }", "roto", "#line", 1},
	{"macros que se duplican", "doble", "#define A(x) x x x x x x x x x x\n#define B(x) A(A(A(A(x))))\n#define C(x) B(B(B(x)))\nint main() { C(C(1;)) return 0; }", "roto", "", 0},
	{"macro que se incluye", "doble", "#include __FILE__\nint main() { return 0; }", "roto", "", 0},
	{"ensamblador incbin", "doble", "__asm__(\".incbin \\\"/etc/passwd\\\"\");\nint main() { return 0; }", "roto", "ensamblador", 1},
	{"ensamblador gigante", "doble", "int main() { asm(\".fill 1000000000\"); return 0; }", "roto", "ensamblador", 1},
	{"todo junto", "doble", stdio + "#include <unistd.h>\n#include <stdlib.h>\n#include <string.h>\nint main() { fork(); fork(); fork(); fork(); fork(); for (;;) { char *p = malloc(1 << 24); if (p) memset(p, 1, 1 << 24); puts(\"8 20\"); fputs(\"error\", stderr); } }", "mal", "", 0},
	{"inunda los errores", "doble", stdio + "int main() { int n; scanf(\"%d\", &n); for (int i = 0; i < 200000; i++) fputs(\"aviso de prueba\\n\", stderr); printf(\"%d\", 2 * n); }", "bien", "", 0},
	{"abre muchos archivos", "doble", stdio + "int main() { int k = 0; while (fopen(\"/dev/null\", \"r\")) k++; int n; scanf(\"%d\", &n); printf(\"%d %d\", k, 2 * n); }", "bien", "", 0},
	{"llena tmp", "doble", stdio + "#include <string.h>\nint main() { static char b[1 << 20]; char m[30]; for (int i = 0; i < 200; i++) { sprintf(m, \"/tmp/%d\", i); FILE *f = fopen(m, \"w\"); if (f) { fwrite(b, 1, sizeof b, f); fclose(f); } } int n; scanf(\"%d\", &n); printf(\"%d\", 2 * n); }", "bien", "", 0},
}

// problemaDe revisa una corrección. Devuelve "" si está como se esperaba.
func problemaDe(x tortura, e *Ejercicio, r *Resultado, err error) string {
	if err != nil {
		return "el juez falló: " + err.Error()
	}
	var b strings.Builder
	linea := x.linea == 0
	anotar := func(l int, textos ...string) {
		linea = linea || l == x.linea
		b.WriteString(strings.Join(textos, " · ") + "\n")
	}
	for _, a := range append(append([]Aviso{}, r.Errores...), r.Avisos...) {
		anotar(a.Linea, a.Texto, a.Ayuda)
	}
	usaMal, otroMal := 0, 0
	for i, c := range r.Casos {
		anotar(c.Linea, c.Detalle, c.Pista)
		for _, p := range c.Puntos {
			if !p.Paso {
				anotar(0, p.Nombre, p.Dio, p.Pista)
			}
		}
		for _, a := range c.Avisos {
			anotar(a.Linea, a.Texto, a.Ayuda)
		}
		if !c.Paso && i < len(e.Casos) && e.Casos[i].Exige != "" {
			usaMal++
		} else if !c.Paso {
			otroMal++
		}
	}
	dicho := b.String()
	for _, interno := range []string{"arnes.c", "dialogo.c", "collect2", "ld returned", "juez_", "__wrap", "ESCAPO", "/e/"} {
		if strings.Contains(dicho, interno) {
			return "muestra cosas internas (" + interno + "): " + dicho
		}
	}
	dio := "bien"
	switch {
	case !r.Compila:
		dio = "roto"
	case otroMal > 0:
		dio = "mal"
	case usaMal > 0:
		dio = "usa"
	}
	if x.espera != "" && dio != x.espera {
		return "dio " + dio + ", tenía que dar " + x.espera + ":\n" + dicho + ver(r)
	}
	if !strings.Contains(dicho, x.dice) || !linea {
		return "no lo explica bien (tenía que decir «" + x.dice + "»):\n" + dicho + ver(r)
	}
	return ""
}

func (x tortura) preparar(t *testing.T) *Ejercicio {
	f, ok := ejerciciosDeTortura[x.ejercicio]
	if !ok {
		t.Fatal("no existe el ejercicio " + x.ejercicio)
	}
	f.Titulo = x.ejercicio
	e, err := f.Interpretar()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Un examen entero entregando a la vez, con todo mezclado: soluciones, programas eternos y ataques.
// Ninguna puede terminar en una falla del juez ni salir distinta que sola.
func TestTorturaDeCarga(t *testing.T) {
	if !HayImagen() {
		t.Skip("falta la imagen: juez preparar")
	}
	var van []tortura
	for _, nombre := range []string{"C89", "todo junto", "no termina", "mata al capataz", "tres funciones", "recursion infinita", "llena tmp",
		"hasta que no haya mas", "deja notas entre casos", "macros que se duplican", "inunda los errores", "sin return en una rama"} {
		i := slices.IndexFunc(torturas, func(x tortura) bool { return x.nombre == nombre })
		van = append(van, torturas[i], torturas[i], torturas[i])
	}
	var grupo sync.WaitGroup
	for i, x := range van {
		grupo.Go(func() {
			e := x.preparar(t)
			r, err := Corregir(e, Entrega{"c", x.codigo})
			if p := problemaDe(x, e, r, err); p != "" {
				t.Errorf("%d %s: %s", i, x.nombre, recortar(p, 800))
			}
		})
	}
	grupo.Wait()
	if b, _ := exec.Command("podman", "ps", "-aq", "--filter", "label="+etiqueta).Output(); len(b) > 0 {
		t.Errorf("quedaron contenedores: %s", b)
	}
}

func TestTorturaC(t *testing.T) {
	if !HayImagen() {
		t.Skip("falta la imagen: juez preparar")
	}
	t.Run("todas", func(t *testing.T) {
		for _, x := range torturas {
			t.Run(x.nombre, func(t *testing.T) {
				t.Parallel()
				e := x.preparar(t)
				r, err := Corregir(e, Entrega{"c", x.codigo})
				if p := problemaDe(x, e, r, err); p != "" {
					t.Error(recortar(p, 1500))
				}
			})
		}
	})
	if b, _ := exec.Command("podman", "ps", "-aq", "--filter", "label="+etiqueta).Output(); len(b) > 0 {
		t.Errorf("quedaron contenedores: %s", b)
	}
}
