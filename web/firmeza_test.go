package web

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"juez-ctn/juez"
)

// Un renglón que no sirve no puede dejar la mitad del curso cargada con claves que nadie vio.
func TestListaTodoONada(t *testing.T) {
	t.Parallel()
	p := armar(t)
	profe := p.aparte("Profe", true, 0)
	profe.quiere(200, "POST", "/profe/cursos", url.Values{"nombre": {"1A"}})
	cuantos := func() (n int) {
		p.base.db.QueryRow("SELECT count(*) FROM usuarios WHERE NOT profe").Scan(&n)
		return
	}
	s := profe.quiere(400, "POST", "/profe/curso/1/alumnos", url.Values{"lista": {"Uno, Ana\nDos, Beto\n" + strings.Repeat("x", 130) + "\nTres, Caro"}})
	if n := cuantos(); n != 0 {
		t.Errorf("quedaron %d alumnos cargados a medias", n)
	}
	if !strings.Contains(s, "renglón 3") {
		t.Errorf("no dice cuál es el renglón que está mal: %.300s", s)
	}
	profe.quiere(200, "POST", "/profe/curso/1/alumnos", url.Values{"lista": {"1. Uno, Ana\n2) Dos, Beto\n\n"}})
	s = profe.quiere(200, "POST", "/profe/curso/1/alumnos", url.Values{"lista": {"uno,  ana\nTres, Caro"}})
	if n := cuantos(); n != 3 {
		t.Errorf("al pegar la lista de nuevo quedaron %d alumnos, no 3", n)
	}
	if !strings.Contains(s, "Ya estaba") {
		t.Error("no avisa que Ana ya estaba")
	}
	var nombre string
	if p.base.db.QueryRow("SELECT nombre FROM usuarios WHERE usuario = 'ana.uno'").Scan(&nombre); nombre != "Uno, Ana" {
		t.Errorf("el número de la lista quedó en el nombre: %q", nombre)
	}
}

// Un enunciado o unos casos demasiado largos se avisan: cortarlos callado cambia el ejercicio.
func TestNoCortaCallado(t *testing.T) {
	t.Parallel()
	p := armar(t)
	profe := p.aparte("Profe", true, 0)
	f := url.Values{"titulo": {"Largo"}, "lenguajes": {"c"}, "casos": {"1 => 2"}, "funciones": {"int f(int a)"}, "solucion_lenguaje": {"c"}}
	f.Set("enunciado", strings.Repeat("ñ", 7000)) // 7000 letras que ocupan 14000 bytes
	profe.quiere(200, "POST", "/profe/ejercicio/nuevo", f)
	var largo int
	if p.base.db.QueryRow("SELECT length(enunciado) FROM ejercicios WHERE titulo = 'Largo'").Scan(&largo); largo != 7000 {
		t.Errorf("guardó %d letras de 7000", largo)
	}
	f.Set("titulo", "Muy largo")
	f.Set("casos", strings.Repeat("1 => 2\n", 9000))
	if s := profe.quiere(200, "POST", "/profe/ejercicio/nuevo", f); !strings.Contains(s, "No se guardó") {
		t.Error("cortó los casos sin avisar")
	}
}

// Si se da más tiempo después de publicar, los casos ocultos vuelven a ser ocultos.
func TestReabrirTapaLosOcultos(t *testing.T) {
	t.Parallel()
	p := armar(t)
	c := p.curso("A")
	ana, profe := p.entrar("Ana Uno", false, c), p.entrar("Profe", true, 0)
	ex := p.tarea("examen", -600, -60, c)
	res, _ := json.Marshal(juez.Resultado{Compila: true, Total: 2, Casos: []juez.ResultadoCaso{{Texto: "visto", Paso: true}, {Texto: "secreto", Oculto: true, Detalle: "x"}}})
	n, _ := p.base.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora,estado,resultado,pasados,total) VALUES (?,?,1,'c','x',1,'lista',?,1,2)", ana.id, ex, string(res))
	ruta := fmt.Sprint("/profe/tarea/", ex)
	profe.quiere(200, "POST", ruta+"/publicar", url.Values{})
	if s := ana.quiere(200, "GET", fmt.Sprint("/entrega/", n), nil); !strings.Contains(s, "Caso oculto") {
		t.Fatal("publicado, tendría que verse que hay un caso oculto mal")
	}
	profe.quiere(200, "POST", ruta+"/reloj", url.Values{"accion": {"mas"}, "minutos": {"10"}})
	if s := ana.quiere(200, "GET", fmt.Sprint("/entrega/", n), nil); strings.Contains(s, "Caso oculto") {
		t.Error("con el examen abierto otra vez, muestra el resultado de los ocultos")
	}
}

// Dos toques seguidos al botón, o dos pestañas, son una sola entrega en la cola.
func TestUnaEntregaPorVez(t *testing.T) {
	t.Parallel()
	p := armar(t)
	c := p.curso("A")
	ana := p.entrar("Ana Uno", false, c)
	parar := make(chan struct{})
	defer close(parar)
	p.s.cola.corrige = func(*juez.Ejercicio, juez.Entrega) (*juez.Resultado, error) { <-parar; return bien, nil }
	tarea := p.tarea("practica", -60, 0, c)
	var w sync.WaitGroup
	for range 12 {
		w.Go(func() { ana.pedir("POST", fmt.Sprintf("/tarea/%d/1/entregar", tarea), codigo(buena)) })
	}
	w.Wait()
	var n int
	if p.base.db.QueryRow("SELECT count(*) FROM entregas").Scan(&n); n != 1 {
		t.Errorf("entraron %d entregas a la vez", n)
	}
}

// Si se manda a corregir todo de nuevo mientras una se está corrigiendo, esa también se repite: la
// que está en curso usa los casos de antes.
func TestRecorregirLaQueEstaEnCurso(t *testing.T) {
	t.Parallel()
	c := colaDePrueba(t, 1)
	var mu sync.Mutex
	veces := 0
	empezo, seguir := make(chan struct{}, 9), make(chan struct{})
	c.corrige = func(*juez.Ejercicio, juez.Entrega) (*juez.Resultado, error) {
		mu.Lock()
		veces++
		primera := veces == 1
		mu.Unlock()
		empezo <- struct{}{}
		if primera {
			<-seguir
		}
		return bien, nil
	}
	if err := c.empezar(); err != nil {
		t.Fatal(err)
	}
	<-empezo
	if err := c.repetir(func() error {
		_, err := c.base.hacer("UPDATE entregas SET estado='cola', intentos=0 WHERE tarea_id=1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	close(seguir)
	hasta(t, "corregirla otra vez", func() bool { mu.Lock(); defer mu.Unlock(); return veces == 2 })
	hasta(t, "terminar", func() bool { return c.estados(t)["lista"] == 1 })
}

// Una actualización cortada a la mitad no puede dejar cursos sin dueño: la próxima vez empieza de cero.
func TestActualizarDeUnaSolaVez(t *testing.T) {
	t.Parallel()
	ruta := filepath.Join(t.TempDir(), "juez.db")
	viejo, err := os.ReadFile("testdata/base-vieja.sql")
	if err != nil {
		t.Fatal(err)
	}
	directo := func(q string) {
		t.Helper()
		db, err := sql.Open("sqlite", ruta)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	directo(string(viejo))
	directo("INSERT INTO ejercicios (titulo, lenguajes, funciones, enunciado, casos) VALUES ('Propio','c','','x','1 => 1'); " +
		"DELETE FROM usuarios WHERE profe AND id > (SELECT min(id) FROM usuarios WHERE profe); " +
		"CREATE TRIGGER corte BEFORE UPDATE ON ejercicios BEGIN SELECT RAISE(ABORT, 'se cortó la luz'); END")
	if b, err := Abrir(ruta); err == nil {
		b.Cerrar()
		t.Fatal("tenía que fallar")
	}
	directo("DROP TRIGGER corte")
	b, err := Abrir(ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Cerrar()
	var cursos, conDueno int
	b.db.QueryRow("SELECT (SELECT count(*) FROM cursos), (SELECT count(DISTINCT curso_id) FROM curso_profes)").Scan(&cursos, &conDueno)
	if cursos == 0 || cursos != conDueno {
		t.Errorf("de %d cursos, %d tienen dueño", cursos, conDueno)
	}
}

// El tablero se pide cada tres segundos y un examen junta miles de entregas: solo se leen enteras las
// mejores, que son las que se muestran.
func TestTableroLeeSoloLasMejores(t *testing.T) {
	t.Parallel()
	p := armar(t)
	c := p.curso("A")
	ana := p.entrar("Ana Uno", false, c)
	ex := p.tarea("examen", -60, 600, c)
	for _, pasados := range []int{1, 3, 2, 3} {
		p.base.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora,estado,resultado,pasados,total) VALUES (?,?,1,'c','CODIGO',1,'lista','{\"total\":3}',?,3)", ana.id, ex, pasados)
	}
	todas, err := p.s.livianas(ex, 0)
	if err != nil || len(todas) != 4 {
		t.Fatal(len(todas), err)
	}
	for _, e := range todas {
		if e.Codigo != "" || e.Crudo != "" {
			t.Error("lee el código o el resultado de todas")
		}
	}
	mejores, err := p.s.mejores(ex, 0)
	if err != nil || len(mejores) != 1 {
		t.Fatal(mejores, err)
	}
	if e := mejores[[2]int64{ana.id, 1}]; e.ID != todas[1].ID || e.Codigo != "CODIGO" || e.Resultado() == nil || e.TareaID != ex {
		t.Errorf("la mejor no es la primera de las que más pasaron, o no está completa: %+v", e)
	}
}

// Al que se quitó por error se lo vuelve a sumar y encuentra lo que había entregado.
func TestQuitarYVolver(t *testing.T) {
	t.Parallel()
	p := armar(t)
	profe, otro := p.aparte("Profe", true, 0), p.aparte("Otro", true, 0)
	profe.quiere(200, "POST", "/profe/cursos", url.Values{"nombre": {"1A"}})
	profe.quiere(200, "POST", "/profe/curso/1/alumnos", url.Values{"lista": {"Uno, Ana"}})
	var ana int64
	p.base.db.QueryRow("SELECT id FROM usuarios WHERE usuario = 'ana.uno'").Scan(&ana)
	quien := url.Values{"alumno": {fmt.Sprint(ana)}, "nombre": {"Uno,  Ana María"}}
	otro.quiere(404, "POST", "/profe/curso/1/nombre", quien)
	profe.quiere(200, "POST", "/profe/curso/1/nombre", quien)
	profe.quiere(200, "POST", "/profe/curso/1/quitar", quien)
	s := profe.quiere(200, "POST", "/profe/curso/1/alumnos", url.Values{"lista": {"UNO, Ana Maria"}})
	if !strings.Contains(s, "<code>ana.uno</code>") {
		t.Error("no le devolvió su usuario")
	}
	var activos, todos int
	p.base.db.QueryRow("SELECT sum(activo), count(*) FROM usuarios WHERE NOT profe").Scan(&activos, &todos)
	if activos != 1 || todos != 1 {
		t.Errorf("quedaron %d cuentas y %d activas", todos, activos)
	}
}

func TestBorrarEjercicio(t *testing.T) {
	t.Parallel()
	p := armar(t)
	profe, otro := p.aparte("Profe", true, 0), p.aparte("Otro", true, 0)
	profe.quiere(200, "POST", "/profe/cursos", url.Values{"nombre": {"1A"}})
	nuevo := func(titulo string) (id int64) {
		profe.quiere(200, "POST", "/profe/ejercicio/nuevo", url.Values{"titulo": {titulo}, "lenguajes": {"c"}, "casos": {"1 => 2"}, "solucion_lenguaje": {"c"}, "compartido": {"1"}})
		p.base.db.QueryRow("SELECT id FROM ejercicios WHERE titulo = ?", titulo).Scan(&id)
		return
	}
	usado, libre := nuevo("Usado"), nuevo("Libre")
	profe.quiere(200, "POST", "/profe/nueva", url.Values{"titulo": {"T"}, "tipo": {"practica"}, "cursos": {"1"}, "ejercicios": {fmt.Sprint(usado)}})
	borrar := func(c *cliente, codigo int, id int64) {
		t.Helper()
		c.quiere(codigo, "POST", fmt.Sprintf("/profe/ejercicio/%d/borrar", id), url.Values{})
	}
	borrar(profe, 400, 1)     // viene con el juez
	borrar(profe, 400, usado) // está en una tarea
	borrar(otro, 400, libre)  // compartido, pero de otro
	borrar(profe, 200, libre)
	var quedan int
	if p.base.db.QueryRow("SELECT count(*) FROM ejercicios").Scan(&quedan); quedan != 3 {
		t.Errorf("quedaron %d ejercicios, no 3", quedan)
	}
}

// Cambiar lo que vale un ejercicio cambia las notas que sugiere el juez, y queda en el registro.
func TestCambiarTarea(t *testing.T) {
	t.Parallel()
	p := armar(t)
	c := p.curso("A")
	ana, profe := p.entrar("Ana Uno", false, c), p.entrar("Profe", true, 0)
	tarea := p.tarea("practica", -60, 0, c)
	otro := p.aparte("Otro", true, 0)
	p.base.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora,estado,resultado,pasados,total) VALUES (?,?,1,'c','x',1,'lista','{}',1,3)", ana.id, tarea)
	ruta := fmt.Sprintf("/profe/tarea/%d/cambiar", tarea)
	otro.quiere(404, "POST", ruta, url.Values{"titulo": {"x"}, "puntos1": {"1"}, "puntos2": {"1"}})
	profe.quiere(400, "POST", ruta, url.Values{"titulo": {"T"}, "puntos1": {"mucho"}, "puntos2": {"1"}})
	profe.quiere(400, "POST", ruta, url.Values{"titulo": {"T"}, "puntos1": {"NaN"}, "puntos2": {"1"}})
	profe.quiere(200, "POST", ruta, url.Values{"titulo": {"Nuevo"}, "puntos1": {"2,5"}, "puntos2": {"0"}})
	if s := ana.quiere(200, "GET", fmt.Sprint("/tarea/", tarea), nil); !strings.Contains(s, "<b>0,83</b> de 2,5 puntos") {
		t.Errorf("la nota no siguió a los puntos: %s", s)
	}
	if s := profe.quiere(200, "GET", "/profe/registro", nil); !strings.Contains(s, "valía 10 y ahora vale 2,5") || !strings.Contains(s, "que era «T practica»") {
		t.Error("no quedó en el registro")
	}
}

// Después de entrar se vuelve a la página que se había pedido, y solo a una de este sitio.
func TestDestino(t *testing.T) {
	t.Parallel()
	for ruta, quiere := range map[string]string{
		"/tarea/3/1": "/tarea/3/1", "": "/", "/": "/", "//malo.example": "/", `/\malo.example`: "/", "https://malo.example": "/", "/a\nb": "/", "/\tb": "/", "tarea": "/",
	} {
		if d := destino(ruta); d != quiere {
			t.Errorf("%q manda a %q", ruta, d)
		}
	}
	p := armar(t)
	c := p.curso("A")
	u, clave, _ := p.base.CrearUsuario("Ana Uno", "", false, c)
	ruta := fmt.Sprint("/tarea/", p.tarea("practica", -60, 0, c))
	ana := p.anonimo()
	if s := ana.quiere(200, "GET", ruta, nil); !strings.Contains(s, `name="volver" value="`+ruta+`"`) {
		t.Error("el ingreso no recuerda la página")
	}
	if s := ana.quiere(200, "POST", "/entrar", url.Values{"usuario": {u}, "clave": {clave}, "volver": {ruta}}); !strings.Contains(s, "Contar vocales") {
		t.Error("no volvió a la tarea")
	}
}

func TestUnSoloJuezPorCarpeta(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	a, err := Reservar(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Reservar(d); err == nil {
		t.Error("dejó encender dos con los mismos datos")
	}
	a.Close()
	b, err := Reservar(d)
	if err != nil {
		t.Fatal("no se soltó:", err)
	}
	b.Close()
}
