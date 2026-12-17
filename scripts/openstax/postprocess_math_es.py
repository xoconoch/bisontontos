#!/usr/bin/env python3
"""Traducciones y limpieza de texto incrustado en fórmulas (capítulo 2)."""
from __future__ import annotations

import argparse
import json
import re


def translate_chapter2_math(katex: str, typst: str) -> tuple[str, str]:
    # Palabras en inglés dentro de fórmulas de funciones por partes.
    if r"\text{if}" in katex:
        katex = katex.replace(r"\text{if}", r"\text{si}")
    if '"if"' in typst:
        typst = typst.replace('"if"', '"si"')

    # Función de Dirichlet / racionales e irracionales.
    for en, es in (
        ("is irrational", "es irracional"),
        ("is rational", "es racional"),
        ("irrational", "irracional"),
        ("rational", "racional"),
    ):
        katex = katex.replace(r"\text{" + en + "}", r"\text{" + es + "}")
        typst = typst.replace('"' + en + '"', '"' + es + '"')

    # Otras palabras de enlace dentro de fórmulas.
    for en, es in (
        ("whenever", "siempre que"),
        ("where", "donde"),
    ):
        katex = katex.replace(r"\text{" + en + "}", r"\text{" + es + "}")
        typst = typst.replace('"' + en + '"', '"' + es + '"')

    katex = katex.replace(r"\text{coulombs (C)}", r"\text{culombios (C)}")
    typst = typst.replace('"coulombs (C)"', '"culombios (C)"')

    # "As x -> ..." (propiedades de gráficas) pasa a "cuando x -> ...".
    katex = re.sub(r"As~x", r"\\text{cuando } x", katex)
    typst = typst.replace("A s med x", '"cuando " x')

    # Artefactos de extracción con puntuación dentro de la fórmula.
    katex = katex.replace(r"m = 8\text{).}", "m = 8")
    typst = typst.replace('m = 8 ")."', "m = 8")
    katex = katex.replace(r"\right|.)}", r"\right|}")
    katex = katex.replace(r"t = 0.01\ \sec", r"t = 0.01\ \text{s}")
    typst = typst.replace("t = 0.01 med sec", 't = 0.01 med "s"')

    katex = re.sub(r"[?!]\s*$", "", katex).strip()
    typst = re.sub(r"[?!]\s*$", "", typst).strip()

    # Espacio entre el operador límite y la función que le sigue.
    if r"\underset" in katex and r"{\lim }" in katex:
        katex = katex.replace(r"{\lim }", r"{\lim }\,")
    katex = katex.replace(r"\operatorname{}", "").strip()
    typst = re.sub(r'\s*""$', "", typst).strip()

    return katex, typst


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "source",
        nargs="?",
        default="data/openstax/calculus-volume-1/chapter-2/source/exercises.json",
    )
    ap.add_argument("--chapter", default="2")
    args = ap.parse_args()
    doc = json.load(open(args.source, encoding="utf-8"))
    if args.chapter != "2":
        raise SystemExit("Por ahora solo se aplica al capítulo 2")
    changed = 0
    for mid, m in doc["math"].items():
        k, t = translate_chapter2_math(m["katex"], m["typst"])
        if k != m["katex"] or t != m["typst"]:
            m["katex"] = k
            m["typst"] = t
            changed += 1
    for e in doc.get("exercises", []):
        for b in e.get("blocks", []):
            if b.get("type") == "table":
                for cell in b.get("headers", []):
                    for t in cell:
                        if t.get("type") == "text" and t.get("text") == " (sec)":
                            t["text"] = " (s)"
    with open(args.source, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
    print(f"Fórmulas actualizadas: {changed}")


if __name__ == "__main__":
    main()
