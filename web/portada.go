package web

import (
	"embed"
	"encoding/json"
	"net/http"
	"path"
	"strings"

	"juez-ctn/juez"
)

// Las muestras de la portada son correcciones verdaderas: TestMuestras las vuelve a correr y
// avisa si el juez ya no contesta eso.
//
//go:embed muestras
var muestras embed.FS

type muestra struct {
	Nombre  string
	Codigo  []Renglon
	Informe *Informe
}

var nombresMuestras = map[string]string{
	"1-limite": "Falla un caso", "2-se-pasa": "Se pasa del vector", "3-no-compila": "No compila", "4-bien": "Está bien"}

func leerMuestras() ([]muestra, error) {
	archivos, err := muestras.ReadDir("muestras")
	if err != nil {
		return nil, err
	}
	var r []muestra
	for _, a := range archivos {
		base, ok := strings.CutSuffix(a.Name(), ".json")
		if !ok {
			continue
		}
		crudo, err := muestras.ReadFile(path.Join("muestras", a.Name()))
		if err != nil {
			return nil, err
		}
		codigo, err := muestras.ReadFile(path.Join("muestras", base+".c"))
		if err != nil {
			return nil, err
		}
		var res juez.Resultado
		if err := json.Unmarshal(crudo, &res); err != nil {
			return nil, err
		}
		e := &Entrega{Estado: "lista", Codigo: strings.TrimSpace(string(codigo)), Crudo: string(crudo)}
		inf := (&Servidor{}).informe(&Usuario{}, &Tarea{Tipo: "practica"}, e)
		malas := map[int]bool{}
		for _, a := range res.Errores {
			malas[a.Linea] = true
		}
		for _, c := range res.Casos {
			malas[c.Linea] = true
		}
		r = append(r, muestra{nombresMuestras[base], renglones(e.Codigo, malas), inf})
	}
	return r, nil
}

func (s *Servidor) portada(w http.ResponseWriter, r *http.Request) error {
	return s.pagina(w, "portada", nil, map[string]any{"Muestras": s.muestras})
}

func (s *Servidor) formularioEntrar(w http.ResponseWriter, r *http.Request) error {
	if u, err := s.quien(r); err != nil {
		return err
	} else if u != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return nil
	}
	return s.pagina(w, "entrar", nil, nil)
}
