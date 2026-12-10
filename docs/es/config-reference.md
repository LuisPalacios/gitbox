# Referencia de configuración

> Para quien lee o edita a mano `gitbox.json`: dónde vive, cómo migran las versiones, cómo lo guarda Gitbox y qué significa cada clave.

Gitbox escribe este archivo por sí mismo. Las ediciones a mano sirven para cambios masivos y para recuperaciones; Gitbox recarga el archivo cuando su ventana recupera el foco. [`json/gitbox.jsonc`](../../json/gitbox.jsonc) es un ejemplo completo y comentado, y [`json/gitbox.schema.json`](../../json/gitbox.schema.json) es su JSON Schema.

## Ubicación

El archivo vive en `~/.config/gitbox/gitbox.json` en macOS, Windows y Linux, o en `$XDG_CONFIG_HOME/gitbox/gitbox.json` cuando esa variable está definida. Añade un miembro `$schema` para tener validación y autocompletado en los editores que leen JSON Schema:

```json
{
  "$schema": "https://raw.githubusercontent.com/LuisPalacios/gitbox/main/json/gitbox.schema.json",
  "version": 6
}
```

Miembros de primer nivel: `$schema` (opcional), `version`, `global`, `accounts` y `sources`. El archivo no contiene ningún secreto; [credentials.md](credentials.md) indica dónde viven los secretos.

## El modelo

![Modelo de configuración, versión 6: global contiene las raíces, los valores por defecto de credenciales y las preferencias. Las cuentas (quién) alimentan a las fuentes (qué), cada fuente contiene repos con clave org/repo que heredan la identidad y el tipo de credencial, y la ruta del clon es raíz / carpeta de la fuente / carpeta de la org / carpeta del clon.](../diagrams/config-model.png)

Una cuenta es una identidad en un servidor. Una fuente agrupa lo que se clona desde una cuenta, y una cuenta puede alimentar varias fuentes. Los repos heredan `default_credential_type`, `name` y `email` de su cuenta salvo que definan los suyos.

## Versiones y migración

El formato actual es la versión 6. Gitbox lee las versiones 2 a 6, migra en memoria los archivos más antiguos y escribe la versión 6 en el siguiente guardado, después de una copia de seguridad:

- v3 → v4 convierte `global.folder` y `global.extra_folders` en `global.roots`, en ese orden, así que ningún clon se mueve.
- v4 → v5 elimina la antigua sección `workspaces`; el siguiente escaneo del disco rellena `repo.workspace`.
- v5 → v6 elimina una sección retirada. Lo que configuró en un proveedor sigue funcionando allí.

Cualquier otra versión es un error, así que una build más antigua rechaza un archivo más nuevo. Volver a una build anterior requiere una copia de seguridad de antes de la actualización. Gitbox elimina claves retiradas como `experimental_remote` y convierte la lista heredada `terminals`. Los cambios aditivos nunca suben la versión.

Gitbox conserva los miembros desconocidos de `global`, de las cuentas, de las fuentes y de los repos, y los vuelve a escribir sin cambios. No tienen ningún efecto. Las builds publicadas antes de esta regla los eliminan al guardar.

## Copias de seguridad y guardado seguro

Antes de cada guardado real, Gitbox copia el archivo a una copia de seguridad con fecha en la misma carpeta, como `gitbox-20260401-143025.json`. Conserva las 10 más recientes. Las copias del mismo segundo reciben un sufijo de `-1` a `-9`. Pasadas diez, Gitbox avisa y omite la copia, pero guarda igualmente. Los guardados que solo cambian la posición de la ventana, la disposición plegada o el tema no hacen copia. La pantalla de recuperación restaura cualquier copia (consulta [customizing.md](customizing.md)).

Cada guardado sincroniza un archivo temporal y lo renombra sobre el activo, conservando sus permisos. Límites:

- Go no garantiza un renombrado atómico en Windows; los sistemas de archivos Unix renombran de forma atómica.
- Los bloqueos de un antivirus y las unidades de red pueden impedir la sustitución.
- Un corte de corriente todavía puede perder la entrada de la carpeta.
- Los sistemas de archivos sin enlaces duros omiten la copia con un aviso y guardan igualmente.

Varios procesos de Gitbox pueden escribir el archivo. Cada uno toma `gitbox.json.lock` y combina los cambios de preferencias y de disposición. Un cambio en cuentas, fuentes o repos que choca con otro recarga el archivo. Gitbox informa entonces de que el cambio no se ha guardado.

## Rutas de los clones

Un clon vive tres niveles por debajo de una raíz de clones:

```text
~/git/                      <- una raíz de global.roots
  github-alexdev/           <- clave de la fuente, o source.folder
    alexdev/                <- parte org de "alexdev/blog", o repo.id_folder
      blog/                 <- parte repo, o repo.clone_folder
```

La raíz es `repo.root`, si no `source.root`, y si no la primera de `global.roots`. `repo.id_folder` es siempre relativa. Un `repo.clone_folder` absoluto, que empieza por `/` o `~`, sustituye la ruta completa. Uno que empieza por `../` también, relativo a la raíz.

Renombrar una cuenta renombra en disco la carpeta de su fuente cuando la carpeta lleva la clave de la cuenta: `folder` está vacío o es igual a la clave. Gitbox actualiza entonces las rutas que guarda bajo esa carpeta, como `root`, un `clone_folder` absoluto y `global.ignored_clones`, y repara los worktrees enlazados de los clones. Una fuente con su propio `folder` lo conserva. Cambiar la raíz de una fuente o la raíz por defecto fija los clones existentes a su raíz, así que ninguno se mueve. Los clones fuera de esta estructura llevan un `clone_folder` absoluto. Gitbox compara las rutas con las reglas de mayúsculas y minúsculas de cada sistema de archivos y rechaza un destino que colisiona.

**Ordenar…** mueve un clon que está fuera de la carpeta de su cuenta a `<raíz>/<carpeta>/<org>/<repo>` dentro de la raíz del clon, y después quita su `clone_folder` y su `id_folder`, y un `root` que nombra la raíz de su propia fuente. Un `root` que nombra otra raíz se queda, porque el clon se mueve dentro de ella. Gitbox actualiza también las rutas que guarda dentro del clon movido, como tras un cambio de nombre.

## Claves globales

| Clave | Significado |
| --- | --- |
| `roots` | Obligatoria. Raíces de clones; la primera es la predeterminada. Admite `~`. |
| `nested_scan_depth` | Niveles que se escanean dentro de un contenedor. Por defecto 1. |
| `ignored_clones` | Clones encontrados que se ha decidido no seguir, como rutas absolutas. |
| `language` | `en` o `es`. Por defecto inglés. |
| `periodic_sync` | Intervalo de la comprobación rápida: `off`, `1m`, `5m` (por defecto), `15m`, `30m`. `off` detiene todas las comprobaciones automáticas de red. Un valor vacío o desconocido se lee como `5m`. |
| `show_pull_plan` | Mostrar el plan antes de **Pull de todo**. Desactivado por defecto. |
| `theme` | `light` o `dark`. Si falta, sigue al sistema. |
| `window.x`, `.y`, `.width`, `.height` | Geometría de la ventana, como mínimo 640 × 480. Se guarda automáticamente. |
| `collapsed.sources`, `.repos` | Grupos de cuenta y clones padre plegados (`<source>/<repo>`). Las entradas de los borrados o renombrados se eliminan al guardar. |
| `collapsed.sidebar` | Barra lateral plegada a su barra de iconos. |
| `collapsed.view` | Última vista: `attention` (por defecto), `all` o `account:<key>`. |
| `session_view` | `tabs` (por defecto) o `pill`. El valor heredado `windows` abre pestañas. |
| `clone_layout` | Dónde se muestra un clon abierto: `split` (por defecto, junto a la lista), `page` (sobre la lista) o `inline` (debajo de su fila). |
| `clone_split` | La parte del ancho que ocupa la lista en la disposición dividida, de `0.15` a `0.85`, guardada cuando muevo el divisor. Si falta, vale `0.42`; un valor fuera de rango se lee como `0.42`. |
| `history_detail` | Dónde muestra el historial el detalle de una versión, y sus tamaños: `place` es `right`, `below` o `full` (bajo la lista y el historial en la disposición dividida, debajo del grafo en las demás), `width` es el ancho del detalle junto al grafo (de `300` a `4000` px), `height` es el alto del grafo sobre el detalle (de `120` a `4000` px) y `dock` es el alto del detalle bajo la lista y el historial (de `200` a `4000` px). Lo guardan el selector del detalle, sus divisores y Preferencias. Si faltan, valen `right`, `380`, `232` y `320`; un valor fuera de rango se lee como su valor predeterminado. |
| `open_sessions.hosts`, `.active` | Pestañas de hosts que la ventana principal vuelve a abrir al arrancar: alias en el orden de las pestañas y el que está en pantalla (falta para **Este ordenador**). Se guarda al salir; falta si no hay ningún host abierto. |
| `check_global_gitignore` | Comprobar el gitignore global al arrancar. Por defecto `true`. |
| `pr_badges_enabled` | Mostrar los distintivos de pull requests. Por defecto `true`. |
| `pr_include_drafts` | Contar los pull requests en borrador. Por defecto `true`. |
| `remote_tint` | Color de la sesión remota: `#3b82f6` (por defecto), `#14b8a6`, `#8b5cf6`, `#f59e0b`, `#f43f5e` o `#22c55e`. |
| `credential_ssh.ssh_folder` | Carpeta SSH. Por defecto `~/.ssh`. |
| `credential_gcm.helper` | Helper de GCM, normalmente `manager`. |
| `credential_gcm.credential_store` | `keychain`, `wincredman` o `secretservice`. |
| `credential_token` | Presente cuando los tokens están disponibles. Vacía. |
| `editors[].name`, `.command` | Editores adicionales: nombre en el menú y comando. |
| `terminals[]` | Lista heredada, se convierte al cargar y nunca se escribe. |
| `terminal_apps[].id`, `.name`, `.command` | Terminal detectada: id, nombre y ruta. |
| `terminal_apps[].args_template` | Argumentos con `{path}`, `{command}`, `{shell_command}`, `{shell_args}`. |
| `shells[].id`, `.name`, `.command`, `.args` | Shell detectada, una `wsl-<distro>` por cada distro de WSL. |
| `terminal_profiles[].id`, `.name` | Id del perfil y nombre en el menú. |
| `terminal_profiles[].terminal`, `.shell` | Ids de terminal y de shell; una shell vacía significa la shell de inicio de sesión. |
| `terminal_profiles[].args` | Argumentos que sustituyen la plantilla de la terminal. |
| `terminal_profiles[].default` | El perfil que ejecuta el botón de terminal de la fila. |
| `terminal_profiles[].preferred` | Aparece en **Abrir con**. |
| `terminal_profiles[].hidden` | Oculto en los menús; la única forma de descartar un perfil detectado. |
| `terminal_profiles[].source` | Interna. Solo se pueden borrar los perfiles `user`. |
| `ai_harnesses[].name`, `.command`, `.args` | Herramientas de IA de línea de comandos para **Abrir con**. |
| `ai_harnesses[].source` | Interna: `detected` o `user`. |
| `ai_harnesses[].missing` | Binario no encontrado; oculto hasta que vuelva. |
| `ai_harnesses[].default` | El harness de IA que abren el botón de harness de la fila y la primera entrada de los menús. Como mucho uno; sin ninguno, el primer harness visible e instalado. |
| `ai_harnesses[].hidden` | Oculto en filas y menús, pero se queda en la configuración. |
| `ai_harnesses[].kind` | Ausente en una herramienta de línea de comandos; `desktop` en una app de escritorio de IA detectada desde la tabla de escritorio del catálogo. Su `command` guarda dónde se encontró la app. Una entrada detectada con el nombre de una app de escritorio y sin `kind`, que escribe un Gitbox anterior a v2.23.0 al guardar, recupera `desktop` en la siguiente detección. Las apps de escritorio llegan a las filas y los menús de una ventana local y se abren con su modo de lanzamiento del catálogo ([apps de escritorio de IA](customizing.md#apps-de-escritorio-de-ia)). |
| `local`, `remotes[]` | Ajustes de sesión y hosts remotos (más abajo). |

[customizing.md](customizing.md) explica los editores, los perfiles de terminal y las acciones de harness de IA.

## Claves de sesión

`global.local` contiene los ajustes de sesión de este ordenador, y cada entrada de `global.remotes[]` contiene los de una sesión remota. Un valor ausente recurre a la clave general o al valor por defecto.

| Clave | Significado |
| --- | --- |
| `periodic_sync` | Intervalo de la comprobación rápida de esta sesión. |
| `max_fetch_age` | `1h`, `6h`, `12h` o `24h` (por defecto): un fetch más antiguo provoca un fetch completo. |
| `idle_sweep` | `on` (por defecto) u `off`: hace fetch de los clones de uno en uno mientras Gitbox está inactivo. |
| `show_pull_plan` | `on`, `off` o `auto` (builds antiguas; se lee como off). |
| `sidebar_collapsed` | Barra lateral plegada en esta sesión. |
| `window.x`, `.y`, `.width`, `.height` | Geometría de la ventana de esta sesión. Se guarda automáticamente. |

Una entrada remota tiene además:

| Clave | Significado |
| --- | --- |
| `alias` | Obligatoria y única, de 64 caracteres como máximo. Un alias `Host` de `ssh_config` o un nombre de host, opcionalmente `user@host`. |
| `server_dir` | Carpeta de instalación de `gitbox-server`, absoluta o `~/…`, para homes `noexec`. |
| `editor` | Comando de un editor con soporte remoto. Vacío significa automático. |
| `server_os`, `server_arch`, `server_version`, `last_connected` | Los informa la última conexión. Se guardan automáticamente. |

[remote-mode.md](remote-mode.md) explica los hosts remotos.

## Claves de cuenta

`accounts` asocia una clave como `github-alexdev` a una cuenta.

| Clave | Significado |
| --- | --- |
| `provider` | Obligatoria. `github`, `gitlab`, `gitea`, `forgejo`, `bitbucket` o `generic`. |
| `url` | Obligatoria. Esquema y host, sin ruta. |
| `username` | Obligatoria. Usuario en el servidor. Para Bitbucket, el workspace que lista la búsqueda. |
| `name`, `email` | Obligatorias. Identidad de Git por defecto de sus clones. |
| `default_credential_type` | `gcm`, `ssh` o `token`. |
| `fetch_concurrency` | Fetches simultáneos contra su servidor, de 1 a 8, por defecto 2. Las cuentas de un mismo servidor lo comparten; gana el menor. Como máximo se ejecutan ocho transferencias en total. |
| `harness_profiles` | Comando de un harness a una carpeta absoluta para su variable de carpeta de configuración, como `"claude": "/Users/me/.claude-work"`. Nunca va en las recetas. Consulta [Personalizar](customizing.md#carpetas-de-harness-por-cuenta). |
| `ssh.host` | Alias `Host` de SSH que se usa en las URLs de clonado. |
| `ssh.hostname` | Servidor SSH real. Se deriva de `url` cuando falta. |
| `ssh.key_type` | `ed25519` (recomendado) o `rsa`. |
| `gcm.provider` | Pista para el inicio de sesión: `github`, `gitlab`, `bitbucket` o `generic`. |
| `gcm.useHttpPath` | Una credencial por cada ruta de repositorio. |
| `credential_transition` | Limpieza interna pendiente: `previous_key`, `rename_to`, `previous_type`, `staged_id`, `managed_ssh`. Solo identificadores. No la edites. |

## Claves de fuente

`sources` asocia una clave de fuente, la carpeta de primer nivel por defecto, a una fuente.

| Clave | Significado |
| --- | --- |
| `account` | Obligatoria. La clave de la cuenta. |
| `folder` | Carpeta de primer nivel en lugar de la clave. |
| `root` | Su raíz de clones. Por defecto: la primera raíz. |
| `repos` | Obligatoria. Repos con clave `org/repo`. |

## Claves de repo

| Clave | Significado |
| --- | --- |
| `credential_type` | `gcm`, `ssh` o `token`, que sustituye al de la cuenta. |
| `name`, `email` | Sustituciones de la identidad. |
| `id_folder` | Carpeta de segundo nivel en lugar de la org. |
| `clone_folder` | Carpeta de tercer nivel en lugar del nombre del repo. |
| `root` | Raíz de clones cuando difiere de la de la fuente. |
| `fetch_all_remotes` | Hacer fetch de todos los remotos, no solo de `origin`. |
| `container` | Contenedor multi-repo con clones anidados dentro. |
| `workspace` | El archivo `.code-workspace` del contenedor, sincronizado con el disco. |
| `workspace_preferred` | El archivo elegido entre varios. |
