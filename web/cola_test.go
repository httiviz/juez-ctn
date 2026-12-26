package web

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"juez-ctn/juez"
)

// colaDePrueba no usa contenedores: el que corrige lo pone cada prueba.
func colaDePrueba(t *testing.T, entregas int) *cola {
	t.Helper()
	b, err := Abrir(filepath.Join(t.TempDir(), "juez.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.ImportarEjercicio("a.txt", "titulo: A\nlenguajes: c\nfuncion: int f(int a)\n\nx\n\ncasos:\n1 => 2\n", ""); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"INSERT INTO usuarios (id, nombre, usuario, clave) VALUES (1,'A','a','')", "INSERT INTO tareas (id, titulo, tipo, abre) VALUES (1,'T','practica',0)"} {
		if _, err := b.hacer(s); err != nil {
			t.Fatal(err)
		}
	}
	for i := range entregas {
		if _, err := b.hacer("INSERT INTO entregas (usuario_id, tarea_id, ejercicio_id, lenguaje, codigo, hora) VALUES (1,1,1,'c',?,0)", fmt.Sprint(i+1)); err != nil {
			t.Fatal(err)
		}
	}
	c := nuevaCola(b)
	ms := time.Millisecond
	c.esperas, c.responde = []time.Duration{ms, 3 * ms, 8 * ms, 15 * ms}, func() error { return nil }
	return c
}

func (c *cola) estados(t *testing.T) map[string]int {
	r := map[string]int{}
	es, err := filas(c.base, (*Entrega).campos, verEntregas)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		r[e.Estado]++
	}
	return r
}

func hasta(t *testing.T, que string, listo func() bool) {
	t.Helper()
	for fin := time.Now().Add(20 * time.Second); !listo(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(fin) {
			t.Fatal("nunca pasó: ", que)
		}
	}
}

var bien = &juez.Resultado{Compila: true, Pasados: 1, Total: 1, Casos: []juez.ResultadoCaso{{Paso: true}}}

func TestColaReintenta(t *testing.T) {
	t.Parallel()
	c := colaDePrueba(t, 20)
	var mu sync.Mutex
	veces := map[string]int{}
	c.corrige = func(_ *juez.Ejercicio, e juez.Entrega) (*juez.Resultado, error) {
		mu.Lock()
		defer mu.Unlock()
		if veces[e.Codigo]++; e.Codigo == "7" || veces[e.Codigo] < 4 { // la 7 no anda nunca; las demás, a la cuarta
			return nil, errors.New("falla de prueba")
		}
		return bien, nil
	}
	if err := c.empezar(); err != nil {
		t.Fatal(err)
	}
	hasta(t, "terminar todas", func() bool { return c.estados(t)["cola"] == 0 })
	if e := c.estados(t); e["lista"] != 19 || e["falla"] != 1 {
		t.Error(e)
	}
	mu.Lock()
	defer mu.Unlock()
	for codigo, n := range veces {
		if quiere := map[bool]int{true: 5, false: 4}[codigo == "7"]; n != quiere {
			t.Errorf("la %s se probó %d veces, no %d", codigo, n, quiere)
		}
	}
}

// Si la máquina no puede abrir contenedores, ninguna entrega se da por perdida.
func TestColaEsperaALaMaquina(t *testing.T) {
	t.Parallel()
	c := colaDePrueba(t, 6)
	var mu sync.Mutex
	rota, veces := errors.New("podman no responde"), 0
	c.responde = func() error { mu.Lock(); defer mu.Unlock(); return rota }
	c.corrige = func(*juez.Ejercicio, juez.Entrega) (*juez.Resultado, error) {
		mu.Lock()
		defer mu.Unlock()
		veces++
		if rota != nil {
			return nil, rota
		}
		return bien, nil
	}
	if err := c.empezar(); err != nil {
		t.Fatal(err)
	}
	hasta(t, "probar muchas veces", func() bool { mu.Lock(); defer mu.Unlock(); return veces > 60 })
	if e := c.estados(t); e["cola"] != 6 {
		t.Error("perdió entregas:", e)
	}
	mu.Lock()
	rota = nil
	mu.Unlock()
	hasta(t, "corregir todas", func() bool { return c.estados(t)["lista"] == 6 })
}

func TestColaSeRecupera(t *testing.T) {
	t.Parallel()
	c := colaDePrueba(t, 5)
	c.base.hacer("UPDATE entregas SET estado='falla', intentos=5 WHERE id=1")
	c.base.hacer("UPDATE entregas SET estado='lista' WHERE id=2")                            // sin resultado
	c.base.hacer(`UPDATE entregas SET estado='lista', resultado='{"compila":tr' WHERE id=3`) // cortado
	c.base.hacer(`UPDATE entregas SET estado='lista', resultado='{"compila":true}', total=9 WHERE id=4`)
	c.base.hacer("UPDATE entregas SET intentos=4 WHERE id=5")
	if err := c.recuperar(); err != nil {
		t.Fatal(err)
	}
	es, _ := filas(c.base, (*Entrega).campos, verEntregas+"ORDER BY id")
	for i, quiere := range []string{"cola", "cola", "cola", "lista", "cola"} {
		if es[i].Estado != quiere {
			t.Errorf("la %d quedó en %s, no en %s", i+1, es[i].Estado, quiere)
		}
	}
	var n int
	if c.base.db.QueryRow("SELECT sum(intentos) FROM entregas").Scan(&n); n != 0 {
		t.Error("no se olvidó de los intentos viejos:", n)
	}
	if es[3].Total != 9 {
		t.Error("tocó una que estaba bien")
	}
}
