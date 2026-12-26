package web

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"juez-ctn/juez"
)

func TestResumenPorTema(t *testing.T) {
	t.Parallel()
	p := armar(t)
	curso, otro := p.curso("1° A"), p.curso("1° B")
	raul := p.entrar("Gómez, Raúl", true, 0)
	p.base.hacer("UPDATE ejercicios SET temas = 'cadenas, contadores' WHERE id = 1")
	p.base.hacer("UPDATE ejercicios SET temas = 'cadenas, vectores' WHERE id = 2")
	dani := p.entrar("Duarte, Dani", false, curso)
	ana, beto, caro, leo := p.entrar("Benítez, Ana", false, curso), p.entrar("Díaz, Beto", false, curso), p.entrar("Cáceres, Caro", false, curso), p.entrar("Leiva, Leo", false, otro)
	practica, examen, abierto := p.tarea("practica", -100, 0, curso, otro), p.tarea("examen", -100, -10, curso), p.tarea("examen", -100, 600, curso)
	p.base.hacer("UPDATE tareas SET recogida = 1 WHERE id = ?", examen)
	poner := func(c *cliente, tarea int64, ejercicio, pasados int, detalle string) {
		r := juez.Resultado{Compila: detalle != "", Pasados: pasados, Total: 4}
		if !r.Compila {
			r.Errores = []juez.Aviso{{Texto: "te falta un punto y coma"}}
		}
		for i := range 4 {
			r.Casos = append(r.Casos, juez.ResultadoCaso{Texto: fmt.Sprint("caso ", i), Nota: map[bool]string{true: "el texto vacío"}[i == 3], Paso: i < pasados, Detalle: detalle})
		}
		b, _ := json.Marshal(r)
		if _, err := p.base.hacer("INSERT INTO entregas (usuario_id,tarea_id,ejercicio_id,lenguaje,codigo,hora,estado,resultado,pasados,total) VALUES (?,?,?,'c','x',1,'lista',?,?,4)", c.id, tarea, ejercicio, string(b), pasados); err != nil {
			t.Fatal(err)
		}
	}
	const seFue = "usás una posición que no existe en el vector"
	poner(ana, practica, 1, 1, seFue) // tiene una mejor: no cuenta
	poner(ana, practica, 1, 4, "x")
	poner(ana, practica, 2, 1, seFue)
	poner(ana, examen, 1, 4, "x") // rindió y dejó en blanco el 2: vale cero
	poner(beto, practica, 1, 3, seFue)
	poner(beto, practica, 2, 0, "")
	poner(ana, abierto, 2, 0, seFue) // el examen no terminó
	poner(dani, practica, 1, 3, "x")
	poner(leo, practica, 2, 0, seFue)

	ruta := fmt.Sprintf("/profe/curso/%d/", curso)
	s := raul.quiere(200, "GET", ruta+"resumen", nil)
	limpia := strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(s, " ")), " ")
	for _, x := range []string{
		"vectores Les cuesta a 2 de 2 6 %",    // Ana (25+0)/2, Beto 0
		"cadenas Les cuesta a 2 de 3 56 %",    // Ana (100+25+100+0)/4 = 56, Beto (75+0)/2 = 38, Dani 75
		"contadores Les va bien a los 3 83 %", // Ana 100, Beto 75, Dani 75
		"el texto vacío 2 alumnos, en Contar vocales",
		"Benítez, Ana 56 13 56 100",
		"Cáceres, Caro Díaz, Beto 38 0 38 75", // Caro no entregó nada
	} {
		if !strings.Contains(limpia, x) {
			t.Errorf("no dice %q en:\n%s", x, limpia)
		}
	}
	if strings.Contains(s, "Leiva") || strings.Index(limpia, "vectores Les") > strings.Index(limpia, "contadores Les") {
		t.Error("mezcla cursos, o no empieza por lo que más cuesta")
	}
	s = raul.quiere(200, "GET", fmt.Sprint(ruta, "alumno/", ana.id), nil)
	for _, x := range []string{"Junta el 56 % de los puntos. Le cuesta: vectores y cadenas. Le va muy bien en: contadores.", seFue + ` <span class="nota">en 2 ejercicios`, "no lo entregó"} {
		if !strings.Contains(s, x) {
			t.Errorf("el resumen de Ana no dice %q", x)
		}
	}
	raul.quiere(200, "GET", fmt.Sprint(ruta, "alumno/", caro.id), nil)
	raul.quiere(404, "GET", fmt.Sprint(ruta, "alumno/", leo.id), nil)
	p.aparte("Vera, Sara", true, 0).quiere(404, "GET", ruta+"resumen", nil)
	ana.quiere(404, "GET", ruta+"resumen", nil)
}
