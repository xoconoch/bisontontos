# AGENTS.md

## Reglas del repositorio

- **Releases solo bajo indicación del usuario.** No publiques releases ni ejecutes comandos de publicación/release salvo que el usuario lo indique explícitamente.
- **Commits atómicos.** Haz commits pequeños y acotados a un solo cambio lógico; no mezcles cambios no relacionados en el mismo commit.
- **Usa las herramientas de desarrollo a través de Docker.** No dependas de Nix ni de herramientas instaladas en el host/sandbox; ejecuta build, tests, lint y npm mediante `./scripts/dev.sh` o el `Makefile`:

  ```sh
  ./scripts/dev.sh test
  ./scripts/dev.sh web-build
  # o
  make test
  make web-build
  ```

  La imagen se construye automáticamente la primera vez (`docker/dev.Dockerfile`). Para reconstruirla usa `make dev-build` o `DEV_REBUILD=1 ./scripts/dev.sh ...`.
- **Externa limitaciones del sandbox de inmediato.** En general, cualquier limitación que imponga el sandbox y que no permita continuar con el trabajo debe comunicarse al usuario de inmediato para que este decida si se levanta o no la limitación. No intentes workarounds por tu cuenta.
- **Levanta un contenedor Docker fresco al finalizar cada tarea.** Antes de responder, construye una imagen nueva con los cambios y arranca un contenedor nuevo para que el usuario pueda evaluar el resultado (reemplaza cualquier contenedor anterior que use el puerto 8080). Usa el `Dockerfile` de producción y monta `./bisontontos_data:/data` con `.env`:

  ```sh
  docker build -t bisontontos:eval .
  docker ps -q --filter "publish=8080" | xargs -r docker rm -f
  docker rm -f bisontontos-eval 2>/dev/null || true
  docker run -d --name bisontontos-eval --restart unless-stopped \
    --user "$(id -u):$(id -g)" -p 8080:8080 --env-file .env \
    -v "$PWD/bisontontos_data:/data" bisontontos:eval
  ```

## Uso de `scripts/dev.sh`

`./scripts/dev.sh` ejecuta las herramientas dentro del contenedor Docker de desarrollo, montando el repo en `/work` y usando volúmenes para las cachés de Go y npm. Nunca requiere instalar Go/Node directamente en el sandbox.

| Comando | Qué hace |
| --- | --- |
| `./scripts/dev.sh shell` | Abre una shell bash dentro del contenedor con el repo montado. |
| `./scripts/dev.sh test` | Ejecuta `go test ./...`. |
| `./scripts/dev.sh build` | Compila el backend con `go build` y genera `./bisontontos`. |
| `./scripts/dev.sh lint` | Ejecuta `golangci-lint run`. |
| `./scripts/dev.sh vet` | Ejecuta `go vet ./...`. |
| `./scripts/dev.sh web-ci` | Instala dependencias del frontend con `npm --prefix web ci`. |
| `./scripts/dev.sh web-build` | Compila el frontend SvelteKit (`npm --prefix web run build`). |
| `./scripts/dev.sh web-dev` | Levanta el dev server del frontend en `0.0.0.0:5173` (publica el puerto 5173). |
| `./scripts/dev.sh go-run` | Levanta el backend con `go run .` en el puerto 8080 (publica el puerto 8080). |
| `./scripts/dev.sh <comando...>` | Ejecuta cualquier comando dentro del contenedor, por ejemplo `./scripts/dev.sh go version`. |
| `./scripts/dev.sh help` | Muestra la ayuda con los subcomandos disponibles. |

Ejemplos:

```sh
# Correr tests y lint como en CI
./scripts/dev.sh test
./scripts/dev.sh lint

# Equivalente con Makefile
make test
make lint

# Comando arbitrario dentro del contenedor
./scripts/dev.sh sqlite3 --version

# Reconstruir la imagen de desarrollo tras cambiar docker/dev.Dockerfile
make dev-build
# o
DEV_REBUILD=1 ./scripts/dev.sh test
```

Variables de entorno útiles del wrapper:

- `DEV_IMAGE`: nombre/tag de la imagen (por defecto `bisontontos-dev:local`).
- `DEV_REBUILD=1`: fuerza reconstruir la imagen antes de ejecutar el comando.
- `DEV_DOCKER_BUILD_NETWORK`: red para `docker build` (en Linux por defecto `host` para funcionar detrás del proxy del sandbox).
- `DEV_GO_VOLUME`, `DEV_GOCACHE_VOLUME`, `DEV_NPM_VOLUME`: nombres de los volúmenes de caché.
