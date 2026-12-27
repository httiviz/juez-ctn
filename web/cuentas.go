package web

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const vueltas = 210_000

func cifrarClave(clave string) string {
	sal := make([]byte, 16)
	rand.Read(sal)
	return cifrarCon(clave, sal, vueltas)
}

func cifrarCon(clave string, sal []byte, n int) string {
	h, err := pbkdf2.Key(sha256.New, clave, sal, n, 32)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%d$%s$%s", n, base64.RawStdEncoding.EncodeToString(sal), base64.RawStdEncoding.EncodeToString(h))
}

func claveCorrecta(clave, guardada string) bool {
	p := strings.Split(guardada, "$")
	if len(p) != 3 {
		return false
	}
	n, _ := strconv.Atoi(p[0])
	sal, err := base64.RawStdEncoding.DecodeString(p[1])
	if err != nil || n < 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cifrarCon(clave, sal, n)), []byte(guardada)) == 1
}

// coincide acepta la clave como se escribió y también en minúsculas y sin espacios alrededor, que es
// como son las que da el juez. El tiempo que tarda depende solo de lo escrito, no de la cuenta.
func coincide(clave, guardada string) bool {
	if len(clave) > maxClave {
		return false
	}
	comoVino := claveCorrecta(clave, guardada)
	if facil := strings.ToLower(strings.TrimSpace(clave)); facil != clave {
		return claveCorrecta(facil, guardada) || comoVino
	}
	return comoVino
}

const maxClave = 200

// claveDebil dice qué le falta a una clave elegida por una persona, o nada si sirve.
func claveDebil(clave string, u *Usuario) string {
	minimo := 8
	if u.Profe {
		minimo = 12
	}
	facil := llano(clave)
	distintas := map[rune]bool{}
	for _, c := range facil {
		distintas[c] = true
	}
	switch {
	case len([]rune(clave)) < minimo:
		return fmt.Sprintf("Tiene que tener %d letras o más. Tres palabras que no tengan que ver entre sí son fáciles de recordar.", minimo)
	case len(clave) > maxClave:
		return "Es demasiado larga."
	case strings.TrimSpace(clave) != clave:
		return "No puede empezar ni terminar con un espacio."
	case !strings.ContainsFunc(facil, func(c rune) bool { return c >= 'a' && c <= 'z' }):
		return "Con números solos se adivina rápido. Sumale letras."
	case len(distintas) < 5:
		return "Repite siempre las mismas letras."
	}
	for _, x := range append(strings.FieldsFunc(llano(u.Nombre+" "+u.Usuario), func(c rune) bool { return c < 'a' || c > 'z' }),
		"contrasena", "password", "qwerty", "asdf", "12345", "informatica", "colegio") {
		if len(x) >= 4 && strings.Contains(facil, x) {
			return "Tiene algo muy fácil de adivinar: «" + x + "»."
		}
	}
	return ""
}

func llano(t string) string { return quitaAcentos.Replace(strings.ToLower(t)) }

func (s *Servidor) cuenta(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	return s.pagina(w, "cuenta", u, map[string]any{"Hecho": r.URL.Query().Get("hecho") != ""})
}

// cambiarClave pide la actual, para que nadie le cambie la clave a quien dejó la sesión abierta, y
// cierra las demás sesiones: si alguien la sabía, queda afuera.
func (s *Servidor) cambiarClave(w http.ResponseWriter, r *http.Request, u *Usuario) error {
	mostrar := func(codigo int, error string) error {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(codigo)
		return s.pagina(w, "cuenta", u, map[string]any{"Error": error})
	}
	quien := u.Usuario + " " + ip(r)
	if s.intentos.frenado(quien) {
		return mostrar(http.StatusTooManyRequests, "Hubo muchos intentos. Esperá 3 minutos.")
	}
	var guardada string
	if err := s.base.db.QueryRow("SELECT clave FROM usuarios WHERE id = ?", u.ID).Scan(&guardada); err != nil {
		return err
	}
	if !coincide(r.FormValue("actual"), guardada) {
		s.intentos.fallo(quien)
		return mostrar(http.StatusForbidden, "La clave actual no es esa.")
	}
	nueva := r.FormValue("nueva")
	if nueva != r.FormValue("otra") {
		return mostrar(http.StatusBadRequest, "Las dos veces tenés que escribir la misma clave nueva.")
	}
	if x := claveDebil(nueva, u); x != "" {
		return mostrar(http.StatusBadRequest, x)
	}
	if coincide(nueva, guardada) {
		return mostrar(http.StatusBadRequest, "Es la misma que ya tenías.")
	}
	esta := ""
	if c, err := r.Cookie(galleta); err == nil {
		esta = huella(c.Value)
	}
	if err := s.base.junto(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE usuarios SET clave = ? WHERE id = ?", cifrarClave(nueva), u.ID); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM sesiones WHERE usuario_id = ? AND ficha <> ?", u.ID, esta)
		return err
	}); err != nil {
		return err
	}
	http.Redirect(w, r, "/cuenta?hecho=1", http.StatusSeeOther)
	return nil
}

// ClaveNuevaParaProfe es para el profe que perdió la suya: se pide desde la terminal del servidor.
func (b *Base) ClaveNuevaParaProfe(usuario string) (string, error) {
	var id int64
	if b.db.QueryRow("SELECT id FROM usuarios WHERE usuario = ? AND profe", strings.ToLower(usuario)).Scan(&id) != nil {
		return "", fmt.Errorf("no hay ningún profe con el usuario %s", usuario)
	}
	clave := claveNueva()
	return clave, b.junto(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE usuarios SET clave = ? WHERE id = ?", cifrarClave(clave), id); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM sesiones WHERE usuario_id = ?", id)
		return err
	})
}

// Palabras cortas, sin acentos ni ñ, fáciles de dictar en un aula.
var palabras = strings.Fields(`agua ala alma arco arena arpa aula avion balsa banco barco barro bote bravo brisa buho cable
cacao cafe caja calle campo canto capa carta casa cedro cerro chipa cielo cinco circo clave cobre cocina coco copa coral corcho
corona cruz cubo dado delta diez disco dulce duna eco enero faro feria fibra ficha fila flauta flor foca fogon foro fruta fuego
gato globo gota grano grillo grupo guia hielo hilo hoja hongo hora horno isla jarra jazmin jugo julio junco karai kilo lago lapiz
lata leche lento letra libro lima linea lino lluvia lobo loma loro luna lunes malla mango mapa marco mate mayo menta mesa metal
miel mina molino monte motor muro nave nido nieve nube nueve ocho oro oso palma pan papel pared pasto pato pera perla piano pico
piedra pila pinza piso plato playa plaza pluma polen poncho pozo prado puente puma punto queso radio rama raton red reloj remo
rio roble roca rojo ronda rosa rueda sabia sal salto selva silla sol sopa surco tabla taza techo tela tejo tigre timbre tinta
tiza tomate torre trigo tren tucan tunel turno vaca valle vapor vela verde viento vino yate yerba yeso zorro`)

func alAzar(n int) int {
	i, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return int(i.Int64())
}

// claveNueva da algo como "mate-luna-tren-47": unos 30 bits, y se bloquea tras varios intentos.
func claveNueva() string {
	return fmt.Sprintf("%s-%s-%s-%d", palabras[alAzar(len(palabras))], palabras[alAzar(len(palabras))], palabras[alAzar(len(palabras))], 10+alAzar(90))
}

var (
	quitaAcentos = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", "ã", "a", "ẽ", "e", "ĩ", "i", "õ", "o", "ũ", "u", "ỹ", "y")
	noLetras     = regexp.MustCompile(`[^a-z ]+`)
)

// nombreDeUsuario convierte "Benítez Ñandú, Ana María" en "ana.benitez".
func nombreDeUsuario(nombre string) string {
	apellido, pila, hayComa := strings.Cut(nombre, ",")
	if !hayComa {
		pila, apellido, _ = strings.Cut(strings.TrimSpace(nombre), " ")
	}
	primera := func(s string) string {
		p := strings.Fields(noLetras.ReplaceAllString(quitaAcentos.Replace(strings.ToLower(s)), ""))
		if len(p) == 0 {
			return ""
		}
		return p[0]
	}
	u := strings.Trim(primera(pila)+"."+primera(apellido), ".")
	if u == "" {
		u = "alumno"
	}
	return u
}

// CrearUsuario devuelve el usuario y la clave generados. usuario puede venir vacío.
func (b *Base) CrearUsuario(nombre, usuario string, profe bool, curso int64) (string, string, error) {
	nombre = strings.Join(strings.Fields(nombre), " ")
	if nombre == "" || utf8.RuneCountInString(nombre) > maxNombre {
		return "", "", errors.New("el nombre está vacío o es demasiado largo")
	}
	clave := claveNueva()
	cifrada := cifrarClave(clave)
	err := b.junto(func(tx *sql.Tx) (err error) {
		usuario, err = agregarUsuario(tx, nombre, usuario, cifrada, profe, curso)
		return err
	})
	if err != nil {
		return "", "", err
	}
	return usuario, clave, nil
}

const maxNombre = 120

// agregarUsuario devuelve el usuario que quedó. La clave ya viene cifrada: cifrarla tarda, y mientras
// dura una transacción nadie más puede usar la base.
func agregarUsuario(tx *sql.Tx, nombre, usuario, cifrada string, profe bool, curso int64) (string, error) {
	base := usuario
	if base == "" {
		base = nombreDeUsuario(nombre)
	}
	var cursoID any
	if curso > 0 {
		cursoID = curso
	}
	for i := 1; i < 100; i++ {
		u := base
		if i > 1 {
			if usuario != "" {
				return "", fmt.Errorf("el usuario %s ya existe", usuario)
			}
			u = fmt.Sprint(base, i)
		}
		r, err := tx.Exec("INSERT INTO usuarios (nombre, usuario, clave, profe, curso_id) VALUES (?,?,?,?,?) ON CONFLICT DO NOTHING", nombre, u, cifrada, profe, cursoID)
		if err != nil {
			return "", err
		}
		if n, _ := r.RowsAffected(); n == 1 {
			return u, nil
		}
	}
	return "", fmt.Errorf("no encontré un usuario libre para %s", nombre)
}

// HayProfe dice si ya se creó la primera cuenta.
func (b *Base) HayProfe() bool {
	var n int
	b.db.QueryRow("SELECT count(*) FROM usuarios WHERE profe").Scan(&n)
	return n > 0
}

// ---- sesiones ----

const (
	galleta     = "juez"
	duraSesion  = 14 * time.Hour
	maxFallos   = 8
	esperaFallo = 3 * time.Minute
)

func huella(ficha string) string {
	h := sha256.Sum256([]byte(ficha))
	return hex.EncodeToString(h[:])
}

// intentos frena a quien prueba claves. Cuenta por usuario y máquina juntos: solo por usuario,
// cualquiera podría bloquear a un compañero escribiendo claves malas; solo por máquina, un
// laboratorio que sale por una sola dirección se bloquearía entero.
type intentos struct {
	mu     sync.Mutex
	fallos map[string][]time.Time
}

func (i *intentos) frenado(usuario string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	var recientes []time.Time
	for _, t := range i.fallos[usuario] {
		if time.Since(t) < esperaFallo {
			recientes = append(recientes, t)
		}
	}
	if len(recientes) == 0 {
		delete(i.fallos, usuario)
	} else {
		i.fallos[usuario] = recientes
	}
	return len(recientes) >= maxFallos
}

func (i *intentos) olvidar(usuario string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	maps.DeleteFunc(i.fallos, func(k string, _ []time.Time) bool { return strings.HasPrefix(k, usuario+" ") })
}

func (i *intentos) fallo(usuario string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if len(i.fallos) > 5000 { // que nombres inventados no llenen la memoria
		clear(i.fallos)
	}
	i.fallos[usuario] = append(i.fallos[usuario], time.Now())
}

var claveFalsa = cifrarClave("no existe")

func (s *Servidor) entrar(w http.ResponseWriter, r *http.Request) error {
	usuario := strings.ToLower(strings.TrimSpace(r.FormValue("usuario")))
	if len(usuario) > 80 {
		usuario = usuario[:80]
	}
	mostrar := func(codigo int, error string) error {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(codigo)
		return s.pagina(w, "entrar", nil, map[string]any{"Usuario": usuario, "Error": error, "Volver": destino(r.FormValue("volver"))})
	}
	quien := usuario + " " + ip(r)
	if s.intentos.frenado(quien) {
		return mostrar(http.StatusTooManyRequests, "Hubo muchos intentos con ese usuario. Esperá 3 minutos o pedile al profe una clave nueva.")
	}
	var id int64
	guardada := claveFalsa // se compara igual, para no delatar qué usuarios existen
	s.base.db.QueryRow("SELECT id, clave FROM usuarios WHERE usuario = ? AND activo", usuario).Scan(&id, &guardada)
	if ok := coincide(r.FormValue("clave"), guardada); !ok || id == 0 {
		s.intentos.fallo(quien)
		return mostrar(http.StatusUnauthorized, "El usuario o la clave no coinciden.")
	}
	ficha := make([]byte, 32)
	rand.Read(ficha)
	valor := hex.EncodeToString(ficha)
	if _, err := s.base.hacer("DELETE FROM sesiones WHERE vence < ?", ahora()); err != nil {
		return err
	}
	if _, err := s.base.hacer("INSERT INTO sesiones VALUES (?,?,?)", huella(valor), id, time.Now().Add(duraSesion).UnixMilli()); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: galleta, Value: valor, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", MaxAge: int(duraSesion.Seconds())})
	http.Redirect(w, r, destino(r.FormValue("volver")), http.StatusSeeOther)
	return nil
}

// destino es la página que se quería ver antes de entrar, y solo si es de este sitio.
func destino(ruta string) string {
	if len(ruta) < 2 || len(ruta) > 300 || ruta[0] != '/' || ruta[1] == '/' || strings.ContainsFunc(ruta, func(c rune) bool { return c == '\\' || c <= ' ' }) {
		return "/"
	}
	return ruta
}

func (s *Servidor) salir(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(galleta); err == nil {
		s.base.hacer("DELETE FROM sesiones WHERE ficha = ?", huella(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: galleta, Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
}

func (s *Servidor) quien(r *http.Request) (*Usuario, error) {
	c, err := r.Cookie(galleta)
	if err != nil {
		return nil, nil
	}
	return una(s.base, (*Usuario).campos, verUsuarios+`JOIN sesiones s ON s.usuario_id = u.id
	  WHERE s.ficha = ? AND s.vence > ? AND u.activo`, huella(c.Value), ahora())
}
