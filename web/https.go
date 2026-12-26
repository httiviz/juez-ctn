package web

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// En la red de un colegio no hay un nombre de internet para pedir un certificado, así que el juez
// arma el suyo: una autoridad propia, que se instala una vez en cada PC del laboratorio, y con ella
// el certificado del sitio, que se renueva solo cuando vence o cambia la dirección.

const (
	archivoAutoridad = "juez-ctn.crt" // el que se instala en las PC
	duraSitio        = 390 * 24 * time.Hour
)

// Certificados devuelve la configuración para cifrar y la huella de la autoridad.
func Certificados(carpeta string) (*tls.Config, string, error) {
	if err := os.MkdirAll(carpeta, 0o700); err != nil {
		return nil, "", err
	}
	a, err := leerPar(carpeta, archivoAutoridad, "autoridad.llave")
	if errors.Is(err, fs.ErrNotExist) {
		if a, err = crearAutoridad(carpeta); err != nil {
			return nil, "", err
		}
	} else if err != nil {
		return nil, "", fmt.Errorf("no se puede leer el certificado de %s: %w", carpeta, err)
	}
	if time.Until(a.Leaf.NotAfter) < duraSitio {
		return nil, "", fmt.Errorf("el certificado %s vence el %s: borralo junto con autoridad.llave, encendé de nuevo e instalá el nuevo en las PC",
			filepath.Join(carpeta, archivoAutoridad), a.Leaf.NotAfter.Format("2/1/2006"))
	}
	e := &emisor{carpeta: carpeta, autoridad: a}
	if s, err := leerPar(carpeta, "sitio.crt", "sitio.llave"); err == nil && s.Leaf.CheckSignatureFrom(a.Leaf) == nil {
		e.sitio = s
	}
	if _, err := e.para(nil); err != nil {
		return nil, "", err
	}
	h := sha256.Sum256(a.Leaf.Raw)
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if d, ok := h.Conn.LocalAddr().(*net.TCPAddr); ok {
			return e.para(d.IP)
		}
		return e.para(nil)
	}}, fmt.Sprintf("% X", h[:]), nil
}

type emisor struct {
	mu               sync.Mutex
	carpeta          string
	autoridad, sitio *tls.Certificate
}

// para da un certificado que sirve para esa dirección. Si la red le cambió la IP a la máquina, hace otro.
func (e *emisor) para(ip net.IP) (*tls.Certificate, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s := e.sitio; s != nil && time.Until(s.Leaf.NotAfter) > 30*24*time.Hour && (ip == nil || s.Leaf.VerifyHostname(ip.String()) == nil || !privada(ip)) {
		return s, nil
	}
	s, err := e.crearSitio(ip)
	if err != nil {
		return nil, err
	}
	e.sitio = s
	return s, nil
}

func privada(ip net.IP) bool { return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() }

func numeroAlAzar() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		panic(err)
	}
	return n.Add(n, big.NewInt(1))
}

// crearAutoridad hace una que solo vale para direcciones de una red interna y para el nombre de esta
// máquina: aunque alguien se robe su llave, no puede hacerse pasar por un banco ante las PC que la tienen.
func crearAutoridad(carpeta string) (*tls.Certificate, error) {
	var redes []*net.IPNet
	for _, r := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "169.254.0.0/16", "fc00::/7", "fe80::/10", "::1/128"} {
		_, n, _ := net.ParseCIDR(r)
		redes = append(redes, n)
	}
	t := &x509.Certificate{
		SerialNumber: numeroAlAzar(), Subject: pkix.Name{CommonName: "Juez de código (" + nombreMaquina() + ")", Organization: []string{"Juez de código"}},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(10, 0, 0),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign,
		PermittedDNSDomainsCritical: true, PermittedDNSDomains: nombres(), PermittedIPRanges: redes,
	}
	return emitir(carpeta, archivoAutoridad, "autoridad.llave", t, nil)
}

func (e *emisor) crearSitio(ip net.IP) (*tls.Certificate, error) {
	ips := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	if ds, err := net.InterfaceAddrs(); err == nil {
		for _, d := range ds {
			if n, ok := d.(*net.IPNet); ok && privada(n.IP) && !n.IP.IsLoopback() {
				ips = append(ips, n.IP)
			}
		}
	}
	if ip != nil && privada(ip) {
		ips = append(ips, ip)
	}
	t := &x509.Certificate{
		SerialNumber: numeroAlAzar(), Subject: pkix.Name{CommonName: nombreMaquina()},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(duraSitio),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true,
		// Los nombres que acepta la autoridad: si a la máquina le cambian el nombre, el de antes sigue.
		DNSNames: e.autoridad.Leaf.PermittedDNSDomains, IPAddresses: ips,
	}
	return emitir(e.carpeta, "sitio.crt", "sitio.llave", t, e.autoridad)
}

func nombreMaquina() string {
	n, _ := os.Hostname()
	n = strings.ToLower(strings.Map(func(c rune) rune {
		if c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			return c
		}
		return -1
	}, strings.SplitN(n, ".", 2)[0]))
	if n = strings.Trim(n, "-"); n == "" {
		return "juez"
	}
	return n
}

func nombres() []string {
	n := nombreMaquina()
	if n == "localhost" {
		return []string{n}
	}
	return []string{"localhost", n, n + ".local"}
}

// emitir firma con la autoridad, o consigo mismo si es la autoridad, y guarda el par.
func emitir(carpeta, crt, llave string, t *x509.Certificate, a *tls.Certificate) (*tls.Certificate, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	padre, firma := t, any(k)
	if a != nil {
		padre, firma = a.Leaf, a.PrivateKey
	}
	der, err := x509.CreateCertificate(rand.Reader, t, padre, &k.PublicKey, firma)
	if err != nil {
		return nil, err
	}
	kd, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, err
	}
	if err := escribir(filepath.Join(carpeta, llave), "PRIVATE KEY", kd, 0o600); err != nil {
		return nil, err
	}
	if err := escribir(filepath.Join(carpeta, crt), "CERTIFICATE", der, 0o644); err != nil {
		return nil, err
	}
	return leerPar(carpeta, crt, llave)
}

func escribir(ruta, tipo string, der []byte, permiso os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(ruta), ".nuevo-*") // nace con permiso 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = errors.Join(pem.Encode(f, &pem.Block{Type: tipo, Bytes: der}), f.Chmod(permiso), f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), ruta)
}

func leerPar(carpeta, crt, llave string) (*tls.Certificate, error) {
	c, err := tls.LoadX509KeyPair(filepath.Join(carpeta, crt), filepath.Join(carpeta, llave))
	if err != nil {
		return nil, err
	}
	if c.Leaf == nil {
		if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err != nil {
			return nil, err
		}
	}
	return &c, nil
}

// ---- un solo puerto para http y https ----

// Separar mira el primer byte de cada conexión: las cifradas empiezan con 0x16. Así, quien escribe la
// dirección sin https llega igual, porque la otra puerta solo sabe mandarlo a la cifrada.
func Separar(oido net.Listener) (cifradas, claras net.Listener) {
	c := &puerta{Listener: oido, sale: make(chan net.Conn), fin: make(chan struct{})}
	d := &puerta{Listener: oido, sale: make(chan net.Conn), fin: c.fin, una: &c.unaVez}
	c.una = &c.unaVez
	go func() {
		for {
			x, err := oido.Accept()
			if errors.Is(err, net.ErrClosed) {
				c.Close()
				return
			}
			if err != nil {
				time.Sleep(50 * time.Millisecond) // sin lugar para más conexiones: se libera solo
				continue
			}
			go func() {
				b := bufio.NewReaderSize(x, 1)
				x.SetReadDeadline(time.Now().Add(10 * time.Second))
				primero, err := b.Peek(1)
				if err != nil {
					x.Close()
					return
				}
				x.SetReadDeadline(time.Time{})
				a := d
				if primero[0] == 0x16 {
					a = c
				}
				select {
				case a.sale <- &espiada{x, b}:
				case <-c.fin:
					x.Close()
				}
			}()
		}
	}()
	return c, d
}

type puerta struct {
	net.Listener
	sale   chan net.Conn
	fin    chan struct{}
	unaVez sync.Once
	una    *sync.Once
}

func (p *puerta) Accept() (net.Conn, error) {
	select {
	case c := <-p.sale:
		return c, nil
	case <-p.fin:
		return nil, net.ErrClosed
	}
}

func (p *puerta) Close() error {
	p.una.Do(func() { close(p.fin) })
	return p.Listener.Close()
}

type espiada struct {
	net.Conn
	b *bufio.Reader
}

func (e *espiada) Read(p []byte) (int, error) { return e.b.Read(p) }

// AlCifrado manda a la misma dirección, pero con https.
func AlCifrado(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Entrá con https: así la clave viaja cifrada.", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	// 307 no guarda nada en el navegador: si mañana se enciende sin cifrar, sigue andando.
	http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
}
