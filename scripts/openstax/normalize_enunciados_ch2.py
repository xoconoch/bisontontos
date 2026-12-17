#!/usr/bin/env python3
"""Normaliza incisos y variables en prosa de los lotes curados del capítulo 2."""
from __future__ import annotations

import argparse
import glob
import json
import os
import re

LABEL_RE = re.compile(r"(?<=\s)([a-h])\.\s+")


def clean_prev_line(prev: str) -> str:
    p = prev.rstrip()
    p = re.sub(r"[;,]\s*(?:y\s*)?$", "", p)
    p = re.sub(r"\s+y$", "", p)
    p = re.sub(r"[;,]$", "", p)
    return p.rstrip()


def repair_false_splits(text: str) -> str:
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
    text = repair_false_splits(text)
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
        if line.strip().startswith("{{") and line.strip().endswith("}}"):
            lines.append(line)
            continue
        expanded = LABEL_RE.sub(lambda m: "\n" + m.group(1) + ". ", line)
        lines.extend(expanded.split("\n"))

    out: list[str] = []
    for ln in lines:
        if out and re.match(r"^[a-h]\.\s", ln):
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


# Variables y funciones que se escriben en modo matemático en prosa.
# Se excluyen a, e, o, u, y minúsculas porque también son palabras españolas;
# se manejan con reemplazos contextuales.
VAR_RE = re.compile(
    r"(?<![A-Za-zÁÉÍÓÚáéíóúñÑ0-9_])"
    r"(b|c|d|f|g|h|k|m|p|q|r|s|t|v|x|"
    r"B|C|D|E|F|G|H|I|J|K|L|M|N|O|P|Q|R|S|T|U|V|W|X|Y|Z)"
    r"(?![A-Za-zÁÉÍÓÚáéíóúñÑ0-9_])"
)
UNIT_RE = re.compile(
    r"(?<![A-Za-zÁÉÍÓÚáéíóúñÑ0-9_])(\d[\d.,]*\s+(?:m|s|kg|km|cm|mm)\b(?:\s*/\s*s\b)?)"
)
MARKER_UNIT_RE = re.compile(r"(⟦m\d+⟧\s+(?:m|s|kg|km|cm|mm)\b)")
ROMAN_PROP_RE = re.compile(r"(?m)^(i{1,3}|iv|vi?)\.(?=\s)")
PLACEHOLDER_SPLIT_RE = re.compile(r"(⟦m\d+⟧|\{\{[^{}]+\}\})")


def normalize_variables(text: str) -> str:
    """Pone variables sueltas en modo matemático con {{math:...}}."""
    # Protege etiquetas de incisos y [T] para que no se tomen como variables.
    text = text.replace("[T]", "\x00BRACKET_T\x00")
    protected: list[str] = []

    def protect(match: re.Match[str]) -> str:
        idx = len(protected)
        protected.append(match.group(0))
        return f"\x00U{idx}\x00"

    # Unidades y etiquetas que no deben convertirse en variables.
    text = UNIT_RE.sub(protect, text)
    text = MARKER_UNIT_RE.sub(protect, text)
    text = ROMAN_PROP_RE.sub(protect, text)
    text = re.sub(
        r"(?m)^([a-h])\.",
        lambda m: f"\x00INCISO_{m.group(1)}\x00",
        text,
    )
    text = re.sub(
        r"(\b(?:inciso|parte|apartado|literal|opción)\s+)([a-h])\.",
        lambda m: m.group(1) + f"\x00INCISO_{m.group(2)}\x00",
        text,
        flags=re.I,
    )

    # Contextos concretos con letras que también son palabras o abreviaturas.
    replacements = [
        (r"\beje\s+x\b", "eje {{math:x}}"),
        (r"\beje\s+y\b", "eje {{math:y}}"),
        (r"\bejes\s+x\s+y\s+y\b", "ejes {{math:x}} y {{math:y}}"),
        (r"\bcoordenada\s+y\b", "coordenada {{math:y}}"),
        (r"\bcoordenada\s+x\b", "coordenada {{math:x}}"),
        (r"\bconstante\s+a\b", "constante {{math:a}}"),
        (r"\bvalor(?:es)?\s+a\s+y\s+b\b", "valor(es) {{math:a}} y {{math:b}}"),
        (r"\bvalores\s+a\s+y\s+b\b", "valores {{math:a}} y {{math:b}}"),
        (r"\bdonde\s+a\s+es\b", "donde {{math:a}} es"),
        (r"\bpara\s+a\s*,\s*", "para {{math:a}}, "),
        (r"\bpara\s+a\s+un\b", "para {{math:a}} un"),
        (r"\bpara\s+a\s+positivo\b", "para {{math:a}} positivo"),
        (r"\ba\s+es\s+un\b", "{{math:a}} es un"),
        (r"\ba\s+es\s+una\b", "{{math:a}} es una"),
        (r"\bvalores?\s+de\s+a\b", lambda m: m.group(0).replace(" a", " {{math:a}}")),
        (r"\bvariable\s+dependiente\s+y\b", "variable dependiente {{math:y}}"),
        (r"\bvariable\s+independiente\s+x\b", "variable independiente {{math:x}}"),
    ]
    for pat, rep in replacements:
        text = re.sub(pat, rep, text)

    parts = PLACEHOLDER_SPLIT_RE.split(text)
    out = []
    for part in parts:
        if not part or PLACEHOLDER_SPLIT_RE.fullmatch(part):
            out.append(part)
            continue
        out.append(VAR_RE.sub(lambda m: "{{math:" + m.group(1) + "}}", part))
    result = "".join(out)
    result = re.sub(
        r"\x00INCISO_([a-h])\x00",
        lambda m: m.group(1) + ".",
        result,
    )
    result = result.replace("\x00BRACKET_T\x00", "[T]")
    result = re.sub(
        r"\x00U(\d+)\x00",
        lambda m: protected[int(m.group(1))],
        result,
    )
    return result


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--parts-dir",
        default="data/openstax/calculus-volume-1/chapter-2/curated/parts",
    )
    args = ap.parse_args()

    changed = 0
    total = 0
    for path in sorted(glob.glob(os.path.join(args.parts_dir, "batch-*.json"))):
        doc = json.load(open(path, encoding="utf-8"))
        for e in doc["ejercicios"]:
            total += 1
            old = e["enunciado_es"]
            new = split_subparts(old)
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
