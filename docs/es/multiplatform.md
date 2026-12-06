# Desarrollo multiplataforma

> Para contribuidores: cómo compilo, envío y hago smoke tests de GitboxApp en Windows, macOS y Linux desde una sola máquina por SSH.

La GUI no se puede compilar de forma cruzada: cada plataforma necesita su propio webview nativo (WebView2 en Windows, WebKit en macOS, WebKitGTK en Linux). Los scripts de `scripts/` envían el código fuente a cada remoto por SSH y ejecutan `wails build` allí.

Sin remotos, las pruebas y el build local siguen ejecutándose aquí. El [gate local](local-gate.md) y los builds de release cubren macOS, Linux y Windows en mis propias máquinas; en GitHub no se ejecuta nada salvo que yo lo lance.

## Qué necesito

- Los [requisitos previos de compilación](developer-guide.md#requisitos-previos) en esta máquina y en cada remoto que compila la GUI.
- SSH por clave a cada remoto, sin peticiones de contraseña.
- Git Bash en Windows (viene con Git for Windows).
- `jq` y `curl` en cada máquina, para la configuración de credenciales.
- Una sesión de escritorio en cada máquina donde lanzo la GUI de forma interactiva.
- Para las compilaciones de release, `create-dmg` en el Mac, Inno Setup 6 y Node 24 en Windows, y Docker o Podman en Linux ([hosts de compilación](releasing.md#hosts-de-compilación)).

## Hosts SSH

```bash
cp docs/.env.example .env
```

Los scripts detectan el SO local, así que dejo su variable vacía y pongo las demás como `user@hostname`:

| Variable | Destino | Plataforma |
| --- | --- | --- |
| `SSH_WIN_INTEL_HOST` | `win-intel` | Windows amd64 |
| `SSH_WIN_ARM_HOST` | `win-arm` | Windows arm64 |
| `SSH_MAC_ARM_HOST` | `mac-arm` | macOS Apple silicon |
| `SSH_MAC_INTEL_HOST` | `mac-intel` | macOS Intel |
| `SSH_LINUX_HOST` | `linux` | Linux amd64 |

Una variable vacía o ausente omite esa plataforma. `SSH_REMOTE_MAC_HOST` y `SSH_REMOTE_MAC_KNOWN_HOSTS` indican la cuenta de macOS desechable de las pruebas del modo remoto. Un `.env` antiguo con un único `SSH_WIN_HOST` sigue funcionando como `SSH_WIN_INTEL_HOST`. Cada plataforma admite además una clave opcional `CACHE_ROOT_*` que lleva las carpetas de trabajo del gate y de la release a otro disco de su host ([Gate local › Carpeta de trabajo en otro disco](local-gate.md#carpeta-de-trabajo-en-otro-disco)). `docs/.env.example` recoge más escenarios. Un worktree enlazado usa el `.env` del clon principal. Primero compruebo cada host:

```bash
ssh -o ConnectTimeout=5 user@mac-arm-host 'echo ok'
```

## Fixture de pruebas y credenciales

Creo `test-gitbox.json` como describe [Pruebas › El fixture de pruebas](testing.md#el-fixture-de-pruebas) y después lo preparo en cada máquina:

```bash
./scripts/setup-credentials.sh all
```

Para cada destino, el script copia allí el fixture y `scripts/test-setup-credentials.sh` y:

1. Verifica el token de API de cada cuenta con una clave `_test`.
2. Genera un par de claves SSH único para esa máquina, `test-<hostname>-<account>-sshkey`, y conserva las claves existentes.
3. Añade una entrada `Host` por cuenta a la config SSH de `credential_ssh.ssh_folder` del fixture, nunca a `~/.ssh/config`.
4. Prueba cada conexión SSH.

Para cada clave que falla imprime la página del proveedor y la clave pública que hay que pegar. Registro las claves y lo vuelvo a ejecutar hasta que cada línea muestra un `ok` verde.

## Envío

Primero compilo y lanzo aquí ([Compilar desde el código fuente](developer-guide.md#compilar-desde-el-código-fuente)) y después:

```bash
./scripts/ship.sh            # todos los remotos configurados, en paralelo
./scripts/ship.sh myhost     # solo el host cuyo nombre corto coincide
```

`ship.sh` compila aquí los binarios `gitbox-server` (`GITBOX_SERVER_TARGETS` cambia el conjunto), así que todos los remotos embeben los mismos. Después, para cada remoto:

1. Envía el código fuente con `tar | ssh` a `~/gitbox-remote-build`, sin `.git`, `.env`, `node_modules` ni la salida del build.
2. Ejecuta `wails build -s -tags serverbin` sellado con la versión y el commit locales, y lo comprueba con `scripts/check-gui-artifact.sh --no-size`.
3. Deja la app en `/tmp/GitboxApp.app` en macOS, `/tmp/GitboxApp` en Linux y `~/GitboxApp.exe` en Windows. Las rutas difieren porque `scp` y Git Bash no coinciden en dónde está `/tmp`.
4. Copia `test-gitbox.json` a `~/test-gitbox.json` cuando existe.

Los logs por host van a `/tmp/gitbox-ship-<platform>.log`. Tras enviar a un Mac, `ship.sh` imprime los pasos únicos que permiten a una app dejada en `/tmp` alcanzar servidores de la red local; [credentials.md](credentials.md#macos-permiso-de-red-local) explica por qué.

## Smoke test

```bash
./scripts/smoke.sh all
./scripts/smoke.sh remote-mac
```

`all` ejecuta `GitboxApp --version` sobre el build local y sobre cada copia enviada. Imprime `GitboxApp <version> (<sha>)` sin abrir ninguna ventana, así que funciona por SSH simple, y termina con código distinto de cero ante cualquier fallo. `remote-mac` ejecuta el smoke del modo remoto contra `SSH_REMOTE_MAC_HOST`, una cuenta desechable preparada como describe [Pruebas › Pruebas del modo remoto](testing.md#pruebas-del-modo-remoto); `all` lo incluye cuando esa variable está definida.

## Pruebas interactivas

```bash
./scripts/test-commands.sh     # GitboxApp --test-mode en cada plataforma
./scripts/run-commands.sh      # GitboxApp contra la config real
```

La GUI necesita la sesión de escritorio de cada destino, así que los scripts imprimen los comandos y ejecuto cada uno en un terminal de ese host. El modo de prueba se ejecuta contra `test-gitbox.json` en un directorio desechable y nunca toca la config ni los clones reales. La app encuentra el fixture subiendo desde su directorio de trabajo, así que los comandos remotos empiezan con `cd ~`; el script avisa cuando un remoto no tiene `~/test-gitbox.json`. En macOS, `run-commands.sh` lanza el bundle con `open`.

## Sincronización de la config de producción

```bash
./scripts/send-my-production-config.sh mac-arm
```

Copia mi `~/.config/gitbox/gitbox.json` a un remoto y sobrescribe la config de ese remoto, así que muestra un diff y pregunta antes. Acepta un único destino y rechaza `all`.

## Un Dev Drive en Windows

En mi estación de trabajo Windows el clon, las cachés y los archivos temporales de Go viven en un Dev Drive: un volumen ReFS que Microsoft Defender analiza en segundo plano en lugar de hacerlo con cada archivo que abre. Acelera los pasos que escriben muchos archivos. No acelera el arranque de un proceso, y en arrancar procesos es en lo que gastan su tiempo las pruebas de Go.

Creo el volumen en la configuración de Windows, en Sistema, Almacenamiento, Discos y volúmenes, Crear Dev Drive. Después lo compruebo desde un terminal con privilegios elevados:

```powershell
fsutil devdrv query D:
```

Dice si el volumen es de confianza y qué filtros tiene asociados. Un Dev Drive que no es de confianza conserva el análisis en tiempo real, así que la comprobación importa.

Estas variables de entorno de usuario llevan el trabajo allí. Fijo cada una una sola vez, y solo las ven los terminales nuevos:

```powershell
New-Item -ItemType Directory -Force 'D:\dev\.cache\go-tmp', 'D:\dev\.wt'
[Environment]::SetEnvironmentVariable('GOCACHE', 'D:\dev\.cache\go-build', 'User')
[Environment]::SetEnvironmentVariable('GOMODCACHE', 'D:\dev\.cache\go-mod', 'User')
[Environment]::SetEnvironmentVariable('GOTMPDIR', 'D:\dev\.cache\go-tmp', 'User')
[Environment]::SetEnvironmentVariable('npm_config_cache', 'D:\dev\.cache\npm', 'User')
[Environment]::SetEnvironmentVariable('GITBOX_WT_ROOT', 'D:\dev\.wt', 'User')
```

- `GOCACHE` guarda la caché de compilación y de pruebas de Go, y `GOMODCACHE` los módulos y las toolchains que Go descarga.
- `GOTMPDIR` guarda la carpeta en la que Go compila y enlaza, y los binarios de prueba que ejecuta. `go test` también se la pasa a las pruebas como su carpeta temporal. La carpeta debe existir, y el valor necesita barras invertidas: con barras normales fallan las pruebas que comparan rutas con las que informa Windows.
- `npm_config_cache` guarda la caché de npm.
- `GITBOX_WT_ROOT` pone allí los worktrees de `/work-issue` en lugar de bajo la carpeta de usuario ([Flujo de trabajo con worktrees](worktree-workflow.md)).

Dejo `TEMP` y `TMP` como están, porque los leen todos los demás programas. También mantengo el propio clon en el Dev Drive y fijo `CACHE_ROOT_WIN_INTEL` en `.env`, para que el carril win del gate trabaje allí también ([Gate local › Carpeta de trabajo en otro disco](local-gate.md#carpeta-de-trabajo-en-otro-disco)). Una sesión SSH hacia la estación de trabajo recibe las mismas variables de usuario, lo que importa cuando otra máquina lanza el gate:

```bash
ssh user@windows-host 'go env GOCACHE GOMODCACHE GOTMPDIR'
```

Imprime las tres rutas del Dev Drive.

Medí un commit con el clon, las cachés y los archivos temporales todos en NTFS, y después todos en el Dev Drive, en Windows 11 con la protección en tiempo real de Defender activada. Segundos:

| Paso | NTFS | Dev Drive |
| --- | --- | --- |
| `npm ci` | 3.7 | 1.9 |
| Build del frontend | 3.3 | 2.7 |
| `wails build`, caché de Go vacía | 16.0 | 14.3 |
| `wails build`, en caliente | 3.1 | 2.5 |
| `go test -short ./...`, caché de Go vacía | 200 | 192 |
| `go test -short ./...`, todos los resultados en caché | 40.1 | 17.5 |
| `go test -short -count=1 ./cmd/gui/` | 123 a 129 | 115 a 127 |
| `go test -short -count=1 ./pkg/git/` | 153 a 154 | 139 a 147 |

Los pasos con muchos archivos tardan más o menos la mitad. Las ejecuciones de pruebas apenas cambian, porque arrancan Git miles de veces y cada arranque de proceso cuesta de 35 a 47 ms en esa máquina sea cual sea el disco: `git --version` tarda 35 ms y `cmd /c exit` 40 ms. Lo que ahorra ese tiempo es la caché de pruebas de Go, así que el gate mantiene fijas las rutas de cada carril de una ejecución a otra ([Gate local › Slots de trabajo](local-gate.md#slots-de-trabajo)).

## Scripts

| Script | Qué hace |
| --- | --- |
| `ship.sh [short-name]` | Compila la GUI en cada remoto y la deja preparada |
| `smoke.sh [target]` | `GitboxApp --version` en todas partes, o `remote-mac` |
| `gate.sh` | Verifica `HEAD` en todos los carriles ([Gate local](local-gate.md)) |
| `release-local.sh <tag>` | Compila todos los assets de la release y crea el borrador ([Publicación de releases](releasing.md)) |
| `gh-as-owner.sh <gh args>` | Ejecuta un comando `gh` como el dueño de `origin`, sin cambiar la cuenta activa de `gh` |
| `remote-it.sh` | Pruebas de integración sshd del modo remoto (Docker en Linux) |
| `remote-host-it.sh [alias]` | Pruebas del modo remoto contra un host macOS real |
| `test-commands.sh [target]` | Imprime los comandos de lanzamiento del modo de prueba |
| `run-commands.sh [target]` | Imprime los comandos de lanzamiento de producción |
| `setup-credentials.sh [target]` | Verifica los tokens y prepara las claves SSH por destino |
| `send-my-production-config.sh <target>` | Copia mi config de producción a un remoto |
| `test-setup-credentials.sh [path]` | El paso por máquina que ejecuta `setup-credentials.sh` |

Los destinos son `win-intel`, `win-arm`, `mac-arm`, `mac-intel`, `linux` o `all`; `win` y `mac` significan `win-intel` y `mac-arm`. `[target]` vale `all` por defecto y omite las plataformas sin host. `ship.sh` acepta en su lugar el nombre corto de un host, la parte host de `user@host` sin su dominio; `ship.sh -h` imprime su ayuda.

`scripts/_common.sh` detecta el SO local y carga `.env`. Las shells SSH que no son de login se saltan el perfil, así que los scripts añaden las rutas de Go, Wails y Homebrew en los remotos, y en Windows colocan las carpetas de apps de Scoop por delante de sus shims, que fallan por SSH.

## Resolución de problemas

- **"Permission denied" en SSH:** mi clave pública tiene que estar en `~/.ssh/authorized_keys` del remoto.
- **"error in libcrypto" y luego "Permission denied" desde Git Bash en Windows:** las claves viven en un agente (1Password, Bitwarden o el servicio ssh-agent de Windows) y en disco solo hay archivos `.pub`. El `ssh` MSYS de Git Bash no alcanza el agente de named pipe de Windows. Los scripts prefieren `C:\Windows\System32\OpenSSH`; a mano ejecuto `PATH="/c/Windows/System32/OpenSSH:$PATH" ssh host`.
- **"command not found: jq" en un remoto:** `apt install jq` en Debian o Ubuntu, `brew install jq` en macOS.
- **"wails: command not found" durante el envío:** instalo la CLI fijada en el remoto con `go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0` y compruebo que existe `$HOME/go/bin`. El log por host muestra el error exacto.
- **El modo de prueba no encuentra `test-gitbox.json`:** `./scripts/ship.sh` o `./scripts/setup-credentials.sh <target>` lo copian a `~/test-gitbox.json`; lanzo desde `~`.
- **Tiempo de espera de SSH agotado:** añado `ConnectTimeout 10` a la entrada de ese host en `~/.ssh/config`.
