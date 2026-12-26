package web

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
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
	if nombre == "" || len(nombre) > 120 {
		return "", "", errors.New("el nombre está vacío o es demasiado largo")
	}
	base := usuario
	if base == "" {
		base = nombreDeUsuario(nombre)
	}
	clave := claveNueva()
	cifrada := cifrarClave(clave)
	var cursoID any
	if curso > 0 {
		cursoID = curso
	}
	for i := 1; i < 100; i++ {
		u := base
		if i > 1 {
			if usuario != "" {
				return "", "", fmt.Errorf("el usuario %s ya existe", usuario)
			}
			u = fmt.Sprint(base, i)
		}
		r, err := b.db.Exec("INSERT INTO usuarios (nombre, usuario, clave, profe, curso_id) VALUES (?,?,?,?,?) ON CONFLICT DO NOTHING", nombre, u, cifrada, profe, cursoID)
		if err != nil {
			return "", "", err
		}
		if n, _ := r.RowsAffected(); n == 1 {
			return u, clave, nil
		}
	}
	return "", "", fmt.Errorf("no encontré un usuario libre para %s", nombre)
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
		return s.pagina(w, "entrar", nil, map[string]any{"Usuario": usuario, "Error": error})
	}
	quien := usuario + " " + ip(r)
	if s.intentos.frenado(quien) {
		return mostrar(http.StatusTooManyRequests, "Hubo muchos intentos con ese usuario. Esperá 3 minutos o pedile al profe una clave nueva.")
	}
	var id int64
	guardada := claveFalsa // se compara igual, para no delatar qué usuarios existen
	s.base.db.QueryRow("SELECT id, clave FROM usuarios WHERE usuario = ? AND activo", usuario).Scan(&id, &guardada)
	if ok := claveCorrecta(strings.ToLower(strings.TrimSpace(r.FormValue("clave"))), guardada); !ok || id == 0 {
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
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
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
