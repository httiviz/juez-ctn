"use strict";
const $ = (s, d = document) => d.querySelector(s);
const parte = { headers: { "X-Parte": "1" } };

// Pide confirmación antes de lo que no se puede deshacer.
document.addEventListener("submit", (e) => {
  const texto = e.target.dataset.confirmar;
  if (texto && !confirm(texto)) { e.preventDefault(); return; }
  // Lo que tarda unos segundos lo dice, y no se puede tocar dos veces.
  const boton = e.submitter, espera = boton?.dataset.espera;
  if (espera) setTimeout(() => { boton.disabled = true; boton.textContent = espera; });
});
// Al volver con «atrás», el navegador muestra la página como había quedado.
addEventListener("pageshow", (e) => { if (e.persisted && $("[data-espera]:disabled")) location.reload(); });
$(".imprimir")?.addEventListener("click", () => print());

// ---- reloj: usa la hora del servidor, no la de la PC del laboratorio ----
const relojes = [...document.querySelectorAll("[data-cierra], [data-abre]")];
const inicio = performance.now();
const horaServidor = Number($("[data-ahora]")?.dataset.ahora || 0);
const ahora = () => horaServidor + performance.now() - inicio;
let recargando = false;
function marcarHora() {
  for (const r of relojes) {
    const falta = Math.ceil((Number(r.dataset.cierra || r.dataset.abre) - ahora()) / 1000);
    const s = Math.max(0, falta), h = Math.floor(s / 3600), dos = (n) => String(n).padStart(2, "0");
    r.textContent = (r.dataset.abre ? "Empieza en " : "") + (h ? h + ":" + dos(Math.floor(s / 60) % 60) : Math.floor(s / 60)) + ":" + dos(s % 60);
    r.classList.toggle("poco", Boolean(r.dataset.cierra) && s <= 300);
    if (falta <= 0 && !recargando) {
      recargando = true;
      // Un momento al azar, para que no recarguen los 28 en el mismo instante.
      Promise.resolve(alTerminar?.()).finally(() => setTimeout(recargar, 600 + Math.random() * 1500));
    }
  }
}
const pausa = (ms) => new Promise((f) => setTimeout(f, ms));
// Sin conexión no recarga: se perdería lo que hay en la pantalla y quedaría la página de error.
async function recargar() {
  for (;;) {
    try { if ((await fetch("/salud", { signal: AbortSignal.timeout(5000) })).ok) break; } catch { /* todavía no volvió */ }
    await pausa(3000);
  }
  location.reload();
}
let alTerminar = null;
if (relojes.length) { marcarHora(); setInterval(marcarHora, 250); }

// ---- tableros que se actualizan solos ----
for (const zona of document.querySelectorAll("[data-refrescar]")) {
  const cada = Number(zona.dataset.refrescar);
  const vuelta = async () => {
    try {
      if (!document.hidden) {
        const r = await fetch(location.href, parte);
        if (r.ok) {
          const rollo = $(".rollo", zona)?.scrollLeft || 0;
          zona.innerHTML = await r.text();
          if ($(".rollo", zona)) $(".rollo", zona).scrollLeft = rollo;
        }
      }
    } catch { /* sin conexión: se prueba en la próxima vuelta */ }
    setTimeout(vuelta, cada);
  };
  setTimeout(vuelta, cada);
}

// ---- mesa de trabajo ----
const mesa = $(".mesa");
if (mesa) trabajar();

function trabajar() {
  const ruta = `/tarea/${mesa.dataset.tarea}`, rutaEj = `${ruta}/${mesa.dataset.ejercicio}`;
  const codigo = $("textarea", mesa), fondo = $(".papel pre", mesa), numeros = $(".numeros", mesa);
  const guardado = $(".guardado", mesa), resultado = $(".resultado", mesa), boton = $(".entregar", mesa);
  const llave = `juez:${mesa.dataset.yo}:${mesa.dataset.tarea}:${mesa.dataset.ejercicio}`;
  const lenguaje = () => $("[name=lenguaje]:checked", mesa)?.value || $("[name=lenguaje]", mesa).value;
  const plantilla = (l) => $(`[data-plantilla="${l}"]`, mesa).content.textContent;
  const cuerpo = () => new URLSearchParams({ lenguaje: lenguaje(), codigo: codigo.value });

  // Colores: un <pre> pintado detrás del textarea transparente.
  const reservadas = {
    c: "auto|break|case|char|const|continue|default|do|double|else|enum|float|for|goto|if|int|long|return|short|signed|sizeof|static|struct|switch|typedef|unsigned|void|while",
    python: "and|as|break|class|continue|def|elif|else|except|False|finally|for|from|if|import|in|is|lambda|None|not|or|pass|return|True|try|while|with",
  };
  const escapar = (t) => t.replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[c]);
  function pintar(lineas) {
    const l = lenguaje();
    const re = l === "respuesta" ? /$^/g : new RegExp((l === "c" ? String.raw`(\/\/.*|\/\*[\s\S]*?(?:\*\/|$)|^[ \t]*#.*)` : String.raw`(#.*)`) +
      String.raw`|("(?:\\.|[^"\\\n])*"?|'(?:\\.|[^'\\\n])*'?)|\b(${reservadas[l]})\b|\b(\d[\w.]*)`, "gm");
    let html = "", i = 0;
    for (const m of codigo.value.matchAll(re)) {
      html += escapar(codigo.value.slice(i, m.index)) + `<span class="${m[1] ? "com" : m[2] ? "tex" : m[3] ? "res" : "nro"}">${escapar(m[0])}</span>`;
      i = m.index + m[0].length;
    }
    fondo.innerHTML = html + escapar(codigo.value.slice(i)) + "\n";
    const total = codigo.value.split("\n").length;
    if (lineas || numeros.childElementCount !== total) {
      const malas = new Set(lineas || []);
      numeros.replaceChildren(...Array.from({ length: total }, (_, n) => {
        const s = document.createElement("span");
        s.textContent = n + 1;
        if (malas.has(String(n + 1))) s.className = "mal";
        return s;
      }));
    }
  }
  const marcarLineas = () => pintar(($(".informe", resultado)?.dataset.lineas || "").split(","));

  // Teclas de siempre: Tab mete espacios y Enter respeta la sangría.
  codigo.addEventListener("keydown", (e) => {
    const { selectionStart: a, selectionEnd: b, value: v } = codigo;
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); boton?.click(); return; }
    if (codigo.readOnly || e.altKey || e.ctrlKey || e.metaKey) return;
    const desde = v.lastIndexOf("\n", a - 1) + 1;
    const escribir = (t) => { e.preventDefault(); document.execCommand("insertText", false, t); };
    if (e.key === "Tab" && a === b && !e.shiftKey) escribir("    ");
    else if (e.key === "Tab") {
      e.preventDefault();
      const viejo = v.slice(desde, b), nuevo = e.shiftKey ? viejo.replace(/^ {1,4}/gm, "") : viejo.replace(/^/gm, "    ");
      codigo.setSelectionRange(desde, b);
      document.execCommand("insertText", false, nuevo);
      codigo.setSelectionRange(a === b ? Math.max(desde, a - (viejo.length - nuevo.length)) : desde, a === b ? Math.max(desde, a - (viejo.length - nuevo.length)) : desde + nuevo.length);
    } else if (e.key === "Enter") {
      const sangria = v.slice(desde, a).match(/^[ \t]*/)[0];
      escribir("\n" + sangria + (/[{:]\s*$/.test(v.slice(desde, a)) ? "    " : ""));
    } else if (e.key === "}" && /^[ \t]+$/.test(v.slice(desde, a)) && a === b) {
      codigo.setSelectionRange(Math.max(desde, a - 4), a);
      escribir("}");
    } else if (e.key === "Escape") boton?.focus(); // salida para quien navega con teclado
  });

  // Guardado: al servidor cada vez que para de escribir, y en esta PC si no hay conexión.
  let pendiente = 0, enviando = null, cambio = 0;
  const avisar = (t, mal) => { guardado.textContent = t; guardado.classList.toggle("mal", Boolean(mal)); };
  const despues = (ms) => { clearTimeout(pendiente); pendiente = setTimeout(guardar, ms); };
  // Quedó arriba lo que había en esa versión. Si después se siguió escribiendo, falta subir eso.
  const alDia = (version) => { if (cambio === version) { cambio = 0; localStorage.removeItem(llave); } };
  function guardar() { // de a uno: si dos se cruzan, el más viejo puede pisar al más nuevo
    clearTimeout(pendiente);
    if (!cambio) return enviando;
    return enviando ??= subir().finally(() => { enviando = null; });
  }
  async function subir() {
    const version = cambio;
    try {
      const r = await fetch(`${rutaEj}/borrador`, { method: "POST", body: cuerpo(), signal: AbortSignal.timeout(15000), ...parte });
      if (r.ok) {
        alDia(version);
        avisar("Guardado " + new Date().toLocaleTimeString("es-PY", { hour: "2-digit", minute: "2-digit" }));
        if (cambio) despues(1200);
      } else {
        avisar(await r.text(), true);
        if (r.status === 403) cambio = 0; // terminó el tiempo
        else if (r.status !== 400) despues(5000); // se cortó la sesión o falló el servidor: se arregla sin volver a escribir
        else if (cambio !== version) despues(1200);
      }
    } catch {
      avisar("Sin conexión. Seguí escribiendo: se guarda en esta PC", true);
      despues(3000);
    }
  }
  function cambiar() {
    cambio++;
    pintar();
    // Con la hora del servidor: en el laboratorio hay PC con el reloj mal puesto.
    try { localStorage.setItem(llave, JSON.stringify({ l: lenguaje(), c: codigo.value, h: ahora() })); } catch { /* sin lugar */ }
    despues(1200);
  }
  // Si cambia de ejercicio o cierra antes de que se guarde solo, se manda igual.
  addEventListener("pagehide", () => {
    if (cambio) fetch(`${rutaEj}/borrador`, { method: "POST", body: cuerpo(), keepalive: true, ...parte }).catch(() => {});
  });
  codigo.addEventListener("input", cambiar);
  let anterior = lenguaje();
  for (const r of mesa.querySelectorAll("[type=radio][name=lenguaje]")) r.addEventListener("change", () => {
    if (!codigo.value.trim() || codigo.value.trim() === plantilla(anterior).trim()) codigo.value = plantilla(r.value);
    anterior = r.value;
    cambiar();
  });
  if (!codigo.readOnly) try { // quedó algo sin subir por un corte
    const x = JSON.parse(localStorage.getItem(llave));
    if (x && x.h > Number(mesa.dataset.hora) && x.c !== codigo.value) {
      codigo.value = x.c;
      const r = $(`[type=radio][value="${x.l}"]`, mesa);
      if (r) r.checked = true;
      anterior = lenguaje();
      cambiar();
      avisar("Recuperado de esta PC");
    }
  } catch { /* nada guardado */ }

  async function esperar(id) {
    for (;;) {
      await pausa(600);
      try {
        const r = await fetch(`/entrega/${id}`, { signal: AbortSignal.timeout(15000), ...parte });
        if (r.status === 401 || r.status === 404) { mostrar(await r.text()); return; }
        if (!r.ok) { await pausa(2000); continue; }
        resultado.innerHTML = await r.text();
        if (r.headers.get("X-Estado") !== "cola") { marcarLineas(); return; }
      } catch { /* se sigue intentando */ }
    }
  }
  boton?.addEventListener("click", async () => {
    if (boton.disabled) return;
    boton.disabled = true;
    try {
      clearTimeout(pendiente);
      await enviando;
      const version = cambio;
      const r = await fetch(`${rutaEj}/entregar`, { method: "POST", body: cuerpo(), signal: AbortSignal.timeout(20000), ...parte });
      if (r.ok) { alDia(version); avisar(""); if (cambio) despues(1200); await esperar(await r.text()); }
      else { mostrar(await r.text()); if (cambio) despues(1200); }
    } catch { mostrar("No hay conexión con el juez. Tu código está a salvo en esta PC: probá de nuevo en unos segundos."); if (cambio) despues(3000); }
    boton.disabled = false;
  });
  function mostrar(texto) {
    const p = document.createElement("p");
    p.className = "alerta";
    p.textContent = texto;
    resultado.replaceChildren(p);
  }
  const previa = $(".informe", resultado);
  if (previa?.dataset.estado === "cola") esperar(previa.dataset.id);
  // Lo que se esté subiendo puede ser de hace un rato: se espera, y se sube lo último. Con un tope, por si no hay red.
  alTerminar = () => Promise.race([(async () => { await enviando; await guardar(); })(), pausa(4500)]);

  // Durante un examen: señal de vida, y aviso si sale de la pestaña.
  if (mesa.dataset.examen) {
    const senal = (datos = {}) => fetch(`${ruta}/senal`, { method: "POST", body: new URLSearchParams(datos), keepalive: true, ...parte })
      .then(async (r) => { // el profe puede haber cambiado la hora de cierre
        const cierra = r.ok && await r.text();
        if (cierra) for (const x of relojes) if (x.dataset.cierra) x.dataset.cierra = cierra;
      }).catch(() => {});
    senal();
    setInterval(senal, 10000);
    let salio = 0;
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) salio = Date.now();
      else if (salio) { senal({ salio: Math.round((Date.now() - salio) / 1000) }); salio = 0; }
    });
  }
  marcarLineas();
}
