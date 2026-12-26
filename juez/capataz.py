# Proceso 1 del contenedor. Recibe pedidos por la entrada estándar, uno por línea, y corre cada
# programa como proceso aparte. El juez manda los datos de un caso recién cuando terminó el
# anterior, y nunca manda las respuestas esperadas.
#
# Hay tres usuarios, ninguno con privilegios afuera: este proceso, el que compila y el del alumno.
# Así la entrega no puede señalar a este proceso, ni tocar su propio programa, ni dejar notas.
import array, base64, ctypes, fcntl, json, os, resource, select, signal, socket, stat, struct, sys, time

CAPATAZ, COMPILA, ALUMNO = 1000, 65533, 65534
DATOS, CANAL = 60, 61  # los descriptores por los que habla el arnés; ver arnes.go
libc = ctypes.CDLL(None, use_errno=True)

# ---- lo que un programa no puede pedirle al sistema ----

# Red, espiar procesos y memoria compartida que sobreviva de un caso al otro.
PROHIBIDO = {
    "x86_64": {"arq": 0xC000003E, "seccomp": 317, "read": 0, "readv": 19, "ptrace": 101,
               "no": [41, 42, 49, 50, 53, 29, 30, 64, 68, 240, 310, 311, 425, 426, 427, 298, 321, 323, 272, 308, 165, 246, 248, 249, 250]},
    "aarch64": {"arq": 0xC00000B7, "seccomp": 277, "read": 63, "readv": 65, "ptrace": 117,
                "no": [198, 203, 200, 201, 199, 194, 196, 190, 186, 180, 270, 271, 425, 426, 427, 241, 280, 282, 97, 268, 40, 104, 217, 218, 219]},
}[os.uname().machine]


class Filtro(ctypes.Structure):
    _fields_ = [("largo", ctypes.c_ushort), ("codigo", ctypes.c_void_p)]


def armar_filtro(vigila, fugas):
    """vigila: avisar cada vez que el programa va a leer la entrada estándar."""
    CARGAR, IGUAL, MAYOR, DAR = 0x20, 0x15, 0x35, 0x06
    PASA, NO, AVISA = 0x7FFF0000, 0x00050001, 0x7FC00000  # NO es «operación no permitida»
    i = [(CARGAR, 0, 0, 4), (IGUAL, 1, 0, PROHIBIDO["arq"]), (DAR, 0, 0, NO), (CARGAR, 0, 0, 0),
         (MAYOR, 0, 1, 0x40000000), (DAR, 0, 0, NO)]
    for n in PROHIBIDO["no"] + ([] if fugas else [PROHIBIDO["ptrace"]]):
        i += [(IGUAL, 0, 1, n), (DAR, 0, 0, NO)]
    if vigila:
        i += [(IGUAL, 2, 0, PROHIBIDO["read"]), (IGUAL, 1, 0, PROHIBIDO["readv"]), (DAR, 0, 0, PASA),
              (CARGAR, 0, 0, 16), (IGUAL, 0, 1, 0), (DAR, 0, 0, AVISA)]
    i.append((DAR, 0, 0, PASA))
    codigo = b"".join(struct.pack("<HBBI", *x) for x in i)
    texto = ctypes.create_string_buffer(codigo, len(codigo))
    f = Filtro(len(i), ctypes.addressof(texto))
    f.texto = texto  # que no se libere
    return f


FILTROS = {(v, f): armar_filtro(v, f) for v in (False, True) for f in (False, True)}


# ---- limpieza ----

def matanzas():
    try:
        with open("/sys/fs/cgroup/memory.events") as f:
            return sum(int(l.split()[1]) for l in f if l.startswith("oom_kill "))
    except OSError:
        return 0


def matar_todo():
    try:
        os.kill(-1, signal.SIGKILL)  # todo lo que quede vivo, salvo este proceso
    except ProcessLookupError:
        pass
    try:
        while os.waitpid(-1, 0):
            pass
    except ChildProcessError:
        pass


def vaciar(uid):
    """Cada caso empieza con /tmp vacío. Lo borra el mismo usuario que lo llenó: pudo haber
    dejado carpetas sin permiso para nadie más."""
    if not os.listdir("/tmp"):
        return
    hijo = os.fork()
    if hijo == 0:
        try:
            ser(uid)
            n, marca = 0, "/tmp/." + os.urandom(6).hex()
            while quedan := os.listdir("/tmp"):
                for x in quedan:
                    x = "/tmp/" + x
                    if os.path.islink(x) or not os.path.isdir(x):
                        os.unlink(x)
                        continue
                    os.chmod(x, 0o700)
                    for y in os.scandir(x):
                        if y.is_dir(follow_symlinks=False):  # las de adentro se sacan afuera: puede haber miles
                            n += 1
                            os.chmod(y.path, 0o700)
                            os.rename(y.path, marca + str(n))
                        else:
                            os.unlink(y.path)
                    os.rmdir(x)
        except BaseException:
            os._exit(1)
        os._exit(0)
    os.waitpid(hijo, 0)
    if os.listdir("/tmp"):
        os._exit(1)  # un caso no puede heredar nada del anterior: mejor empezar en otro contenedor


# ---- correr ----

def ser(uid):
    """Pasa a ser un usuario sin ningún permiso especial, sin vuelta atrás."""
    os.setgroups([])
    os.setresgid(uid, uid, uid)
    os.setresuid(uid, uid, uid)
    libc.prctl(47, 4, 0, 0, 0)  # las capacidades ambientales se pierden al arrancar el programa


def tubo(uid):
    """Un tubo que es del usuario que lo va a usar: si no, no puede abrir /dev/stdin."""
    libc.setfsuid(uid)
    try:
        return os.pipe()
    finally:
        libc.setfsuid(CAPATAZ)


def nacer(p, uid, puestos, avisador):
    """Lo que hace el proceso hijo antes de convertirse en el programa."""
    try:
        libc.prctl(4, 1, 0, 0, 0)
        with open("/proc/self/oom_score_adj", "w") as f:
            f.write("1000")  # si falta memoria, que muera el programa y no el capataz
        for s in range(1, 65):
            if s not in (signal.SIGKILL, signal.SIGSTOP, 32, 33):
                signal.signal(s, signal.SIG_DFL)
        for hecho, lugar in puestos:
            os.dup2(hecho, lugar)
        poner = lambda que, n, m=None: resource.setrlimit(que, (n, n if m is None else m))
        poner(resource.RLIMIT_CPU, p["cpu"], p["cpu"] + 1)
        poner(resource.RLIMIT_FSIZE, p["archivo"])
        poner(resource.RLIMIT_CORE, 0)
        poner(resource.RLIMIT_NOFILE, 64 if uid == ALUMNO else 256)
        poner(resource.RLIMIT_STACK, 32 << 20)
        os.chdir("/tmp" if uid == ALUMNO else "/e/f")
        os.umask(0o022)
        ser(uid)
        for nombre, contenido in p.get("tmp", {}).items():
            with open("/tmp/" + nombre, "w", encoding="utf-8") as f:
                f.write(contenido)
        vigila = avisador is not None
        fd = libc.syscall(PROHIBIDO["seccomp"], 1, 8 if vigila else 0, ctypes.byref(FILTROS[vigila, bool(p.get("fugas"))]))
        if fd < 0:
            raise OSError(ctypes.get_errno(), "seccomp")
        if vigila:
            socket.send_fds(avisador, [b"x"], [fd])
        entorno = {"PATH": "/usr/bin:/bin", "LANG": "C.UTF-8", "HOME": "/tmp", **p.get("entorno", {})}
        os.execve(p["args"][0], p["args"], entorno)
    except BaseException as e:
        os.write(2, ("CAPATAZ: %r" % e).encode())
    os._exit(126)


class Usuario:
    """Hace de persona que usa el programa: escribe un renglón cada vez que el programa lo pide,
    y anota cuánto había mostrado hasta ese momento."""

    def __init__(self, entrada, escribe):
        self.renglones = [r + b"\n" for r in entrada.split(b"\n")]
        ultimo = self.renglones.pop()[:-1]  # el último puede no tener Enter
        self.renglones += [ultimo] if ultimo else []
        self.siguiente, self.resto, self.escribe = 0, b"", escribe
        self.lecturas, self.tras_fin, self.ultimo = [], 0, 0
        os.set_blocking(escribe, False)

    def sin_tocar(self):
        n = array.array("i", [0])
        fcntl.ioctl(self.escribe, 0x541B, n)
        return n[0]

    def mandar(self):
        try:
            self.resto = self.resto[os.write(self.escribe, self.resto):]
        except BlockingIOError:
            pass
        except OSError:
            self.resto = b""

    def pide(self, mostrado):
        """El programa está por leer y espera. Si ya tiene algo sin leer, no hace falta nada."""
        if self.escribe < 0:
            self.tras_fin += 1
        elif self.sin_tocar():
            pass
        elif self.resto:
            self.mandar()
        elif self.siguiente < len(self.renglones):
            self.resto = self.renglones[self.siguiente]
            self.ultimo = len(self.resto)
            self.siguiente += 1
            self.lecturas.append(mostrado)
            self.mandar()
        else:
            self.tras_fin += 1
            self.cerrar()

    def sin_leer(self):
        if self.escribe < 0:
            return len(self.renglones) - self.siguiente
        nada = self.siguiente and self.sin_tocar() + len(self.resto) == self.ultimo
        return len(self.renglones) - self.siguiente + bool(nada)

    def cerrar(self):
        if self.escribe >= 0:
            os.close(self.escribe)
            self.escribe = -1


def traer(camino):
    """Lee un archivo que dejó el programa, si es un archivo común."""
    try:
        fd = os.open(camino, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except OSError:
        return None
    with open(fd, "rb") as f:
        return f.read(64 << 10).decode("utf-8", "replace") if stat.S_ISREG(os.fstat(fd).st_mode) else None


def procesador(pid):
    """Tiempo de procesador que usó, para saber si está trabajando o esperando."""
    try:
        with open("/proc/%d/stat" % pid) as f:
            return f.read().rsplit(")", 1)[1].split()[11:13]
    except OSError:
        return None


def correr(p):
    uid = ALUMNO if p.get("alumno") else COMPILA
    antes, inicio = matanzas(), time.monotonic()
    entra, escribe = tubo(uid)
    sale, muestra = tubo(uid)
    falla, queja = tubo(uid)
    puestos, cerrar = [(entra, 0), (muestra, 1), (queja, 2)], [entra, muestra, queja]
    recibido, topes = {sale: bytearray(), falla: bytearray()}, {sale: p["tope"], falla: 256 << 10}
    canal = -1
    if "datos" in p:
        datos = os.memfd_create("datos")
        with open(datos, "wb", closefd=False) as f:
            f.write(base64.b64decode(p["datos"] or ""))
        os.lseek(datos, 0, 0)
        canal, anota = tubo(uid)
        puestos += [(datos, DATOS), (anota, CANAL)]
        cerrar += [datos, anota]
        recibido[canal], topes[canal] = bytearray(), 1 << 20
    mio = suyo = None
    if p.get("vigila"):
        mio, suyo = socket.socketpair(socket.AF_UNIX, socket.SOCK_DGRAM)
    usuario = Usuario(base64.b64decode(p.get("entrada") or ""), escribe)
    if not p.get("vigila"):
        usuario.cerrar()

    hijo = os.fork()
    if hijo == 0:
        nacer(p, uid, puestos, suyo)
    for x in cerrar:
        os.close(x)
    vida, escucha = os.pidfd_open(hijo), -1
    if suyo is not None:
        suyo.close()
        _, fds, _, _ = socket.recv_fds(mio, 1, 1)
        escucha = fds[0] if fds else -1
        mio.close()

    motivo, fin, termino, uso, estado = "", inicio + p["reloj"], None, None, 0
    ojos = select.poll()
    for x in recibido:
        os.set_blocking(x, False)
        ojos.register(x, select.POLLIN)
    abiertos = set(recibido)
    for x in (vida, escucha):
        if x >= 0:
            ojos.register(x, select.POLLIN)

    def juntar(x):
        """Trae lo que haya en un tubo. Devuelve False si el programa mostró demasiado."""
        while x in abiertos:
            try:
                trozo = os.read(x, 65536)
            except BlockingIOError:
                return True
            if not trozo:
                abiertos.discard(x)
                ojos.unregister(x)
                return True
            falta = topes[x] - len(recibido[x])
            recibido[x] += trozo[:falta]
            if len(trozo) > falta and x != falla:  # de los errores sobra con el principio
                return False
        return True

    quieto, trabajo = inicio, None
    while abiertos or termino is None:
        ahora = time.monotonic()
        if termino is not None and ahora > termino + 0.2:
            break  # un proceso hijo olvidado dejó abierta la salida
        if ahora > fin:
            motivo = "tiempo"
            break
        espera = (termino + 0.21 if termino is not None else min(fin, ahora + 0.2)) - ahora
        listos = ojos.poll(max(1, int(espera * 1000)))
        if listos:
            quieto = time.monotonic()
        for x, que in listos:
            if x == vida and termino is None:
                _, estado, uso = os.wait4(hijo, 0)
                termino = time.monotonic()
                ojos.unregister(vida)
            elif x == escucha:
                if not que & select.POLLIN:
                    ojos.unregister(escucha)
                    continue
                aviso = bytearray(80)
                try:
                    fcntl.ioctl(escucha, 0xC0502100, aviso)
                except OSError:
                    continue  # lo cortaron justo
                if not juntar(sale):
                    motivo = "salida"
                    break
                usuario.pide(len(recibido[sale]))
                if usuario.tras_fin > 3000:
                    motivo = "tiempo"
                    break
                try:  # que siga con su lectura
                    fcntl.ioctl(escucha, 0xC0182101, struct.pack("<QqiI", struct.unpack_from("<Q", aviso)[0], 0, 0, 1))
                except OSError:
                    pass
            elif x in abiertos and not juntar(x):
                motivo = "salida"
                break
        if motivo:
            break
        if p.get("vigila") and termino is None and usuario.escribe >= 0 and time.monotonic() - quieto > 0.4:
            # Espera datos por un camino que no avisa, como abrir /dev/stdin: se le da todo junto.
            ahora_uso = procesador(hijo)
            if trabajo is not None and ahora_uso == trabajo:
                while usuario.siguiente < len(usuario.renglones) and not usuario.resto:
                    usuario.resto = usuario.renglones[usuario.siguiente]
                    usuario.ultimo = len(usuario.resto)
                    usuario.siguiente += 1
                    usuario.lecturas.append(len(recibido[sale]))
                    usuario.mandar()
                if usuario.resto:
                    usuario.mandar()
                else:
                    usuario.cerrar()
            trabajo = ahora_uso
    if termino is None:
        try:
            os.kill(hijo, signal.SIGXCPU)  # base.c aprovecha para mostrar lo que tenía a medias
            select.select([vida], [], [], 0.05)
            os.kill(hijo, signal.SIGKILL)
        except ProcessLookupError:
            pass
        _, estado, uso = os.wait4(hijo, 0)
    sin_leer = usuario.sin_leer()
    matar_todo()
    for x in list(abiertos):
        juntar(x)
    codigo = os.waitstatus_to_exitcode(estado)
    cansado = uso.ru_utime + uso.ru_stime >= p["cpu"] - 0.05
    if not motivo and (codigo == -signal.SIGXCPU or codigo == -signal.SIGKILL and cansado):
        motivo = "tiempo"
    if matanzas() > antes:
        motivo = "memoria"
    usuario.cerrar()
    for x in [sale, falla, canal, vida, escucha]:
        if x >= 0:
            os.close(x)
    archivos = {n: x for n in p.get("trae", []) if (x := traer("/tmp/" + n)) is not None}
    if not p.get("conserva"):
        vaciar(uid)
    en64 = lambda x: base64.b64encode(x).decode()
    return {"codigo": codigo, "motivo": motivo, "ms": int((time.monotonic() - inicio) * 1000),
            "cpu": int((uso.ru_utime + uso.ru_stime) * 1000),
            "salida": en64(recibido[sale]), "errores": en64(recibido[falla]),
            "canal": en64(recibido[canal]) if canal >= 0 else "",
            "lecturas": usuario.lecturas, "sin_leer": sin_leer, "tras_fin": usuario.tras_fin,
            "archivos": archivos}


def main():
    for s in range(1, 65):  # nada de lo que mande un programa puede cortar este proceso
        if s not in (signal.SIGKILL, signal.SIGSTOP, signal.SIGCHLD, 32, 33):
            signal.signal(s, signal.SIG_IGN)
    libc.prctl(4, 0, 0, 0, 0)  # ni mirarlo desde /proc
    os.chown("/tmp", CAPATAZ, CAPATAZ)
    os.chown("/e", CAPATAZ, CAPATAZ)
    os.chmod("/e", 0o711)
    # f: fuentes, las ve el que compila. b: programas, los deja el que compila. p: Python.
    for carpeta, uid, gid, modo in ("f", CAPATAZ, COMPILA, 0o750), ("b", COMPILA, COMPILA, 0o755), ("p", CAPATAZ, CAPATAZ, 0o755):
        os.mkdir("/e/" + carpeta)
        os.chmod("/e/" + carpeta, modo)
        os.chown("/e/" + carpeta, uid, gid)
    os.umask(0o022)
    responder = os.fdopen(os.dup(1), "w", buffering=1)
    print(json.dumps({"listo": True}), file=responder, flush=True)
    for linea in sys.stdin:
        p = json.loads(linea)
        for nombre, contenido in p.get("archivos", {}).items():
            os.makedirs(os.path.dirname("/e/" + nombre), exist_ok=True)
            with open("/e/" + nombre, "w", encoding="utf-8", errors="surrogatepass") as f:
                f.write(contenido)
        r = {}
        if "args" in p:
            try:
                r = correr(p)
            except OSError as e:
                matar_todo()
                r = {"codigo": -1, "motivo": "arranque", "ms": 0, "errores": base64.b64encode(str(e).encode()).decode()}
        print(json.dumps(r), file=responder, flush=True)


main()
