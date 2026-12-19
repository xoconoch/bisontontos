# AGENTS.md

## Reglas del repositorio

- **Releases solo bajo indicación del usuario.** No publiques releases ni ejecutes comandos de publicación/release salvo que el usuario lo indique explícitamente.
- **Commits atómicos.** Haz commits pequeños y acotados a un solo cambio lógico; no mezcles cambios no relacionados en el mismo commit.
- **Usa las herramientas de desarrollo a través de Docker.** No dependas de Nix ni de herramientas instaladas en el host/sandbox; ejecuta build, tests, lint y npm mediante el wrapper o el Makefile:

  ```sh
  ./scripts/dev.sh test
  ./scripts/dev.sh web-build
  # o
  make test
  make web-build
  ```

  La imagen se construye automáticamente la primera vez (`docker/dev.Dockerfile`). Para reconstruirla usa `make dev-build` o `DEV_REBUILD=1 ./scripts/dev.sh ...`.
- **Externa limitaciones del sandbox de inmediato.** En general, cualquier limitación que imponga el sandbox y que no permita continuar con el trabajo debe comunicarse al usuario de inmediato para que este decida si se levanta o no la limitación. No intentes workarounds por tu cuenta.
