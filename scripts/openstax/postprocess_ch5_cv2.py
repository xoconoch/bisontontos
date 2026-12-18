#!/usr/bin/env python3
"""Limpieza de fórmulas y bloques del capítulo 5 (Calculus Vol. 2)."""
from __future__ import annotations

import argparse
import json
import re
from typing import Any

EXPLICIT: dict[str, dict[str, str]] = {
    # Ordinales en español.
    **{
        mid: {"katex": r"n\text{-ésimo}", "typst": 'n "-ésimo"'}
        for mid in ("m17", "m22", "m27", "m32", "m36", "m38", "m47", "m222", "m237", "m240", "m252")
    },
    "m101": {"katex": r"n\text{-ésimos}", "typst": 'n "-ésimos"'},
    "m352": {"katex": r"N\text{-ésima}", "typst": 'N "-ésima"'},
    "m811": {"katex": r"N\text{-ésima}", "typst": 'N "-ésima"'},
    # Listas y puntos suspensivos.
    "m45": {
        "katex": r"\left\{ 1, -\frac{1}{3}, \frac{1}{5}, -\frac{1}{7}, \ldots \right\}",
        "typst": "{1, -1/3, 1/5, -1/7, dots.h}",
    },
    "m117": {"katex": r"n = 2, 3, \ldots", "typst": "n = 2, 3, dots.h"},
    "m342": {"katex": r"k = 1, \ldots, 100", "typst": "k = 1, dots.h, 100"},
    # Unidades, porcentajes y moneda.
    "m100": {
        "katex": r"n^{1/n} = e^{\frac{1}{n}\ln n}",
        "typst": "n^(1/n) = e^(1/n ln n)",
    },
    "m152": {"katex": r"0.1\text{ L}", "typst": '0.1 " L"'},
    "m229": {"katex": r"M = 2{,}147{,}483{,}647", "typst": 'M = "2,147,483,647"'},
    "m835": {"katex": r"\pm 1", "typst": "plus.minus 1"},
    "m838": {"katex": r"\pm 1", "typst": "plus.minus 1"},
    "m863": {"katex": r"\pm 1", "typst": "plus.minus 1"},
    "m515": {"katex": r"N = 10, 20, \text{ y } 50", "typst": 'N = 10, 20, " y " 50'},
    # Pistas y fórmulas principales con extracción defectuosa.
    "m320": {"katex": r"\frac{1}{n 2^{n}}", "typst": "frac(1, n 2^n)"},
    "m334": {
        "katex": r"\frac{1}{n(n + 1)(n + 2)} = \frac{1}{2n} - \frac{1}{n + 1} + \frac{1}{2(n + 2)}",
        "typst": "frac(1, n(n + 1)(n + 2)) = frac(1, 2 n) - frac(1, n + 1) + frac(1, 2(n + 2))",
    },
    "m462": {
        "katex": r"\int_{N}^{\infty} f(t)\,dt",
        "typst": "integral_N^oo f(t) dif t",
    },
    "m470": {
        "katex": r"\int_{N + 1}^{\infty} f(x)\,dx < R_{N} < \int_{N}^{\infty} f(x)\,dx",
        "typst": "integral_(N + 1)^oo f(x) dif x < R_N < integral_N^oo f(x) dif x",
    },
    "m503": {
        "katex": r"\int_{n}^{2n} \frac{1}{t}\,dt",
        "typst": "integral_n^(2 n) frac(1, t) dif t",
    },
    "m509": {
        "katex": r"\frac{1}{k + 1} < \int_{k}^{k + 1} \frac{1}{x}\,dx",
        "typst": "1 / (k + 1) < integral_k^(k + 1) 1 / x dif x",
    },
    "m609": {"katex": r"p\text{-serie}", "typst": 'p "-serie"'},
    "m648": {
        "katex": r"x = {\sum\limits_{n = 2}^{\infty}\frac{b_{n}}{2^{n}}}\left( {b_{n} = 0\ \text{o}\ 1, \ b_{1} = 0} \right)",
        "typst": 'x = sum_(n = 2)^oo b_n / 2^n (b_n = 0 med "o" med 1, med b_1 = 0)',
    },
    "m649": {"katex": r"1\text{ kg}", "typst": '1 " kg"'},
    "m650": {
        "katex": r"\frac{1}{2}\text{ kg}, \frac{1}{4}\text{ kg}, \frac{1}{8}\text{ kg}",
        "typst": '1/2 " kg", 1/4 " kg", 1/8 " kg"',
    },
    "m651": {"katex": r"1\text{ kg}", "typst": '1 " kg"'},
    "m652": {"katex": r"0.1\text{ kg}", "typst": '0.1 " kg"'},
    "m653": {
        "katex": r"0.01\text{ kg}, 0.001\text{ kg}",
        "typst": '0.01 " kg", 0.001 " kg"',
    },
    "m666": {"katex": "d", "typst": "d"},
    "m669": {"katex": "d", "typst": "d"},
    "m760": {
        "katex": r"a_{n}^{+} = 0\ \text{si}\ a_{n} < 0",
        "typst": 'a_n^+ = 0 " si " a_n < 0',
    },
    "m761": {
        "katex": r"a_{n}^{-} = 0\ \text{si}\ a_{n} \geq 0",
        "typst": 'a_n^- = 0 " si " a_n >= 0',
    },
    "m782": {"katex": r"\left| R_{N} \right| \leq b_{N + 1}", "typst": "abs(R_N) <= b_(N + 1)"},
    "m789": {"katex": r"\left| R_{N} \right| \leq b_{N + 1}", "typst": "abs(R_N) <= b_(N + 1)"},
    "m804": {
        "katex": r"\frac{\pi^{2}}{12} = 1 - \frac{1}{2^{2}} + \frac{1}{3^{2}} - \frac{1}{4^{2}} + \cdots",
        "typst": "pi^2 / 12 = 1 - 1/2^2 + 1/3^2 - 1/4^2 + dots.h.c",
    },
    "m823": {
        "katex": r"1 + \frac{1}{3} + \frac{1}{5} - \frac{1}{2} - \frac{1}{4} - \frac{1}{6} + \frac{1}{7} + \frac{1}{9} + \frac{1}{11} - \frac{1}{8} - \frac{1}{10} - \frac{1}{12} + \cdots",
        "typst": "1 + 1/3 + 1/5 - 1/2 - 1/4 - 1/6 + 1/7 + 1/9 + 1/11 - 1/8 - 1/10 - 1/12 + dots.h.c",
    },
    "m957": {
        "katex": r"\lim_{n \to \infty} \left| \frac{a_{n + 1}}{a_{n}} \right| = p",
        "typst": "lim_(n arrow.r oo) abs(frac(a_(n + 1), a_n)) = p",
    },
    "m960": {
        "katex": r"\lim_{n \to \infty} \left| \frac{a_{n + 1}}{a_{n}} \right| = p",
        "typst": "lim_(n arrow.r oo) abs(frac(a_(n + 1), a_n)) = p",
    },
    "m963": {
        "katex": r"\left| \frac{a_{n + 1}}{a_{n}} \right| \leq (n + 1)^{p}",
        "typst": "abs(frac(a_(n + 1), a_n)) <= (n + 1)^p",
    },
    "m971": {
        "katex": r"\left| \frac{a_{n + 2}}{a_{n}} \right| \leq r < 1",
        "typst": "abs(frac(a_(n + 2), a_n)) <= r < 1",
    },
    # Fórmulas con alcance de sumatoria, paréntesis o radicales mal extraídos.
    "m312": {
        "katex": r"\sum\limits_{n = 1}^{\infty}\left( 2^{1/n} - 2^{1/(n + 1)} \right)",
        "typst": "sum_(n = 1)^oo (2^(1/n) - 2^(1/(n + 1)))",
    },
    "m313": {
        "katex": r"\sum\limits_{n = 1}^{\infty}\left( \frac{1}{n^{13}} - \frac{1}{(n + 1)^{13}} \right)",
        "typst": "sum_(n = 1)^oo (1 / n^13 - 1 / (n + 1)^13)",
    },
    "m318": {
        "katex": r"\sum\limits_{n = 2}^{\infty}\frac{\ln\left( 1 + \frac{1}{n} \right)}{\ln n \ln(n + 1)}",
        "typst": "sum_(n = 2)^oo frac(ln(1 + 1/n), ln n ln(n + 1))",
    },
    "m593": {
        "katex": r"\sum\limits_{n = 1}^{\infty}\sin\left( \frac{n\pi}{2} \right)",
        "typst": "sum_(n = 1)^oo sin((n pi)/2)",
    },
    "m600": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}^{2}", "typst": "sum_(n = 1)^oo a_n^2"},
    "m601": {"katex": r"\sum\limits_{n = 1}^{\infty}b_{n}^{2}", "typst": "sum_(n = 1)^oo b_n^2"},
    "m603": {
        "katex": r"\sum\limits_{n = 1}^{\infty}a_{n}b_{n} \leq \frac{1}{2}\left( \sum\limits_{n = 1}^{\infty}a_{n}^{2} + \sum\limits_{n = 1}^{\infty}b_{n}^{2} \right)",
        "typst": "sum_(n = 1)^oo a_n b_n <= 1/2 (sum_(n = 1)^oo a_n^2 + sum_(n = 1)^oo b_n^2)",
    },
    "m615": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}^{2}", "typst": "sum_(n = 1)^oo a_n^2"},
    "m616": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}^{2}", "typst": "sum_(n = 1)^oo a_n^2"},
    "m622": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}b_{n}", "typst": "sum_(n = 1)^oo a_n b_n"},
    "m627": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}b_{n}", "typst": "sum_(n = 1)^oo a_n b_n"},
    "m633": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}^{2}", "typst": "sum_(n = 1)^oo a_n^2"},
    "m749": {
        "katex": r"\sum\limits_{n = 1}^{\infty}\left( \frac{1}{2}\left( b_{3n - 2} + b_{3n - 1} \right) - b_{3n} \right)",
        "typst": "sum_(n = 1)^oo (1/2 (b_(3n - 2) + b_(3n - 1)) - b_(3n))",
    },
    "m768": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}b_{n}", "typst": "sum_(n = 1)^oo a_n b_n"},
    "m770": {"katex": r"\sum\limits_{n = 1}^{\infty}a_{n}b_{n}", "typst": "sum_(n = 1)^oo a_n b_n"},
    "m801": {
        "katex": r"\sum\limits_{n = 1}^{\infty}(-1)^{n - 1}b_{n}",
        "typst": "sum_(n = 1)^oo (-1)^(n - 1) b_n",
    },
    "m806": {
        "katex": r"12\sum\limits_{n = 1}^{\infty}\frac{(-1)^{n - 1}}{n^{2}}",
        "typst": "12 sum_(n = 1)^oo frac((-1)^(n - 1), n^2)",
    },
    "m850": {
        "katex": r"S = \sum\limits_{n = 0}^{\infty}(-1)^{n}b_{n}",
        "typst": "S = sum_(n = 0)^oo (-1)^n b_n",
    },
    "m851": {
        "katex": r"S = \sum\limits_{n = 0}^{\infty}(-1)^{n}2^{-n - 1}\sum\limits_{m = 0}^{n}\binom{n}{m}b_{n - m}",
        "typst": "S = sum_(n = 0)^oo (-1)^n 2^(-n - 1) sum_(m = 0)^n binom(n, m) b_(n - m)",
    },
    "m864": {
        "katex": r"\sum\limits_{n = 1}^{\infty}a_{n}s_{n} \rightarrow A",
        "typst": "sum_(n = 1)^oo a_n s_n arrow.r A",
    },
    "m868": {
        "katex": r"S_{n - 1} = \sum\limits_{k = 1}^{n - 1}a_{k}s_{k} < A",
        "typst": "S_(n - 1) = sum_(k = 1)^(n - 1) a_k s_k < A",
    },
}


def normalize_math(math: dict[str, dict[str, Any]]) -> None:
    missing = [mid for mid in EXPLICIT if mid not in math]
    if missing:
        raise RuntimeError(f"Faltan fórmulas esperadas: {missing}")

    for mid, spec in EXPLICIT.items():
        math[mid]["katex"] = spec["katex"]
        math[mid]["typst"] = spec["typst"]

    for mid, m in math.items():
        k = m["katex"]
        t = m["typst"]

        # Puntos suspensivos y palabras en inglés residuales.
        k = k.replace(r"\text{⋯}", r"\cdots")
        k = k.replace(r"\text{…}", r"\ldots")
        k = k.replace(r"\text{,…}", r", \ldots")
        k = k.replace(r"\text{and}", r"\text{y}")
        k = k.replace(r"\text{or}", r"\text{o}")
        k = k.replace(r"\text{if}", r"\text{si}")
        k = k.replace(r"\left.", "").replace(r"\right.", "")
        k = re.sub(r"\s+", " ", k).strip()

        t = t.replace('"⋯"', "dots.h.c")
        t = t.replace('"…"', "dots.h")
        t = t.replace('",…"', ", dots.h")
        t = t.replace('"and"', '"y"').replace('"or"', '"o"').replace('"if"', '"si"')
        t = t.replace("\\/", "/")
        t = re.sub(r"\s+", " ", t).strip()
        t = re.sub(r"\?\s*$", "", t).strip()
        k = re.sub(r"\?\s*$", "", k).strip()

        m["katex"] = k
        m["typst"] = t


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
    with open(args.source, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
    print(f"Fórmulas normalizadas: {len(doc['math'])}")


if __name__ == "__main__":
    main()
