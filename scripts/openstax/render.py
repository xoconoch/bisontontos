#!/usr/bin/env python3
"""Utilidades de renderizado para los ejercicios de OpenStax Calculus.

Convierte los bloques estructurados de `source/exercises.json` a:
- texto de origen con marcadores para traducción,
- cadenas Typst y KaTeX del enunciado traducido,
- tablas en ambos formatos.
"""
from __future__ import annotations

import json
import re
from typing import Any

# Metadatos bibliográficos oficiales de OpenStax Calculus Volume 1.
METADATOS_BASE = {
    "autores": "Gilbert Strang; Edwin “Jed” Herman",
    "titulo": "Calculus Volume 1",
    "edicion": "1.ª ed.",
    "editorial": "OpenStax",
    "anio": 2016,
    "url": "https://openstax.org/details/books/calculus-volume-1",
    "licencia": "CC BY-NC-SA 4.0",
    "url_licencia": "https://creativecommons.org/licenses/by-nc-sa/4.0/",
    "idioma_original": "en",
    "atribucion": "Traducción al español basada en la edición oficial de OpenStax",
}

METADATOS_POR_LIBRO = {
    "openstax-calculus-volume-1": METADATOS_BASE,
    "openstax-calculus-volume-2": {
        **METADATOS_BASE,
        "titulo": "Calculus Volume 2",
        "url": "https://openstax.org/details/books/calculus-volume-2",
    },
}

MATH_RE = re.compile(r"⟦(m\d+)⟧")
PLACEHOLDER_RE = re.compile(r"\{\{(TABLA:\d+|figura:[\w-]+)\}\}")

TABLE_TEXT_ES = {
    "Year": "Año",
    "Winner": "Ganador",
    "year": "Año",
    "winner": "Ganador",
}


def label_for(index: int, style: str | None) -> str:
    if style in ("a",):
        return chr(ord("a") + index) + "."
    if style in ("A",):
        return chr(ord("A") + index) + "."
    if style in ("i", "I"):
        roman = ["i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix", "x"]
        s = roman[index] if index < len(roman) else str(index + 1)
        return (s if style == "i" else s.upper()) + "."
    return f"{index + 1}."


def render_blocks_en(blocks: list[dict[str, Any]]) -> str:
    """Renderiza bloques de origen en texto legible con marcadores."""
    parts: list[str] = []
    table_counter = [0]
    for b in blocks:
        if b["type"] == "paragraph":
            parts.append(render_tokens_en(b["inlines"], table_counter))
        elif b["type"] == "list":
            lines = []
            for i, item in enumerate(b["items"]):
                prefix = "" if not b.get("ordered") else label_for(i, b.get("list_type")) + " "
                if not b.get("ordered"):
                    prefix = "- "
                lines.append(prefix + render_tokens_en(item, table_counter))
            parts.append("\n".join(lines))
        elif b["type"] == "table":
            table_counter[0] += 1
            parts.append(f"{{{{TABLA:{table_counter[0]}}}}}")
    return "\n\n".join(p for p in parts if p.strip())


def render_tokens_en(tokens: list[dict[str, Any]], table_counter: list[int] | None = None) -> str:
    out = []
    for t in tokens:
        if t["type"] == "text":
            out.append(t["text"].replace("−", "-"))
        elif t["type"] == "math":
            out.append("⟦" + t["math_id"] + "⟧")
        elif t["type"] == "figure":
            out.append("{{figura:" + t["fig_id"] + "}}")
    return "".join(out)


def collect_tables(blocks: list[dict[str, Any]]) -> dict[str, dict[str, Any]]:
    tables: dict[str, dict[str, Any]] = {}
    counter = 0
    for b in blocks:
        if b["type"] == "table":
            counter += 1
            tables[str(counter)] = b
    return tables


def tokens_to_typst_inline(
    tokens: list[dict[str, Any]], math: dict[str, dict[str, str]]
) -> str:
    out: list[str] = []
    for t in tokens:
        if t["type"] == "text":
            text = TABLE_TEXT_ES.get(t["text"], t["text"])
            out.append(escape_typst_text(text.replace("−", "-")))
        elif t["type"] == "math":
            m = math[t["math_id"]]
            mt = m["typst"]
            if t.get("display"):
                out.append("$ " + mt + " $")
            else:
                out.append("$" + mt + "$")
        elif t["type"] == "figure":
            out.append("{{figura:" + t["fig_id"] + "}}")
    return "".join(out)


def tokens_to_katex_inline(
    tokens: list[dict[str, Any]], math: dict[str, dict[str, str]]
) -> str:
    out: list[str] = []
    for t in tokens:
        if t["type"] == "text":
            text = TABLE_TEXT_ES.get(t["text"], t["text"])
            out.append(text.replace("−", "-"))
        elif t["type"] == "math":
            m = math[t["math_id"]]
            mk = m["katex"]
            if t.get("display"):
                out.append("\\[" + mk + "\\]")
            else:
                out.append("\\(" + mk + "\\)")
        elif t["type"] == "figure":
            out.append("{{figura:" + t["fig_id"] + "}}")
    return "".join(out)


def escape_typst_text(text: str) -> str:
    # Escapamos caracteres con significado en marcado Typst.
    out = []
    for ch in text:
        if ch in "\\#$*_@`<>":
            out.append("\\" + ch)
        else:
            out.append(ch)
    return "".join(out)


def _table_cell_typst(cell: list[dict[str, Any]], math: dict[str, dict[str, str]]) -> str:
    content = tokens_to_typst_inline(cell, math)
    return "[" + content + "]"


def render_table_typst(table: dict[str, Any], math: dict[str, dict[str, str]]) -> str:
    headers = table.get("headers") or []
    rows = table.get("rows") or []
    ncols = max([len(headers)] + [len(r) for r in rows] + [1])
    lines = [
        "#table(",
        f"  columns: {ncols},",
        "  align: center,",
    ]
    if headers:
        hcells = ", ".join(_table_cell_typst(c, math) for c in headers)
        lines.append(f"  table.header({hcells}),")
        lines.append("  table.hline(),")
    for row in rows:
        rcells = ", ".join(_table_cell_typst(c, math) for c in row)
        lines.append(f"  {rcells},")
    lines.append(")")
    return "\n".join(lines)


def _cell_katex(cell: list[dict[str, Any]], math: dict[str, dict[str, str]]) -> str:
    # Si la celda es sólo token de matemáticas, usar directamente KaTeX.
    if len(cell) == 1 and cell[0]["type"] == "math":
        return math[cell[0]["math_id"]]["katex"]
    pieces: list[str] = []
    for t in cell:
        if t["type"] == "text":
            text = TABLE_TEXT_ES.get(t["text"], t["text"]).replace("−", "-")
            if re.fullmatch(r"[0-9+\-.,/() ]*", text):
                pieces.append(text.strip())
            else:
                escaped = (
                    text.replace("\\", r"\\")
                    .replace("{", r"\{")
                    .replace("}", r"\}")
                    .replace("$", r"\$")
                    .replace("&", r"\&")
                    .replace("#", r"\#")
                    .replace("%", r"\%")
                    .replace("_", r"\_")
                )
                pieces.append(r"\text{" + escaped + "}")
        elif t["type"] == "math":
            pieces.append(math[t["math_id"]]["katex"])
        elif t["type"] == "figure":
            pieces.append("{{figura:" + t["fig_id"] + "}}")
    return "".join(pieces)


def render_table_katex(table: dict[str, Any], math: dict[str, dict[str, str]]) -> str:
    headers = table.get("headers") or []
    rows = table.get("rows") or []
    ncols = max([len(headers)] + [len(r) for r in rows] + [1])
    spec = "c" * ncols
    lines = [r"\[\begin{array}{" + spec + "}"]
    if headers:
        lines.append(" & ".join(_cell_katex(c, math) for c in headers) + r" \\ \hline")
    for i, row in enumerate(rows):
        cells = " & ".join(_cell_katex(c, math) for c in row)
        suffix = r" \\" if i < len(rows) - 1 else ""
        lines.append(cells + suffix)
    lines.append(r"\end{array}\]")
    return "\n".join(lines)


def render_statement_es(
    markup: str,
    mode: str,
    math: dict[str, dict[str, Any]],
    tables: dict[str, dict[str, Any]],
) -> str:
    """Convierte el enunciado traducido con marcadores a Typst o KaTeX."""
    assert mode in ("typst", "katex")

    # Sustituimos las tablas por centinelas para que el código Typst generado
    # no se escape como texto.
    rendered_tables: dict[str, str] = {}

    def protect_table(match: re.Match[str]) -> str:
        key = match.group(1).split(":", 1)[1]
        table = tables.get(key)
        if not table:
            return ""
        sentinel = f"\x00TABLE{key}\x00"
        if mode == "typst":
            rendered_tables[sentinel] = render_table_typst(table, math)
        else:
            rendered_tables[sentinel] = render_table_katex(table, math)
        return "\n\n" + sentinel + "\n\n"

    text = PLACEHOLDER_RE.sub(
        lambda m: protect_table(m) if m.group(1).startswith("TABLA:") else m.group(0),
        markup,
    )

    def math_typst(mid: str) -> str:
        m = math[mid]
        mt = m["typst"]
        if m.get("display"):
            return "$ " + mt + " $"
        return "$" + mt + "$"

    def math_katex(mid: str) -> str:
        m = math[mid]
        mk = m["katex"].replace("\n", " ")
        if m.get("display"):
            return "\\[" + mk + "\\]"
        return "\\(" + mk + "\\)"

    out_lines: list[str] = []
    for line in text.split("\n"):
        stripped = line.strip()
        if stripped in rendered_tables:
            out_lines.append(stripped)
            continue
        # Una fórmula sola en su propia línea se renderiza como bloque
        # centrado (display math) en ambos formatos.
        standalone = re.fullmatch(r"⟦(m\d+)⟧", stripped)
        if standalone:
            mid = standalone.group(1)
            if mode == "katex":
                mk = math[mid]["katex"].replace("\n", " ")
                out_lines.append("\\[" + mk + "\\]")
            else:
                out_lines.append("$ " + math[mid]["typst"] + " $")
            continue
        if mode == "katex":
            line2 = MATH_RE.sub(lambda m: math_katex(m.group(1)), line)
            line2 = re.sub(
                r"\{\{math:([^{}]+)\}\}",
                lambda m: "\\(" + m.group(1).strip() + "\\)",
                line2,
            )
            out_lines.append(line2)
        else:
            token_re = re.compile(
                r"⟦(m\d+)⟧|\{\{math:([^{}]+)\}\}|\{\{figura:[\w-]+\}\}"
            )
            pos = 0
            pieces: list[str] = []
            for m in token_re.finditer(line):
                pieces.append(escape_typst_text(line[pos : m.start()]))
                if m.group(1):
                    pieces.append(math_typst(m.group(1)))
                elif m.group(2):
                    pieces.append("$" + m.group(2).strip() + "$")
                else:
                    pieces.append(m.group(0))
                pos = m.end()
            pieces.append(escape_typst_text(line[pos:]))
            out_lines.append("".join(pieces))
    rendered = "\n".join(out_lines).strip()
    for sentinel, value in rendered_tables.items():
        rendered = rendered.replace(sentinel, "\n" + value + "\n")
    # Compacta líneas vacías múltiples sin eliminar saltos de párrafo.
    rendered = re.sub(r"\n{3,}", "\n\n", rendered)
    return rendered.strip()


def build_exercise_payload(
    src_ex: dict[str, Any],
    curated: dict[str, Any],
    math: dict[str, dict[str, Any]],
    figuras_subidas: dict[str, str] | None = None,
    book: str | None = None,
) -> dict[str, Any]:
    """Construye un elemento final de `{"ejercicios":[...]}`."""
    markup = curated["enunciado_es"]
    tables = collect_tables(src_ex["blocks"])
    typst = render_statement_es(markup, "typst", math, tables)
    katex = render_statement_es(markup, "katex", math, tables)

    # Figuras declaradas en el ejercicio.
    figs_es = curated.get("figuras_es") or {}
    figuras = []
    for fig in src_ex.get("figures", []):
        fid = fig["id"]
        entry: dict[str, Any] = {"id": fid}
        local_file = fig.get("local_file", "")
        if figuras_subidas and local_file in figuras_subidas:
            entry["figura_id"] = figuras_subidas[local_file]
        else:
            entry["url"] = fig.get("source_url") or fig.get("original_url")
        data = figs_es.get(fid) or {}
        entry["alt"] = data.get("alt") or fig.get("alt_en") or "Figura del ejercicio"
        if data.get("leyenda"):
            entry["leyenda"] = data["leyenda"]
        figuras.append(entry)

    ident = src_ex["identificacion"]
    seccion = ident["seccion"]
    numeros = [str(n) for n in ident["numeros_ejercicio"]]
    if seccion.startswith("review-"):
        prefijo = f"Review Exercises, capítulo {ident['capitulo']}, "
    else:
        prefijo = f"§{seccion}, "
    if len(numeros) == 1:
        ubicacion = prefijo + f"ejercicio {numeros[0]}"
    else:
        try:
            ints = [int(n) for n in numeros]
            if all(ints[i] == ints[i - 1] + 1 for i in range(1, len(ints))):
                etiqueta = f"ejercicios {numeros[0]}–{numeros[-1]}"
            else:
                etiqueta = "ejercicios " + ", ".join(numeros)
        except ValueError:
            etiqueta = "ejercicios " + ", ".join(numeros)
        ubicacion = prefijo + etiqueta
    metadatos = dict(METADATOS_POR_LIBRO.get(book or "", METADATOS_BASE))
    metadatos["ubicacion"] = ubicacion

    payload: dict[str, Any] = {
        "id_externo": src_ex["id_externo"],
        "identificacion": src_ex["identificacion"],
        "typst": typst,
        "katex": katex,
        "resumen": curated["resumen"],
        "pedagogico": curated["pedagogico"],
        "metadatos": {
            "autores": metadatos["autores"],
            "titulo": metadatos["titulo"],
            "edicion": metadatos["edicion"],
            "editorial": metadatos["editorial"],
            "anio": metadatos["anio"],
            "ubicacion": metadatos["ubicacion"],
            "url": metadatos["url"],
            "licencia": metadatos["licencia"],
            "url_licencia": metadatos["url_licencia"],
            "idioma_original": metadatos["idioma_original"],
            "atribucion": metadatos["atribucion"],
        },
    }
    if figuras:
        payload["figuras"] = figuras
    return payload
