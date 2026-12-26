package web

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// El registro dice quién cambió cada nota y cada cosa que puede cambiar una nota. Se escribe junto
// con el cambio, en la misma transacción, y la página no tiene forma de borrarlo.

type lugar struct{ Curso, Tarea, Alumno int64 }

func anotar(tx *sql.Tx, u *Usuario, l lugar, hizo string) error {
	_, err := tx.Exec("INSERT INTO registro (hora, profe_id, profe, hizo, curso_id, tarea_id, alumno_id) VALUES (?,?,?,?,?,?,?)",
		ahora(), u.ID, u.Nombre, hizo, l.Curso, l.Tarea, l.Alumno)
	return err
}

// cambiar hace un cambio y lo anota: o quedan los dos, o ninguno.
func (s *Servidor) cambiar(u *Usuario, l lugar, hizo, consulta string, args ...any) error {
	return s.base.junto(func(tx *sql.Tx) error {
		if _, err := tx.Exec(consulta, args...); err != nil {
			return err
		}
		return anotar(tx, u, l, hizo)
	})
}

type apunte struct {
	Hora                int64
	Profe, Hizo         string
	TareaID, AlumnoID   int64
	Tarea, Alumno, Dice string // Dice: el curso
}

func (a *apunte) campos() []any {
	return []any{&a.Hora, &a.Profe, &a.Hizo, &a.TareaID, &a.AlumnoID, &a.Tarea, &a.Alumno, &a.Dice}
}

const verRegistro = `SELECT r.hora, r.profe, r.hizo, r.tarea_id, r.alumno_id, coalesce(t.titulo, ''), coalesce(a.nombre, ''), coalesce(c.nombre, '')
  FROM registro r LEFT JOIN tareas t ON t.id = r.tarea_id LEFT JOIN usuarios a ON a.id = r.alumno_id LEFT JOIN cursos c ON c.id = r.curso_id `

func (s *Servidor) registro(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	const hasta = 300
	as, err := filas(s.base, (*apunte).campos, verRegistro+`WHERE r.profe_id = ?1 OR r.tarea_id IN (`+tareasDeProfe+`?1) OR r.curso_id IN (`+cursosDeProfe+`?1)
	  ORDER BY r.id DESC LIMIT ?2`, u.ID, hasta)
	if err != nil {
		return err
	}
	datos := map[string]any{"Apuntes": as, "Hasta": hasta, "Lleno": len(as) == hasta}
	if t := s.base.ultimoRespaldo(); !t.IsZero() {
		datos["Respaldo"], datos["Viejo"] = t.UnixMilli(), time.Since(t) > 3*cadaCuantoRespaldo
	}
	return s.pagina(w, "registro", u, datos)
}

// historia son los cambios que tuvo la nota de un alumno en una tarea.
func (s *Servidor) historia(tarea, alumno int64) ([]apunte, error) {
	return filas(s.base, (*apunte).campos, verRegistro+"WHERE r.tarea_id = ? AND r.alumno_id = ? ORDER BY r.id DESC", tarea, alumno)
}

// cambioDeNota cuenta en palabras qué pasó con una nota; vacía, vale la que sugiere el juez.
func cambioDeNota(antes, ahora *float64) string {
	switch {
	case antes == nil && ahora == nil || antes != nil && ahora != nil && *antes == *ahora:
		return ""
	case antes == nil:
		return "Puso " + dePuntos(ahora) + " en lugar de la nota del juez"
	case ahora == nil:
		return "Sacó el " + dePuntos(antes) + " y volvió a la nota del juez"
	}
	return "Cambió la nota de " + dePuntos(antes) + " a " + dePuntos(ahora)
}

func dePuntos(p *float64) string {
	return strings.Replace(strconv.FormatFloat(*p, 'f', -1, 64), ".", ",", 1)
}
