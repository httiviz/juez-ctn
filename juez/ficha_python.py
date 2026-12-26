# Lo mismo que ficha.py, para una entrega en Python.
import ast, json, sys

arbol = ast.parse(open("/e/p/entrega.py", encoding="utf-8", errors="replace").read())
usa, funciones = {}, []


def nombres(nodo):
    r = set()
    for x in ast.walk(nodo):
        if isinstance(x, ast.Name) and isinstance(x.ctx, ast.Load):
            r.add(x.id)
        elif isinstance(x, ast.Attribute):
            r.add(x.attr)
    return sorted(r)


afuera = [x for x in arbol.body if not isinstance(x, (ast.FunctionDef, ast.ClassDef))]
usa["main"] = nombres(ast.Module(afuera, []))
for f in arbol.body:
    if isinstance(f, ast.FunctionDef):
        vuelve = any(isinstance(x, ast.Return) and x.value is not None for x in ast.walk(f))
        funciones.append({"nombre": f.name, "linea": f.lineno, "vuelve": {"k": "otro" if vuelve else "void"}})
        usa[f.name] = nombres(ast.Module(f.body, []))
print(json.dumps({"funciones": funciones, "usa": usa, "globales": []}))
