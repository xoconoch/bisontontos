#!/usr/bin/env python3
"""Limpieza de fórmulas y tablas del capítulo 3 (OpenStax Calculus Vol. 1)."""
from __future__ import annotations

import argparse
import json
import re


TABLE_TEXT_ES = {
    "Slope ": "Pendiente ",
    "Time (seconds)": "Tiempo (segundos)",
    "Height (meters)": "Altura (metros)",
    "Years since 1800": "Años desde 1800",
    "Population (millions)": "Población (millones)",
    "Time after dropping (s)": "Tiempo desde que se soltó (s)",
    "Position (m)": "Posición (m)",
    "Population of snowshoe hare (thousands)": "Población de liebre americana (miles)",
    "Population of lynx (hundreds)": "Población de lince (cientos)",
    "Years since 1790": "Años desde 1790",
    "Population": "Población",
    "Hours after Midnight, August 26": "Horas después de la medianoche, 26 de agosto",
    "Wind Speed (mph)": "Velocidad del viento (mph)",
}


def translate_chapter3_math(katex: str, typst: str) -> tuple[str, str]:
    # Palabras de enlace dentro de fórmulas.
    katex = katex.replace(r"\text{and}", r"\text{y}")
    typst = typst.replace('"and"', '"y"')
    katex = katex.replace(r"\text{to}", r"\text{a}")
    typst = typst.replace('"to"', '"a"')

    # Signo de interrogación de extracción al final de una fórmula.
    katex = re.sub(r"\?\s*$", "", katex).strip()
    typst = re.sub(r"\?\s*$", "", typst).strip()

    # Primos como superíndice textual: H^{''} -> H'' y H^{'} -> H'.
    katex = katex.replace("^{''}", "''").replace("^{'}", "'")
    katex = katex.replace(r"\operatorname{}", "").strip()
    typst = re.sub(r'\s*""$', "", typst).strip()
    return katex, typst


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "source",
        nargs="?",
        default="data/openstax/calculus-volume-1/chapter-3/source/exercises.json",
    )
    args = ap.parse_args()
    doc = json.load(open(args.source, encoding="utf-8"))
    changed_math = 0
    for _mid, m in doc["math"].items():
        k, t = translate_chapter3_math(m["katex"], m["typst"])
        if k != m["katex"] or t != m["typst"]:
            m["katex"] = k
            m["typst"] = t
            changed_math += 1

    changed_tables = 0
    for e in doc.get("exercises", []):
        for b in e.get("blocks", []):
            if b.get("type") != "table":
                continue
            for cell in b.get("headers", []) + [
                c for row in b.get("rows", []) for c in row
            ]:
                for tok in cell:
                    if tok.get("type") == "text" and tok.get("text") in TABLE_TEXT_ES:
                        tok["text"] = TABLE_TEXT_ES[tok["text"]]
                        changed_tables += 1
    with open(args.source, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
    print(f"Fórmulas actualizadas: {changed_math}; celdas de tabla traducidas: {changed_tables}")


if __name__ == "__main__":
    main()
