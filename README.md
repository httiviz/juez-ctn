# Juez CTN

Corrige programas de alumnos en C y Python: los compila, los corre contra casos de prueba en
contenedores descartables y dice qué falló y en qué línea. Sirve para practicar, para tomar
exámenes con reloj y para competencias entre secciones.

## Qué hace falta

Una sola máquina con Linux y `podman` (sin root). Se probó con 28 alumnos
simulados que entregan todos a la vez: con 8 núcleos la peor espera fue de 19 segundos y con 2, de 35. De memoria, calculá 4 GB (sin medir).
Las PC de los alumnos solo necesitan un navegador. Internet hace falta una vez, para `preparar`.

## Primera vez

```sh
mise run construir                            # deja el programa en bin/juez
./bin/juez preparar                           # arma la imagen con gcc y python
./bin/juez profe "Nombre Apellido" usuario    # muestra la clave una sola vez
./bin/juez servir -red                        # sin -red, solo se ve desde esta máquina
```

`servir -red` muestra la dirección que tienen que abrir los alumnos.

## Tomar un examen

1. **Cursos:** creá el curso, pegá la lista (un alumno por renglón) e imprimí la hoja de claves.
2. **Ejercicios:** usá los que vienen (básicos y 11 sacados de exámenes, pruebas y guías reales) o cargá uno. Si ponés tu solución, el juez comprueba los casos.
3. **Nueva tarea, Examen:** elegí curso, ejercicios, puntos y duración.
4. Durante el examen, el tablero muestra quién está conectado, qué entregó y si salió de la pestaña.
5. Al terminar, se entrega sola la última versión guardada de cada uno.
6. Revisá, corregí a mano lo que haga falta y tocá **Publicar las notas**.

Hacé antes una práctica corta con el mismo curso, así se prueban las claves y las máquinas.

## Lo que el juez no hace

- No impide usar el celular, otra PC ni una IA. Para un examen: laboratorio sin internet y un profe presente.
- No es infalible. Además de los casos cargados inventa datos y compara con tu solución (el «repaso»), pero un
  error que solo aparece con un dato rarísimo puede pasar. Al revisar una entrega ves las líneas que ninguna
  prueba hizo correr: ahí se esconden esos errores.
- No corrige preguntas de explicar o justificar. En las de «qué muestra este programa» compara la respuesta.
- En los programas que piden datos y muestran resultados, busca cada resultado por su nombre. Si el alumno
  no lo nombra o usa una palabra rara, puede rechazarlo: por eso el enunciado tiene que decir qué nombre usar.
- No califica estilo ni parciales: cuenta casos que pasan. Un código casi bien puede dar 0 y hay que mirarlo.
- «Buscar parecidos» solo ordena pares para mirar. No prueba que haya copia.
- Sin HTTPS, las claves viajan sin cifrar por la red. Para usarlo fuera del laboratorio, poné adelante
  un proxy con certificado, como Caddy, en la misma máquina.

## Respaldo

Todo está en `datos/juez.db`. Esto hace una copia segura, incluso durante un examen:

```sh
./bin/juez respaldar copia-2026-12-25.db
```

Para volver a una copia: apagá el juez, borrá `datos/juez.db-wal` y `datos/juez.db-shm`, y poné la copia
como `datos/juez.db`.

## Escribir un ejercicio

La página de cada ejercicio trae la guía completa del formato. Los de `ejercicios/` sirven de ejemplo:

```
datos => mayor: 9, promedio|media: 4.5        nombre del resultado y otros nombres que se aceptan
ordenado: [1, 2, 3]                           una lista en ese orden
válida: no                                    sí o no
usa: strcmp        usa: 3 funciones           lo que la consigna obliga a usar
// con 60 justo se aprueba                    al final de un caso: se le muestra a quien lo falla
exacta "Total: 5"                             esa salida, letra por letra
sin orden [1, 2, 3]                           esos números, en cualquier orden
["3", "4"] => 7                               argumentos del programa (argv)
{"notas.txt": "7 9"} => 8, {"sale.txt": "8"}  archivos que encuentra y que tiene que dejar
f(3) => muestra "***"                         una función que imprime
f() escribiendo 5, 6 => 11                    una función que lee del teclado
errores:                                      errores típicos que las pruebas exigen que fallen
```

Renglones sueltos entre los casos, que valen para todo el ejercicio:

```
datos: largo 0..99, cantidad 1..50, números -100..100   límites del enunciado, para el repaso
modo: estricto                                          sin conio.h, windows.h ni fflush(stdin)
modo: rapido                                            sin controles de memoria, para programas pesados
controla: fugas                                         hay que liberar toda la memoria pedida
```

**El repaso.** Si el ejercicio tiene una solución que pasa todos los casos, el juez inventa cientos de datos
parecidos a los tuyos, los corre en tu solución y en la entrega, y compara. Mira también los números, letras y
textos que aparecen en el código del alumno, para dar justo con esas condiciones. Vale como un caso más. Si el
enunciado pone límites, escribilos en `datos:`: si no, el juez los deduce de tus casos.

**Si falla el juez** y no la entrega, se reintenta solo hasta 5 veces, esperando cada vez más. A nadie se le pone
cero por eso. Lo que quede sin corregir se vuelve a probar al encender.

Al encender el juez, los archivos nuevos de `ejercicios/` entran solos a una base que ya existe. Los modificados, no.

## Portada

Quien no inició sesión ve la portada en `/`. Las cuatro correcciones que muestra salieron del juez
(`web/muestras`) y una prueba avisa si dejan de coincidir. Para rehacerlas:
`REHACER=1 go test ./juez -run Muestras`.

## Desarrollo

```sh
mise run pruebas                              # motor, ataques y web
./bin/juez corregir ejercicios/01-contar-vocales.txt entrega.c
./bin/simulacro -clave la-del-profe           # 28 alumnos ficticios rinden un examen de 1 minuto
```

`juez/` es el motor, `web/` la página, `pruebas/ataques/` lo que un alumno podría intentar.
La letra Atkinson Hyperlegible Next es del Braille Institute (licencia OFL, en `web/estatico`).
La letra Dosis (licencia OFL), la foto del lapacho y los logos vienen de la página del CTN. El personaje es el alumno de
Super Informática Bros.
