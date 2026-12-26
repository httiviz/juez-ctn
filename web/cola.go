package web

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand/v2"
	"runtime"
	"sync"
	"time"

	"juez-ctn/juez"
)

// La cola vive en la base: una entrega se guarda antes de corregirse y, si el servidor se
// apaga en el medio, al volver a prender sigue por donde iba.
type cola struct {
	base    *Base
	timbre  chan struct{}
	mu      sync.Mutex
	enCurso map[int64]bool      // entregas que se están corrigiendo ahora
	espera  map[int64]time.Time // las que fallaron: hasta cuándo no se vuelven a probar

	// Las pruebas los cambian para simular fallas de la máquina.
	corrige  func(*juez.Ejercicio, juez.Entrega) (*juez.Resultado, error)
	responde func() error
	esperas  []time.Duration // después de cada falla; al quinto intento fallido se le avisa al profe
}

func nuevaCola(b *Base) *cola {
	return &cola{base: b, timbre: make(chan struct{}, 1), enCurso: map[int64]bool{}, espera: map[int64]time.Time{},
		corrige: juez.Corregir, responde: juez.Responde,
		esperas: []time.Duration{time.Second, 3 * time.Second, 8 * time.Second, 15 * time.Second}}
}

func (c *cola) empezar() error {
	if err := c.recuperar(); err != nil {
		return err
	}
	for range max(2, runtime.NumCPU()-2) {
		go c.trabajar()
	}
	return nil
}

// recuperar deja la cola sana al encender: vuelve a corregir lo que el juez no pudo la vez
// anterior y lo que quedó marcado como listo sin un resultado que se pueda leer.
func (c *cola) recuperar() error {
	n, err := c.base.cambiar(`UPDATE entregas SET estado = 'cola', intentos = 0
	  WHERE estado = 'falla' OR estado = 'cola' AND intentos > 0 OR estado = 'lista' AND NOT json_valid(resultado)`)
	if n > 0 {
		log.Printf("cola: %d entregas se vuelven a corregir", n)
	}
	return err
}

func (c *cola) avisar() {
	select {
	case c.timbre <- struct{}{}:
	default:
	}
}

func (c *cola) trabajar() {
	for {
		e := c.tomar()
		if e == nil {
			select {
			case <-c.timbre:
			case <-time.After(2 * time.Second):
			}
			continue
		}
		c.avisar() // puede haber más: que despierte otro
		espera := time.Duration(0)
		if err := c.corregir(e); err != nil {
			espera = c.reintentar(e, err)
		}
		c.mu.Lock()
		delete(c.enCurso, e.ID)
		if espera > 0 { // las demás no esperan: el turno pasa a la que sigue
			c.espera[e.ID] = time.Now().Add(espera)
			time.AfterFunc(espera+time.Millisecond, c.avisar)
		}
		c.mu.Unlock()
	}
}

func (c *cola) tomar() *Entrega {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, hasta := range c.espera {
		if time.Now().After(hasta) {
			delete(c.espera, id)
		}
	}
	es, err := filas(c.base, (*Entrega).campos, verEntregas+"WHERE estado = 'cola' ORDER BY id LIMIT ?", len(c.enCurso)+len(c.espera)+1)
	if err != nil {
		log.Print("cola: ", err)
		return nil
	}
	for i := range es {
		if _, espera := c.espera[es[i].ID]; !espera && !c.enCurso[es[i].ID] {
			c.enCurso[es[i].ID] = true
			return &es[i]
		}
	}
	return nil
}

// corregir devuelve un error solo si falló el juez, nunca por lo que haya hecho el alumno.
func (c *cola) corregir(e *Entrega) error {
	ej, err := c.base.ejercicio(e.EjercicioID)
	if err != nil {
		return err
	}
	if ej == nil {
		return fmt.Errorf("no existe el ejercicio %d", e.EjercicioID)
	}
	in, err := ej.Interpretar()
	if err != nil {
		return err
	}
	r, err := c.corrige(in, juez.Entrega{Lenguaje: e.Lenguaje, Codigo: e.Codigo})
	if err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = c.base.hacer("UPDATE entregas SET estado='lista', resultado=?, pasados=?, total=?, gano=?, peso=? WHERE id=?", string(b), r.Pasados, r.Total, r.Gano, r.Peso, e.ID)
	return err
}

// reintentar anota la falla y dice cuánto esperar. No se le pone cero a nadie por esto. Si el juez
// no puede ni abrir un contenedor, el problema es de la máquina: la entrega sigue esperando.
func (c *cola) reintentar(e *Entrega, falla error) time.Duration {
	var intentos int
	if err := c.base.db.QueryRow("SELECT intentos FROM entregas WHERE id = ?", e.ID).Scan(&intentos); err != nil {
		log.Print("cola: ", err)
	}
	log.Printf("entrega %d, intento %d: %v", e.ID, intentos+1, falla)
	ultimo := len(c.esperas)
	espera := c.esperas[min(intentos, ultimo-1)]
	espera += rand.N(espera/2 + 1) // para que no vuelvan todas juntas
	if intentos >= ultimo && c.responde() != nil {
		return espera
	}
	if _, err := c.base.hacer("UPDATE entregas SET intentos = intentos + 1, estado = CASE WHEN intentos >= ? THEN 'falla' ELSE 'cola' END WHERE id = ?", ultimo, e.ID); err != nil {
		log.Print("cola: ", err)
	}
	return espera
}

// delante cuenta cuántas entregas faltan antes que esta.
func (c *cola) delante(id int64) int {
	var n int
	c.base.db.QueryRow("SELECT count(*) FROM entregas WHERE estado='cola' AND id < ?", id).Scan(&n)
	return n
}

// recoger cierra los exámenes que terminaron: entrega sola la última versión guardada de
// cada alumno, para que nadie pierda su trabajo por no llegar a tocar el botón.
func (s *Servidor) recoger() {
	const gracia = 8 * 1000 // para que llegue el último guardado automático
	ts, err := filas(s.base, (*Tarea).campos, verTareas+"WHERE t.tipo <> 'practica' AND t.cierra > 0 AND t.cierra < ? AND NOT t.recogida", ahora()-gracia)
	if err != nil {
		log.Print("recoger: ", err)
		return
	}
	for _, t := range ts {
		if err := s.recogerTarea(&t); err != nil {
			log.Print("recoger: ", err)
		}
	}
}

func (s *Servidor) recogerTarea(t *Tarea) error {
	es, err := s.base.ejerciciosDe(t.ID)
	if err != nil {
		return err
	}
	plantillas := map[int64]map[string]bool{}
	for _, e := range es {
		plantillas[e.ID] = map[string]bool{limpio(e.Plantilla("c")): true, limpio(e.Plantilla("python")): true, "": true}
	}
	type pendiente struct {
		u, e             int64
		lenguaje, codigo string
	}
	ps, err := filas(s.base, func(p *pendiente) []any { return []any{&p.u, &p.e, &p.lenguaje, &p.codigo} }, `
	  SELECT b.usuario_id, b.ejercicio_id, b.lenguaje, b.codigo FROM borradores b WHERE b.tarea_id = ? AND NOT EXISTS (
	    SELECT 1 FROM entregas e WHERE e.usuario_id=b.usuario_id AND e.tarea_id=b.tarea_id AND e.ejercicio_id=b.ejercicio_id AND e.codigo=b.codigo)`, t.ID)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if plantillas[p.e][limpio(p.codigo)] {
			continue // no escribió nada
		}
		if _, err := s.base.hacer("INSERT INTO entregas (usuario_id, tarea_id, ejercicio_id, lenguaje, codigo, hora, automatica) VALUES (?,?,?,?,?,?,1)",
			p.u, t.ID, p.e, p.lenguaje, p.codigo, t.Cierra); err != nil {
			return err
		}
	}
	_, err = s.base.hacer("UPDATE tareas SET recogida = 1 WHERE id = ?", t.ID)
	s.recienJuntado.Store(true)
	s.cola.avisar()
	return err
}
