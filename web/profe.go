package web

import (
	"cmp"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"juez-ctn/juez"
)

// ---- cursos y alumnos ----

func (s *Servidor) cursos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	cs, err := filas(s.base, (*Curso).campos, verCursos+" ORDER BY c.nombre")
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
	res, err := s.base.db.Exec("INSERT INTO cursos (nombre) VALUES (?) ON CONFLICT DO NOTHING", nombre)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return mal("El curso %s ya existe.", nombre)
	}
	n, _ := res.LastInsertId()
	http.Redirect(w, r, fmt.Sprint("/profe/curso/", n), http.StatusSeeOther)
	return nil
}

type Credencial struct{ Nombre, Usuario, Clave string }

func (s *Servidor) mostrarCurso(w http.ResponseWriter, u *Usuario, curso int64, nuevas []Credencial) error {
	c, err := una(s.base, (*Curso).campos, verCursos+" WHERE c.id = ?", curso)
	if err != nil {
		return err
	}
	if c == nil {
		return noExiste
	}
	as, err := s.base.alumnos("WHERE u.curso_id = ? AND u.activo", curso)
	if err != nil {
		return err
	}
	return s.pagina(w, "curso", u, map[string]any{"Curso": c, "Alumnos": as, "Nuevas": nuevas})
}

func (s *Servidor) curso(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	return s.mostrarCurso(w, u, id(r, "c"), nil)
}

func (s *Servidor) sumarAlumnos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	curso := id(r, "c")
	if c, err := una(s.base, (*Curso).campos, verCursos+" WHERE c.id = ?", curso); err != nil || c == nil {
		return cmp.Or[error](err, noExiste)
	}
	var nuevas []Credencial
	lista := strings.Split(texto(r, "lista", 20000), "\n")
	if len(lista) > 80 {
		return mal("Son más de 80 renglones. Cargá la lista en partes.")
	}
	for _, l := range lista {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		usuario, clave, err := s.base.CrearUsuario(l, "", false, curso)
		if err != nil {
			return err
		}
		nuevas = append(nuevas, Credencial{strings.Join(strings.Fields(l), " "), usuario, clave})
	}
	if len(nuevas) == 0 {
		return mal("Pegá al menos un nombre, uno por renglón.")
	}
	return s.mostrarCurso(w, u, curso, nuevas)
}

// claveNuevaPara cambia la clave de un alumno, o la de todo el curso, y cierra sus sesiones.
func (s *Servidor) claveNuevaPara(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	curso := id(r, "c")
	consulta, args := "WHERE u.curso_id = ? AND u.activo AND NOT u.profe", []any{curso}
	if r.FormValue("todos") == "" {
		consulta, args = consulta+" AND u.id = ?", append(args, r.FormValue("alumno"))
	}
	as, err := s.base.alumnos(consulta, args...)
	if err != nil {
		return err
	}
	var nuevas []Credencial
	for _, a := range as {
		clave := claveNueva()
		if _, err := s.base.hacer("UPDATE usuarios SET clave = ? WHERE id = ?", cifrarClave(clave), a.ID); err != nil {
			return err
		}
		if _, err := s.base.hacer("DELETE FROM sesiones WHERE usuario_id = ?", a.ID); err != nil {
			return err
		}
		s.intentos.olvidar(a.Usuario)
		nuevas = append(nuevas, Credencial{a.Nombre, a.Usuario, clave})
	}
	return s.mostrarCurso(w, u, curso, nuevas)
}

// quitarAlumno desactiva la cuenta. Sus entregas quedan.
func (s *Servidor) quitarAlumno(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	if _, err := s.base.hacer("UPDATE usuarios SET activo = 0 WHERE id = ? AND curso_id = ? AND NOT profe", r.FormValue("alumno"), id(r, "c")); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/curso/", id(r, "c")), http.StatusSeeOther)
	return nil
}

// ---- ejercicios ----

func (s *Servidor) ejercicios(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	es, err := filas(s.base, (*Ejercicio).campos, "SELECT "+camposEjercicio+", 0 FROM ejercicios e ORDER BY e.id")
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
		if e, err = s.base.ejercicio(id(r, "e")); err != nil {
			return err
		}
		if e == nil {
			return noExiste
		}
	}
	return s.editor(w, u, map[string]any{"E": e})
}

// editor muestra el ejercicio como está en datos, guardado o no.
func (s *Servidor) editor(w http.ResponseWriter, u *Usuario, datos map[string]any) error {
	e := datos["E"].(*Ejercicio)
	datos["Alto"] = min(24, max(9, strings.Count(e.Casos, "\n")+2))
	if ej, err := e.Fuente.Interpretar(); err == nil {
		datos["Leidos"], datos["Interpretado"] = ej.Casos, ej
	}
	return s.pagina(w, "ejercicio", u, datos)
}

// ejercicioEscrito arma el ejercicio con lo que hay en el formulario.
func ejercicioEscrito(r *http.Request) *Ejercicio {
	e := &Ejercicio{ID: id(r, "e"), Solucion: strings.ReplaceAll(r.FormValue("solucion"), "\r\n", "\n"), SolucionLenguaje: r.FormValue("solucion_lenguaje")}
	e.Titulo, e.Grupo, e.Enunciado = texto(r, "titulo", 120), texto(r, "grupo", 120), texto(r, "enunciado", 8000)
	e.Lenguajes, e.Funciones, e.Casos = strings.Join(r.Form["lenguajes"], ", "), texto(r, "funciones", 2000), texto(r, "casos", 20000)
	return e
}

// proponerCasos completa el formulario con casos sacados de la solución. No guarda nada: los
// resultados salen de un programa, y si están bien lo sabe el profe.
func (s *Servidor) proponerCasos(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	if !s.proponiendo.TryLock() { // prueba la solución muchas veces: de a una, para no frenar la cola
		return falla{http.StatusTooManyRequests, "El juez está proponiendo casos para otro profe. Volvé atrás y probá de nuevo en unos segundos: no se perdió lo que escribiste."}
	}
	defer s.proponiendo.Unlock()
	e := ejercicioEscrito(r)
	datos := map[string]any{"E": e}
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
	e := ejercicioEscrito(r)
	datos := map[string]any{"E": e}
	ej, err := e.Interpretar()
	if err != nil {
		datos["Error"] = "No se guardó: " + err.Error() + "."
		return s.editor(w, u, datos)
	}
	if ej.Lenguajes[0] == "respuesta" {
		e.SolucionLenguaje = "respuesta"
	}
	if strings.TrimSpace(e.Solucion) != "" {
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
	args := []any{e.Titulo, e.Grupo, e.Lenguajes, e.Funciones, e.Enunciado, e.Casos, e.Solucion, e.SolucionLenguaje, e.Comprobado}
	if e.ID == 0 {
		e.ID, err = s.base.hacer("INSERT INTO ejercicios (titulo, grupo, lenguajes, funciones, enunciado, casos, solucion, solucion_lenguaje, comprobado) VALUES (?,?,?,?,?,?,?,?,?)", args...)
	} else {
		_, err = s.base.hacer("UPDATE ejercicios SET titulo=?, grupo=?, lenguajes=?, funciones=?, enunciado=?, casos=?, solucion=?, solucion_lenguaje=?, comprobado=? WHERE id=?", append(args, e.ID)...)
	}
	if err != nil {
		return err
	}
	datos["Guardado"] = true
	return s.editor(w, u, datos)
}

// ---- tareas ----

func (s *Servidor) formularioTarea(w http.ResponseWriter, r *http.Request, u *Usuario, error string) error {
	cs, err := filas(s.base, (*Curso).campos, verCursos+" ORDER BY c.nombre")
	if err != nil {
		return err
	}
	es, err := filas(s.base, (*Ejercicio).campos, "SELECT "+camposEjercicio+", 0 FROM ejercicios e ORDER BY e.id")
	if err != nil {
		return err
	}
	return s.pagina(w, "nueva", u, map[string]any{"Cursos": cs, "Grupos": agrupar(es), "Error": error, "F": r.Form,
		"Abre": time.Now().Add(10 * time.Minute).Truncate(5 * time.Minute).UnixMilli()})
}

func (s *Servidor) nuevaTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	return s.formularioTarea(w, r, u, "")
}

func (s *Servidor) crearTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	if err := r.ParseForm(); err != nil {
		return mal("El formulario llegó incompleto.")
	}
	titulo, tipo := texto(r, "titulo", 120), r.FormValue("tipo")
	minutos, _ := strconv.Atoi(r.FormValue("minutos"))
	abre, cierra := ahora(), int64(0)
	if r.FormValue("cuando") == "despues" {
		t, err := time.ParseInLocation("2006-01-02T15:04", r.FormValue("abre"), time.Local)
		if err != nil {
			return s.formularioTarea(w, r, u, "Elegí el día y la hora en que empieza.")
		}
		abre = t.UnixMilli()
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
	var tarea int64
	err := s.base.junto(func(tx *sql.Tx) error {
		res, err := tx.Exec("INSERT INTO tareas (titulo, tipo, abre, cierra) VALUES (?,?,?,?)", titulo, tipo, abre, cierra)
		if err != nil {
			return err
		}
		tarea, _ = res.LastInsertId()
		for _, c := range r.Form["cursos"] {
			if _, err := tx.Exec("INSERT INTO tarea_cursos VALUES (?,?)", tarea, c); err != nil {
				return err
			}
		}
		for i, e := range r.Form["ejercicios"] {
			p, err := strconv.ParseFloat(strings.Replace(r.FormValue("puntos"+e), ",", ".", 1), 64)
			if err != nil || p <= 0 || p > 1000 {
				p = 10
			}
			if _, err := tx.Exec("INSERT INTO tarea_ejercicios VALUES (?,?,?,?)", tarea, e, i, p); err != nil {
				return err
			}
		}
		return nil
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
	nombre := "tablero"
	if r.Header.Get("X-Parte") != "" {
		nombre = "tablero-parte"
	}
	return s.pagina(w, nombre, u, map[string]any{"Tarea": t, "Filas": fs, "Resumen": resumen, "Total": total,
		"Conectados": conectados, "EnCola": enCola})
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
		_, err = s.base.hacer("UPDATE tareas SET abre=?, cierra=? WHERE id=?", ahora(), cierra, t.ID)
	case accion == "mas" && t.Cierra > 0:
		minutos, _ := strconv.ParseInt(r.FormValue("minutos"), 10, 64)
		if minutos < 1 || minutos > 180 {
			return mal("Se pueden sumar de 1 a 180 minutos.")
		}
		_, err = s.base.hacer("UPDATE tareas SET cierra=?, recogida=0 WHERE id=?", max(t.Cierra, ahora())+minutos*60000, t.ID)
	case accion == "cerrar" && t.Abierta():
		_, err = s.base.hacer("UPDATE tareas SET cierra=? WHERE id=?", ahora(), t.ID)
	}
	if err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
	return nil
}

func (s *Servidor) publicar(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if !t.Cerrada() {
		return mal("Las notas se publican cuando termina el examen.")
	}
	if _, err := s.base.hacer("UPDATE tareas SET publicada = ? WHERE id = ?", r.FormValue("ocultar") == "", t.ID); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
	return nil
}

// recorregir vuelve a poner todo en la cola: sirve cuando se arregla un caso mal escrito.
func (s *Servidor) recorregir(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	if _, err := s.base.hacer("UPDATE entregas SET estado='cola', intentos=0 WHERE tarea_id=?", id(r, "t")); err != nil {
		return err
	}
	s.cola.avisar()
	http.Redirect(w, r, fmt.Sprint("/profe/tarea/", id(r, "t")), http.StatusSeeOther)
	return nil
}

func (s *Servidor) borrarTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if texto(r, "confirmar", 200) != t.Titulo {
		return mal("Para borrar, escribí el título exacto de la tarea. No se borró nada.")
	}
	if _, err := s.base.hacer("DELETE FROM tareas WHERE id = ?", t.ID); err != nil {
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
	a, err := una(s.base, (*Usuario).campos, verUsuarios+"WHERE u.id = ? AND NOT u.profe", id(r, "u"))
	if err != nil {
		return err
	}
	if a == nil {
		return noExiste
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
	return s.pagina(w, "revisar", u, map[string]any{"Tarea": t, "Alumno": a, "Partes": ps, "Suma": suma, "Total": total, "Eventos": evs, "Nota": n})
}

func (s *Servidor) ponerNota(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	var p any
	if v := strings.Replace(texto(r, "puntos", 20), ",", ".", 1); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || f > 100000 {
			return mal("Los puntos tienen que ser un número.")
		}
		p = f
	}
	if _, err := s.base.hacer(`INSERT INTO notas VALUES (?,?,?,?) ON CONFLICT DO UPDATE SET puntos=excluded.puntos, comentario=excluded.comentario`,
		id(r, "u"), id(r, "t"), p, texto(r, "comentario", 1000)); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprintf("/profe/tarea/%d", id(r, "t")), http.StatusSeeOther)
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
