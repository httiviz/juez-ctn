package web

import (
	"net/url"
	"strings"
	"testing"
)

func TestDireccionesQueNoExisten(t *testing.T) {
	p := armar(t)
	ana := p.entrar("Ana Uno", false, p.curso("1° A"))
	for _, x := range [][2]string{{"GET", "/nada"}, {"GET", "/estatico/"}, {"GET", "/estatico"}, {"DELETE", "/cuenta"}, {"GET", "/tarea/1/2/3"}, {"GET", "/profe/nada"}} {
		if s := ana.quiere(404, x[0], x[1], nil); !strings.Contains(s, "No se pudo") {
			t.Errorf("%s %s: falta la página de aviso: %.200s", x[0], x[1], s)
		}
	}
	if s := ana.quiere(200, "GET", "/estatico/juez.css", nil); !strings.Contains(s, "{") {
		t.Error("tiene que seguir dando los archivos")
	}
}

func TestPedidosRechazados(t *testing.T) {
	p := armar(t)
	ana := p.entrar("Ana Uno", false, p.curso("1° A"))
	if s := ana.quiere(403, "POST", "/cuenta", url.Values{"clave": {"x"}}, "Sec-Fetch-Site", "cross-site"); !strings.Contains(s, "desde otra página") {
		t.Errorf("de otra página: %.200s", s)
	}
	if s := ana.quiere(413, "POST", "/cuenta", url.Values{"clave": {strings.Repeat("x", 600<<10)}}); !strings.Contains(s, "demasiado largo") {
		t.Errorf("muy largo: %.200s", s)
	}
}
