package web

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
	"testing"

	"juez-ctn/juez"
)

const mayor = `#include <stdio.h>
int main() {
    int a, b;
    printf("Primer numero: ");
    scanf("%d", &a);
    printf("Segundo numero: ");
    scanf("%d", &b);
    printf("Mayor: %d\n", a > b ? a : b);
    return 0;
}`

// El profe pega enunciado y solución, revisa los casos que salen y recién ahí guarda.
func TestProponerCasosDesdeLaWeb(t *testing.T) {
	conImagen(t)
	t.Parallel()
	p := armar(t)
	profe := p.entrar("Gómez, Raúl", true, 0)
	f := url.Values{"titulo": {"El mayor"}, "enunciado": {"Leer dos números de 1 a 50 y mostrar el mayor."}, "lenguajes": {"c"},
		"solucion_lenguaje": {"c"}, "solucion": {mayor}}
	var antes, despues int
	p.base.db.QueryRow("SELECT count(*) FROM ejercicios").Scan(&antes)
	pagina := profe.quiere(200, "POST", "/profe/ejercicio/nuevo/proponer", f)
	_, casos, _ := strings.Cut(pagina, `name="casos"`)
	_, casos, _ = strings.Cut(casos, "=> 0'>")
	casos, _, _ = strings.Cut(casos, "</textarea>")
	casos = html.UnescapeString(casos)
	if !strings.Contains(casos, "datos: números 1..50") || !strings.Contains(casos, ": ") || !strings.Contains(casos, "\n* ") {
		t.Fatalf("propuso:\n%s", casos)
	}
	if !strings.Contains(pagina, "todavía no se guardó nada") || !strings.Contains(pagina, "int main() {") {
		t.Error("no avisa que falta revisar, o perdió la solución")
	}
	p.base.db.QueryRow("SELECT count(*) FROM ejercicios").Scan(&despues)
	if despues != antes {
		t.Error("guardó un ejercicio sin que el profe lo revisara")
	}
	f.Set("casos", casos)
	if pagina = profe.quiere(200, "POST", "/profe/ejercicio/nuevo", f); !strings.Contains(pagina, "Tu solución pasa todos los casos") {
		t.Error("la solución no pasa los casos que se propusieron")
	}

	f.Set("solucion", "int main() { return 0; }")
	f.Set("casos", "")
	if pagina = profe.quiere(200, "POST", "/profe/ejercicio/nuevo/proponer", f); !strings.Contains(pagina, `class="alerta"`) || !strings.Contains(pagina, "El mayor") {
		t.Error("no explica por qué no pudo, o perdió lo escrito")
	}
	p.entrar("Benítez, Ana", false, p.curso("1° A")).quiere(404, "POST", "/profe/ejercicio/nuevo/proponer", f)
}

// Un caso que vale más pesa más en la nota, y el alumno ve cuánto vale cada uno.
func TestPuntosPorCasoEnLaWeb(t *testing.T) {
	conImagen(t)
	t.Parallel()
	p := armar(t)
	curso := p.curso("1° A")
	profe, ana := p.entrar("Gómez, Raúl", true, 0), p.entrar("Benítez, Ana", false, curso)
	p.base.hacer("UPDATE ejercicios SET casos = ? WHERE id = 1", "\"aaa\" => 3\n\"hola\" => 2\n* vale 3: \"AEIOU\" => 5\nvale 0: repaso")
	practica, examen := p.tarea("practica", -10, 0, curso), p.tarea("examen", -10, 600, curso)
	pagina := ana.quiere(200, "GET", fmt.Sprintf("/tarea/%d/1", practica), nil)
	if !strings.Contains(pagina, "vale 2 puntos") || !strings.Contains(pagina, "que en total valen 6 puntos") {
		t.Error("el alumno no ve cuánto vale cada caso")
	}
	mandar := func(tarea int64, c string) *Entrega {
		n := ana.quiere(201, "POST", fmt.Sprintf("/tarea/%d/1/entregar", tarea), codigo(c))
		var id int64
		fmt.Sscan(n, &id)
		return p.esperar(id)
	}
	// Dos casos de cuatro, pero valen 2 de 5.
	solo := "int contarVocales(char t[]) { int n = 0; for (int i = 0; t[i]; i++) if (t[i] == 'a' || t[i] == 'o') n++; return n; }"
	e := mandar(practica, solo)
	if e.Pasados != 2 || e.Parte() != .4 || !e.Desparejo() {
		t.Fatalf("pasó %d y ganó %v", e.Pasados, e.Parte())
	}
	if r := ana.quiere(200, "GET", fmt.Sprint("/entrega/", e.ID), nil); !strings.Contains(r, "4 de 10 puntos") {
		t.Error("el informe no dice los puntos")
	}
	if r := ana.quiere(200, "GET", fmt.Sprint("/tarea/", practica), nil); !strings.Contains(r, "4 de 10 puntos") {
		t.Error("la tarea no dice los puntos")
	}
	if r := profe.quiere(200, "GET", fmt.Sprint("/profe/tarea/", practica), nil); !strings.Contains(r, "2 de 4, 4 puntos") {
		t.Error("el tablero no dice los puntos")
	}
	// En un examen no se puede saber por los puntos cómo fueron los ocultos.
	x := mandar(examen, solo)
	if r := ana.quiere(200, "GET", fmt.Sprint("/entrega/", x.ID), nil); strings.Contains(r, "de 10 puntos") || !strings.Contains(r, "2 casos ocultos ya se corrieron") {
		t.Error("el informe del examen cuenta de más")
	}
	// Vale la que ganó más puntos aunque pase menos casos.
	otra := mandar(practica, "int contarVocales(char t[]) { return t[0] == 'A' ? 5 : 0; }")
	if otra.Pasados != 1 || !otra.mejor(e) || e.mejor(otra) {
		t.Errorf("con %d caso ganó %v y no fue la mejor", otra.Pasados, otra.Parte())
	}
}

// El programa puede escribir un informe falso para contar con el número de línea cómo es el dato oculto.
func TestLineaFalsaEnUnCasoOculto(t *testing.T) {
	t.Parallel()
	r := juez.Resultado{Compila: true, Pasados: 0, Total: 3, Casos: []juez.ResultadoCaso{
		{Texto: "f(1)", Detalle: "se pasó del final del vector", Linea: 11},
		{Texto: "f(77)", Oculto: true, Detalle: "se pasó del final del vector", Linea: 77},
		{Texto: "f(88)", Oculto: true, Detalle: "no encontré la función f", Linea: 5, Fija: true}}}
	crudo, _ := json.Marshal(r)
	e := &Entrega{Estado: "lista", Codigo: strings.Repeat("int a;\n", 100), Crudo: string(crudo)}
	alumno := (&Servidor{}).informe(&Usuario{}, &Tarea{Tipo: "practica"}, e)
	if alumno.Lineas != "11,5" || alumno.Casos[1].Linea != 0 || alumno.Casos[1].Detalle == "" {
		t.Errorf("al alumno se le marcan las líneas %q", alumno.Lineas)
	}
	if profe := (&Servidor{}).informe(&Usuario{Profe: true}, &Tarea{Tipo: "practica"}, e); profe.Lineas != "11,77,5" {
		t.Errorf("al profe se le marcan las líneas %q", profe.Lineas)
	}
}
