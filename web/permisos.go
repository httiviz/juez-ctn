package web

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
)

// Cada profe ve solo lo suyo: los cursos donde da clase, las tareas que creó o que le compartieron, y
// los ejercicios propios, los que vienen con el juez y los que otro decidió compartir.

const (
	cursosDeProfe = "SELECT curso_id FROM curso_profes WHERE profe_id = "
	tareasDeProfe = "SELECT tarea_id FROM tarea_profes WHERE profe_id = "
	ejerciciosDe  = `(e.profe_id IS NULL OR e.profe_id = ?1 OR e.compartido
	  OR e.id IN (SELECT ejercicio_id FROM tarea_ejercicios WHERE tarea_id IN (` + tareasDeProfe + `?1)))`
)

func (s *Servidor) cursoPara(u *Usuario, id int64) (*Curso, error) {
	c, err := una(s.base, (*Curso).campos, verCursos+" WHERE c.id = ? AND c.id IN ("+cursosDeProfe+"?)", id, u.ID)
	if err == nil && c == nil {
		err = noExiste
	}
	return c, err
}

func (s *Servidor) cursosPara(u *Usuario) ([]Curso, error) {
	return filas(s.base, (*Curso).campos, verCursos+" WHERE c.id IN ("+cursosDeProfe+"?) ORDER BY c.nombre", u.ID)
}

func (s *Servidor) ejercicioPara(u *Usuario, id int64) (*Ejercicio, error) {
	e, err := una(s.base, (*Ejercicio).campos, "SELECT "+camposEjercicio+", 0 FROM ejercicios e WHERE "+ejerciciosDe+" AND e.id = ?2", u.ID, id)
	if err == nil && e == nil {
		err = noExiste
	}
	return e, err
}

func (s *Servidor) ejerciciosPara(u *Usuario) ([]Ejercicio, error) {
	return filas(s.base, (*Ejercicio).campos, "SELECT "+camposEjercicio+", 0 FROM ejercicios e WHERE "+ejerciciosDe+" ORDER BY e.id", u.ID)
}

// alumnoDe devuelve un alumno solo si esa tarea es suya: está en el curso, o entregó cuando estaba.
func (s *Servidor) alumnoDe(t *Tarea, id int64) (*Usuario, error) {
	a, err := una(s.base, (*Usuario).campos, verUsuarios+`WHERE u.id = ?1 AND NOT u.profe AND (
	  EXISTS (SELECT 1 FROM tarea_cursos tc WHERE tc.tarea_id = ?2 AND tc.curso_id = u.curso_id)
	  OR EXISTS (SELECT 1 FROM entregas en WHERE en.tarea_id = ?2 AND en.usuario_id = u.id))`, id, t.ID)
	if err == nil && a == nil {
		err = noExiste
	}
	return a, err
}

// ---- quiénes comparten un curso o una tarea ----

type socio struct {
	ID     int64
	Nombre string
	Dueno  bool
}

// compartido es un curso o una tarea que tienen varios profes.
type compartido struct {
	Socios []socio
	Otros  []socio // los que se pueden sumar
	Mando  bool    // quien mira es dueño: puede sumar y sacar
	Ruta   string
	Yo     int64
}

var tablasSocios = map[string][2]string{"curso": {"curso_profes", "curso_id"}, "tarea": {"tarea_profes", "tarea_id"}}

func (s *Servidor) socios(u *Usuario, que string, id int64) (*compartido, error) {
	t := tablasSocios[que]
	leer := func(x *socio) []any { return []any{&x.ID, &x.Nombre, &x.Dueno} }
	c := &compartido{Yo: u.ID, Ruta: fmt.Sprintf("/profe/%s/%d/profes", que, id)}
	var err error
	if c.Socios, err = filas(s.base, leer, "SELECT u.id, u.nombre, p.dueno FROM "+t[0]+" p JOIN usuarios u ON u.id = p.profe_id WHERE p."+t[1]+" = ? ORDER BY p.dueno DESC, u.nombre", id); err != nil {
		return nil, err
	}
	for _, x := range c.Socios {
		c.Mando = c.Mando || x.ID == u.ID && x.Dueno
	}
	if c.Mando {
		c.Otros, err = filas(s.base, leer, "SELECT u.id, u.nombre, 0 FROM usuarios u WHERE u.profe AND u.activo AND u.id NOT IN (SELECT profe_id FROM "+t[0]+" WHERE "+t[1]+" = ?) ORDER BY u.nombre", id)
	}
	return c, err
}

// cambiarSocios suma o saca a un profe. Solo puede el dueño; los demás pueden irse solos.
func (s *Servidor) cambiarSocios(que string) manejador {
	return func(w http.ResponseWriter, r *http.Request, u *Usuario) error {
		var nombre, volver string
		donde := lugar{}
		n := id(r, "id")
		if que == "curso" {
			c, err := s.cursoPara(u, n)
			if err != nil {
				return err
			}
			nombre, donde.Curso, volver = "el curso "+c.Nombre, n, fmt.Sprint("/profe/curso/", n)
		} else {
			t, err := s.tareaPara(u, n)
			if err != nil {
				return err
			}
			nombre, donde.Tarea, volver = "la tarea "+t.Titulo, n, fmt.Sprint("/profe/tarea/", n)
		}
		c, err := s.socios(u, que, n)
		if err != nil {
			return err
		}
		buscar := func(l []socio, campo string) *socio {
			for i := range l {
				if fmt.Sprint(l[i].ID) == r.FormValue(campo) {
					return &l[i]
				}
			}
			return nil
		}
		tabla := tablasSocios[que]
		if x := buscar(c.Otros, "sumar"); x != nil && c.Mando {
			err = s.cambiar(u, donde, strings.Replace(fmt.Sprintf("Sumó a %s a %s", x.Nombre, nombre), " a el curso ", " al curso ", 1), "INSERT INTO "+tabla[0]+" VALUES (?,?,0)", n, x.ID)
		} else if x := buscar(c.Socios, "sacar"); x != nil && !x.Dueno && (c.Mando || x.ID == u.ID) {
			err = s.cambiar(u, donde, strings.Replace(fmt.Sprintf("Sacó a %s de %s", x.Nombre, nombre), " de el curso ", " del curso ", 1), "DELETE FROM "+tabla[0]+" WHERE "+tabla[1]+" = ? AND profe_id = ?", n, x.ID)
			if x.ID == u.ID {
				volver = "/"
			}
		} else {
			return mal("No se cambió nada: ese cambio lo hace quien creó %s.", nombre)
		}
		if err != nil {
			return err
		}
		http.Redirect(w, r, volver, http.StatusSeeOther)
		return nil
	}
}

// PasarTodo le da a otro profe lo que es de uno que ya no está.
func (b *Base) PasarTodo(de, a string) error {
	buscar := func(usuario string) (id int64, err error) {
		if b.db.QueryRow("SELECT id FROM usuarios WHERE usuario = ? AND profe", strings.ToLower(usuario)).Scan(&id) != nil {
			err = fmt.Errorf("no hay ningún profe con el usuario %s", usuario)
		}
		return
	}
	viejo, err := buscar(de)
	if err != nil {
		return err
	}
	nuevo, err := buscar(a)
	if err != nil {
		return err
	}
	if viejo == nuevo {
		return fmt.Errorf("son el mismo profe")
	}
	return b.junto(func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO curso_profes SELECT curso_id, ?2, dueno FROM curso_profes WHERE profe_id = ?1 ON CONFLICT DO UPDATE SET dueno = max(dueno, excluded.dueno)`,
			`INSERT INTO tarea_profes SELECT tarea_id, ?2, dueno FROM tarea_profes WHERE profe_id = ?1 ON CONFLICT DO UPDATE SET dueno = max(dueno, excluded.dueno)`,
			`DELETE FROM curso_profes WHERE profe_id = ?1`, `DELETE FROM tarea_profes WHERE profe_id = ?1`,
			`UPDATE ejercicios SET profe_id = ?2 WHERE profe_id = ?1`} {
			if _, err := tx.Exec(q, viejo, nuevo); err != nil {
				return err
			}
		}
		return anotar(tx, &Usuario{ID: nuevo, Nombre: "Desde la terminal"}, lugar{}, fmt.Sprintf("Pasó a %s todo lo que era de %s", a, de))
	})
}
