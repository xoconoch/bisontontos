#!/usr/bin/env python3
"""Valida las partes curadas y construye el payload final del capítulo 1."""
from __future__ import annotations

import argparse
import glob
import json
import os
import re
import sys
from typing import Any

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from render import (  # noqa: E402
    build_exercise_payload,
    collect_tables,
    render_blocks_en,
)

ALLOWED_NIVEL = {"introductorio", "intermedio", "avanzado"}
ALLOWED_TIPO = {"cálculo", "demostración", "problema verbal", "conceptual"}
REQUIRED_PED = [
    "dominio",
    "tema",
    "subtema",
    "nivel",
    "tipo",
    "competencias",
    "prerequisitos",
    "palabras_clave",
    "sinonimos",
]
MARK_RE = re.compile(r"⟦m\d+⟧|\{\{figura:[\w-]+\}\}|\{\{TABLA:\d+\}\}")


def extract_marks(text: str) -> list[str]:
    return sorted(MARK_RE.findall(text))


def strip_calculator_tag(text: str) -> str:
    """Quita [T] del enunciado conservando limpios los saltos de línea."""
    if "[T]" not in text:
        return text
    out: list[str] = []
    for line in text.split("\n"):
        if "[T]" not in line:
            out.append(line)
            continue
        leading = line.lstrip().startswith("[T]")
        updated = line.replace("[T]", "")
        updated = updated.lstrip() if leading else re.sub(r"  +", " ", updated)
        if updated.strip():
            out.append(updated)
    result = "\n".join(out)
    result = re.sub(r"\n{3,}", "\n\n", result)
    return result.strip()


def migrate_calculator_tag(cur: dict[str, Any]) -> None:
    enun = cur.get("enunciado_es")
    if not isinstance(enun, str) or "[T]" not in enun:
        return
    cur["enunciado_es"] = strip_calculator_tag(enun)
    ped = cur.get("pedagogico")
    if isinstance(ped, dict):
        tags = ped.get("etiquetas")
        if not isinstance(tags, list):
            tags = []
        clean = [str(tag).strip() for tag in tags if str(tag).strip()]
        if "Usar calculadora" not in clean:
            clean.append("Usar calculadora")
        ped["etiquetas"] = clean


def validate_entry(
    src_ex: dict[str, Any],
    statement_en: str,
    cur: dict[str, Any],
    errors: list[str],
    warnings: list[str],
) -> None:
    eid = src_ex["id_externo"]

    def err(msg: str) -> None:
        errors.append(f"{eid}: {msg}")

    if cur.get("id_externo") != eid:
        err(f"id_externo inesperado {cur.get('id_externo')!r}")
    enunciado = cur.get("enunciado_es")
    if not isinstance(enunciado, str) or not enunciado.strip():
        err("enunciado_es vacío")
        enunciado = ""
    else:
        src_marks = extract_marks(statement_en)
        dst_marks = extract_marks(enunciado)
        if src_marks != dst_marks:
            missing = sorted(set(src_marks) - set(dst_marks))
            extra = sorted(set(dst_marks) - set(src_marks))
            err(f"marcadores distintos; faltan={missing} sobran={extra}")
        # No debe quedar inglés de instrucciones ni comandos LaTeX.
        if re.search(r"\bFor the following\b|\bthe following exercises\b|\bfind the\b", enunciado, re.I):
            err("quedan instrucciones en inglés o referencia a conjunto")
        if "\\(" in enunciado or "\\[" in enunciado or "\\frac" in enunciado:
            err("el enunciado contiene LaTeX fuera de marcadores")
        if "⟦" in re.sub(r"⟦m\d+⟧", "", enunciado):
            err("marcador de fórmula mal formado")

    resumen = cur.get("resumen")
    if not isinstance(resumen, str):
        err("resumen faltante")
    else:
        if not (120 <= len(resumen) <= 350):
            err(f"resumen con longitud {len(resumen)} (debe estar entre 120 y 350)")
        if re.search(r"[\\$]|⟦|\{\{", resumen):
            err("resumen contiene LaTeX/marcadores")
        if "\n" in resumen:
            warnings.append(f"{eid}: resumen contiene salto de línea")

    ped = cur.get("pedagogico")
    if not isinstance(ped, dict):
        err("pedagogico faltante")
    else:
        if "etiquetas" in ped:
            tags = ped.get("etiquetas")
            if not isinstance(tags, list) or not all(isinstance(t, str) and t.strip() for t in tags):
                err("pedagogico.etiquetas debe ser lista de textos no vacíos")
            else:
                ped["etiquetas"] = [t.strip() for t in tags]
        for key in REQUIRED_PED:
            if key not in ped:
                err(f"pedagogico.{key} faltante")
        for key in ("dominio", "tema", "subtema"):
            if not isinstance(ped.get(key), str) or not ped.get(key, "").strip():
                err(f"pedagogico.{key} vacío")
        if ped.get("nivel") not in ALLOWED_NIVEL:
            err(f"nivel inválido {ped.get('nivel')!r}")
        if ped.get("tipo") not in ALLOWED_TIPO:
            err(f"tipo inválido {ped.get('tipo')!r}")
        limits = {
            "competencias": (1, 4),
            "prerequisitos": (1, 4),
            "palabras_clave": (3, 8),
            "sinonimos": (1, 5),
        }
        for key, (lo, hi) in limits.items():
            arr = ped.get(key)
            if not isinstance(arr, list) or not all(isinstance(x, str) and x.strip() for x in arr):
                err(f"pedagogico.{key} debe ser lista de textos no vacíos")
            elif not (lo <= len(arr) <= hi):
                err(f"pedagogico.{key} tiene {len(arr)} elementos (rango {lo}-{hi})")

    figs = src_ex.get("figures", [])
    figs_es = cur.get("figuras_es") or {}
    if not isinstance(figs_es, dict):
        err("figuras_es debe ser objeto")
        figs_es = {}
    for f in figs:
        fid = f["id"]
        data = figs_es.get(fid)
        if not isinstance(data, dict) or not str(data.get("alt", "")).strip():
            err(f"falta alt en español para figura {fid}")
        else:
            alt = str(data["alt"])
            # Heurística suave: avisar si el alt parece seguir en inglés.
            if re.search(r"\b(An image of|The graph|The x axis|The y axis)\b", alt):
                warnings.append(f"{eid}: alt de {fid} parece estar en inglés")


def check_numbers_in_prose(enunciado: str, eid: str, warnings: list[str]) -> None:
    text = re.sub(r"⟦m\d+⟧|\{\{[^}]+\}\}", " ", enunciado)
    # Decimal con coma (no válido en formato mexicano) y miles con punto.
    for m in re.finditer(r"(?<![\d.,])(\d{1,3})\.(\d{3})(?![\d.,])", text):
        warnings.append(f"{eid}: posible miles con punto: {m.group(0)!r}")
    for m in re.finditer(r"(?<![\d.,])(\d+),(\d{1,2}|\d{4,})(?![\d.,])", text):
        warnings.append(f"{eid}: posible decimal con coma: {m.group(0)!r}")
    for m in re.finditer(r"(?<![\d.,])(?:19|20)\d{2},\d*", text):
        pass
    for m in re.finditer(r"(?<![\d.,])(2,0\d{2})(?!\d)", text):
        warnings.append(f"{eid}: posible año con separador de miles: {m.group(0)!r}")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--source",
        default="data/openstax/calculus-volume-1/source/exercises.json",
    )
    ap.add_argument(
        "--statements",
        default="data/openstax/calculus-volume-1/source/statements_en.json",
    )
    ap.add_argument(
        "--parts-dir",
        default="data/openstax/calculus-volume-1/curated/parts",
    )
    ap.add_argument(
        "--out",
        default="data/openstax/calculus-volume-1/curated/chapter-1-payload.json",
    )
    ap.add_argument(
        "--figuras-mapa",
        default="",
        help="JSON opcional {local_file: figura_id} para figuras ya subidas",
    )
    ap.add_argument("--strict-warnings", action="store_true")
    args = ap.parse_args()

    data = json.load(open(args.source, encoding="utf-8"))
    statements_doc = json.load(open(args.statements, encoding="utf-8"))
    statements = {e["id_externo"]: e for e in statements_doc["exercises"]}
    by_id = {e["id_externo"]: e for e in data["exercises"]}

    curated: dict[str, dict[str, Any]] = {}
    errors: list[str] = []
    warnings: list[str] = []
    for path in sorted(glob.glob(os.path.join(args.parts_dir, "batch-*.json"))):
        try:
            doc = json.load(open(path, encoding="utf-8"))
        except Exception as exc:
            errors.append(f"{os.path.basename(path)}: JSON inválido: {exc}")
            continue
        if not isinstance(doc, dict) or not isinstance(doc.get("ejercicios"), list):
            errors.append(f"{os.path.basename(path)}: se esperaba {{'ejercicios': [...]}}")
            continue
        for item in doc["ejercicios"]:
            eid = item.get("id_externo")
            if not eid:
                errors.append(f"{os.path.basename(path)}: ejercicio sin id_externo")
                continue
            if eid in curated:
                errors.append(f"{os.path.basename(path)}: id_externo duplicado {eid}")
            else:
                migrate_calculator_tag(item)
            curated[eid] = item

    missing = [eid for eid in by_id if eid not in curated]
    extra = [eid for eid in curated if eid not in by_id]
    if missing:
        errors.append(f"Faltan {len(missing)} ejercicios curados: {missing[:10]}")
    if extra:
        errors.append(f"Sobran {len(extra)} ejercicios curados: {extra[:10]}")

    for eid, src in by_id.items():
        cur = curated.get(eid)
        if cur is None:
            continue
        st_en = statements[eid]["statement_en"]
        validate_entry(src, st_en, cur, errors, warnings)
        check_numbers_in_prose(cur.get("enunciado_es", ""), eid, warnings)

    figmap: dict[str, str] = {}
    if args.figuras_mapa:
        figmap = json.load(open(args.figuras_mapa, encoding="utf-8"))

    if errors:
        print(f"ERRORES ({len(errors)}):", file=sys.stderr)
        for e in errors[:80]:
            print(" -", e, file=sys.stderr)
        if len(errors) > 80:
            print(f" ... y {len(errors) - 80} más", file=sys.stderr)
        sys.exit(1)

    if warnings:
        print(f"AVISOS ({len(warnings)}):", file=sys.stderr)
        for w in warnings[:80]:
            print(" -", w, file=sys.stderr)
        if len(warnings) > 80:
            print(f" ... y {len(warnings) - 80} más", file=sys.stderr)
        if args.strict_warnings:
            sys.exit(1)

    ejercicios = []
    for src in data["exercises"]:
        cur = curated[src["id_externo"]]
        ejercicios.append(
            build_exercise_payload(
                src, cur, data["math"], figuras_subidas=figmap, book=data.get("book")
            )
        )

    out_doc = {"ejercicios": ejercicios}
    os.makedirs(os.path.dirname(args.out), exist_ok=True)
    with open(args.out, "w", encoding="utf-8") as fh:
        json.dump(out_doc, fh, ensure_ascii=False, indent=1)

    # Manifiesto de figuras locales únicas para subirlas después.
    manifest: dict[str, dict[str, Any]] = {}
    for src in data["exercises"]:
        for f in src.get("figures", []):
            manifest.setdefault(
                f["local_file"],
                {
                    "source_url": f.get("source_url"),
                    "original_url": f.get("original_url"),
                },
            )
    manifest_path = os.path.join(os.path.dirname(args.out), "figuras_manifest.json")
    with open(manifest_path, "w", encoding="utf-8") as fh:
        json.dump(manifest, fh, ensure_ascii=False, indent=1)

    print(f"Payload OK: {len(ejercicios)} ejercicios -> {args.out}")
    print(f"Figuras únicas: {len(manifest)} -> {manifest_path}")
    if warnings:
        print(f"AVISOS revisados: {len(warnings)}")


if __name__ == "__main__":
    main()
