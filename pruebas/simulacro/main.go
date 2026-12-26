// Simulacro: alumnos ficticios que rinden un examen de verdad contra un servidor encendido.
//
//	go run ./pruebas/simulacro -clave la-del-profe
//
// Cada código tiene anotado cuántos casos debe pasar: además de medir tiempos, comprueba
// que las notas salgan bien con todo el curso entregando a la vez.
package main

import (
	"flag"
	"fmt"
	"html"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var nombres = strings.Split(`Acosta, Lucía|Aguilera, Matías|Alonso, Camila|Barrios, Diego|Benítez, Sofía|Cabrera, Joaquín|Cáceres, Valentina|Colmán, Bruno|Duarte, Martina|Escobar, Tobías|Ferreira, Paula|Franco, Nicolás|Galeano, Julieta|Giménez, Santiago|González, Micaela|Insfrán, Rodrigo|Jara, Antonella|Leiva, Thiago|López, Abril|Martínez, Gael|Medina, Renata|Núñez, Ezequiel|Ortiz, Milagros|Paredes, Álvaro|Ramírez, Jazmín|Rojas, Emanuel|Silva, Agustina|Villalba, Leandro`, "|")

type variante struct {
	codigo string
	pasa   int // -1: no compila
}

const mainVacio = "\nint main() { return 0; }\n"

// Un ejercicio por entrada: título, total de casos (con el repaso) y soluciones buenas, regulares y malas.
var banco = []struct {
	titulo    string
	total     int
	variantes []variante
}{
	{"Contar vocales", 7, []variante{
		{"#include <stdio.h>\n#include <string.h>\n#include <ctype.h>\n\nint contarVocales(char texto[]) {\n    int total = 0;\n    for (int i = 0; i < strlen(texto); i++) {\n        char c = tolower(texto[i]);\n        if (c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u') {\n            total++;\n        }\n    }\n    return total;\n}\n" + mainVacio, 7},
		{"#include <string.h>\n\nint contarVocales(char texto[]) {\n    char vocales[] = \"aeiouAEIOU\";\n    int n = 0, i, j;\n    for (i = 0; texto[i] != '\\0'; i++)\n        for (j = 0; j < 10; j++)\n            if (texto[i] == vocales[j]) n = n + 1;\n    return n;\n}\n" + mainVacio, 7},
		{"int contarVocales(char texto[]) {\n    int cant = 0, i = 0;\n    while (texto[i] != 0) {\n        switch (texto[i]) {\n            case 'a': case 'e': case 'i': case 'o': case 'u': cant++;\n        }\n        i++;\n    }\n    return cant;\n}\n" + mainVacio, 5},
		{"int contarVocales(char texto[]) {\n    int i = 0, n = 0;\n    while (texto[i] != '\\0') {\n        if (texto[i] == 'a') n++;\n    }\n    return n;\n}\n" + mainVacio, 0},
		{"int contarVocales(char texto[]) {\n    int n = 0\n    return n;\n}\n", -1},
	}},
	{"Invertir una cadena", 6, []variante{
		{"#include <string.h>\n\nvoid invertir(char texto[]) {\n    int inicio = 0, fin = strlen(texto) - 1;\n    while (inicio < fin) {\n        char aux = texto[inicio];\n        texto[inicio] = texto[fin];\n        texto[fin] = aux;\n        inicio++;\n        fin--;\n    }\n}\n" + mainVacio, 6},
		{"#include <string.h>\n\nvoid invertir(char texto[]) {\n    char copia[200];\n    int n = strlen(texto), i;\n    strcpy(copia, texto);\n    for (i = 0; i < n; i++) {\n        texto[i] = copia[n - 1 - i];\n    }\n}\n" + mainVacio, 6},
		{"#include <string.h>\n\nvoid invertir(char texto[]) {\n    char copia[200];\n    int n = strlen(texto), i;\n    strcpy(copia, texto);\n    for (i = 0; i <= n; i++) {\n        texto[i] = copia[n - i];\n    }\n}\n" + mainVacio, 1},
		{"void invertir(char texto[]) {\n    texto[0] = texto[0];\n}\n" + mainVacio, 2},
	}},
	{"Sumas de una matriz", 9, []variante{
		{"int sumaTotal(int M[6][8]) {\n    int s = 0;\n    for (int i = 0; i < 6; i++)\n        for (int j = 0; j < 8; j++) s += M[i][j];\n    return s;\n}\n\nfloat promedio(int M[6][8]) {\n    return (float) sumaTotal(M) / 48;\n}\n\nvoid sumaPorFila(int M[6][8], int sumaFila[6]) {\n    for (int i = 0; i < 6; i++) {\n        sumaFila[i] = 0;\n        for (int j = 0; j < 8; j++) sumaFila[i] += M[i][j];\n    }\n}\n\nvoid contarParesImpares(int M[6][8], int *pares, int *impares) {\n    *pares = 0;\n    *impares = 0;\n    for (int i = 0; i < 6; i++)\n        for (int j = 0; j < 8; j++)\n            if (M[i][j] % 2 == 0) (*pares)++;\n            else (*impares)++;\n}\n" + mainVacio, 9},
		{"int sumaTotal(int M[6][8]) {\n    int s = 0, i, j;\n    for (i = 0; i < 6; i++) {\n        for (j = 0; j < 8; j++) {\n            s = s + M[i][j];\n        }\n    }\n    return s;\n}\n\nfloat promedio(int M[6][8]) {\n    return sumaTotal(M) / 48;\n}\n" + mainVacio, 2},
		{"int sumaTotal(int M[6][8]) {\n    int s = 0;\n    for (int i = 0; i < 6; i++)\n        for (int j = 0; j < 8; j++) s += M[i][j];\n    return s;\n}\n" + mainVacio, 2},
	}},
}

var estilos = map[string][]string{
	"total": {"total", "cont", "cantidad", "acum", "voc"}, "texto": {"texto", "cad", "frase", "s", "t"},
	"inicio": {"inicio", "izq", "p", "a"}, "fin": {"fin", "der", "u", "b"}, "aux": {"aux", "temp", "guarda", "tmp"},
	"copia": {"copia", "otro", "vuelta", "res"}, "vocales": {"vocales", "lista", "v"}, "cant": {"cant", "c", "suma"},
}

var pruebasMain = []string{
	`printf("hola\n");`, `int x = 5; if (x > 3) printf("%d\n", x);`, `for (int k = 0; k < 3; k++) printf("%d ", k);`,
	`char nombre[30] = "Ana"; printf("%s", nombre);`, `int a = 2, b = 7; printf("%d", a * b + 1);`, `float prom = 7.5; printf("%.2f\n", prom);`,
	`int v[4] = {1, 2, 3, 4}; printf("%d", v[2]);`, `int n = 10; while (n > 0) n -= 3;`, `printf("prueba"); printf("\n");`,
}

var reIdent = regexp.MustCompile(`[A-Za-z_]+`)

// personalizar cambia nombres y el main, como lo haría cada alumno por su cuenta.
func personalizar(codigo string, azar *rand.Rand) string {
	elegidos := map[string]string{}
	codigo = reIdent.ReplaceAllStringFunc(codigo, func(p string) string {
		if estilos[p] == nil {
			return p
		}
		if elegidos[p] == "" {
			elegidos[p] = estilos[p][azar.IntN(len(estilos[p]))]
		}
		return elegidos[p]
	})
	var cuerpo string
	for _, i := range azar.Perm(len(pruebasMain))[:3+azar.IntN(3)] {
		cuerpo += "    " + pruebasMain[i] + "\n"
	}
	return "#include <stdio.h>\n" + strings.Replace(codigo, mainVacio, "\nint main() {\n"+cuerpo+"    return 0;\n}\n", 1)
}

type medida struct {
	mu        sync.Mutex
	esperas   []time.Duration
	pedidos   []time.Duration
	problemas []string
	cortes    int // pedidos sin respuesta: el servidor estaba apagado
}

func (m *medida) problema(f string, a ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.problemas = append(m.problemas, fmt.Sprintf(f, a...))
}

type persona struct {
	c    *http.Client
	base string
	m    *medida
}

func (p *persona) pedir(metodo, ruta string, datos url.Values) (int, string, http.Header) {
	var cuerpo io.Reader
	if datos != nil {
		cuerpo = strings.NewReader(datos.Encode())
	}
	r, _ := http.NewRequest(metodo, p.base+ruta, cuerpo)
	r.Header.Set("X-Parte", "1")
	if datos != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	i := time.Now()
	resp, err := p.c.Do(r)
	if err != nil {
		p.m.mu.Lock()
		p.m.cortes++
		p.m.mu.Unlock()
		return 0, "", nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	p.m.mu.Lock()
	p.m.pedidos = append(p.m.pedidos, time.Since(i))
	p.m.mu.Unlock()
	return resp.StatusCode, string(b), resp.Header
}

func entrar(base, usuario, clave string, m *medida) *persona {
	jar, _ := cookiejar.New(nil)
	p := &persona{&http.Client{Jar: jar, Timeout: 30 * time.Second}, base, m}
	if codigo, _, _ := p.pedir("POST", "/entrar", url.Values{"usuario": {usuario}, "clave": {clave}}); codigo != 200 {
		m.problema("no pudo entrar %s (%d)", usuario, codigo)
	}
	return p
}

var (
	reCred  = regexp.MustCompile(`<li><b>([^<]+)</b><span>Usuario <code>([^<]+)</code></span><span>Clave <code>([^<]+)</code>`)
	reCurso = regexp.MustCompile(`href="/profe/curso/(\d+)"><b>([^<]+)</b>`)
	reEj    = regexp.MustCompile(`href="/profe/ejercicio/(\d+)"><b>([^<]+)</b>`)
	reTarea = regexp.MustCompile(`href="/profe/tarea/(\d+)"><b>([^<]+)</b>`)
)

func buscar(re *regexp.Regexp, pagina, nombre string) string {
	for _, m := range re.FindAllStringSubmatch(pagina, -1) {
		if html.UnescapeString(m[2]) == nombre {
			return m[1]
		}
	}
	return ""
}

func percentil(d []time.Duration, p int) time.Duration {
	if len(d) == 0 {
		return 0
	}
	slices.Sort(d)
	return d[(len(d)-1)*p/100].Round(time.Millisecond)
}

func main() {
	base := flag.String("url", "http://localhost:8090", "")
	usuario := flag.String("usuario", "profe", "")
	clave := flag.String("clave", "", "")
	minutos := flag.Int("minutos", 1, "duración del examen")
	titulo := flag.String("titulo", "Examen de cadenas y matrices", "")
	tipo := flag.String("tipo", "examen", "examen o competencia")
	secciones := flag.Int("secciones", 1, "cursos de 28")
	flag.Parse()

	m := &medida{}
	profe := entrar(*base, *usuario, *clave, m)
	if len(m.problemas) > 0 {
		fmt.Println(m.problemas)
		os.Exit(1)
	}
	var cursos []string
	var cuentas [][]string
	for i := range *secciones {
		nombre := fmt.Sprintf("2° %c Informática (ficticio)", 'A'+i)
		profe.pedir("POST", "/profe/cursos", url.Values{"nombre": {nombre}})
		_, pagina, _ := profe.pedir("GET", "/profe/cursos", nil)
		curso := buscar(reCurso, pagina, nombre)
		_, lista, _ := profe.pedir("GET", "/profe/curso/"+curso, nil)
		if strings.Contains(lista, "todavía no tiene") {
			_, lista, _ = profe.pedir("POST", "/profe/curso/"+curso+"/alumnos", url.Values{"lista": {strings.Join(nombres, "\n")}})
		} else {
			_, lista, _ = profe.pedir("POST", "/profe/curso/"+curso+"/clave", url.Values{"todos": {"1"}})
		}
		cs := reCred.FindAllStringSubmatch(lista, -1)
		if len(cs) != len(nombres) {
			fmt.Println("no se crearon los alumnos:", len(cs))
			os.Exit(1)
		}
		cursos, cuentas = append(cursos, curso), append(cuentas, cs...)
	}
	_, pagina, _ := profe.pedir("GET", "/profe/ejercicios", nil)
	form := url.Values{"titulo": {*titulo}, "tipo": {*tipo}, "cursos": cursos, "cuando": {"ahora"}, "minutos": {strconv.Itoa(*minutos)}}
	var ejercicios []string
	for i, b := range banco {
		e := buscar(reEj, pagina, b.titulo)
		ejercicios = append(ejercicios, e)
		form.Add("ejercicios", e)
		form.Set("puntos"+e, []string{"10", "10", "20"}[i])
	}
	profe.pedir("POST", "/profe/nueva", form)
	empezo := time.Now()
	_, pagina, _ = profe.pedir("GET", "/", nil)
	tarea := buscar(reTarea, pagina, *titulo)
	fin := empezo.Add(time.Duration(*minutos) * time.Minute)
	fmt.Printf("Tarea %s: %d alumnos, %d minuto(s). Tablero: %s/profe/tarea/%s\n", tarea, len(cuentas), *minutos, *base, tarea)

	var wg sync.WaitGroup
	todosJuntos := make(chan struct{})
	esperado := map[string]int{} // solo del alumno que nunca entrega
	for i, c := range cuentas {
		wg.Go(func() {
			azar := rand.New(rand.NewPCG(uint64(i), 7))
			p := entrar(*base, c[2], c[3], m)
			ruta := "/tarea/" + tarea
			pausa := func(parte float64) { // reparte el trabajo en la primera parte del examen
				time.Sleep(time.Duration(float64(fin.Sub(empezo)) * parte * (0.4 + 0.6*azar.Float64())))
			}
			seguir := make(chan struct{})
			defer close(seguir)
			go func() {
				for {
					select {
					case <-seguir:
						return
					case <-time.After(8 * time.Second):
						p.pedir("POST", ruta+"/senal", url.Values{})
					}
				}
			}()
			p.pedir("GET", ruta, nil)
			p.pedir("POST", ruta+"/senal", url.Values{})
			ultimo := i%28 == 27
			for j, b := range banco {
				e := ruta + "/" + ejercicios[j]
				p.pedir("GET", e, nil)
				v := b.variantes[azar.IntN(len(b.variantes))]
				if i%28 == 3 || i%28 == 9 { // dos que "trabajaron juntos": mismo código, otros nombres
					v = b.variantes[0]
					v.codigo = personalizar(v.codigo, rand.New(rand.NewPCG(3, uint64(j))))
					if i%28 == 9 {
						v.codigo = strings.NewReplacer("int i ", "int z ", "i <", "z <", "i++", "z++", "[i]", "[z]").Replace("// hecho por mi\n" + v.codigo)
					}
				} else {
					v.codigo = personalizar(v.codigo, azar)
				}
				for n := 1; n <= 3; n++ { // va escribiendo
					pausa(0.03)
					p.pedir("POST", e+"/borrador", url.Values{"lenguaje": {"c"}, "codigo": {v.codigo[:len(v.codigo)*n/3]}})
				}
				if i%28 == 5 && j == 1 {
					p.pedir("POST", ruta+"/senal", url.Values{"salio": {"14"}})
				}
				if ultimo {
					continue // nunca toca "Entregar"
				}
				if j == len(banco)-1 {
					<-todosJuntos // el peor momento: los 28 en el mismo instante
				}
				inicio := time.Now()
				codigo, id, _ := p.pedir("POST", e+"/entregar", url.Values{"lenguaje": {"c"}, "codigo": {v.codigo}})
				for codigo == 0 && time.Since(inicio) < time.Minute { // como el alumno, que vuelve a tocar el botón
					time.Sleep(time.Second)
					codigo, id, _ = p.pedir("POST", e+"/entregar", url.Values{"lenguaje": {"c"}, "codigo": {v.codigo}})
				}
				if codigo != 201 {
					m.problema("%s: entregar dio %d %s", c[1], codigo, id)
					continue
				}
				for {
					time.Sleep(400 * time.Millisecond)
					_, informe, h := p.pedir("GET", "/entrega/"+id, nil)
					if (h == nil || h.Get("X-Estado") == "cola") && time.Since(inicio) < 2*time.Minute {
						continue
					}
					m.mu.Lock()
					m.esperas = append(m.esperas, time.Since(inicio))
					m.mu.Unlock()
					if h.Get("X-Estado") != "lista" {
						m.problema("%s: quedó en %q", c[1], h.Get("X-Estado"))
					}
					if *tipo == "examen" && strings.Contains(informe, "Caso oculto") {
						m.problema("%s: el examen mostró un caso oculto", c[1])
					}
					// Lo que se ve de la nota lo revisa el profe, al final.
					m.mu.Lock()
					esperado[c[1]+c[2]+fmt.Sprint(j)] = max(0, v.pasa)
					m.mu.Unlock()
					break
				}
			}
			if ultimo {
				m.mu.Lock()
				for j := range banco {
					esperado[c[1]+c[2]+fmt.Sprint(j)] = -1 // se controla que se haya entregado sola
				}
				m.mu.Unlock()
			}
		})
	}
	time.Sleep(time.Until(empezo.Add(fin.Sub(empezo) * 7 / 10)))
	fmt.Println("Ahora entregan todos a la vez…")
	close(todosJuntos)
	wg.Wait()
	fmt.Printf("Terminaron a los %s\n", time.Since(empezo).Round(time.Second))
	time.Sleep(time.Until(fin.Add(12 * time.Second))) // cierre y entrega automática
	for range 60 {
		if _, t, _ := profe.pedir("GET", "/profe/tarea/"+tarea, nil); strings.Contains(t, "No hay entregas esperando") {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}

	// Controla cada nota contra lo que debía dar.
	_, tablero, _ := profe.pedir("GET", "/profe/tarea/"+tarea, nil)
	reFila := regexp.MustCompile(`(?s)<tr><th scope="row"><a[^>]*>([^<]+)</a></th>(.*?)</tr>`)
	reDice := regexp.MustCompile(`</span><small>([^<]+)</small>`)
	filas := reFila.FindAllStringSubmatch(tablero, -1)
	if len(filas) != len(cuentas) {
		m.problema("el tablero tiene %d alumnos", len(filas))
	}
	// Las filas van por curso y apellido, igual que las cuentas que mostró el servidor.
	revisadas := 0
	for i, f := range filas {
		if i < len(cuentas) && f[1] != cuentas[i][1] {
			m.problema("el tablero muestra a %s donde va %s", f[1], cuentas[i][1])
			continue
		}
		dice := reDice.FindAllStringSubmatch(f[2], -1)
		for j, b := range banco {
			quiere, ok := esperado[cuentas[i][1]+cuentas[i][2]+fmt.Sprint(j)]
			if !ok || j >= len(dice) {
				m.problema("%s: falta %s", f[1], b.titulo)
				continue
			}
			if revisadas++; quiere < 0 {
				if !strings.Contains(dice[j][1], " de ") {
					m.problema("%s: no se entregó sola %s (%s)", f[1], b.titulo, dice[j][1])
				}
			} else if dice[j][1] != fmt.Sprintf("%d de %d", quiere, b.total) {
				m.problema("%s: %s dio %q y debía dar %d de %d", f[1], b.titulo, dice[j][1], quiere, b.total)
			}
		}
	}
	fmt.Printf("Espera por entrega: normal %s, la peor %s (%d entregas)\n", percentil(m.esperas, 50), percentil(m.esperas, 100), len(m.esperas))
	fmt.Printf("Páginas: normal %s, 99 %% en menos de %s (%d pedidos)\n", percentil(m.pedidos, 50), percentil(m.pedidos, 99), len(m.pedidos))
	if m.cortes > 0 {
		fmt.Printf("Pedidos sin respuesta por el corte: %d\n", m.cortes)
	}
	fmt.Printf("Notas controladas: %d. Problemas: %d\n", revisadas, len(m.problemas))
	for _, p := range m.problemas[:min(len(m.problemas), 15)] {
		fmt.Println("  ", p)
	}
	if len(m.problemas) > 0 {
		os.Exit(1)
	}
}
