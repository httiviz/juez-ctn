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

### Que el navegador no desconfíe

Con `-red` la página va cifrada, con un certificado que hace el propio juez. Hasta que cada PC lo conozca, el
navegador muestra una advertencia. Se arregla una sola vez por PC: llevá `datos/https/juez-ctn.crt` en un pendrive y,
como administrador, instalalo.

```
certutil -addstore -f Root juez-ctn.crt                                      # Windows (no probado todavía)
certutil -d sql:$HOME/.pki/nssdb -A -t "C,," -n juez -i juez-ctn.crt         # Linux con Chrome o Brave
```

En Firefox también se puede importar desde Ajustes, Certificados. Ese archivo se puede repartir; los que terminan en
`.llave`, nunca. El certificado solo vale para direcciones de una red interna: no sirve para imitar otras páginas.
Si tenés un certificado de verdad, usá `-certificado` y `-llave`. Con `-sin-cifrar`, cualquiera en la red puede ver las claves.

## Tomar un examen

1. **Cursos:** creá el curso, pegá la lista (un alumno por renglón, o copiada de una planilla) e imprimí la hoja de claves.
   Quien ya estaba no se repite. Si quitaste a alguien por error, sumalo con el mismo nombre y recupera su cuenta y sus entregas.
2. **Ejercicios:** usá los que vienen (básicos y 11 sacados de exámenes, pruebas y guías reales) o cargá uno. Pegá el enunciado y tu solución y tocá **Proponer casos**: salen de
   correr tu programa, así que revisá que cada resultado sea lo que pide el enunciado. No se guarda nada hasta que vos lo guardes.
3. **Nueva tarea, Examen:** elegí curso, ejercicios, puntos y duración.
4. Durante el examen, el tablero muestra quién está conectado, qué entregó y si salió de la pestaña.
5. Al terminar, se entrega sola la última versión guardada de cada uno.
6. Revisá, corregí a mano lo que haga falta y tocá **Publicar las notas**. Si después sumás minutos, las notas se ocultan
   hasta que las publiques otra vez.

En **Más opciones** de la tarea se cambian el título y cuánto vale cada ejercicio, también con entregas hechas.

En **Cursos**, «Qué les cuesta» dice en qué temas falla el curso, a quiénes y en qué casos. Los temas se escriben en
cada ejercicio, separados por comas.

Hacé antes una práctica corta con el mismo curso, así se prueban las claves y las máquinas.

## Varios profes

Cada profe ve solo sus cursos y sus tareas. Desde la página del curso o de la tarea se suma a otro. Los ejercicios que
vienen con el juez los ven todos y no se modifican: al cambiar uno queda una copia propia, que puede reemplazar al
original en tus tareas. Los tuyos se comparten solo si marcás la casilla, y quien los usa se lleva una copia. Se pueden borrar mientras no estén en una tarea.

**Registro** dice quién cambió cada nota, clave, horario o caso, y cuándo. La página no lo puede borrar, pero quien
tenga acceso a la máquina del servidor sí puede tocar los archivos.

Cada uno cambia su clave tocando su nombre, arriba a la derecha. A un alumno que la perdió se la da su profe. Para un
profe se hace en el servidor: `./bin/juez clave usuario`. Si un profe se va, `./bin/juez pasar usuario otro` le da a
otro todo lo suyo.

## Lo que el juez no hace

- No impide usar el celular, otra PC ni una IA. Para un examen: laboratorio sin internet y un profe presente.
- No es infalible. Además de los casos cargados inventa datos y compara con tu solución (el «repaso»), pero un
  error que solo aparece con un dato rarísimo puede pasar. Al revisar una entrega ves las líneas que ninguna
  prueba hizo correr: ahí se esconden esos errores.
- No corrige preguntas de explicar o justificar. En las de «qué muestra este programa» compara la respuesta.
- En los programas que piden datos y muestran resultados, busca cada resultado por su nombre. Si el alumno
  no lo nombra o usa una palabra rara, puede rechazarlo: por eso el enunciado tiene que decir qué nombre usar.
- No califica estilo: cuenta lo que valen los casos que pasan. Un código casi bien puede dar 0 y hay que mirarlo.
- Si falla un caso, el repaso no se corre y cuenta como mal: se pierden los dos. Con `vale 0: repaso` deja de sumar.
- Los casos propuestos salen de la solución del profe. Si la solución está mal, los casos también.
- «Buscar parecidos» solo ordena pares para mirar. No prueba que haya copia.
- No está pensado para abrirlo a internet: es para la red del laboratorio.

## Respaldo

Todo está en `datos/juez.db`. El juez guarda solo una copia por día, y otra cuando termina cada examen, en
`datos/respaldos`. Quedan las últimas 30. Están en el mismo disco: con `servir -respaldos carpeta` van a otro, y si no,
llevá una a un pendrive cada tanto. Esto hace una a mano, incluso durante un examen:

```sh
./bin/juez respaldar copia-2026-12-25.db
```

Para volver a una copia: apagá el juez, borrá `datos/juez.db-wal` y `datos/juez.db-shm`, y poné la copia
como `datos/juez.db`.

## Escribir un ejercicio

La página de cada ejercicio trae la guía completa del formato. Los de `ejercicios/` sirven de ejemplo.
Esos son públicos, con sus casos ocultos y sus soluciones: para una nota, escribí los tuyos en el editor.

```
* "" => 0                                     oculto para el alumno
vale 3: 100 => 5                              vale como tres casos comunes (también * vale 3: …)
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
vale 2: repaso                                          cuánto vale el repaso; con 0 se corre y no suma
modo: estricto                                          sin conio.h, windows.h ni fflush(stdin)
modo: rapido                                            sin controles de memoria, para programas pesados
controla: fugas                                         hay que liberar toda la memoria pedida
```

**El repaso.** Si el ejercicio tiene una solución que pasa todos los casos, el juez inventa cientos de datos
parecidos a los tuyos, los corre en tu solución y en la entrega, y compara. Mira también los números, letras y
textos que aparecen en el código del alumno, para dar justo con esas condiciones. Vale como un caso más. Si el
enunciado pone límites, escribilos en `datos:`: si no, el juez los deduce de tus casos.

**Si falla el juez** y no la entrega, se reintenta solo hasta 5 veces, esperando cada vez más. A nadie se le pone
cero por eso. Si la máquina no puede abrir contenedores, las entregas esperan sin gastar intentos. Lo que quede sin corregir
se vuelve a probar al encender. Con los mismos datos se puede encender un solo juez a la vez.

Al encender el juez, los archivos nuevos de `ejercicios/` entran solos a una base que ya existe. Los modificados, no, salvo los temas si faltaban.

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
