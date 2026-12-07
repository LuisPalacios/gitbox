# Guía para desarrolladores

> Para contribuidores: cómo compilo Gitbox desde el código fuente, sigo sus reglas de diseño, lo amplío, vuelvo a hacer las capturas y envío un cambio.

Esta guía da por hecho que conozco Git y un shell, pero no este repositorio. Cada comando se ejecuta desde la raíz del repositorio, salvo que su bloque diga otra cosa. [architecture.md](architecture.md) explica el diseño, [testing.md](testing.md) las pruebas y el health check, y [releasing.md](releasing.md) las versiones, los recursos y la firma.

## Requisitos previos

Necesito estas herramientas en el `PATH`:

- Go 1.26 o posterior ([instalación](https://go.dev/doc/install)).
- Node.js 20.19, o 22.12 y posteriores, como exige Vite 8. CI compila con Node 24.
- La CLI de Wails en la versión que fijan CI y los scripts de release. Wails es el framework que envuelve el frontend de Svelte en una ventana nativa.
- Las herramientas de plataforma: Git for Windows en Windows, las Xcode Command Line Tools en macOS (`xcode-select --install`), y `libwebkit2gtk-4.1-dev` y `libgtk-3-dev` en Linux.
- Las herramientas de comprobación del health check: shellcheck, actionlint, uv y pnpm. Los analizadores de Go, markdownlint y Prettier no necesitan instalación.

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0
brew install shellcheck actionlint uv pnpm          # macOS; scoop en Windows, apt o dnf en Linux
go version && node --version && wails version
```

Resultado esperado: `go version go1.26` o posterior, `v20.19` o `v22.12` o posterior, y `v2.16.0` entre las líneas que imprime Wails.

[multiplatform.md](multiplatform.md) cubre la compilación y las pruebas en otras máquinas por SSH, y [releasing.md](releasing.md#hosts-de-compilación) lo que necesita cada máquina para compilar una release.

## Compilar desde el código fuente

Gitbox compila un único binario, la aplicación de escritorio `GitboxApp`.

El código Go incrusta el frontend compilado desde `cmd/gui/frontend/dist`. Por eso `go vet ./...`, `go test ./...` y `go build ./...` necesitan antes esa carpeta. `wails build` la crea; sin una compilación completa la creo sola:

```bash
(cd cmd/gui/frontend && npm ci && npm run build)
```

Resultado esperado: existe `cmd/gui/frontend/dist/index.html`.

Una compilación completa necesita un sello, los iconos y Wails. El sello es la versión y el commit que imprime `scripts/stamp.sh` para GitboxApp y para `gitbox-server`:

```bash
eval "$(scripts/stamp.sh)"                          # define VERSION, COMMIT y LDFLAGS
cp assets/appicon.png cmd/gui/build/appicon.png     # los iconos no están versionados bajo build/
mkdir -p cmd/gui/build/windows
cp assets/icon.ico cmd/gui/build/windows/icon.ico   # solo Windows
cd cmd/gui
export CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0   # solo macOS
wails build -ldflags "$LDFLAGS"                     # Linux: añade -tags webkit2_41
build/bin/GitboxApp --version                       # macOS: build/bin/GitboxApp.app/Contents/MacOS/GitboxApp
```

Resultado esperado: `echo "$VERSION"` imprime algo como `v2.17.0-14-g73cc053e-dev`, y el último comando imprime `GitboxApp <version> (<sha corto>)`. `wails dev`, ejecutado en `cmd/gui`, abre en su lugar una ventana de desarrollo con recarga en caliente.

- Las opciones de macOS apuntan a macOS 13, el mínimo del runtime de Go.
- `wails build` no puede compilar de forma cruzada, porque cada destino necesita su webview nativo. Compilo en cada plataforma; `scripts/ship.sh` lo hace por SSH ([multiplatform.md](multiplatform.md)).
- `wails build` reescribe espacios en blanco en los bindings generados, así que el siguiente sello termina en `-dirty`. `git checkout -- cmd/gui/frontend/wailsjs` lo limpia.

`gitbox-server` es el backend que el modo remoto ejecuta en otro equipo. Es el mismo paquete con una etiqueta de compilación y sin cgo, así que se compila de forma cruzada sin Wails ni el frontend:

```bash
CGO_ENABLED=0 go build -tags gitboxserver -o gitbox-server ./cmd/gui
./gitbox-server --version
./gitbox-server --doctor
```

Resultado esperado: `--version` imprime `<version> <commit>`, como `dev none` en una compilación sin sello. `--doctor` imprime un informe JSON sobre este equipo que empieza por `"version"`, `"commit"`, `"os"` y `"arch"`. `TestGitboxServerBinary` en `cmd/gui` maneja `gitbox-server serve --stdio` con el cliente real.

### Incrustar gitbox-server

El modo remoto instala `gitbox-server` desde dentro de GitboxApp y nunca lo descarga. GitboxApp lleva los binarios del servidor, compilados desde el mismo commit:

```bash
eval "$(scripts/stamp.sh)"
GITBOX_SERVER_TARGETS=linux/amd64,linux/arm64,darwin/arm64 scripts/build-server.sh
(cd cmd/gui && wails build -tags serverbin -ldflags "$LDFLAGS")   # Linux: -tags webkit2_41,serverbin
cmd/gui/build/bin/GitboxApp --list-server-targets                 # macOS: dentro de GitboxApp.app/Contents/MacOS/
```

Resultado esperado: el último comando imprime `commit <sha> version <version>`, después una línea por destino con su nombre, tamaño y SHA-256, y sale con 0.

- `scripts/stamp.sh` estampa una versión y el SHA completo del commit en los dos binarios. Un GitboxApp solo habla con un `gitbox-server` con el mismo sello. [releasing.md](releasing.md) explica cómo se elige la versión.
- `scripts/build-server.sh` deja un gzip por destino y un `zz_generated.go` generado en `cmd/gui/serverbin/`, ignorado por Git, que fija cada binario por SHA-256. El valor por defecto `all` significa `linux/amd64`, `linux/arm64` y `darwin/arm64`.
- La etiqueta `serverbin` los incrusta. Sin ella, `go vet` y `go test` funcionan en un checkout limpio.
- `--list-server-targets` falla con `unstamped_build`, `server_target_missing` o `server_build_mismatch` cuando la compilación no puede servir el modo remoto.

Las compilaciones de release, el gate y CI ejecutan después `scripts/check-gui-artifact.sh`. Comprueba el sello exacto, los destinos pedidos y el tamaño frente a `scripts/size-ceilings.txt`, y termina con `check-gui-artifact: <target> ok`.

## Diseño y estilo de código

Estas reglas valen para cada cambio:

- `pkg/` contiene la lógica de negocio. `cmd/gui` contiene los bindings de Wails, el bloqueo, los eventos y lo que solo necesita la ventana.
- `pkg/ops` nunca guarda ni bloquea. El llamador en `cmd/gui` toma el bloqueo de la configuración, ejecuta la operación, guarda y emite eventos.
- Git se ejecuta con el binario `git` del sistema, lanzado solo a través de `pkg/git`. Las API de los proveedores usan `net/http`.
- Cada `exec.Command` de `cmd/gui/` llama a `git.HideWindow(cmd)` antes de ejecutarse, para que Windows nunca muestre un destello de consola.
- Cada método o evento nuevo de `App` recibe una fila en `cmd/gui/classification.go`. Un método que hace trabajo también va en `Backend`.
- El código que llama al runtime de Wails se queda en `shell.go` o en otro archivo `//go:build !gitboxserver`.
- El servidor responde a una lista cerrada. Un método de `Backend` llega a un cliente remoto solo mediante `servedMethods` en `cmd/gui/server.go`, más una fila en la tabla de `TestBackendContract`.
- Solo `pkg/remote` ejecuta `ssh`: una línea POSIX detrás de `sh -c`, con la salida analizada tras el marcador `\0GBX\0`.
- Toda ruta que compila la ventana ejecuta los mismos cuatro pasos: `stamp.sh`, `build-server.sh`, `wails build -tags serverbin` y `check-gui-artifact.sh`.
- Un texto de error que llega a la ventana, a un evento o a la configuración nunca contiene un secreto. `cmd/gui` usa `userMsg(err)`, y `pkg/git` y `pkg/provider` usan errores tipados.
- Los errores van en minúsculas y sin puntuación final, los exportados llevan comentarios de documentación y las operaciones cancelables reciben un `context.Context`.
- Ejecuto `gofmt -s -w` sobre los archivos Go modificados, y cada cambio pasa el health check sin hallazgos.

## Pruebas y el health check

El health check es `./scripts/health.sh`: todos los linters, analizadores y suites de pruebas del repositorio, en solo lectura, en una ejecución. El gate local es `./scripts/gate.sh`: el health check, las pruebas y la compilación en macOS, Linux y Windows a la vez, y sustituye a las comprobaciones de PR de GitHub. [testing.md](testing.md) explica los dos, los niveles de prueba y las listas de comprobación, y [local-gate.md](local-gate.md) el gate, los hooks de git y los workflows de GitHub.

## Añadir un proveedor

Los proveedores viven en `pkg/provider/`:

1. Crea `pkg/provider/newprovider.go` con un tipo que implemente `Provider` (`ListRepos`, paginado) y el método no exportado `checkAuth`, que verifica una credencial y devuelve la caducidad del token. Añade las interfaces opcionales que admita: `RepoCreator`, `OrgLister` y `PRLister` de `provider.go`, y `BranchHeadsProvider` de `branch_heads.go`. Los llamadores detectan cada una con una aserción de tipo y omiten la función si falta.
2. Añade un `case "newprovider"` a `byName` en `provider.go`. `ByName` y `CheckAuth` pasan los dos por ahí.
3. Añade el proveedor a los switch por proveedor: `TokenCreationURL` y `TokenRequiredScopes` en `pkg/provider/guide.go`, `SSHPublicKeyURL` en `pkg/credential/validate.go`, `providerDisplayName` y `providerNeedsPATForAPI` en `pkg/credential/status.go`, y `GCMProviderFor` en `pkg/ops/credential.go` cuando GCM tiene un proveedor nativo para él.
4. Añade `"newprovider"` al enum `provider` de `json/gitbox.schema.json`, a las opciones de `AddAccountModal.svelte` y `EditAccountModal.svelte`, y a la URL por defecto, los colores y el nombre visible en `cmd/gui/frontend/src/lib/theme.ts`.
5. Escribe pruebas respaldadas por `httptest` en `pkg/provider/`, siguiendo `provider_test.go`, y ejecútalas:

```bash
go test ./pkg/provider/
```

Resultado esperado: `ok  github.com/LuisPalacios/gitbox/pkg/provider` y código de salida 0.

## Añadir una operación a pkg/ops

Una acción de la ventana que toca varios paquetes, como la configuración más los clones en disco, va en `pkg/ops` detrás de un binding fino:

1. Añade la función al archivo correspondiente de `pkg/ops/` (`account.go`, `credential.go`, `clone.go`, `discover.go`). Recibe un `*config.Config`.
2. No guardes ni bloquees dentro de `pkg/ops`.
3. Mantén el trabajo lento por clon, como `ReconfigureClones`, en una función aparte que el llamador ejecuta tras un guardado correcto.
4. Añade una prueba en `pkg/ops/ops_test.go`, que aísla `XDG_CONFIG_HOME`, `GIT_CONFIG_GLOBAL` y la carpeta SSH.
5. Añade el método en `cmd/gui` y clasifícalo en `classification.go` como `LOCAL`, `REMOTE` o `MIXED`. Márcalo como `Mutating` cuando cambia el estado del equipo. Para `REMOTE` y `MIXED`, ponlo en `Backend`, lístalo en `servedMethods` y añade su fila a `TestBackendContract`.
6. Llámalo desde el frontend a través de `cmd/gui/frontend/src/lib/bridge.ts`.

```bash
go test ./pkg/ops/ ./cmd/gui/ -run 'TestBackendContract|TestBoundSurface'
```

Resultado esperado: `ok` en los dos paquetes. `TestBoundSurface` falla cuando un método enlazado no tiene binding generado, y `TestBackendContract` cuando un método servido no tiene fila.

## Evolución del esquema de configuración

Para una clave opcional nueva:

1. Añade el campo a `pkg/config/config.go` (`Account`, `Source` o `Repo`) con `omitempty`. Las claves van en snake_case, salvo los nombres copiados de otra herramienta, como `useHttpPath`.
2. Añádelo a `json/gitbox.schema.json` y `json/gitbox.jsonc`, actualiza `pkg/config/crud.go` si hace falta y pruébalo en `pkg/config/config_test.go`.
3. Documéntalo en [config-reference.md](config-reference.md).

Los cambios aditivos nunca suben `config.CurrentVersion`. Un cambio de nombre, una eliminación o un cambio de tipo sí:

1. Sube `CurrentVersion` en `pkg/config/config.go`.
2. Añade el paso a `decode` en `pkg/config/load.go`, condicionado a `from < N`, y lístalo en su comentario de documentación. `decode` respalda `Parse` y `LoadWithRepair`, así que todos los cargadores migran igual en memoria, y el siguiente guardado escribe la versión nueva. Una sección eliminada no necesita paso: al borrar su campo, `Unmarshal` la descarta.
3. Actualiza la `version` en `json/gitbox.schema.json`, `json/gitbox.jsonc` y `json/test-gitbox.json.example`.
4. Añade un fixture en `pkg/config/testdata/migrations/` y cúbrelo en `migration_golden_test.go`.
5. Actualiza [config-reference.md](config-reference.md) y `ai/context/config-format.md`.

```bash
go test ./pkg/config/
```

Resultado esperado: `ok  github.com/LuisPalacios/gitbox/pkg/config`. El anillo de copias de seguridad guarda una copia escrita en la versión anterior, para que un usuario pueda volver a una release que aún la lea.

## El harness de IA

El harness de IA es el conjunto de instrucciones, reglas y skills que Claude Code y Codex leen en este repositorio. Solo edito los masters neutros de `ai/` (`main.md`, `rules/`, `context/`, `skills/`). `ai/scripts/sync.py` los renderiza en `.claude/` y `AGENTS.md`, `.codex/` y `.agents/skills/`:

```bash
uv run ai/scripts/sync.py diff   # qué cambiaría
uv run ai/scripts/sync.py sync   # renderiza los dos harnesses y luego verifica
```

Resultado esperado: sin nada que renderizar, `diff` imprime `Both harnesses are in sync with ai/.`

Hago commit de los masters junto con los dos árboles renderizados. El health check falla cuando un archivo renderizado se desvía de su master, así que una edición a mano nunca llega a `main`. Una skill se ejecuta como `/work-issue 123` en Claude Code o `$work-issue 123` en Codex. [worktree-workflow.md](worktree-workflow.md) cubre las skills de issues y de merge, y `ai/context/guideline_harness.md` el modelo del harness.

## Catálogo de detección de harnesses de IA

GitboxApp detecta los harnesses de IA, como Claude Code, a partir de una única tabla Markdown, `pkg/harness/tools-directory.md`. La tabla se incrusta al compilar y la analiza `pkg/harness`. Añado o retiro un harness editando una fila, nunca código Go. La cabecera del archivo explica el formato, y el analizador lee cinco columnas por posición:

1. La columna Tool Name da la etiqueta del menú y la clave de `global.ai_harnesses`.
2. La columna Category decide la detección. Solo se detectan `Agentic CLI`, `AI Harness`, `Headless Harness`, `Agentic IDE` y `Agentic IDE / CLI`. Las filas `Retired CLI` nunca se detectan, y la siguiente sincronización elimina una entrada de configuración con ese nombre.
3. La columna Executable / CLI Command lista cada nombre de binario simple entre comillas invertidas, primero el principal.
4. La columna Well-known locations lista carpetas de instalación entre comillas invertidas fuera del `PATH` habitual (`~`, `$VAR` y `%VAR%` se expanden), o `_N/A_`.
5. La columna Config folder variable nombra la única variable entre comillas invertidas que el fabricante documenta para la carpeta de configuración del harness, o `_N/A_`. Solo un harness con una puede tener una [carpeta por cuenta](customizing.md#carpetas-de-harness-por-cuenta).

La sonda comprueba las ubicaciones de la fila, los prefijos de Homebrew en macOS, el `PATH` y `~/.local/bin`. [customizing.md](customizing.md#harnesses-de-ia) describe cuándo se ejecuta la detección y cómo se oculta un harness que falta. Un harness recibe un logo mediante `harnessLogo` en `BrandIcon.svelte`.

```bash
go test ./pkg/harness/
```

Resultado esperado: `ok  github.com/LuisPalacios/gitbox/pkg/harness`.

## Logos e iconos

`assets/logo.svg` es la fuente del logo de la aplicación, editado en [Boxy SVG](https://boxy-svg.com/). El readme lo muestra. `assets/appicon.svg` es el icono de la aplicación: ese logo en blanco sobre una baldosa redondeada de cian a azul cobalto, para que conserve el contraste en cualquier barra de tareas o Dock. `Logo.svelte` dibuja la misma baldosa dentro de la ventana, con el degradado un poco más cerca del fondo de cada tema (`--logo-tile-from` y `--logo-tile-to` en `style.css`). Después de cada cambio en él ejecuto `uv run scripts/app_icons.py`, que genera tres ficheros. `assets/appicon.png` es el icono de macOS y Linux de 1024×1024, con la baldosa en la retícula de iconos de Apple. `assets/icon.ico` es el icono de Windows, con la baldosa de borde a borde en tamaños de 16 a 256. `scripts/appimage/gitbox.png` es el icono de la AppImage. Cada compilación copia `appicon.png` e `icon.ico` en `cmd/gui/build/`.

Los diagramas de la documentación son fuentes `.drawio` en `docs/diagrams/`, junto a sus PNG exportados. Los edito en draw.io o en su extensión de VS Code y vuelvo a exportar el PNG.

### Logos de herramientas e iconos de la interfaz

Los logos de herramientas y los iconos de la interfaz son archivos SVG en `assets/svg/`, leídos al compilar:

- `assets/svg/brand/logo-<name>.svg`: el original en color, para el tema claro.
- `assets/svg/brand/logo-<name>-dark.svg`: una versión de un solo color, repintada con el color de texto del tema oscuro.
- `assets/svg/ui/<name>.svg`: un icono de interfaz de un solo color.

`cmd/gui/frontend/vite-plugin-icons.ts` limpia cada archivo con svgo. Un archivo de un solo color con un degradado, filtro, máscara, patrón o imagen hace fallar la compilación. [`assets/svg/README.md`](../../assets/svg/README.md) tiene las reglas de dibujo.

Cada imagen pequeña que muestra la app es uno de estos SVG: iconos, marcas de estado e insignias, nunca un emoji ni un carácter de símbolo. Un carácter depende de las fuentes que tenga el sistema operativo, y un escritorio Linux sin fuente de emoji dibuja una caja vacía donde debería estar la imagen. En un componente dibujo un icono de la interfaz con `lib/UIIcon.svelte`:

```svelte
<button class="icon-btn" title={$t('common.delete')} aria-label={$t('common.delete')}><UIIcon name="trash" /></button>
<p><UIIcon name="check" size={13} inline /> {$t('publish.done', { upstream })}</p>
```

Un botón que solo tiene un icono conserva su `title` y su `aria-label`, y centra el icono con `display: inline-flex`. `inline` coloca el icono en una línea de texto. Las formas de estado salen de `statusIcon` y `rowIcon` en `lib/status.ts`, y las de la píldora de rama de `STATE_ICON` en `lib/segment.ts`; ambos devuelven nombres de icono.

`src/lib/no-pictographs.test.mjs`, parte de `npm test`, lo mantiene así. Falla con cualquier carácter de un archivo `.svelte`, `.ts` o `.css` que no sea ASCII, una letra o un carácter tipográfico de su lista `ALLOWED`, tanto si está escrito tal cual como si es una entidad HTML o un escape de JavaScript, e indica el archivo y la línea. Los comentarios no cuentan. La tipografía dentro del texto sigue siendo texto: la puntuación, la → de una ruta de ajustes, el separador › y el ⌘ de un atajo de macOS. Uno nuevo va en `ALLOWED` con la razón de que sea seguro en todos los sistemas operativos.

Para un logo de herramienta nuevo uso la skill `preparing-brand-logos`. Descarga candidatos en la carpeta ignorada `tmp/` y ajusta cada uno a la plantilla de 150×150 con `ai/skills/preparing-brand-logos/scripts/fit_logo.py`. Escribe `tmp/preview.html` para revisarlos antes de mover nada a `assets/svg/brand/`.

## Capturas de la documentación

Nunca hago a mano las imágenes de la documentación. Un solo comando genera todas las imágenes que usa la documentación, desde el frontend real, sobre una flota de demostración: cuentas, clones y servidores de proveedor falsos, así que ninguna imagen muestra mis cuentas, equipos ni rutas.

```bash
./scripts/demo-fleet/shots.sh
```

Resultado esperado: la ejecución termina con `images written to <repo>/assets`. Las imágenes en inglés van a `assets/`, las españolas a `assets/es/`, y `git status` lista solo las imágenes que cambiaron.

El script compila el frontend cuando falta `cmd/gui/frontend/dist`, compila `gitbox-server`, construye la flota y arranca las API falsas de los proveedores. Después genera cada imagen en inglés y en español. Necesita Git, Go, Node 22 o posterior, npm, [uv](https://docs.astral.sh/uv/) y Google Chrome. `CHROME=<path>` apunta a Chrome cuando no está en el sitio por defecto de macOS. Nada toca `~/.config/gitbox`, `~/.gitconfig` ni el almacén de credenciales.

`--only <id,id>` genera algunas imágenes, `--lang en` o `--lang es` un solo idioma, y `--out <dir>` escribe en otro sitio:

```bash
./scripts/demo-fleet/shots.sh --only history,annotated-history --lang en --out /tmp/shots
```

Resultado esperado: la ejecución lista `screenshot-history.png`, `screenshot-history-dark.png` y `annotated-history.png`, y los escribe en `/tmp/shots`.

### La flota

El kit vive en `scripts/demo-fleet/`:

- `build.sh` crea cuatro cuentas con token, con clones reales, upstreams desnudos y una configuración global de Git aislada bajo `$DEMO_ROOT`. Las cuentas son `forge-homelab` en Forgejo, `github-alexdev`, una cuenta corporativa de GitHub y una cuenta de GitLab con una credencial rota. `$DEMO_ROOT` es `/tmp/gitbox-demo` por defecto, o `gbdemo` en la carpeta temporal del sistema con Git Bash.
- Los autores son personas falsas de `@example.com` y todas las fechas son fijas, así que dos construcciones dan los mismos SHA de commit. `build.sh` los escribe en `$DEMO_ROOT/fleet-shas.txt`.
- Cada estado de la flota tiene su propio `home` y su `gitbox.json` bajo `$DEMO_ROOT/states/<name>/`. `full` contiene todos los estados de clon: `acme-corp/web-portal` tiene merges, una etiqueta, etiquetas de rama, versiones sin publicar y entrantes, cambios sin guardar y un worktree enlazado; `tools/dotfiles` tiene 240 versiones; e `infra/ansible` solo va por detrás. `found` es `full` más clones que no encajan con ninguna cuenta, `hero` es una cuenta con todos los clones al día, y `empty` es el primer arranque.
- `mock.py` simula las API de los proveedores en `127.0.0.1:3001-3004`, ejecutado con uv. El puerto 3004 rechaza todas las llamadas a la API, así que la cuenta de GitLab aparece en **Requiere atención** mientras sus fetch siguen funcionando.
- `run.sh` arranca el mock y lanza la compilación local sobre un estado (`DEMO_STATE=found`, `full` por defecto), con `XDG_CONFIG_HOME` y `GIT_CONFIG_GLOBAL` apuntando a la demo. Antes cierro cualquier GitboxApp en marcha, porque su bloqueo de instancia única enfocaría esa ventana en su lugar.

```bash
./scripts/demo-fleet/build.sh
```

Resultado esperado: `demo fleet ready in /tmp/gitbox-demo (<N> refs)`.

### El manifiesto

`shots/manifest.json` lista todas las imágenes: su estado de la flota, el tamaño de ventana, la disposición del clon, los temas, los pasos que llevan a la pantalla (clic, escribir, esperar, desplazar), sus anotaciones numeradas y un recorte opcional. Los pasos nombran las etiquetas por su clave i18n (`@nav.all`), así que una entrada sirve para los dos idiomas. Para añadir una imagen, añado una entrada y la genero con `--only <id>`.

`shots/capture.mjs` muestra el frontend compilado en Chrome sin interfaz contra `gitbox-server`, con el doble de densidad de píxeles, un reloj de página fijo y una zona horaria fija. `shots/shim.js` sustituye los bindings propios de la ventana con valores falsos, como las herramientas y los equipos remotos `buildbox` y `nas-lab`. Un binding que no conoce hace fallar la ejecución. Antes de cada imagen, la flota vuelve de `$DEMO_ROOT/pristine.tar`. Después, `shots/pngtool.py` guarda cada PNG con una paleta de 256 colores, sin tramado.

### Comprobar una ejecución

`--verify` no escribe nada en `assets/`. Construye la flota dos veces y compara todos los SHA de commit. Comprueba que la flota muestra los estados que necesitan las imágenes del Historial. Después genera todas las imágenes dos veces y las compara píxel a píxel:

```bash
./scripts/demo-fleet/shots.sh --verify
```

Resultado esperado: la ejecución termina con `verify: passed` y código de salida 0. Cualquier diferencia sale con un código distinto de cero. Después de una ejecución miro cada imagen cambiada antes de hacer commit.

### Captura nativa de la ventana

`shots.sh` regenera las imágenes de la documentación. Para capturar la ventana real de GitboxApp, por ejemplo para revisar un control nativo, uso las herramientas de la plataforma contra `run.sh`. Todas las capturas nativas usan el tema claro (**Preferencias → General → Tema → Claro**) y nunca muestran **Preferencias → Herramientas → Terminales**, que lista rutas reales.

En Windows, `shot.ps1` redimensiona la ventana, hace clic en puntos relativos a ella (para abrir un menú, por ejemplo) y la captura con `PrintWindow`:

```bash
./scripts/demo-fleet/build.sh
./scripts/demo-fleet/run.sh &
pwsh scripts/demo-fleet/shot.ps1 -Out assets/screenshot-gui.png -Width 1360 -Height 1300
```

En macOS, fijo el tamaño de la ventana, busco el número de ventana y capturo esa ventana sin su sombra:

```bash
osascript -e 'tell application "System Events" to tell process "GitboxApp" to set size of window 1 to {1360, 1300}'
id=$(osascript -l JavaScript -e 'ObjC.import("CoreGraphics"); ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo($.kCGWindowListOptionOnScreenOnly, 0))).find(w => w.kCGWindowOwnerName === "GitboxApp" && w.kCGWindowLayer === 0).kCGWindowNumber')
screencapture -o -l "$id" assets/screenshot-gui.png
```

Resultado esperado en los dos: `assets/screenshot-gui.png` contiene la ventana. En macOS el terminal necesita permiso de Accesibilidad y de Grabación de pantalla. `assets/screenshot-gui.png` es también la captura AppStream de la AppImage.

## Lanzar GitboxApp desde Git Bash

Lanzado desde Git Bash o MSYS2, `GitboxApp.exe` hereda las variables de Windows en forma POSIX, como `LOCALAPPDATA=/c/Users/...`. Gitbox limpia el entorno de los terminales que abre, pero la delegación de Windows Terminal puede saltarse esa limpieza. Herramientas como oh-my-posh fallan entonces con `not recognized as a cmdlet`. En su lugar lanzo desde el Explorador o el menú Inicio, o uso un perfil de Windows Terminal que coincida con el shell ([customizing.md](customizing.md)).

## Cómo informar de un error

Un [issue de GitHub](https://github.com/LuisPalacios/gitbox/issues) útil da los pasos, lo que esperaba y lo que pasó. Cuando el problema aparece en una ventana local, abro **Preferencias → Herramientas → Diagnóstico → Comprobación del sistema → Exportar diagnóstico…**. Reviso la **Vista previa del diagnóstico** y adjunto el JSON guardado; [customizing.md](customizing.md) lista lo que contiene. El archivo de configuración, las credenciales y la salida en bruto de Git quedan privados.

## Contribuir

Los cambios externos llegan como pull requests desde forks. Los reviso, y `./scripts/gate.sh` debe pasar en la cabeza del PR antes de hacer el merge ([local-gate.md](local-gate.md)). Activo los hooks de git del repositorio una vez por clon:

```bash
git config core.hooksPath .githooks
```

Resultado esperado: `git config core.hooksPath` imprime `.githooks`, y el siguiente commit y el siguiente push ejecutan los hooks.
