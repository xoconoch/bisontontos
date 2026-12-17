#!/usr/bin/env python3
"""Genera los enunciados de origen (inglés) con marcadores y los lotes de trabajo."""
from __future__ import annotations

import argparse
import json
import os
import sys
from typing import Any

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from render import render_blocks_en  # noqa: E402


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--source",
        default="data/openstax/calculus-volume-1/source/exercises.json",
    )
    ap.add_argument(
        "--out-dir",
        default="data/openstax/calculus-volume-1/source",
    )
    ap.add_argument("--batch-size", type=int, default=20)
    args = ap.parse_args()

    data = json.load(open(args.source, encoding="utf-8"))
    statements: list[dict[str, Any]] = []
    for ex in data["exercises"]:
        statement_en = render_blocks_en(ex["blocks"])
        statements.append(
            {
                "id_externo": ex["id_externo"],
                "identificacion": ex["identificacion"],
                "statement_en": statement_en,
                "figures": [
                    {
                        "id": f["id"],
                        "local_file": f["local_file"],
                        "alt_en": f["alt_en"],
                    }
                    for f in ex["figures"]
                ],
            }
        )

    os.makedirs(args.out_dir, exist_ok=True)
    out = {
        "book": data["book"],
        "chapter": data["chapter"],
        "count": len(statements),
        "exercises": statements,
    }
    out_path = os.path.join(args.out_dir, "statements_en.json")
    with open(out_path, "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, indent=1)

    # Lotes para traducción/curation paralela.
    batches_dir = os.path.join(args.out_dir, "batches")
    os.makedirs(batches_dir, exist_ok=True)
    for old in os.listdir(batches_dir):
        if old.endswith(".json"):
            os.remove(os.path.join(batches_dir, old))
    batch_size = args.batch_size
    for i in range(0, len(statements), batch_size):
        chunk = statements[i : i + batch_size]
        bpath = os.path.join(batches_dir, f"batch-{i // batch_size + 1:02d}.json")
        with open(bpath, "w", encoding="utf-8") as fh:
            json.dump({"exercises": chunk}, fh, ensure_ascii=False, indent=1)
    print(f"Enunciados: {out_path} ({len(statements)} ejercicios)")
    print(f"Lotes: {len(range(0, len(statements), batch_size))} de hasta {batch_size}")


if __name__ == "__main__":
    main()
