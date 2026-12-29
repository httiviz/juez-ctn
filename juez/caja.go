package juez

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Imagen es la imagen de contenedor donde corre todo el código ajeno.
const Imagen = "localhost/juez-ctn:1"

// etiqueta permite encontrar los contenedores de este proceso.
var etiqueta = fmt.Sprintf("juez-ctn=%d", os.Getpid())

//go:embed capataz.py
var capataz string

// limites de un programa dentro de la caja.
type limites struct {
	CPU     int `json:"cpu"`     // segundos de procesador
	Reloj   int `json:"reloj"`   // segundos de reloj
	Archivo int `json:"archivo"` // bytes por archivo
	Tope    int `json:"tope"`    // bytes de salida
}

// Lugares del contenedor: ver main en capataz.py.
const (
	fuentes   = "/e/f/"
	programas = "/e/b/"
)

type pedido struct {
	Archivos map[string]string `json:"archivos,omitempty"` // carpeta/nombre: contenido
	Args     []string          `json:"args,omitempty"`
	Alumno   bool              `json:"alumno,omitempty"` // con el usuario del alumno; si no, con el que compila
	Vigila   bool              `json:"vigila,omitempty"` // la Entrada se da de a un renglón, cuando la pide
	Entrada  []byte            `json:"entrada,omitempty"`
	Datos    *[]byte           `json:"datos,omitempty"` // para el arnés, por un camino aparte
	Fugas    bool              `json:"fugas,omitempty"`
	Conserva bool              `json:"conserva,omitempty"` // no vaciar /tmp al terminar
	Tmp      map[string]string `json:"tmp,omitempty"`      // archivos que el programa encuentra al empezar
	Trae     []string          `json:"trae,omitempty"`     // archivos que tiene que dejar
	Entorno  map[string]string `json:"entorno,omitempty"`
	limites
}

type corrida struct {
	Listo   bool   `json:"listo"`
	Codigo  int    `json:"codigo"` // negativo: lo cortó una señal
	Motivo  string `json:"motivo"` // tiempo, memoria, salida, arranque o vacío
	Ms      int64  `json:"ms"`
	Cpu     int64  `json:"cpu"` // milisegundos de procesador: no dependen de cuán cargada esté la máquina
	Salida  []byte `json:"salida"`
	Errores []byte `json:"errores"`
	Canal   []byte `json:"canal"` // lo que contestó el arnés

	Lecturas []int `json:"lecturas"` // cuánto había mostrado al recibir cada renglón
	SinLeer  int   `json:"sin_leer"` // renglones que nunca pidió
	TrasFin  int   `json:"tras_fin"` // veces que pidió cuando ya no había

	Archivos map[string]string `json:"archivos"`
}

// caja es un contenedor descartable: sin red, sin permisos, sin carpetas de esta máquina,
// y con memoria y procesos contados. Se usa una por entrega.
type caja struct {
	nombre  string
	cmd     *exec.Cmd
	entra   io.WriteCloser
	sale    *bufio.Reader
	errores *tope
	cancela context.CancelFunc
	rota    bool
}

// errCajaRota avisa que el contenedor murió en medio de un pedido: lo tumbó la entrega.
var errCajaRota = errors.New("el contenedor se cortó")

func abrirCaja() (*caja, error) {
	b := &caja{nombre: "juez-" + azar(8), errores: &tope{max: 8 << 10}}
	ctx, cancela := context.WithTimeout(context.Background(), 5*time.Minute)
	b.cancela = cancela
	b.cmd = exec.CommandContext(ctx, "podman", "run", "--rm", "-i", "--name", b.nombre, "--label", etiqueta,
		"--pull=never", "--network=none", "--read-only", "--read-only-tmpfs=false",
		// Los permisos son del capataz, y solo valen adentro: los usa para que el que compila y el
		// alumno sean usuarios distintos. Los programas arrancan sin ninguno.
		"--cap-drop=all", "--cap-add=SETUID,SETGID,KILL,CHOWN", "--security-opt=no-new-privileges", "--user", "1000:1000",
		"--pids-limit=32", "--memory=512m", "--memory-swap=512m",
		// El tope de archivos abiertos lo pone capataz.py a cada programa: puesto acá, crun no arranca
		// cuando otros programas de esta PC tienen muchos en uso ("Too many references").
		"--ulimit", "core=0",
		"--tmpfs", "/tmp:rw,size=32m,mode=1777,nosuid,nodev",
		"--tmpfs", "/e:rw,size=96m,mode=1777,nosuid,nodev",
		"--log-driver=none", "--hostname", "juez",
		"--timeout", "240", // respaldo por si el juez se cae: podman lo mata igual
		Imagen, "python3", "-I", "-B", "-u", "-c", capataz)
	b.cmd.WaitDelay = 3 * time.Second
	b.cmd.Stderr = b.errores
	var err error
	if b.entra, err = b.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	salida, err := b.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	b.sale = bufio.NewReaderSize(salida, 64<<10)
	if err := b.cmd.Start(); err != nil {
		return nil, fmt.Errorf("no se pudo usar podman: %w", err)
	}
	r, err := b.leer(60 * time.Second)
	if err != nil || !r.Listo {
		b.matar()
		b.cerrar()
		return nil, fmt.Errorf("el contenedor no arrancó: %s (%v)", strings.TrimSpace(string(b.errores.bytes())), err)
	}
	return b, nil
}

// pedir corre un programa y espera el resultado.
func (b *caja) pedir(p pedido) (corrida, error) {
	if b.rota {
		return corrida{}, errCajaRota
	}
	linea, err := json.Marshal(p)
	if err != nil {
		return corrida{}, err
	}
	if _, err := b.entra.Write(append(linea, '\n')); err != nil {
		b.rota = true
		return corrida{}, errCajaRota
	}
	r, err := b.leer(time.Duration(p.Reloj+15) * time.Second)
	if err != nil {
		b.rota = true
		return corrida{}, errCajaRota
	}
	return r, nil
}

func (b *caja) leer(espera time.Duration) (corrida, error) {
	reloj := time.AfterFunc(espera, b.matar)
	defer reloj.Stop()
	var r corrida
	var linea []byte
	for {
		trozo, err := b.sale.ReadSlice('\n')
		linea = append(linea, trozo...)
		if len(linea) > 8<<20 { // los topes de capataz.py, en base64, suman algo más de 2 MB
			return r, errors.New("respuesta demasiado larga")
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return r, err
		}
		return r, json.Unmarshal(linea, &r)
	}
}

func (b *caja) matar() {
	exec.Command("podman", "kill", b.nombre).Run()
	b.cancela()
}

func (b *caja) cerrar() {
	b.entra.Close() // sin más pedidos, el proceso 1 termina y --rm borra el contenedor
	fin := time.AfterFunc(2*time.Second, b.matar)
	io.Copy(io.Discard, b.sale)
	b.cmd.Wait()
	fin.Stop()
	b.cancela()
}

// Preparar construye la imagen. Hace falta una sola vez, con internet.
func Preparar(containerfile string, avance io.Writer) error {
	cmd := exec.Command("podman", "build", "--pull=missing", "-t", Imagen, "-")
	cmd.Stdin = strings.NewReader(containerfile)
	cmd.Stdout, cmd.Stderr = avance, avance
	return cmd.Run()
}

// HayImagen dice si ya se corrió Preparar.
func HayImagen() bool {
	return exec.Command("podman", "image", "exists", Imagen).Run() == nil
}

// Responde dice si el juez puede trabajar ahora: si no, el problema es de la máquina y no de una entrega.
func Responde() error {
	b, err := abrirCaja()
	if err == nil {
		b.cerrar()
	}
	return err
}

// LimpiarHuerfanos borra los contenedores que dejó un juez que se cortó de golpe. Los de otro que
// sigue encendido en esta máquina no se tocan.
func LimpiarHuerfanos() (int, error) {
	ctx, listo := context.WithTimeout(context.Background(), 30*time.Second)
	defer listo()
	salida, err := exec.CommandContext(ctx, "podman", "ps", "-a", "--filter", "label=juez-ctn", "--format", `{{.ID}} {{.Label "juez-ctn"}}`).Output()
	if err != nil {
		return 0, fmt.Errorf("no se pudieron ver los contenedores: %w", err)
	}
	n := 0
	for l := range strings.Lines(string(salida)) {
		id, dueño, _ := strings.Cut(strings.TrimSpace(l), " ")
		pid, err := strconv.Atoi(dueño)
		if err != nil || pid <= 0 || !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			continue
		}
		if err := exec.CommandContext(ctx, "podman", "rm", "-f", "-t", "0", id).Run(); err != nil {
			return n, fmt.Errorf("no se pudo borrar el contenedor %s: %w", id, err)
		}
		n++
	}
	return n, nil
}

func azar(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// tope guarda los primeros max bytes y descarta el resto.
type tope struct {
	mu  sync.Mutex
	b   bytes.Buffer
	max int
}

func (t *tope) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b.Write(p[:min(len(p), t.max-t.b.Len())])
	return len(p), nil
}

func (t *tope) bytes() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return bytes.Clone(t.b.Bytes())
}
