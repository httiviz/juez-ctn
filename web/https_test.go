package web

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHTTPS(t *testing.T) {
	t.Parallel()
	carpeta := filepath.Join(t.TempDir(), "https")
	c, huella, err := Certificados(carpeta)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"autoridad.llave", "sitio.llave"} {
		if i, err := os.Stat(filepath.Join(carpeta, n)); err != nil || i.Mode().Perm() != 0o600 {
			t.Errorf("%s la puede leer cualquiera: %v %v", n, i.Mode(), err)
		}
	}
	oido, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	donde := oido.Addr().String()
	cifradas, claras := Separar(oido)
	srv := &http.Server{TLSConfig: c, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "cifrado ", r.TLS != nil, r.Proto) })}
	go srv.ServeTLS(cifradas, "", "")
	go http.Serve(claras, http.HandlerFunc(AlCifrado))
	t.Cleanup(func() { srv.Close() })

	// La PC que tiene instalada la autoridad entra sin avisos, también si escribe la dirección sin https.
	pem, _ := os.ReadFile(filepath.Join(carpeta, archivoAutoridad))
	confia := x509.NewCertPool()
	confia.AppendCertsFromPEM(pem)
	cliente := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: confia}, ForceAttemptHTTP2: true}, Timeout: 5 * time.Second}
	callado, _ := net.Dial("tcp", donde) // alguien que se conecta y no dice nada no frena a los demás
	defer callado.Close()
	for _, url := range []string{"https://" + donde, "http://" + donde + "/tarea/1?x=2"} {
		r, err := cliente.Get(url)
		if err != nil {
			t.Fatal(url, err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if string(b) != "cifrado trueHTTP/2.0" || r.Request.URL.Scheme != "https" {
			t.Errorf("%s dio %q en %s", url, b, r.Request.URL)
		}
	}
	if r, err := cliente.Post("http://"+donde+"/entrar", "text/plain", nil); err != nil || r.StatusCode != http.StatusForbidden {
		t.Error("aceptó un formulario sin cifrar:", err)
	}
	if _, err := http.Get("https://" + donde); err == nil {
		t.Error("una PC que no tiene la autoridad no tendría que confiar")
	}

	// Al encender de nuevo es la misma autoridad y el mismo certificado: no hay que reinstalar nada.
	antes, _ := os.ReadFile(filepath.Join(carpeta, "sitio.crt"))
	_, otra, err := Certificados(carpeta)
	despues, _ := os.ReadFile(filepath.Join(carpeta, "sitio.crt"))
	if err != nil || otra != huella || string(antes) != string(despues) {
		t.Error("cambió el certificado sin motivo", err)
	}

	// Con otra dirección hace un certificado nuevo, que vale para la misma autoridad.
	a, err := leerPar(carpeta, archivoAutoridad, "autoridad.llave")
	if err != nil {
		t.Fatal(err)
	}
	e := &emisor{carpeta: carpeta, autoridad: a}
	ip := net.ParseIP("192.168.77.5")
	s, err := e.para(ip)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Leaf.Verify(x509.VerifyOptions{Roots: confia, DNSName: ip.String()}); err != nil {
		t.Error("no sirve para la dirección nueva:", err)
	}
	// Con la llave de la autoridad no se puede armar un certificado de otro sitio.
	falso, err := emitir(t.TempDir(), "x.crt", "x.llave", &x509.Certificate{SerialNumber: numeroAlAzar(), NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"banco.com.py"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := falso.Leaf.Verify(x509.VerifyOptions{Roots: confia, DNSName: "banco.com.py"}); err == nil {
		t.Error("la autoridad sirve para hacerse pasar por cualquier sitio")
	}
}
