// Juez CTN: corrige programas de alumnos en contenedores descartables.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"juez-ctn/juez"
	"juez-ctn/web"
)

//go:embed imagen/Containerfile
var containerfile string

//go:embed ejercicios/*.txt
var ejercicios embed.FS

// Las soluciones de prueba comprueban que los casos de cada ejercicio estén bien escritos.
//
//go:embed pruebas/entregas/*.c
var soluciones embed.FS

const ayuda = `Uso: juez <comando>

  preparar                              arma la imagen donde corre el código ajeno (una vez, con internet)
  profe "Nombre Apellido" usuario       crea la cuenta de un profe y muestra su clave
  clave usuario                         le da una clave nueva a un profe que perdió la suya
  pasar usuario otro                    le pasa a otro profe los cursos, tareas y ejercicios de uno
  servir [-puerto 8090] [-red]          enciende la página; con -red la ven las demás PC de la red
  respaldar archivo.db                  copia la base, también durante un examen
  corregir ejercicio.txt entrega...     corrige archivos .c o .py desde la terminal

Con -datos carpeta se elige dónde se guarda todo (por defecto, ./datos).

Con -red la página va cifrada, con un certificado que hace el juez. Otras opciones de servir:
  -certificado sitio.crt -llave sitio.key   usa un certificado de verdad
  -sin-cifrar                               no cifra: cualquiera en la red puede ver las claves
  -respaldos carpeta                        dónde van las copias diarias (por defecto, datos/respaldos)
`

func main() {
	log.SetFlags(log.Ltime)
	if len(os.Args) < 2 {
		fmt.Print(ayuda)
		return
	}
	f := flag.NewFlagSet("juez", flag.ExitOnError)
	f.Usage = func() { fmt.Print(ayuda) }
	datos := f.String("datos", "datos", "")
	puerto := f.Int("puerto", 8090, "")
	var o opciones
	f.BoolVar(&o.red, "red", false, "")
	f.BoolVar(&o.sinCifrar, "sin-cifrar", false, "")
	f.StringVar(&o.certificado, "certificado", "", "")
	f.StringVar(&o.llave, "llave", "", "")
	f.StringVar(&o.respaldos, "respaldos", "", "")
	f.Parse(os.Args[2:])

	var err error
	switch os.Args[1] {
	case "preparar":
		err = juez.Preparar(containerfile, os.Stdout)
	case "servir":
		if f.NArg() > 0 { // «servir red» no puede encender callado sin la red
			err = fmt.Errorf("no entiendo «%s»: las opciones llevan un guion, como -red", f.Arg(0))
			break
		}
		err = servir(*datos, *puerto, o)
	case "clave":
		err = con(*datos, func(b *web.Base) error {
			if f.NArg() != 1 {
				return errors.New("uso: juez clave usuario")
			}
			clave, err := b.ClaveNuevaParaProfe(f.Arg(0))
			if err == nil {
				fmt.Printf("Clave nueva: %s\n", clave)
			}
			return err
		})
	case "pasar":
		err = con(*datos, func(b *web.Base) error {
			if f.NArg() != 2 {
				return errors.New("uso: juez pasar usuario-que-se-va usuario-que-queda")
			}
			return b.PasarTodo(f.Arg(0), f.Arg(1))
		})
	case "profe":
		err = con(*datos, func(b *web.Base) error {
			if f.NArg() != 2 {
				return errors.New(`uso: juez profe "Nombre Apellido" usuario`)
			}
			u, clave, err := b.CrearUsuario(f.Arg(0), strings.ToLower(f.Arg(1)), true, 0)
			if err == nil {
				fmt.Printf("Usuario: %s\nClave:   %s\n", u, clave)
			}
			return err
		})
	case "respaldar":
		err = con(*datos, func(b *web.Base) error {
			if f.NArg() != 1 {
				return errors.New("uso: juez respaldar archivo.db")
			}
			return b.Respaldar(f.Arg(0))
		})
	case "corregir":
		if f.NArg() < 2 {
			err = errors.New("uso: juez corregir ejercicio.txt entrega.c")
		} else {
			err = corregir(f.Arg(0), f.Args()[1:])
		}
	default:
		fmt.Print(ayuda)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "juez:", err)
		os.Exit(1)
	}
}

func con(carpeta string, f func(*web.Base) error) error {
	if err := os.MkdirAll(carpeta, 0o700); err != nil {
		return err
	}
	b, err := web.Abrir(filepath.Join(carpeta, "juez.db"))
	if err != nil {
		return err
	}
	defer b.Cerrar()
	return f(b)
}

type opciones struct {
	red, sinCifrar                bool
	certificado, llave, respaldos string
}

// cifrado prepara el certificado. Sin configuración, la página va sin cifrar.
func (o opciones) cifrado(carpeta string) (c *tls.Config, aviso string, err error) {
	switch {
	case (o.certificado == "") != (o.llave == ""):
		return nil, "", errors.New("-certificado y -llave van juntos")
	case o.sinCifrar && o.certificado != "":
		return nil, "", errors.New("-sin-cifrar no va con -certificado")
	case o.certificado != "":
		par, err := tls.LoadX509KeyPair(o.certificado, o.llave)
		return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{par}}, "", err
	case o.sinCifrar && o.red:
		return nil, "OJO: sin cifrar, cualquiera en la red puede ver las claves de los alumnos.\n", nil
	case !o.red:
		return nil, "", nil // no sale de esta máquina
	}
	propios := filepath.Join(carpeta, "https")
	c, huella, err := web.Certificados(propios)
	return c, fmt.Sprintf("\nPara que el navegador no desconfíe, instalá una sola vez en cada PC el archivo\n  %s\nLlevalo en un pendrive. Su huella SHA-256 es\n  %s\n",
		filepath.Join(propios, "juez-ctn.crt"), huella), err
}

// sinRuido calla los avisos de cada navegador que todavía no tiene instalado el certificado.
type sinRuido struct{}

func (sinRuido) Write(b []byte) (int, error) {
	if !bytes.Contains(b, []byte("TLS handshake error")) {
		log.Print(strings.TrimSpace(string(b)))
	}
	return len(b), nil
}

func servir(carpeta string, puerto int, o opciones) error {
	if !juez.HayImagen() {
		return errors.New("falta la imagen de corrección: corré primero «juez preparar»")
	}
	if err := os.MkdirAll(carpeta, 0o700); err != nil {
		return err
	}
	// Antes de tocar nada: un segundo juez con los mismos datos corregiría todo dos veces.
	unico, err := web.Reservar(carpeta)
	if err != nil {
		return err
	}
	defer unico.Close()
	direccion := "127.0.0.1"
	if o.red {
		direccion = ""
	}
	oido, err := net.Listen("tcp", fmt.Sprintf("%s:%d", direccion, puerto))
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("el puerto %d ya lo usa otro programa: probá con -puerto %d", puerto, puerto+1)
	} else if err != nil {
		return err
	}
	defer oido.Close()
	return con(carpeta, func(b *web.Base) error {
		if o.respaldos != "" {
			b.Carpeta = o.respaldos
		}
		err := fs.WalkDir(ejercicios, ".", func(ruta string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			texto, _ := ejercicios.ReadFile(ruta)
			nombre := strings.TrimSuffix(filepath.Base(ruta), ".txt")
			solucion, err := soluciones.ReadFile("pruebas/entregas/" + nombre + ".c")
			if err != nil {
				solucion, _ = soluciones.ReadFile("pruebas/entregas/" + nombre + ".txt")
			}
			return b.ImportarEjercicio(filepath.Base(ruta), string(texto), string(solucion))
		})
		if err != nil {
			return err
		}
		if !b.HayProfe() {
			fmt.Println("Todavía no hay ningún profe. En otra terminal: juez profe \"Nombre Apellido\" usuario")
		}
		if n, err := juez.LimpiarHuerfanos(); err != nil {
			log.Print(err) // sobran, pero no impiden corregir
		} else if n > 0 {
			log.Printf("se borraron %d contenedores que había dejado un juez cortado de golpe", n)
		}
		s, err := web.Nuevo(b)
		if err != nil {
			return err
		}
		go s.CuidarBase()
		cifrado, aviso, err := o.cifrado(carpeta)
		if err != nil {
			return err
		}
		armar := func(h http.Handler) *http.Server {
			return &http.Server{Addr: fmt.Sprintf("%s:%d", direccion, puerto), Handler: h, TLSConfig: cifrado, ErrorLog: log.New(sinRuido{}, "", 0),
				ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
		}
		srv, protocolo := armar(s.Manejador()), "http"
		if cifrado != nil {
			protocolo = "https"
			var claras net.Listener
			oido, claras = web.Separar(oido)
			go armar(http.HandlerFunc(web.AlCifrado)).Serve(claras)
		}
		fmt.Printf("Juez encendido: %s://localhost:%d\n", protocolo, puerto)
		if o.red {
			ds, _ := net.InterfaceAddrs()
			for _, d := range ds {
				if n, ok := d.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
					fmt.Printf("Desde otra PC:  %s://%s:%d\n", protocolo, n.IP, puerto)
				}
			}
		}
		fmt.Print(aviso)
		fin, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer parar()
		apagado := make(chan struct{})
		go func() {
			defer close(apagado)
			<-fin.Done()
			ctx, listo := context.WithTimeout(context.Background(), 5*time.Second)
			defer listo()
			srv.Shutdown(ctx)
		}()
		if cifrado != nil {
			err = srv.ServeTLS(oido, "", "")
		} else {
			err = srv.Serve(oido)
		}
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		<-apagado // Serve vuelve enseguida: recién acá terminaron los pedidos, y se puede cerrar la base
		return nil
	})
}

func sangrar(s string) {
	if s != "" {
		fmt.Println("      " + s)
	}
}

func corregir(archivo string, entregas []string) error {
	texto, err := os.ReadFile(archivo)
	if err != nil {
		return err
	}
	fuente, err := juez.SepararFuente(string(texto))
	if err != nil {
		return err
	}
	e, err := fuente.Interpretar()
	if err != nil {
		return err
	}
	if !juez.HayImagen() {
		return errors.New("falta la imagen de corrección: corré primero «juez preparar»")
	}
	// Con los ejercicios que vienen incluidos ya se sabe la solución, y se puede hacer el repaso.
	if s, err := soluciones.ReadFile("pruebas/entregas/" + strings.TrimSuffix(filepath.Base(archivo), ".txt") + ".c"); err == nil {
		e.Solucion = juez.Entrega{Lenguaje: "c", Codigo: string(s)}
	}
	for _, a := range entregas {
		codigo, err := os.ReadFile(a)
		if err != nil {
			return err
		}
		lenguaje := map[string]string{".c": "c", ".py": "python", ".txt": "respuesta"}[filepath.Ext(a)]
		r, err := juez.Corregir(e, juez.Entrega{Lenguaje: lenguaje, Codigo: string(codigo)})
		if err != nil {
			return err
		}
		fmt.Printf("\n%s: %s\n", e.Titulo, filepath.Base(a))
		for _, x := range r.Errores {
			fmt.Printf("  ✘ línea %d: %s\n", x.Linea, x.Texto)
			sangrar(x.Ayuda)
		}
		for _, c := range r.Casos {
			signo, detalle := "✔", ""
			if !c.Paso {
				signo, detalle = "✘", ": "+c.Detalle
				if c.Linea > 0 {
					detalle = fmt.Sprintf(": línea %d, %s", c.Linea, c.Detalle)
				}
			}
			fmt.Printf("  %s %s%s\n", signo, c.Texto, detalle)
			if c.Paso {
				continue
			}
			for _, p := range c.Puntos {
				if !p.Paso {
					sangrar(fmt.Sprintf("%s: esperaba %s, mostraste %s. %s", p.Nombre, p.Espera, cmp.Or(p.Dio, "otra cosa"), p.Pista))
				}
			}
			sangrar(c.Pista)
			if c.Nota != "" {
				sangrar("Este caso prueba: " + c.Nota)
			}
		}
		fmt.Printf("  Resultado: %d de %d", r.Pasados, r.Total)
		if e.Desparejo() {
			fmt.Printf(", %.0f %% del puntaje", 100*r.Parte())
		}
		fmt.Println()
	}
	return nil
}
