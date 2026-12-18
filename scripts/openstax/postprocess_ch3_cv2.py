#!/usr/bin/env python3
"""Limpieza de fórmulas y bloques del capítulo 3 (Calculus Vol. 2)."""
from __future__ import annotations

import argparse
import copy
import json
import re
from typing import Any

EXPLICIT: dict[str, dict[str, str]] = {
    "m25": {"katex": r"\int \cos(\ln x)\,dx", "typst": "integral cos(ln x) dif x"},
    "m41": {"katex": r"\int_{0}^{1} e^{\sqrt{x}}\,dx", "typst": "integral_0^1 e^(sqrt(x)) dif x"},
    "m47": {"katex": r"\int_{0}^{1} x\cdot 5^{x}\,dx", "typst": "integral_0^1 x dot.op 5^x dif x"},
    "m51": {
        "katex": r"{\int x^{n}\sin x\,dx} = \underline{\hspace{2cm}}",
        "typst": "integral x^n sin x dif x = underline(quad quad quad)",
    },
    "m66": {"katex": r"y = 0, x = -1, x = 0", "typst": "y = 0, x = -1, x = 0"},
    "m70": {"katex": r"0 \leq x \leq 1", "typst": "0 <= x <= 1"},
    "m83": {
        "katex": r"\sin^{2}x + \underline{\hspace{2cm}} = 1",
        "typst": 'sin^2 x + underline(quad quad quad) = 1',
    },
    "m84": {
        "katex": r"\sec^{2}x - 1 = \underline{\hspace{2cm}}",
        "typst": "sec^2 x - 1 = underline(quad quad quad)",
    },
    "m85": {
        "katex": r"\sin^{2}x = \underline{\hspace{2cm}}",
        "typst": "sin^2 x = underline(quad quad quad)",
    },
    "m86": {
        "katex": r"\cos^{2}x = \underline{\hspace{2cm}}",
        "typst": "cos^2 x = underline(quad quad quad)",
    },
    "m110": {"katex": r"\int \sin ax\cos ax\,dx", "typst": "integral sin a x cos a x dif x"},
    "m122": {
        "katex": r"\int_{0}^{4\pi} \cos\left(\frac{x}{2}\right)\sin\left(\frac{x}{2}\right)\,dx",
        "typst": "integral_0^(4 pi) cos(x/2) sin(x/2) dif x",
    },
    "m126": {
        "katex": r"y = \sin x,\ y = \sin^{3}x,\ x = 0,\ \text{y}\ x = \frac{\pi}{2}",
        "typst": 'y = sin x, y = sin^3 x, x = 0, "y" x = pi / 2',
    },
    "m127": {
        "katex": r"y = \cos^{2}x,\ y = \sin^{2}x,\ x = -\frac{\pi}{4},\ \text{y}\ x = \frac{\pi}{4}",
        "typst": 'y = cos^2 x, y = sin^2 x, x = - pi / 4, "y" x = pi / 4',
    },
    "m141": {
        "katex": r"f(x)\cdot g(x) = \left\langle {f, g} \right\rangle = \int_{a}^{b} f\cdot g\,dx",
        "typst": "f(x) dot.op g(x) = ⟨f, g⟩ = integral_a^b f dot.op g dif x",
    },
    "m179": {
        "katex": r"x = \sinh\theta,\ x = \cosh\theta",
        "typst": "x = sinh theta, x = cosh theta",
    },
    "m180": {"katex": r"x = \tanh\theta", "typst": "x = tanh theta"},
    "m192": {"katex": r"\int_{-3}^{3}\sqrt{9 - x^{2}}\,dx", "typst": "integral_(-3)^3 sqrt(9 - x^2) dif x"},
    "m207": {
        "katex": r"y = x^{2},\ y = 0,\ x = 0,\ \text{y}\ x = \sqrt{2}",
        "typst": 'y = x^2, y = 0, x = 0, "y" x = sqrt(2)',
    },
    "m213": {
        "katex": r"y = \frac{2}{\sqrt{64 - 4x^{2}}},\ x = 0,\ y = 0,\ \text{y}\ x = 2",
        "typst": 'y = 2 / sqrt(64 - 4 x^2), x = 0, y = 0, "y" x = 2',
    },
    "m267": {
        "katex": r"\int \frac{1}{t - \sqrt[3]{t}}\,dt",
        "typst": "integral frac(1, t - root(3, t)) dif t",
    },
    "m268": {
        "katex": r"\int \frac{1}{\sqrt{x} + \sqrt[3]{x}}\,dx",
        "typst": "integral frac(1, sqrt(x) + root(3, x)) dif x",
    },
    "m282": {
        "katex": r"y = 0,\ x = 4,\ \text{y}\ x = 5",
        "typst": 'y = 0, x = 4, "y" x = 5',
    },
    "m283": {
        "katex": r"y = \frac{1}{x^{3} + 7x^{2} + 6x},\ x = 1,\ x = 7,\ \text{y}\ y = 0",
        "typst": 'y = frac(1, x^3 + 7 x^2 + 6 x), x = 1, x = 7, "y" y = 0',
    },
    "m285": {
        "katex": r"y = 0,\ x = 2,\ \text{y}\ x = 4",
        "typst": 'y = 0, x = 2, "y" x = 4',
    },
    "m286": {"katex": r"\int \frac{dx}{x^{3} + 1}", "typst": "integral frac(dif x, x^3 + 1)"},
    "m345": {
        "katex": r"y = \frac{5}{4 + 25x^{2}},\ x = 0,\ y = 0,\ \text{y}\ x = 4",
        "typst": 'y = frac(5, 4 + 25 x^2), x = 0, y = 0, "y" x = 4',
    },
    "m515": {
        "katex": r"f(x) = \begin{cases} 0 & \text{si } x < 0 \\ 7e^{-7x} & \text{si } x \geq 0 \end{cases}",
        "typst": 'f(x) = cases(0 & "si" x < 0, 7 e^(-7 x) & "si" x >= 0)',
    },
    "m535": {"katex": r"\Gamma(a) = \int_{0}^{\infty} e^{-y} y^{a - 1}\,dy", "typst": "Gamma(a) = integral_0^oo e^(-y) y^(a - 1) dif y"},
    "m536": {"katex": r"\Gamma(a) = (a - 1)\Gamma(a - 1)", "typst": "Gamma(a) = (a - 1) Gamma(a - 1)"},
    "m537": {"katex": r"\Gamma(a) = (a - 1)!", "typst": "Gamma(a) = (a - 1)!"},
}

NEW_MATH = {
    "m9000": {"katex": r"u = \sqrt{x}", "typst": "u = sqrt(x)", "display": False},
    "m9001": {"katex": r"t = x^{3}", "typst": "t = x^3", "display": False},
    "m9002": {"katex": r"x = u^{6}", "typst": "x = u^6", "display": False},
}


def normalize_math(math: dict[str, dict[str, Any]]) -> None:
    for mid, spec in EXPLICIT.items():
        if mid in math:
            math[mid]["katex"] = spec["katex"]
            math[mid]["typst"] = spec["typst"]
    for mid, spec in NEW_MATH.items():
        if mid not in math:
            math[mid] = dict(spec)

    diff_re = re.compile(
        r"(?<!\\,)(?<!\{)(?<!\\)d(?:x|y|t|u|v|s|r|z|w|\\theta|\\phi|\\psi|\\omega)\b"
    )
    for mid, m in math.items():
        if mid in EXPLICIT:
            continue
        k = m["katex"]
        t = m["typst"]
        k = k.replace(r"\text{and}", r"\text{y}").replace(r"\text{to}", r"\text{a}")
        k = k.replace(r"\text{Γ}", r"\Gamma")
        k = k.replace(r"\left.", "").replace(r"\right.", "")
        k = diff_re.sub(lambda mm: r"\," + mm.group(0), k)
        k = re.sub(r"([.?,;])\s*$", lambda mm: "" if mm.group(1) in ".?," else mm.group(1), k).strip()

        t = t.replace("\\/", "/")
        t = t.replace('"and"', '"y"').replace('"to"', '"a"')
        t = re.sub(r"\bmed\s+dif\b", "dif", t)
        t = re.sub(r"\s+", " ", t).strip()
        m["katex"] = k
        m["typst"] = t


def find_ex(doc: dict[str, Any], eid: str) -> dict[str, Any]:
    for e in doc["exercises"]:
        if e["id_externo"] == eid:
            return e
    raise KeyError(eid)


def rebuild_blocks(e: dict[str, Any]) -> None:
    blocks = copy.deepcopy(e["group_blocks"])
    blocks.extend(copy.deepcopy(e["problem_blocks"]))
    e["blocks"] = blocks


def fix_blocks(doc: dict[str, Any]) -> None:
    # Ejercicio 40: sacar la sugerencia incrustada en la fórmula.
    e = find_ex(doc, "openstax-calculus-volume-2-3-1-ej-40")
    e["problem_blocks"] = [
        {"type": "paragraph", "inlines": [{"type": "math", "math_id": "m41", "display": False}]},
        {
            "type": "paragraph",
            "inlines": [
                {"type": "text", "text": "Hint: let "},
                {"type": "math", "math_id": "m9000", "display": False},
                {"type": "text", "text": "."},
            ],
        },
    ]
    rebuild_blocks(e)

    # Ejercicio 61: separar con coma las dos ecuaciones de la región.
    e = find_ex(doc, "openstax-calculus-volume-2-3-1-ej-61")
    toks = e["problem_blocks"][0]["inlines"]
    for tok in toks:
        if tok.get("type") == "text" and tok.get("text") == " ":
            tok["text"] = ", "
            break
    rebuild_blocks(e)

    # Ejercicios 228 y 229: separar la sustitución de la integral.
    for n, mid_sub in [(228, "m9001"), (229, "m9002")]:
        e = find_ex(doc, f"openstax-calculus-volume-2-3-4-ej-{n}")
        m_int = "m267" if n == 228 else "m268"
        e["problem_blocks"] = [
            {
                "type": "paragraph",
                "inlines": [
                    {"type": "math", "math_id": m_int, "display": False},
                    {"type": "text", "text": ", with "},
                    {"type": "math", "math_id": mid_sub, "display": False},
                ],
            }
        ]
        rebuild_blocks(e)

    # Repaso 429-431: el contexto del Bugatti se extrajo dentro de 429.
    e429 = find_ex(doc, "openstax-calculus-volume-2-review-3-ej-429")
    moved = e429["problem_blocks"][1:]
    if moved:
        e429["problem_blocks"] = e429["problem_blocks"][:1]
        moved_figs = e429["figures"]
        e429["problem_figures"] = []
        e429["figures"] = []
        rebuild_blocks(e429)
        for n in (430, 431):
            e = find_ex(doc, f"openstax-calculus-volume-2-review-3-ej-{n}")
            e["group_blocks"] = copy.deepcopy(moved)
            e["group_figures"] = copy.deepcopy(moved_figs)
            e["figures"] = copy.deepcopy(moved_figs) + e.get("figures", [])
            rebuild_blocks(e)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "source",
        nargs="?",
        default="data/openstax/calculus-volume-2/source/exercises.json",
    )
    args = ap.parse_args()
    doc = json.load(open(args.source, encoding="utf-8"))
    normalize_math(doc["math"])
    fix_blocks(doc)
    with open(args.source, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
    print(f"Fórmulas normalizadas: {len(doc['math'])}")


if __name__ == "__main__":
    main()
