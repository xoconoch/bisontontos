#!/usr/bin/env python3
"""Extrae ejercicios de OpenStax a partir de copias HTML locales.

Uso:
  python3 scripts/openstax/extract.py \
    --html-dir data/openstax/calculus-volume-1/html \
    --out data/openstax/calculus-volume-1/source/exercises.json \
    --slug-prefix openstax-calculus-volume-1

El HTML y las figuras deben haberse descargado antes una sola vez (ver
scripts/openstax/download_book.sh). Este script no accede a la red.
"""
from __future__ import annotations

import argparse
import glob
import json
import os
import re
import subprocess
import sys
from copy import deepcopy
from shutil import which
from typing import Any

from bs4 import BeautifulSoup, NavigableString, Tag

PANDOC = os.environ.get("PANDOC") or "pandoc"

# Rangos explícitos de los conjuntos de instrucciones del capítulo 1.
# OpenStax no envuelve cada conjunto en un contenedor DOM: las instrucciones
# "For the following exercises..." aplican solo a un rango de numeración y
# luego puede haber ejercicios independientes sin instrucción general.
CHAPTER1_GROUP_RANGES: dict[str, list[tuple[int, int]]] = {
    "1.1": [(1, 6), (7, 13), (14, 21), (22, 27), (28, 35), (36, 41), (42, 48)],
    "1.2": [
        (59, 66),
        (67, 74),
        (75, 82),
        (83, 87),
        (88, 89),
        (90, 91),
        (92, 93),
        (94, 97),
        (98, 102),
    ],
    "1.3": [
        (113, 117),
        (118, 122),
        (123, 128),
        (129, 134),
        (135, 138),
        (139, 146),
        (147, 154),
        (155, 162),
        (163, 166),
        (167, 172),
    ],
    "1.4": [(183, 188), (189, 194), (195, 198), (199, 206), (207, 215)],
    "1.5": [
        (229, 232),
        (233, 238),
        (239, 245),
        (246, 253),
        (254, 263),
        (264, 269),
        (270, 275),
        (276, 283),
        (284, 291),
        (292, 297),
    ],
    "review-1": [
        (310, 313),
        (314, 317),
        (318, 319),
        (320, 321),
        (322, 323),
        (324, 325),
        (326, 327),
        (328, 329),
        (331, 332),
        (333, 334),
        (335, 336),
    ],
}


def group_index_for(section: str, numero: str) -> int | None:
    try:
        n = int(numero)
    except ValueError:
        return None
    ranges = CHAPTER1_GROUP_RANGES.get(section)
    if not ranges:
        return None
    for idx, (start, end) in enumerate(ranges, start=1):
        if start <= n <= end:
            return idx
    return None


def find_pandoc() -> str:
    p = which(PANDOC)
    if p:
        return p
    for cand in sorted(glob.glob("/nix/store/*pandoc*/bin/pandoc")):
        return cand
    raise RuntimeError("No se encontró pandoc")


def clean_math_tag(math_tag: Tag) -> str:
    """Devuelve el MathML de presentación sin la anotación duplicada."""
    m = deepcopy(math_tag)
    for ann in m.select("annotation-xml, annotation"):
        ann.decompose()
    return str(m)


class MathRegistry:
    def __init__(self) -> None:
        self.raw: dict[str, tuple[str, str]] = {}
        self.counter = 0

    def add(self, math_tag: Tag) -> dict[str, Any]:
        mid = f"m{self.counter}"
        self.counter += 1
        display = math_tag.get("display") == "block"
        self.raw[mid] = (clean_math_tag(math_tag), "block" if display else "inline")
        return {"type": "math", "math_id": mid, "display": display}


def figure_token(
    img: Tag,
    *,
    figures: list[dict[str, Any]],
    figure_by_src: dict[str, dict[str, Any]],
) -> dict[str, Any]:
    src = img.get("src") or img.get("data-original-src") or ""
    original = img.get("data-original-src") or src
    key = src or original
    if key in figure_by_src:
        return {"type": "figure", "fig_id": figure_by_src[key]["id"]}
    fig_id = f"fig-{len(figures) + 1}"
    filename = key.rstrip("/").split("/")[-1]
    fig = {
        "id": fig_id,
        "source_url": ("https://openstax.org" + src) if src.startswith("/") else src,
        "original_url": ("https://openstax.org" + original)
        if original.startswith("/")
        else original,
        "local_file": filename,
        "alt_en": (img.get("alt") or "").strip(),
        "width": img.get("width"),
        "height": img.get("height"),
    }
    figures.append(fig)
    figure_by_src[key] = fig
    return {"type": "figure", "fig_id": fig_id}


def inline_tokens(
    el: Tag | NavigableString | None,
    *,
    figures: list[dict[str, Any]],
    figure_by_src: dict[str, dict[str, Any]],
    registry: MathRegistry,
) -> list[dict[str, Any]]:
    if el is None:
        return []
    if isinstance(el, NavigableString):
        text = str(el).replace("\xa0", " ")
        text = re.sub(r"\s+", " ", text)
        if not text.strip():
            return []
        if text.strip() == "." and not text.startswith(" "):
            pass
        return [{"type": "text", "text": text}]
    tag = el
    name = (tag.name or "").lower()
    if name in ("script", "style", "annotation", "annotation-xml", "header"):
        return []
    if name == "span" and "media" in (tag.get("class") or []):
        img = tag.find("img")
        if not img:
            return []
        return [figure_token(img, figures=figures, figure_by_src=figure_by_src)]
    if name == "img":
        return [figure_token(tag, figures=figures, figure_by_src=figure_by_src)]
    if name == "math":
        return [registry.add(tag)]
    if name == "br":
        return [{"type": "text", "text": " "}]
    out: list[dict[str, Any]] = []
    for child in tag.children:
        out.extend(
            inline_tokens(
                child,
                figures=figures,
                figure_by_src=figure_by_src,
                registry=registry,
            )
        )
    merged: list[dict[str, Any]] = []
    for tok in out:
        if tok["type"] == "text" and merged and merged[-1]["type"] == "text":
            merged[-1]["text"] += tok["text"]
        else:
            merged.append(tok)
    return merged


def parse_table(
    table: Tag,
    *,
    figures: list[dict[str, Any]],
    figure_by_src: dict[str, dict[str, Any]],
    registry: MathRegistry,
) -> dict[str, Any]:
    def cell_tokens(cell: Tag) -> list[dict[str, Any]]:
        return trim_tokens(
            inline_tokens(
                cell,
                figures=figures,
                figure_by_src=figure_by_src,
                registry=registry,
            )
        )

    headers: list[list[dict[str, Any]]] = []
    rows: list[list[list[dict[str, Any]]]] = []
    thead = table.find("thead")
    if thead:
        tr = thead.find("tr")
        if tr:
            headers = [cell_tokens(c) for c in tr.find_all(["th", "td"], recursive=False)]
    body = table.find("tbody") or table
    for tr in body.find_all("tr"):
        if thead and tr in thead.find_all("tr"):
            continue
        cells = tr.find_all(["th", "td"], recursive=False)
        if cells:
            rows.append([cell_tokens(c) for c in cells])
    return {
        "type": "table",
        "headers": headers,
        "rows": rows,
        "summary_en": table.get("data-summary") or "",
    }


def trim_tokens(toks: list[dict[str, Any]]) -> list[dict[str, Any]]:
    while toks and toks[0]["type"] == "text":
        toks[0]["text"] = toks[0]["text"].lstrip()
        if toks[0]["text"]:
            break
        toks.pop(0)
    while toks and toks[-1]["type"] == "text":
        toks[-1]["text"] = toks[-1]["text"].rstrip()
        if toks[-1]["text"]:
            break
        toks.pop()
    return toks


def block_elements(
    container: Tag,
    *,
    figures: list[dict[str, Any]],
    figure_by_src: dict[str, dict[str, Any]],
    registry: MathRegistry,
) -> list[dict[str, Any]]:
    blocks: list[dict[str, Any]] = []

    def parse_block(el: Tag | NavigableString) -> None:
        if isinstance(el, NavigableString):
            toks = inline_tokens(
                el, figures=figures, figure_by_src=figure_by_src, registry=registry
            )
            toks = trim_tokens(toks)
            if toks:
                blocks.append({"type": "paragraph", "inlines": toks})
            return
        name = (el.name or "").lower()
        if name in ("script", "style", "header", "h1", "h2", "h3", "h4", "h5", "h6"):
            return
        if name == "table":
            blocks.append(
                parse_table(
                    el,
                    figures=figures,
                    figure_by_src=figure_by_src,
                    registry=registry,
                )
            )
            return
        if name in ("ol", "ul"):
            items = []
            for li in el.find_all("li", recursive=False):
                toks = trim_tokens(
                    inline_tokens(
                        li,
                        figures=figures,
                        figure_by_src=figure_by_src,
                        registry=registry,
                    )
                )
                items.append(toks)
            if items:
                blocks.append(
                    {
                        "type": "list",
                        "ordered": name == "ol",
                        "list_type": el.get("type"),
                        "items": items,
                    }
                )
            return
        if name == "p":
            toks = trim_tokens(
                inline_tokens(
                    el,
                    figures=figures,
                    figure_by_src=figure_by_src,
                    registry=registry,
                )
            )
            if toks:
                blocks.append({"type": "paragraph", "inlines": toks})
            return
        if name == "div":
            has_block_child = any(
                isinstance(c, Tag) and c.name in ("p", "div", "table", "ol", "ul")
                for c in el.children
            )
            if has_block_child:
                for child in el.children:
                    parse_block(child)
                return
            toks = trim_tokens(
                inline_tokens(
                    el,
                    figures=figures,
                    figure_by_src=figure_by_src,
                    registry=registry,
                )
            )
            if toks:
                blocks.append({"type": "paragraph", "inlines": toks})
            return
        # span.media u otros elementos en línea a nivel de bloque
        toks = trim_tokens(
            inline_tokens(
                el,
                figures=figures,
                figure_by_src=figure_by_src,
                registry=registry,
            )
        )
        if toks:
            blocks.append({"type": "paragraph", "inlines": toks})

    cname = (container.name or "").lower()
    if cname == "p":
        toks = trim_tokens(
            inline_tokens(
                container,
                figures=figures,
                figure_by_src=figure_by_src,
                registry=registry,
            )
        )
        if toks:
            blocks.append({"type": "paragraph", "inlines": toks})
        return blocks
    if cname in ("ol", "ul"):
        parse_block(container)
        return blocks
    if cname == "table":
        blocks.append(
            parse_table(
                container,
                figures=figures,
                figure_by_src=figure_by_src,
                registry=registry,
            )
        )
        return blocks
    if cname == "span" or cname == "img":
        toks = trim_tokens(
            inline_tokens(
                container,
                figures=figures,
                figure_by_src=figure_by_src,
                registry=registry,
            )
        )
        if toks:
            blocks.append({"type": "paragraph", "inlines": toks})
        return blocks
    for child in container.children:
        parse_block(child)
    return blocks


def normalize_blocks(blocks: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Une textos adyacentes y compacta espacios."""
    for b in blocks:
        containers: list[list[dict[str, Any]]] = []
        if b["type"] == "paragraph":
            containers = [b["inlines"]]
        elif b["type"] == "list":
            containers = b["items"]
        elif b["type"] == "table":
            containers = b.get("headers", []) + [
                c for row in b.get("rows", []) for c in row
            ]
        for toks in containers:
            for t in toks:
                if t["type"] == "text":
                    t["text"] = re.sub(r"[ \t]+", " ", t["text"])
            merged: list[dict[str, Any]] = []
            for t in toks:
                if t["type"] == "text" and merged and merged[-1]["type"] == "text":
                    merged[-1]["text"] += t["text"]
                else:
                    merged.append(t)
            toks[:] = trim_tokens(merged)
    return blocks


FUNC_NAMES = (
    "sinh|cosh|tanh|coth|sech|csch|"
    "arcsin|arccos|arctan|arccot|arcsec|arccsc|"
    "sin|cos|tan|cot|sec|csc|ln|log|exp|lim|max|min|sup|inf"
)


def normalize_latex(tex: str) -> str:
    """Limpia la salida TeX de pandoc para que sea idiomática y válida en KaTeX."""
    s = tex
    # Signos Unicode y barras que MathML introduce como \text{...}.
    s = s.replace(r"\text{−}", "-").replace(r"\text{-}", "-")
    s = s.replace(r"\text{/}", "/")
    s = s.replace(r"\text{°}", r"^{\circ}")
    s = re.sub(r"\\text\{(" + FUNC_NAMES + r")\}", r"\\\1 ", s)
    # Puntuación que quedó dentro de \text.
    s = re.sub(r"\\text\{([.,;:!?]+)\}", r"\1", s)
    s = s.replace(r"\text{.)}", ".)").replace(r"\text{),}", "),").replace(r"\text{(}", "(")
    s = s.replace(r"\text{rad,}", r"\text{rad},")

    # Espaciado de MathML.
    def mspace(match: re.Match[str]) -> str:
        val = match.group(1)
        try:
            n = float(val)
        except ValueError:
            return ""
        if n >= 18:
            return "\\quad "
        if n >= 9:
            return "\\ "
        if n >= 3:
            return "\\,"
        return ""

    s = re.sub(r"\\mspace\{(\d+(?:\.\d+)?)mu\}", mspace, s)
    s = s.replace(r"\lbrack", "[").replace(r"\rbrack", "]")
    # Restos de signo menos Unicode.
    s = s.replace("−", "-")

    # Separa con espacio las comas de listas/coordenadas, pero conserva las
    # comas de miles existentes como agrupación KaTeX.
    s = re.sub(r"(?<![\d.])(\d{1,3}),(\d{3})(?!\d)", r"\1{,}\2", s)
    s = re.sub(r"(?<!\{),(?!\})", ", ", s)

    # Agrupa miles en enteros >= 1000 con {,} (formato mexicano en KaTeX).
    def group_katex(match: re.Match[str]) -> str:
        digits = match.group(1)
        grouped = f"{int(digits):,}".replace(",", "{,}")
        return grouped

    s = re.sub(r"(?<![\d.,])(\d{4,})(?!\d)", group_katex, s)

    # Quita puntuación final que MathML a veces incluye dentro de la fórmula.
    s = re.sub(r"\s*\.\s*\)\s*$", "", s)
    s = re.sub(r"[.,;]+\s*$", "", s)
    return s.strip()


def normalize_typst_math(tex: str, *, already_normalized: bool = False) -> str:
    s = tex
    # Pandoc escapa paréntesis/corchetes con barra; en Typst matemático
    # podemos usar la notación idiomática sin escapes.
    s = s.replace(r"\(", "(").replace(r"\)", ")")
    s = s.replace(r"\[", "[").replace(r"\]", "]")

    # Escapes de escritura de pandoc: coma, punto y coma y barra vertical.
    s = s.replace(r"\|", "|")

    # Miles: pandoc convierte "1{,}300" en "1\,300".
    def group_typst_existing(match: re.Match[str]) -> str:
        return f'"{match.group(1)},{match.group(2)}"'

    s = re.sub(r"(?<![\d.])(\d{1,3})\\,(\d{3})(?!\d)", group_typst_existing, s)
    s = s.replace(r"\,", ", ")
    s = s.replace(r"\;", "; ")

    # Operadores con nombre de símbolo de Typst.
    s = s.replace("lt.eq", "<=").replace("gt.eq", ">=").replace("eq.not", "!=")

    # Tokens upright(...) generados a partir de \text{...}.
    def upright(match: re.Match[str]) -> str:
        val = match.group(1)
        if val in ("−", "-"):
            return "-"
        if val == "°":
            return "degree"
        if val == "/":
            return "/"
        if re.fullmatch(FUNC_NAMES, val):
            return val
        if val in (".)", "),", "(", ".)", "),"):
            return val
        if re.fullmatch(r"[.,;:!?]+", val):
            return val
        return f'"{val}"'

    s = re.sub(r'upright\("([^"]*)"\)', upright, s)

    # Espaciado generado por \mspace.
    s = s.replace("#h(0.111em)", "")
    s = s.replace("#h(3em)", "quad ")
    s = s.replace("#h(0.222em)", "thin ")
    s = re.sub(r"#h\([0-9.]+em\)", "", s)
    # Compacta espacios múltiples sin romper saltos de línea de matrices.
    s = re.sub(r"[ ]{2,}", " ", s)

    # Enteros >= 1000 sin agrupar: en Typst matemático se escriben como texto.
    def group_typst_plain(match: re.Match[str]) -> str:
        digits = match.group(1)
        return f'"{int(digits):,}"'

    s = re.sub(r'(?<![\d."])(\d{4,})(?!\d)', group_typst_plain, s)

    # Quita puntuación final que MathML a veces incluye dentro de la fórmula.
    s = re.sub(r"\s*\.\s*\)\s*$", "", s)
    s = re.sub(r"[.,;]+\s*$", "", s)

    # Nombres estándar de funciones hiperbólicas.
    s = s.replace(r"\sinh", "sinh").replace(r"\cosh", "cosh")
    s = s.replace(r"\tanh", "tanh").replace(r"\coth", "coth")
    s = s.replace(r"\sech", "sech").replace(r"\csch", "csch")
    # Diferenciales con el operador dif de Typst.
    s = re.sub(r"(?<![A-Za-z])d\s+([A-Za-z]|theta|phi|psi|omega)", r"dif \1", s)
    s = re.sub(r"[ ]{2,}", " ", s)
    return s.strip()


def convert_math(
    all_math: dict[str, tuple[str, str]], pandoc: str
) -> dict[str, dict[str, str]]:
    ids = list(all_math.keys())
    if not ids:
        return {}
    parts = [f"<p>ZZMARK{mid}ZZ {all_math[mid][0]}</p>" for mid in ids]
    doc_html = "<!doctype html><html><body>" + "\n".join(parts) + "</body></html>"
    proc = subprocess.run(
        [pandoc, "-f", "html", "-t", "json"],
        input=doc_html,
        capture_output=True,
        text=True,
        check=True,
    )
    ast = json.loads(proc.stdout)
    tex_by_id: dict[str, str] = {}
    kind_by_id: dict[str, str] = {}
    for block in ast["blocks"]:
        inlines = block.get("c", [])
        if not isinstance(inlines, list):
            continue
        for i, node in enumerate(inlines):
            if node.get("t") == "Str" and node.get("c", "").startswith("ZZMARK"):
                marker = node["c"][len("ZZMARK") : -2]
                for n2 in inlines[i + 1 :]:
                    if n2.get("t") == "Math":
                        kind, tex = n2["c"]
                        tex_by_id[marker] = tex
                        kind_by_id[marker] = (
                            "block" if kind["t"] == "DisplayMath" else "inline"
                        )
                        break
                break
    missing = [m for m in ids if m not in tex_by_id]
    if missing:
        raise RuntimeError(f"No se convirtieron las matemáticas: {missing[:10]}")

    # Normaliza el TeX antes de generar Typst y antes de devolver KaTeX.
    for mid in ids:
        tex_by_id[mid] = normalize_latex(tex_by_id[mid])

    api = ast["pandoc-api-version"]
    typst_blocks = []
    for mid in ids:
        kind = "DisplayMath" if kind_by_id[mid] == "block" else "InlineMath"
        typst_blocks.append(
            {
                "t": "Para",
                "c": [
                    {"t": "Str", "c": f"ZZMARK{mid}ZZ"},
                    {"t": "Space"},
                    {"t": "Math", "c": [{"t": kind}, tex_by_id[mid]]},
                ],
            }
        )
    typst_ast = {"pandoc-api-version": api, "meta": {}, "blocks": typst_blocks}
    proc2 = subprocess.run(
        [pandoc, "-f", "json", "-t", "typst"],
        input=json.dumps(typst_ast, ensure_ascii=False),
        capture_output=True,
        text=True,
        check=True,
    )
    out = proc2.stdout
    typst_by_id: dict[str, str] = {}
    matches = list(re.finditer(r"ZZMARK([^Z]+)ZZ\s*", out))
    for i, m in enumerate(matches):
        mid = m.group(1)
        start = m.end()
        end = matches[i + 1].start() if i + 1 < len(matches) else len(out)
        chunk = out[start:end].strip()
        if chunk.startswith("$") and chunk.endswith("$"):
            chunk = chunk[1:-1].strip()
        elif chunk.startswith("$") and chunk.endswith("$."):
            chunk = chunk[1:-2].strip()
        typst_by_id[mid] = normalize_typst_math(chunk)
    missing2 = [m for m in ids if m not in typst_by_id]
    if missing2:
        raise RuntimeError(f"No se convirtieron a Typst: {missing2[:10]}")
    return {
        mid: {
            "katex": tex_by_id[mid],
            "typst": typst_by_id[mid],
            "display": kind_by_id[mid] == "block",
        }
        for mid in ids
    }


def remap_figures(
    blocks: list[dict[str, Any]],
    figs: list[dict[str, Any]],
    start_index: int,
) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    """Clona bloques reasignando ids de figura secuenciales desde start_index+1."""
    id_map: dict[str, str] = {}
    new_figs: list[dict[str, Any]] = []
    for i, f in enumerate(figs):
        new_id = f"fig-{start_index + i + 1}"
        id_map[f["id"]] = new_id
        nf = deepcopy(f)
        nf["id"] = new_id
        new_figs.append(nf)

    def rewrite_tokens(toks: list[dict[str, Any]]) -> None:
        for t in toks:
            if t["type"] == "figure":
                t["fig_id"] = id_map.get(t["fig_id"], t["fig_id"])

    new_blocks = deepcopy(blocks)
    for b in new_blocks:
        if b["type"] == "paragraph":
            rewrite_tokens(b["inlines"])
        elif b["type"] == "list":
            for item in b["items"]:
                rewrite_tokens(item)
        elif b["type"] == "table":
            for cell in b.get("headers", []):
                rewrite_tokens(cell)
            for row in b.get("rows", []):
                for cell in row:
                    rewrite_tokens(cell)
    return new_blocks, new_figs


def extract(html_dir: str, out_path: str, slug_prefix: str) -> None:
    pandoc = find_pandoc()
    files = sorted(glob.glob(os.path.join(html_dir, "*.html")))
    files = [f for f in files if not os.path.basename(f).startswith("1-introduction")]

    def sort_key(f: str):
        slug = os.path.splitext(os.path.basename(f))[0]
        if slug.endswith("-review-exercises"):
            return (1, 100, 0, slug)
        m = re.match(r"(\d+)-(\d+)-", slug)
        return (int(m.group(1)), int(m.group(2)), 0, slug) if m else (1, 200, 0, slug)

    files.sort(key=sort_key)
    registry = MathRegistry()
    exercises: list[dict[str, Any]] = []

    for fpath in files:
        slug = os.path.splitext(os.path.basename(fpath))[0]
        is_review = slug.endswith("-review-exercises")
        m = re.match(r"(\d+)-(\d+)-", slug)
        if is_review:
            chapter, seccion, tipo = "1", "review-1", "repaso"
        else:
            assert m, slug
            chapter, seccion, tipo = m.group(1), f"{m.group(1)}.{m.group(2)}", "regular"

        soup = BeautifulSoup(open(fpath, encoding="utf-8").read(), "lxml")
        cont = soup.select_one(".section-exercises") or soup.select_one(".review-exercises")
        if cont is None:
            print(f"AVISO: {fpath} no tiene contenedor de ejercicios", file=sys.stderr)
            continue

        # Grupos de instrucciones y figuras compartidas.
        groups: dict[str, dict[str, Any]] = {}
        current_group: dict[str, Any] | None = None
        last_was_exercise = True
        group_num = 0

        for child in cont.children:
            if not isinstance(child, Tag):
                continue
            if child.get("data-type") == "exercise":
                ex = child
                num_el = ex.select_one(".os-number")
                numero = num_el.get_text(strip=True) if num_el else None
                if not numero:
                    raise RuntimeError(f"Ejercicio sin número en {fpath}: {ex.get('id')}")
                problem = ex.select_one('[data-type="problem"] .os-problem-container')
                if problem is None:
                    problem = ex.select_one('[data-type="problem"]')
                if problem is None:
                    raise RuntimeError(f"Ejercicio {numero} sin problema en {fpath}")

                pfigs: list[dict[str, Any]] = []
                pblocks = block_elements(
                    problem,
                    figures=pfigs,
                    figure_by_src={},
                    registry=registry,
                )
                normalize_blocks(pblocks)
                # Elimina párrafos vacíos que sólo contienen la numeración.
                all_figs: list[dict[str, Any]] = []
                all_blocks: list[dict[str, Any]] = []
                gi = group_index_for(seccion, numero)
                active_group = groups.get(f"{seccion}-g{gi}") if gi else None
                if active_group is not None:
                    gblocks, gfigs = remap_figures(
                        active_group["blocks"], active_group["figures"], len(all_figs)
                    )
                    all_blocks.extend(gblocks)
                    all_figs.extend(gfigs)
                pblocks2, pfigs2 = remap_figures(pblocks, pfigs, len(all_figs))
                all_blocks.extend(pblocks2)
                all_figs.extend(pfigs2)

                id_externo = f"{slug_prefix}-{seccion.replace('.', '-')}-ej-{numero}"
                exercises.append(
                    {
                        "id_externo": id_externo,
                        "identificacion": {
                            "numero_ejercicio": numero,
                            "seccion": seccion,
                            "capitulo": chapter,
                            "tipo_ejercicio": tipo,
                        },
                        "page": slug,
                        "group_id": active_group["id"] if active_group else None,
                        "group_blocks": deepcopy(active_group["blocks"])
                        if active_group
                        else [],
                        "group_figures": deepcopy(active_group["figures"])
                        if active_group
                        else [],
                        "problem_blocks": pblocks,
                        "problem_figures": pfigs,
                        "figures": all_figs,
                        "blocks": all_blocks,
                    }
                )
                last_was_exercise = True
            else:
                # Bloque de instrucciones o media compartida.
                if last_was_exercise or current_group is None:
                    group_num += 1
                    gid = f"{seccion}-g{group_num}"
                    current_group = {"id": gid, "blocks": [], "figures": []}
                    groups[gid] = current_group
                    last_was_exercise = False
                gblocks = block_elements(
                    child,
                    figures=current_group["figures"],
                    figure_by_src={},
                    registry=registry,
                )
                normalize_blocks(gblocks)
                current_group["blocks"].extend(gblocks)

    math = convert_math(registry.raw, pandoc)
    out = {
        "book": "openstax-calculus-volume-1",
        "chapter": "1",
        "math": math,
        "exercises": exercises,
    }
    os.makedirs(os.path.dirname(out_path), exist_ok=True)
    with open(out_path, "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, indent=1)
    print(f"Ejercicios extraídos: {len(exercises)}")
    print(f"Fórmulas convertidas: {len(math)}")
    print(f"Figuras totales (con repeticiones por ejercicio): {sum(len(e['figures']) for e in exercises)}")
    print(f"Salida: {out_path}")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--html-dir", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--slug-prefix", default="openstax-calculus-volume-1")
    args = ap.parse_args()
    extract(args.html_dir, args.out, args.slug_prefix)


if __name__ == "__main__":
    main()
