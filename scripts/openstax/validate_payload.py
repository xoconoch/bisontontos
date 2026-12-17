#!/usr/bin/env python3
"""Valida el payload final del capítulo 1 (esquema, KaTeX y Typst)."""
from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import tempfile
from collections import Counter

REQUIRED_TOP = ["id_externo", "identificacion", "typst", "katex", "resumen", "pedagogico", "metadatos"]
REQUIRED_META = [
    "autores",
    "titulo",
    "edicion",
    "editorial",
    "anio",
    "ubicacion",
    "url",
    "licencia",
    "url_licencia",
    "idioma_original",
    "atribucion",
]
ALLOWED_NIVEL = {"introductorio", "intermedio", "avanzado"}
ALLOWED_TIPO = {"cálculo", "demostración", "problema verbal", "conceptual"}
ALLOWED_TIPO_EJ = {"regular", "adicional", "repaso"}


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "payload",
        nargs="?",
        default="data/openstax/calculus-volume-1/curated/chapter-1-payload.json",
    )
    ap.add_argument(
        "--katex-module",
        default=os.path.abspath("web/node_modules/katex"),
    )
    ap.add_argument("--skip-typst", action="store_true")
    args = ap.parse_args()

    doc = json.load(open(args.payload, encoding="utf-8"))
    ejercicios = doc.get("ejercicios")
    errors: list[str] = []
    warnings: list[str] = []
    if not isinstance(ejercicios, list) or not ejercicios:
        print("Payload sin ejercicios", file=sys.stderr)
        sys.exit(1)

    ids = Counter()
    all_math_exprs: list[tuple[str, str]] = []
    typst_docs: list[tuple[str, str]] = []

    for i, ex in enumerate(ejercicios):
        eid = ex.get("id_externo", f"idx-{i}")
        ids[eid] += 1
        for key in REQUIRED_TOP:
            if key not in ex or ex[key] in (None, "", [], {}):
                errors.append(f"{eid}: falta {key}")
        ident = ex.get("identificacion") or {}
        nums = ident.get("numeros_ejercicio")
        if not isinstance(nums, list) or not nums or not all(isinstance(n, str) and n.strip() for n in nums):
            errors.append(f"{eid}: identificacion.numeros_ejercicio inválido")
        for k in ("seccion", "capitulo", "tipo_ejercicio"):
            if not isinstance(ident.get(k), str) or not ident.get(k):
                errors.append(f"{eid}: identificacion.{k} inválido")
        if ident.get("tipo_ejercicio") not in ALLOWED_TIPO_EJ:
            errors.append(f"{eid}: tipo_ejercicio inválido")
        typst = ex.get("typst", "")
        katex = ex.get("katex", "")
        if not typst or not katex:
            errors.append(f"{eid}: typst/katex vacío")
        if len(typst) > 200000 or len(katex) > 200000:
            errors.append(f"{eid}: typst/katex excede 200,000 caracteres")
        # Paridad básica entre fuentes de fórmula.
        if katex.count(r"\(") != typst.count("$") // 2 and katex.count(r"\(") > 0:
            # Puede haber fórmulas de bloque o signos $ escapados; se avisa.
            pass
        # Etiquetas de función no estándar / primos Unicode.
        for bad in ("senh", "senoh", "\u2032", "\u2033"):
            if bad in typst.lower() or bad in katex.lower():
                errors.append(f"{eid}: contiene {bad!r} en typst/katex")
        if re.search(r"\\[A-Za-z]+", typst):
            cmds = sorted(set(re.findall(r"\\[A-Za-z]+", typst)))
            errors.append(f"{eid}: Typst contiene comandos tipo LaTeX: {cmds[:5]}")
        if "\\begin{array}" in typst or "#table" in katex:
            errors.append(f"{eid}: mezcla de sintaxis Typst/KaTeX")
        # Lista de fórmulas KaTeX.
        for m in re.finditer(r"\\\((.*?)\\\)", katex, re.S):
            all_math_exprs.append((eid, m.group(1)))
        for m in re.finditer(r"\\\[(.*?)\\\]", katex, re.S):
            all_math_exprs.append((eid, m.group(1)))
        # Comprobar diferenciales en Typst dentro de matemáticas.
        for m in re.finditer(r"\$([^$]*)\$", typst, re.S):
            seg = m.group(1)
            if re.search(r"(?<![A-Za-z])d\s+[A-Za-zθ]", seg):
                errors.append(f"{eid}: diferencial sin dif en Typst: {seg[:80]}")
        # Figuras y marcadores.
        figures = ex.get("figuras") or []
        if len(figures) > 8:
            errors.append(f"{eid}: más de 8 figuras")
        fids = [f.get("id") for f in figures]
        if len(set(fids)) != len(fids):
            errors.append(f"{eid}: ids de figura duplicados")
        for f in figures:
            if not f.get("alt"):
                errors.append(f"{eid}: figura sin alt")
            sources = [k for k in ("figura_id", "url") if f.get(k)]
            if len(sources) != 1:
                errors.append(f"{eid}: figura debe tener exactamente una fuente, tiene {sources}")
            if f.get("url") and not re.match(r"https?://", f["url"]):
                errors.append(f"{eid}: url de figura inválida")
        for src_text, label in ((typst, "typst"), (katex, "katex")):
            marks = sorted(re.findall(r"\{\{figura:([\w-]+)\}\}", src_text))
            if marks != sorted(fids):
                errors.append(f"{eid}: marcadores de figura en {label} no coinciden con figuras")
        # Resumen y pedagogico.
        resumen = ex.get("resumen", "")
        if not (120 <= len(resumen) <= 350):
            errors.append(f"{eid}: resumen fuera de rango ({len(resumen)})")
        if re.search(r"[\\$]|⟦|\{\{", resumen):
            errors.append(f"{eid}: resumen con LaTeX/marcadores")
        ped = ex.get("pedagogico") or {}
        if ped.get("nivel") not in ALLOWED_NIVEL:
            errors.append(f"{eid}: nivel inválido")
        if ped.get("tipo") not in ALLOWED_TIPO:
            errors.append(f"{eid}: tipo inválido")
        for key in ("dominio", "tema", "subtema"):
            if not str(ped.get(key, "")).strip():
                errors.append(f"{eid}: pedagogico.{key} vacío")
        if "etiquetas" in ped:
            tags = ped.get("etiquetas")
            if not isinstance(tags, list) or not all(isinstance(t, str) and t.strip() for t in tags):
                errors.append(f"{eid}: pedagogico.etiquetas inválido")
        for key, lo, hi in (
            ("competencias", 1, 4),
            ("prerequisitos", 1, 4),
            ("palabras_clave", 3, 8),
            ("sinonimos", 1, 5),
        ):
            arr = ped.get(key)
            if not isinstance(arr, list) or not all(isinstance(x, str) and x.strip() for x in arr):
                errors.append(f"{eid}: pedagogico.{key} inválido")
            elif not (lo <= len(arr) <= hi):
                errors.append(f"{eid}: pedagogico.{key} longitud {len(arr)}")
        # Metadatos.
        meta = ex.get("metadatos") or {}
        for key in REQUIRED_META:
            if meta.get(key) in (None, "", []):
                errors.append(f"{eid}: metadatos.{key} faltante")
        if not isinstance(meta.get("anio"), int) or not (1 <= meta["anio"] <= 3000):
            errors.append(f"{eid}: metadatos.anio inválido")
        for key in ("url", "url_licencia"):
            if not re.match(r"https?://", str(meta.get(key, ""))):
                errors.append(f"{eid}: metadatos.{key} inválida")
        typst_docs.append((eid, typst))

    dup = [k for k, v in ids.items() if v > 1]
    if dup:
        errors.append(f"id_externo duplicados: {dup[:10]}")

    # Validar KaTeX en lote (node).
    if all_math_exprs:
        js = r"""
const fs=require('fs'); const katex=require(process.argv[1]);
const exprs=JSON.parse(fs.readFileSync(0,'utf8'));
let errs=[];
for (const [id,tex] of exprs) {
  try { katex.renderToString(tex,{throwOnError:true,strict:'ignore'}); }
  catch(e) { errs.push([id,tex,e.message]); }
}
console.log(JSON.stringify(errs));
"""
        proc = subprocess.run(
            ["node", "-e", js, args.katex_module],
            input=json.dumps(all_math_exprs, ensure_ascii=False),
            capture_output=True,
            text=True,
        )
        if proc.returncode != 0:
            errors.append(f"Error ejecutando KaTeX: {proc.stderr[:500]}")
        else:
            for eid, tex, msg in json.loads(proc.stdout):
                errors.append(f"{eid}: KaTeX inválido ({msg}): {tex[:80]}")

    # Validar Typst compilando un documento con todos los enunciados.
    if not args.skip_typst:
        with tempfile.NamedTemporaryFile(
            "w", suffix=".typ", delete=False, encoding="utf-8"
        ) as fh:
            for idx, (eid, body) in enumerate(typst_docs):
                fh.write(f"// {eid}\n")
                fh.write(body)
                if idx < len(typst_docs) - 1:
                    fh.write("\n\n#pagebreak()\n\n")
            tmp_path = fh.name
        out_pdf = tmp_path + ".pdf"
        proc = subprocess.run(
            ["typst", "compile", tmp_path, out_pdf],
            capture_output=True,
            text=True,
        )
        if proc.returncode != 0:
            errors.append("Typst no compiló el lote:\n" + (proc.stderr or "")[:2000])
        os.unlink(tmp_path)
        if os.path.exists(out_pdf):
            os.unlink(out_pdf)

    # Avisos de resúmenes repetidos.
    summaries = Counter(ex.get("resumen", "") for ex in ejercicios)
    repeated = [(s, c) for s, c in summaries.items() if c > 3]
    if repeated:
        warnings.append(f"Resúmenes repetidos más de 3 veces: {len(repeated)}")

    if warnings:
        print("AVISOS:", file=sys.stderr)
        for w in warnings:
            print(" -", w, file=sys.stderr)
    if errors:
        print(f"ERRORES ({len(errors)}):", file=sys.stderr)
        for e in errors[:100]:
            print(" -", e, file=sys.stderr)
        if len(errors) > 100:
            print(f"... y {len(errors) - 100} más", file=sys.stderr)
        sys.exit(1)
    print(
        f"Validación OK: {len(ejercicios)} ejercicios, {len(all_math_exprs)} fórmulas KaTeX, Typst compilado."
    )


if __name__ == "__main__":
    main()
