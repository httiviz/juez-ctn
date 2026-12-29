package web

import (
	"cmp"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"juez-ctn/juez"
)

// ---- cursos y alumnos ----

func (s *Servidor) cursos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	cs, err := s.cursosPara(u)
	if err != nil {
		return err
	}
	return s.pagina(w, "cursos", u, map[string]any{"Cursos": cs})
}

func (s *Servidor) crearCurso(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	nombre := strings.Join(strings.Fields(texto(r, "nombre", 60)), " ")
	if nombre == "" {
		return mal("Escribí el nombre del curso.")
	}
	var dueno string
	if s.base.db.QueryRow(`SELECT u.nombre FROM cursos c JOIN curso_profes p ON p.curso_id = c.id JOIN usuarios u ON u.id = p.profe_id
	  WHERE c.nombre = ? ORDER BY p.dueno DESC, u.id LIMIT 1`, nombre).Scan(&dueno); dueno != "" {
		return mal("El curso %s ya existe. Pedile a %s que te sume desde la página del curso.", nombre, dueno)
	}
	var n int64
	if err := s.base.junto(func(tx *sql.Tx) error {
		res, err := tx.Exec("INSERT INTO cursos (nombre) VALUES (?)", nombre)
		if err != nil {
			return err
		}
		n, _ = res.LastInsertId()
		if _, err := tx.Exec("INSERT INTO curso_profes VALUES (?,?,1)", n, u.ID); err != nil {
			return err
		}
		return anotar(tx, u, lugar{Curso: n}, "Creó el curso")
	}); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/curso/", n), http.StatusSeeOther)
	return nil
}

type Credencial struct{ Nombre, Usuario, Clave string }

func (s *Servidor) mostrarCurso(w http.ResponseWriter, u *Usuario, curso int64, nuevas []Credencial, repetidos ...string) error {
	c, err := s.cursoPara(u, curso)
	if err != nil {
		return err
	}
	profes, err := s.socios(u, "curso", curso)
	if err != nil {
		return err
	}
	as, err := s.base.alumnos("WHERE u.curso_id = ? AND u.activo", curso)
	if err != nil {
		return err
	}
	return s.pagina(w, "curso", u, map[string]any{"Curso": c, "Alumnos": as, "Nuevas": nuevas, "Profes": profes, "Repetidos": strings.Join(repetidos, "; ")})
}

func (s *Servidor) curso(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	return s.mostrarCurso(w, u, id(r, "c"), nil)
}

// reNumero es el número de orden que traen muchas listas: «1. Benítez, Ana» o «1) Benítez, Ana».
var reNumero = regexp.MustCompile(`^\d+(?:\s*[.)°-]+\s*|\s+|$)`)

// deLaLista saca el nombre de un renglón. Lo copiado de una planilla trae apellido y nombre en dos columnas.
func deLaLista(renglon string) string {
	l := reNumero.ReplaceAllString(strings.TrimSpace(renglon), "")
	if apellido, pila, dos := strings.Cut(l, "\t"); dos && !strings.Contains(l, ",") {
		l = apellido + ", " + pila
	}
	return strings.Trim(strings.Join(strings.Fields(l), " "), ", ")
}

// sumarAlumnos carga la lista entera o nada: las claves se ven una sola vez, y si se cargara la mitad
// nadie sabría las de esos alumnos. A quien se había quitado del curso le devuelve su cuenta.
func (s *Servidor) sumarAlumnos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	curso := id(r, "c")
	if _, err := s.cursoPara(u, curso); err != nil {
		return err
	}
	lista := strings.Split(entero(r, "lista"), "\n")
	if len(lista) > 80 {
		return mal("Son más de 80 renglones. Cargá la lista en partes.")
	}
	activos, err := s.base.alumnos("WHERE u.curso_id = ? AND u.activo AND NOT u.profe", curso)
	if err != nil {
		return err
	}
	quitados, err := s.base.alumnos("WHERE u.curso_id = ? AND NOT u.activo AND NOT u.profe", curso)
	if err != nil {
		return err
	}
	estan, antes := map[string]bool{}, map[string]Usuario{}
	for _, a := range activos {
		estan[llano(a.Nombre)] = true
	}
	for _, a := range quitados {
		antes[llano(a.Nombre)] = a
	}
	var nuevas []Credencial
	var repetidos []string
	for i, l := range lista {
		nombre := deLaLista(l)
		if nombre == "" {
			continue
		}
		if utf8.RuneCountInString(nombre) > maxNombre {
			return mal("El renglón %d es demasiado largo para ser un nombre. No se cargó a nadie: arreglalo y pegá la lista otra vez.", i+1)
		}
		if k := llano(nombre); estan[k] {
			repetidos = append(repetidos, nombre)
		} else {
			estan[k] = true
			nuevas = append(nuevas, Credencial{Nombre: nombre, Clave: claveNueva()})
		}
	}
	if len(nuevas) == 0 && len(repetidos) == 0 {
		return mal("Pegá al menos un nombre, uno por renglón.")
	}
	if len(nuevas) == 0 {
		return s.mostrarCurso(w, u, curso, nil, repetidos...)
	}
	cifradas := make([]string, len(nuevas))
	for i, n := range nuevas {
		cifradas[i] = cifrarClave(n.Clave)
	}
	if err := s.base.junto(func(tx *sql.Tx) error {
		for i := range nuevas {
			n := &nuevas[i]
			if a, estuvo := antes[llano(n.Nombre)]; estuvo {
				n.Usuario = a.Usuario
				if _, err := tx.Exec("UPDATE usuarios SET activo = 1, clave = ? WHERE id = ?", cifradas[i], a.ID); err != nil {
					return err
				}
				if _, err := tx.Exec("DELETE FROM sesiones WHERE usuario_id = ?", a.ID); err != nil {
					return err
				}
				continue
			}
			var err error
			if n.Usuario, err = agregarUsuario(tx, n.Nombre, "", cifradas[i], false, curso); err != nil {
				return err
			}
		}
		return anotar(tx, u, lugar{Curso: curso}, "Sumó alumnos: "+nombresDe(nuevas))
	}); err != nil {
		return err
	}
	return s.mostrarCurso(w, u, curso, nuevas, repetidos...)
}

// corregirNombre arregla un nombre mal escrito. El usuario y la clave no cambian.
func (s *Servidor) corregirNombre(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	curso := id(r, "c")
	if _, err := s.cursoPara(u, curso); err != nil {
		return err
	}
	as, err := s.base.alumnos("WHERE u.id = ? AND u.curso_id = ? AND u.activo AND NOT u.profe", r.FormValue("alumno"), curso)
	if err != nil {
		return err
	}
	if len(as) == 0 {
		return noExiste
	}
	nombre := strings.Join(strings.Fields(texto(r, "nombre", maxNombre)), " ")
	if nombre == "" {
		return mal("Escribí el nombre.")
	}
	if a := as[0]; nombre != a.Nombre {
		if err := s.cambiar(u, lugar{Curso: curso, Alumno: a.ID}, "Corrigió el nombre, que era «"+a.Nombre+"»", "UPDATE usuarios SET nombre = ? WHERE id = ?", nombre, a.ID); err != nil {
			return err
		}
	}
	http.Redirect(w, r, fmt.Sprintf("/profe/curso/%d/alumno/%d", curso, as[0].ID), http.StatusSeeOther)
	return nil
}

// claveNuevaPara cambia la clave de un alumno, o la de todo el curso, y cierra sus sesiones.
func (s *Servidor) claveNuevaPara(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	curso := id(r, "c")
	if _, err := s.cursoPara(u, curso); err != nil {
		return err
	}
	consulta, args := "WHERE u.curso_id = ? AND u.activo AND NOT u.profe", []any{curso}
	if r.FormValue("todos") == "" {
		consulta, args = consulta+" AND u.id = ?", append(args, r.FormValue("alumno"))
	}
	as, err := s.base.alumnos(consulta, args...)
	if err != nil {
		return err
	}
	var nuevas []Credencial
	var cifradas []string
	for _, a := range as {
		clave := claveNueva()
		nuevas, cifradas = append(nuevas, Credencial{a.Nombre, a.Usuario, clave}), append(cifradas, cifrarClave(clave))
	}
	// Todas o ninguna: una clave que cambió y no se llegó a mostrar deja al alumno afuera.
	if err := s.base.junto(func(tx *sql.Tx) error {
		for i, a := range as {
			if _, err := tx.Exec("UPDATE usuarios SET clave = ? WHERE id = ?", cifradas[i], a.ID); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM sesiones WHERE usuario_id = ?", a.ID); err != nil {
				return err
			}
			if err := anotar(tx, u, lugar{Curso: curso, Alumno: a.ID}, "Le dio una clave nueva"); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, a := range as {
		s.intentos.olvidar(a.Usuario)
	}
	return s.mostrarCurso(w, u, curso, nuevas)
}

// quitarAlumno desactiva la cuenta. Sus entregas quedan.
func (s *Servidor) quitarAlumno(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	curso := id(r, "c")
	if _, err := s.cursoPara(u, curso); err != nil {
		return err
	}
	as, err := s.base.alumnos("WHERE u.id = ? AND u.curso_id = ? AND u.activo AND NOT u.profe", r.FormValue("alumno"), curso)
	if err != nil {
		return err
	}
	for _, a := range as {
		if err := s.cambiar(u, lugar{Curso: curso, Alumno: a.ID}, "Quitó al alumno", "UPDATE usuarios SET activo = 0 WHERE id = ?", a.ID); err != nil {
			return err
		}
	}
	http.Redirect(w, r, fmt.Sprint("/profe/curso/", id(r, "c")), http.StatusSeeOther)
	return nil
}

func nombresDe(cs []Credencial) string {
	var r []string
	for _, c := range cs {
		r = append(r, c.Nombre)
	}
	return strings.Join(r, "; ")
}

// ---- ejercicios ----

func (s *Servidor) ejercicios(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	es, err := s.ejerciciosPara(u)
	if err != nil {
		return err
	}
	return s.pagina(w, "ejercicios", u, map[string]any{"Grupos": agrupar(es)})
}

type grupoEjercicios struct {
	Nombre     string
	Ejercicios []Ejercicio
}

// agrupar junta los ejercicios por examen o guía, en el orden en que se cargaron.
func agrupar(es []Ejercicio) []grupoEjercicios {
	var r []grupoEjercicios
	for _, e := range es {
		i := slices.IndexFunc(r, func(g grupoEjercicios) bool { return g.Nombre == e.Grupo })
		if i < 0 {
			i, r = len(r), append(r, grupoEjercicios{Nombre: e.Grupo})
		}
		r[i].Ejercicios = append(r[i].Ejercicios, e)
	}
	return r
}

func (s *Servidor) editarEjercicio(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	e := &Ejercicio{Fuente: juez.Fuente{Lenguajes: "c"}, SolucionLenguaje: "c"}
	if r.PathValue("e") != "nuevo" {
		var err error
		if e, err = s.ejercicioPara(u, id(r, "e")); err != nil {
			return err
		}
	}
	return s.editor(w, u, map[string]any{"E": e})
}

// enMisTareas elige las tareas de un profe que tienen un ejercicio.
const enMisTareas = "WHERE t.id IN (SELECT tarea_id FROM tarea_ejercicios WHERE ejercicio_id = ?) AND t.id IN (" + tareasDeProfe + "? AND dueno) "

// editor muestra el ejercicio como está en datos, guardado o no.
func (s *Servidor) editor(w http.ResponseWriter, u *Usuario, datos map[string]any) error {
	e := datos["E"].(*Ejercicio)
	if e.ID != 0 && e.ProfeID != u.ID { // al guardar queda una copia
		datos["Ajeno"] = true
	}
	if e.ID != 0 {
		ts, err := filas(s.base, (*Tarea).campos, verTareas+enMisTareas+"ORDER BY t.abre DESC", e.ID, u.ID)
		if err != nil {
			return err
		}
		datos["Usan"] = ts
	}
	datos["Alto"] = min(24, max(9, strings.Count(e.Casos, "\n")+2))
	if ej, err := e.Fuente.Interpretar(); err == nil {
		datos["Leidos"], datos["Interpretado"] = ej.Casos, ej
	}
	return s.pagina(w, "ejercicio", u, datos)
}

// ejercicioEscrito arma el ejercicio con lo que hay en el formulario.
func (s *Servidor) ejercicioEscrito(r *http.Request, u *Usuario) (e, antes *Ejercicio, err error) {
	e = &Ejercicio{Solucion: strings.ReplaceAll(r.FormValue("solucion"), "\r\n", "\n"), SolucionLenguaje: r.FormValue("solucion_lenguaje")}
	e.Titulo, e.Grupo, e.Enunciado = texto(r, "titulo", 120), texto(r, "grupo", 120), entero(r, "enunciado")
	e.Lenguajes, e.Funciones, e.Casos = strings.Join(r.Form["lenguajes"], ", "), entero(r, "funciones"), entero(r, "casos")
	e.Temas, e.Compartido = ordenarTemas(texto(r, "temas", 300)), r.FormValue("compartido") != ""
	if r.PathValue("e") != "nuevo" {
		if antes, err = s.ejercicioPara(u, id(r, "e")); err == nil {
			e.ID, e.ProfeID, e.Profe = antes.ID, antes.ProfeID, antes.Profe
		}
	}
	return
}

// demasiado dice qué parte del ejercicio es más larga de lo que se acepta, o nada.
func (e *Ejercicio) demasiado() string {
	for _, x := range []struct {
		que, texto string
		max        int
	}{{"El enunciado", e.Enunciado, 20000}, {"La lista de funciones", e.Funciones, 4000}, {"La lista de casos", e.Casos, 40000}} {
		if n := utf8.RuneCountInString(x.texto); n > x.max {
			return fmt.Sprintf("%s tiene %d letras y el máximo es %d", x.que, n, x.max)
		}
	}
	return ""
}

// proponerCasos completa el formulario con casos sacados de la solución. No guarda nada: los
// resultados salen de un programa, y si están bien lo sabe el profe.
func (s *Servidor) proponerCasos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	if !s.proponiendo.TryLock() { // prueba la solución muchas veces: de a una, para no frenar la cola
		return falla{http.StatusTooManyRequests, "El juez está proponiendo casos para otro profe. Volvé atrás y probá de nuevo en unos segundos: no se perdió lo que escribiste."}
	}
	defer s.proponiendo.Unlock()
	e, _, err := s.ejercicioEscrito(r, u)
	if err != nil {
		return err
	}
	datos := map[string]any{"E": e}
	if x := e.demasiado(); x != "" {
		datos["Motivo"] = x + "."
		return s.editor(w, u, datos)
	}
	conTiempo(w)
	p, err := juez.Proponer(e.Fuente, juez.Entrega{Lenguaje: e.SolucionLenguaje, Codigo: e.Solucion})
	var motivo juez.Motivo
	if errors.As(err, &motivo) {
		datos["Motivo"] = motivo.Error()
	} else if err != nil {
		return err
	} else {
		e.Funciones, e.Casos, datos["Propuesta"] = p.Funciones, p.Casos, p
	}
	return s.editor(w, u, datos)
}

func (s *Servidor) guardarEjercicio(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	e, antes, err := s.ejercicioEscrito(r, u)
	if err != nil {
		return err
	}
	datos := map[string]any{"E": e}
	ej, err := e.Interpretar()
	if x := e.demasiado(); x != "" {
		err = errors.New(x)
	}
	if err != nil {
		datos["Error"] = "No se guardó: " + err.Error() + "."
		return s.editor(w, u, datos)
	}
	if ej.Lenguajes[0] == "respuesta" {
		e.SolucionLenguaje = "respuesta"
	}
	if strings.TrimSpace(e.Solucion) != "" {
		conTiempo(w)
		ej.Solucion = juez.Entrega{Lenguaje: e.SolucionLenguaje, Codigo: e.Solucion}
		res, err := juez.Corregir(ej, juez.Entrega{Lenguaje: e.SolucionLenguaje, Codigo: e.Solucion})
		if err != nil {
			return err
		}
		e.Comprobado = res.Compila && res.Pasados == res.Total
		datos["SinLimites"] = e.Comprobado && ej.Repasa() && ej.Limites == juez.Limites{}
		inf := &Informe{Entrega: &Entrega{Estado: "lista", Codigo: e.Solucion}, ConTodos: true, Compila: res.Compila, Errores: res.Errores, Avisos: res.Avisos,
			Casos: res.Casos, Pasados: res.Pasados, Total: res.Total, SinProbar: res.SinProbar, Desparejo: ej.Desparejo()}
		for _, c := range res.Casos {
			inf.Tira = append(inf.Tira, marca{map[bool]string{true: "si", false: "no"}[c.Paso]})
		}
		datos["Informe"] = inf
	}
	args := []any{e.Titulo, e.Grupo, e.Lenguajes, e.Funciones, e.Enunciado, e.Casos, e.Solucion, e.SolucionLenguaje, e.Comprobado, e.Temas, e.Compartido}
	var tocadas []Tarea
	if antes != nil {
		if tocadas, err = filas(s.base, (*Tarea).campos, verTareas+enMisTareas, e.ID, u.ID); err != nil {
			return err
		}
	}
	if antes != nil && antes.ProfeID == u.ID {
		err = s.base.junto(func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE ejercicios SET titulo=?, grupo=?, lenguajes=?, funciones=?, enunciado=?, casos=?, solucion=?, solucion_lenguaje=?, comprobado=?, temas=?, compartido=? WHERE id=?", append(args, e.ID)...)
			return cmp.Or(err, anotarEjercicio(tx, u, antes, e, tocadas))
		})
	} else {
		if r.FormValue("reemplazar") == "" {
			tocadas = nil
		}
		err = s.base.junto(func(tx *sql.Tx) error {
			res, err := tx.Exec("INSERT INTO ejercicios (titulo, grupo, lenguajes, funciones, enunciado, casos, solucion, solucion_lenguaje, comprobado, temas, compartido, profe_id) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)", append(args, u.ID)...)
			if err != nil {
				return err
			}
			e.ID, _ = res.LastInsertId()
			for _, t := range tocadas { // la tarea y lo que ya se entregó pasan a la copia
				for _, tabla := range []string{"tarea_ejercicios", "entregas", "borradores"} {
					if _, err := tx.Exec("UPDATE "+tabla+" SET ejercicio_id = ? WHERE tarea_id = ? AND ejercicio_id = ?", e.ID, t.ID, antes.ID); err != nil {
						return err
					}
				}
			}
			return anotarEjercicio(tx, u, antes, e, tocadas)
		})
		datos["Copia"], e.ProfeID, e.Profe = antes != nil, u.ID, u.Nombre
	}
	if err != nil {
		return err
	}
	datos["Guardado"] = true
	return s.editor(w, u, datos)
}

// borrarEjercicio saca uno propio que no se usa en ninguna tarea.
func (s *Servidor) borrarEjercicio(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	e, err := s.ejercicioPara(u, id(r, "e"))
	if err != nil {
		return err
	}
	if e.ProfeID != u.ID {
		return mal("Solo se pueden borrar los ejercicios tuyos.")
	}
	if err := s.base.junto(func(tx *sql.Tx) error {
		var usan int
		if err := tx.QueryRow("SELECT count(*) FROM tarea_ejercicios WHERE ejercicio_id = ?", e.ID).Scan(&usan); err != nil {
			return err
		}
		if usan > 0 {
			return mal("Ese ejercicio está en una tarea. Para borrarlo, borrá primero la tarea.")
		}
		if _, err := tx.Exec("DELETE FROM ejercicios WHERE id = ?", e.ID); err != nil {
			return err
		}
		return anotar(tx, u, lugar{}, "Borró el ejercicio «"+e.Titulo+"»")
	}); err != nil {
		return err
	}
	http.Redirect(w, r, "/profe/ejercicios", http.StatusSeeOther)
	return nil
}

// anotarEjercicio deja escrito en cada tarea que le cambiaron algo de lo que sale la nota.
func anotarEjercicio(tx *sql.Tx, u *Usuario, antes, e *Ejercicio, tareas []Tarea) error {
	if antes == nil {
		return nil
	}
	var que []string
	for _, x := range [][3]string{{"los casos", antes.Casos, e.Casos}, {"la solución", antes.Solucion, e.Solucion}, {"las funciones", antes.Funciones, e.Funciones}} {
		if strings.TrimSpace(x[1]) != strings.TrimSpace(x[2]) {
			que = append(que, x[0])
		}
	}
	if len(que) == 0 {
		return nil
	}
	for _, t := range tareas {
		if err := anotar(tx, u, lugar{Tarea: t.ID}, fmt.Sprintf("Cambió %s de «%s»", strings.Join(que, ", "), e.Titulo)); err != nil {
			return err
		}
	}
	return nil
}

// copiaPropia da el ejercicio que va en una tarea: si es de otro profe se copia, para que un cambio
// suyo no toque un examen ajeno.
func copiaPropia(tx *sql.Tx, u *Usuario, e *Ejercicio) (int64, error) {
	if e.ProfeID == 0 || e.ProfeID == u.ID {
		return e.ID, nil
	}
	const todo = "titulo, grupo, lenguajes, funciones, enunciado, casos, solucion, solucion_lenguaje, comprobado, temas"
	var ya int64
	err := tx.QueryRow("SELECT id FROM ejercicios WHERE profe_id = ? AND ("+todo+") = (SELECT "+todo+" FROM ejercicios WHERE id = ?) LIMIT 1", u.ID, e.ID).Scan(&ya)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return ya, err
	}
	res, err := tx.Exec("INSERT INTO ejercicios ("+todo+", profe_id) SELECT "+todo+", ? FROM ejercicios WHERE id = ?", u.ID, e.ID)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ---- tareas ----

func (s *Servidor) formularioTarea(w http.ResponseWriter, r *http.Request, u *Usuario, error string) error {
	cs, err := s.cursosPara(u)
	if err != nil {
		return err
	}
	es, err := s.ejerciciosPara(u)
	if err != nil {
		return err
	}
	return s.pagina(w, "nueva", u, map[string]any{"Cursos": cs, "Grupos": agrupar(es), "Error": error, "F": r.Form,
		"Abre": cmp.Or(r.FormValue("abre"), time.Now().Add(10*time.Minute).Truncate(5*time.Minute).Format("2006-01-02T15:04"))})
}

func (s *Servidor) nuevaTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	return s.formularioTarea(w, r, u, "")
}

func (s *Servidor) crearTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	titulo, tipo := texto(r, "titulo", 120), r.FormValue("tipo")
	minutos, _ := strconv.Atoi(r.FormValue("minutos"))
	abre, cierra := ahora(), int64(0)
	if r.FormValue("cuando") == "despues" {
		t, err := time.ParseInLocation("2006-01-02T15:04", r.FormValue("abre"), time.Local)
		if err != nil {
			return s.formularioTarea(w, r, u, "Elegí el día y la hora en que empieza.")
		}
		if abre = t.UnixMilli(); abre < ahora()-60_000 {
			return s.formularioTarea(w, r, u, "Esa hora ya pasó: elegí otra, o que empiece ahora.")
		}
	}
	switch {
	case titulo == "":
		return s.formularioTarea(w, r, u, "Falta el título.")
	case !slices.Contains([]string{"practica", "examen", "competencia"}, tipo):
		return s.formularioTarea(w, r, u, "Elegí si es práctica, examen o competencia.")
	case len(r.Form["cursos"]) == 0:
		return s.formularioTarea(w, r, u, "Elegí al menos un curso.")
	case len(r.Form["ejercicios"]) == 0:
		return s.formularioTarea(w, r, u, "Elegí al menos un ejercicio.")
	case tipo != "practica" && (minutos < 1 || minutos > 600):
		return s.formularioTarea(w, r, u, "La duración va de 1 a 600 minutos.")
	}
	if tipo != "practica" {
		cierra = abre + int64(minutos)*60000
	}
	// Lo que llega en el formulario puede estar armado a mano: solo valen los cursos y ejercicios que ve.
	var cursos []int64
	for _, x := range r.Form["cursos"] {
		n, _ := strconv.ParseInt(x, 10, 64)
		if _, err := s.cursoPara(u, n); err != nil {
			return err
		}
		cursos = append(cursos, n)
	}
	type elegido struct {
		*Ejercicio
		puntos float64
	}
	var elegidos []elegido
	for _, x := range r.Form["ejercicios"] {
		n, _ := strconv.ParseInt(x, 10, 64)
		e, err := s.ejercicioPara(u, n)
		if err != nil {
			return err
		}
		p, ok := leerPuntos(cmp.Or(r.FormValue("puntos"+x), "10"))
		if !ok {
			return s.formularioTarea(w, r, u, "Los puntos de «"+e.Titulo+"» tienen que ser un número entre 0 y 1000.")
		}
		elegidos = append(elegidos, elegido{e, p})
	}
	var tarea int64
	err := s.base.junto(func(tx *sql.Tx) error {
		// El número no se repite ni aunque se haya borrado una tarea: el registro todavía la nombra.
		if err := tx.QueryRow("SELECT 1 + max(coalesce((SELECT max(id) FROM tareas), 0), coalesce((SELECT max(tarea_id) FROM registro), 0))").Scan(&tarea); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO tareas (id, titulo, tipo, abre, cierra) VALUES (?,?,?,?,?)", tarea, titulo, tipo, abre, cierra); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO tarea_profes VALUES (?,?,1)", tarea, u.ID); err != nil {
			return err
		}
		for _, c := range cursos {
			if _, err := tx.Exec("INSERT INTO tarea_cursos VALUES (?,?) ON CONFLICT DO NOTHING", tarea, c); err != nil {
				return err
			}
		}
		for i, e := range elegidos {
			n, err := copiaPropia(tx, u, e.Ejercicio)
			if err != nil {
				return err
			}
			if _, err := tx.Exec("INSERT INTO tarea_ejercicios VALUES (?,?,?,?) ON CONFLICT DO NOTHING", tarea, n, i, e.puntos); err != nil {
				return err
			}
		}
		return anotar(tx, u, lugar{Tarea: tarea}, "Creó la tarea «"+titulo+"»")
	})
	if err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", tarea), http.StatusSeeOther)
	return nil
}

type filaTablero struct {
	Alumno    Usuario
	Celdas    []celda
	Suma      float64
	Nota      *Nota
	Conexion  string // clase: bien, lejos, nunca
	Hace      string
	Salidas   int
	Equipos   int
	Entregado bool
}

type celda struct {
	Tira    []marca
	Dice    string
	Entrega *Entrega
}

type resumenEjercicio struct {
	Ejercicio Ejercicio
	Entregas  int
	Completos int
	Dificil   string // el caso que más falla
	Fallan    int
}

func (s *Servidor) armarTablero(t *Tarea) ([]filaTablero, []resumenEjercicio, float64, error) {
	es, err := s.base.ejerciciosDe(t.ID)
	if err != nil {
		return nil, nil, 0, err
	}
	alumnos, err := s.alumnosDe(t.ID)
	if err != nil {
		return nil, nil, 0, err
	}
	mejores, err := s.mejores(t.ID, 0)
	if err != nil {
		return nil, nil, 0, err
	}
	type cuenta struct {
		u    int64
		tipo string
		n    int
	}
	cs, err := filas(s.base, func(c *cuenta) []any { return []any{&c.u, &c.tipo, &c.n} }, "SELECT usuario_id, tipo, count(*) FROM eventos WHERE tarea_id=? GROUP BY 1, 2", t.ID)
	if err != nil {
		return nil, nil, 0, err
	}
	eventos := map[string]int{}
	for _, c := range cs {
		eventos[fmt.Sprint(c.u, c.tipo)] = c.n
	}
	type notaDe struct {
		u int64
		Nota
	}
	ns, err := filas(s.base, func(n *notaDe) []any { return []any{&n.u, &n.Puntos, &n.Comentario} }, "SELECT usuario_id, puntos, comentario FROM notas WHERE tarea_id=?", t.ID)
	if err != nil {
		return nil, nil, 0, err
	}
	notas := map[int64]*Nota{}
	for i := range ns {
		notas[ns[i].u] = &ns[i].Nota
	}

	resumen := make([]resumenEjercicio, len(es))
	fallos := make([]map[string]int, len(es))
	cuantos := make([]int, len(es))
	var total float64
	for i, e := range es {
		resumen[i].Ejercicio, fallos[i], cuantos[i] = e, map[string]int{}, e.CuantosCasos()
		total += e.Puntos
	}
	var fs []filaTablero
	for _, a := range alumnos {
		f := filaTablero{Alumno: a, Nota: notas[a.ID], Salidas: eventos[fmt.Sprint(a.ID, "salio")], Equipos: eventos[fmt.Sprint(a.ID, "equipo")]}
		s.mu.Lock()
		v, estuvo := s.vistos[[2]int64{t.ID, a.ID}]
		s.mu.Unlock()
		hace := (ahora() - v.hora) / 1000
		switch {
		case !estuvo:
			f.Conexion, f.Hace = "nunca", "No entró"
		case hace > 25:
			f.Conexion, f.Hace = "lejos", fmt.Sprintf("Sin señal hace %d s", hace)
			if hace > 120 {
				f.Hace = fmt.Sprintf("Sin señal hace %d min", hace/60)
			}
		default:
			f.Conexion, f.Hace = "bien", "Conectado"
		}
		for i, e := range es {
			en := mejores[[2]int64{a.ID, e.ID}]
			c := celda{Tira: tira(en, cuantos[i], false), Entrega: en}
			switch {
			case en == nil:
				c.Dice = "Sin entregar"
			case en.Estado == "cola":
				c.Dice = "Corrigiendo"
			case en.Estado == "falla":
				c.Dice = "Falló el juez"
			default:
				c.Dice = fmt.Sprintf("%d de %d", en.Pasados, en.Total)
				if en.Desparejo() {
					c.Dice += ", " + valor(puntos(&e, en), 1)
				}
			}
			if en != nil {
				f.Entregado = true
				resumen[i].Entregas++
				if en.Total > 0 && en.Pasados == en.Total {
					resumen[i].Completos++
				}
				if r := en.Resultado(); r != nil {
					for _, x := range r.Casos {
						if !x.Paso {
							if x.Repaso { // cada alumno falla con otros datos
								x.Texto = "Repaso con datos nuevos"
							}
							fallos[i][x.Texto]++
						}
					}
				}
			}
			f.Suma += puntos(&e, en)
			f.Celdas = append(f.Celdas, c)
		}
		fs = append(fs, f)
	}
	for i := range resumen {
		for texto, n := range fallos[i] {
			if n > resumen[i].Fallan || n == resumen[i].Fallan && texto < resumen[i].Dificil {
				resumen[i].Dificil, resumen[i].Fallan = texto, n
			}
		}
	}
	return fs, resumen, total, nil
}

func (s *Servidor) tablero(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	fs, resumen, total, err := s.armarTablero(t)
	if err != nil {
		return err
	}
	conectados, enCola := 0, 0
	for _, f := range fs {
		if f.Conexion == "bien" {
			conectados++
		}
	}
	s.base.db.QueryRow("SELECT count(*) FROM entregas WHERE tarea_id = ? AND estado = 'cola'", t.ID).Scan(&enCola)
	profes, err := s.socios(u, "tarea", t.ID)
	if err != nil {
		return err
	}
	nombre := "tablero"
	if r.Header.Get("X-Parte") != "" {
		nombre = "tablero-parte"
	}
	return s.pagina(w, nombre, u, map[string]any{"Tarea": t, "Filas": fs, "Resumen": resumen, "Total": total,
		"Conectados": conectados, "EnCola": enCola, "Profes": profes})
}

func (s *Servidor) reloj(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	switch accion := r.FormValue("accion"); {
	case accion == "empezar" && t.Antes():
		cierra := int64(0)
		if t.Cierra > 0 {
			cierra = ahora() + t.Cierra - t.Abre
		}
		err = s.cambiar(u, lugar{Tarea: t.ID}, "La empezó antes de la hora", "UPDATE tareas SET abre=?, cierra=? WHERE id=?", ahora(), cierra, t.ID)
	case accion == "mas" && t.Cierra > 0:
		minutos, _ := strconv.ParseInt(r.FormValue("minutos"), 10, 64)
		if minutos < 1 || minutos > 180 {
			return mal("Se pueden sumar de 1 a 180 minutos.")
		}
		hizo := fmt.Sprintf("Sumó %d minutos", minutos)
		if t.Publicada { // si se vuelve a rendir, los casos ocultos se vuelven a tapar
			hizo += " y ocultó las notas"
		}
		err = s.cambiar(u, lugar{Tarea: t.ID}, hizo, "UPDATE tareas SET cierra=?, recogida=0, publicada=0 WHERE id=?", max(t.Cierra, ahora())+minutos*60000, t.ID)
	case accion == "cerrar" && t.Abierta():
		err = s.cambiar(u, lugar{Tarea: t.ID}, "La terminó antes de la hora", "UPDATE tareas SET cierra=? WHERE id=?", ahora(), t.ID)
	}
	if err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
	return nil
}

// cambiarTarea corrige el título y cuánto vale cada ejercicio, también con entregas hechas: la nota se
// calcula al mirarla.
func (s *Servidor) cambiarTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	es, err := s.base.ejerciciosDe(t.ID)
	if err != nil {
		return err
	}
	titulo := texto(r, "titulo", 120)
	if titulo == "" {
		return mal("Falta el título.")
	}
	var hizo []string
	if titulo != t.Titulo {
		hizo = append(hizo, fmt.Sprintf("Le cambió el título, que era «%s»", t.Titulo))
	}
	puntos := make([]float64, len(es))
	for i, e := range es {
		p, ok := leerPuntos(r.FormValue(fmt.Sprint("puntos", e.ID)))
		if !ok {
			return mal("Los puntos de «%s» tienen que ser un número entre 0 y 1000.", e.Titulo)
		}
		if puntos[i] = p; p != e.Puntos {
			hizo = append(hizo, fmt.Sprintf("«%s» valía %s y ahora vale %s", e.Titulo, num(e.Puntos), num(p)))
		}
	}
	if len(hizo) > 0 {
		if err := s.base.junto(func(tx *sql.Tx) error {
			if _, err := tx.Exec("UPDATE tareas SET titulo = ? WHERE id = ?", titulo, t.ID); err != nil {
				return err
			}
			for i, e := range es {
				if _, err := tx.Exec("UPDATE tarea_ejercicios SET puntos = ? WHERE tarea_id = ? AND ejercicio_id = ?", puntos[i], t.ID, e.ID); err != nil {
					return err
				}
			}
			return anotar(tx, u, lugar{Tarea: t.ID}, strings.Join(hizo, ". "))
		}); err != nil {
			return err
		}
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
	return nil
}

// leerPuntos lee lo que vale un ejercicio. Con 0 se corrige pero no suma.
func leerPuntos(v string) (float64, bool) {
	p, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(v), ",", ".", 1), 64)
	return centesimos(p), err == nil && p >= 0 && p <= 1000
}

func (s *Servidor) publicar(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if !t.Cerrada() {
		return mal("Las notas se publican cuando termina el examen.")
	}
	publica := r.FormValue("ocultar") == ""
	if err := s.cambiar(u, lugar{Tarea: t.ID}, map[bool]string{true: "Publicó las notas", false: "Ocultó las notas"}[publica], "UPDATE tareas SET publicada = ? WHERE id = ?", publica, t.ID); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
	return nil
}

// recorregir vuelve a poner todo en la cola: sirve cuando se arregla un caso mal escrito.
func (s *Servidor) recorregir(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if err := s.cola.repetir(func() error {
		return s.cambiar(u, lugar{Tarea: t.ID}, "Mandó a corregir todas las entregas de nuevo", "UPDATE entregas SET estado='cola', intentos=0 WHERE tarea_id=?", t.ID)
	}); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
	return nil
}

func (s *Servidor) borrarTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if c, err := s.socios(u, "tarea", t.ID); err != nil || !c.Mando {
		return cmp.Or[error](err, mal("La puede borrar solo quien la creó."))
	}
	if texto(r, "confirmar", 200) != t.Titulo {
		return mal("Para borrar, escribí el título exacto de la tarea. No se borró nada.")
	}
	if err := s.cambiar(u, lugar{Tarea: t.ID}, fmt.Sprintf("Borró la tarea «%s», de %s", t.Titulo, t.Cursos), "DELETE FROM tareas WHERE id = ?", t.ID); err != nil {
		return err
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
}

// ---- revisión ----

type entregaVista struct {
	Informe  *Informe
	Renglon  []Renglon
	Cantidad int
}

func (s *Servidor) revisar(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	a, err := s.alumnoDe(t, id(r, "u"))
	if err != nil {
		return err
	}
	es, err := s.base.ejerciciosDe(t.ID)
	if err != nil {
		return err
	}
	mejores, err := s.mejores(t.ID, a.ID)
	if err != nil {
		return err
	}
	type parte struct {
		Ejercicio Ejercicio
		Vista     *entregaVista
		Puntos    float64
	}
	var ps []parte
	var suma, total float64
	for _, e := range es {
		p := parte{Ejercicio: e}
		if en := mejores[[2]int64{a.ID, e.ID}]; en != nil {
			inf := s.informe(u, t, en)
			marcados := map[int]bool{}
			for _, l := range strings.Split(inf.Lineas, ",") {
				n, _ := strconv.Atoi(l)
				marcados[n] = true
			}
			p.Vista = &entregaVista{Informe: inf, Renglon: renglones(en.Codigo, marcados)}
			s.base.db.QueryRow("SELECT count(*) FROM entregas WHERE usuario_id=? AND tarea_id=? AND ejercicio_id=?", a.ID, t.ID, e.ID).Scan(&p.Vista.Cantidad)
			p.Puntos = puntos(&e, en)
		}
		suma, total = suma+p.Puntos, total+e.Puntos
		ps = append(ps, p)
	}
	type evento struct {
		Tipo, Dato string
		Hora       int64
	}
	evs, err := filas(s.base, func(e *evento) []any { return []any{&e.Tipo, &e.Dato, &e.Hora} }, "SELECT tipo, dato, hora FROM eventos WHERE usuario_id=? AND tarea_id=? ORDER BY id LIMIT 200", a.ID, t.ID)
	if err != nil {
		return err
	}
	n, err := s.nota(a.ID, t.ID)
	if err != nil {
		return err
	}
	h, err := s.historia(t.ID, a.ID)
	if err != nil {
		return err
	}
	return s.pagina(w, "revisar", u, map[string]any{"Tarea": t, "Alumno": a, "Partes": ps, "Suma": suma, "Total": total, "Eventos": evs, "Nota": n, "Historia": h})
}

func (s *Servidor) ponerNota(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	a, err := s.alumnoDe(t, id(r, "u"))
	if err != nil {
		return err
	}
	nueva := Nota{Comentario: texto(r, "comentario", 1000)}
	if v := strings.Replace(texto(r, "puntos", 20), ",", ".", 1); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || !(f >= 0 && f <= 100000) {
			return mal("Los puntos tienen que ser un número.")
		}
		f = centesimos(f) // lo que se guarda es lo que después se ve
		nueva.Puntos = &f
	}
	if err := s.base.junto(func(tx *sql.Tx) error {
		var antes Nota
		err := tx.QueryRow("SELECT puntos, comentario FROM notas WHERE usuario_id=? AND tarea_id=?", a.ID, t.ID).Scan(&antes.Puntos, &antes.Comentario)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO notas VALUES (?,?,?,?) ON CONFLICT DO UPDATE SET puntos=excluded.puntos, comentario=excluded.comentario`,
			a.ID, t.ID, nueva.Puntos, nueva.Comentario); err != nil {
			return err
		}
		var hizo []string
		if x := cambioDeNota(antes.Puntos, nueva.Puntos); x != "" {
			hizo = append(hizo, x)
		}
		if antes.Comentario != nueva.Comentario {
			hizo = append(hizo, fmt.Sprintf("Cambió el comentario a «%s»", nueva.Comentario))
		}
		if len(hizo) == 0 {
			return nil
		}
		return anotar(tx, u, lugar{Tarea: t.ID, Alumno: a.ID}, strings.Join(hizo, ". "))
	}); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
	return nil
}

func (s *Servidor) planilla(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	fs, resumen, total, err := s.armarTablero(t)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="notas-%d.csv"`, t.ID))
	fmt.Fprint(w, "\ufeff") // para que Excel lea bien los acentos
	c := csv.NewWriter(w)
	c.Comma = ';'
	cabeza := []string{"Curso", "Alumno"}
	for _, x := range resumen {
		cabeza = append(cabeza, celdaSegura(x.Ejercicio.Titulo))
	}
	c.Write(append(cabeza, "Puntos del juez", "Puntos finales", "De", "Comentario"))
	for _, f := range fs {
		l := []string{celdaSegura(f.Alumno.Curso), celdaSegura(f.Alumno.Nombre)}
		for i, x := range f.Celdas {
			l = append(l, num(puntos(&resumen[i].Ejercicio, x.Entrega)))
		}
		final, comentario := f.Suma, ""
		if f.Nota != nil {
			comentario = f.Nota.Comentario
			if f.Nota.Puntos != nil {
				final = *f.Nota.Puntos
			}
		}
		c.Write(append(l, num(f.Suma), num(final), num(total), celdaSegura(comentario)))
	}
	c.Flush()
	return c.Error()
}

// celdaSegura evita que Excel tome un texto como fórmula.
func celdaSegura(t string) string {
	if t != "" && strings.ContainsRune("=+-@\t", rune(t[0])) {
		return "'" + t
	}
	return t
}

// ---- parecidos ----

func (s *Servidor) parecidos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	es, err := s.base.ejerciciosDe(t.ID)
	if err != nil {
		return err
	}
	alumnos, err := s.alumnosDe(t.ID)
	if err != nil {
		return err
	}
	mejores, err := s.mejores(t.ID, 0)
	if err != nil {
		return err
	}
	type grupo struct {
		Ejercicio              Ejercicio
		Grupos                 []Grupo
		Normal, Cortos, Fueron int
	}
	var gs []grupo
	for _, e := range es {
		var ts []trabajo
		for _, a := range alumnos {
			if en := mejores[[2]int64{a.ID, e.ID}]; en != nil {
				ts = append(ts, trabajo{Entrega: *en, Alumno: a.Nombre, Curso: a.Curso})
			}
		}
		g := grupo{Ejercicio: e, Fueron: len(ts)}
		g.Grupos, g.Normal, g.Cortos = comparar(ts)
		gs = append(gs, g)
	}
	return s.pagina(w, "parecidos", u, map[string]any{"Tarea": t, "Grupos": gs})
}

func (s *Servidor) compararDos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	var es [2]*Entrega
	var as [2]*Usuario
	for i, k := range []string{"a", "b"} {
		var err error
		if es[i], err = una(s.base, (*Entrega).campos, verEntregas+"WHERE id = ?", id(r, k)); err != nil {
			return err
		}
		if es[i] == nil {
			return noExiste
		}
		if as[i], err = una(s.base, (*Usuario).campos, verUsuarios+"WHERE u.id = ?", es[i].UsuarioID); err != nil || as[i] == nil {
			return cmp.Or[error](err, noExiste)
		}
	}
	if es[0].TareaID != es[1].TareaID || es[0].EjercicioID != es[1].EjercicioID {
		return mal("Esas dos entregas son de ejercicios distintos.")
	}
	t, err := s.tareaPara(u, es[0].TareaID)
	if err != nil {
		return err
	}
	e, err := s.base.ejercicio(es[0].EjercicioID)
	if err != nil || e == nil {
		return cmp.Or[error](err, noExiste)
	}
	return s.pagina(w, "comparar", u, map[string]any{"Tarea": t, "Ejercicio": e, "A": es[0], "B": es[1], "AlumnoA": as[0], "AlumnoB": as[1],
		"LadoA": marcar(es[0], es[1]), "LadoB": marcar(es[1], es[0])})
}
