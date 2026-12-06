# Publicación de releases

> Para el mantenedor: cómo versiono, compilo, firmo y publico una release de Gitbox, y cómo firma las suyas un fork.

## Versionado

Toda vía de compilación toma su versión y su commit de `scripts/stamp.sh`. CI, los scripts de release y el gate fijan `GITBOX_VERSION`; las compilaciones de desarrollo la dejan sin fijar:

```bash
eval "$(GITBOX_VERSION=v2.0.0 scripts/stamp.sh)"   # release: "v2.0.0 (abc1234)"
eval "$(scripts/stamp.sh)"                         # desarrollo: git describe --tags --always --dirty, más "-dev"
(cd cmd/gui && wails build -ldflags "$LDFLAGS")
```

El commit es siempre el SHA completo, mostrado con siete caracteres. Una compilación sin sello pregunta a `git describe` en tiempo de ejecución, o muestra `dev-none` fuera de un repositorio.

## Líneas de release

- `main` lleva la v2 y posteriores, con etiquetas `v2.y.z`. La v2 es solo GUI.
- `release/v1` lleva la CLI y la TUI de la v1, solo con correcciones críticas y de seguridad, con etiquetas `v1.7.z`.

El actualizador de la GUI sigue la release que GitHub marca como la última, y `scripts/sign-release.sh` marca una como la última solo cuando no existe una versión mayor superior. Por eso una `v1.7.z` publicada después de `v2.0.0` nunca secuestra el actualizador de las apps v2.

## Procedimiento de release

1. Etiqueto el commit y hago push de la etiqueta. El commit ya pasó el gate local (`./scripts/gate.sh`, la comprobación en tres plataformas que sustituye a los checks de PR de GitHub) de camino a `main`. Un push de etiqueta no arranca ningún workflow, así que nada espera a los runners alojados de GitHub.

   ```bash
   git tag v2.2.0
   git push origin v2.2.0
   ```

2. Compilo todos los assets en mis propias máquinas y creo el borrador. El script se ejecuta en macOS, Linux o Windows (Git Bash). Compila los assets de macOS, Windows y Linux a la vez, cada uno en esta máquina cuando es esa plataforma y, si no, en el host de compilación del [gate local](local-gate.md) por SSH. Cada máquina compila desde un clon limpio de la etiqueta con Wails v2.16.0, Node 24 y el Go estable actual. Después el script reúne los ocho assets, escribe un único `checksums.sha256`, crea una release en **borrador** con notas generadas por GitHub y lo sube todo. Un borrador es invisible para los usuarios y para el actualizador.

   ```bash
   ./scripts/release-local.sh v2.2.0
   ```

   Termina con `draft v2.2.0 holds the 8 assets and checksums.sha256`. `--no-upload` deja los ficheros en `~/.cache/gitbox-release/<tag>-assets/dist/` y no toca nada en GitHub; entonces la etiqueta puede existir solo en mi máquina.

3. Firmo y publico:

   ```bash
   ./scripts/sign-release.sh v2.2.0
   ```

`release-local.sh` rechaza un commit sin un paso completo del gate local, porque un push de etiqueta ya no ejecuta los tests. Acepta una marca de paso en este clon para el commit o para uno con el mismo árbol, ya que un squash merge deja el árbol de la cabeza de su PR, o un estado `local-gate` correcto en GitHub. Cuenta un paso cuyos carriles vinieron en parte de una base verificada, porque las entradas de esos carriles son las mismas ([Gate local › Alcance](local-gate.md#alcance-ejecutar-solo-lo-que-cambió)). En una máquina sin ninguno de los dos, ejecuto antes `./scripts/gate.sh` sobre el commit de la etiqueta; cuando el árbol de la etiqueta ya pasó, registra la marca sin ejecutar ningún carril. También rechaza una etiqueta distinta de la de origin, una release ya publicada y un borrador ya firmado. Comprueba cada host de compilación antes de compilar y se detiene si falta una herramienta, antes de crear o cambiar un borrador. Una nueva ejecución completa su propio borrador sin firmar y elimina los assets obsoletos. `RELEASE_ALLOW_UNGATED=1` levanta la comprobación del gate solo con `--no-upload`.

El firmador usa el repositorio de `remote.origin.url` y la cuenta de `gh` de su propietario. Rechaza una release que ya está publicada, que no tiene `checksums.sha256`, que ya tiene firma o cuyos checksums no enumeran exactamente sus assets. `--dry-run` firma y verifica, y se detiene antes de subir. Si algo falla, la release sigue siendo un borrador oculto hasta que lo arreglo y vuelvo a ejecutar el script.

Para un cambio que solo ejercita la vía de release, etiqueto en local un commit que pasó el gate, ejecuto `./scripts/release-local.sh v0.0.0 --no-upload` y borro la etiqueta con `git tag -d v0.0.0`.

### Hosts de compilación

Un carril se ejecuta en la máquina que lanza el script cuando es la plataforma de ese carril. Si no, se ejecuta por SSH en el host de `SSH_MAC_ARM_HOST`, `SSH_WIN_INTEL_HOST` o `SSH_LINUX_HOST` en `.env`, los mismos que usa el gate local ([multiplatform.md](multiplatform.md#hosts-ssh)). La máquina que lanza el script necesita Git, `curl`, `ssh` y, para subir, `gh`.

- El Mac arm64 necesita Go, npm, `create-dmg`, `zip` y `curl`. Cuando el Node del `PATH` no es Node 24, el script descarga Node 24 de nodejs.org y lo comprueba con su SHA-256 publicado. Por SSH necesita una sesión de escritorio iniciada, porque `create-dmg` pide a Finder que coloque la ventana del DMG. La firma de Apple solo funciona cuando el script se ejecuta en el propio Mac, donde está el llavero.
- La máquina Windows necesita Git Bash, Go, Node 24, PowerShell e Inno Setup 6. El script encuentra `ISCC.exe` en la carpeta de instalación para toda la máquina o en la del usuario.
- La máquina Linux necesita una CPU x86_64 y Docker o Podman. La compilación se ejecuta en una imagen `ubuntu:22.04` que el script construye y guarda en caché, con sus paquetes actualizados una vez al día. Por eso los binarios no necesitan una glibc más nueva que la 2.35, sea cual sea la del host, y el script falla si la app de Linux o una biblioteca dentro de la AppImage necesita una más nueva.

Cada máquina ejecuta el Go estable actual mediante `GOTOOLCHAIN`, así que basta con cualquier Go 1.21 o posterior instalado.

Las claves `CACHE_ROOT_<PLATFORM>` del [gate local](local-gate.md#carpeta-de-trabajo-en-otro-disco) también mueven los clones y los builds de Mac y Windows a `<root>/gitbox-release/`, con las mismas reglas. Los assets siguen quedando bajo `~/.cache/gitbox-release/`, donde el script los recoge. El build de Linux trabaja dentro de su contenedor, así que su clave no cambia nada.

### Alternativa en CI

Cuando un host de compilación no está disponible, el workflow `CI` (`.github/workflows/ci.yml`) compila los assets de Windows y Linux en GitHub. Arrancado desde la etiqueta con `draft=true`, también crea el borrador. Después `release-macos.sh` compila los assets de macOS, los sube y añade sus líneas a `checksums.sha256`, y firmo como siempre:

```bash
gh workflow run ci.yml --ref v2.2.0 -f version=v2.2.0 -f draft=true
./scripts/release-macos.sh v2.2.0
./scripts/sign-release.sh v2.2.0
```

Sin `draft=true` la ejecución es de prueba: se ejecutan todos los trabajos de compilación e instaladores, y se omite el trabajo de release.

Después de publicar, una copia instalada de la release anterior ofrece la actualización al arrancar, y compruebo que se instala.

## Assets de la release

El actualizador y el script de bootstrap buscan estos assets por nombre, también desde instalaciones v1, así que nunca les cambio el nombre.

| Asset | Contenido |
| --- | --- |
| `gitbox-win-amd64.zip` | `GitboxApp.exe` |
| `gitbox-win-amd64-setup.exe` | Instalador Inno Setup: `GitboxApp.exe`, entrada en el menú Inicio, nada en el PATH; elimina un `gitbox.exe` de la v1 y su entrada en el PATH |
| `gitbox-macos-arm64.zip`, `gitbox-macos-amd64.zip` | `GitboxApp.app` |
| `gitbox-macos-arm64.dmg`, `gitbox-macos-amd64.dmg` | `GitboxApp.app`, `Install Gitbox.command` y `README.txt` |
| `gitbox-linux-amd64.zip` | `GitboxApp`, `register-gitbox.sh` y `appicon.png` |
| `gitbox-x86_64.AppImage` | App de Linux autocontenida que incluye GTK 3, WebKitGTK y sus procesos auxiliares |
| `checksums.sha256` | SHA-256 de cada asset |
| `checksums.sha256.sig` | Firma SSH sobre la etiqueta y `checksums.sha256` |

Las fuentes son `scripts/installer.iss`, `create-dmg` con `scripts/dmg/` y `scripts/appimage/build-appimage.sh` (linuxdeploy y su plugin de GTK). Las compilaciones de Linux se ejecutan en un contenedor `ubuntu:22.04`, o en el runner `ubuntu-22.04` de CI, para que la AppImage no necesite una glibc más nueva que la 2.35.

## Por qué se firman las releases

Un checksum demuestra que una descarga está intacta, pero cualquiera capaz de subir assets a la release podría cambiar un artefacto y su checksum a la vez. La firma añade autenticidad: solo quien tiene la clave privada, que nunca sale de mi máquina, puede producirla.

El mensaje firmado es `gitbox <tag>` y un salto de línea, seguido de `checksums.sha256` byte a byte. `ssh-keygen -Y sign -n gitbox-release` lo firma mediante mi agente SSH, que me pide aprobación. La etiqueta impide reutilizar una firma antigua en una release nueva; el espacio de nombres impide que pase una firma hecha con la misma clave para cualquier otra cosa, como un commit.

Antes de descargar un artefacto, `GitboxApp` comprueba el espacio de nombres, la clave compilada en el binario, la etiqueta y los checksums. Falla cerrado: si falta `checksums.sha256` o `checksums.sha256.sig`, o la firma es mala o un checksum es incorrecto, rechaza la actualización. La firma cubre también los binarios integrados de `gitbox-server`, fijados por SHA-256.

## Dónde viven las claves

- La clave privada vive solo en mi agente SSH: nunca en el repositorio, en los secretos de CI ni en un fichero.
- `pkg/update/release-signing-key.pub` contiene la clave pública. El actualizador la integra, y `sign-release.sh` la usa para elegir la clave del agente.
- `allowed_signers`, en la raíz del repositorio, publica la misma clave para `ssh-keygen -Y verify`. Un test unitario falla si difiere de `release-signing-key.pub`.
- `release_public_key()` en `scripts/bootstrap.sh` contiene una tercera copia, comprobada por su batería de fixtures.

## Firma y agentes SSH

Cualquier agente sirve si guarda una clave Ed25519, `ssh-add -L` la muestra y el shell llega a él: mediante `SSH_AUTH_SOCK` en macOS y Linux, y la named pipe de OpenSSH en Windows. El agente de un gestor de contraseñas mantiene la clave sincronizada y fuera del disco, y puede pedir aprobación en cada firma; el `ssh-agent` normal también funciona. `sign-release.sh` no necesita `.env`, así que funciona en cualquier fork.

- En Windows, el `ssh-keygen` de Git Bash no llega a la named pipe, así que el script usa `C:\Windows\System32\OpenSSH\ssh-keygen.exe` cuando existe. `SSH_KEYGEN` sustituye el binario en cualquier plataforma.
- En macOS y Linux, `ssh-keygen -Y sign` ignora `IdentityAgent` en `~/.ssh/config`, así que `ssh` puede funcionar mientras la firma falla. Cuando el agente de `SSH_AUTH_SOCK` no tiene la clave de release, el script prueba los sockets por defecto de 1Password y Bitwarden.

### 1Password

1. En **Settings → Developer**, activo **Use the SSH agent**.
2. Creo la clave: **New Item → SSH Key → Add Private Key → Generate New Key**, tipo **Ed25519**, con cualquier título (por ejemplo `SSH Gitbox`).
3. El agente sirve por defecto la bóveda Personal o Private. Con un `agent.toml` (`%LOCALAPPDATA%\1Password\config\ssh\agent.toml` en Windows, `~/.config/1Password/ssh/agent.toml` en los demás), añado una entrada `[[ssh-keys]]` con `item = "SSH Gitbox"` y reinicio el agente.
4. En macOS, `SSH_AUTH_SOCK` apunta a `~/Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock`, y en Linux a `~/.1password/agent.sock`. En Windows, el agente se queda con la named pipe, y el servicio **OpenSSH Authentication Agent** debe estar desactivado.

### Bitwarden o Vaultwarden

El agente de la app de escritorio funciona con Bitwarden o con una versión de Vaultwarden que admita elementos de clave SSH.

1. En **Settings**, activo **Enable SSH agent**, y opcionalmente pido autorización en cada uso.
2. Creo una clave Ed25519 con **New → SSH key**.
3. En macOS y Linux, `SSH_AUTH_SOCK` apunta a `~/.bitwarden-ssh-agent.sock` (Flatpak y Snap muestran su propia ruta). Windows funciona igual que con 1Password.
4. La app sigue desbloqueada mientras firmo.

### Comprobar la configuración

```bash
ssh-add -L                          # Windows: /c/Windows/System32/OpenSSH/ssh-add.exe -L
./scripts/sign-release.sh --check   # firma un mensaje desechable, no toca nada en GitHub
```

Si pasa, imprime la huella de la clave y `the agent signs with the release key and allowed_signers verifies it`. Si no, `ssh-add -L` no muestra la clave de `pkg/update/release-signing-key.pub`.

## Verificar una release a mano

Cualquiera puede comprobar una release con OpenSSH estándar y el `allowed_signers` de este repositorio:

```bash
gh release download v2.2.0 --repo LuisPalacios/gitbox \
  --pattern checksums.sha256 --pattern checksums.sha256.sig
{ printf 'gitbox v2.2.0\n'; cat checksums.sha256; } \
  | ssh-keygen -Y verify -f allowed_signers -I gitbox-release -n gitbox-release -s checksums.sha256.sig
sha256sum --check --ignore-missing checksums.sha256
```

La verificación imprime `Good "gitbox-release" signature`; `sha256sum` comprueba los artefactos.

## Firmar las releases de un fork

Un fork que publica releases necesita su propia clave:

1. Crear una clave Ed25519 en un agente SSH, como se describe arriba.
2. Poner la línea que imprime `ssh-add -L` en `pkg/update/release-signing-key.pub`, terminada con el comentario `gitbox-release`.
3. Sustituir la clave en la única entrada de `allowed_signers`, conservando delante `gitbox-release namespaces="gitbox-release"`.
4. Sustituir la clave en `release_public_key()` de `scripts/bootstrap.sh` y después ejecutar `go test ./pkg/update/` y `bash scripts/test-bootstrap.sh`.
5. Ejecutar `./scripts/sign-release.sh --check`.
6. Sustituir `LuisPalacios/gitbox` en `updateOpts()` de `cmd/gui/app.go`, en `Options.defaults()` de `pkg/update/check.go` y en `REPO` de `scripts/bootstrap.sh` y `scripts/register-gitbox.sh`.

A partir de ahí, los binarios compilados desde el fork solo aceptan releases firmadas con la clave del fork.

## Clave perdida o filtrada

Hay una sola clave de release y ninguna copia de seguridad. Si se pierde, las apps instaladas rechazan toda release nueva; si se filtra, quien la tenga puede firmar actualizaciones que esas apps aceptan. En ambos casos creo una clave nueva, publico una release que la lleve y anuncio una única instalación manual; después las actualizaciones se reanudan y la clave antigua deja de ser de confianza.

## Límites

La firma demuestra que aprobé el `checksums.sha256` exacto de una release, no que los artefactos estén libres de código malicioso: si una máquina de compilación o CI estuvieran comprometidos, firmaría su checksum manipulado como cualquier otro. La firma cierra el hueco entre «la compilación lo produjo» y «el actualizador lo instala», donde un token de subida robado o un asset sustituido pasarían desapercibidos.

La v2.2.0 es la primera release firmada. Las apps anteriores, incluida la v1, se actualizan a una release firmada con normalidad; desde la v2.2.0, una release sin firmar se rechaza. Las releases de mantenimiento 1.x anteriores no están firmadas, y el actualizador de la v1 solo comprueba el SHA-256. El script de bootstrap rechaza cualquier release sin firmar, así que `--cli-only` solo instala una 1.x firmada.

## Firma y notarización de macOS

Hoy las releases no están firmadas ni notarizadas por Apple. `release-macos.sh` tiene la vía preparada, desactivada hasta que fijo dos variables:

- `APPLE_IDENTITY`: la identidad Developer ID de mi llavero de inicio de sesión. El script ejecuta `codesign --force --deep --sign "$APPLE_IDENTITY" --options runtime` sobre la app dentro del DMG.
- `NOTARY_PROFILE`: un perfil de llavero de `notarytool`, que necesita `APPLE_IDENTITY`. El script envía cada DMG con `xcrun notarytool submit … --wait` y grapa el ticket con `xcrun stapler staple`.

```bash
security find-identity -v -p codesigning            # muestra la identidad
xcrun notarytool store-credentials gitbox-notary \
  --apple-id "<apple-id>" --team-id "<TEAMID>" --password "<app-specific-password>"
export APPLE_IDENTITY="Developer ID Application: <Name> (<TEAMID>)"
export NOTARY_PROFILE=gitbox-notary
./scripts/release-macos.sh v2.2.0
```

Esto requiere una cuenta de pago de Apple Developer; el certificado y la contraseña se quedan en el llavero. Los zips se compilan antes de firmar, así que los archivos que descargan el actualizador y `bootstrap.sh` nunca están firmados por Apple. Compruebo una app firmada con `codesign --verify --deep --strict` y `spctl --assess --type execute`.

Después de verificar la firma SSH y el checksum del archivo, el bootstrap mantiene la cuarentena en una app con una firma de editor de Apple válida, rechaza una no válida y quita la cuarentena a las compilaciones sin firmar o ad hoc. El [README](../../readme.md#unsigned-builds) explica a los usuarios cómo abrir una compilación sin firmar.

## Notas de la versión

Entre releases, cada PR con un cambio visible para el usuario añade una viñeta a `docs/release-notes.md` y a su gemelo en español; ningún script las lee. Después de publicar una release, restablezco a mano ambos ficheros en un commit propio, con una sola línea: "No notable changes since vX.Y.Z", enlazando esa release.
