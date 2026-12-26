# Corre adentro del contenedor. Le pregunta al compilador qué hay en una entrega en C: qué
# funciones tiene, con qué tipos, y a quién nombra cada una. Es exacto donde leer el código como
# texto se equivoca: macros, punteros a función, #if 0, typedef.
import json, re, subprocess, sys

FUENTE, OBJETO = "entrega.c", "/e/b/ficha.o"


def correr(*args):
    r = subprocess.run(args, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    if r.returncode:
        sys.exit(1)
    return r.stdout.decode("utf-8", "replace")


# Sin optimizar, y con cada función en su sección: las referencias de cada sección dicen a quién usa.
correr("/usr/bin/gcc", sys.argv[1], "-O0", "-g", "-w", "-fno-builtin", "-D__NO_CTYPE", "-fpermissive", "-ffunction-sections",
       "-fdata-sections", "-fno-pie", "-fcallgraph-info", "-isystem", "/e/f/windows", "-c", FUENTE, "-o", OBJETO)

usa, seccion = {}, None
nombre_de = lambda s: re.sub(r"^\.(?:text\.(?:startup\.|unlikely\.|exit\.)?|data\.rel\.ro\.local\.|data\.rel\.local\.|data\.rel\.ro\.|data\.rel\.|data\.|bss\.|rodata\.)", "", s)
for l in correr("/usr/bin/objdump", "-r", OBJETO).splitlines():
    if m := re.match(r"RELOCATION RECORDS FOR \[(.*)\]", l):
        s = m[1]
        seccion = None if re.match(r"\.(debug|eh_frame|note|comment)", s) else usa.setdefault(nombre_de(s), set())
    elif seccion is not None and (m := re.match(r"[0-9a-f]+ \S+\s+(\S+)", l)):
        seccion.add(nombre_de(re.sub(r"[+-]0x[0-9a-f]+$", "", m[1])))

# Una función static que se llama a sí misma no deja referencia: eso lo cuenta el grafo de gcc.
with open(OBJETO.replace(".o", ".ci"), errors="replace") as f:
    for a, b in re.findall(r'edge: \{ sourcename: "([^"]*)" targetname: "([^"]*)"', f.read()):
        if a == b:
            usa.setdefault(a.split(":")[-1], set()).add(a.split(":")[-1])

# La información de depuración, como un árbol: {número: (etiqueta, atributos, hijos)}
nodos, pila = {}, []
for l in correr("/usr/bin/objdump", "--dwarf=info", OBJETO).splitlines():
    if m := re.match(r" <([0-9a-f]+)><([0-9a-f]+)>: Abbrev Number: \d+ \((DW_TAG_\w+)\)", l):
        hondo, yo = int(m[1], 16), (m[3][7:], {}, [])
        nodos[m[2]] = yo
        del pila[hondo:]
        if pila:
            pila[-1][2].append(yo)
        pila.append(yo)
    elif pila and (m := re.match(r"\s+<[0-9a-f]+>\s+DW_AT_(\w+)\s*: (.*)", l)):
        v = re.sub(r"^\(indirect (?:line )?string, offset: (?:0x)?[0-9a-f]+\): ", "", m[2]).strip()
        pila[-1][1][m[1]] = v

numero = lambda v: int(v.split()[0], 0) if v and re.match(r"-?(0x[0-9a-f]+|\d+)\b", v) else None


def tipo(ref, hondo=0):
    """Describe un tipo: {"k": clase, "n": nombre, "b": bytes, "de": a qué apunta, "d": medidas}"""
    if ref is None:
        return {"k": "void"}
    n = nodos.get(ref.strip("<>").removeprefix("0x"))
    if n is None or hondo > 8:
        return {"k": "otro"}
    que, a, hijos = n
    sigue = a.get("type")
    if que in ("typedef", "const_type", "volatile_type", "restrict_type", "atomic_type"):
        r = tipo(sigue, hondo + 1)
        if que == "typedef" and r["k"] == "struct" and not r["n"]:
            r["n"] = a.get("name", "")
        return r
    b = numero(a.get("byte_size"))
    if que == "base_type":
        nombre, clase = a.get("name", ""), numero(a.get("encoding"))
        k = "bool" if clase == 2 else "dec" if clase == 4 else "char" if nombre == "char" else "int" if clase in (5, 6, 7, 8) else "otro"
        return {"k": k, "n": nombre, "b": b}
    if que == "pointer_type":
        return {"k": "ptr", "b": 8, "de": tipo(sigue, hondo + 1)}
    if que == "enumeration_type":
        return {"k": "int", "n": "int", "b": b}
    if que == "array_type":
        medidas = []
        for etiqueta, x, _ in hijos:
            if etiqueta == "subrange_type":
                tope = numero(x.get("upper_bound"))
                medidas.append(numero(x.get("count")) or (0 if tope is None or "block" in x["upper_bound"] else tope + 1))
        return {"k": "vec", "de": tipo(sigue, hondo + 1), "d": medidas}
    if que in ("structure_type", "union_type"):
        r = {"k": "struct", "n": a.get("name", ""), "b": b}
        if hondo < 4:
            r["campos"] = [{"n": x.get("name", ""), "o": numero(x.get("data_member_location")) or 0, "t": tipo(x.get("type"), hondo + 2)}
                           for etiqueta, x, _ in hijos if etiqueta == "member"]
        return r
    return {"k": "otro"}


funciones = []
for que, a, hijos in list(nodos.values()):
    if que != "subprogram" or "declaration" in a or "low_pc" not in a:
        continue
    if "specification" in a or "abstract_origin" in a:
        a = {**nodos.get((a.get("specification") or a["abstract_origin"]).strip("<>").removeprefix("0x"), ("", {}, []))[1], **a}
    if a.get("artificial") or "name" not in a:
        continue
    funciones.append({
        "nombre": a["name"], "linea": numero(a.get("decl_line")) or 0, "static": "external" not in a, "proto": "prototyped" in a,
        "vuelve": tipo(a.get("type")), "recibe": [tipo(x.get("type")) for e, x, _ in hijos if e == "formal_parameter"],
        "nombres": [x.get("name", "") for e, x, _ in hijos if e == "formal_parameter"]})

globales = [a["name"] for que, a, _ in next((n[2] for n in nodos.values() if n[0] == "compile_unit"), []) if que == "variable" and "declaration" not in a and "name" in a]
print(json.dumps({"funciones": funciones, "usa": {k: sorted(v) for k, v in usa.items()}, "globales": sorted(set(globales))}))
