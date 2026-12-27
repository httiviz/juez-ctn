// Package web es la página del juez: cuentas, tareas, exámenes, cola de corrección y tablero.
package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"juez-ctn/juez"

	_ "modernc.org/sqlite"
)

const esquema = `
CREATE TABLE IF NOT EXISTS cursos (
  id INTEGER PRIMARY KEY, nombre TEXT NOT NULL UNIQUE);
CREATE TABLE IF NOT EXISTS usuarios (
  id INTEGER PRIMARY KEY, nombre TEXT NOT NULL, usuario TEXT NOT NULL UNIQUE, clave TEXT NOT NULL,
  profe INTEGER NOT NULL DEFAULT 0, curso_id INTEGER REFERENCES cursos(id), activo INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS sesiones (
  ficha TEXT PRIMARY KEY, usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, vence INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS ejercicios (
  id INTEGER PRIMARY KEY, archivo TEXT UNIQUE, titulo TEXT NOT NULL, lenguajes TEXT NOT NULL, funciones TEXT NOT NULL,
  enunciado TEXT NOT NULL, casos TEXT NOT NULL, solucion TEXT NOT NULL DEFAULT '', solucion_lenguaje TEXT NOT NULL DEFAULT 'c',
  comprobado INTEGER NOT NULL DEFAULT 0, grupo TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS tareas (
  id INTEGER PRIMARY KEY, titulo TEXT NOT NULL, tipo TEXT NOT NULL CHECK (tipo IN ('practica','examen','competencia')),
  abre INTEGER NOT NULL, cierra INTEGER NOT NULL DEFAULT 0, recogida INTEGER NOT NULL DEFAULT 0, publicada INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS tarea_cursos (
  tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE, curso_id INTEGER NOT NULL REFERENCES cursos(id),
  PRIMARY KEY (tarea_id, curso_id));
CREATE TABLE IF NOT EXISTS tarea_ejercicios (
  tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE, ejercicio_id INTEGER NOT NULL REFERENCES ejercicios(id),
  orden INTEGER NOT NULL, puntos REAL NOT NULL, PRIMARY KEY (tarea_id, ejercicio_id));
CREATE TABLE IF NOT EXISTS borradores (
  usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE,
  ejercicio_id INTEGER NOT NULL, lenguaje TEXT NOT NULL, codigo TEXT NOT NULL, hora INTEGER NOT NULL,
  PRIMARY KEY (usuario_id, tarea_id, ejercicio_id));
CREATE TABLE IF NOT EXISTS entregas (
  id INTEGER PRIMARY KEY, usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
  tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE, ejercicio_id INTEGER NOT NULL,
  lenguaje TEXT NOT NULL, codigo TEXT NOT NULL, hora INTEGER NOT NULL, automatica INTEGER NOT NULL DEFAULT 0,
  estado TEXT NOT NULL DEFAULT 'cola' CHECK (estado IN ('cola','lista','falla')), intentos INTEGER NOT NULL DEFAULT 0,
  resultado TEXT NOT NULL DEFAULT '', pasados INTEGER NOT NULL DEFAULT 0, total INTEGER NOT NULL DEFAULT 0,
  gano REAL NOT NULL DEFAULT 0, peso REAL NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS entregas_por_tarea ON entregas (tarea_id, ejercicio_id, usuario_id);
CREATE INDEX IF NOT EXISTS entregas_en_cola ON entregas (id) WHERE estado = 'cola';
CREATE TABLE IF NOT EXISTS notas (
  usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE,
  puntos REAL, comentario TEXT NOT NULL DEFAULT '', PRIMARY KEY (usuario_id, tarea_id));
CREATE TABLE IF NOT EXISTS eventos (
  id INTEGER PRIMARY KEY, usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
  tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE, tipo TEXT NOT NULL, dato TEXT NOT NULL DEFAULT '', hora INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS eventos_por_tarea ON eventos (tarea_id, usuario_id);
CREATE TABLE IF NOT EXISTS curso_profes (
  curso_id INTEGER NOT NULL REFERENCES cursos(id) ON DELETE CASCADE, profe_id INTEGER NOT NULL REFERENCES usuarios(id),
  dueno INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (curso_id, profe_id));
CREATE TABLE IF NOT EXISTS tarea_profes (
  tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE, profe_id INTEGER NOT NULL REFERENCES usuarios(id),
  dueno INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (tarea_id, profe_id));
CREATE TABLE IF NOT EXISTS registro (
  id INTEGER PRIMARY KEY, hora INTEGER NOT NULL, profe_id INTEGER NOT NULL, profe TEXT NOT NULL, hizo TEXT NOT NULL,
  curso_id INTEGER NOT NULL DEFAULT 0, tarea_id INTEGER NOT NULL DEFAULT 0, alumno_id INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS registro_por_tarea ON registro (tarea_id, alumno_id);
CREATE TRIGGER IF NOT EXISTS registro_no_se_cambia BEFORE UPDATE ON registro BEGIN SELECT RAISE(ABORT, 'el registro no se cambia'); END;
CREATE TRIGGER IF NOT EXISTS registro_no_se_borra BEFORE DELETE ON registro BEGIN SELECT RAISE(ABORT, 'el registro no se borra'); END;
`

// columnasNuevas son las que les faltan a las bases creadas con una versión anterior.
var columnasNuevas = []string{
	"ejercicios ADD COLUMN grupo TEXT NOT NULL DEFAULT ''",
	"entregas ADD COLUMN gano REAL NOT NULL DEFAULT 0",
	"entregas ADD COLUMN peso REAL NOT NULL DEFAULT 0",
	"ejercicios ADD COLUMN temas TEXT NOT NULL DEFAULT ''",
	"ejercicios ADD COLUMN profe_id INTEGER REFERENCES usuarios(id)", // vacío: viene con el juez
	"ejercicios ADD COLUMN compartido INTEGER NOT NULL DEFAULT 0",
}

// repartir le da dueño a lo que se cargó cuando todos los profes veían todo. Nadie pierde nada: lo
// que ya había sigue siendo de todos los que estaban.
const repartir = `
INSERT INTO curso_profes SELECT c.id, u.id, 1 FROM cursos c, usuarios u WHERE u.profe;
INSERT INTO tarea_profes SELECT t.id, u.id, 1 FROM tareas t, usuarios u WHERE u.profe;
UPDATE ejercicios SET profe_id = (SELECT id FROM usuarios WHERE profe) WHERE archivo IS NULL AND (SELECT count(*) FROM usuarios WHERE profe) = 1;
`

type Base struct {
	db      *sql.DB
	Carpeta string // donde van los respaldos
}

// Reservar evita que dos jueces usen la misma carpeta a la vez. Se suelta sola si el proceso muere.
func Reservar(carpeta string) (io.Closer, error) {
	f, err := os.OpenFile(filepath.Join(carpeta, "juez.en-uso"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("ya hay un juez encendido con los datos de %s", carpeta)
		}
		return nil, err
	}
	return f, nil
}

// Abrir abre o crea la base de datos.
func Abrir(ruta string) (*Base, error) {
	// Tiene claves cifradas y notas: la lee solo quien enciende el juez. SQLite les pone el mismo permiso a sus archivos auxiliares.
	f, err := os.OpenFile(ruta, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	err = errors.Join(f.Chmod(0o600), f.Close())
	if err != nil {
		return nil, err
	}
	q := url.Values{"_pragma": {"journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(1)", "busy_timeout(5000)"}}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: ruta}).EscapedPath()+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	// Una sola conexión: SQLite escribe de a uno, y así nunca aparece "database is locked".
	db.SetMaxOpenConns(1)
	var tablas, conDueno int
	if err := db.QueryRow("SELECT count(*), count(CASE WHEN name = 'curso_profes' THEN 1 END) FROM sqlite_master WHERE type = 'table'").Scan(&tablas, &conDueno); err != nil {
		return nil, fmt.Errorf("base %s: %w", ruta, err)
	}
	vieja := tablas > 0 && conDueno == 0
	b := &Base{db: db, Carpeta: filepath.Join(filepath.Dir(ruta), "respaldos")}
	if vieja { // antes de cambiarle la forma, una copia
		if _, err := b.RespaldarAhora("antes-de-actualizar"); err != nil {
			return nil, fmt.Errorf("no se pudo respaldar la base antes de actualizarla: %w", err)
		}
	}
	// Todo junto o nada: si se corta la luz en el medio, la próxima vez empieza de cero.
	if err := b.junto(func(tx *sql.Tx) error {
		if _, err := tx.Exec(esquema); err != nil {
			return err
		}
		for _, c := range columnasNuevas {
			if _, err := tx.Exec("ALTER TABLE " + c); err != nil && !strings.Contains(err.Error(), "duplicate column") {
				return err
			}
		}
		if vieja {
			_, err := tx.Exec(repartir)
			return err
		}
		return nil
	}); err != nil {
		db.Close()
		return nil, fmt.Errorf("base %s: %w", ruta, err)
	}
	return b, nil
}

func (b *Base) Cerrar() error { return b.db.Close() }

func ahora() int64 { return time.Now().UnixMilli() }

// filas lee todo antes de volver: con una sola conexión no se puede consultar mientras se recorre.
func filas[T any](b *Base, leer func(*T) []any, consulta string, args ...any) ([]T, error) {
	rs, err := b.db.Query(consulta, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var r []T
	for rs.Next() {
		var t T
		if err := rs.Scan(leer(&t)...); err != nil {
			return nil, err
		}
		r = append(r, t)
	}
	return r, rs.Err()
}

func una[T any](b *Base, leer func(*T) []any, consulta string, args ...any) (*T, error) {
	var t T
	err := b.db.QueryRow(consulta, args...).Scan(leer(&t)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

func (b *Base) hacer(consulta string, args ...any) (int64, error) {
	r, err := b.db.Exec(consulta, args...)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// cambiar es como hacer, pero devuelve cuántos renglones tocó.
func (b *Base) cambiar(consulta string, args ...any) (int64, error) {
	r, err := b.db.Exec(consulta, args...)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func (b *Base) junto(f func(*sql.Tx) error) error {
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- tipos ----

type Curso struct {
	ID      int64
	Nombre  string
	Alumnos int
}

func (c *Curso) campos() []any { return []any{&c.ID, &c.Nombre, &c.Alumnos} }

const verCursos = `SELECT c.id, c.nombre, (SELECT count(*) FROM usuarios u WHERE u.curso_id = c.id AND u.activo) FROM cursos c`

type Usuario struct {
	ID      int64
	Nombre  string
	Usuario string
	Profe   bool
	CursoID int64
	Curso   string
}

func (u *Usuario) campos() []any {
	return []any{&u.ID, &u.Nombre, &u.Usuario, &u.Profe, &u.CursoID, &u.Curso}
}

const verUsuarios = `SELECT u.id, u.nombre, u.usuario, u.profe, coalesce(u.curso_id, 0), coalesce(c.nombre, '')
  FROM usuarios u LEFT JOIN cursos c ON c.id = u.curso_id `

// alumnos ordena como una lista de colegio: SQLite pondría a Cáceres después de Colmán.
func (b *Base) alumnos(donde string, args ...any) ([]Usuario, error) {
	us, err := filas(b, (*Usuario).campos, verUsuarios+donde, args...)
	llave := func(u Usuario) string { return u.Curso + "\x00" + quitaAcentos.Replace(strings.ToLower(u.Nombre)) }
	slices.SortStableFunc(us, func(x, y Usuario) int { return strings.Compare(llave(x), llave(y)) })
	return us, err
}

type Ejercicio struct {
	ID int64
	juez.Fuente
	Solucion         string
	SolucionLenguaje string
	Comprobado       bool
	ProfeID          int64 // 0: viene con el juez
	Profe            string
	Compartido       bool
	Puntos           float64 // solo dentro de una tarea
}

func (e *Ejercicio) campos() []any {
	return []any{&e.ID, &e.Titulo, &e.Lenguajes, &e.Funciones, &e.Enunciado, &e.Casos, &e.Solucion, &e.SolucionLenguaje, &e.Comprobado, &e.Grupo,
		&e.Temas, &e.ProfeID, &e.Profe, &e.Compartido, &e.Puntos}
}

const camposEjercicio = `e.id, e.titulo, e.lenguajes, e.funciones, e.enunciado, e.casos, e.solucion, e.solucion_lenguaje, e.comprobado, e.grupo,
  e.temas, coalesce(e.profe_id, 0), coalesce((SELECT nombre FROM usuarios WHERE id = e.profe_id), ''), e.compartido`

func (b *Base) ejercicio(id int64) (*Ejercicio, error) {
	return una(b, (*Ejercicio).campos, "SELECT "+camposEjercicio+", 0 FROM ejercicios e WHERE id = ?", id)
}

func (b *Base) ejerciciosDe(tarea int64) ([]Ejercicio, error) {
	return filas(b, (*Ejercicio).campos, "SELECT "+camposEjercicio+`, te.puntos FROM tarea_ejercicios te
	  JOIN ejercicios e ON e.id = te.ejercicio_id WHERE te.tarea_id = ? ORDER BY te.orden`, tarea)
}

// Interpretar le suma la solución del profe, que hace falta para inventar datos nuevos. Solo si
// pasa todos los casos: una solución mal hecha no puede bajarle la nota a nadie.
func (e *Ejercicio) Interpretar() (*juez.Ejercicio, error) {
	ej, err := e.Fuente.Interpretar()
	if err == nil && e.Comprobado {
		ej.Solucion = juez.Entrega{Lenguaje: e.SolucionLenguaje, Codigo: e.Solucion}
	}
	return ej, err
}

// CuantosCasos es el total sobre el que se pone la nota.
func (e *Ejercicio) CuantosCasos() int {
	ej, err := e.Interpretar()
	if err != nil {
		return 0
	}
	return ej.Total()
}

// Plantilla es el código con el que arranca el alumno.
func (e *Ejercicio) Plantilla(lenguaje string) string {
	ej, err := e.Interpretar()
	if err != nil || lenguaje == "respuesta" {
		return ""
	}
	var b strings.Builder
	if lenguaje == "python" {
		for _, f := range ej.Funciones {
			var nombres []string
			for _, p := range f.Parametros {
				nombres = append(nombres, p.Nombre)
			}
			fmt.Fprintf(&b, "def %s(%s):\n    \n\n", f.Nombre, strings.Join(nombres, ", "))
		}
		return b.String()
	}
	b.WriteString("#include <stdio.h>\n#include <string.h>\n\n")
	for _, f := range ej.Funciones {
		b.WriteString(f.Firma + " {\n    \n}\n\n")
	}
	b.WriteString("int main() {\n    ")
	if len(ej.Funciones) > 0 {
		b.WriteString("// Probá tus funciones acá. El juez no usa este main.\n    ")
	}
	b.WriteString("\n    return 0;\n}\n")
	return b.String()
}

type Tarea struct {
	ID        int64
	Titulo    string
	Tipo      string
	Abre      int64
	Cierra    int64 // 0: no cierra
	Publicada bool
	Cursos    string
}

func (t *Tarea) campos() []any {
	return []any{&t.ID, &t.Titulo, &t.Tipo, &t.Abre, &t.Cierra, &t.Publicada, &t.Cursos}
}

const verTareas = `SELECT t.id, t.titulo, t.tipo, t.abre, t.cierra, t.publicada, coalesce((SELECT group_concat(c.nombre, ', ')
  FROM tarea_cursos tc JOIN cursos c ON c.id = tc.curso_id WHERE tc.tarea_id = t.id), '') FROM tareas t `

func (t *Tarea) Examen() bool      { return t.Tipo == "examen" }
func (t *Tarea) Competencia() bool { return t.Tipo == "competencia" }
func (t *Tarea) Antes() bool       { return ahora() < t.Abre }
func (t *Tarea) Cerrada() bool     { return t.Cierra > 0 && ahora() >= t.Cierra }
func (t *Tarea) Abierta() bool     { return !t.Antes() && !t.Cerrada() }

// Reservada: los casos ocultos no se muestran al alumno hasta que el profe publica las notas.
func (t *Tarea) Reservada() bool { return t.Examen() && !t.Publicada }

func (t *Tarea) Clase() string {
	return map[string]string{"practica": "Práctica", "examen": "Examen", "competencia": "Competencia"}[t.Tipo]
}

type Entrega struct {
	ID          int64
	UsuarioID   int64
	TareaID     int64
	EjercicioID int64
	Lenguaje    string
	Codigo      string
	Hora        int64
	Automatica  bool
	Estado      string
	Crudo       string
	Pasados     int
	Total       int
	Gano        float64 // lo que valen los casos que pasó
	Peso        float64 // lo que valen todos; 0 en las entregas de antes
}

func (e *Entrega) campos() []any {
	return []any{&e.ID, &e.UsuarioID, &e.TareaID, &e.EjercicioID, &e.Lenguaje, &e.Codigo, &e.Hora, &e.Automatica, &e.Estado, &e.Crudo, &e.Pasados, &e.Total, &e.Gano, &e.Peso}
}

const verEntregas = `SELECT id, usuario_id, tarea_id, ejercicio_id, lenguaje, codigo, hora, automatica, estado, resultado, pasados, total, gano, peso FROM entregas `

func (e *Entrega) Resultado() *juez.Resultado {
	if e.Crudo == "" {
		return nil
	}
	var r juez.Resultado
	if json.Unmarshal([]byte(e.Crudo), &r) != nil {
		return nil
	}
	return &r
}

// Parte es qué parte del puntaje ganó, de 0 a 1.
func (e *Entrega) Parte() float64 { return juez.Parte(e.Gano, e.Peso, e.Pasados, e.Total) }

// Desparejo dice si contar casos no alcanza para saber el puntaje: algunos valen más que otros.
func (e *Entrega) Desparejo() bool {
	return math.Abs(e.Parte()-juez.Parte(0, 0, e.Pasados, e.Total)) > 1e-6
}

// mejor dice si e supera a la otra: más puntaje, y a igualdad la primera.
func (e *Entrega) mejor(otra *Entrega) bool {
	if otra == nil {
		return true
	}
	if e.Estado != otra.Estado {
		return e.Estado == "lista"
	}
	return e.Parte() > otra.Parte()+1e-9
}

type Borrador struct {
	Lenguaje string
	Codigo   string
	Hora     int64
}

func (b *Borrador) campos() []any { return []any{&b.Lenguaje, &b.Codigo, &b.Hora} }

func (b *Base) borrador(u, t, e int64) (*Borrador, error) {
	return una(b, (*Borrador).campos, "SELECT lenguaje, codigo, hora FROM borradores WHERE usuario_id=? AND tarea_id=? AND ejercicio_id=?", u, t, e)
}

func (b *Base) guardarBorrador(u, t, e int64, lenguaje, codigo string) error {
	_, err := b.hacer(`INSERT INTO borradores VALUES (?,?,?,?,?,?)
	  ON CONFLICT DO UPDATE SET lenguaje=excluded.lenguaje, codigo=excluded.codigo, hora=excluded.hora`, u, t, e, lenguaje, codigo, ahora())
	return err
}

// ImportarEjercicio guarda un archivo de la carpeta ejercicios si todavía no está.
func (b *Base) ImportarEjercicio(archivo, texto, solucion string) error {
	f, err := juez.SepararFuente(texto)
	if err == nil {
		_, err = f.Interpretar()
	}
	if err != nil {
		return fmt.Errorf("%s: %w", archivo, err)
	}
	en := "c"
	if f.Lenguajes == "respuesta" {
		en = "respuesta"
	}
	// Si ya estaba no se toca, salvo para ponerle los temas que antes no tenía.
	_, err = b.hacer(`INSERT INTO ejercicios (archivo, titulo, grupo, lenguajes, funciones, enunciado, casos, solucion, solucion_lenguaje, comprobado, temas, compartido)
	  VALUES (?,?,?,?,?,?,?,?,?,?,?,1) ON CONFLICT DO UPDATE SET temas = excluded.temas WHERE temas = ''`,
		archivo, f.Titulo, f.Grupo, f.Lenguajes, strings.TrimSpace(f.Funciones), f.Enunciado, f.Casos, solucion, en, solucion != "", f.Temas)
	return err
}
