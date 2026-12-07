# Modo remoto

> Para quien gestiona los clones de otro ordenador por SSH: cómo conectar, qué se ejecuta dónde, qué instala Gitbox en el host y cómo leer una conexión fallida.

El modo remoto gestiona los clones de otro ordenador, como un servidor sin interfaz gráfica, desde GitboxApp en este ordenador. En la primera conexión, GitboxApp instala por sí sola un `gitbox-server` compatible en el host: sin root, sin internet en el host y sin ningún puerto a la escucha. Los hosts deben ejecutar Linux (amd64 o arm64) o macOS en Apple silicon. Los hosts Windows no están soportados.

![GitboxApp ejecuta el ssh del sistema hacia el host, donde gitbox-server se une a un daemon que ejecuta git y llama al proveedor; VS Code Remote-SSH y los terminales ssh -t abren carpetas del host desde este ordenador. La primera conexión instala gitbox-server tras comprobar su SHA-256; cada conexión solo lo arranca cuando su hash coincide. Desinstalar borra solo lo que Gitbox instaló.](../diagrams/remote-connection.png)

## Antes de conectar: un alias que no pide nada

El modo remoto ejecuta el `ssh` del sistema con la configuración, el `known_hosts`, el `ProxyJump` y el agente del propio usuario, y nunca añade `StrictHostKeyChecking`, `UserKnownHostsFile` ni `-F`. Gitbox solo guarda el alias `Host` o el nombre del host, opcionalmente como `user@host`.

```text
Host my-server
  HostName my-server.example.org
  User alex
```

`ssh` se ejecuta con `BatchMode=yes` y nunca responde a una pregunta, así que `ssh my-server` debe iniciar sesión sin preguntar nada:

- La clave está en un agente o no tiene frase de contraseña. Si no, el inicio de sesión falla con `ssh_auth`.
- La clave del host ya está en `known_hosts`, también para cada salto de `ProxyJump`. Si no, falla con `ssh_hostkey`: ejecuta `ssh my-server` una vez en un terminal y acepta la clave.
- Un agente que pide aprobación, como 1Password, muestra la petición en su icono de la barra de menús o de la bandeja; a los 3 segundos la ventana señala allí. Una petición sin responder falla con `ssh_agent` al cabo de un minuto, más o menos, y un inicio de sesión que sigue esperando a los 75 segundos se detiene con `ssh_login`.

## Gestionar equipos remotos

Elige **Gestionar equipos remotos…** en el menú **+** que sigue a las pestañas, o en el selector de host junto al título. La página **Equipos remotos** se abre bajo **Este ordenador** en la ventana principal, también cuando se elige desde una sesión remota o una ventana remota independiente. **Volver** o **Esc** regresan al panel principal. `GitboxApp --remotes-window` abre la misma página al arrancar. Las preferencias no guardan ninguna lista de hosts; su sección **Equipo {host}** pertenece al host que está en pantalla. En la pestaña de un host, la cabecera de las preferencias toma el color de las ventanas remotas y su título dice **Preferencias de {host}**, así nunca las confundo con las de este ordenador.

![La página Equipos remotos anotada: añadir un host con autocompletado del alias y carpeta del servidor, la lista de hosts y sus detalles, Conectar, Editor, Color de las ventanas remotas y el menú contextual con Desinstalar el servidor de gitbox… y Quitar de esta lista.](../../assets/es/annotated-remote.png)

### Añadir un host

Escribe un alias, o elige una línea sugerida de la configuración SSH, y pulsa **Añadir**. La lista contiene las entradas `Host` de `~/.ssh/config` y sus includes, sin los patrones ni los hosts ya añadidos; al escribir se completa en línea, y **Tab** o **→** aceptan. Rellena **Carpeta del servidor** solo cuando el home del host no permite ejecutar programas (consulta [Qué se instala en el host](#qué-se-instala-en-el-host)). Gitbox solo lee la configuración SSH y comprueba el alias con `ssh -G`, que no detecta un host desconocido. El host va a la lista `remotes` del `gitbox.json` de este ordenador.

### Acciones del host

Al seleccionar un host se muestran su sistema, la versión del servidor de Gitbox y la última conexión.

- **Conectar** abre la sesión del host; **Ir a la sesión** la muestra cuando ya está abierta.
- **Registro de conexión** trae al frente el host abierto con su registro.
- **Editor** elige el editor para este host (consulta [Editores](#editores)).
- El clic derecho, la tecla de menú o **Shift+F10** abren el menú contextual: **Conectar** o **Ir a la sesión**, **Registro de conexión**, **Desinstalar el servidor de gitbox…** y **Quitar de esta lista**. **⌘-clic** (**Ctrl-clic** en Windows y Linux) y **Shift-clic** seleccionan varios hosts, y entonces el menú actúa sobre todos ellos.

### Color de las ventanas remotas

**Color de las ventanas remotas** tiñe la barra lateral, la franja sobre el contenido, la pestaña seleccionada, la insignia del alias y la cabecera de las preferencias de cada sesión remota. Elige azul (el valor por defecto), verde azulado, violeta, ámbar, rosa o verde, o **Volver al azul**. Las sesiones abiertas cambian en menos de un segundo, sin reconectar. El color se queda en este ordenador como `remote_tint`.

## Conectar

**Conectar** abre el host como una sesión de la ventana principal. El menú **+** también conecta: su campo busca entre los hosts guardados o acepta un alias, un nombre de host o `user@host`, y **Conectar a {host}** lo guarda tal como se escribió. Un valor que empieza por `-` o que contiene dos `@` pide en su lugar una entrada `Host`. **Conectar a un equipo SSH…** lista las entradas `Host` que aún no se han añadido.

`GitboxApp --remote <alias>` abre una ventana independiente titulada `gitbox · <alias>`. Un host está abierto en un solo sitio a la vez: elegir un host que tiene otra ventana trae esa ventana al frente.

La sesión muestra **Conectando con {alias}…**, y la primera vez **Instalando gitbox en {alias}…**, con **Desconectar** y **Ver registro**.

## Pestañas y la píldora de sesión

**Preferencias → General → Apariencia → Sesiones** elige **Pestañas** (el valor por defecto) o **Píldora**, y se aplica al momento sin recargar.

- **Pestañas**: **Este ordenador** va primero, una pestaña por host después y el **+** al final. Cada pestaña muestra cuántos clones requieren atención. ⌘1 a ⌘8 (Ctrl en los demás sistemas) eligen una pestaña, ⌘9 la última, ⌘T abre el menú **+** y ⌘W desconecta el host que está en pantalla. Las flechas, **Inicio** y **Fin** se mueven entre pestañas; arrastrar o **Shift+←**/**Shift+→** reordena los hosts. Los atajos no hacen nada en un campo de texto ni en un diálogo. La ✕ de la pestaña de un host lo desconecta.
- **Píldora**: el selector junto al título nombra la sesión que está en pantalla y cuenta las demás, como **+2**. Su menú marca las sesiones como **En pantalla**, **Sin abrir** o **Cerrada, aún conectada**. **Cerrar esta sesión** vuelve a **Este ordenador** y mantiene el host conectado durante 10 minutos, así que elegirlo de nuevo lo recupera tal como estaba.
- **Ambos**: cada sesión mantiene sus propios diálogos y estado, y las ocultas siguen comprobando. Una ventana admite ocho sesiones; en el límite, termina la sesión cerrada pero conectada más antigua, o Gitbox pide cerrar una.
- **Tras reiniciar**: la ventana principal vuelve a abrir los hosts que tenía abiertos al salir la última vez, en el mismo orden; las sesiones cerradas siguen cerradas. **Este ordenador** se muestra al momento mientras los hosts conectan en segundo plano, primero el que estaba en pantalla. Cuando ese host conecta, la ventana cambia a él, salvo que se haya elegido otra pestaña entretanto. Si falla, la ventana se queda en **Este ordenador** y la pestaña del host muestra el fallo. Un host que se quitó de la lista, o que está abierto en una ventana propia, se omite. Una ventana `--remote` ni guarda ni vuelve a abrir hosts.

## Qué puede hacer una ventana remota

Una sesión remota es la ventana completa, alimentada por el host. Un host sin `gitbox.json` abre la configuración inicial como **Configura gitbox en {host}**; no se escribe nada allí hasta que se elige una carpeta, así que desconectar antes deja el host sin cambios. Su paso de cuenta conecta solo con un token (**Continuar con un token**), porque el inicio de sesión en el navegador no puede guardar contraseñas en un host remoto.

Casi todo el trabajo se ejecuta en el host. Eso incluye el estado y su lista de worktrees enlazados, **Fetch de todo**, **Fetch**, las comprobaciones periódicas, los detalles y las insignias de pull requests. También incluye **Buscar proyectos**, las comprobaciones de credenciales, **Comprobación del sistema**, clonar, pull, eliminar un clon y crear un repositorio. El barrido, la reconciliación y la adopción también se ejecutan allí. Igual que cada cambio en el `gitbox.json` del host: cuentas, raíces, profundidad de escaneo, clones ignorados, ajustes del host, sus arreglos de configuración de Git, la reparación y la restauración de copias de seguridad. Las credenciales Token y SSH se configuran allí, y GCM se rechaza (consulta [Hosts remotos](credentials.md#hosts-remotos)). Los textos nombran el host, como **Eliminar carpeta del clon en {host}…**. Un lanzamiento desde la fila de un worktree enlazado se abre en la carpeta de ese worktree en el host.

Algunas cosas quedan desactivadas. El arranque automático dice _No disponible en una ventana remota_. **Mostrar en Finder** o **Mostrar en el Explorador**, la carpeta de la cuenta y **Abrir en editor** de la configuración dicen _No disponible para hosts remotos_. El idioma, el tema, la barra lateral y el tamaño de la ventana siguen siendo preferencias de este ordenador, compartidas por todas sus ventanas.

### Escribir una carpeta del host

La configuración inicial y **Raíces de clonado** muestran un campo de texto en lugar de un diálogo de carpetas. Escribe una ruta del host como `~/git`; 300 ms después el host dice a qué se resuelve, que se creará o que no se puede usar. El host rechaza con `remote_path_invalid` todo lo que no sea absoluto tras `~` o contenga caracteres de control.

### Cuando otra ventana guardó antes

Varias ventanas, y una GitboxApp en el host, pueden guardar el `gitbox.json` del host. Un guardado nunca sobrescribe un cambio más reciente: falla con _La configuración cambió en disco. Tu último cambio no se guardó. Inténtalo de nuevo._ y muestra el archivo tal como está. El archivo se sustituye en un solo paso, nunca queda a medio escribir. Un cambio repetido tras una caída se aplica una vez, o falla con _Eso ya existe_ o _Eso ya no existe_.

### En qué confía la ventana

Todo lo que envía el host se considera no confiable. Los enlaces `https` se abren en el navegador de este ordenador, los enlaces `http` después de un diálogo que muestra la dirección completa, y los demás esquemas se rechazan. Los nombres y las rutas se muestran como texto y nunca se ejecutan. Una ventana acepta como mucho 10.000 repositorios y 1.000 cuentas; una **!** roja en el selector marca una lista recortada, que el registro nombra.

## Reconectar

Un `ssh` muerto, una tapa cerrada o tres latidos perdidos con 10 segundos de separación tiran el enlace. La ventana conserva su último estado, atenuado e inactivo, y vuelve a intentarlo tras 2, 5 y 10 segundos. Una conexión nueva debe llegar a la misma build del servidor. Cuando el daemon del host conservó todos los eventos perdidos, la ventana mantiene sus filas y el trabajo en curso; si no, lo recarga todo. En ambos casos la barra de estado dice que Gitbox está leyendo los clones, y las acciones vuelven cuando eso termina. Cuando fallan todos los intentos, la barra de estado ofrece **Conectar**, y mientras tanto no se ejecuta ninguna comprobación en segundo plano.

### Cuando la conexión cae durante una acción larga

Clonar, pull y **Fetch de todo** se ejecutan en el daemon del host. Cerrar la ventana, **Desconectar** o una caída solo desacoplan la ventana: el trabajo sigue. Tras reconectar, la ventana recibe lo que terminó mientras tanto. Una petición que seguía en curso se vuelve a pedir por su id, así que el host responde con el primer resultado en lugar de ejecutarla dos veces. Un **Fetch de todo** interrumpido informa en la barra de estado.

Sin el daemon, una caída detiene el trabajo. Un clone detenido puede dejar su carpeta; la siguiente reconciliación informa de ella y Gitbox nunca la borra. Un pull detenido deja el clon como estaba o avanzado en fast-forward.

## Abrir las carpetas del host

Los editores, terminales y AI harnesses de este ordenador abren carpetas del host como lo hace VS Code Remote-SSH. La carpeta debe ser absoluta, de 4.096 bytes como mucho, sin NUL, CR ni LF, o la acción falla con `not_available_remote_path`. El alias siempre sale de la lista de este ordenador.

### Editores

VS Code y VS Code Insiders abren carpetas del host y archivos de workspace con `code --remote ssh-remote+<alias> <folder>`, mediante la extensión Remote-SSH. Los demás editores aparecen atenuados con _Este editor no puede abrir carpetas en hosts remotos_. Con un editor elegido para el host en lugar de **Automático**, los demás también se atenúan, y la elección se guarda como `editor` en la entrada del host. Una elección no instalada se muestra como no instalada. En Windows, `code` es un archivo por lotes, así que falla una carpeta con `%`, `!`, `^`, `&`, `|`, `<`, `>` o `"`.

### Terminales

Los perfiles son de este ordenador: la pestaña o la ventana de un host deja desactivado **Preferencias → Herramientas → Terminales → Gestor**, y la pestaña **Este ordenador** los edita. Un perfil de terminal abre un terminal local que ejecuta:

```text
ssh -t -- my-server 'cd -- '\''/srv/my repo'\'' && exec "$SHELL" -l'
```

El `cd` va entrecomillado para la shell de inicio de sesión del host, fish incluida. En un host sin locale UTF-8, fish muestra deformadas las letras no ASCII del nombre de la carpeta en su prompt y en `pwd`, pero el terminal está en la carpeta correcta. Gitbox no añade ninguna opción a `ssh`, así que una petición de frase de contraseña o de clave del host aparece en el terminal. En macOS, Terminal e iTerm lo ejecutan mediante la shell de inicio de sesión, y se rechaza un perfil que no puede ejecutar un comando, como `open -a Warp`. En Linux el terminal ejecuta `ssh` directamente. En Windows, WezTerm o Alacritty con los argumentos por defecto ejecutan `ssh` directamente; cualquier otro perfil, Windows Terminal incluido, inicia `ssh.exe` en una consola nueva.

### AI harnesses

Un harness detectado en el host se ejecuta allí, en la carpeta, en un terminal del perfil por defecto. Solo se ejecutan los harnesses del catálogo, sin argumentos; cualquier otra cosa falla con `harness_not_allowed`.

Una [carpeta de harness](customizing.md#carpetas-de-harness-por-cuenta) sale de la cuenta en el `gitbox.json` del host y debe ser una carpeta absoluta del host. El nombre de la variable sale del catálogo de este ordenador, nunca del host.

Las [apps de escritorio de IA](customizing.md#apps-de-escritorio-de-ia) solo se ejecutan en este ordenador. Una ventana remota no lista ninguna, ni las del host ni las de este ordenador, y una llamada que intenta iniciar una falla con `not_available_remote`.

## Qué se instala en el host

Todo vive en la raíz del servidor: el `server_dir` del host, o `~/.gitbox-server`.

```text
<root>/<build>/gitbox-server       el servidor, modo 0700
<root>/<build>/in-use.<client id>  uno por sesión conectada
<root>/<build>/state/              socket, pid, cerrojo y registro de eventos del daemon (0700)
<root>/<build>/daemon.fallback     por qué la última sesión se ejecutó sin el daemon
<root>/.gc.lock/                   cerrojo de la recolección de basura
<root>/logs/<build>.log[.1..3]     registro del servidor, rotado a 1 MiB
```

`<build>` es la versión, el commit y el hash fijado. Las carpetas son `0700`; nada va a `/tmp`. Un `server_dir` que sea el home o la carpeta raíz falla con `server_dir_unsafe`.

La instalación necesita el doble del tamaño del servidor libre, comprueba el SHA-256 de lo subido antes de ejecutarlo y hace una ejecución de prueba. En un home montado con `noexec`, la prueba falla: pon en **Carpeta del servidor** una carpeta que permita ejecutar programas. Cada arranque vuelve a comprobar el hash. Un archivo con el hash incorrecto nunca se ejecuta; **Reinstalar servidor** borra esa build y la instala de nuevo. Las builds antiguas, las subidas obsoletas y sus registros se limpian solos.

### El daemon

Un daemon por usuario y build mantiene el trabajo en marcha entre conexiones. Ejecuta el fetch de todo y los refrescos de pull requests al intervalo de la última ventana, sin tocar ningún working tree. Conserva los resultados durante 10 minutos y sus últimos 1.000 eventos, nunca un token. Su socket es `0600`, comprueba el id de usuario de cada par y no abre ningún puerto TCP. Termina tras 24 horas sin ventanas y sin nada en marcha. Para detenerlo a mano:

```bash
kill $(cat ~/.gitbox-server/<build>/state/daemon.pid)
```

En un host Linux con `KillUserProcesses=yes`, cerrar la sesión lo termina; `loginctl enable-linger` lo mantiene. Cuando no puede arrancar, la sesión se ejecuta sin él. El registro dice entonces _the host serves this session without the daemon (…): work stops if the link drops_ y **Diagnosticar** muestra el motivo.

### Desinstalar

**Desinstalar el servidor de gitbox…** detiene los daemons y borra solo lo que Gitbox puso en la raíz del servidor, y pregunta de nuevo cuando otra sesión aún lo usa. Los repositorios y el `gitbox.json` del host se quedan, y el host muestra **No instalado** hasta la siguiente conexión. Con varios hosts seleccionados, va uno a uno; un inicio de sesión que sigue esperando a los 75 segundos hace fallar ese host y pasa al siguiente. **Quitar de esta lista** olvida el host, su editor y su carpeta del servidor en este ordenador, mantiene las sesiones abiertas y no cambia nada en el host.

## Leer el registro de conexión

**Ver registro** abre las últimas 2.000 líneas: pasos con códigos de salida y duraciones, decisiones de instalación, el stderr de `ssh` y del servidor, y el estado del daemon. **Copiar registro** lo copia. **Diagnosticar** comprueba el host: la build del servidor, la versión de git, la ruta de la configuración y si esa carpeta permite escribir y ejecutar programas. También comprueba las credenciales, si cada raíz de clonado se puede leer y por qué no, y el daemon. Las líneas se depuran: ningún token ni contraseña.

## Códigos de error

La ventana muestra una frase; el registro muestra el código.

| Código | Significado y solución |
| --- | --- |
| `ssh_missing` | Aquí no hay `ssh`. Instala OpenSSH. |
| `ssh_auth` | El inicio de sesión necesitó una pregunta. Carga la clave en un agente o quítale la frase de contraseña. |
| `ssh_agent` | El agente no firmó, a menudo por una petición de 1Password sin aprobar. Reintenta y aprueba a tiempo. |
| `ssh_login` | No hubo inicio de sesión en 75 segundos. Aprueba la petición del agente y reintenta. |
| `ssh_hostkey` | Clave del host desconocida o cambiada. Ejecuta `ssh <alias>` una vez en un terminal. |
| `ssh_config` | `ssh` no puede leer la configuración del alias. Arréglala. |
| `ssh_failed`, `ssh_timeout` | Otro fallo de `ssh`, como un host desconocido o sin respuesta. Consulta el registro. |
| `banner_overflow` | La shell de inicio de sesión imprimió más de 1 MiB. Silencia sus archivos de arranque para las sesiones no interactivas. |
| `unsupported_os` | No es Linux ni macOS. Los hosts Windows no están soportados. |
| `unsupported_arch` | No es amd64 ni arm64. |
| `unsupported_intel_mac` | Un Mac Intel. Solo funciona Apple silicon. |
| `server_target_missing`, `server_build_mismatch`, `unstamped_build` | Esta GitboxApp no tiene un servidor compatible. Usa una build de release. |
| `hash_mismatch` | El servidor instalado no coincide y no se ejecutó. Usa **Reinstalar servidor**. |
| `version_mismatch` | Respondió otra build del servidor. Conecta de nuevo. |
| `disk_full` | Hay libre menos del doble del tamaño del servidor. |
| `no_hash_tool` | Al host le faltan `shasum`, `sha256sum` y `openssl`. |
| `noexec` | No se pueden ejecutar programas en la carpeta del servidor. Configura **Carpeta del servidor**. |
| `server_dir_unsafe` | La carpeta del servidor es el home o la raíz. Elige una propia. |
| `server_crashed` | El servidor se detuvo. El registro muestra sus últimas líneas. |
| `not_connected` | La sesión no está conectada. |
| `not_implemented_remote`, `read_only` | La acción no tiene lado remoto. |
| `not_available_remote` | No hay equivalente remoto, como el gestor de archivos. |
| `not_available_remote_path` | La carpeta no es válida o no es seguro pasarla. |
| `remote_path_invalid` | No es una ruta absoluta del host, o contiene un carácter de control. |
| `remote_editor_unsupported` | Este editor no puede abrir carpetas del host. |
| `remote_editor_not_chosen` | No es el editor elegido para este host. |
| `harness_not_allowed` | No es un harness del catálogo, o lleva argumentos. |
| `gcm_unsupported_remote` | GCM no funciona en los hosts. Usa un [token](credentials.md#hosts-remotos). |
| `unknown_alias` | Ningún host guardado tiene ese nombre. |
| `window_closed` | La acción necesita el host abierto. Ábrelo primero. |
| `tint_unsupported` | No es uno de los seis colores remotos. |

## Hosts macOS

- **Remote Login**: actívalo en **System Settings → General → Sharing → Remote Login**; una lista restringida admite al grupo `com.apple.access_ssh`.
- **Silencia `~/.zshenv`**: zsh lee ese archivo, no `~/.zshrc`, para los comandos SSH, y su salida cuenta como banner (`banner_overflow`).
- **Git**: el servidor prefiere el git de Homebrew (`/opt/homebrew/bin/git`) al de Apple; **Diagnosticar** muestra cuál respondió.
- **Credenciales**: el llavero de inicio de sesión sigue bloqueado por SSH, así que GCM se rechaza. Las cuentas Token y SSH funcionan.
- **Carpetas protegidas**: macOS mantiene las sesiones SSH fuera de `~/Documents`, `~/Desktop`, `~/Downloads` e iCloud Drive, así que una raíz de clonado allí falla con `Operation not permitted`. Mueve la raíz, por ejemplo a `~/git`. Dar Full Disk Access a `/usr/libexec/sshd-keygen-wrapper` también funciona, pero abre esas carpetas a todos los inicios de sesión SSH.
- **Sin aviso de Gatekeeper**: el servidor llega por SSH sin cuarentena, con la firma ad hoc que necesita Apple silicon.

## Conexiones SSH en cada sistema operativo cliente

En macOS y Linux, GitboxApp reutiliza una conexión SSH para sus comandos. Usa el control master propio del usuario para el alias, o uno suyo, con el socket en la carpeta de configuración de Gitbox, mantenido 10 minutos. Así una reconexión no necesita una firma nueva, y un agente que pide aprobación pregunta una sola vez. Tras un enlace perdido, GitboxApp termina su propio control master antes de conectar de nuevo, así que el intento abre una conexión nueva en vez de esperar a la perdida. Esa reconexión inicia sesión otra vez, y un agente que pide aprobación puede preguntar una vez más. GitboxApp nunca termina el control master propio del usuario. OpenSSH de Windows no tiene control master, así que cada comando inicia sesión: dos por conexión, y unos pocos más durante una instalación.
