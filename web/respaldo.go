package web

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

const (
	respaldosGuardados = 30
	cadaCuantoRespaldo = 24 * time.Hour
)

var reRespaldo = regexp.MustCompile(`^juez-\d{4}-\d\d-\d\d-\d{6}(-[a-z-]+)?\.db$`)

// Respaldar deja una copia completa y coherente aunque haya un examen en curso.
func (b *Base) Respaldar(destino string) error {
	if _, err := os.Lstat(destino); err == nil {
		return fmt.Errorf("%s ya existe: elegí otro nombre", destino)
	}
	// Se escribe con otro nombre y se revisa: una copia a medias no puede parecer una buena.
	parcial := destino + ".parcial"
	os.Remove(parcial)
	defer os.Remove(parcial)
	f, err := os.OpenFile(parcial, os.O_CREATE|os.O_EXCL, 0o600) // tiene los nombres y las notas de los alumnos
	if err != nil {
		return err
	}
	f.Close()
	if _, err := b.db.Exec("VACUUM INTO ?", parcial); err != nil {
		return err
	}
	if err := revisarCopia(parcial); err != nil {
		return err
	}
	return os.Rename(parcial, destino)
}

func revisarCopia(ruta string) error {
	db, err := sql.Open("sqlite", ruta)
	if err != nil {
		return err
	}
	defer db.Close()
	var dice string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&dice); err != nil || dice != "ok" {
		return fmt.Errorf("la copia salió mal: %s", cmp.Or(dice, fmt.Sprint(err)))
	}
	return nil
}

// RespaldarAhora guarda una copia con la fecha en el nombre y borra las más viejas que hizo antes.
func (b *Base) RespaldarAhora(motivo string) (string, error) {
	if err := os.MkdirAll(b.Carpeta, 0o700); err != nil {
		return "", err
	}
	if motivo != "" {
		motivo = "-" + motivo
	}
	var ruta string
	for hora := time.Now(); ; hora = hora.Add(time.Second) { // dos en el mismo segundo no se pisan
		ruta = filepath.Join(b.Carpeta, "juez-"+hora.Format("2006-01-02-150405")+motivo+".db")
		if _, err := os.Lstat(ruta); errors.Is(err, fs.ErrNotExist) {
			break
		}
	}
	if err := b.Respaldar(ruta); err != nil {
		return "", err
	}
	if rs := b.respaldos(); len(rs) > respaldosGuardados {
		for _, r := range rs[:len(rs)-respaldosGuardados] {
			os.Remove(filepath.Join(b.Carpeta, r))
		}
	}
	return ruta, nil
}

// respaldos son los que hizo el juez, del más viejo al más nuevo. Lo demás que haya en la carpeta no es suyo.
func (b *Base) respaldos() []string {
	ds, _ := os.ReadDir(b.Carpeta)
	var r []string
	for _, d := range ds {
		if d.Type().IsRegular() && reRespaldo.MatchString(d.Name()) {
			r = append(r, d.Name())
		}
	}
	slices.Sort(r) // la fecha va primero en el nombre
	return r
}

// ultimoRespaldo es la hora del último, o cero si no hay.
func (b *Base) ultimoRespaldo() time.Time {
	rs := b.respaldos()
	if len(rs) == 0 {
		return time.Time{}
	}
	t, _ := time.ParseInLocation("2006-01-02-150405", rs[len(rs)-1][len("juez-"):][:17], time.Local)
	return t
}

// CuidarBase respalda una vez por día y cada vez que se junta un examen. No mientras alguien rinde.
func (s *Servidor) CuidarBase() {
	for ; ; time.Sleep(time.Minute) {
		s.respaldarSiToca()
	}
}

func (s *Servidor) respaldarSiToca() {
	junto := s.recienJuntado.Load()
	if hace := time.Since(s.base.ultimoRespaldo()); !junto && hace >= 0 && hace < cadaCuantoRespaldo {
		return
	}
	var ocupado bool
	err := s.base.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM entregas WHERE estado = 'cola')
	  OR EXISTS (SELECT 1 FROM tareas WHERE tipo <> 'practica' AND abre <= ?1 AND cierra > ?1)`, ahora()).Scan(&ocupado)
	if err != nil || ocupado {
		return
	}
	s.recienJuntado.Store(false)
	if _, err := s.base.RespaldarAhora(""); err != nil {
		log.Print("no se pudo hacer el respaldo automático: ", err)
		s.recienJuntado.Store(junto)
	}
}
