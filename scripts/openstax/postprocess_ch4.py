#!/usr/bin/env python3
"""Limpieza de fórmulas del capítulo 4 (OpenStax Calculus Vol. 1)."""
from __future__ import annotations

import argparse
import json
import re

EXPLICIT = {
    "m362": {
        "katex": "f, f', \\ \\text{y}\\ f''",
        "typst": "f, f', med \"y\" med f''",
    },
    "m454": {
        "katex": "+ \\text{ancho} +",
        "typst": "+ \"ancho\" +",
    },
    "m457": {
        "katex": "\\text{2 m por 4 m}",
        "typst": "\"2 m por 4 m\"",
    },
    "m465": {
        "katex": "\\text{8 ft a 6 ft}",
        "typst": "\"8 ft a 6 ft\"",
    },
    "m466": {
        "katex": "\\text{70 bpm, 80 bpm, luego 120 bpm}",
        "typst": "\"70 bpm, 80 bpm, luego 120 bpm\"",
    },
    "m356": {
        "katex": "[ 2\\pi, 0) \\cup (0, 2\\pi]",
        "typst": "[2 pi, 0) union (0, 2 pi]",
    },
    "m728": {
        "katex": "f'''(x) = \\cos x",
        "typst": "f'''(x) = cos x",
    },
    "m729": {
        "katex": "f'''(x) = 8e^{-2x} - \\sin x",
        "typst": "f'''(x) = 8 e^(-2 x) - sin x",
    },
}


def translate_chapter4_math(katex: str, typst: str) -> tuple[str, str]:
    katex = katex.replace(r"\text{and}", r"\text{y}")
    typst = typst.replace('"and"', '"y"')
    katex = katex.replace(r"\text{to}", r"\text{a}")
    typst = typst.replace('"to"', '"a"')

    # Signo de interrogación de extracción al final de una fórmula.
    katex = re.sub(r"\?\s*$", "", katex).strip()
    typst = re.sub(r"\?\s*$", "", typst).strip()

    # Primos como superíndice textual: H^{''} -> H'' y H^{'} -> H'.
    katex = katex.replace("^{'''}", "'''").replace("^{''}", "''").replace("^{'}", "'")
    katex = katex.replace(r"\operatorname{}", "").strip()
    typst = re.sub(r'\s*""$', "", typst).strip()
    return katex, typst


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "source",
        nargs="?",
        default="data/openstax/calculus-volume-1/chapter-4/source/exercises.json",
    )
    args = ap.parse_args()
    doc = json.load(open(args.source, encoding="utf-8"))
    changed = 0
    for mid, m in doc["math"].items():
        if mid in EXPLICIT:
            a = EXPLICIT[mid]
            if m["katex"] != a["katex"] or m["typst"] != a["typst"]:
                m["katex"], m["typst"] = a["katex"], a["typst"]
                changed += 1
            continue
        k, t = translate_chapter4_math(m["katex"], m["typst"])
        if k != m["katex"] or t != m["typst"]:
            m["katex"], m["typst"] = k, t
            changed += 1
    with open(args.source, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
    print(f"Fórmulas actualizadas: {changed}")


if __name__ == "__main__":
    main()
