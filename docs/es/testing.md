# Pruebas

> Para contribuidores: qué pruebas existen, dónde viven, cómo las ejecuto de forma segura y las listas de comprobación que sigo antes de un PR y antes de una release.

Tres palabras vuelven en esta página. La comprobación de salud (health check) es `./scripts/health.sh`, que ejecuta todos los linters, analizadores y suites de pruebas rápidas. El gate local es `./scripts/gate.sh`, que ejecuta la comprobación de salud, las pruebas y la compilación en macOS, Linux y Windows para un commit. El fixture es `test-gitbox.json`, una configuración privada con tokens de prueba. La página del [gate local](local-gate.md) es la dueña del gate, los hooks de git y CI.

## Niveles de prueba

- Las pruebas unitarias de paquete viven bajo `pkg/`. No necesitan preparación ni red, y `t.TempDir()` y `t.Setenv()` las aíslan.
- Las pruebas de la GUI viven bajo `cmd/gui/`. Llaman a métodos de `App` sin una ventana de Wails.
- Las pruebas del frontend se ejecutan con `npm test`: pruebas de Node y pruebas de componentes con jsdom, sin Wails ni credenciales.
- Las pruebas de integración del modo remoto usan las etiquetas de compilación `sshd_integration` y `remote_host`. [Pruebas del modo remoto](#pruebas-del-modo-remoto) las explica.
- La prueba de escenario, `TestScenario_FullLifecycle` en `pkg/ops`, ejecuta 11 pasos ordenados contra un proveedor real, desde añadir una cuenta hasta borrarlo todo. Necesita el [fixture](#el-fixture-de-pruebas), y `-short` la omite.

Todo lo que está fuera de `pkg/` incrusta el frontend compilado, así que necesita `cmd/gui/frontend/dist`. `wails build` lo crea, y esto también:

```bash
(cd cmd/gui/frontend && npm ci && npm run build)
```

Resultado esperado: existe `cmd/gui/frontend/dist/index.html`.

## Dónde viven las pruebas

- `pkg/<package>/*_test.go`: una suite por paquete. Seis paquetes tienen además `fuzz_test.go` y sus semillas de `testdata/fuzz/`. `pkg/ops` contiene el escenario y su cargador, `fixture_test.go`.
- `pkg/remote`: un `ssh` falso (`fakessh_test.go`), las pruebas de sshd (`*integration_test.go`, con el harness `itdocker_test.go`) y el harness de equipo real `ithost_test.go`.
- `cmd/gui/*_test.go`: métodos enlazados, el contrato del servidor, comprobaciones de solo lectura, el daemon y `remote_smoke_test.go`. `desktop_launch_test.go` registra los lanzamientos de apps de escritorio de IA de cada sistema operativo con un lanzador falso, así que no se inicia ninguna app real.
- `cmd/gui/serverbin/`: comprueba cada `gitbox-server` incrustado contra su SHA-256 fijado.
- `cmd/gui/frontend/src/lib/**/*.test.mjs`: lógica del frontend. `components/*.dom.test.mjs`: pruebas de componentes.
- `internal/secretcheck`: falla con cualquier campo de salida con nombre de token que no esté en la lista permitida.
- `test/sshd`, `test/fakeforge`, `test/fleetbench`: la imagen de sshd, una forja Gitea falsa y el benchmark de refresco.
- `scripts/test-*.sh`, `scripts/test_docs_parity.py`, `scripts/test_ui_labels.py`, `scripts/test_readability.py`, `ai/scripts/test_*.py`: las suites del instalador, la comprobación de salud, los hooks de git, el alcance del gate, las comprobaciones de la documentación y el harness de IA.

`ai/context/testing-patterns.md` contiene la tabla de comandos por paquete, los helpers y las reglas de nombres.

## El fixture de pruebas

El escenario y `--test-mode` leen `test-gitbox.json` en la raíz del repositorio. Es un `gitbox.json` cuyas cuentas pueden llevar un token `_test`.

### Prepararlo

```bash
cp json/test-gitbox.json.example test-gitbox.json
```

Resultado esperado: existe `test-gitbox.json`, y `git status` no lo lista.

Git ignora el archivo porque contiene tokens reales. Nunca hagas commit de él. Cada cuenta a la que las pruebas pueden llamar recibe un token:

```json
"github-alexdev": {
  "provider": "github",
  "_test": { "token": "ghp_xxxxxxxxxxxxxxxxxxxx" }
}
```

Las cuentas sin `_test` no reciben llamadas a la API. El escenario usa la primera fuente, por orden de clave, que tenga repositorios y token. Ese token necesita los permisos de una [credencial de token](credentials.md#cómo-crear-un-pat).

Para una prueba de primer arranque, el fixture no tiene cuentas ni fuentes. Tiene un `global.roots` válido, `global.language` con `en` o `es`, y un `"_test": {"firstRun": true}` en el nivel superior.

### Cuentas GCM

GCM no guarda ningún token que yo pueda almacenar. Dejo `_test` fuera de las cuentas GCM. El escenario las omite, y quedan disponibles para comprobaciones manuales en `--test-mode`.

### Verificar los tokens y las claves SSH

```bash
./scripts/setup-credentials.sh
```

Resultado esperado: todas las líneas terminan con un `ok` verde, y entonces el fixture está listo.

El script verifica cada token `_test`. Prepara claves SSH por máquina en el `credential_ssh.ssh_folder` del fixture, nunca en `~/.ssh/config`, en esta máquina y en cada remoto de `.env`. [Multiplataforma](multiplatform.md#fixture-de-pruebas-y-credenciales) lista sus pasos.

### Seguridad

- El harness y `--test-mode` sustituyen `global.roots` por un único directorio temporal. Cada clon y cada archivo de configuración acaban ahí y se borran después.
- `credential_ssh.ssh_folder` sale del fixture. Lo apunto a una carpeta aislada como `~/.gitbox-test/ssh`.
- La ejecución se detiene de inmediato cuando `ssh_folder` es `~/.ssh` o cuando una raíz es el directorio de configuración de gitbox (`~/.config/gitbox`).

El cargador define `GITBOX_TOKEN_<KEY>` para cada token. Apunta el SSH de Git a la configuración del fixture mediante `GIT_SSH_COMMAND`.

## Ejecutar las pruebas

De la más rápida a la más lenta:

```bash
go test -short ./...                                  # pruebas unitarias, sin fixture
(cd cmd/gui/frontend && npm run check && npm test)    # comprobación de tipos y pruebas del frontend
go test -v -run TestScenario ./pkg/ops/               # el escenario
go test -v -p 1 -count=1 ./...                        # todo, sin caché
GitboxApp --test-mode                                 # la aplicación contra el fixture
```

Resultado esperado: cada paquete de Go imprime `ok` o `no test files`. `svelte-check` informa de 0 errores y 0 avisos, y cada ejecución de `node --test` termina con `# fail 0`. `--test-mode` abre la ventana con las cuentas del fixture.

`--test-mode` encuentra el fixture subiendo desde el directorio actual. Escribe una configuración desechable con las mismas comprobaciones de seguridad y pasa los tokens como variables de entorno. Mi configuración real y mis clones quedan intactos, y el directorio temporal desaparece al salir. Cuando ya hay una ventana de prueba abierta, un arranque nuevo solo le reenvía sus argumentos.

`npm run test:dom` ejecuta solo la suite de componentes. jsdom no dibuja nada, así que compruebo el dibujo y el foco en la aplicación empaquetada.

### Ejecuciones de regresión focalizadas

- `go test ./cmd/gui/ -run TestBoundSurface` comprueba los métodos enlazados frente a los bindings generados.
- `go test -race -short ./cmd/gui/ ./pkg/config/ ./pkg/git/...` cubre la coordinación del refresco, la cancelación, los guardados parciales y los helpers de credenciales bloqueados.

Las pruebas de concurrencia usan servidores de loopback y una configuración de Git aislada. Un `wsl.exe` falso que escribe un archivo centinela demuestra que la detección de WSL nunca lo ejecuta. Nunca ejecutes `wsl.exe` ni un `bash` a secas para sondear un equipo Windows: sin WSL, los dos piden instalarlo.

## Comprobación de salud

```bash
./scripts/health.sh              # todas las comprobaciones, una línea de resumen cada una
./scripts/health.sh go svelte    # solo algunas comprobaciones ("go" = todas las de Go)
./scripts/health.sh -v           # todos los hallazgos en lugar de los 15 primeros
```

Resultado esperado: una línea por comprobación y después `ok    all checks clean`. Un fallo imprime sus primeros hallazgos y termina con `FAIL  N check(s) with findings: <names>`.

La comprobación de salud es de solo lectura y falla con cualquier hallazgo. Sale con código 2 ante un nombre de comprobación desconocido, o ante `fuzz` sin `HEALTH_FUZZ=1`. Cubre:

- Go: gofmt, vet, staticcheck, modernize, govulncheck, deadcode y `go test -short`, más una pasada con race en macOS y Linux.
- Frontend: `npm test`, `svelte-check`, los avisos de compilación, el embudo del navegador, los avisos de `npm ci` (npm 11.19 o posterior) y `npm audit`.
- Scripts y workflows: shellcheck, actionlint, los fixtures del instalador y el propio `selftest` de la comprobación de salud.
- Documentación: markdownlint, `docs-parity` y `ui-labels`, cada una con las pruebas de su propio comprobador.
- La comprobación de desvío del harness, que falla cuando un archivo renderizado del harness difiere de su master en `ai/`.

`docs-parity` compara cada página en inglés bajo `docs/` con su copia en español: encabezados, lenguajes de los bloques de código, imágenes y enlaces. Sus excepciones viven en `docs/.parity-ignore`. `ui-labels` comprueba que cada etiqueta en negrita de `readme.md` y de la documentación existe en el catálogo de `i18n.ts` del idioma de la página. `docs/.ui-labels-ignore` lista el texto en negrita que no es una etiqueta de Gitbox, y una entrada obsoleta hace fallar la comprobación. `docs-parity` también ejecuta las pruebas de `scripts/readability.py`.

Los analizadores de Go se instalan en versiones fijadas. Mantengo shellcheck 0.11.0, actionlint 1.7.12, pnpm 12.9.1, uv y Node en el `PATH`, como hace CI.

## Pruebas de fuzzing

El fuzzing da a una función entradas aleatorias, creadas a partir de un conjunto de semillas, para encontrar un fallo. Un `go test` normal ejecuta solo las semillas:

```bash
go test ./pkg/config/ ./pkg/workspace/ ./pkg/status/ ./pkg/rpc/ ./pkg/git/ ./pkg/provider/
```

Resultado esperado: `ok` en cada uno de los seis paquetes.

`HEALTH_FUZZ=1 ./scripts/health.sh fuzz` añade pasadas de mutación para diez objetivos a la vez. Cada uno ejecuta un número fijo de ejecuciones, unos 10 segundos. El carril de mac y el job de PR de Linux activan la variable. Los objetivos cubren los viajes de ida y vuelta de la configuración, la eliminación de comentarios JSONC, la contención de las rutas de los clones, el lector de tramas del servidor, `packed-refs`, las cabezas de rama de GraphQL, `ls-remote --symref`, `for-each-ref`, los registros de `git status` y la disposición de carriles del grafo de Historial. Para una ejecución más larga elijo un objetivo:

```bash
go test ./pkg/config/ -run='^$' -fuzz='^FuzzDecodeRoundTrip$' -fuzztime=1m -parallel=2
```

Resultado esperado: la ejecución imprime su progreso cada pocos segundos y termina con `PASS` y `ok`.

Antes de Go 1.26.12 y 1.27.5, una ejecución temporizada que no encontró nada puede fallar con un simple `context deadline exceeded`. Por eso la comprobación de salud usa números de ejecuciones. Guardo una entrada fallida minimizada en `testdata/fuzz/` como semilla de regresión, y nunca hago commit de la caché de fuzzing.

## Benchmarks

`scripts/demo-fleet/benchmark.sh <size> <dir>` construye una flota de loopback de 50, 200 o 500 clones. Lanzo la compilación contra ella con `--print-timing`, aislada mediante `HOME`, `XDG_CONFIG_HOME` y `GIT_CONFIG_GLOBAL`. Me quedo con la mediana de tres ejecuciones por fase. SSH no puede mostrar el pintado de WebView2, así que mido Windows en su propio escritorio.

`scripts/demo-fleet/refresh-bench.sh 50 <dir> -json <dir>/report.json`, en macOS o Linux, maneja una sesión real de `gitbox-server` contra proveedores falsos y un equipo SSH en loopback. Cuenta el tiempo real, los procesos de Git, los fetch, las peticiones a proveedores y las conexiones SSH por fase. Falla cuando dos ejecuciones no coinciden. `GITBOX_SERVER=<path>` compara otra compilación.

## Pruebas del modo remoto

El [modo remoto](remote-mode.md) tiene cuatro capas de pruebas:

- Las pruebas unitarias de `pkg/remote` y `cmd/gui` forman parte de `go test -short`. Un `ssh` falso ejecuta los scripts remotos reales con el `sh` local, así que Windows las omite. `cmd/gui` añade las comprobaciones del contrato, del servidor hostil, de solo lectura, del canario de tokens y de las claves privadas.
- La compilación del servidor se prueba con `go test -race -short -tags gitboxserver ./cmd/gui/`.
- Las pruebas de integración con sshd se ejecutan mediante `scripts/remote-it.sh`, solo en Linux con Docker. Cada prueba recibe un contenedor nuevo en una red `--internal` sin ruta al exterior. El servidor se compila con la etiqueta `e2e_sentinel`, que registra cada arranque, para que una prueba pueda demostrar que un binario nunca se ejecutó. `GITBOX_SHARDS` fija los procesos en paralelo (5 por defecto) y `GITBOX_IT_RUN` selecciona las pruebas. El script reparte las pruebas según los segundos de `scripts/remote-it-weights.txt`, imprime el tiempo de cada proceso y las pruebas más lentas, y copio esa lista al archivo cuando una prueba cambia de ritmo.
- Las pruebas de equipo real se ejecutan mediante `scripts/remote-host-it.sh [alias]`, contra `SSH_REMOTE_MAC_HOST` por defecto. El gate no las ejecuta; las ejecuto yo cuando un cambio toca el lado del equipo.

Un canario es un secreto falso que una prueba planta y después busca. Los canarios demuestran que un token aparece solo en su única petición y en su archivo de credenciales `0600`. También demuestran que ninguna línea de clave privada cruza la conexión ni llega a un log. El `TestMain` de `cmd/gui` y las pruebas con ssh falso usan su propio home, así que la preparación de SSH nunca escribe en el `~/.ssh` real.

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

Resultado esperado: `ssh -i ~/.cache/gitbox-it/id_ed25519 gitbox-it@localhost true` sale con 0 sin pedir contraseña.

Después añado un alias `Host` en `~/.ssh/config`, antes de cualquier bloque `Host *`, y pongo su nombre en `.env`:

```text
Host gitbox-it-mac
  HostName localhost
  User gitbox-it
  IdentityFile ~/.cache/gitbox-it/id_ed25519
  IdentityAgent none
```

`./scripts/smoke.sh remote-mac` maneja entonces añadir, conectar, log, doctor, desconectar y desinstalar con un `server_dir` temporal. Resultado esperado: la línea `remote mode (mac)` termina con `ok`.

## Comprobaciones del harness y de los workflows

Para cambios limitados a `ai/`, ejecuto `./scripts/health.sh harness markdown shellcheck actionlint`, que cubre las suites del harness y la comprobación de desvío. Omito las pruebas de Go y las compilaciones de la GUI. Antes de un PR sigo ejecutando la comprobación de salud completa, y pruebo las skills de work units en solo lectura en una sesión nueva de Claude Code y en una sesión nueva de Codex.

## Comprobaciones manuales

- Auditoría de permisos de credenciales. Con un `XDG_CONFIG_HOME` temporal, un archivo de credenciales ficticio con modo `0644`, o una ACL amplia en Windows, muestra un aviso en la barra de estado que abre **Comprobación del sistema**. Tras la corrección, **Volver a comprobar** lo quita. Nunca relajo los permisos de las credenciales de producción, ni copio archivos de credenciales reales en un fixture, ni imprimo un token real.
- Prueba de identidad de clones. `scripts/demo-fleet/identity-proof.sh`, en macOS o Linux, imprime un fixture de diez clones. Lo abro con `--test-mode` y sus propios `home`, `xdg` y `global.gitconfig`. En **Configuración git**, `wrong-host`, `include-helper` y `scoped-helper` ofrecen **Reparar**. El panel nunca cambia una configuración ni muestra secretos.
- Capturas de la documentación. Después de un cambio de interfaz, `./scripts/demo-fleet/shots.sh --only <id>` genera las imágenes afectadas desde la flota de demostración. `./scripts/demo-fleet/shots.sh --verify` demuestra que el conjunto es reproducible: dos construcciones de la flota dan los mismos SHA de commit, y dos generaciones dan los mismos píxeles. Termina con `verify: passed`. Consulta [Capturas de la documentación](developer-guide.md#capturas-de-la-documentación).

## Lista de comprobación previa al PR

Ejecuto esto antes de cada push o PR. `/test-plan` en Claude Code o `$test-plan` en Codex lo automatiza.

- [ ] `./scripts/gate.sh` pasa en el commit final; cubre los cuatro puntos siguientes en todas las plataformas
- [ ] `./scripts/health.sh` pasa
- [ ] Las pruebas focalizadas del área modificada pasan (`go test ./pkg/<area>/ ./cmd/gui/`)
- [ ] `cd cmd/gui && wails build` termina bien tras copiar los iconos ([Compilar desde el código fuente](developer-guide.md#compilar-desde-el-código-fuente))
- [ ] `cmd/gui/build/bin/GitboxApp --version` imprime `GitboxApp <version> (<sha>)`
- [ ] `./scripts/ship.sh` y `./scripts/smoke.sh` pasan en cada remoto de `.env` (se omite cuando no tiene ninguno)

Para la documentación también ejecuto `./scripts/health.sh docs-parity ui-labels`. Después, `uv run scripts/readability.py` imprime una tabla con las palabras, las palabras por frase y la puntuación de cada página: Flesch en inglés, Fernández-Huerta en español. Una puntuación más alta se lee con más facilidad. Comparo la puntuación de cada página con la anterior. Ese informe nunca falla.

Cuando el cambio toca una de estas áreas, la compruebo en la máquina de desarrollo:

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
- [ ] `create-dmg` está instalado en el Mac que compila los assets de macOS
- [ ] `./scripts/release-local.sh <tag> --no-upload` sobre una etiqueta local compila los ocho assets y `checksums.sha256`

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
- [ ] La página del clon lista las versiones entrantes sin hacer fetch
- [ ] En un clon de prueba con un remoto bare local, **Guardar versión** en la pestaña **Cambios** guarda los archivos elegidos como la cuenta, y **Publicar** los envía; un hook pre-commit que falla y un push rechazado se explican sin salida de Git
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

Las pruebas de `pkg/update` cubren las rutas que fallan de forma segura: una firma ausente o no válida, y un checksum ausente.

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

Para una función nueva añado su prueba automatizada junto al código y un paso manual en la lista de comprobación correspondiente. Cuando se comporta de forma distinta según el sistema operativo, añado una fila a la tabla de plataformas.

Una prueba nueva no debe listar ni abrir una carpeta del repositorio que un build regenera, como `cmd/gui`: la caché de pruebas de Go indexa entonces el paquete por cada entrada de esa carpeta, y el paquete nunca sale de la caché. Las pruebas de `cmd/gui` se ejecutan desde una carpeta vacía propia, así que una ruta relativa nunca cae dentro del paquete. Leen sus propios archivos del binario de pruebas (`goSources`, `readSource` y `readPkgFile` en `cmd/gui/sources_test.go`), porque un build reescribe algunos con el mismo contenido y una fecha nueva, llegan al resto del repositorio mediante `repoPath`, y cambian de carpeta con `chdirForTest` en lugar de `t.Chdir`, que mantiene abierta la carpeta anterior.
