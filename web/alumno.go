package web

import (
	"cmp"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"juez-ctn/juez"
)

// tareaPara devuelve la tarea si esta persona puede verla.
func (s *Servidor) tareaPara(u *Usuario, id int64) (*Tarea, error) {
	consulta, args := verTareas+"WHERE t.id = ?", []any{id}
	if !u.Profe {
		consulta += " AND EXISTS (SELECT 1 FROM tarea_cursos tc WHERE tc.tarea_id = t.id AND tc.curso_id = ?)"
		args = append(args, u.CursoID)
	} else {
		consulta += " AND t.id IN (" + tareasDeProfe + "?)"
		args = append(args, u.ID)
	}
	t, err := una(s.base, (*Tarea).campos, consulta, args...)
	if err == nil && t == nil {
		err = noExiste
	}
	return t, err
}

func (s *Servidor) inicio(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	if u.Profe {
		ts, err := filas(s.base, (*Tarea).campos, verTareas+"WHERE t.id IN ("+tareasDeProfe+"?) ORDER BY t.abre DESC", u.ID)
		if err != nil {
			return err
		}
		return s.pagina(w, "profe", u, map[string]any{"Tareas": ts})
	}
	ts, err := filas(s.base, (*Tarea).campos, verTareas+`JOIN tarea_cursos tc ON tc.tarea_id = t.id AND tc.curso_id = ? ORDER BY t.abre DESC`, u.CursoID)
	if err != nil {
		return err
	}
	var ahoraMismo, despues, antes []Tarea
	for _, t := range ts {
		switch {
		case t.Antes():
			despues = append(despues, t)
		case t.Cerrada():
			antes = append(antes, t)
		default:
			ahoraMismo = append(ahoraMismo, t)
		}
	}
	return s.pagina(w, "inicio", u, map[string]any{"Ahora": ahoraMismo, "Despues": despues, "Antes": antes})
}

// livianas trae las entregas de una tarea sin el código ni el detalle del resultado, que son casi todo
// lo que pesan. usuario 0: las de todos.
func (s *Servidor) livianas(tarea, usuario int64) ([]Entrega, error) {
	return filas(s.base, func(e *Entrega) []any {
		return []any{&e.ID, &e.UsuarioID, &e.EjercicioID, &e.Hora, &e.Estado, &e.Pasados, &e.Total, &e.Gano, &e.Peso}
	}, `SELECT id, usuario_id, ejercicio_id, hora, estado, pasados, total, gano, peso FROM entregas
	  WHERE tarea_id = ?1 AND (?2 = 0 OR usuario_id = ?2) ORDER BY id`, tarea, usuario)
}

// mejores devuelve la mejor entrega de cada alumno en cada ejercicio, completa.
func (s *Servidor) mejores(tarea, usuario int64) (map[[2]int64]*Entrega, error) {
	es, err := s.livianas(tarea, usuario)
	if err != nil {
		return nil, err
	}
	r := map[[2]int64]*Entrega{}
	for i := range es {
		e := &es[i]
		if k := [2]int64{e.UsuarioID, e.EjercicioID}; e.mejor(r[k]) {
			r[k] = e
		}
	}
	for k, e := range r {
		entera, err := una(s.base, (*Entrega).campos, verEntregas+"WHERE id = ?", e.ID)
		if err != nil {
			return nil, err
		}
		if entera == nil { // borraron la tarea recién
			delete(r, k)
			continue
		}
		r[k] = entera
	}
	return r, nil
}

func puntos(e *Ejercicio, en *Entrega) float64 {
	if en == nil {
		return 0
	}
	return e.Puntos * en.Parte()
}

type renglonTarea struct {
	Ejercicio Ejercicio
	Tira      []marca
	Dice      string
	Puntos    float64
}

// marca es un cuadrito de la tira de casos.
type marca struct {
	Clase string // si, no, tapado, vacio
}

func tira(e *Entrega, total int, tapar bool) []marca {
	r := make([]marca, 0, total)
	if e != nil {
		if res := e.Resultado(); res != nil {
			total = res.Total // los casos que había cuando se corrigió
			for _, c := range res.Casos {
				switch {
				case c.Oculto && tapar:
					r = append(r, marca{"tapado"})
				case c.Paso:
					r = append(r, marca{"si"})
				default:
					r = append(r, marca{"no"})
				}
			}
		}
	}
	for len(r) < total {
		if e != nil && e.Estado == "lista" { // no compiló: no pasó ninguno
			r = append(r, marca{"no"})
		} else {
			r = append(r, marca{"vacio"})
		}
	}
	return r
}

func (s *Servidor) verTarea(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if u.Profe {
		http.Redirect(w, r, fmt.Sprint("/profe/tarea/", t.ID), http.StatusSeeOther)
		return nil
	}
	datos := map[string]any{"Tarea": t}
	if !t.Antes() {
		es, err := s.base.ejerciciosDe(t.ID)
		if err != nil {
			return err
		}
		mejores, err := s.mejores(t.ID, u.ID)
		if err != nil {
			return err
		}
		var rs []renglonTarea
		var suma, total float64
		for _, e := range es {
			en := mejores[[2]int64{u.ID, e.ID}]
			x := renglonTarea{Ejercicio: e, Tira: tira(en, e.CuantosCasos(), t.Reservada()), Puntos: puntos(&e, en)}
			switch {
			case en == nil:
				x.Dice = "Sin entregar"
			case en.Estado == "cola":
				x.Dice = "Corrigiendo"
			case en.Estado == "falla":
				x.Dice = "La tiene que ver el profe"
			case t.Reservada():
				x.Dice = "Entregado"
			default:
				x.Dice = fmt.Sprintf("%d de %d casos", en.Pasados, en.Total) // los puntos van al lado
			}
			suma, total = suma+x.Puntos, total+e.Puntos
			rs = append(rs, x)
		}
		datos["Ejercicios"], datos["Suma"], datos["Total"] = rs, suma, total
		if datos["Nota"], err = s.nota(u.ID, t.ID); err != nil {
			return err
		}
	}
	return s.pagina(w, "tarea", u, datos)
}

type Nota struct {
	Puntos     *float64
	Comentario string
}

func (s *Servidor) nota(u, t int64) (*Nota, error) {
	return una(s.base, func(n *Nota) []any { return []any{&n.Puntos, &n.Comentario} }, "SELECT puntos, comentario FROM notas WHERE usuario_id=? AND tarea_id=?", u, t)
}

func (s *Servidor) ejercicioDe(t *Tarea, id int64) (*Ejercicio, []Ejercicio, error) {
	es, err := s.base.ejerciciosDe(t.ID)
	if err != nil {
		return nil, nil, err
	}
	for i := range es {
		if es[i].ID == id {
			return &es[i], es, nil
		}
	}
	return nil, nil, noExiste
}

func (s *Servidor) trabajar(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if t.Antes() && !u.Profe {
		return falla{http.StatusForbidden, "Todavía no empezó. Empieza " + fecha(t.Abre) + "."}
	}
	e, todos, err := s.ejercicioDe(t, id(r, "e"))
	if err != nil {
		return err
	}
	ej, err := e.Interpretar()
	if err != nil {
		return err
	}
	b, err := s.base.borrador(u.ID, t.ID, e.ID)
	if err != nil {
		return err
	}
	if b == nil {
		b = &Borrador{Lenguaje: ej.Lenguajes[0], Codigo: e.Plantilla(ej.Lenguajes[0])}
	}
	ultima, err := una(s.base, (*Entrega).campos, verEntregas+"WHERE usuario_id=? AND tarea_id=? AND ejercicio_id=? ORDER BY id DESC LIMIT 1", u.ID, t.ID, e.ID)
	if err != nil {
		return err
	}
	var visibles []juez.Caso
	ocultos, pesoOculto := 0, 0.0
	for _, c := range ej.Casos {
		if c.Oculto {
			ocultos++
			pesoOculto += c.Peso
		} else {
			visibles = append(visibles, c)
		}
	}
	plantillas := map[string]string{}
	for _, l := range ej.Lenguajes {
		plantillas[l] = e.Plantilla(l)
	}
	datos := map[string]any{"Tarea": t, "Ejercicio": e, "Todos": todos, "Lenguajes": ej.Lenguajes, "Funciones": ej.Funciones,
		"Borrador": b, "Visibles": visibles, "Ocultos": ocultos, "Plantillas": plantillas, "MaxCodigo": juez.MaxCodigo}
	var ejemplos, exige []juez.Caso
	for _, c := range visibles {
		if c.Exige != "" {
			exige = append(exige, c)
		} else {
			ejemplos = append(ejemplos, c)
		}
	}
	datos["Visibles"], datos["Exige"], datos["Interpretado"] = ejemplos, exige, ej
	datos["Respuesta"] = ej.Lenguajes[0] == "respuesta"
	if ej.Desparejo() {
		if ej.Repasa() {
			pesoOculto += ej.PesoRepaso
		}
		datos["Cada"], datos["PesoOculto"] = e.Puntos/ej.Peso(), pesoOculto
	}
	if ultima != nil {
		datos["Informe"] = s.informe(u, t, ultima)
	}
	return s.pagina(w, "trabajar", u, datos)
}

func ip(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	// Detrás de un proxy en esta misma máquina, la dirección real viene en la cabecera.
	if x := r.Header.Get("X-Forwarded-For"); x != "" && net.ParseIP(h).IsLoopback() {
		partes := strings.Split(x, ",")
		return strings.TrimSpace(partes[len(partes)-1])
	}
	return h
}

// marcarVisto guarda la última señal y avisa si el alumno aparece desde otra máquina.
func (s *Servidor) marcarVisto(r *http.Request, u *Usuario, t *Tarea) {
	if u.Profe || !t.Examen() {
		return
	}
	k, desde := [2]int64{t.ID, u.ID}, ip(r)
	s.mu.Lock()
	antes, estaba := s.vistos[k]
	s.vistos[k] = visto{ahora(), desde}
	s.mu.Unlock()
	if estaba && antes.ip != desde {
		s.base.hacer("INSERT INTO eventos (usuario_id, tarea_id, tipo, dato, hora) VALUES (?,?,'equipo',?,?)", u.ID, t.ID, antes.ip+" a "+desde, ahora())
	}
}

// recibir valida lo que manda el editor, para guardar y para entregar.
func (s *Servidor) recibir(r *http.Request, u *Usuario, gracia int64) (t *Tarea, e *Ejercicio, lenguaje, codigo string, err error) {
	if t, err = s.tareaPara(u, id(r, "t")); err != nil {
		return
	}
	if !u.Profe && (t.Antes() || t.Cierra > 0 && ahora() >= t.Cierra+gracia) {
		err = falla{http.StatusForbidden, "El tiempo terminó. Queda lo último que se guardó."}
		return
	}
	if e, _, err = s.ejercicioDe(t, id(r, "e")); err != nil {
		return
	}
	lenguaje = r.FormValue("lenguaje")
	ej, err := e.Interpretar()
	if err != nil {
		return
	}
	if !slices.Contains(ej.Lenguajes, lenguaje) {
		err = mal("Este ejercicio no acepta ese lenguaje.")
		return
	}
	codigo = strings.ReplaceAll(r.FormValue("codigo"), "\r\n", "\n")
	if len(codigo) > juez.MaxCodigo {
		err = mal("El código es demasiado largo: el máximo es %d KB.", juez.MaxCodigo>>10)
		return
	}
	s.marcarVisto(r, u, t)
	return
}

func (s *Servidor) guardar(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, e, lenguaje, codigo, err := s.recibir(r, u, 5000)
	if err != nil {
		return err
	}
	if err := s.base.guardarBorrador(u.ID, t.ID, e.ID, lenguaje, codigo); err != nil {
		return err
	}
	fmt.Fprint(w, ahora())
	return nil
}

func (s *Servidor) entregar(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, e, lenguaje, codigo, err := s.recibir(r, u, 2000)
	if err != nil {
		return err
	}
	if strings.TrimSpace(codigo) == "" {
		return mal("No hay nada escrito para entregar.")
	}
	if err := s.base.guardarBorrador(u.ID, t.ID, e.ID, lenguaje, codigo); err != nil {
		return err
	}
	// Una entrega por vez y por alumno: nadie puede llenar la cola y hacer esperar al resto.
	res, err := s.base.db.Exec(`INSERT INTO entregas (usuario_id, tarea_id, ejercicio_id, lenguaje, codigo, hora) SELECT ?1,?2,?3,?4,?5,?6
	  WHERE NOT EXISTS (SELECT 1 FROM entregas WHERE usuario_id = ?1 AND tarea_id = ?2 AND estado = 'cola')`, u.ID, t.ID, e.ID, lenguaje, codigo, ahora())
	if err != nil {
		return err
	}
	if entraron, _ := res.RowsAffected(); entraron == 0 {
		return falla{http.StatusTooManyRequests, "Todavía se está corrigiendo tu entrega anterior. Esperá unos segundos."}
	}
	n, _ := res.LastInsertId()
	s.cola.avisar()
	w.WriteHeader(http.StatusCreated)
	fmt.Fprint(w, n)
	return nil
}

// senal recibe el latido del examen y los avisos de que el alumno salió de la pestaña.
func (s *Servidor) senal(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if t.Abierta() {
		s.marcarVisto(r, u, t)
		if r.FormValue("salio") != "" && t.Examen() && !u.Profe {
			segundos, _ := strconv.Atoi(r.FormValue("salio"))
			if _, err := s.base.hacer("INSERT INTO eventos (usuario_id, tarea_id, tipo, dato, hora) VALUES (?,?,'salio',?,?)", u.ID, t.ID, fmt.Sprint(max(0, segundos)), ahora()); err != nil {
				return err
			}
		}
	}
	fmt.Fprint(w, t.Cierra) // el profe puede haber dado más tiempo
	return nil
}

// Informe es una entrega lista para mostrar, sin lo que esa persona no puede ver.
type Informe struct {
	Entrega  *Entrega
	Delante  int
	Compila  bool
	Errores  []juez.Aviso
	Avisos   []juez.Aviso
	Casos    []juez.ResultadoCaso
	Tira     []marca
	Pasados  int
	Total    int
	Tapados  int // ocultos cuyo resultado se guarda hasta que se publiquen las notas
	Lineas   string
	ConTodos bool
	// Solo si algún caso vale más que otro.
	Desparejo bool
	Cada      float64 // cuántos puntos de la tarea da cada unidad de peso; 0 fuera de una tarea
	Gano, De  float64 // puntos
	// Para el profe: líneas que ninguna prueba hizo correr.
	SinProbar []int
}

func (s *Servidor) informe(u *Usuario, t *Tarea, e *Entrega) *Informe {
	inf := &Informe{Entrega: e, ConTodos: u.Profe}
	if e.Estado == "cola" {
		inf.Delante = s.cola.delante(e.ID)
		return inf
	}
	r := e.Resultado()
	if r == nil {
		return inf
	}
	inf.Compila, inf.Errores, inf.Avisos = r.Compila, r.Errores, r.Avisos
	inf.Tira = tira(e, r.Total, t.Reservada() && !u.Profe)
	if u.Profe {
		inf.SinProbar = r.SinProbar
	}
	var lineas []string
	for _, a := range r.Errores {
		lineas = append(lineas, strconv.Itoa(a.Linea))
	}
	for i, c := range r.Casos {
		if c.Oculto && !u.Profe {
			if t.Reservada() {
				inf.Tapados++
				continue
			}
			c = sinDatos(c, i+1)
		}
		inf.Total++
		if c.Paso {
			inf.Pasados++
		}
		if c.Linea > 0 {
			lineas = append(lineas, strconv.Itoa(c.Linea))
		}
		inf.Casos = append(inf.Casos, c)
	}
	if !r.Compila {
		inf.Total = r.Total
	}
	inf.Lineas = strings.Join(lineas, ",")
	inf.Desparejo = r.Peso > 0 && slices.ContainsFunc(r.Casos, func(c juez.ResultadoCaso) bool { return c.Peso != r.Casos[0].Peso })
	if inf.Desparejo && t.ID > 0 {
		s.base.db.QueryRow("SELECT puntos FROM tarea_ejercicios WHERE tarea_id = ? AND ejercicio_id = ?", t.ID, e.EjercicioID).Scan(&inf.De)
		inf.Cada, inf.Gano = inf.De/r.Peso, inf.De*r.Parte()
	}
	return inf
}

// sinDatos deja de un caso oculto lo que ayuda a corregirse sin mostrar los datos ni la respuesta.
func sinDatos(c juez.ResultadoCaso, n int) juez.ResultadoCaso {
	r := juez.ResultadoCaso{Texto: fmt.Sprintf("Caso oculto %d", n), Oculto: true, Paso: c.Paso, Peso: c.Peso}
	if c.Repaso {
		r.Texto = "Repaso con datos nuevos"
	}
	if c.Paso {
		return r
	}
	// La línea donde se cortó sale de lo que escribió el programa, que la puede inventar para contar
	// cómo es el dato: solo se muestra la que puso el juez.
	if r.Nota, r.Detalle = c.Nota, c.SinDatos(); c.Fija {
		r.Linea = c.Linea
	}
	return r
}

func (s *Servidor) verEntrega(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	e, err := una(s.base, (*Entrega).campos, verEntregas+"WHERE id = ?", id(r, "id"))
	if err != nil {
		return err
	}
	if e == nil || e.UsuarioID != u.ID && !u.Profe {
		return noExiste
	}
	t, err := s.tareaPara(u, e.TareaID)
	if err != nil {
		return err
	}
	w.Header().Set("X-Estado", e.Estado)
	return s.pagina(w, "informe", u, map[string]any{"Informe": s.informe(u, t, e), "Tarea": t})
}

// ---- competencias ----

type puesto struct {
	Lugar     int
	Alumno    string
	Curso     string
	Yo        bool
	Resueltos int
	Minutos   int64
	Tiras     []casilla
}

type casilla struct {
	Clase    string
	Intentos int
	Minutos  int64
}

type seccion struct {
	Curso    string
	Alumnos  int
	Promedio float64
	Ancho    int
}

const castigo = 10 // minutos que suma cada intento fallido antes de resolver

func (s *Servidor) tabla(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	t, err := s.tareaPara(u, id(r, "t"))
	if err != nil {
		return err
	}
	if !t.Competencia() || t.Antes() {
		return noExiste
	}
	es, err := s.base.ejerciciosDe(t.ID)
	if err != nil {
		return err
	}
	alumnos, err := s.alumnosDe(t.ID)
	if err != nil {
		return err
	}
	entregas, err := s.livianas(t.ID, 0)
	if err != nil {
		return err
	}
	porClave := map[[2]int64][]*Entrega{}
	for i := range entregas {
		e := &entregas[i]
		k := [2]int64{e.UsuarioID, e.EjercicioID}
		porClave[k] = append(porClave[k], e)
	}
	var ps []puesto
	porCurso := map[string]*seccion{}
	for _, a := range alumnos {
		p := puesto{Alumno: a.Nombre, Curso: a.Curso, Yo: a.ID == u.ID}
		for _, e := range es {
			c := casilla{Clase: "vacio"}
			for _, en := range porClave[[2]int64{a.ID, e.ID}] {
				if en.Estado != "lista" {
					if c.Clase == "vacio" {
						c.Clase = "cola"
					}
					continue
				}
				if en.Total > 0 && en.Pasados == en.Total {
					c.Clase, c.Minutos = "si", (en.Hora-t.Abre)/60000
					p.Resueltos++
					p.Minutos += c.Minutos + int64(c.Intentos*castigo)
					break
				}
				c.Intentos++
				c.Clase = "no"
			}
			p.Tiras = append(p.Tiras, c)
		}
		ps = append(ps, p)
		c := porCurso[a.Curso]
		if c == nil {
			c = &seccion{Curso: a.Curso}
			porCurso[a.Curso] = c
		}
		c.Alumnos++
		c.Promedio += float64(p.Resueltos)
	}
	slices.SortStableFunc(ps, func(a, b puesto) int {
		return cmp.Or(cmp.Compare(b.Resueltos, a.Resueltos), cmp.Compare(a.Minutos, b.Minutos), cmp.Compare(a.Alumno, b.Alumno))
	})
	for i := range ps {
		ps[i].Lugar = i + 1
		if i > 0 && ps[i].Resueltos == ps[i-1].Resueltos && ps[i].Minutos == ps[i-1].Minutos {
			ps[i].Lugar = ps[i-1].Lugar
		}
	}
	// Las secciones se comparan por promedio, porque no todas tienen la misma cantidad de alumnos.
	var secciones []seccion
	for _, c := range porCurso {
		c.Promedio /= float64(c.Alumnos)
		c.Ancho = int(100 * c.Promedio / float64(max(1, len(es))))
		secciones = append(secciones, *c)
	}
	slices.SortFunc(secciones, func(a, b seccion) int {
		return cmp.Or(cmp.Compare(b.Promedio, a.Promedio), cmp.Compare(a.Curso, b.Curso))
	})
	nombre := "tabla"
	if r.Header.Get("X-Parte") != "" {
		nombre = "tabla-parte"
	}
	return s.pagina(w, nombre, u, map[string]any{"Tarea": t, "Ejercicios": es, "Puestos": ps, "Secciones": secciones})
}

func (s *Servidor) alumnosDe(tarea int64) ([]Usuario, error) {
	return s.base.alumnos(`JOIN tarea_cursos tc ON tc.curso_id = u.curso_id AND tc.tarea_id = ? WHERE NOT u.profe AND u.activo`, tarea)
}
