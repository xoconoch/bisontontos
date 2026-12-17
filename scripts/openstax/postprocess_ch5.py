#!/usr/bin/env python3
"""Limpieza de fórmulas, tablas y bloques duplicados del capítulo 5."""
from __future__ import annotations

import argparse
import json
import re

TABLE_TEXT_ES = {
    "Decade": "Década",
    "Ppm/y": "ppm/año",
    "Starting Year": "Año inicial",
    "20-Year Change": "Cambio en 20 años",
    "10-Year Change": "Cambio en 10 años",
    "% Change/Year": "% de cambio/año",
    "Hour": "Hora",
    "Power": "Potencia",
    "Second": "Segundo",
    "Minutes": "Minutos",
    "Watts": "Vatios",
    "Taxable Income Range": "Rango de ingreso gravable",
    "The Tax Is …": "El impuesto es …",
    "… Of the Amount Over": "… Del monto que exceda",
    "Highway Speed Range (mph)": "Rango de velocidad en carretera (mph)",
    "Vehicles per Hour per Lane": "Vehículos por hora por carril",
    "Density Range (vehicles/mi)": "Rango de densidad (vehículos/mi)",
    "Unstable": "Inestable",
    "Year": "Año",
    "Population of Breeding Pairs of Bald Eagles": "Población de parejas reproductoras de águila calva",
    "Time (hr)": "Tiempo (h)",
    "Speed (mph)": "Velocidad (mph)",
    "0 (start)": "0 (inicio)",
    "Time (sec)": "Tiempo (s)",
    "Acceleration (mph/sec)": "Aceleración (mph/s)",
    "Hours Past Midnight": "Horas después de la medianoche",
    "No. of Burgers Sold": "Número de hamburguesas vendidas",
    "Speed (m/sec)": "Velocidad (m/s)",
    "5-Year Change ($)": "Cambio en 5 años ($)",
}

TABLE_VALUE_ES = {
    "$8925": "$8,925",
    "$8925–$36,250": "$8,925–$36,250",
    "1000": "1,000",
    "1000–1500": "1,000–1,500",
    "1050": "1,050",
    "1100": "1,100",
    "1125": "1,125",
    "1170": "1,170",
    "1188": "1,188",
    "1200": "1,200",
    "1500–1900": "1,500–1,900",
    "1875": "1,875",
    "1900–2100": "1,900–2,100",
    "3749": "3,749",
    "5094": "5,094",
    "6471": "6,471",
}

# Fórmulas que traían incrustada la pista o palabras en inglés.
HINT_MATH = {
    "m157": {
        "katex": r"\sin(-t)=-\sin t",
        "typst": "sin(-t) = - sin t",
    },
    "m175": {
        "katex": r"\sin t \geq \frac{2t}{\pi}",
        "typst": "sin t >= frac(2 t, pi)",
    },
    "m479": {
        "katex": r"\cos^{2}\theta = 1 - \sin^{2}\theta",
        "typst": "cos^2 theta = 1 - sin^2 theta",
    },
    "m481": {
        "katex": r"\sin^{2}\theta = 1 - \cos^{2}\theta",
        "typst": "sin^2 theta = 1 - cos^2 theta",
    },
    "m490": {
        "katex": r"\sin^{2}x + \cos^{2}x = 1",
        "typst": "sin^2 x + cos^2 x = 1",
    },
    "m593": {
        "katex": r"\int x\ln x\,dx = \frac{1}{2}\int x\ln(x^{2})\,dx",
        "typst": r"integral x ln x dif x = 1 / 2 integral x ln(x^2) dif x",
    },
    "m596": {
        "katex": r"u=\frac{1}{x}",
        "typst": "u = 1 / x",
    },
    "m598": {
        "katex": r"u=\sqrt{x}",
        "typst": "u = sqrt(x)",
    },
    "m687": {
        "katex": r"\sin(t+\pi)=-\sin t",
        "typst": "sin(t + pi) = - sin t",
    },
}

HINT_WRAP_AFTER = {
    "m157": ")",
    "m479": ")", "m481": ")", "m490": ")", "m593": ")",
    "m596": ".)", "m598": ".)",
    "m687": ")",
}


def wrap_token_list(toks: list[dict], *, add_close_after: str | None = None, close_after_last_math: bool = False) -> None:
    i = 0
    while i < len(toks):
        t = toks[i]
        if t.get("type") == "math" and t.get("math_id") in HINT_MATH:
            mid = t["math_id"]
            before = " (Hint: Set " if mid in ("m596", "m598") else " (Hint: "
            toks.insert(i, {"type": "text", "text": before})
            i += 1
            close = HINT_WRAP_AFTER.get(mid, "")
            if mid == "m175":
                # La pista de 108 abarca también el intervalo que sigue a este marcador.
                pass
            elif close:
                toks.insert(i + 1, {"type": "text", "text": close})
            i += 2
            continue
        i += 1


def fix_hint_blocks(blocks: list[dict]) -> None:
    for b in blocks:
        lists = []
        if b.get("type") == "paragraph":
            lists = [b["inlines"]]
        elif b.get("type") == "list":
            lists = b["items"]
        for toks in lists:
            # 108: la pista incluye el intervalo posterior.
            if any(t.get("type") == "math" and t.get("math_id") == "m175" for t in toks):
                if any(
                    t.get("type") == "text" and "(Hint:" in t.get("text", "")
                    for t in toks
                ):
                    continue
                out = []
                hint_open = False
                for t in toks:
                    if t.get("type") == "math" and t.get("math_id") == "m175":
                        out.append({"type": "text", "text": " (Hint: "})
                        out.append(t)
                        hint_open = True
                    else:
                        out.append(t)
                if hint_open:
                    out.append({"type": "text", "text": ")"})
                toks[:] = out
                continue
            if any(
                t.get("type") == "text" and "(Hint:" in t.get("text", "")
                for t in toks
            ):
                continue
            wrap_token_list(toks)


def translate_table(table: dict) -> None:
    for cell in table.get("headers", []):
        for t in cell:
            if t.get("type") == "text":
                txt = t["text"]
                if txt in TABLE_TEXT_ES:
                    t["text"] = TABLE_TEXT_ES[txt]
                elif txt in TABLE_VALUE_ES:
                    t["text"] = TABLE_VALUE_ES[txt]
                else:
                    t["text"] = re.sub(
                        r"\b1000\b", "1,000", txt
                    ) if txt.strip().isdigit() and int(txt) >= 1000 else txt
    for row in table.get("rows", []):
        for cell in row:
            for t in cell:
                if t.get("type") == "text":
                    txt = t["text"]
                    if txt in TABLE_TEXT_ES:
                        t["text"] = TABLE_TEXT_ES[txt]
                    elif txt in TABLE_VALUE_ES:
                        t["text"] = TABLE_VALUE_ES[txt]
                    else:
                        t["text"] = re.sub(
                            r"\b1000\b", "1,000", txt
                        ) if txt.strip().isdigit() and int(txt) >= 1000 and int(txt) not in range(1900, 2100) else txt


def fix_math(doc: dict) -> int:
    changed = 0
    for mid, spec in HINT_MATH.items():
        if mid in doc["math"]:
            for k, v in spec.items():
                if doc["math"][mid][k] != v:
                    doc["math"][mid][k] = v
                    changed += 1
    if "m178" in doc["math"]:
        doc["math"]["m178"] = {
            **doc["math"]["m178"],
            "katex": r"f(c) = f_{\text{prom}}",
            "typst": 'f(c)= f_("prom")',
        }
        changed += 1
    for mid in ("m690", "m691", "m693", "m785"):
        if mid in doc["math"]:
            m = doc["math"][mid]
            k = m["katex"].replace(r"\text{and}", r"\text{y}")
            t = m["typst"].replace('"and"', '"y"')
            if k != m["katex"] or t != m["typst"]:
                m["katex"], m["typst"] = k, t
                changed += 1
    if "m666" in doc["math"]:
        doc["math"]["m666"] = {
            **doc["math"]["m666"],
            "katex": r"\ln xy = \ln x + \ln y",
            "typst": "ln x y = ln x + ln y",
        }
        if "m9001" not in doc["math"]:
            doc["math"]["m9001"] = {
                "katex": "x, y > 0",
                "typst": "x, y > 0",
                "display": False,
            }
        changed += 1
    explicit = {
        "m296": {"katex": "F'", "typst": "F'"},
        "m368": {"katex": "(t=9)", "typst": "(t = 9)"},
    }
    for mid, spec in explicit.items():
        if mid in doc["math"]:
            for k, v in spec.items():
                if doc["math"][mid][k] != v:
                    doc["math"][mid][k] = v
                    changed += 1
    # Fórmulas que perdieron el diferencial o el formato al extraerse.
    explicit_full = {
        "m295": {"katex": "F'(2)", "typst": "F'(2)"},
        "m461": {
            "katex": r"\frac{d}{dx}(g \circ h)(x) = g'(h(x))h'(x)",
            "typst": "frac(dif, dif x) (g compose h)(x) = g'(h(x)) h'(x)",
        },
        "m594": {
            "katex": r"\int x^{2}\ln(x^{2})\,dx",
            "typst": "integral x^2 ln(x^2) dif x",
        },
        "m694": {
            "katex": r"\int_{-3}^{5}\frac{1}{2\sqrt{2\pi}}e^{-(x-1)^{2}/8}\,dx",
            "typst": "integral_(- 3)^5 frac(1, 2 sqrt(2 pi)) e^(-(x - 1)^2 / 8) dif x",
        },
        "m780": {
            "katex": r"{\int_{a}^{b}{f(x)\,dx}}",
            "typst": "integral_a^b f(x) dif x",
        },
        "m784": {
            "katex": r"{\int_{a}^{b}{f(x)\,dx}} \leq {\int_{a}^{b}{g(x)\,dx}}",
            "typst": "integral_a^b f(x) dif x <= integral_a^b g(x) dif x",
        },
    }
    for mid, spec in explicit_full.items():
        if mid in doc["math"]:
            for k, v in spec.items():
                if doc["math"][mid][k] != v:
                    doc["math"][mid][k] = v
                    changed += 1

    diff_re = re.compile(
        r"(?<!\\,)(?<!\{)(?<!\\)d(?:x|y|t|u|v|s|r|z|w|\\theta|\\phi|\\psi|\\omega)\b"
    )
    for m in doc["math"].values():
        k = m["katex"]
        t = m["typst"]
        old_k, old_t = k, t
        k = k.replace(r"\left.", "").replace(r"\right.", "")
        k = diff_re.sub(lambda mm: r"\," + mm.group(0), k)
        t = t.replace(r"\/", "/")
        t = re.sub(r"\bmed\s+dif\b", "dif", t)
        t = re.sub(r"(?<![\s])dif\b", " dif", t)
        t = re.sub(r"\s+", " ", t).strip()
        k = re.sub(r"\?\s*$", "", k).strip()
        t = re.sub(r"\?\s*$", "", t).strip()
        if k != old_k or t != old_t:
            m["katex"], m["typst"] = k, t
            changed += 1
    return changed


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "source",
        nargs="?",
        default="data/openstax/calculus-volume-1/chapter-5/source/exercises.json",
    )
    args = ap.parse_args()
    doc = json.load(open(args.source, encoding="utf-8"))
    changed_math = fix_math(doc)

    for ex in doc["exercises"]:
        # Corrige la pista de 108 y las demás pistas incrustadas en todas las copias de bloques.
        for key in ("blocks", "group_blocks", "problem_blocks"):
            if key in ex:
                fix_hint_blocks(ex[key])
        # 384: saca la condición "for x, y > 0" fuera de la fórmula principal.
        for key in ("blocks", "group_blocks", "problem_blocks"):
            blocks = ex.get(key) or []
            for b in blocks:
                if b.get("type") != "paragraph":
                    continue
                toks = b["inlines"]
                for i, t in enumerate(toks):
                    if t.get("type") == "math" and t.get("math_id") == "m666":
                        if not any(
                            x.get("type") == "math" and x.get("math_id") == "m9001"
                            for x in toks
                        ):
                            toks[i + 1 : i + 1] = [
                                {"type": "text", "text": " for "},
                                {"type": "math", "math_id": "m9001", "display": False},
                            ]
                        break

        # 249-251: elimina el bloque/tabla duplicado que dejó el HTML de origen.
        if ex["identificacion"]["numeros_ejercicio"][0] in ("249", "250", "251"):
            for key in ("blocks", "group_blocks"):
                blocks = ex.get(key)
                if not blocks:
                    continue
                dup_para = None
                for idx, b in enumerate(blocks):
                    if b.get("type") == "paragraph":
                        txt = "".join(
                            t.get("text", "")
                            for t in b.get("inlines", [])
                            if t.get("type") == "text"
                        )
                        if "For the following exercises" in txt and "As a car accelerates" in txt:
                            dup_para = idx
                            break
                if dup_para is not None:
                    # Quita el párrafo duplicado y la siguiente tabla inmediata.
                    del blocks[dup_para]
                    if dup_para < len(blocks) and blocks[dup_para].get("type") == "table":
                        del blocks[dup_para]

        # Traduce encabezados y valores textuales de todas las tablas.
        for key in ("blocks", "group_blocks", "problem_blocks"):
            for b in ex.get(key) or []:
                if b.get("type") == "table":
                    translate_table(b)

    with open(args.source, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
    print(f"Fórmulas actualizadas: {changed_math}")


if __name__ == "__main__":
    main()
