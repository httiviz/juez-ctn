// Package web es la página del juez: cuentas, tareas, exámenes, cola de corrección y tablero.
package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"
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
`

// columnasNuevas son las que les faltan a las bases creadas con una versión anterior.
var columnasNuevas = []string{
	"ejercicios ADD COLUMN grupo TEXT NOT NULL DEFAULT ''",
	"entregas ADD COLUMN gano REAL NOT NULL DEFAULT 0",
	"entregas ADD COLUMN peso REAL NOT NULL DEFAULT 0",
}

type Base struct{ db *sql.DB }

// Abrir abre o crea la base de datos.
func Abrir(ruta string) (*Base, error) {
	q := url.Values{"_pragma": {"journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(1)", "busy_timeout(5000)"}}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: ruta}).EscapedPath()+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	// Una sola conexión: SQLite escribe de a uno, y así nunca aparece "database is locked".
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(esquema); err != nil {
		return nil, fmt.Errorf("base %s: %w", ruta, err)
	}
	for _, c := range columnasNuevas {
		if _, err := db.Exec("ALTER TABLE " + c); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return nil, fmt.Errorf("base %s: %w", ruta, err)
		}
	}
	return &Base{db}, nil
}

func (b *Base) Cerrar() error { return b.db.Close() }

// Respaldar deja una copia completa y coherente aunque haya un examen en curso.
func (b *Base) Respaldar(destino string) error {
	_, err := b.db.Exec("VACUUM INTO ?", destino)
	return err
}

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
	Puntos           float64 // solo dentro de una tarea
}

func (e *Ejercicio) campos() []any {
	return []any{&e.ID, &e.Titulo, &e.Lenguajes, &e.Funciones, &e.Enunciado, &e.Casos, &e.Solucion, &e.SolucionLenguaje, &e.Comprobado, &e.Grupo, &e.Puntos}
}

const camposEjercicio = `e.id, e.titulo, e.lenguajes, e.funciones, e.enunciado, e.casos, e.solucion, e.solucion_lenguaje, e.comprobado, e.grupo`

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
	_, err = b.hacer(`INSERT INTO ejercicios (archivo, titulo, grupo, lenguajes, funciones, enunciado, casos, solucion, solucion_lenguaje, comprobado)
	  VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`, archivo, f.Titulo, f.Grupo, f.Lenguajes, strings.TrimSpace(f.Funciones), f.Enunciado, f.Casos, solucion, en, solucion != "")
	return err
}
