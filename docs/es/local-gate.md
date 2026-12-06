# Gate local

> Para maintainers: cómo `scripts/gate.sh` verifica un commit en mis propias máquinas, qué imponen los git hooks y qué sigue ejecutándose en GitHub.

`scripts/gate.sh` verifica un commit exacto en macOS, Linux y Windows en paralelo, además de las pruebas sshd del modo remoto. Es el gate de merge.

## Por qué uso un gate local

Los runners alojados dejaban el trabajo de macOS en cola hasta 15 minutos, y los runners propios en un repositorio público podían ejecutar código del pull request de un fork. El gate local se ejecuta en hardware que controlo y solo con código que he revisado.

## Cómo funciona una ejecución

1. El gate rechaza los cambios sin commit en archivos versionados: prueba el `HEAD` con commit, nunca el árbol de trabajo.
2. Empaqueta `HEAD` y sus tags en un bundle y copia el bundle y `scripts/gate-lane.sh` al host de cada carril, bajo `~/.cache/gitbox-gate/in/`.
3. Elige el [alcance](#alcance-ejecutar-solo-lo-que-cambió): los carriles que el commit puede cambiar y los carriles que heredan un pase de un ancestro verificado.
4. Los carriles se ejecutan a la vez, cada uno en un slot de trabajo en `~/.cache/gitbox-gate/slot-<lane>-<n>`, con los archivos temporales bajo `~/.cache/gitbox-gate/t-<lane>-<n>` en lugar de `/tmp`. Una [raíz de trabajo](#carpeta-de-trabajo-en-otro-disco) mueve ambos a otro disco.
5. El gate imprime una línea por carril y guarda cada log en `${TMPDIR:-/tmp}/gitbox-gate/<sha>/<lane>.log`.
6. Cuando todos los carriles pasan, registra un marcador para el SHA.

### Slots de trabajo

Un carril reutiliza su slot de una ejecución a otra. Antes de las comprobaciones, fuerza el checkout del commit y borra todo archivo no versionado o ignorado con `git clean -ffdx`, y después comprueba que `git status --porcelain --ignored` está vacío: el slot queda tan limpio como un clon nuevo. Las rutas fijas importan porque Go indexa sus cachés de build, vet y pruebas por el directorio del paquete y por el entorno que leen las pruebas, `TMPDIR` entre ellas. Con una carpeta nueva por commit, cada ejecución recompilaba el módulo y volvía a ejecutar todas las pruebas. En un slot, un paquete cuyas entradas no cambiaron obtiene su resultado en caché. Una prueba que lista una carpeta convierte cada entrada de esa carpeta en una entrada de la caché, y una que resuelve una ruta a través de una carpeta convierte en entrada la fecha de esa carpeta. Por eso las pruebas de `cmd/gui` se ejecutan desde una carpeta propia y leen sus propios archivos del binario de pruebas, así que nada de lo que una ejecución reconstruye o reescribe en `cmd/gui` (`frontend/dist`, `frontend/wailsjs`, `build/`, los archivos del servidor, los recursos del build de Windows) llega a su clave de caché (#592).

Una carpeta de bloqueo reserva un slot para una ejecución, así que los gates del mismo carril desde varios worktrees toman el siguiente slot libre. Una ejecución fallida deja su clon en el slot hasta la siguiente ejecución de ese slot. Un slot sin usar durante dos semanas desaparece en la siguiente ejecución de su carril.

`./scripts/gate.sh --fresh` vuelve a ejecutar todas las pruebas de Go (`GOFLAGS=-count=1`) y no hereda nada. Lo uso cuando algo fuera del repositorio cambió en un host, como Git, Go o el sistema, porque la caché de pruebas de Go no ve lo que una prueba lee a través de otro programa.

## Carriles

Todos los carriles salvo remote-it compilan como un release: el frontend, los tres binarios `gitbox-server` (comprobados contra su SHA-256 fijado) y la GUI con `wails@v2.16.0 build -tags serverbin`. Comprueban que los bindings regenerados coinciden con los del commit, y `scripts/check-gui-artifact.sh` comprueba el sello, los tres destinos del servidor y el límite de tamaño de `scripts/size-ceilings.txt`.

- **mac**: `HEALTH_FUZZ=1 ./scripts/health.sh` (todos los checkers, incluidos los nueve objetivos fuzz y la comprobación de deriva del harness) y las tres suites de coordinación. El build apunta a macOS 13.
- **linux**: `go vet ./...`, `go test -short ./...` y `bash scripts/test-bootstrap.sh`, y después el build con `-tags webkit2_41`.
- **win**: las tres suites de coordinación, `go test -short ./...` y los fixtures de bootstrap, y después el build. Fija `core.autocrlf=false` y `core.longpaths=true` solo mediante `GIT_CONFIG_COUNT`, así que la config global de Git del host nunca cambia.
- **remote-it**: `scripts/remote-it.sh` en el host linux, en `GITBOX_SHARDS` procesos (5 por defecto), cada prueba contra un contenedor nuevo. Da a cada proceso más o menos los mismos segundos de pruebas, a partir de los tiempos medidos en `scripts/remote-it-weights.txt`, y comprueba que entre todos los procesos ejecutan cada prueba una vez. No compila ninguna GUI. Consulta [Pruebas › Pruebas del modo remoto](testing.md#pruebas-del-modo-remoto).

La comprobación de salud ejecuta sus checks de Go y sus checks de frontend, scripts y documentación como dos flujos a la vez, después del check de build del frontend, porque toda compilación Go de `cmd/gui` incrusta `frontend/dist`.

Las pruebas contra un host real (`scripts/remote-host-it.sh`) necesitan una cuenta de Mac desechable, así que no son un carril. Las ejecuto a mano cuando un cambio toca el lado del host del modo remoto, y lo indico en el PR.

## Hosts

Los hosts salen de `.env` ([Multiplataforma](multiplatform.md)). Un carril se ejecuta en local cuando esta máquina coincide con su plataforma, y por SSH en caso contrario:

```bash
SSH_WIN_HOST="user@windows-host"     # carril win (o SSH_WIN_INTEL_HOST)
SSH_LINUX_HOST="user@linux-host"     # carriles linux y remote-it
SSH_MAC_ARM_HOST=""                  # carril mac; vacío cuando el gate se ejecuta en ese Mac
```

Un worktree enlazado usa el `.env` del clon principal. Cada host necesita SSH por clave sin preguntas, `git`, Go, Node con npm, `ssh-keygen` de OpenSSH 8.2 o posterior y `bash` (Git Bash en Windows). Los carriles mac y win necesitan `uv`, y el carril mac las [herramientas de la comprobación de salud](testing.md#comprobación-de-salud). El host Linux necesita `libgtk-3-dev libwebkit2gtk-4.1-dev`; Debian funciona igual que Ubuntu. El carril remote-it necesita Docker allí, con el usuario SSH en el grupo `docker`; Docker Desktop en macOS no alcanza las IP de los contenedores, así que solo funciona en Linux. La primera ejecución en un host llena las cachés de Go, npm y Wails.

### Lanzar el gate desde Windows

Lanzo el gate desde Git Bash en la estación de trabajo Windows con el mismo comando. Su `.env` deja vacío el host de Windows y nombra los otros dos:

```bash
SSH_WIN_INTEL_HOST=""               # carril win; vacío cuando el gate se ejecuta en este PC
SSH_MAC_ARM_HOST="user@mac-host"    # carril mac, por SSH
SSH_LINUX_HOST="user@linux-host"    # carriles linux y remote-it
```

El carril win se ejecuta aquí y los otros tres por SSH. El alcance, los marcadores, `--only`, `--skip`, `--full` y `--report` funcionan igual que desde el Mac. Lo que cambia:

- Los scripts usan el cliente OpenSSH de Windows, porque el de Git Bash no alcanza un agente SSH en Windows ([Multiplataforma › Resolución de problemas](multiplatform.md#resolución-de-problemas)).
- El carril mac se ejecuta en una sesión SSH, que se salta el perfil de inicio de sesión y encuentra bloqueado el llavero de inicio de sesión. El carril añade él mismo Homebrew, Go y las carpetas de herramientas del usuario al `PATH`, y nada en él lee el llavero.
- `--report` ejecuta `gh` en la máquina que lanza el gate, así que esa máquina necesita la sesión de `gh` del dueño del repositorio.
- Un marcador vive en el clon de la máquina que ejecutó el gate. Otra máquina solo ve el resultado como el estado `local-gate` que publica `--report`.

Desde Windows, un gate completo tarda unos 4m30s cuando la caché de pruebas de Go del carril win está vacía y unos 1m50s cuando está caliente. El `go test -short ./...` del carril win pasa de 232 a unos 20 segundos entre los dos. [Multiplataforma › Un Dev Drive en Windows](multiplatform.md#un-dev-drive-en-windows) explica adónde va ese tiempo.

### Carpeta de trabajo en otro disco

Cada carril trabaja bajo `~/.cache/gitbox-gate` en su host. Para llevar ese trabajo a un disco más rápido, fijo la clave de la plataforma en `.env`:

```bash
CACHE_ROOT_WIN_INTEL="D:/dev/.cache"   # el carril win trabaja bajo D:/dev/.cache/gitbox-gate
```

Las claves siguen los nombres de los hosts SSH: `CACHE_ROOT_MAC_ARM`, `CACHE_ROOT_MAC_INTEL`, `CACHE_ROOT_WIN_INTEL`, `CACHE_ROOT_WIN_ARM` y `CACHE_ROOT_LINUX`. Decide el `.env` de la máquina que lanza el gate, también para los carriles que ejecuta por SSH. Una clave vacía mantiene `~/.cache`.

La clave mueve juntos el repositorio de caché, el clon y la carpeta temporal, porque el clon enlaza con hardlinks los objetos del repositorio de caché. El bundle y el script del carril siguen llegando a `~/.cache/gitbox-gate/in/`. El valor debe ser una ruta absoluta formada por letras, dígitos, `_`, `-`, `.`, `/` y `:`, porque viaja dentro de un comando SSH. También debe nombrar una carpeta real: las pruebas comparan las rutas que construyen con las que informan Git y el sistema, y un enlace simbólico o una junction de Windows en el camino hace que difieran, así que el carril se niega a empezar. Mantengo la ruta corta, porque las pruebas construyen rutas de socket bajo la carpeta temporal.

En Windows la apunto a un Dev Drive. [Multiplataforma › Un Dev Drive en Windows](multiplatform.md#un-dev-drive-en-windows) tiene la configuración y lo que ahorra.

## Alcance: ejecutar solo lo que cambió

Un carril cuyas entradas no cambiaron desde un commit que lo pasó no aporta nada. El gate busca la base verificada: el ancestro de primer padre de `HEAD` más cercano, `HEAD` incluido, cuyo árbol tiene un marcador `pass` completo (`scripts/gate-scope.sh --base`). Un marcador avala su árbol, así que el squash merge de un head de PR verificado también es una base verificada. Después:

- **Mismo árbol que la base:** el pase de la base cubre `HEAD`. No se ejecuta ningún carril y el gate registra el marcador al momento.
- **Solo documentación desde la base:** lo decide `scripts/gate-scope.sh --docs`. El carril mac ejecuta los checks de salud que leen documentación (`markdown`, `docs-parity`, `ui-labels`, `harness`) y las suites de coordinación, y el carril win ejecuta las suites de coordinación. Los carriles linux y remote-it heredan el pase de la base. Documentación es todo lo que hay bajo `docs/`, un archivo Markdown fuera de `cmd/`, `pkg/`, `internal/`, `test/`, `scripts/` y `ai/scripts/`, una captura bajo `assets/` que no sea el icono de la app ni esté en `assets/svg/`, y el manifiesto de capturas `scripts/demo-fleet/shots/manifest.json`. Ningún build, prueba de Go, prueba del frontend ni script lee esas rutas.
- **Cualquier otra cosa:** los carriles mac, linux y win se ejecutan completos. remote-it hereda el pase de la base cuando `scripts/gate-scope.sh` dice que el diff no puede cambiarlo: nada bajo `pkg/remote/`, `test/sshd/` o `test/fakeforge/`, ni `go.mod`, `go.sum`, los scripts del gate o un archivo Go que no sea de pruebas y que el carril compile. Cualquier duda cuenta como necesario.

Un carril heredado se ejecutó sobre la base, y sus entradas en `HEAD` son las mismas, así que el marcador sigue siendo un `pass` completo. Registra `scope`, `base` e `inherited`. Sin una base verificada en los últimos 200 commits, se ejecutan todos los carriles.

## Ejecutar el gate

```bash
./scripts/gate.sh                  # lo que cambió desde la base verificada
./scripts/gate.sh --full           # todos los carriles, sin heredar nada
./scripts/gate.sh --fresh          # todos los carriles, y todas las pruebas de Go otra vez
./scripts/gate.sh --only linux     # un carril (repetible)
./scripts/gate.sh --skip win       # todos los carriles menos uno (repetible)
./scripts/gate.sh --report         # publica el marcador de HEAD como estado de commit
```

Un commit cuyo propio marcador ya dice `pass` se detiene al momento; `--full` lo vuelve a ejecutar.

`--only` y `--skip` registran un marcador **parcial**, para cuando un host está caído; el PR lo indica. No heredan nada.

`--auto` omitía remote-it contra `origin/main` y registraba un marcador parcial con `auto_skip=remote-it`. Ahora lo hace el alcance con un pase completo, así que `--auto` se sigue aceptando y no cambia nada. `/merge-pr` sigue aceptando un parcial antiguo con `auto_skip=remote-it` tras volver a comprobar el alcance. Cualquier otro marcador parcial necesita mi aceptación explícita.

`--report` publica el marcador de un commit ya subido como estado `local-gate`: `success` para un pase completo, `pending` para uno parcial. La descripción termina con el alcance y la base cuando se heredó un carril.

## Marcadores y el hook pre-push

El marcador vive en `$(git rev-parse --git-common-dir)/gitbox-gate/<sha>`, compartido por todos los worktrees. Un carril que falla lo elimina; una nueva ejecución con `--only` o `--skip` que pasa conserva un pase completo anterior.

`.githooks/pre-push` lo impone:

- Un push que actualiza `main` necesita un marcador `pass`. Uno `partial` solo pasa con `GATE_ALLOW_PARTIAL=1`.
- Un push a otra rama ejecuta `gofmt -s -l`, `go vet ./...` y `go test -short ./...` salvo que el commit tenga marcador, y compila antes el frontend cuando falta `cmd/gui/frontend/dist`.
- Los push de tags y los borrados de ramas se saltan el gate y las comprobaciones de Go.

`/merge-pr` solo hace merge de un head de PR con marcador `pass` o con un estado `local-gate` correcto, y nunca por encima de un check de GitHub fallido. Un rebase cambia el SHA, así que el gate vuelve a ejecutarse. [worktree-workflow.md](worktree-workflow.md) explica cómo fusionar varios PR con un solo gate.

## Git hooks

Activo los hooks una vez por clon:

```bash
git config core.hooksPath .githooks
```

Ningún commit lleva atribución a una IA (un trailer de coautor IA, un trailer de sesión o un pie "generated with"): un squash merge lo copiaría a `main`. `.githooks/commit-msg` rechaza ese mensaje, y `pre-push` rechaza cualquier commit subido o mensaje de tag anotado que lo contenga, sea cual sea la ref. Ambos usan `.githooks/ai-attribution.sh`, que `/merge-pr` también ejecuta sobre el texto del PR. Los coautores humanos y las menciones simples de una herramienta están permitidos.

Nada en GitHub exige un check; el ruleset solo protege `main` contra el borrado y los force push. `git push --no-verify` se salta el hook, así que nunca lo uso sobre `main`.

## Qué queda en GitHub

Nada en GitHub arranca por sí solo: un pull request, un push a `main` o un push de tag no ejecutan ningún workflow. Dos workflows quedan como herramientas manuales:

- `.github/workflows/pr.yml` ejecuta el trabajo `check` de Linux: `HEALTH_FUZZ=1 ./scripts/health.sh`, un build de la GUI para Linux y un smoke `--version` en un runner `ubuntu-22.04` limpio. Lo lanzo con `gh workflow run pr.yml --ref <branch>` cuando quiero una comprobación en una máquina que no es mía.
- `.github/workflows/ci.yml` es la alternativa de release para cuando un host de compilación no está disponible. Su trabajo `test` ejecuta vet, las pruebas cortas y las tres suites de coordinación en Linux y Windows, y después compila sus assets de release; con `draft=true` también crea el release en borrador ([Releases](releasing.md#alternativa-en-ci)). `gh workflow run ci.yml -f version=v0.0.0` es un ensayo que se salta el trabajo de release.

Ni el gate ni CI lanzan la GUI; eso lo compruebo a mano en cada escritorio.

## Replicar el gate en otro repositorio

1. Copio `scripts/gate.sh`, `scripts/gate-lane.sh` y los helpers que usan de `scripts/_common.sh`.
2. Edito los pasos de los carriles en `gate-lane.sh` para el build, las pruebas y el smoke del proyecto. Mantengo el slot de trabajo limpio, sus rutas fijas y la subshell de `step()`, porque bash ignora `set -e` dentro de una función llamada desde un `if`.
3. Creo un `.env` con un host SSH por plataforma, compruebo `ssh -o BatchMode=yes <host> true`, instalo la cadena de herramientas y caliento las cachés con una ejecución.
4. Añado la comprobación del marcador al hook `pre-push` y al procedimiento de merge.
5. Quito los checks de estado obligatorios de GitHub, mantengo la protección contra borrado y force push, y conservo trabajos nativos solo donde un release los necesita.

## Resolución de problemas

- **"host unreachable" al instante:** el gate comprueba SSH con un tiempo límite de 10 segundos y `BatchMode`. Despierto el host o arreglo su clave, o uso `--skip <lane>` y acepto un marcador parcial.
- **"uncommitted changes to tracked files":** hago commit primero.
- **Falla un carril:** el resumen muestra el final de su log y la ruta del log; el clon se queda en su slot en ese host hasta la siguiente ejecución de ese slot.
- **"every work slot of lane … is locked":** 32 ejecuciones de ese carril ocupan un slot, o ejecuciones interrumpidas dejaron sus bloqueos. Un bloqueo de más de tres horas desaparece en la siguiente ejecución; borro a mano una carpeta `lock-<lane>-<n>` más reciente solo cuando no se ejecuta ningún gate.
- **Las pruebas de Windows fallan por archivos bloqueados:** un handle abierto bloquea la limpieza de temporales. Cierro el handle de forma explícita.
