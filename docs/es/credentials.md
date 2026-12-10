# Credenciales

> Para quien añade o arregla una cuenta: qué tipo de credencial elegir, dónde vive cada secreto y cómo arreglar una comprobación de credencial que falla.

La credencial de cada cuenta cubre las operaciones de git (clone, fetch, pull) y el descubrimiento, las llamadas a la API del proveedor que listan y crean repositorios. Algunos tipos necesitan dos secretos para ello.

<p align="center">
  <img src="../diagrams/credential-types.png" alt="GCM, Token y SSH lado a lado: dónde vive cada secreto, qué usa git y qué usa la API del proveedor, el orden de búsqueda del token de API y un carril de host remoto donde GCM se rechaza." width="850" />
</p>

## Qué tipo usar

| Tipo | Secretos | Descubrimiento | Ideal para |
| --- | --- | --- | --- |
| **GCM** | 1, en el almacén de credenciales del sistema operativo | GitHub, GitLab: sí. Gitea, Forgejo, Bitbucket: puede necesitar un PAT complementario | Escritorios con sesión gráfica |
| **Token** | 1, un PAT en `~/.config/gitbox/credentials/` | Sí | Todas las plataformas, hosts sin interfaz gráfica y remotos |
| **SSH** | 2, un par de claves en `~/.ssh/` y un PAT complementario | Solo con el PAT | Quien prefiere claves SSH |

En un [host remoto](#hosts-remotos) solo funcionan Token y SSH.

![Diagrama de decisión que va del proveedor y el lugar (escritorio, Linux sin interfaz gráfica, host remoto) a GCM, Token o SSH, y marca cuándo hace falta un PAT complementario.](../diagrams/credential-choice.png)

## Dónde viven los secretos

Cada PAT vive en su propio archivo, `~/.config/gitbox/credentials/<accountKey>`, en texto plano y en formato git-credential-store (`https://user:token@host`); los archivos de token antiguos de una línea siguen funcionando. En macOS y Linux la carpeta tiene modo `0700` y cada archivo `0600`. En Windows deciden el acceso las listas de control de acceso.

- **Token**: git lee el archivo mediante `credential.helper = store --file <path>`, y Gitbox lo lee para las llamadas a la API.
- **GCM**: GCM guarda la credencial de git en el Administrador de credenciales de Windows, el llavero de macOS o el Secret Service de Linux. El archivo solo guarda un PAT de API opcional.
- **SSH**: el par de claves vive en `~/.ssh/`; el archivo guarda el PAT complementario.

`gitbox.json` nunca guarda un secreto, y ni las URL de clonado ni las líneas de comandos llevan nunca un token. Un clone fallido conserva lo que git dejó en el destino, informa de su ruta y no toca `origin`. Eliminar una cuenta elimina su archivo de PAT, su par de claves y su entrada `Host`.

### Orden de búsqueda del token de API

Una cuenta GCM pregunta primero a GCM y recurre a esta lista cuando GCM no tiene un token utilizable. Las demás cuentas van directamente a la lista, y Gitbox usa el primer token que encuentra:

1. `GITBOX_TOKEN_<ACCOUNT_KEY>`, la clave en mayúsculas con los guiones como guiones bajos (`GITBOX_TOKEN_GITHUB_ALEXDEV`).
2. `GIT_TOKEN`, un respaldo de una sola cuenta para CI.
3. El archivo de credenciales.

### Permisos de los archivos de credenciales

Al arrancar, Gitbox audita los metadatos de la carpeta de credenciales, nunca los tokens. Espera `0700` y `0600` en macOS y Linux; en Windows señala los permisos concedidos a cualquiera que no sea el propietario, SYSTEM o Administradores. También informa de permisos que no puede verificar, enlaces simbólicos y entradas inesperadas. Ante una exposición, la barra de estado muestra **Revisa los permisos del almacén de credenciales**, cuyo **Revisar permisos** abre **Preferencias → Herramientas → Diagnóstico → Comprobación del sistema**. Gitbox nunca repara permisos: arréglalos con las herramientas del sistema operativo y luego pulsa **Volver a comprobar**.

## GCM (Git Credential Manager)

Instálalo en macOS con `brew install --cask git-credential-manager` y en Linux desde la [guía de instalación de GCM](https://github.com/git-ecosystem/git-credential-manager/blob/main/docs/install.md). Git for Windows lo incluye.

Para GitHub y GitLab, GCM inicia sesión en el navegador con OAuth. Para Gitea, Forgejo y Bitbucket, pide un nombre de usuario y una contraseña. Guarda el resultado en el almacén de credenciales del sistema operativo; git lo usa, y Gitbox lo lee con `git credential fill` para las llamadas a la API. GitboxApp siempre pide la ventana propia de GCM. Tras 5 minutos sin iniciar sesión, se detiene y nombra cualquier variable `GCM_*` que haya encontrado (consulta [Windows: el inicio de sesión de GCM agota el tiempo](#windows-el-inicio-de-sesión-de-gcm-agota-el-tiempo)).

El inicio de sesión en el navegador funciona en Windows, en macOS (incluso por SSH) y en Linux con X11 o Wayland. En Linux sin interfaz gráfica, usa un Token.

### Requisitos del gitconfig global

GCM necesita dos entradas globales en `~/.gitconfig`:

- `credential.helper` que resuelva a GCM: `manager`, el antiguo `manager-core` o una ruta a `git-credential-manager`, incluida la cadena que escribe `git-credential-manager configure`.
- `credential.credentialStore`: `keychain` en macOS, `wincredman` en Windows, `secretservice` en Linux.

Sin ellas, el inicio de sesión falla con `fatal: could not read Password ... Device not configured`. Mientras alguna cuenta use GCM, una entrada incorrecta muestra **Revisa los ajustes globales de Git Credential Manager** en la barra de estado. **Configurar** escribe `credential.helper = manager` y el almacén del sistema operativo. Sustituye una cadena de helpers que no incluye GCM y conserva una que lleva a él. Registra los valores por defecto en `global.credential_gcm`. El inicio de sesión en el navegador aplica antes el mismo arreglo, y ✕ descarta el aviso. Las secciones `[credential "https://…"]` por host mantienen la precedencia.

### Cuándo GCM necesita un PAT complementario

Los tokens OAuth de GitHub y GitLab también sirven para la API. Gitea, Forgejo y Bitbucket pueden rechazar una contraseña en la API. Entonces la cuenta muestra **Funciona, con un aviso** y su fila de token de API dice _API rejected the GCM credential (HTTP 401)_. Hay dos arreglos. Repite la configuración y pega un PAT en la petición de contraseña de GCM, para que una sola credencial cubra ambas cosas. O conserva la contraseña y pulsa **Configurar token de API** en **Estado actual** para añadir un PAT solo para la API.

## Token (Personal Access Token)

### Cómo crear un PAT

Gitbox muestra un enlace a la página de tokens del proveedor y los scopes que hay que seleccionar.

1. Pulsa el enlace e inicia sesión.
2. Ponle un nombre al token, por ejemplo `gitbox-github-alexdev`.
3. Selecciona los scopes de [Scopes del token por capacidad](#scopes-del-token-por-capacidad).
4. Copia el token, pégalo en Gitbox y guarda.

Un guardado correcto vacía el campo antes de la comprobación; uno fallido conserva el valor para corregirlo. Cerrar el formulario lo vacía.

## Scopes del token por capacidad

Se aplican a todos los PAT: el de una cuenta Token, el complementario de SSH y el PAT de API de GCM. La primera columna es el mínimo; cada una de las demás columnas añade una capacidad.

| Proveedor | Descubrimiento, clone y fetch | Selectores de propietario (organizaciones) | **Crear repo** | **Publicar** (push) |
| --- | --- | --- | --- | --- |
| GitHub | `repo` | `read:org` | `repo` | `repo`, más `workflow` para cambios en `.github/workflows` |
| GitLab | `api` | `api` | `api` | `write_repository` |
| Gitea / Forgejo | `read:repository`, `read:user` | `read:organization` | `write:repository` | `write:repository` |
| Bitbucket Cloud | `read:repository:bitbucket`, `read:user:bitbucket` | `read:workspace:bitbucket` | `admin:repository:bitbucket` | `write:repository:bitbucket` |

La columna **Publicar** se aplica cuando Git hace push por HTTPS con el token: cuentas Token y GCM. Una cuenta SSH publica con su clave, que necesita permiso de escritura en el repositorio del proveedor. Un push que el servidor rechaza por falta de acceso muestra **Esta cuenta no puede publicar aquí** con **Arreglar credencial**.

En Gitea y Forgejo, Read y Write de **repository**, Read de **user** y Read de **organization** cubren todas las columnas. Bitbucket Cloud ya no acepta contraseñas de aplicación. Para Bitbucket, el enlace abre la página de tokens de API de Atlassian. Selecciona **Create API token with scopes** y elige **Bitbucket** como aplicación. Después fija una fecha de caducidad y selecciona los scopes. Añade `write:repository:bitbucket` para que Git también pueda hacer push con el token. Gitbox envía el token a la API como token Bearer, y Git por HTTPS lo combina con el usuario `x-bitbucket-api-token-auth`, como documenta Atlassian. El nombre de usuario de la cuenta debe ser el workspace que contiene los repositorios, como en `bitbucket.org/<workspace>/<repo>`: la búsqueda lista ese workspace. Los formularios de la cuenta llaman a ese campo **Workspace de Bitbucket**, porque puede no coincidir con el usuario de Bitbucket. Gitbox sugiere scopes nuevos solo cuando el proveedor indica que falta un permiso. Un límite de peticiones o un HTTP 403 sin más significa otra cosa.

## SSH

### Configuración de SSH

1. Gitbox crea un par de claves ed25519 en `~/.ssh/` y una entrada `Host gitbox-<accountKey>` con `IdentitiesOnly yes`.
2. Muestra la clave pública y la página de claves SSH del proveedor. Añade la clave allí.
3. Gitbox verifica la conexión.
4. Guarda un PAT complementario con los [scopes habituales](#scopes-del-token-por-capacidad). Sin él, la cuenta no puede descubrir ni crear repositorios.

### Reutilización de conexiones

En macOS y Linux, los fetch seguidos a un mismo alias SSH comparten una conexión durante 60 segundos, con su socket en una carpeta privada (`$XDG_RUNTIME_DIR/gbx` o `/tmp/gbx-<uid>`). Gitbox nunca edita `~/.ssh/config` para ello. Los clones con `core.sshCommand`, `ssh.variant`, submódulos o varios alias, y las variables `GIT_SSH*`, mantienen su propio comando. OpenSSH de Windows no puede reutilizar conexiones.

## Cambiar credenciales

Elige **Cambiar credencial…** en el menú ⋯ de la cuenta y escoge el tipo nuevo. Gitbox verifica la sustituta con el proveedor, guarda la cuenta, actualiza cada clon y después elimina los restos de la credencial antigua. Para SSH, añade la clave mostrada en el proveedor y pulsa **Reintentar**.

Si la verificación o el guardado fallan, se mantiene el método antiguo. Si falla un paso posterior, el diálogo lo nombra; arréglalo y pulsa **Reintentar**, incluso después de reiniciar.

| Tipo antiguo | Archivo de PAT | Credencial en caché de GCM | Par de claves SSH y entrada `Host` |
| --- | --- | --- | --- |
| Token | Eliminado | No se usa | No se usa |
| GCM | Eliminado si existe | Eliminada (`git credential reject`) | No se usa |
| SSH | Eliminado si existe | No se usa | Eliminados |

El botón rojo **Eliminar la credencial {type} actual** ejecuta la misma limpieza sin sustituta; la cuenta pasa entonces a mostrar **Sin credencial configurada**.

Una clave de cuenta nueva en **Editar cuenta…** renombra la carpeta de la cuenta, con sus clones, y mueve las credenciales que gestiona Gitbox. Las identidades SSH propias se quedan donde están. Si el cambio de nombre se detiene, reintenta allí. Antes de cada fetch, Gitbox repara la identidad, el remoto y los ajustes de credencial de cada clon. Cuando un include de Git los sobrescribe, avisa y se salta ese clon.

## Remotos de fetch

Un refresco hace fetch y prune solo de `origin`. Para hacer fetch de todos los remotos de un clon, pon `fetch_all_remotes` a `true` en su repo de `gitbox.json`, después de comprobar adónde apuntan esos remotos.

## Verificar credenciales

Cada cuenta muestra su salud con palabras: **La credencial funciona** (verde), **Funciona, con un aviso** (naranja), **La credencial ha fallado** o **Sin conexión · no se llega al servidor** (rojo). Las cuentas rotas encabezan **Requiere atención** con un botón para arreglarlas. Un token de GitHub o GitLab que caduca en 14 días o menos muestra **El token caduca en {n} días** en naranja; GitLab informa de la caducidad desde la 15.5, para los personal access tokens. Un token rechazado hace fallar la cuenta. **Volver a comprobar** en el panel **Estado actual** comprueba de nuevo. El panel [Configuración de Git](gui-guide.md) de un clon muestra su cadena de helpers y su archivo de credenciales, nunca el contenido.

## Herramientas que faltan

GCM necesita `git-credential-manager`; SSH necesita `ssh`, `ssh-keygen` y `ssh-add`. Los diálogos de añadir cuenta y de cambiar credencial lo comprueban primero. Un banner amarillo nombra la herramienta que falta con su comando de instalación: instálala y pulsa **Volver a comprobar**. La [Comprobación del sistema](customizing.md) lista todas las herramientas.

- **macOS**: `brew install --cask git-credential-manager`; SSH viene con el sistema.
- **Linux**: el paquete de GCM de la distribución y `openssh-client`.
- **Windows**: Gitbox encuentra el GCM de Git for Windows fuera del `PATH`, mediante `git credential-manager --version` y sus carpetas de instalación. OpenSSH es una característica opcional integrada.

## Hosts remotos

En una [sesión remota](remote-mode.md), las credenciales viven en el host, que clona, hace fetch y llama al proveedor.

- **Token** funciona. Viaja al host una sola vez, dentro de SSH, hasta `~/.config/gitbox/credentials/<accountKey>` (`0600` en una carpeta `0700`). Nunca vuelve, y ningún registro, error ni línea de comandos lo contiene. La ventana muestra después la [auditoría de permisos](#permisos-de-los-archivos-de-credenciales) del host.
- **GCM** se rechaza con `gcm_unsupported_remote`. Su ventana de inicio de sesión no aparecería en la pantalla de nadie. Linux necesita un llavero de Secret Service desbloqueado, y el llavero de macOS sigue bloqueado por SSH.
- **SSH** funciona. El host guarda el par de claves y su entrada `Host`. **Copiar al portapapeles** copia la clave pública en este ordenador, y el enlace del proveedor se abre aquí. **Verificar conexión** prueba desde el host, y **Regenerar clave SSH** sustituye la clave allí.

Funcionan los hosts Linux y los Mac con Apple silicon. Los hosts Windows no están soportados.

### Reenvío del agente SSH y claves de cuenta

Con el reenvío del agente (`ssh -A`, `ForwardAgent yes`), git en el host puede llegar a las claves de este ordenador. La línea `IdentitiesOnly yes` que escribe Gitbox mantiene a git en la clave de la cuenta, y la ventana lo indica. Sin ella, ssh puede ofrecer primero una clave reenviada y llegar al proveedor como su propietario: la ventana avisa y nombra la línea. Si el agente tiene la clave de la cuenta, cualquiera de las dos copias funciona. Solo las huellas SHA-256 cruzan la conexión.

### Cambiar una cuenta GCM a token

Una cuenta configurada con GCM en un host muestra **No disponible en hosts remotos** con el motivo y **Cambiar a token**. Pega un token y pulsa **Guardar token**. Las cuentas nuevas en un host empiezan con un token.

## Solución de problemas

### Leer el panel Estado actual

**Cambiar credencial…** lo muestra:

- **Principal ({type}):** **OK**, **Aviso**, **Sin conexión**, **Error** o **Sin configurar**, con el error de fondo debajo. Empieza por ahí: nombra el host y el estado HTTP o el fallo.
- **Token de API (PAT):** para GCM y SSH. **No creado** con _API via GCM_ significa que GCM cubre la API. **Configurar token de API** añade un PAT; **Sustituir token de API** sustituye uno que falla.
- **Volver a comprobar** ejecuta de nuevo la comprobación.
- Una pista azul enlaza con la sección del sistema operativo de más abajo cuando parece que el sistema operativo bloquea la red.

![El diálogo Cambiar credencial de una cuenta de token, anotado: la fila Principal con su estado Error, el error subyacente, Volver a comprobar, el selector Tipo, Configurar y Eliminar la credencial TOKEN actual](../../assets/es/annotated-credential.png)

### "Repository not found"

El nombre `owner/repo` es incorrecto o la cuenta no tiene acceso. Comprueba el nombre y ejecuta `git ls-remote <url>`.

### "API rejected the GCM credential (HTTP 401)"

Consulta [Cuándo GCM necesita un PAT complementario](#cuándo-gcm-necesita-un-pat-complementario).

### GCM inicia sesión con la cuenta equivocada

El navegador reutiliza otro inicio de sesión. Elimina la credencial guardada, cierra la sesión en el navegador y repite la configuración:

- **Windows**: en el Administrador de credenciales, elimina las entradas `git:https://github.com`.
- **macOS**: en Acceso a Llaveros, borra las entradas `github.com`.
- **Linux**: `secret-tool clear protocol https host github.com`.

### Falla la verificación SSH

La clave no está en el proveedor, `~/.ssh/config` nombra la clave equivocada o `ssh-agent` no está en marcha. Prueba con el alias de la cuenta (`ssh.host`, `gitbox-<accountKey>` por defecto):

```bash
ssh -T git@gitbox-github-alexdev -v
```

### "no such host" o "server misbehaving"

El nombre no se resuelve (errata, VPN caída, falta el DNS privado). Prueba con `dig +short <host>`, arregla el DNS y pulsa **Volver a comprobar**.

### "x509: certificate signed by unknown authority"

Añade la CA interna al almacén de confianza del sistema operativo: el Llavero, el almacén de certificados de Windows o `/usr/local/share/ca-certificates/` más `update-ca-certificates`. Gitbox no tiene una excepción propia para la aplicación.

### "connection refused"

No hay nada escuchando en ese puerto. Comprueba la URL en **Editar cuenta…** y después el servicio.

### macOS: permiso de red local

**Síntoma.** Una cuenta de la LAN (`192.168.x.x`, `10.x.x.x`, `.local`) muestra **Sin conexión** con `connect: no route to host`, mientras que Terminal llega al servidor.

**Causa.** macOS pide a cada aplicación acceso a **Local Network**. GitboxApp no se aprobó, se denegó (habitual en builds sin firmar) o se movió. Gitbox reintenta durante 10 segundos antes de marcar una cuenta como sin conexión.

**Solución.** Sal de GitboxApp (⌘Q) y después, como su usuario:

```bash
xattr -dr com.apple.quarantine /Applications/GitboxApp.app
codesign --force --deep --sign - /Applications/GitboxApp.app   # firma ad hoc
tccutil reset LocalNetwork
open /Applications/GitboxApp.app
```

Pulsa **Allow** cuando macOS lo pregunte. Si `tccutil` falla, ejecútalo sin `sudo` desde un terminal con Full Disk Access. Si no, activa GitboxApp en **System Settings → Privacy & Security → Local Network**; si no aparece, vuelve a abrirla y pulsa **Volver a comprobar** en una cuenta de la LAN.

### Windows: cortafuegos

**Síntoma.** Una cuenta de la LAN muestra **Sin conexión** con `A connection attempt failed` o `No route to host`.

**Causa.** El cortafuegos bloquea `GitboxApp.exe`; las reglas son por programa.

**Solución.** Abre **Windows Security → Firewall & network protection → Allow an app through firewall**, pulsa **Change settings** y **Allow another app**, elige `GitboxApp.exe` y marca **Private** y **Public**. Con software de seguridad corporativo, pide una regla a IT. Después pulsa **Volver a comprobar**.

### Linux: solución de problemas de red

**Síntoma.** Una cuenta de la LAN muestra **Sin conexión** con `no route to host`, `network is unreachable` o `connection refused`.

**Causa.** Linux no tiene permisos por aplicación: lo bloquea la red o un cortafuegos del equipo.

**Solución.**

1. Ejecuta `curl -sSI https://<host>/`. Si falla, arregla la red.
2. Comprueba la VPN e `ip route get <server-ip>`.
3. Comprueba `sudo ufw status verbose`, `sudo firewall-cmd --list-all` o `sudo nft list ruleset`.
4. Si solo falla la aplicación, puede bloquearla un sandbox de Flatpak o Snap.

### "Device not configured" durante la configuración de GCM

Pulsa **Configurar** en el aviso de la barra de estado de [Requisitos del gitconfig global](#requisitos-del-gitconfig-global) y repite la configuración.

### Windows: el inicio de sesión de GCM agota el tiempo

**Síntoma.** No aparece ninguna ventana de GCM y se detiene tras 5 minutos nombrando variables `GCM_*`, o hay secretos en texto plano en `%USERPROFILE%\.gcm\store\`.

**Causa.** Las variables `GCM_*` de usuario sobrescriben `~/.gitconfig`: `GCM_GUI_PROMPT=false`, `GCM_INTERACTIVE=never`, `GCM_CREDENTIAL_STORE=plaintext` (o `dpapi`, `cache`) y `GCM_GITHUB_AUTHMODES=device`.

**Solución.** Lístalas, como el usuario, en PowerShell:

```powershell
[Environment]::GetEnvironmentVariables('User').Keys | Where-Object { $_ -like 'GCM_*' }
[Environment]::GetEnvironmentVariables('Machine').Keys | Where-Object { $_ -like 'GCM_*' }
```

Bórralas y después cierra la sesión y vuelve a entrar. Un resultado en `Machine` necesita una shell elevada con `'Machine'`:

```powershell
'GCM_GUI_PROMPT','GCM_INTERACTIVE','GCM_CREDENTIAL_STORE','GCM_GITHUB_AUTHMODES' |
  ForEach-Object { [Environment]::SetEnvironmentVariable($_, $null, 'User') }
```

Un administrador puede arreglar el hive de un usuario que no tiene la sesión iniciada; mantén al usuario fuera de la sesión hasta que `reg unload` funcione:

```powershell
reg load 'HKU\gbx_tmp' 'C:\Users\<user>\NTUSER.DAT'
foreach ($n in 'GCM_GUI_PROMPT','GCM_INTERACTIVE','GCM_CREDENTIAL_STORE','GCM_GITHUB_AUTHMODES') {
  Remove-ItemProperty -Path 'Registry::HKEY_USERS\gbx_tmp\Environment' -Name $n -ErrorAction SilentlyContinue
}
[GC]::Collect(); reg unload 'HKU\gbx_tmp'
```

Repite la configuración de GCM y después borra `%USERPROFILE%\.gcm\store\`, que aún guarda secretos antiguos en texto plano.

### Informar de un error inusual

Abre una issue en [github.com/LuisPalacios/gitbox/issues](https://github.com/LuisPalacios/gitbox/issues) con el error de **Estado actual**, la versión del sistema operativo, el tipo de credencial, el proveedor y si `curl` funciona. Adjunta **Exportar diagnóstico…** de **Comprobación del sistema** (consulta [customizing.md](customizing.md)).
