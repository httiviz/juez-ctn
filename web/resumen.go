package web

import (
	"cmp"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"

	"juez-ctn/juez"
)

// El resumen junta las mejores entregas de un curso y dice qué tema le cuesta a quién. Cuenta solo
// las tareas que ve el profe y que ya no están en juego: un examen abierto todavía no dice nada.

// leCuesta es desde qué parte del puntaje un tema está flojo: lo mismo que hace falta para aprobar.
const leCuesta = 0.6

const sinTema = "sin tema"

// intento es la mejor entrega de un alumno en un ejercicio de una tarea, sin el código.
type intento struct {
	ID        int64
	UsuarioID int64
	Tarea     *Tarea
	Ejercicio *Ejercicio
	Parte     float64
	Falta     bool // rindió, pero este no lo entregó
}

func (i *intento) Por() int { return porciento(i.Parte) }

func porciento(x float64) int { return int(math.Round(100 * x)) }

// intentosDe junta los de todo el curso, o los de un alumno solo.
func (s *Servidor) intentosDe(u *Usuario, curso, alumno int64) ([]intento, error) {
	ts, err := filas(s.base, (*Tarea).campos, verTareas+`WHERE t.id IN (`+tareasDeProfe+`?) AND t.id IN (SELECT tarea_id FROM tarea_cursos WHERE curso_id = ?)
	  AND t.abre <= ? AND (t.tipo = 'practica' OR t.recogida) ORDER BY t.abre`, u.ID, curso, ahora())
	if err != nil {
		return nil, err
	}
	var r []intento
	for i := range ts {
		t := &ts[i]
		es, err := s.base.ejerciciosDe(t.ID)
		if err != nil {
			return nil, err
		}
		entregas, err := filas(s.base, func(e *Entrega) []any {
			return []any{&e.ID, &e.UsuarioID, &e.EjercicioID, &e.Estado, &e.Pasados, &e.Total, &e.Gano, &e.Peso}
		}, `SELECT en.id, en.usuario_id, en.ejercicio_id, en.estado, en.pasados, en.total, en.gano, en.peso FROM entregas en JOIN usuarios u ON u.id = en.usuario_id
		  WHERE en.tarea_id = ?1 AND u.curso_id = ?2 AND u.activo AND NOT u.profe AND (?3 = 0 OR u.id = ?3) ORDER BY en.id`, t.ID, curso, alumno)
		if err != nil {
			return nil, err
		}
		mejores, rindio := map[[2]int64]*Entrega{}, map[int64]bool{}
		for j := range entregas {
			en := &entregas[j]
			rindio[en.UsuarioID] = true
			if k := [2]int64{en.UsuarioID, en.EjercicioID}; en.mejor(mejores[k]) {
				mejores[k] = en
			}
		}
		for id := range rindio {
			for j := range es {
				en := mejores[[2]int64{id, es[j].ID}]
				switch {
				case en == nil && t.Tipo != "practica": // quien no rindió no cuenta, pero quien rindió y lo dejó en blanco sí
					r = append(r, intento{UsuarioID: id, Tarea: t, Ejercicio: &es[j], Falta: true})
				case en != nil && en.Estado == "lista":
					r = append(r, intento{ID: en.ID, UsuarioID: id, Tarea: t, Ejercicio: &es[j], Parte: en.Parte()})
				}
			}
		}
	}
	return r, nil
}

func (i *intento) temas() []string {
	if t := temasDe(i.Ejercicio.Temas); len(t) > 0 {
		return t
	}
	return []string{sinTema}
}

type cuentaTema struct {
	suma float64
	n    int
}

func (c cuentaTema) parte() float64 { return c.suma / float64(max(1, c.n)) }

// nivel es cómo le va a alguien, o a todos, en un tema.
type nivel struct {
	Hay    bool
	Por    int
	Cuesta bool
}

func nivelDe(c *cuentaTema) nivel {
	if c == nil || c.n == 0 {
		return nivel{}
	}
	return nivel{true, porciento(c.parte()), c.parte() < leCuesta}
}

type temaCurso struct {
	Nombre  string
	Nivel   nivel
	Cuantos int      // alumnos que hicieron algo de ese tema
	Les     []alguno // a quiénes les cuesta
	Fallas  []falto
	fallan  map[[2]string]map[int64]bool
}

type alguno struct {
	ID     int64
	Nombre string
	Por    int
}

// falto es un caso en el que se equivocan varios.
type falto struct {
	Ejercicio, Caso string
	Cuantos         int
}

type filaResumen struct {
	Alumno  Usuario
	General nivel
	Niveles []nivel
}

func (s *Servidor) resumenCurso(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	c, err := s.cursoPara(u, id(r, "c"))
	if err != nil {
		return err
	}
	alumnos, err := s.base.alumnos("WHERE u.curso_id = ? AND u.activo AND NOT u.profe", c.ID)
	if err != nil {
		return err
	}
	is, err := s.intentosDe(u, c.ID, 0)
	if err != nil {
		return err
	}
	temas := map[string]*temaCurso{}
	por := map[int64]map[string]*cuentaTema{} // alumno, tema; "" es todo junto
	sumar := func(m map[string]*cuentaTema, k string, x float64) {
		if m[k] == nil {
			m[k] = &cuentaTema{}
		}
		m[k].suma += x
		m[k].n++
	}
	fallas, err := s.fallas(is)
	if err != nil {
		return err
	}
	for i := range is {
		x := &is[i]
		if por[x.UsuarioID] == nil {
			por[x.UsuarioID] = map[string]*cuentaTema{}
		}
		sumar(por[x.UsuarioID], "", x.Parte)
		for _, t := range x.temas() {
			sumar(por[x.UsuarioID], t, x.Parte)
			tc := temas[t]
			if tc == nil {
				tc = &temaCurso{Nombre: t, fallan: map[[2]string]map[int64]bool{}}
				temas[t] = tc
			}
			for _, caso := range fallas[x.ID] {
				k := [2]string{x.Ejercicio.Titulo, caso}
				if tc.fallan[k] == nil {
					tc.fallan[k] = map[int64]bool{}
				}
				tc.fallan[k][x.UsuarioID] = true
			}
		}
	}
	var ts []*temaCurso
	for _, t := range temas {
		total := &cuentaTema{}
		for _, a := range alumnos { // el promedio es de alumnos: quien entregó más tareas no pesa más
			x := por[a.ID][t.Nombre]
			if x == nil {
				continue
			}
			t.Cuantos++
			total.suma, total.n = total.suma+x.parte(), total.n+1
			if n := nivelDe(x); n.Cuesta {
				t.Les = append(t.Les, alguno{a.ID, a.Nombre, n.Por})
			}
		}
		slices.SortStableFunc(t.Les, func(a, b alguno) int { return a.Por - b.Por })
		t.Nivel = nivelDe(total)
		for k, quienes := range t.fallan {
			if len(quienes) > 1 { // uno solo no dice nada del curso
				t.Fallas = append(t.Fallas, falto{k[0], k[1], len(quienes)})
			}
		}
		slices.SortFunc(t.Fallas, func(a, b falto) int {
			return cmp.Or(b.Cuantos-a.Cuantos, cmp.Compare(a.Ejercicio, b.Ejercicio), cmp.Compare(a.Caso, b.Caso))
		})
		t.Fallas = t.Fallas[:min(3, len(t.Fallas))]
		ts = append(ts, t)
	}
	slices.SortFunc(ts, func(a, b *temaCurso) int {
		return cmp.Or(btoi(a.Nombre == sinTema)-btoi(b.Nombre == sinTema), len(b.Les)-len(a.Les), a.Nivel.Por-b.Nivel.Por, cmp.Compare(a.Nombre, b.Nombre))
	})
	var fs []filaResumen
	for _, a := range alumnos {
		f := filaResumen{Alumno: a, General: nivelDe(por[a.ID][""])}
		for _, t := range ts {
			f.Niveles = append(f.Niveles, nivelDe(por[a.ID][t.Nombre]))
		}
		fs = append(fs, f)
	}
	return s.pagina(w, "resumen", u, map[string]any{"Curso": c, "Temas": ts, "Filas": fs, "Limite": porciento(leCuesta)})
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// fallas dice, para cada entrega que no salió completa, en qué casos se equivocó. Lee de a partes:
// los resultados de todo un año no entran juntos en la memoria.
func (s *Servidor) fallas(is []intento) (map[int64][]string, error) {
	r := map[int64][]string{}
	for i := range is {
		if x := &is[i]; x.Falta || x.Parte == 1 {
			continue
		}
		var crudo string
		if err := s.base.db.QueryRow("SELECT resultado FROM entregas WHERE id = ?", is[i].ID).Scan(&crudo); err != nil {
			return nil, err
		}
		var res juez.Resultado
		if json.Unmarshal([]byte(crudo), &res) != nil {
			continue
		}
		if !res.Compila {
			r[is[i].ID] = []string{"no compila"}
			continue
		}
		for _, c := range res.Casos {
			if !c.Paso && !c.Repaso { // en el repaso cada alumno falla con otros datos
				r[is[i].ID] = append(r[is[i].ID], cmp.Or(c.Nota, c.Texto))
			}
		}
	}
	return r, nil
}

type temaAlumno struct {
	Nombre   string
	Nivel    nivel
	Intentos []intento
}

func (s *Servidor) resumenAlumno(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	c, err := s.cursoPara(u, id(r, "c"))
	if err != nil {
		return err
	}
	as, err := s.base.alumnos("WHERE u.id = ? AND u.curso_id = ? AND u.activo AND NOT u.profe", id(r, "u"), c.ID)
	if err != nil {
		return err
	}
	if len(as) == 0 {
		return noExiste
	}
	is, err := s.intentosDe(u, c.ID, as[0].ID)
	if err != nil {
		return err
	}
	porTema, general := map[string]*temaAlumno{}, &cuentaTema{}
	cuentas := map[string]*cuentaTema{}
	for _, x := range is {
		general.suma, general.n = general.suma+x.Parte, general.n+1
		for _, t := range x.temas() {
			if porTema[t] == nil {
				porTema[t], cuentas[t] = &temaAlumno{Nombre: t}, &cuentaTema{}
			}
			porTema[t].Intentos = append(porTema[t].Intentos, x)
			cuentas[t].suma, cuentas[t].n = cuentas[t].suma+x.Parte, cuentas[t].n+1
		}
	}
	var ts []*temaAlumno
	for k, t := range porTema {
		t.Nivel = nivelDe(cuentas[k])
		ts = append(ts, t)
	}
	slices.SortFunc(ts, func(a, b *temaAlumno) int {
		return cmp.Or(btoi(a.Nombre == sinTema)-btoi(b.Nombre == sinTema), a.Nivel.Por-b.Nivel.Por, cmp.Compare(a.Nombre, b.Nombre))
	})
	var cuesta, bien []string
	for _, t := range ts {
		if t.Nombre == sinTema {
			continue
		}
		if t.Nivel.Cuesta {
			cuesta = append(cuesta, t.Nombre)
		} else if t.Nivel.Por >= 85 {
			bien = append(bien, t.Nombre)
		}
	}
	errores, err := s.erroresRepetidos(as[0].ID, is)
	if err != nil {
		return err
	}
	return s.pagina(w, "resumen-alumno", u, map[string]any{"Curso": c, "Alumno": as[0], "Temas": ts, "General": nivelDe(general),
		"Cuesta": enumerar(cuesta), "Bien": enumerar(bien), "Errores": errores, "Limite": porciento(leCuesta)})
}

// enumerar escribe «a, b y c».
func enumerar(l []string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	ultimo, y := l[len(l)-1], " y "
	if strings.HasPrefix(llano(ultimo), "i") {
		y = " e "
	}
	return strings.Join(l[:len(l)-1], ", ") + y + ultimo
}

type errorRepetido struct {
	Dice    string
	Cuantos int // ejercicios distintos
}

// erroresRepetidos cuenta en cuántos ejercicios le pasó lo mismo, mirando todas sus entregas.
func (s *Servidor) erroresRepetidos(alumno int64, is []intento) ([]errorRepetido, error) {
	en := map[string]map[int64]bool{}
	vistas := map[[2]int64]bool{}
	for _, x := range is {
		k := [2]int64{x.Tarea.ID, x.Ejercicio.ID}
		if vistas[k] {
			continue
		}
		vistas[k] = true
		crudos, err := filas(s.base, func(c *string) []any { return []any{c} },
			"SELECT resultado FROM entregas WHERE usuario_id = ? AND tarea_id = ? AND ejercicio_id = ? AND estado = 'lista' ORDER BY id DESC LIMIT 30", alumno, x.Tarea.ID, x.Ejercicio.ID)
		if err != nil {
			return nil, err
		}
		for _, crudo := range crudos {
			var res juez.Resultado
			if json.Unmarshal([]byte(crudo), &res) != nil {
				continue
			}
			var dicen []string
			for _, e := range res.Errores {
				dicen = append(dicen, e.Texto)
			}
			for _, c := range res.Casos {
				// Solo los errores de programar: «está mal: promedio» no se repite de un ejercicio a otro.
				if d := c.SinDatos(); !c.Paso && len(c.Puntos) == 0 && !strings.HasPrefix(d, "no dio") && !strings.HasPrefix(d, "no se corrió") {
					dicen = append(dicen, d)
				}
			}
			for _, d := range dicen {
				if en[d] == nil {
					en[d] = map[int64]bool{}
				}
				en[d][x.Ejercicio.ID] = true
			}
		}
	}
	var r []errorRepetido
	for d, ejercicios := range en {
		if len(ejercicios) > 1 {
			r = append(r, errorRepetido{d, len(ejercicios)})
		}
	}
	slices.SortFunc(r, func(a, b errorRepetido) int { return cmp.Or(b.Cuantos-a.Cuantos, cmp.Compare(a.Dice, b.Dice)) })
	return r[:min(5, len(r))], nil
}
