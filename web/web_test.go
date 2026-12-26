package web

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"juez-ctn/juez"
)

type prueba struct {
	*testing.T
	base *Base
	s    *Servidor
	url  string
}

func armar(t *testing.T) *prueba {
	t.Helper()
	b, err := Abrir(filepath.Join(t.TempDir(), "juez.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"01-contar-vocales", "04-invertir"} {
		texto, err := os.ReadFile("../ejercicios/" + n + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		solucion, err := os.ReadFile("../pruebas/entregas/" + n + ".c")
		if err != nil {
			t.Fatal(err)
		}
		if err := b.ImportarEjercicio(n+".txt", string(texto), string(solucion)); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Nuevo(b)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Manejador())
	t.Cleanup(srv.Close)
	return &prueba{t, b, s, srv.URL}
}

type cliente struct {
	p  *prueba
	c  *http.Client
	id int64
}

// repartir le da a todos los profes todo lo que hay, como cuando era un solo profe por colegio.
func (p *prueba) repartir() {
	p.Helper()
	for _, q := range []string{"INSERT INTO curso_profes SELECT c.id, u.id, 1 FROM cursos c, usuarios u WHERE u.profe ON CONFLICT DO NOTHING",
		"INSERT INTO tarea_profes SELECT t.id, u.id, 1 FROM tareas t, usuarios u WHERE u.profe ON CONFLICT DO NOTHING"} {
		if _, err := p.base.db.Exec(q); err != nil {
			p.Fatal(err)
		}
	}
}

// entrar crea una cuenta y entra con ella. Un profe creado así ve todo lo que haya.
func (p *prueba) entrar(nombre string, profe bool, curso int64) *cliente {
	p.Helper()
	c := p.aparte(nombre, profe, curso)
	if profe {
		p.repartir()
	}
	return c
}

// aparte crea un profe que solo ve lo que él haga.
func (p *prueba) aparte(nombre string, profe bool, curso int64) *cliente {
	p.Helper()
	u, clave, err := p.base.CrearUsuario(nombre, "", profe, curso)
	if err != nil {
		p.Fatal(err)
	}
	c := p.anonimo()
	if codigo, cuerpo := c.pedir("POST", "/entrar", url.Values{"usuario": {u}, "clave": {clave}}); codigo != 200 || !strings.Contains(cuerpo, "Salir") {
		p.Fatalf("%s no pudo entrar: %d", nombre, codigo)
	}
	p.base.db.QueryRow("SELECT id FROM usuarios WHERE usuario=?", u).Scan(&c.id)
	return c
}

func (p *prueba) anonimo() *cliente {
	jar, _ := cookiejar.New(nil)
	return &cliente{p: p, c: &http.Client{Jar: jar}}
}

func (c *cliente) pedir(metodo, ruta string, datos url.Values, cabeceras ...string) (int, string) {
	c.p.Helper()
	r, _ := http.NewRequest(metodo, c.p.url+ruta, strings.NewReader(datos.Encode()))
	if datos != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i+1 < len(cabeceras); i += 2 {
		r.Header.Set(cabeceras[i], cabeceras[i+1])
	}
	resp, err := c.c.Do(r)
	if err != nil {
		c.p.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// quiere pide algo y controla el código de respuesta.
func (c *cliente) quiere(codigo int, metodo, ruta string, datos url.Values, cabeceras ...string) string {
	c.p.Helper()
	n, cuerpo := c.pedir(metodo, ruta, datos, cabeceras...)
	if n != codigo {
		c.p.Errorf("%s %s dio %d, tenía que dar %d: %.200s", metodo, ruta, n, codigo, cuerpo)
	}
	return cuerpo
}

func (p *prueba) curso(nombre string) int64 {
	n, err := p.base.hacer("INSERT INTO cursos (nombre) VALUES (?)", nombre)
	if err != nil {
		p.Fatal(err)
	}
	p.repartir()
	return n
}

// tarea crea una con los dos ejercicios; abre y cierra son segundos desde ahora.
func (p *prueba) tarea(tipo string, abre, cierra int, cursos ...int64) int64 {
	p.Helper()
	c := int64(0)
	if cierra != 0 {
		c = ahora() + int64(cierra)*1000
	}
	t, err := p.base.hacer("INSERT INTO tareas (titulo, tipo, abre, cierra) VALUES (?,?,?,?)", "T "+tipo, tipo, ahora()+int64(abre)*1000, c)
	if err != nil {
		p.Fatal(err)
	}
	for _, x := range cursos {
		p.base.hacer("INSERT INTO tarea_cursos VALUES (?,?)", t, x)
	}
	p.base.hacer("INSERT INTO tarea_ejercicios VALUES (?,1,0,10), (?,2,1,10)", t, t)
	p.repartir()
	return t
}

func (p *prueba) esperar(entrega int64) *Entrega {
	p.Helper()
	for range 200 {
		e, err := una(p.base, (*Entrega).campos, verEntregas+"WHERE id=?", entrega)
		if err != nil || e == nil {
			p.Fatal("no está la entrega", entrega, err)
		}
		if e.Estado != "cola" {
			return e
		}
		time.Sleep(100 * time.Millisecond)
	}
	p.Fatal("la entrega no se corrigió")
	return nil
}

func conImagen(t *testing.T) {
	if !juez.HayImagen() {
		t.Skip("falta la imagen: juez preparar")
	}
}

const (
	buena   = "int contarVocales(char t[]) {\n    int n = 0;\n    for (int i = 0; t[i]; i++) {\n        char c = t[i] | 32;\n        if (c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u') n++;\n    }\n    return n;\n}\nint main() { return 0; }\n"
	regular = "int contarVocales(char t[]) {\n    int n = 0;\n    for (int i = 0; t[i]; i++) if (t[i] == 'a') n++;\n    return n;\n}\nint main() { return 0; }\n"
)

func codigo(c string) url.Values { return url.Values{"lenguaje": {"c"}, "codigo": {c}} }

func TestPermisos(t *testing.T) {
	t.Parallel()
	p := armar(t)
	a, b := p.curso("A"), p.curso("B")
	ana, beto, caro := p.entrar("Ana Uno", false, a), p.entrar("Beto Dos", false, a), p.entrar("Caro Tres", false, b)
	profe, nadie := p.entrar("Profe", true, 0), p.anonimo()
	examen, futura := p.tarea("examen", -60, 600, a), p.tarea("examen", 600, 1200, a)
	n, _ := p.base.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora,estado,resultado,pasados,total) VALUES (?,?,1,'c','CODIGO_DE_ANA',1,'lista','{\"Compila\":true,\"Total\":6,\"Casos\":[],\"sin_probar\":[1]}',0,6)", ana.id, examen)
	tarea, entrega := fmt.Sprint("/tarea/", examen), fmt.Sprint("/entrega/", n)

	ana.quiere(200, "GET", tarea+"/1", nil)
	const nunca = "Una línea que ninguna prueba hizo correr"
	if strings.Contains(ana.quiere(200, "GET", entrega, nil), nunca) {
		t.Error("el alumno ve las líneas sin probar")
	}
	if s := profe.quiere(200, "GET", entrega, nil); !strings.Contains(s, nunca) || !strings.Contains(s, "<b>Línea 1</b> <code>CODIGO_DE_ANA</code>") {
		t.Error("el profe no ve las líneas sin probar")
	}
	profe.quiere(200, "GET", entrega, nil)
	for quien, c := range map[string]*cliente{"compañero": beto, "otro curso": caro} {
		if s := c.quiere(404, "GET", entrega, nil); strings.Contains(s, "CODIGO_DE_ANA") {
			t.Error(quien, "vio la entrega de Ana")
		}
	}
	caro.quiere(404, "GET", tarea, nil)
	caro.quiere(404, "GET", tarea+"/1", nil)
	caro.quiere(404, "POST", tarea+"/1/entregar", codigo(buena))
	nadie.quiere(401, "POST", tarea+"/1/entregar", codigo(buena))
	if s := nadie.quiere(200, "GET", tarea+"/1", nil); !strings.Contains(s, "Clave") {
		t.Error("sin cuenta no mostró el ingreso")
	}

	// Antes de la hora no se ve ni un título.
	ana.quiere(403, "GET", fmt.Sprintf("/tarea/%d/1", futura), nil)
	ana.quiere(403, "POST", fmt.Sprintf("/tarea/%d/1/entregar", futura), codigo(buena))
	if s := ana.quiere(200, "GET", fmt.Sprint("/tarea/", futura), nil); strings.Contains(s, "Contar vocales") {
		t.Error("mostró los ejercicios antes de empezar")
	}

	// Ninguna ruta del profe le responde a un alumno.
	fuente, _ := os.ReadFile("servidor.go")
	rutas := regexp.MustCompile(`"(GET|POST) (/profe/[^"]+)", s\.con\((\w+)`).FindAllStringSubmatch(string(fuente), -1)
	if len(rutas) < 20 {
		t.Fatal("no encontré las rutas del profe")
	}
	for _, r := range rutas {
		if r[3] != "true" {
			t.Error("ruta sin proteger:", r[2])
		}
		ruta := regexp.MustCompile(`\{\w+\}`).ReplaceAllString(r[2], "1")
		datos := url.Values{"titulo": {"x"}, "nombre": {"x"}, "accion": {"cerrar"}, "confirmar": {"T examen"}, "puntos": {"99"}}
		ana.quiere(404, r[1], ruta, datos)
	}
	var cuantas int
	p.base.db.QueryRow("SELECT (SELECT count(*) FROM tareas) + (SELECT count(*) FROM notas) + (SELECT count(*) FROM cursos)").Scan(&cuantas)
	if cuantas != 4 {
		t.Error("un alumno cambió algo del profe")
	}

	// Otra página abierta en el navegador no puede actuar con la sesión de Ana.
	ana.quiere(403, "POST", tarea+"/1/entregar", codigo(buena), "Origin", "http://malo.example")
	ana.quiere(403, "POST", tarea+"/1/entregar", codigo(buena), "Sec-Fetch-Site", "cross-site")
}

func TestExamenDePuntaAPunta(t *testing.T) {
	conImagen(t)
	t.Parallel()
	p := armar(t)
	c := p.curso("A")
	ana, beto, profe := p.entrar("Ana Uno", false, c), p.entrar("Beto Dos", false, c), p.entrar("Profe", true, 0)
	ex := p.tarea("examen", -60, 600, c)
	tarea := fmt.Sprint("/tarea/", ex)

	var n int64
	fmt.Sscan(ana.quiere(201, "POST", tarea+"/1/entregar", codigo(buena)), &n)
	if e := p.esperar(n); e.Pasados != 7 || e.Total != 7 {
		t.Fatalf("dio %d de %d", e.Pasados, e.Total)
	}
	// Una segunda entrega peor no baja la nota.
	fmt.Sscan(ana.quiere(201, "POST", tarea+"/1/entregar", codigo(regular)), &n)
	p.esperar(n)

	oculto := regexp.MustCompile(`Colegio Tecnico|Caso oculto|class="nota">oculto`)
	for _, ruta := range []string{fmt.Sprint("/entrega/", n), tarea, tarea + "/1"} {
		s := ana.quiere(200, "GET", ruta, nil)
		if oculto.MatchString(s) {
			t.Error(ruta, "mostró un caso oculto durante el examen")
		}
		if ruta == tarea && strings.Contains(s, "10 de 10") {
			t.Error("mostró los puntos durante el examen")
		}
	}
	if s := profe.quiere(200, "GET", fmt.Sprint("/entrega/", n), nil); !strings.Contains(s, "Colegio Tecnico") {
		t.Error("el profe no ve los casos ocultos")
	}
	if s := ana.quiere(200, "GET", tarea+"/1", nil); !strings.Contains(s, "devuelve <code>0</code>") {
		t.Error("el ejemplo que devuelve 0 no lo dice")
	}

	// Beto escribió pero no entregó; Ana solo abrió el ejercicio 2.
	beto.quiere(200, "POST", tarea+"/1/borrador", codigo(buena))
	e2, _ := p.base.ejercicio(2)
	ana.quiere(200, "POST", tarea+"/2/borrador", codigo(e2.Plantilla("c")))
	profe.quiere(400, "POST", "/profe"+tarea+"/publicar", url.Values{})
	p.base.hacer("UPDATE tareas SET cierra=? WHERE id=?", ahora()-9000, ex)
	ana.quiere(403, "POST", tarea+"/1/entregar", codigo(buena))
	ana.quiere(403, "POST", tarea+"/1/borrador", codigo("tarde"))
	p.s.recoger()
	p.s.recoger() // dos veces no duplica
	autos, err := filas(p.base, (*Entrega).campos, verEntregas+"WHERE automatica")
	if err != nil || len(autos) != 1 || autos[0].UsuarioID != beto.id {
		t.Fatalf("entregas solas: %+v %v", autos, err)
	}
	if e := p.esperar(autos[0].ID); e.Pasados != 7 {
		t.Error("la entrega sola dio", e.Pasados)
	}

	if s := ana.quiere(200, "GET", tarea, nil); strings.Contains(s, "En total") {
		t.Error("mostró la nota sin publicar")
	}
	profe.quiere(200, "POST", "/profe"+tarea+"/publicar", url.Values{})
	if s := ana.quiere(200, "GET", tarea, nil); !strings.Contains(s, "<b>10</b> de 20 puntos") {
		t.Error("no muestra la nota publicada")
	}
	profe.quiere(200, "POST", fmt.Sprintf("/profe%s/alumno/%d", tarea, ana.id), url.Values{"puntos": {"12,5"}, "comentario": {"=1+1 bien"}})
	if s := ana.quiere(200, "GET", tarea, nil); !strings.Contains(s, "<b>12,5</b> de 20 puntos") || !strings.Contains(html.UnescapeString(s), "=1+1 bien") {
		t.Error("no muestra la nota puesta a mano:", s)
	}
	if s := profe.quiere(200, "GET", "/profe"+tarea+"/notas.csv", nil); !strings.Contains(s, "A;Ana Uno;10;0;10;12,5;20;'=1+1 bien") {
		t.Errorf("planilla: %s", s)
	}
	for _, r := range []string{"", "/parecidos", fmt.Sprint("/alumno/", ana.id)} {
		profe.quiere(200, "GET", "/profe"+tarea+r, nil)
	}
}

// Si el servidor se apaga con entregas en la cola, al volver a prender las corrige.
func TestSigueDespuesDeApagarse(t *testing.T) {
	conImagen(t)
	t.Parallel()
	ruta := filepath.Join(t.TempDir(), "juez.db")
	b, err := Abrir(ruta)
	if err != nil {
		t.Fatal(err)
	}
	texto, _ := os.ReadFile("../ejercicios/01-contar-vocales.txt")
	b.ImportarEjercicio("01", string(texto), "")
	b.hacer("INSERT INTO usuarios (id,nombre,usuario,clave) VALUES (1,'x','x','x')")
	b.hacer("INSERT INTO tareas (id,titulo,tipo,abre) VALUES (1,'x','practica',0)")
	n, err := b.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora) VALUES (1,1,1,'c',?,1)", buena)
	if err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(t.TempDir(), "copia.db")
	if err := b.Respaldar(copia); err != nil {
		t.Fatal(err)
	}
	b.Cerrar()
	b, err = Abrir(copia) // de paso, comprueba que el respaldo sirve
	if err != nil {
		t.Fatal(err)
	}
	s, err := Nuevo(b)
	if err != nil {
		t.Fatal(err)
	}
	if e := (&prueba{T: t, base: b, s: s}).esperar(n); e.Pasados != 6 {
		t.Error("dio", e.Pasados)
	}
}

func TestFrenoDeClaves(t *testing.T) {
	t.Parallel()
	p := armar(t)
	u, clave, _ := p.base.CrearUsuario("Ana Uno", "", false, p.curso("A"))
	malo, ana := p.anonimo(), p.anonimo()
	// El que prueba claves está en otra máquina: llega con otra dirección.
	for range maxFallos {
		malo.quiere(401, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {"no"}}, "X-Forwarded-For", "10.0.0.9")
	}
	malo.quiere(429, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {clave}}, "X-Forwarded-For", "10.0.0.9")
	ana.quiere(200, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {clave}}, "X-Forwarded-For", "10.0.0.5")
	var cuantas int
	p.base.db.QueryRow("SELECT count(*) FROM sesiones").Scan(&cuantas)
	if cuantas != 1 {
		t.Error("sesiones:", cuantas)
	}
}

func TestParecidos(t *testing.T) {
	t.Parallel()
	original := `#include <stdio.h>
#include <string.h>
void invertir(char texto[]) {
    int inicio = 0, fin = strlen(texto) - 1;
    while (inicio < fin) {
        char aux = texto[inicio];
        texto[inicio] = texto[fin];
        texto[fin] = aux;
        inicio++;
        fin--;
    }
}
int main() { char s[20] = "hola"; invertir(s); printf("%s", s); return 0; }`
	// Mismo código con otros nombres, comentarios, espacios y números.
	copiado := "/* hecho por mi */\n" + strings.NewReplacer("inicio", "a", "fin", "b", "aux", "temporal", "    ", "\t", "hola", "chau", "20", "50", "texto", "cad").Replace(original)
	distinto := `#include <string.h>
#include <stdio.h>
void invertir(char texto[]) {
    char copia[300];
    strcpy(copia, texto);
    int largo = strlen(copia);
    for (int k = largo - 1; k >= 0; k--) texto[largo - 1 - k] = copia[k];
    texto[largo] = '\0';
}
int main() {
    char palabra[100];
    printf("Palabra: ");
    scanf("%99s", palabra);
    invertir(palabra);
    puts(palabra);
}`
	t.Run("copiado", func(t *testing.T) {
		ts := []trabajo{}
		for i, c := range []string{original, copiado, distinto, "int x;"} {
			ts = append(ts, trabajo{Entrega: Entrega{ID: int64(i + 1), Lenguaje: "c", Codigo: c}, Alumno: string(rune('A' + i)), Curso: "1"})
		}
		grupos, _, cortos := comparar(ts)
		if cortos != 1 || len(grupos) != 1 || strings.Join(grupos[0].Alumnos, "") != "AB" || grupos[0].Pares[0].Forma < 95 {
			t.Errorf("cortos %d, grupos %+v", cortos, grupos)
		}
	})
}

// El par más parecido va primero aunque su grupo se haya armado juntando otros dos.
func TestParecidosEnOrden(t *testing.T) {
	t.Parallel()
	// Una cadena A-B-C-…: cada código comparte casi todo con el siguiente.
	base := func(desde int) string {
		var b strings.Builder
		for i := desde; i < desde+20; i++ {
			fmt.Fprintf(&b, "x%d = f%d(y%d, z%d) + g%d;\n", i, i, i, i, i)
		}
		return b.String()
	}
	var ts []trabajo
	for _, i := range []int{0, 1, 8, 9, 4, 5, 2, 7, 11, 3, 10, 6} {
		ts = append(ts, trabajo{Entrega: Entrega{ID: int64(i + 1), Lenguaje: "c", Codigo: base(i)}, Alumno: fmt.Sprint(i), Curso: "1"})
	}
	ts = append(ts, trabajo{Entrega: Entrega{ID: 99, Lenguaje: "c", Codigo: base(5)}, Alumno: "copia de 5", Curso: "1"})
	grupos, _, _ := comparar(ts)
	if len(grupos) == 0 {
		t.Fatal("no encontró nada")
	}
	if p := grupos[0].Pares[0]; p.Textual != 100 || p.A.Alumno != "5" || p.B.Alumno != "copia de 5" {
		t.Errorf("primero salió %s con %s (%d %%)", p.A.Alumno, p.B.Alumno, p.Textual)
	}
	for _, g := range grupos {
		for i := 1; i < len(g.Pares); i++ {
			if a, b := g.Pares[i-1], g.Pares[i]; a.Forma+a.Textual < b.Forma+b.Textual {
				t.Error("pares desordenados")
			}
		}
	}
}

func TestNombresDeUsuario(t *testing.T) {
	for nombre, quiere := range map[string]string{
		"Benítez Ñandú, Ana María": "ana.benitez", "José Pérez": "jose.perez", "Núñez": "nunez", "李": "alumno",
	} {
		if u := nombreDeUsuario(nombre); u != quiere {
			t.Errorf("%s dio %s", nombre, u)
		}
	}
}
