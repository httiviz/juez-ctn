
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
  resultado TEXT NOT NULL DEFAULT '', pasados INTEGER NOT NULL DEFAULT 0, total INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS entregas_por_tarea ON entregas (tarea_id, ejercicio_id, usuario_id);
CREATE INDEX IF NOT EXISTS entregas_en_cola ON entregas (id) WHERE estado = 'cola';
CREATE TABLE IF NOT EXISTS notas (
  usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE,
  puntos REAL, comentario TEXT NOT NULL DEFAULT '', PRIMARY KEY (usuario_id, tarea_id));
CREATE TABLE IF NOT EXISTS eventos (
  id INTEGER PRIMARY KEY, usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
  tarea_id INTEGER NOT NULL REFERENCES tareas(id) ON DELETE CASCADE, tipo TEXT NOT NULL, dato TEXT NOT NULL DEFAULT '', hora INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS eventos_por_tarea ON eventos (tarea_id, usuario_id);
INSERT INTO cursos VALUES (1, '2° A');
INSERT INTO usuarios (id, nombre, usuario, clave, profe, curso_id) VALUES (1, 'Uno, Profe', 'uno', 'x', 1, NULL), (2, 'Dos, Profe', 'dos', 'x', 1, NULL), (3, 'Tres, Alumna', 'tres', 'x', 0, 1);
INSERT INTO ejercicios (id, archivo, titulo, lenguajes, funciones, enunciado, casos) VALUES (1, 'a.txt', 'Del juez', 'c', '', '', '1 => 1'), (2, NULL, 'De un profe', 'c', '', '', '1 => 1');
INSERT INTO tareas (id, titulo, tipo, abre) VALUES (1, 'Práctica', 'practica', 1);
INSERT INTO tarea_cursos VALUES (1, 1);
INSERT INTO tarea_ejercicios VALUES (1, 1, 0, 10);
INSERT INTO entregas (usuario_id, tarea_id, ejercicio_id, lenguaje, codigo, hora, estado, pasados, total) VALUES (3, 1, 1, 'c', 'a', 1, 'lista', 2, 4), (3, 1, 1, 'c', 'b', 2, 'lista', 3, 4), (3, 1, 1, 'c', 'c', 3, 'lista', 3, 4);
