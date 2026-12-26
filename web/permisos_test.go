package web

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Un profe no ve ni toca nada de otro, por ninguna ruta.
func TestCadaProfeLoSuyo(t *testing.T) {
	t.Parallel()
	p := armar(t)
	raul, sara := p.aparte("Gómez, Raúl", true, 0), p.aparte("Vera, Sara", true, 0)
	raul.quiere(200, "POST", "/profe/cursos", url.Values{"nombre": {"5° Z"}})
	raul.quiere(200, "POST", "/profe/curso/1/alumnos", url.Values{"lista": {"Benítez, Ana\nCáceres, Luis"}})
	var ana int64
	p.base.db.QueryRow("SELECT id FROM usuarios WHERE usuario = 'ana.benitez'").Scan(&ana)
	raul.quiere(200, "POST", "/profe/ejercicio/nuevo", url.Values{"titulo": {"SECRETO DE RAUL"}, "lenguajes": {"c"}, "casos": {"1 => 1"}})
	raul.quiere(200, "POST", "/profe/ejercicio/nuevo", url.Values{"titulo": {"PRESTADO"}, "lenguajes": {"c"}, "casos": {"2 => 2"}, "compartido": {"1"}, "temas": {"Vectores,  vectores; Cadenas"}})
	f := url.Values{"titulo": {"T examen"}, "tipo": {"examen"}, "cursos": {"1"}, "ejercicios": {"1", "3"}, "puntos1": {"4"}, "minutos": {"30"}, "cuando": {"ahora"}}
	raul.quiere(200, "POST", "/profe/nueva", f)
	var n, m int64
	for _, x := range []*int64{&n, &m} {
		*x, _ = p.base.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora,estado) VALUES (?,1,1,'c','CODIGO_DE_ANA',1,'lista')", ana)
	}

	foto := func() (s string) {
		for _, q := range []string{"SELECT group_concat(titulo || abre || cierra || publicada) FROM tareas", "SELECT group_concat(clave || activo) FROM usuarios",
			"SELECT count(*) || coalesce(group_concat(puntos), '') FROM notas", "SELECT count(*) FROM cursos", "SELECT count(*) FROM curso_profes", "SELECT count(*) FROM tarea_profes",
			"SELECT group_concat(titulo || casos) FROM ejercicios", "SELECT group_concat(estado) FROM entregas"} {
			var x sql.NullString
			if err := p.base.db.QueryRow(q).Scan(&x); err != nil {
				t.Fatal(err)
			}
			s += x.String + "|"
		}
		return
	}
	antes := foto()
	fuente, _ := os.ReadFile("servidor.go")
	rutas := regexp.MustCompile(`"(GET|POST) (/profe/[^"]*\{[^"]+|/tarea/[^"]+|/entrega/[^"]+)", s\.con\(`).FindAllStringSubmatch(string(fuente), -1)
	if len(rutas) < 25 {
		t.Fatal("no encontré las rutas:", len(rutas))
	}
	todo := url.Values{"titulo": {"T"}, "nombre": {"x"}, "accion": {"cerrar"}, "confirmar": {"T examen"}, "puntos": {"99"}, "alumno": {fmt.Sprint(ana)}, "todos": {"1"},
		"lista": {"Intruso, Un"}, "casos": {"9 => 9"}, "lenguajes": {"c"}, "lenguaje": {"c"}, "codigo": {"x"}, "sumar": {fmt.Sprint(sara.id)}, "sacar": {fmt.Sprint(raul.id)}}
	for _, r := range rutas {
		ruta := strings.NewReplacer("{t}/{e}", "1/1", "{t}", "1", "{c}", "1", "{u}", fmt.Sprint(ana), "{e}", "3", "{a}", fmt.Sprint(n), "{b}", fmt.Sprint(m)).Replace(r[2])
		if strings.HasPrefix(ruta, "/entrega/") {
			ruta = fmt.Sprint("/entrega/", n)
		}
		ruta = strings.Replace(ruta, "{id}", "1", 1)
		if s := sara.quiere(404, r[1], ruta, todo); strings.Contains(s, "ANA") || strings.Contains(s, "Benítez") || strings.Contains(s, "RAUL") {
			t.Error(ruta, "muestra algo de otro profe")
		}
	}
	// Ni armando el formulario a mano con números ajenos.
	f.Set("titulo", "Robada")
	sara.quiere(404, "POST", "/profe/nueva", f)
	if despues := foto(); despues != antes {
		t.Errorf("Sara cambió algo de Raúl:\n%s\n%s", antes, despues)
	}
	for _, ruta := range []string{"/", "/profe/cursos", "/profe/ejercicios", "/profe/nueva", "/profe/registro"} {
		s := sara.quiere(200, "GET", ruta, nil)
		for _, x := range []string{"SECRETO DE RAUL", "5° Z", "T examen", "Ana"} {
			if strings.Contains(s, x) {
				t.Errorf("%s le muestra %q a Sara", ruta, x)
			}
		}
	}
	if s := sara.quiere(400, "POST", "/profe/cursos", url.Values{"nombre": {"5° Z"}}); !strings.Contains(s, "Gómez, Raúl") {
		t.Error("no dice a quién pedirle que la sume")
	}

	// El compartido se ve, pero al guardar o usarlo queda una copia, y el de Raúl no cambia.
	if s := sara.quiere(200, "GET", "/profe/ejercicios", nil); !strings.Contains(s, "PRESTADO") || !strings.Contains(s, "De Gómez, Raúl") || !strings.Contains(s, "vectores, cadenas") {
		t.Error("no se ve el ejercicio compartido")
	}
	sara.quiere(200, "POST", "/profe/ejercicio/4", url.Values{"titulo": {"PRESTADO"}, "lenguajes": {"c"}, "casos": {"5 => 5"}})
	sara.quiere(200, "POST", "/profe/cursos", url.Values{"nombre": {"3° B"}})
	g := url.Values{"titulo": {"De Sara"}, "tipo": {"practica"}, "cursos": {"2"}, "ejercicios": {"4", "1", "1"}}
	sara.quiere(200, "POST", "/profe/nueva", g)
	var casos string
	var dueno, usado int64
	p.base.db.QueryRow("SELECT casos, profe_id FROM ejercicios WHERE id = 4").Scan(&casos, &dueno)
	p.base.db.QueryRow("SELECT e.profe_id FROM tarea_ejercicios te JOIN ejercicios e ON e.id = te.ejercicio_id WHERE te.tarea_id = 2 AND e.titulo = 'PRESTADO'").Scan(&usado)
	if casos != "2 => 2" || dueno != raul.id || usado != sara.id {
		t.Errorf("el original quedó %q de %d, y la tarea usa el de %d", casos, dueno, usado)
	}

	// Compartir: Raúl suma a Sara a la tarea. Pone notas, pero no la puede borrar ni sumar a otros.
	raul.quiere(200, "POST", "/profe/tarea/1/profes", url.Values{"sumar": {fmt.Sprint(sara.id)}})
	sara.quiere(200, "POST", fmt.Sprintf("/profe/tarea/1/alumno/%d", ana), url.Values{"puntos": {"8,25"}})
	sara.quiere(400, "POST", "/profe/tarea/1/borrar", url.Values{"confirmar": {"T examen"}})
	sara.quiere(400, "POST", "/profe/tarea/1/profes", url.Values{"sacar": {fmt.Sprint(raul.id)}})
	sara.quiere(404, "GET", "/profe/curso/1", nil)
	raul.quiere(200, "POST", fmt.Sprintf("/profe/tarea/1/alumno/%d", ana), url.Values{"puntos": {"9"}, "comentario": {"Muy bien"}})
	raul.quiere(200, "POST", fmt.Sprintf("/profe/tarea/1/alumno/%d", ana), url.Values{"puntos": {"9"}, "comentario": {"Muy bien"}}) // sin cambios, no se anota
	s := raul.quiere(200, "GET", fmt.Sprintf("/profe/tarea/1/alumno/%d", ana), nil)
	if !strings.Contains(s, "2 cambios") || !strings.Contains(s, "<b>Vera, Sara</b>") || !strings.Contains(s, "Puso 8,25 en lugar de la nota del juez") || !strings.Contains(s, "de 8,25 a 9. Cambió el comentario") {
		t.Error("no quedó escrito quién cambió la nota")
	}
	if s := raul.quiere(200, "GET", "/profe/registro", nil); !strings.Contains(s, "Sumó a Vera, Sara a la tarea T examen") || !strings.Contains(s, "de 8,25 a 9") {
		t.Error("el registro no muestra los cambios")
	}
	// Un alumno de otro curso no se cuela en la tarea.
	raul.quiere(404, "POST", fmt.Sprintf("/profe/tarea/1/alumno/%d", raul.id), url.Values{"puntos": {"9"}})
	otro, _, _ := p.base.CrearUsuario("Otro, De", "", false, 2)
	var idOtro int64
	p.base.db.QueryRow("SELECT id FROM usuarios WHERE usuario = ?", otro).Scan(&idOtro)
	raul.quiere(404, "POST", fmt.Sprintf("/profe/tarea/1/alumno/%d", idOtro), url.Values{"puntos": {"9"}})
	raul.quiere(404, "GET", fmt.Sprintf("/profe/tarea/1/alumno/%d", idOtro), nil)

	sara.quiere(200, "POST", "/profe/tarea/1/profes", url.Values{"sacar": {fmt.Sprint(sara.id)}})
	sara.quiere(404, "GET", "/profe/tarea/1", nil)

	// El registro no se toca, y el número de una tarea borrada no se vuelve a usar.
	for _, q := range []string{"DELETE FROM registro", "UPDATE registro SET hizo = 'nada'"} {
		if _, err := p.base.db.Exec(q); err == nil {
			t.Error("se pudo:", q)
		}
	}
	sara.quiere(200, "POST", "/profe/tarea/2/borrar", url.Values{"confirmar": {"De Sara"}})
	raul.quiere(200, "POST", "/profe/nueva", url.Values{"titulo": {"Otra"}, "tipo": {"practica"}, "cursos": {"1"}, "ejercicios": {"1"}})
	raul.quiere(200, "GET", "/profe/tarea/3", nil)

	// Cuando un profe se va, lo suyo pasa a otro.
	if err := p.base.PasarTodo("raul.gomez", "sara.vera"); err != nil {
		t.Fatal(err)
	}
	sara.quiere(200, "GET", "/profe/curso/1", nil)
	sara.quiere(200, "GET", "/profe/ejercicio/3", nil)
	raul.quiere(404, "GET", "/profe/curso/1", nil)
}

// Cambiar un ejercicio que viene con el juez hace una copia, y las tareas propias pasan a usarla.
func TestCopiaDeUnEjercicioDelJuez(t *testing.T) {
	t.Parallel()
	p := armar(t)
	curso := p.curso("1° A")
	raul := p.entrar("Gómez, Raúl", true, 0)
	mia := p.tarea("practica", -10, 0, curso)
	sara := p.aparte("Vera, Sara", true, 0)
	sara.quiere(200, "POST", "/profe/cursos", url.Values{"nombre": {"3° B"}})
	sara.quiere(200, "POST", "/profe/nueva", url.Values{"titulo": {"De Sara"}, "tipo": {"practica"}, "cursos": {"2"}, "ejercicios": {"1"}})
	ana := p.entrar("Benítez, Ana", false, curso)
	n, _ := p.base.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora,estado) VALUES (?,?,1,'c','x',1,'lista')", ana.id, mia)
	if s := raul.quiere(200, "GET", "/profe/ejercicio/1", nil); !strings.Contains(s, "viene con el juez") || !strings.Contains(s, `name="reemplazar"`) {
		t.Error("no avisa que se guarda una copia")
	}
	s := raul.quiere(200, "POST", "/profe/ejercicio/1", url.Values{"titulo": {"Vocales mías"}, "lenguajes": {"c"}, "funciones": {"int contarVocales(char t[])"}, "casos": {`"a" => 1`}, "reemplazar": {"1"}})
	if !strings.Contains(s, "Quedó una copia tuya") || !strings.Contains(s, "Volver a corregir") {
		t.Error("no dice qué pasó")
	}
	ver := func(q string, args ...any) (r int64) {
		if err := p.base.db.QueryRow(q, args...).Scan(&r); err != nil {
			t.Fatal(q, err)
		}
		return
	}
	copia := ver("SELECT id FROM ejercicios WHERE titulo = 'Vocales mías'")
	if ver("SELECT count(*) FROM tarea_ejercicios WHERE tarea_id = ? AND ejercicio_id = ?", mia, copia) != 1 || ver("SELECT ejercicio_id FROM entregas WHERE id = ?", n) != copia {
		t.Error("la tarea o la entrega no pasaron a la copia")
	}
	if ver("SELECT ejercicio_id FROM tarea_ejercicios WHERE tarea_id = 2") != 1 || ver("SELECT count(*) FROM ejercicios WHERE id = 1 AND titulo <> 'Vocales mías'") != 1 {
		t.Error("cambió lo de otro profe")
	}
	if ver("SELECT count(*) FROM registro WHERE tarea_id = ? AND hizo LIKE 'Cambió los casos%'", mia) != 1 {
		t.Error("no quedó anotado el cambio de casos")
	}
}

func TestCambiarLaClave(t *testing.T) {
	t.Parallel()
	p := armar(t)
	u, clave, _ := p.base.CrearUsuario("Benítez, Ana María", "", false, p.curso("1° A"))
	ana, otra := p.anonimo(), p.anonimo()
	for _, c := range []*cliente{ana, otra} {
		c.quiere(200, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {" " + strings.ToUpper(clave)}})
	}
	pedir := func(codigo int, actual, nueva, repite, dice string) {
		t.Helper()
		if s := ana.quiere(codigo, "POST", "/cuenta", url.Values{"actual": {actual}, "nueva": {nueva}, "otra": {repite}}); !strings.Contains(s, dice) {
			t.Errorf("con %q no dice %q", nueva, dice)
		}
	}
	const buena = "Tren Verde Yacaré"
	pedir(403, "no es", buena, buena, "no es esa")
	pedir(400, clave, buena, buena+"s", "la misma clave nueva")
	for _, mala := range []string{"corta", "20081234", "aaaaaaaabbb", "benitez2026", "contraseña1", " con espacio"} {
		pedir(400, clave, mala, mala, `class="alerta"`)
	}
	pedir(400, clave, clave, clave, "la misma que ya tenías")
	pedir(200, clave, buena, buena, "Ya tenés la clave nueva")
	ana.quiere(200, "GET", "/cuenta", nil)
	if s := otra.quiere(200, "GET", "/cuenta", nil); !strings.Contains(s, "Entrá al juez") {
		t.Error("la otra sesión sigue abierta")
	}
	otra.quiere(401, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {clave}})
	otra.quiere(401, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {strings.ToLower(buena)}}) // la elegida distingue mayúsculas
	otra.quiere(200, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {buena}})
	for range maxFallos {
		ana.pedir("POST", "/cuenta", url.Values{"actual": {"mala"}})
	}
	pedir(429, buena, clave, clave, "muchos intentos")

	profe, _, _ := p.base.CrearUsuario("Gómez, Raúl", "", true, 0)
	nueva, err := p.base.ClaveNuevaParaProfe(profe)
	if err != nil {
		t.Fatal(err)
	}
	p.anonimo().quiere(200, "POST", "/entrar", url.Values{"usuario": {profe}, "clave": {nueva}})
	if _, err := p.base.ClaveNuevaParaProfe(u); err == nil {
		t.Error("le dio clave de profe a un alumno")
	}
}

// Una base de antes sigue andando: se respalda, nadie pierde lo que veía y las notas no cambian.
func TestBaseVieja(t *testing.T) {
	t.Parallel()
	ruta := filepath.Join(t.TempDir(), "juez.db")
	db, err := sql.Open("sqlite", ruta)
	if err != nil {
		t.Fatal(err)
	}
	viejo, err := os.ReadFile("testdata/base-vieja.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(viejo)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for vez := range 2 { // la segunda vez ya no hay nada que hacer
		b, err := Abrir(ruta)
		if err != nil {
			t.Fatal(err)
		}
		p := &prueba{T: t, base: b, s: &Servidor{base: b}}
		for _, profe := range []int64{1, 2} {
			u := &Usuario{ID: profe, Profe: true}
			if _, err := p.s.tareaPara(u, 1); err != nil {
				t.Errorf("el profe %d perdió su tarea: %v", profe, err)
			}
			if _, err := p.s.cursoPara(u, 1); err != nil {
				t.Errorf("el profe %d perdió su curso: %v", profe, err)
			}
			if es, _ := p.s.ejerciciosPara(u); len(es) != 2 {
				t.Errorf("el profe %d ve %d ejercicios", profe, len(es))
			}
		}
		e, err := p.s.mejores(1, 3)
		if err != nil || e[[2]int64{3, 1}].ID != 2 || e[[2]int64{3, 1}].Parte() != .75 {
			t.Errorf("las notas de antes cambiaron: %v %v", e, err)
		}
		if n := len(b.respaldos()); n != 1 {
			t.Errorf("vez %d: hay %d respaldos", vez, n)
		}
		b.Cerrar()
	}
}

func TestRespaldoAutomatico(t *testing.T) {
	t.Parallel()
	p := armar(t)
	curso := p.curso("1° A")
	examen := p.tarea("examen", -60, 600, curso)
	cuantos := func(n int, cuando string) {
		t.Helper()
		if r := p.base.respaldos(); len(r) != n {
			t.Errorf("%s hay %d respaldos: %v", cuando, len(r), r)
		}
	}
	p.s.respaldarSiToca()
	cuantos(0, "durante un examen")
	p.base.hacer("UPDATE tareas SET cierra = ? WHERE id = ?", ahora()-60000, examen)
	p.s.respaldarSiToca()
	cuantos(1, "al terminar")
	p.s.respaldarSiToca()
	cuantos(1, "el mismo día")
	p.s.recoger()
	time.Sleep(1100 * time.Millisecond) // el nombre lleva la hora con segundos
	p.s.respaldarSiToca()
	cuantos(2, "después de juntar el examen")

	// Queda un número limitado, y lo que no es del juez no se toca.
	ajeno := filepath.Join(p.base.Carpeta, "mi-copia.db")
	os.WriteFile(ajeno, []byte("x"), 0o600)
	for i := range respaldosGuardados + 5 {
		os.WriteFile(filepath.Join(p.base.Carpeta, fmt.Sprintf("juez-2020-01-01-%06d.db", i)), nil, 0o600)
	}
	time.Sleep(1100 * time.Millisecond)
	ruta, err := p.base.RespaldarAhora("")
	if err != nil {
		t.Fatal(err)
	}
	cuantos(respaldosGuardados, "con muchos")
	if _, err := os.Stat(ajeno); err != nil {
		t.Error("borró un archivo ajeno")
	}
	if i, _ := os.Stat(ruta); i.Mode().Perm() != 0o600 {
		t.Error("el respaldo lo puede leer cualquiera:", i.Mode())
	}
	b, err := Abrir(ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Cerrar()
	if x, err := una(b, (*Tarea).campos, verTareas+"WHERE t.id = ?", examen); err != nil || x == nil {
		t.Error("el respaldo no tiene la tarea")
	}
	if err := p.base.Respaldar(ruta); err == nil {
		t.Error("pisó un respaldo que ya existía")
	}
}
