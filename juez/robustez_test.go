package juez

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func casoDe(t *testing.T, casos string) *Caso {
	t.Helper()
	e, err := Fuente{Titulo: "x", Casos: casos}.Interpretar()
	if err != nil {
		t.Fatalf("%s: %v", casos, err)
	}
	return &e.Casos[0]
}

// La salida se lee fuera de la caja, sin límite de tiempo: una larga no puede trabar la corrección.
// Se combinan de a dos pedazos repetidos, que es como se arma una salida que tarda.
func TestSalidaLarga(t *testing.T) {
	pedazos := []string{"mayor ", "mayor de 1 ", "mayor (1 ", "mayor: ", "mayor: 1, ", "mayor de 1: ", "mayor\n", "1 ", "1: ", "1 1, ", "1,1", "a", "a b ", " ", "(", ")", "no ", "\n", "é", "-"}
	pedidos := []string{`5 => mayor|máximo|grande: 9`, `5 => mayor: si`, `5 => orden: [1, 1, 1]`, `5 => orden: sin orden [3, 2, 1]`, `5 => lista: ["a", "bcd"]`, `5 => 8`, `"abc" => "a b c"`}
	var casos []*Caso
	for _, x := range pedidos {
		casos = append(casos, casoDe(t, x))
	}
	const largo = 20_000
	for _, a := range pedazos {
		t.Run(a, func(t *testing.T) {
			t.Parallel()
			for _, b := range pedazos {
				for _, medio := range []string{"", "\n"} {
					salida := strings.Repeat(a, largo/2/len(a)) + medio + strings.Repeat(b, largo/2/len(b)) + ":"
					for i, c := range casos {
						inicio := time.Now()
						revisarPrograma(c, dialogo{pasos: []Paso{{Sale: salida}}})
						if d := time.Since(inicio); d > 3*time.Second { // tarda décimas; sin los topes, más de 5 segundos
							t.Errorf("%q, %q y %q con %s: tardó %v", a, medio, b, pedidos[i], d)
						}
					}
				}
			}
		})
	}
}

func TestMostrarTodosLosValores(t *testing.T) {
	var todos strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&todos, "mayor: %d\n", i)
	}
	bien := func(casos, salida string) bool {
		ps := revisarPrograma(casoDe(t, casos), dialogo{pasos: []Paso{{Sale: salida}}})
		for _, p := range ps {
			if !p.Paso {
				return false
			}
		}
		return len(ps) > 0
	}
	if bien(`5 => mayor: 9`, todos.String()) {
		t.Error("mostrar todos los números posibles no es resolver el ejercicio")
	}
	if !bien(`5 => mayor: 9`, todos.String()+"mayor: 9\n") {
		t.Error("vale lo último que muestra")
	}
	if !bien(`3, 4, 9, 2 => mayor: 9`, "mayor: 4\nmayor: 9\nmayor: 9\n") {
		t.Error("se puede ir mostrando el mayor de cada vuelta")
	}
}

func TestControlSinNombre(t *testing.T) {
	for _, casos := range []string{`"a" => !: 5`, `"a" => !: si`, `"a" => !: [1, 2]`} {
		if _, err := (Fuente{Titulo: "x", Casos: casos}).Interpretar(); err == nil || !strings.Contains(err.Error(), "falta el nombre") {
			t.Errorf("%s: %v", casos, err)
		}
	}
}

func TestDondeDifiereUnaMatriz(t *testing.T) {
	fila := func(v ...any) any { return v }
	n := func(x float64) any { return x }
	entro := []any{fila(n(0), n(0)), fila(n(0), n(0)), fila(n(0), n(0)), fila(n(0), n(0))}
	espera := []any{fila(n(1), n(2)), fila(n(3), n(4)), fila(n(5), n(6)), fila(n(7), n(8))}
	dio := []any{fila(n(1), n(2)), fila(n(3), n(4)), fila(n(5), n(9)), fila(n(7), n(8))}
	p := Parametro{Nombre: "m", Tipo: Matriz}
	const dice = "en m[2][1] tenía que haber 6 y hay 9"
	if s := p.dondeDifiere(espera, dio, entro); !strings.Contains(s, dice) { // Python la devuelve por filas
		t.Errorf("por filas: %q", s)
	}
	if s := p.dondeDifiere(aplanar(espera), aplanar(dio), entro); !strings.Contains(s, dice) { // C, de corrido
		t.Errorf("de corrido: %q", s)
	}
	if s := p.dondeDifiere([]any{}, []any{}, []any{}); s != "" {
		t.Errorf("vacía: %q", s)
	}
}
