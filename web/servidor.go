package web

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"juez-ctn/juez"
)

//go:embed plantillas/*.html
var archivosPlantillas embed.FS

//go:embed estatico
var estatico embed.FS

type Servidor struct {
	base     *Base
	cola     *cola
	intentos intentos
	paginas  *template.Template
	muestras []muestra

	proponiendo   sync.Mutex
	recienJuntado atomic.Bool // terminó un examen: toca respaldar

	mu     sync.Mutex
	vistos map[[2]int64]visto // última señal de cada alumno en cada examen
}

type visto struct {
	hora int64
	ip   string
}

func Nuevo(b *Base) (*Servidor, error) {
	s := &Servidor{base: b, vistos: map[[2]int64]visto{}}
	s.intentos.fallos = map[string][]time.Time{}
	var err error
	s.paginas, err = template.New("").Funcs(template.FuncMap{
		"hora":    func(ms int64) string { return time.UnixMilli(ms).Format("15:04") },
		"horaSeg": func(ms int64) string { return time.UnixMilli(ms).Format("15:04:05") },
		"fecha":   fecha,
		"marcado": func(f url.Values, campo string, n int64) bool {
			return slices.Contains(f[campo], strconv.FormatInt(n, 10))
		},
		"num":     num,
		"valor":   valor,
		"mostrar": juez.Mostrar,
		"mas":     func(a, b int) int { return a + b },
		"lineas":  func(t string) []string { return strings.Split(strings.TrimSpace(t), "\n") },
		"tiene":   strings.Contains,
		"ahora":   ahora,
		"dict":    dict,
		"bloques": bloques,
		"renglon": renglon,
		"lenguaje": func(l string) string {
			return map[string]string{"c": "C", "python": "Python", "respuesta": "Tu respuesta"}[l]
		},
	}).ParseFS(archivosPlantillas, "plantillas/*.html")
	if err != nil {
		return nil, err
	}
	if s.muestras, err = leerMuestras(); err != nil {
		return nil, err
	}
	s.cola = nuevaCola(b)
	if err := s.cola.empezar(); err != nil {
		return nil, err
	}
	go func() {
		for range time.Tick(2 * time.Second) {
			s.recoger()
		}
	}()
	return s, nil
}

type bloque struct {
	Codigo bool
	Texto  string
}

// bloques separa del enunciado lo que está entre renglones con ```, que es código.
func bloques(t string) []bloque {
	var r []bloque
	for i, x := range strings.Split("\n"+t+"\n", "\n```") {
		if x = strings.Trim(x, "\n"); strings.TrimSpace(x) != "" {
			r = append(r, bloque{i%2 == 1, x})
		}
	}
	return r
}

// renglon devuelve una línea del código, para mostrarla al lado del error.
func renglon(codigo string, n int) string {
	l := strings.Split(codigo, "\n")
	if n < 1 || n > len(l) {
		return ""
	}
	return strings.TrimSpace(l[n-1])
}

func dict(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func num(f float64) string {
	return strings.Replace(strconv.FormatFloat(centesimos(f), 'f', -1, 64), ".", ",", 1)
}

func centesimos(f float64) float64 { return math.Round(f*100) / 100 }

// valor dice cuánto vale un caso: en puntos dentro de una tarea, y si no comparado con los demás.
func valor(peso, cada float64) string {
	n := peso
	if cada > 0 {
		n *= cada
	}
	t := num(n)
	switch {
	case cada == 0:
		return t
	case t == "1":
		return "1 punto"
	}
	return t + " puntos"
}

var meses = strings.Fields("ene feb mar abr may jun jul ago set oct nov dic")

func fecha(ms int64) string {
	t, h := time.UnixMilli(ms), time.Now()
	switch t.Format("20060102") {
	case h.Format("20060102"):
		return "hoy a las " + t.Format("15:04")
	case h.AddDate(0, 0, 1).Format("20060102"):
		return "mañana a las " + t.Format("15:04")
	}
	return fmt.Sprintf("%d %s a las %s", t.Day(), meses[t.Month()-1], t.Format("15:04"))
}

// falla es un error que se le puede mostrar a la persona tal cual.
type falla struct {
	codigo int
	texto  string
}

func (f falla) Error() string { return f.texto }

var noExiste = falla{http.StatusNotFound, "Esa página no existe o no es para tu cuenta."}

func mal(formato string, args ...any) error {
	return falla{http.StatusBadRequest, fmt.Sprintf(formato, args...)}
}

type manejador func(http.ResponseWriter, *http.Request, *Usuario) error

// Manejador arma todas las rutas.
func (s *Servidor) Manejador() http.Handler {
	m := http.NewServeMux()
	archivos := http.FileServerFS(estatico)
	m.HandleFunc("GET /estatico/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") { // no muestra la lista de archivos
			s.perdido(w, r)
			return
		}
		archivos.ServeHTTP(w, r)
	})
	m.HandleFunc("/", s.perdido)
	m.HandleFunc("GET /salud", func(w http.ResponseWriter, r *http.Request) {
		if err := s.base.db.PingContext(r.Context()); err != nil {
			http.Error(w, "base", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	m.HandleFunc("GET /entrar", s.sinCuenta(s.formularioEntrar))
	m.HandleFunc("POST /entrar", s.sinCuenta(s.entrar))
	m.HandleFunc("POST /salir", s.sinCuenta(s.salir))

	m.HandleFunc("GET /{$}", s.con(false, s.inicio))
	m.HandleFunc("GET /tarea/{t}", s.con(false, s.verTarea))
	m.HandleFunc("GET /tarea/{t}/{e}", s.con(false, s.trabajar))
	m.HandleFunc("POST /tarea/{t}/{e}/borrador", s.con(false, s.guardar))
	m.HandleFunc("POST /tarea/{t}/{e}/entregar", s.con(false, s.entregar))
	m.HandleFunc("POST /tarea/{t}/senal", s.con(false, s.senal))
	m.HandleFunc("GET /entrega/{id}", s.con(false, s.verEntrega))
	m.HandleFunc("GET /tarea/{t}/tabla", s.con(false, s.tabla))

	m.HandleFunc("GET /cuenta", s.con(false, s.cuenta))
	m.HandleFunc("POST /cuenta", s.con(false, s.cambiarClave))

	m.HandleFunc("GET /profe/registro", s.con(true, s.registro))
	m.HandleFunc("POST /profe/curso/{id}/profes", s.con(true, s.cambiarSocios("curso")))
	m.HandleFunc("POST /profe/tarea/{id}/profes", s.con(true, s.cambiarSocios("tarea")))
	m.HandleFunc("GET /profe/cursos", s.con(true, s.cursos))
	m.HandleFunc("POST /profe/cursos", s.con(true, s.crearCurso))
	m.HandleFunc("GET /profe/curso/{c}", s.con(true, s.curso))
	m.HandleFunc("POST /profe/curso/{c}/alumnos", s.con(true, s.sumarAlumnos))
	m.HandleFunc("POST /profe/curso/{c}/clave", s.con(true, s.claveNuevaPara))
	m.HandleFunc("POST /profe/curso/{c}/quitar", s.con(true, s.quitarAlumno))
	m.HandleFunc("POST /profe/curso/{c}/nombre", s.con(true, s.corregirNombre))
	m.HandleFunc("GET /profe/curso/{c}/resumen", s.con(true, s.resumenCurso))
	m.HandleFunc("GET /profe/curso/{c}/alumno/{u}", s.con(true, s.resumenAlumno))
	m.HandleFunc("GET /profe/ejercicios", s.con(true, s.ejercicios))
	m.HandleFunc("GET /profe/ejercicio/{e}", s.con(true, s.editarEjercicio))
	m.HandleFunc("POST /profe/ejercicio/{e}", s.con(true, s.guardarEjercicio))
	m.HandleFunc("POST /profe/ejercicio/{e}/proponer", s.con(true, s.proponerCasos))
	m.HandleFunc("POST /profe/ejercicio/{e}/borrar", s.con(true, s.borrarEjercicio))
	m.HandleFunc("GET /profe/nueva", s.con(true, s.nuevaTarea))
	m.HandleFunc("POST /profe/nueva", s.con(true, s.crearTarea))
	m.HandleFunc("GET /profe/tarea/{t}", s.con(true, s.tablero))
	m.HandleFunc("POST /profe/tarea/{t}/reloj", s.con(true, s.reloj))
	m.HandleFunc("POST /profe/tarea/{t}/publicar", s.con(true, s.publicar))
	m.HandleFunc("POST /profe/tarea/{t}/cambiar", s.con(true, s.cambiarTarea))
	m.HandleFunc("POST /profe/tarea/{t}/recorregir", s.con(true, s.recorregir))
	m.HandleFunc("POST /profe/tarea/{t}/borrar", s.con(true, s.borrarTarea))
	m.HandleFunc("GET /profe/tarea/{t}/notas.csv", s.con(true, s.planilla))
	m.HandleFunc("GET /profe/tarea/{t}/parecidos", s.con(true, s.parecidos))
	m.HandleFunc("GET /profe/tarea/{t}/alumno/{u}", s.con(true, s.revisar))
	m.HandleFunc("POST /profe/tarea/{t}/alumno/{u}", s.con(true, s.ponerNota))
	m.HandleFunc("GET /profe/comparar/{a}/{b}", s.con(true, s.compararDos))

	// Rechaza los pedidos que otra página haga con la sesión de un alumno o un profe.
	proteccion := http.NewCrossOriginProtection()
	proteccion.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.error(w, r, nil, falla{http.StatusForbidden, "Ese pedido vino desde otra página, y por seguridad no se hizo. Entrá al juez y probá de nuevo."})
	}))
	return cabeceras(proteccion.Handler(m))
}

func cabeceras(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := w.Header()
		c.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/estatico/") {
			c.Set("Cache-Control", "no-cache")
			if e := path.Ext(r.URL.Path); e == ".woff2" || e == ".webp" || e == ".png" {
				c.Set("Cache-Control", "public, max-age=604800") // las letras y las fotos no cambian
			}
		} else {
			c.Set("Cache-Control", "no-store") // en un laboratorio la PC es compartida
		}
		r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
		h.ServeHTTP(w, r)
	})
}

// perdido contesta las direcciones que no existen.
func (s *Servidor) perdido(w http.ResponseWriter, r *http.Request) {
	u, _ := s.quien(r)
	s.error(w, r, u, noExiste)
}

// formulario lee lo que se mandó. Sin esto, uno que se pasa del tope llega como si estuviera vacío.
func formulario(r *http.Request) error {
	var grande *http.MaxBytesError
	if err := r.ParseForm(); errors.As(err, &grande) {
		return falla{http.StatusRequestEntityTooLarge, "Eso es demasiado largo: el tope es de 512 KB. Volvé atrás y acortalo."}
	} else if err != nil {
		return mal("El formulario llegó incompleto. Volvé atrás y mandalo de nuevo.")
	}
	return nil
}

func (s *Servidor) sinCuenta(f func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := formulario(r)
		if err == nil {
			err = f(w, r)
		}
		if err != nil {
			s.error(w, r, nil, err)
		}
	}
}

func (s *Servidor) con(profe bool, f manejador) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.quien(r)
		if err != nil {
			s.error(w, r, nil, err)
			return
		}
		if u == nil {
			if r.Method != http.MethodGet || r.Header.Get("X-Parte") != "" {
				s.error(w, r, nil, falla{http.StatusUnauthorized, "Tu sesión terminó. Volvé a entrar en otra pestaña."})
				return
			}
			if r.URL.Path == "/" {
				err = s.portada(w, r)
			} else {
				err = s.pagina(w, "entrar", nil, map[string]any{"Volver": destino(r.URL.RequestURI())})
			}
			if err != nil {
				s.error(w, r, nil, err)
			}
			return
		}
		if profe && !u.Profe {
			err = noExiste
		} else if err = formulario(r); err == nil {
			err = f(w, r, u)
		}
		if err != nil {
			s.error(w, r, u, err)
		}
	}
}

func (s *Servidor) error(w http.ResponseWriter, r *http.Request, u *Usuario, err error) {
	var f falla
	if !errors.As(err, &f) {
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		f = falla{http.StatusInternalServerError, "El servidor tuvo un problema. Lo que escribiste sigue guardado; probá de nuevo."}
	}
	if r.Header.Get("X-Parte") != "" {
		http.Error(w, f.texto, f.codigo)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(f.codigo)
	s.pagina(w, "error", u, map[string]any{"Texto": f.texto})
}

// pagina dibuja en memoria primero: si la plantilla falla, no sale una página cortada.
func (s *Servidor) pagina(w http.ResponseWriter, nombre string, u *Usuario, datos map[string]any) error {
	if datos == nil {
		datos = map[string]any{}
	}
	datos["Yo"] = u
	var b bytes.Buffer
	if err := s.paginas.ExecuteTemplate(&b, nombre, datos); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err := io.Copy(w, &b)
	return err
}

func id(r *http.Request, nombre string) int64 {
	n, _ := strconv.ParseInt(r.PathValue(nombre), 10, 64)
	return n
}

// texto lee un campo del formulario. max son letras, no bytes: una ñ cuenta como una.
func texto(r *http.Request, nombre string, max int) string {
	t := []rune(entero(r, nombre))
	return string(t[:min(len(t), max)])
}

// entero lee un campo sin cortarlo: es para lo que cambiaría de sentido si le falta el final.
func entero(r *http.Request, nombre string) string {
	return strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) && c != '\n' && c != '\t' {
			return -1
		}
		return c
	}, strings.ToValidUTF8(r.FormValue(nombre), "")))
}

// conTiempo le da más plazo a la respuesta de lo que prueba un programa muchas veces: con la cola
// llena puede pasar del minuto que tienen las demás.
func conTiempo(w http.ResponseWriter) {
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(6 * time.Minute))
}

func limpio(codigo string) string { return strings.Join(strings.Fields(codigo), " ") }
