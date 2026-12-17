#!/usr/bin/env python3
"""Normaliza redacción singular y saltos de línea de incisos en los lotes curados."""
from __future__ import annotations

import argparse
import glob
import json
import os
import re

LABEL_RE = re.compile(r"(?<=\s)([a-h])\.\s+")


def fix_wording(sec: str, num: int, text: str) -> str:
    if sec == "1.1" and 28 <= num <= 35:
        text = text.replace(
            "determinar si cada una de las gráficas dadas representa una función",
            "determinar si la gráfica dada representa una función",
        )
        text = text.replace(
            "Supón que una gráfica continúa en ambos extremos",
            "Supón que la gráfica continúa en ambos extremos",
        )
        text = text.replace(
            "determina lo siguiente para cada gráfica:",
            "determina lo siguiente:",
        )
    if sec == "1.3" and 139 <= num <= 146:
        text = text.replace(
            "Simplifica cada expresión escribiéndola",
            "Simplifica la expresión escribiéndola",
        )
    if sec == "1.3" and 147 <= num <= 154:
        text = text.replace(
            "Verifica que cada ecuación sea una identidad.",
            "Verifica que la ecuación sea una identidad.",
        )
    if sec == "1.3" and 163 <= num <= 166:
        text = text.replace(
            "Cada gráfica es de la forma",
            "La gráfica es de la forma",
        )
    if sec == "1.4" and 207 <= num <= 215:
        text = text.replace(
            "Evalúa las funciones dadas. Da el valor exacto:",
            "Evalúa la expresión dada. Da el valor exacto:",
        )
    if sec == "1.5" and 233 <= num <= 238:
        text = text.replace(
            "Empareja la ecuación exponencial con la gráfica correcta.",
            "Empareja la gráfica con la ecuación exponencial correcta.",
        )
    if sec == "review-1" and num == 331:
        text = text.replace("b. determina", "b. Determina")
    return text


def clean_prev_line(prev: str) -> str:
    p = prev.rstrip()
    # Quita conjunción/puntuación de enlace antes de un inciso: "... y b. ..."
    p = re.sub(r"[;,]\s*(?:y\s*)?$", "", p)
    p = re.sub(r"\s+y$", "", p)
    p = re.sub(r"[;,]$", "", p)
    return p.rstrip()


def repair_false_splits(text: str) -> str:
    """Repara cortes hechos en 'inciso a.' o en la abreviatura 'a. m.'."""
    lines = text.split("\n")
    out: list[str] = []
    for ln in lines:
        if out and re.match(r"^[a-h]\.\s", ln):
            prev_idx = len(out) - 1
            while prev_idx >= 0 and not out[prev_idx].strip():
                prev_idx -= 1
            prev = out[prev_idx].rstrip() if prev_idx >= 0 else ""
            if re.search(
                r"\b(?:inciso|parte|apartado|literal|opción)\s*$", prev, re.I
            ) or re.match(r"^[ap]\.\s*m\.", ln):
                out[prev_idx] = prev + " " + ln.strip()
                continue
        out.append(ln)
    return "\n".join(out)


def split_subparts(text: str) -> str:
    """Pone cada inciso a., b., ... en su propia línea si venía en línea."""
    # Repara primero cortes previos erróneos (por ejemplo "inciso a." o "a. m.").
    text = repair_false_splits(text)

    # Protege referencias a incisos y abreviaturas de hora antes de dividir.
    protected: list[str] = []

    def protect(m: re.Match[str]) -> str:
        idx = len(protected)
        protected.append(m.group(0))
        return f"\x00PROT{idx}\x00"

    protected_text = re.sub(
        r"(?<![A-Za-z])(?:inciso|parte|apartado|literal|opción)\s+[a-h]\.(?=\s)",
        protect,
        text,
        flags=re.I,
    )
    protected_text = re.sub(r"(?<![A-Za-z])[ap]\.\s*m\.", protect, protected_text)

    raw_lines = protected_text.split("\n")
    lines: list[str] = []
    for line in raw_lines:
        # Evita tocar marcadores que pudieran ir solos en una línea.
        if line.strip().startswith("{{") and line.strip().endswith("}}"):
            lines.append(line)
            continue
        expanded = LABEL_RE.sub(lambda m: "\n" + m.group(1) + ". ", line)
        lines.extend(expanded.split("\n"))

    out: list[str] = []
    for ln in lines:
        if out and re.match(r"^[a-h]\.\s", ln):
            # Limpia la línea anterior si quedó terminando en "y" o ";" por
            # un inciso que venía en línea.
            idx = len(out) - 1
            while idx >= 0 and not out[idx].strip():
                idx -= 1
            if idx >= 0:
                out[idx] = clean_prev_line(out[idx])
        out.append(ln)

    result = "\n".join(out)
    for idx, original in enumerate(protected):
        result = result.replace(f"\x00PROT{idx}\x00", original)
    result = re.sub(r"[ \t]+\n", "\n", result)
    result = re.sub(r"\n{3,}", "\n\n", result)
    return result.strip()


VAR_RE = re.compile(
    r"(?<![A-Za-zÁÉÍÓÚáéíóúñÑ0-9_])"
    r"(f|g|h|p|r|t|v|x|C|D|H|M|N|P|S|V)"
    r"(?![A-Za-zÁÉÍÓÚáéíóúñÑ0-9_])"
)
PLACEHOLDER_SPLIT_RE = re.compile(r"(⟦m\d+⟧|\{\{[^{}]+\}\})")


def normalize_variables(text: str) -> str:
    """Pone variables sueltas en modo matemático con {{math:...}}."""
    # Casos contextuales que no conviene resolver con la regla general.
    text = re.sub(r"\bbase\s+e\b", "base {{math:e}}", text)
    text = re.sub(r",\s*b,\s*si existe", ", {{math:b}}, si existe", text)
    text = re.sub(r"\bmonto\s+A\b", "monto {{math:A}}", text)
    text = re.sub(r"\bángulo recto en C\b", "ángulo recto en {{math:C}}", text)
    text = re.sub(r"\bángulo en A\b", "ángulo en {{math:A}}", text)

    parts = PLACEHOLDER_SPLIT_RE.split(text)
    out = []
    for part in parts:
        if not part or PLACEHOLDER_SPLIT_RE.fullmatch(part):
            out.append(part)
            continue
        out.append(VAR_RE.sub(lambda m: "{{math:" + m.group(1) + "}}", part))
    return "".join(out)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--parts-dir",
        default="data/openstax/calculus-volume-1/curated/parts",
    )
    args = ap.parse_args()

    changed = 0
    total = 0
    for path in sorted(glob.glob(os.path.join(args.parts_dir, "batch-*.json"))):
        doc = json.load(open(path, encoding="utf-8"))
        for e in doc["ejercicios"]:
            total += 1
            ident = e.get("identificacion") or {}
            # La identificación está en el documento fuente, no en la parte;
            # la obtenemos del id_externo: ...-<seccion>-ej-<numero>.
            m = re.search(r"openstax-calculus-volume-1-(.+-)?(?:1-(\d)|review-1)-ej-(\d+)$", e["id_externo"])
            # Se calcula más abajo con el mapa real de secciones/números.
            eid = e["id_externo"]
            mm = re.search(r"openstax-calculus-volume-1-(1-\d|review-1)-ej-(\d+)$", eid)
            if not mm:
                mm = re.search(r"openstax-calculus-volume-1-1-(\d)-ej-(\d+)$", eid)
                sec = f"1.{mm.group(1)}" if mm else ""
                num = int(mm.group(2)) if mm else 0
            else:
                rawsec, rawNum = mm.group(1), int(mm.group(2))
                sec = "review-1" if rawsec == "review-1" else f"1.{rawsec[-1]}"
                num = rawNum
            old = e["enunciado_es"]
            new = fix_wording(sec, num, old)
            new = split_subparts(new)
            new = normalize_variables(new)
            if new != old:
                e["enunciado_es"] = new
                changed += 1
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(doc, fh, ensure_ascii=False, indent=2)
            fh.write("\n")
    print(f"Enunciados revisados: {total}; modificados: {changed}")


if __name__ == "__main__":
    main()
