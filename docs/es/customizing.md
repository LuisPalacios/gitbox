# Personalizar Gitbox

> Para el uso diario: cada preferencia, la comprobación del sistema, las raíces de clonado, los editores, los terminales, los harnesses de IA, los contenedores, las recetas de flota, las actualizaciones y la recuperación de la configuración.

[Usar Gitbox](gui-guide.md) cubre la ventana y el trabajo diario. Esta guía cubre qué cambiar y qué arreglar a su alrededor. Cada clave que aparece aquí se describe en la [Referencia de configuración](config-reference.md).

## Preferencias

![La página de Preferencias con el índice de secciones, el campo de búsqueda y las opciones de Apariencia, de Idioma a Detalle de versión](../../assets/es/screenshot-preferences.png)

El icono del engranaje abre **Preferencias** en lugar de la vista actual; **Volver**, el engranaje o **Esc** regresan. El índice salta a cada sección, **Buscar en preferencias** filtra las opciones por nombre y significado, y cada botón **?** explica su opción.

**General** se aplica a toda la app y a todas las sesiones:

- **Apariencia → Idioma**: English o Español. Se aplica al momento.
- **Apariencia → Tema**: Sistema, Claro u Oscuro.
- **Apariencia → Sesiones**: **Pestañas** (predeterminado) o **Píldora**, la forma en que la ventana principal cambia entre ordenadores ([Modo remoto](remote-mode.md)).
- **Inicio → Ejecutar al inicio**: abre Gitbox al iniciar sesión en macOS (un launch agent) y en Windows (la clave `Run` del registro del usuario). Linux indica que no lo admite.

**Este ordenador** pertenece a la sesión que está en pantalla. En la pestaña de un host se lee **Equipo** y el alias, y sus opciones pertenecen a ese host.

- **Configuración → Configuración**: la ruta de `gitbox.json`, con **Abrir en editor**.
- **Configuración → Receta de flota**: **Exportar receta** e **Importar receta** (consulta [Recetas de flota](#recetas-de-flota)).
- **Clones → Raíces de clonado**: las raíces de clonado, primero la predeterminada, con **Cambiar** (consulta [Raíces de clonado](#raíces-de-clonado)).
- **Actualizaciones → Comprobación rápida**: No, 1m, 5m, 15m o 30m.
- **Actualizaciones → Antigüedad máxima del fetch**: 1h, 6h, 12h o 24h.
- **Actualizaciones → Barrido en reposo**: Sí o No.
- **Actualizaciones → Mostrar plan antes de Pull de todo**: Sí o No (No por defecto).
- **Pull requests → PR / revisiones**: insignias para las pull requests abiertas y las solicitudes de revisión, más **Incluir borradores** para contar los borradores.
- **Git global → Gitignore global**: la comprobación al arrancar del gitignore global (consulta [Avisos de Git global](#avisos-de-git-global)).

Los ajustes de **Actualizaciones** son por sesión; una sesión que nunca los fijó usa el valor general o el predeterminado. [Usar Gitbox](gui-guide.md#comprobaciones-automáticas) explica cada comprobación.

**Herramientas** contiene **Terminales → Gestor** (consulta [Perfiles de terminal](#perfiles-de-terminal)), **Herramientas de IA → Gestor** (consulta [El gestor de herramientas de IA](#el-gestor-de-herramientas-de-ia)) y **Diagnóstico → Comprobación del sistema**, cuyo botón **Ejecutar** abre la [Comprobación del sistema](#comprobación-del-sistema) y muestra el último resultado junto al botón.

**Acerca de** muestra la **Versión** y el **Autor**, con un enlace al repositorio de GitHub.

## Comprobación del sistema

**Preferencias → Herramientas → Diagnóstico → Comprobación del sistema** abre una página que ejecuta la comprobación cada vez que se abre. **Volver a comprobar** la repite. La página muestra:

- Recuadros de resumen con las herramientas encontradas, los hallazgos sobre permisos de credenciales y las comprobaciones en segundo plano.
- **Permisos de los archivos de credenciales**: cada hallazgo con su ruta, su problema y la acción sugerida.
- **Tiempos de arranque**: una barra por cada etapa del arranque, en milisegundos.
- **Comprobaciones en segundo plano**: cada comprobación programada con su último resultado, si se ejecuta ahora y su próxima hora.
- **Herramientas externas**: `git`, `git-credential-manager`, `ssh`, `ssh-keygen`, `ssh-add` y `wsl` en Windows, cada una con su ruta y su versión, o con su propósito y un comando de instalación cuando falta. Las herramientas que necesita la configuración aparecen como obligatorias.

El botón **Revisar permisos** de la barra de estado abre esta página cuando la [auditoría de permisos](credentials.md#permisos-de-los-archivos-de-credenciales) del arranque encuentra exposición.

Elegir GCM sin Git Credential Manager instalado muestra su comando de instalación en las pantallas de cuenta y de credenciales.

En Windows, Gitbox nunca ejecuta el stub `C:\Windows\System32\wsl.exe`, que pide instalar WSL cuando falta. Lee las distribuciones del registro, así que `wsl` solo aparece cuando hay una instalada.

### Exportar el diagnóstico

En una ventana local, **Exportar diagnóstico…** muestra primero el JSON exacto; **Guardar JSON…** lo escribe en un archivo para adjuntarlo a un informe de error. El archivo describe la forma de la configuración sin datos identificativos:

- Las cuentas, los hosts, los orígenes, los clones y las raíces aparecen como marcadores como `account-1`, `host-1`, `repo-1` y `root-1`, numerados dentro del archivo y nunca derivados de los nombres reales.
- Cada marcador conserva su proveedor, su tipo de credencial, sus indicadores y su último estado.
- Los ajustes que son opciones de una lista, como el tema o el intervalo de la comprobación rápida, conservan su valor. Las rutas, las URL, los nombres de host, los nombres y los comandos aparecen solo como un recuento o como presentes.
- Las versiones, los códigos y tiempos de las operaciones recientes, la profundidad de la cola y los tiempos de arranque lo completan.

La exportación se niega a escribir un archivo que aún contenga texto que parezca privado. Eso incluye una URL, una dirección de correo, una ruta absoluta o un token.

## Raíces de clonado

Una raíz de clonado es una carpeta que guarda clones en `<root>/<account>/<org|user>/<repo>`, como `~/00.git`. Las cuentas nuevas clonan en la raíz predeterminada.

Abre **Preferencias → Este ordenador → Clones** y haz clic en **Cambiar** junto a **Raíces de clonado**. Cada raíz muestra cuántos repositorios contiene, la predeterminada lleva la insignia **Predeterminada** y una raíz que falta indica **No está en el disco**.

- **+ Añadir raíz…** añade una carpeta y la crea cuando falta.
- **Hacer predeterminada** envía las cuentas nuevas a esta raíz. Las cuentas existentes se quedan donde están y ningún clon se mueve.
- **✕** quita una raíz. Cuando hay clones bajo ella, Gitbox pide olvidarlos con **Olvidar y quitar**; sus archivos se quedan en el disco.
- **Profundidad de escaneo anidado** fija cuántos niveles por debajo de un contenedor busca Gitbox clones anidados (1 por defecto).

Con dos o más raíces, **Clonar** y **Añadir y Pull** en una fila, y los primeros proyectos de una cuenta nueva, preguntan el destino. La raíz de la cuenta va primero, y la cuenta la recuerda. **Pull de todo** nunca pregunta.

Gitbox compara las rutas de los clones como lo hace cada sistema de archivos: Windows ignora mayúsculas y minúsculas, macOS consulta al volumen y Linux comprueba la carpeta. Se niega a colocar, adoptar o volver a enlazar un clon en una carpeta inaccesible o ya en uso. Cuando dos entradas existentes apuntan a la misma carpeta, **Requiere atención** muestra ambas; corrige la entrada errónea, y Gitbox conserva los dos registros hasta entonces.

## Editores

Gitbox detecta VS Code y Zed en el `PATH` al arrancar y los guarda en `global.editors` con sus rutas completas. Añade cualquier otro editor ahí a mano con su `name` y su `command`. Cursor y otros IDE agénticos aparecen entre los [harnesses de IA](#harnesses-de-ia), no entre los editores.

La primera entrada de `global.editors` es el botón de editor de la fila; reordena ese array en `gitbox.json` para cambiarlo, y el menú **Abrir con** sigue el mismo orden. El botón de harness de la fila es el harness de IA marcado como `default` en `global.ai_harnesses`, o el primero visible e instalado cuando no hay ninguno; la sincronización en segundo plano restaura el orden del catálogo de ese array, así que reordenarlo no cambia nada.

## Perfiles de terminal

Al arrancar, Gitbox detecta las apps de terminal y los shells instalados y los empareja en perfiles que se pueden lanzar:

- **Windows**: Windows Terminal, WezTerm, Alacritty, Tabby, ConEmu, Hyper, Mintty y ZOC, con PowerShell 7, PowerShell 5, Command Prompt, Git Bash y un shell WSL por cada distribución instalada. Cada perfil empareja un terminal con un shell, como `Windows Terminal — PowerShell 7`.
- **macOS**: iTerm2, Terminal, Warp, Kitty, Ghostty, WezTerm y Alacritty. Un perfil es solo el terminal y ejecuta el shell de inicio de sesión (Zsh, Bash, Fish o Dash).
- **Linux**: GNOME Terminal, Konsole, Terminator, Foot, Alacritty, Kitty, Tilda, Guake y xterm. Un perfil es solo el terminal y ejecuta el shell de inicio de sesión (Bash, Zsh, Fish, Ksh o Dash).

En Windows, los perfiles que abren un shell sin app de terminal (`pwsh.exe`, `powershell.exe`, `cmd.exe`, `wsl.exe`) están ocultos por defecto. Cuando no hay ningún terminal moderno instalado, se muestran en su lugar, y el gestor sugiere **Instala Windows Terminal para tener la mejor experiencia.**

### El gestor de terminales

**Preferencias → Herramientas → Terminales → Gestor** abre el editor de perfiles como una página en lugar de Preferencias. **Preferencias**, arriba en la página, o Escape vuelve atrás. La página muestra los terminales y shells detectados y los perfiles. Para cada perfil:

- Márcalo como **Predeterminado** (el botón de terminal de la fila), **Preferido** (aparece en **Abrir con**) u **Oculto**.
- Edita su nombre, su terminal y su shell, añade perfiles con **+ Añadir perfil** o borra los añadidos. En macOS y Linux el shell es por defecto **(shell de inicio de sesión)**; en Windows el shell es obligatorio.
- Haz clic en **Volver a detectar** para recoger terminales, shells o entradas de WezTerm nuevos sin reiniciar.

Cada cambio se guarda al momento, y los botones de las filas, los menús **Abrir con** y los lanzamientos de harnesses de IA lo usan enseguida. La nueva detección conserva los indicadores, los cambios de nombre, los argumentos editados y los perfiles añadidos. Para pasar indicadores extra, edita los `args` del perfil en `global.terminal_profiles`.

Los perfiles de terminal son de este ordenador. En la pestaña o la ventana de un host remoto, **Gestor** queda desactivado y lo explica: edita los perfiles desde la pestaña **Este ordenador**.

### Perfiles de Windows Terminal y WezTerm

Cuando un perfil coincide, estos dos terminales se abren con su propia configuración y conservan su fuente, sus colores y sus ajustes de arranque. Los cambios se aplican en el siguiente lanzamiento.

- **Windows Terminal**: Gitbox lee `settings.json` de la instalación de la Store (`%LOCALAPPDATA%\Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\`), después de Preview y después de la instalación sin empaquetar (`%LOCALAPPDATA%\Microsoft\Windows Terminal\`). Un perfil que coincide se abre como pestaña nueva en la ventana más reciente, así que una disposición de ventanas guardada nunca abre una segunda ventana. Los perfiles ocultos y los de un origen desactivado nunca coinciden.
- **WezTerm**: Gitbox lee el primer `wezterm.lua` que encuentra en `$WEZTERM_CONFIG_FILE`, `$XDG_CONFIG_HOME/wezterm/wezterm.lua`, `~/.config/wezterm/wezterm.lua` o `~/.wezterm.lua`. En todos los sistemas operativos, cada entrada de `config.launch_menu` se convierte en un perfil y ejecuta los `args` propios de esa entrada. Las entradas guardadas en una variable personalizada quedan invisibles: añade `config.launch_menu = profiles` al final de `wezterm.lua` para exponerlas. Los callbacks Lua del selector, como un `color_scheme` por entrada, no se ejecutan, porque solo se disparan desde el lanzador propio de WezTerm.

Para que un perfil coincida, ponle el mismo nombre que el shell de Gitbox: `PowerShell 7`, o la distribución WSL, como `Ubuntu-24.04`. Gitbox también acepta nombres parecidos: `pwsh` o `PowerShell Core` para PowerShell 7, `Windows PowerShell` para PowerShell 5, `Command Prompt` para `cmd`, y `Git Bash`. Sin coincidencia, Gitbox usa los argumentos de lanzamiento genéricos del terminal.

## Harnesses de IA

Los harnesses de IA de línea de comandos (Claude Code, Codex, Antigravity, Aider, Cursor Agent, OpenCode y otros) necesitan un terminal. Cada uno que Gitbox encuentra aparece en **Abrir con** en los menús ⋯ del clon y de la cuenta, y el predeterminado, o el primero visible cuando ninguno lo es, es el botón de harness de la fila.

Un harness se abre en el perfil de terminal predeterminado, dentro del shell de ese perfil, en la carpeta del clon. Se aplican los archivos de arranque del shell y el `PATH` (`nvm` y `npm` en macOS y Linux, Git Bash en Windows), y el shell sigue abierto cuando el harness termina. Para ejecutar los harnesses en otro terminal, marca otro perfil como **Predeterminado**.

En macOS, Terminal e iTerm2 ejecutan el harness mediante AppleScript, así que la primera ejecución puede pedir permiso de Automatización. Warp, Kitty, Ghostty y Alacritty no pueden ejecutar un comando al lanzarse en macOS: como perfil predeterminado muestran un error que nombra el perfil. Marca iTerm2, Terminal o WezTerm como **Predeterminado** en su lugar.

Gitbox busca harnesses dos segundos después de arrancar, cada diez minutos y al recibir el foco (como mucho una vez por minuto). Además del `PATH`, busca en `~/.local/bin`, en los prefijos de Homebrew en macOS y en carpetas propias de cada herramienta, como `%LOCALAPPDATA%\agy\bin` para Antigravity en Windows. Cada harness queda en `global.ai_harnesses` con un `name`, un `command` y unos `args` opcionales, como `["--model", "sonnet-4.6"]`. Un harness desinstalado desaparece del menú pero se queda en la configuración, así que reinstalarlo recupera sus `args`. Gitbox nunca reescribe las entradas añadidas a mano.

### El gestor de herramientas de IA

**Preferencias → Herramientas → Herramientas de IA → Gestor** abre la lista de harnesses de IA de este ordenador como una página en lugar de Preferencias. **Preferencias**, arriba en la página, o Escape vuelve atrás. La página agrupa los harnesses en herramientas de línea de comandos y apps de escritorio, y marca cada uno como **Detectada**, **No instalada** o **Añadida por ti**. Para cada harness:

- Márcalo como predeterminado (el botón de harness de la fila), o elige **Sin predeterminada** para que el primer harness visible e instalado ocupe el botón.
- Ocúltalo de las filas y de los menús **Abrir con**, o muéstralo de nuevo. Un harness detectado se puede ocultar pero no borrar.
- Añade un harness con **+ Añadir herramienta**: un nombre, un comando o una ruta completa, y sus argumentos, uno por línea, para que un argumento con espacios quede entero. Edita o borra los harnesses que añadí.
- Haz clic en **Volver a detectar** para buscar harnesses al momento, sin esperar a la siguiente comprobación.

Cada cambio se guarda al momento, y los botones de las filas y los menús **Abrir con** lo usan enseguida. Un guardado conserva cualquier cambio que otra ventana haya hecho mientras tanto en las cuentas, las raíces de clonado u otras preferencias. La nueva detección conserva los indicadores de predeterminado y oculto y los harnesses añadidos.

Los harnesses de IA son de este ordenador. En la pestaña o la ventana de un host remoto, **Gestor** queda desactivado y lo explica: cámbialos desde la pestaña **Este ordenador**. Para dar a un harness su propia carpeta en cada cuenta, consulta [Carpetas de harness por cuenta](#carpetas-de-harness-por-cuenta).

### Apps de escritorio de IA

Gitbox también detecta las apps de escritorio de IA de su catálogo, como Claude Desktop y ChatGPT con Codex. Una app de escritorio se abre desde el botón de la fila, los menús **Abrir con** y el menú de la cuenta como un harness de línea de comandos, y puede ser la predeterminada. Nunca se ejecuta en un terminal. El catálogo da a cada app un modo de lanzamiento por sistema operativo:

- Carpeta: la app se abre en la carpeta del clon, del worktree o de la cuenta. ChatGPT en Windows funciona así.
- Abrir: la app se abre, o pasa al frente si ya estaba abierta, y un aviso breve dice que la carpeta no se ha pasado. Elijo la carpeta dentro de la app. Claude Desktop en todos los sistemas y ChatGPT en macOS funcionan así.

En Windows Gitbox inicia la app por su entrada de paquete con `explorer.exe`, en macOS con `open`, y en Linux con `gtk-launch`, o `gio launch` sobre el archivo `.desktop` detectado cuando falta `gtk-launch`. Un lanzamiento fallido muestra el aviso de error habitual. Las carpetas de harness por cuenta no se aplican a las apps de escritorio, y la comprobación de la CLI de GitHub no se ejecuta después del lanzamiento: la app conserva su propio entorno. Las apps de escritorio solo se ejecutan en este ordenador: la pestaña o la ventana de un host remoto no las lista.

### Carpetas de harness por cuenta

Claude Code, Codex, GitHub Copilot CLI y Mistral Vibe guardan su sesión, sus ajustes y su historial en una carpeta que una variable puede mover: `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `COPILOT_HOME` y `VIBE_HOME`. Para mantener una sesión por cuenta, abre **Editar cuenta → Carpetas de los harnesses de IA** y da a un harness una carpeta absoluta, como `/Users/me/.claude-work`. Cuando ese harness se abre desde los clones o la carpeta de la cuenta, Gitbox asigna la carpeta a la variable para ese harness. Sin carpeta, el harness arranca con el entorno sin cambios.

El editor rechaza una ruta relativa o un archivo. Una carpeta que todavía no existe se guarda y se señala en el editor y en la tarjeta de cuenta. El harness la recibe igualmente: algunos harnesses la crean y otros avisan. Un valor que no es absoluto, de una edición a mano, bloquea ese harness hasta que se corrige. En Windows, un shell Command Prompt dentro de una aplicación de terminal como Windows Terminal rechaza algunas carpetas. Eso incluye una carpeta con un carácter especial para él, como `%`, `&`, `(` o `;`, o con espacios dobles. Un perfil de PowerShell o de Git Bash la transmite. Las carpetas son rutas, nunca secretos, pertenecen a este ordenador y quedan fuera de las recetas de flota. La clave es [`harness_profiles`](config-reference.md#claves-de-cuenta).

## Cuenta de la CLI de GitHub

Un clon hace commit y push como su cuenta, pero la CLI de GitHub (`gh`) mantiene una cuenta activa por host para todas las carpetas. Después de que un perfil de terminal o un harness de IA se abra en un clon o una carpeta de una cuenta de GitHub, Gitbox lee la cuenta activa con `gh config get --host <host> user`. Cuando es otra cuenta, el lanzamiento se abre igualmente y un aviso en la barra de estado la nombra. **Ver detalle** muestra `gh auth switch --hostname <host> --user <username>` con **Copiar**, y el aviso sigue hasta que lo cierras. Gitbox nunca ejecuta ese comando ni ningún comando `gh auth`, y nunca lee ni guarda un token de `gh`. No aparece nada cuando falta `gh`, no tiene sesión para el host o ya actúa como la cuenta, con cualquier combinación de mayúsculas y minúsculas.

`GH_TOKEN` y `GITHUB_TOKEN` sustituyen la cuenta activa dentro de `gh`, y la comprobación no los ve, así que con cualquiera de ellos definido su aviso puede no coincidir con lo que hace `gh`.

La cuenta activa cambia a la vez para todos los terminales y sesiones de agente cada vez que uno de ellos ejecuta `gh auth switch`. Un agente que trabaja en un clon de otra cuenta puede hacer que el aviso vuelva así. Para actuar como una cuenta en un solo comando sin cambiar la activa, le paso a ese comando el token de la cuenta: `GH_TOKEN="$(gh auth token --hostname <host> --user <username>)" gh pr create`. El token vive solo en el entorno de ese comando, y la cuenta activa que lee el aviso sigue como estaba.

## Workspaces de VS Code y contenedores multi-repo

Un contenedor multi-repo es un clon que guarda otros clones en su árbol de trabajo, por ejemplo un proyecto cuyo archivo `.code-workspace` une varios clones. Gitbox nunca crea, edita ni borra archivos `.code-workspace`.

### Archivos de workspace

Un clon con un archivo `.code-workspace` en su raíz se convierte por sí mismo en contenedor, registrado en `repo.workspace`. Con dos o más archivos, la fila muestra **elegir workspace** hasta que se elige uno. **Elegir workspace…** en el menú ⋯ lo cambia, y Gitbox lo recuerda en `repo.workspace_preferred`. Gitbox olvida un archivo preferido después de que dos lecturas correctas no lo encuentren. Cuando no puede leer la raíz, conserva el último workspace conocido y atenúa el icono 📁. Pasa el ratón por encima para ver los detalles. La detección de workspaces se ejecuta al arrancar, al recibir el foco, después de **Fetch de todo** y cuando cambian las raíces. Un contenedor conserva su marca cuando su archivo desaparece.

En un contenedor con archivo de workspace, VS Code y sus forks abren el archivo `.code-workspace`. Esos forks son VS Code Insiders, VSCodium, Cursor y Windsurf. Los demás editores abren la carpeta.

### Clones dentro de un contenedor

Los clones dentro de un contenedor se muestran sangrados debajo de él. Gitbox busca hasta la profundidad de escaneo anidado por debajo del contenedor y por debajo de cada carpeta de workspace que contiene. Los clones anidados se unen a su propia cuenta en el sitio, con un `clone_folder` absoluto, y nunca se mueven.

Una carpeta de workspace dentro del contenedor que aún no está en el disco se muestra como una fila atenuada **sin clonar**. Un enlace que apunta fuera del contenedor muestra una fila atenuada **Fuera del contenedor**. **Buscar en disco** busca clones allí para adoptarlos uno a uno. Las carpetas de workspace fuera del contenedor se quedan bajo su propia cuenta. Gitbox lee hasta 1 MiB por archivo de workspace. Pasa el ratón por el icono del workspace cuando falla la lectura. El contenedor, los clones que lista su workspace y sus carpetas sin clonar muestran el nombre en azul.

### Contenedores sin archivo de workspace

El menú ⋯ tiene tres entradas en **Mantenimiento**. **Marcar como contenedor multi-repo** convierte cualquier clon en contenedor. **Desmarcar como contenedor multi-repo** lo deshace. **Volver a buscar clones anidados** busca de nuevo. Un contenedor con archivo de workspace no tiene la entrada **Desmarcar como contenedor multi-repo**. Los clones encontrados fuera de la estructura estándar `<root>/<account>/<org|user>/<repo>` se añaden donde están, con un `clone_folder` absoluto.

## Recetas de flota

Una receta de flota lleva cuentas y proyectos a otro ordenador. En la ventana principal, abre **Preferencias → Este ordenador → Configuración → Receta de flota → Exportar receta** y revisa el JSON antes de guardarlo. La receta incluye los servidores de los proveedores, los nombres de usuario, los tipos de credencial, los proyectos gestionados y las ranuras lógicas de raíz. Deja fuera las claves locales de cuenta, las identidades de autor de Git, las credenciales y las carpetas absolutas de los clones.

En el otro ordenador, configura las raíces de clonado y elige **Importar receta**. Asigna cada ranura a una raíz e introduce el nombre y el correo de autor de Git de cada cuenta nueva. Revisa la tabla y después elige **Aplicar receta**. Resuelve antes las colisiones. Gitbox solo añade entradas y conserva las existentes. Las recetas de versiones anteriores pueden incluir definiciones extra que Gitbox ignora. Después usa **Arreglar credencial** en cada cuenta nueva y descarga los proyectos.

## Actualizaciones y vuelta atrás

Gitbox busca actualizaciones al arrancar y cada seis horas. Cuando hay una versión más reciente, aparece una píldora ámbar junto al título. Haz clic en ella para instalarla en el sitio. Gitbox verifica la firma y el checksum de la release y rechaza una actualización que falle cualquiera de las dos comprobaciones ([Publicar releases](releasing.md) explica la firma). Sustituye lo que hay instalado junto a la app, el bundle `GitboxApp.app` completo en macOS, y reinicia. Si la versión nueva no puede arrancarse sola, la píldora ofrece **Salir**; arranca la app de nuevo. La ✕ oculta la píldora hasta el siguiente arranque.

Cuando el actualizador habla con GitHub, puede enviar un `GITHUB_TOKEN` del entorno. Lo envía solo por HTTPS a los hosts propios de GitHub, y lo descarta en cualquier redirección a otro sitio. La extracción rechaza rutas inseguras, enlaces, más de 2.000 entradas o más de 512 MiB.

En Windows, cuando la carpeta de instalación necesita derechos de administrador, Windows pide aprobación. Un asistente comprueba la firma, la etiqueta, el checksum y que la release es más reciente. Espera hasta 60 segundos a que Gitbox se cierre y después sustituye `GitboxApp.exe` y nada más.

La AppImage de Linux solo avisa: la píldora abre la página de la release, y la AppImage nueva sustituye a mano al archivo antiguo.

### Volver a la versión anterior

Gitbox conserva la versión anterior junto a la nueva. Cuando el primer arranque después de una actualización se corta, el siguiente arranque ofrece **Volver a la versión anterior** para restaurar la antigua. Cuando la nueva funciona, **Conservar esta versión** la mantiene. La copia de seguridad dura hasta siete días y se comprueba antes de restaurarla.

Si la app nueva no puede arrancar en Windows, recupérala a mano:

1. Cierra Gitbox.
2. Abre `GitboxApp.exe.update-state.json` en la carpeta de instalación y anota el nombre de la copia de seguridad de su campo `old`.
3. Aparta el `GitboxApp.exe` nuevo, si está, y renombra la copia de seguridad a `GitboxApp.exe`.
4. Antes de volver a actualizar, saca de la carpeta cualquier `GitboxApp.exe.new` y `GitboxApp.exe.update-state.json` que quede.

Conserva los archivos apartados hasta que la app arranque.

## Avisos de Git global

Gitbox comprueba la configuración global de Git al arrancar y muestra los problemas en la barra de estado.

- **Identidad global.** Un `user.name` o `user.email` global en `~/.gitconfig` puede anular la identidad que Gitbox fija en cada clon. **Quitar** los borra, o **✕** descarta el aviso.
- **Credential Manager.** Cuando una cuenta usa GCM, Gitbox comprueba los valores globales de `credential.helper` y `credential.credentialStore`. **Configurar** corrige ambos. [Credenciales](credentials.md) explica los valores de cada sistema operativo.
- **Gitignore global.** El aviso aparece cuando falta `~/.gitignore_global`, su bloque recomendado está anticuado, sus patrones gestionados se repiten fuera del bloque o `core.excludesfile` no está definido. **Instalar** escribe un bloque de patrones de basura del sistema operativo (`.DS_Store`, `Thumbs.db`, `*~` y más) y de los archivos solo locales de los harnesses de IA entre marcadores de Gitbox, apunta `core.excludesfile` al archivo y guarda una copia con fecha `.bak-YYYYMMDD-HHMMSS`, conservando las tres últimas. Las líneas y las negaciones `!` fuera del bloque se mantienen, y las copias de patrones gestionados fuera de él se eliminan. **Gitignore global** en Preferencias solo activa o desactiva la comprobación al arrancar (`global.check_global_gitignore`); **Instalar** funciona siempre.

  Los patrones de los harnesses son `**/.claude/settings.local.json`, `CLAUDE.local.md` y `**/.claude/worktrees/` para Claude Code, `.aider.chat.history.md`, `.aider.input.history` y `.aider.tags.cache.v*/` para Aider, y `**/.factory/settings.local.json` para Droid. Los archivos compartidos de los harnesses, como `.claude/settings.json` o `AGENTS.md`, no se ignoran. Un bloque instalado antes de estos patrones aparece como anticuado hasta que **Instalar** se ejecuta de nuevo.

## Recuperar la configuración

Antes de cada guardado relevante, Gitbox escribe una copia con fecha, como `gitbox-20260401-143025.json`, junto a `gitbox.json` y conserva las 10 más recientes.

Cuando no se puede cargar `gitbox.json`, Gitbox abre **No se ha podido cargar el archivo de configuración** en lugar del panel principal:

- **Restaurar** junto a una copia de seguridad recupera esa copia. Antes, el archivo roto se convierte en otra copia de seguridad, así que no se pierde nada.
- **Reparar en el sitio** vuelve a cargar el archivo y lo guarda en el formato actual, conservando una copia de seguridad con fecha. No puede arreglar lo que una recarga no puede leer.
- **Empezar de cero (configuración nueva)** inicia la configuración inicial con una configuración nueva. Su primer guardado hace una copia de seguridad del archivo roto, así que aún se puede recuperar a mano.
- **Salir** cierra la app sin cambiar nada.

La [Referencia de configuración](config-reference.md) cubre las versiones, la migración y las reglas de las copias de seguridad.
