# Pruebas

> Para contribuidores: qué pruebas existen, dónde viven, cómo las ejecuto de forma segura y las listas de comprobación que sigo antes de un PR y antes de una release.

El [gate local](local-gate.md) ejecuta casi todo esto en cada commit y es el dueño de los hooks de git y de CI.

## Niveles de prueba

- **Pruebas unitarias de paquete** bajo `pkg/`: sin preparación ni red, aisladas con `t.TempDir()` y `t.Setenv()`.
- **Pruebas de la GUI** bajo `cmd/gui/`: llaman a métodos de `App` sin una ventana de Wails.
- **Pruebas del frontend**: `npm test` ejecuta pruebas de Node y pruebas de componentes con jsdom, sin Wails ni credenciales.
- **Pruebas de integración del modo remoto**: las etiquetas `sshd_integration` y `remote_host`; consulta [Pruebas del modo remoto](#pruebas-del-modo-remoto).
- **Prueba de escenario**: `TestScenario_FullLifecycle` en `pkg/ops` ejecuta 11 pasos ordenados, desde añadir una cuenta hasta borrarlo todo, contra un proveedor real. Necesita el [fixture](#el-fixture-de-pruebas); `-short` la omite.

Todo lo que está fuera de `pkg/` necesita `dist`, que `wails build` también crea:

```bash
(cd cmd/gui/frontend && npm ci && npm run build)
```

## Dónde viven las pruebas

- `pkg/<package>/*_test.go`: una suite por paquete, más `fuzz_test.go` y sus semillas de `testdata/fuzz/` en seis paquetes. `pkg/ops` contiene el escenario y su cargador, `fixture_test.go`.
- `pkg/remote`: un `ssh` falso (`fakessh_test.go`), las pruebas de sshd (`*integration_test.go`, con el harness `itdocker_test.go`) y el harness de equipo real `ithost_test.go`.
- `cmd/gui/*_test.go`: métodos enlazados, el contrato del servidor, comprobaciones de solo lectura, el daemon y `remote_smoke_test.go`.
- `cmd/gui/serverbin/`: comprueba cada `gitbox-server` incrustado contra su SHA-256 fijado.
- `cmd/gui/frontend/src/lib/**/*.test.mjs`: lógica del frontend; `components/*.dom.test.mjs`: pruebas de componentes.
- `internal/secretcheck`: falla con cualquier campo de salida con nombre de token que no esté en la lista permitida.
- `test/sshd`, `test/fakeforge`, `test/fleetbench`: la imagen de sshd, una forja Gitea falsa y el benchmark de refresco.
- `scripts/test-*.sh`, `scripts/test_docs_parity.py`, `scripts/test_ui_labels.py`, `scripts/test_readability.py`, `ai/scripts/test_*.py`: las suites del instalador, el health check, los hooks de git, el alcance del gate, la paridad de la documentación, las etiquetas de la interfaz, la legibilidad y el harness de IA.

`ai/context/testing-patterns.md` contiene la tabla de comandos por paquete, los helpers y las reglas de nombres.

## El fixture de pruebas

El escenario y `--test-mode` leen `test-gitbox.json` en la raíz del repositorio: un `gitbox.json` cuyas cuentas pueden llevar un token `_test`.

### Prepararlo

```bash
cp json/test-gitbox.json.example test-gitbox.json
```

El archivo está en el gitignore porque contiene tokens reales. Nunca hagas commit de él. Cada cuenta a la que las pruebas pueden llamar recibe un token:

```json
"github-alexdev": {
  "provider": "github",
  "_test": { "token": "ghp_xxxxxxxxxxxxxxxxxxxx" }
}
```

Las cuentas sin `_test` no reciben llamadas a la API. El escenario usa la primera fuente, por orden de clave, que tenga repositorios y token, y ese token necesita los permisos de una [credencial de token](credentials.md#cómo-crear-un-pat). Para una prueba de primer arranque, el fixture no tiene cuentas ni fuentes, tiene un `global.roots` válido, `global.language` `en` o `es`, y un `"_test": {"firstRun": true}` en el nivel superior.

### Cuentas GCM

GCM no tiene token que guardar. Dejo `_test` fuera de las cuentas GCM: el escenario las omite y quedan disponibles para comprobaciones manuales en `--test-mode`.

### Verificar los tokens y las claves SSH

```bash
./scripts/setup-credentials.sh
```

Verifica cada token `_test` y prepara claves SSH por máquina en el `credential_ssh.ssh_folder` del fixture, nunca en `~/.ssh/config`, en esta máquina y en cada remoto de `.env`; [Multiplataforma](multiplatform.md#fixture-de-pruebas-y-credenciales) lista sus pasos. Cuando todas las líneas muestran un `ok` verde, el fixture está listo.

### Seguridad

- El harness y `--test-mode` sustituyen `global.roots` por un único directorio temporal, así que cada clon y cada archivo de configuración acaban ahí y se borran después.
- `credential_ssh.ssh_folder` sale del fixture. Lo apunto a una carpeta aislada como `~/.gitbox-test/ssh`.
- La ejecución se detiene de inmediato cuando `ssh_folder` es `~/.ssh` o una raíz es el directorio de configuración de gitbox (`~/.config/gitbox`).

El cargador define `GITBOX_TOKEN_<KEY>` para cada token y apunta el SSH de git a la configuración del fixture mediante `GIT_SSH_COMMAND`.

## Ejecutar las pruebas

De la más rápida a la más lenta:

```bash
go test -short ./...                                  # pruebas unitarias, sin fixture
(cd cmd/gui/frontend && npm run check && npm test)    # comprobación de tipos y pruebas del frontend
go test -v -run TestScenario ./pkg/ops/               # el escenario
go test -v -p 1 -count=1 ./...                        # todo, sin caché
GitboxApp --test-mode                                 # la aplicación contra el fixture
```

`--test-mode` encuentra el fixture subiendo desde el directorio actual, escribe una configuración desechable con las mismas comprobaciones de seguridad e inyecta los tokens como variables de entorno. Mi configuración real y mis clones quedan intactos, y el directorio temporal desaparece al salir. Un arranque que recibe una ventana de prueba ya abierta solo le reenvía sus argumentos.

`npm run test:dom` ejecuta solo la suite de componentes. jsdom no renderiza, así que compruebo el renderizado y el foco en la aplicación empaquetada.

### Ejecuciones de regresión focalizadas

- `go test ./cmd/gui/ -run TestBoundSurface`: el conjunto de métodos enlazados frente a los bindings generados.
- `go test -race -short ./cmd/gui/ ./pkg/config/ ./pkg/git/...`: coordinación del refresco, cancelación, guardados parciales y helpers de credenciales bloqueados.

Las pruebas de concurrencia usan servidores de loopback y una configuración de git aislada. Un `wsl.exe` falso que escribe un centinela demuestra que la detección de WSL nunca lo ejecuta. Nunca ejecutes `wsl.exe` ni un `bash` a secas para sondear un equipo Windows: sin WSL piden instalarlo.

## Comprobación de salud

```bash
./scripts/health.sh              # todas las comprobaciones, una línea de resumen cada una
./scripts/health.sh go svelte    # solo algunas comprobaciones ("go" = todas las de Go)
./scripts/health.sh -v           # todos los hallazgos en lugar de los 15 primeros
```

Es de solo lectura, falla con cualquier hallazgo y sale con código 2 ante una comprobación desconocida o ante `fuzz` sin `HEALTH_FUZZ=1`. Cubre gofmt, vet, staticcheck, modernize, govulncheck, deadcode y `go test -short` (más una pasada con race en macOS y Linux); `npm test`, `svelte-check`, los avisos de compilación, el embudo del navegador, los avisos de `npm ci` (npm 11.19 o posterior) y `npm audit`; shellcheck, actionlint, markdownlint, `docs-parity` y las pruebas de su propio comprobador (excepciones en `docs/.parity-ignore`), `ui-labels` y sus pruebas, que comprueban cada etiqueta de la interfaz en negrita de `readme.md` y de la documentación contra el catálogo del idioma de la página (excepciones en `docs/.ui-labels-ignore`), la comprobación de desvío del harness, los fixtures del instalador y su propio `selftest`.

Los analizadores de Go se instalan en versiones fijadas. Mantengo shellcheck 0.11.0, actionlint 1.7.12, pnpm 12.9.1, uv y Node en el `PATH`, como hace CI.

## Pruebas de fuzzing

Un `go test` normal ejecuta los corpus de semillas:

```bash
go test ./pkg/config/ ./pkg/workspace/ ./pkg/status/ ./pkg/rpc/ ./pkg/git/ ./pkg/provider/
```

`HEALTH_FUZZ=1 ./scripts/health.sh fuzz` añade pasadas de mutación para diez objetivos a la vez, cada uno con un número fijo de ejecuciones (unos 10 segundos); el carril de mac y el job de PR de Linux activan la variable. Cubren los viajes de ida y vuelta de la configuración, la eliminación de comentarios JSONC, la contención de las rutas de los clones, el lector de tramas del servidor, `packed-refs`, las cabezas de rama de GraphQL, `ls-remote --symref`, `for-each-ref`, los registros de `git status` y la disposición de carriles del grafo de Historial. Para una ejecución más larga elijo un objetivo:

```bash
go test ./pkg/config/ -run='^$' -fuzz='^FuzzDecodeRoundTrip$' -fuzztime=1m -parallel=2
```

Antes de Go 1.26.12 y 1.27.5, una ejecución temporizada que no encontró nada puede fallar con un simple `context deadline exceeded`, así que el health check usa números de ejecuciones. Guardo una entrada fallida minimizada en `testdata/fuzz/` como semilla de regresión y nunca hago commit de la caché de fuzzing.

## Benchmarks

`scripts/demo-fleet/benchmark.sh <size> <dir>` construye una flota de loopback de 50, 200 o 500 clones. Lanzo la compilación contra ella, aislada mediante `HOME`, `XDG_CONFIG_HOME` y `GIT_CONFIG_GLOBAL`, con `--print-timing`, y me quedo con la mediana de tres ejecuciones por fase. SSH no puede mostrar el pintado de WebView2, así que mido Windows en su escritorio.

`scripts/demo-fleet/refresh-bench.sh 50 <dir> -json <dir>/report.json` (macOS o Linux) maneja una sesión real de `gitbox-server` contra proveedores falsos y un equipo SSH en loopback. Cuenta el tiempo real, los procesos de git, los fetch, las peticiones a proveedores y las conexiones SSH por fase, y falla cuando dos ejecuciones no coinciden. `GITBOX_SERVER=<path>` compara otra compilación.

## Pruebas del modo remoto

El [modo remoto](remote-mode.md) tiene cuatro capas:

- **Pruebas unitarias** en `pkg/remote` y `cmd/gui`, parte de `go test -short`. Un `ssh` falso ejecuta los scripts remotos reales con el `sh` local (Windows las omite). `cmd/gui` añade las comprobaciones del contrato, del servidor hostil, de solo lectura, del canario de tokens y de las claves privadas.
- **La compilación del servidor**: `go test -race -short -tags gitboxserver ./cmd/gui/`.
- **Integración con sshd** mediante `scripts/remote-it.sh`, solo en Linux con Docker. Cada prueba recibe un contenedor nuevo en una red `--internal` sin ruta al exterior, y un servidor compilado con la etiqueta `e2e_sentinel` que registra cada arranque, para que una prueba pueda demostrar que un binario nunca se ejecutó. `GITBOX_SHARDS` fija los procesos en paralelo (3 por defecto) y `GITBOX_IT_RUN` selecciona las pruebas.
- **Equipo real** mediante `scripts/remote-host-it.sh [alias]`, por defecto `SSH_REMOTE_MAC_HOST`. El gate no lo ejecuta; lo ejecuto yo cuando un cambio toca el lado del equipo.

Los canarios demuestran que un token aparece solo en su única petición y en su archivo de credenciales `0600`, y que ninguna línea de clave privada cruza la conexión ni llega a un log. El `TestMain` de `cmd/gui` y las pruebas con ssh falso usan su propio home, así que la preparación de SSH nunca escribe en el `~/.ssh` real.

Las pruebas de equipo real escriben y borran archivos en el home de la cuenta remota, así que debe ser una cuenta desechable. El harness se niega a arrancar sin el marcador `~/.gitbox-it-host` allí, o cuando el alias llega a la cuenta que ejecuta las pruebas. Solo lee la clave del alias y `GITBOX_REMOTE_TEST_KNOWN_HOSTS` (de `SSH_REMOTE_MAC_KNOWN_HOSTS`), con `IdentityAgent none`. En un Mac preparo la cuenta una vez:

```bash
sudo sysadminctl -addUser gitbox-it -fullName "Gitbox IT" -shell /bin/zsh -home /Users/gitbox-it -password -
sudo createhomedir -c -u gitbox-it
sudo dscl . -create /Users/gitbox-it IsHidden 1
sudo dseditgroup -o edit -a gitbox-it -t user com.apple.access_ssh
mkdir -p ~/.cache/gitbox-it && ssh-keygen -q -t ed25519 -N "" -f ~/.cache/gitbox-it/id_ed25519
printf 'localhost %s\n' "$(cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub)" > ~/.cache/gitbox-it/known_hosts
sudo -H -u gitbox-it sh -c 'umask 077; mkdir -p ~/.ssh; cat > ~/.ssh/authorized_keys; touch ~/.gitbox-it-host' < ~/.cache/gitbox-it/id_ed25519.pub
```

Después, un alias `Host` en `~/.ssh/config` antes de cualquier bloque `Host *`, con su nombre en `.env`:

```text
Host gitbox-it-mac
  HostName localhost
  User gitbox-it
  IdentityFile ~/.cache/gitbox-it/id_ed25519
  IdentityAgent none
```

`./scripts/smoke.sh remote-mac` maneja entonces añadir, conectar, log, doctor, desconectar y desinstalar con un `server_dir` temporal.

## Comprobaciones del harness y de los workflows

Para cambios limitados a `ai/`, ejecuto `./scripts/health.sh harness markdown shellcheck actionlint` (las suites del harness y la comprobación de desvío) y omito las pruebas de Go y las compilaciones de la GUI. Antes de un PR sigo ejecutando el health check completo y pruebo las skills de work units en una sesión nueva de Claude Code y de Codex, en solo lectura.

## Comprobaciones manuales

**Auditoría de permisos de credenciales.** Con un `XDG_CONFIG_HOME` temporal, un archivo ficticio con modo `0644` (o una ACL amplia en Windows) muestra un aviso en la barra de estado que abre **Comprobación del sistema**; **Volver a comprobar** lo quita tras la corrección. Nunca relajo los permisos de las credenciales de producción, ni copio archivos de credenciales reales en un fixture, ni imprimo un token real.

**Prueba de identidad de clones.** `scripts/demo-fleet/identity-proof.sh` (macOS o Linux) imprime un fixture de diez clones, que abro con `--test-mode` y sus propios `home`, `xdg` y `global.gitconfig`. En **Configuración git**, `wrong-host`, `include-helper` y `scoped-helper` ofrecen **Reparar**; el panel nunca cambia una configuración ni muestra secretos.

**Capturas de la documentación.** Después de un cambio de interfaz, `./scripts/demo-fleet/shots.sh --only <id>` genera las imágenes afectadas desde la flota de demostración y `./scripts/demo-fleet/shots.sh --verify` demuestra que el conjunto es reproducible: dos construcciones de la flota con los mismos SHA de commit y dos generaciones con los mismos píxeles. Consulta [Capturas de la documentación](developer-guide.md#capturas-de-la-documentación).

## Lista de comprobación previa al PR

Ejecuto esto antes de cada push o PR. `/test-plan` en Claude Code o `$test-plan` en Codex lo automatiza.

- [ ] `./scripts/gate.sh` pasa en el commit final; cubre los cuatro puntos siguientes en todas las plataformas
- [ ] `./scripts/health.sh` pasa
- [ ] Las pruebas focalizadas del área modificada pasan (`go test ./pkg/<area>/ ./cmd/gui/`)
- [ ] `cd cmd/gui && wails build` termina bien tras copiar los iconos ([Compilar desde el código fuente](developer-guide.md#compilar-desde-el-código-fuente))
- [ ] `cmd/gui/build/bin/GitboxApp --version` imprime `GitboxApp <version> (<sha>)`
- [ ] `./scripts/ship.sh` y `./scripts/smoke.sh` pasan en cada remoto de `.env` (se omite cuando no tiene ninguno)

Para la documentación también ejecuto `./scripts/health.sh docs-parity ui-labels`, y `uv run scripts/readability.py` para comparar la puntuación de cada página con la anterior; ese informe nunca falla. Cuando el cambio toca una de estas áreas, la compruebo en la máquina de desarrollo:

- [ ] Configuración: carga, y el cambio sobrevive a un reinicio
- [ ] Credenciales: las palabras de salud de la cuenta coinciden con el estado real de la credencial
- [ ] Reconciliación del disco o contenedores: un clon dejado bajo una raíz se adopta o aparece en **Clones sin ubicar** al siguiente foco, y una edición hecha durante el escaneo sobrevive a un reinicio
- [ ] GUI: la pantalla modificada se renderiza en los temas claro y oscuro
- [ ] Windows: no aparece ningún destello de ventana de consola

## Lista de comprobación completa de release

Ejecuto esto antes de etiquetar una release.

### Automatizadas

- [ ] `./scripts/health.sh` pasa
- [ ] `go test ./...` pasa con `test-gitbox.json`, incluido `TestScenario_FullLifecycle`
- [ ] `./scripts/ship.sh` deja la GUI en cada remoto, y `./scripts/smoke.sh all` imprime una versión en todos
- [ ] `./scripts/sign-release.sh --check` pasa, así que la clave de release está en el agente SSH
- [ ] `create-dmg` está instalado en el Mac que ejecuta `./scripts/release-macos.sh`

### Verificación de la GUI (interactiva, todas las plataformas)

Lanzo con los comandos que imprimen `./scripts/run-commands.sh` (configuración real) o `./scripts/test-commands.sh` (fixture). [Usar Gitbox](gui-guide.md) describe el comportamiento esperado.

- [ ] La aplicación se abre; en Windows sin destello de consola
- [ ] Primer arranque con un `XDG_CONFIG_HOME` vacío: carpeta, **Configuración guiada**, **Iniciar sesión con el navegador** o **Usar un token** (**Cambiar los datos** mantiene la carpeta), primer proyecto, **Descargar**
- [ ] **Añadir cuenta** abre el formulario; editar y renombrar mantienen los clones, la vista y la credencial
- [ ] Las vistas de la barra lateral se abren; ⌘B / Ctrl+B la pliega por sesión y sobrevive a un reinicio
- [ ] Pestañas de sesión: ⌘1, ⌘9, ⌘T y ⌘W (Ctrl en los demás sistemas) funcionan fuera de los campos de texto; arrastrar reordena los equipos
- [ ] Las pestañas de equipos sobreviven a un reinicio, en la vista de pestañas y en la de píldora: el siguiente arranque muestra **Este ordenador**, vuelve a abrir los equipos abiertos en su orden, salvo los cerrados, y luego muestra el equipo que estaba en pantalla en cuanto conecta; un equipo que falla deja su pestaña en estado de fallo
- [ ] Tarjeta de cuenta: palabras de salud con su corrección, **Pull**, **Buscar** y **Crear**
- [ ] La configuración de credenciales funciona para token, GCM y SSH
- [ ] **Buscar proyectos**, con cuentas sintéticas lejos de las credenciales de producción, mantiene **Seleccionar todo** y sus botones accesibles en listas largas; **Añadir y Pull** clona
- [ ] **Pull de todo** y **Fetch de todo** actualizan los puntos y la barra de estado
- [ ] Un clon con un archivo sin seguimiento muestra **1 cambio local · protegido**, en inglés y en español
- [ ] El panel de detalle lista los commits entrantes sin hacer fetch
- [ ] En un clon de prueba con un remoto bare local, **Guardar versión** en la línea del Historial hace commit de los archivos elegidos como la cuenta, y **Publicar** los sube; un hook pre-commit que falla y un push rechazado se explican sin salida de git
- [ ] **Mostrar plan antes de Pull de todo** lista cada acción y cancela limpiamente
- [ ] **Preferencias** → **Este ordenador** → **Clones**: añadir, hacer predeterminada, quitar; con dos raíces **Clonar** pregunta cuál
- [ ] **Clones sin ubicar**: **Adoptar**, **Ignorar**, **Mostrar ignorados**, **Dejar de ignorar**; una raíz desconectada muestra **Raíz no disponible**
- [ ] Un `.git/config.lock` avisa en **Requiere atención**; **Reintentar reparación** lo quita
- [ ] Los pliegues de contenedores y las filas **sin clonar** de `.code-workspace` sobreviven a un reinicio
- [ ] Un `ui_mode` sobrante abre con **Modo borrar** y filas completas
- [ ] El + de las pestañas ofrece **Conectar a un equipo SSH…**, **Ver el registro de conexión** y **Gestionar equipos remotos…**
- [ ] **Gestionar equipos remotos…** se abre bajo **Este ordenador**, también desde `--remotes-window`; **Volver** y **Esc** regresan
- [ ] La barra de estado mantiene dos líneas; los mensajes urgentes ganan y luego vuelven los recuentos
- [ ] Una configuración v5 abre en **Requiere atención**, guarda una copia de seguridad y se guarda como `version: 6`
- [ ] **Comprobación del sistema** y el **Gestor** de terminales se abren; el tema sigue al sistema operativo

### Flujos de credenciales (interactivos, por plataforma)

- [ ] Windows: token, GCM (navegador), SSH (generación de claves)
- [ ] macOS: token, GCM (navegador), SSH
- [ ] Linux: token, GCM (navegador en una sesión de escritorio), SSH

### Actualización y cambio de versión mayor (al menos una plataforma)

- [ ] Con una release firmada más nueva, la píldora de actualización verifica, aplica y reinicia en ella
- [ ] En Windows, actualizar bajo `Program Files` muestra un aviso de Control de cuentas de usuario que nombra `GitboxApp.exe` y no deja ningún archivo `.cmd`
- [ ] La píldora de la AppImage de Linux abre la página de la release en lugar de actualizar
- [ ] Una instalación v1 pasa a v2 y mantiene su `gitbox.json`

Las pruebas de `pkg/update` cubren las rutas que fallan de forma segura (firma ausente o no válida, checksum ausente).

### Notas por plataforma

| Área | Windows | macOS | Linux |
| --- | --- | --- | --- |
| Almacén de GCM | Windows Credential Manager | Llavero de macOS | `secretservice` (por defecto) o `gpg` |
| Agente SSH | Agente de OpenSSH o Pageant | ssh-agent del sistema | ssh-agent del sistema |
| Binario de Git | `git.exe` (Git for Windows) | `/usr/bin/git` o Homebrew | `git` del sistema |
| Apertura del navegador (GCM) | Siempre funciona | Funciona incluso por SSH | Necesita `DISPLAY` o `WAYLAND_DISPLAY` |
| Framework de GUI | Wails + WebView2 | Wails + WebKit | Wails + WebKitGTK |
| Ruta de configuración | `~/.config/gitbox/` | `~/.config/gitbox/` | `~/.config/gitbox/` |

`XDG_CONFIG_HOME` sustituye la ruta de configuración en todas las plataformas.

## Añadir comprobaciones nuevas

Para una función nueva añado su prueba automatizada junto al código, un paso manual en la lista de comprobación correspondiente y una fila en la tabla de plataformas cuando se comporta de forma distinta según el sistema operativo.
