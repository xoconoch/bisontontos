#!/usr/bin/env python3
"""Sube figuras y ejercicios del capítulo 1 a Bisontontos usando la API admin.

Requiere un token con scope `ejercicios:escribir`. Nunca imprime el token.
Ejemplo:
  python3 scripts/openstax/push_chapter.py \
    --endpoint https://bisontontos.example \
    --token "$TOKEN"
"""
from __future__ import annotations

import argparse
import json
import mimetypes
import os
import sys
import time
import urllib.error
import urllib.request
import uuid
from typing import Any


def http_json(
    method: str,
    url: str,
    token: str,
    body: bytes | None = None,
    content_type: str | None = None,
    timeout: int = 120,
) -> tuple[int, Any]:
    headers = {
        "Authorization": f"Bearer {token}",
        "User-Agent": "BisontontosOpenStaxPrep/1.0",
    }
    if content_type:
        headers["Content-Type"] = content_type
    req = urllib.request.Request(url, data=body, method=method, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read()
            status = resp.status
    except urllib.error.HTTPError as exc:
        raw = exc.read()
        status = exc.code
    text = raw.decode("utf-8", errors="replace")
    try:
        parsed = json.loads(text) if text else None
    except json.JSONDecodeError:
        parsed = text
    return status, parsed


def upload_figure(endpoint: str, token: str, filepath: str, timeout: int = 120) -> dict[str, Any]:
    filename = os.path.basename(filepath)
    with open(filepath, "rb") as fh:
        data = fh.read()
    boundary = "----bisontontos" + uuid.uuid4().hex
    mime = mimetypes.guess_type(filename)[0] or "application/octet-stream"
    body = (
        f"--{boundary}\r\n"
        f'Content-Disposition: form-data; name="archivo"; filename="{filename}"\r\n'
        f"Content-Type: {mime}\r\n\r\n"
    ).encode("utf-8") + data + f"\r\n--{boundary}--\r\n".encode("utf-8")
    status, parsed = http_json(
        "POST",
        endpoint + "/api/admin/figuras",
        token,
        body,
        content_type=f"multipart/form-data; boundary={boundary}",
        timeout=timeout,
    )
    if status not in (200, 201):
        raise RuntimeError(f"Error subiendo figura {filename}: HTTP {status}: {parsed}")
    if not isinstance(parsed, dict) or not parsed.get("id"):
        raise RuntimeError(f"Respuesta inesperada al subir figura {filename}: {parsed}")
    return parsed


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--endpoint",
        default=os.environ.get("BISONTO_ENDPOINT", ""),
        help="URL base de Bisontontos (o variable BISONTO_ENDPOINT)",
    )
    ap.add_argument(
        "--token",
        default=os.environ.get("BISONTO_TOKEN", ""),
        help="Token Bearer con scope ejercicios:escribir (o variable BISONTO_TOKEN)",
    )
    ap.add_argument(
        "--payload",
        default="data/openstax/calculus-volume-1/curated/chapter-1-payload.json",
    )
    ap.add_argument(
        "--figuras-manifest",
        default="data/openstax/calculus-volume-1/curated/figuras_manifest.json",
    )
    ap.add_argument(
        "--figuras-mapa",
        default="data/openstax/calculus-volume-1/curated/figuras_subidas.json",
    )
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
        "--figures-dir",
        default="data/openstax/calculus-volume-1/figures",
    )
    ap.add_argument("--batch-size", type=int, default=100)
    ap.add_argument("--skip-figures", action="store_true")
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()

    if not args.endpoint or not args.token:
        if not args.dry_run:
            print(
                "Faltan --endpoint y/o --token (o BISONTO_ENDPOINT / BISONTO_TOKEN).",
                file=sys.stderr,
            )
            sys.exit(2)
    endpoint = args.endpoint.rstrip("/")

    payload = json.load(open(args.payload, encoding="utf-8"))
    if not isinstance(payload, dict) or not isinstance(payload.get("ejercicios"), list):
        print("Payload inválido", file=sys.stderr)
        sys.exit(2)

    if not args.skip_figures and os.path.exists(args.figuras_manifest):
        manifest = json.load(open(args.figuras_manifest, encoding="utf-8"))
        mapping: dict[str, str] = {}
        if os.path.exists(args.figuras_mapa):
            mapping = json.load(open(args.figuras_mapa, encoding="utf-8"))
        pending = [k for k in manifest if k not in mapping]
        if args.dry_run:
            print(f"[dry-run] Figuras en manifiesto: {len(manifest)}; pendientes: {len(pending)}")
        for i, local_file in enumerate(pending, start=1):
            candidates = [
                os.path.join(args.figures_dir, local_file),
                os.path.join(args.figures_dir, local_file + ".webp"),
            ]
            path = next((p for p in candidates if os.path.exists(p)), None)
            if not path:
                print(f"No se encontró archivo local para figura {local_file}", file=sys.stderr)
                sys.exit(1)
            if args.dry_run:
                print(f"[dry-run] subiría figura {i}/{len(pending)}: {local_file}")
                continue
            res = upload_figure(endpoint, args.token, path)
            mapping[local_file] = res["id"]
            with open(args.figuras_mapa, "w", encoding="utf-8") as fh:
                json.dump(mapping, fh, ensure_ascii=False, indent=1)
            print(f"Figura {i}/{len(pending)} subida: {local_file} -> {res['id']}")
            time.sleep(0.05)
    if not args.skip_figures and os.path.exists(args.figuras_manifest) and not args.dry_run:
        # Regenerar siempre el payload con los figura_id del mapa (aunque no
        # haya figuras nuevas) para no reenviar URLs cuando ya se subieron.
        mapping_path = args.figuras_mapa
        if os.path.exists(mapping_path):
            import subprocess

            mapping_now = json.load(open(mapping_path, encoding="utf-8"))
            if mapping_now:
                subprocess.run(
                    [
                        sys.executable,
                        "scripts/openstax/build_payload.py",
                        "--source",
                        args.source,
                        "--statements",
                        args.statements,
                        "--parts-dir",
                        args.parts_dir,
                        "--out",
                        args.payload,
                        "--figuras-mapa",
                        mapping_path,
                    ],
                    check=True,
                )
                payload = json.load(open(args.payload, encoding="utf-8"))

    exercises = payload["ejercicios"]
    if args.dry_run:
        print(f"[dry-run] Ejercicios a enviar: {len(exercises)} en lotes de {args.batch_size}")
        return

    total_created = 0
    total_updated = 0
    for start in range(0, len(exercises), args.batch_size):
        chunk = exercises[start : start + args.batch_size]
        body = json.dumps({"ejercicios": chunk}, ensure_ascii=False).encode("utf-8")
        status, parsed = http_json(
            "POST",
            endpoint + "/api/admin/ejercicios",
            args.token,
            body,
            content_type="application/json",
        )
        if status != 200:
            print(
                f"Error en lote {start + 1}-{start + len(chunk)}: HTTP {status}: {parsed}",
                file=sys.stderr,
            )
            sys.exit(1)
        c = int(parsed.get("creados", 0))
        u = int(parsed.get("actualizados", 0))
        total_created += c
        total_updated += u
        print(f"Lote {start + 1}-{start + len(chunk)}: creados={c}, actualizados={u}")
        time.sleep(0.2)
    print(f"Total: creados={total_created}, actualizados={total_updated}")


if __name__ == "__main__":
    main()
