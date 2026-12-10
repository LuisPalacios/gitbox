# Arquitectura

> Para colaboradores: cómo está montado GitboxApp, qué paquete es responsable de qué y las reglas que mantienen el estado coherente y los secretos fuera de la vista.

## Visión general

<p align="center">
  <img src="../diagrams/architecture-overview.png" alt="Topología de Gitbox. En este ordenador, la ventana Svelte habla mediante bindings y eventos de Wails con el App de cmd/gui, cuyo gestor de sesiones da un backend a cada sesión. El backend local llama a pkg/ops y a los paquetes de pkg/, que usan gitbox.json, los ficheros de credenciales, las API de los proveedores y los git y ssh del sistema. Un backend remoto ejecuta ssh hacia un host, donde un proxy gitbox-server con hash verificado retransmite por un socket privado al daemon gitbox-server, que ejecuta el mismo backend en el host. La ventana, el actualizador y los lanzadores se quedan en local." width="800" />
</p>

Gitbox es un monorepo de Go que construye un único binario de escritorio, `GitboxApp`, sobre una biblioteca compartida en `pkg/`. La ventana es una app Wails v2 con un frontend Svelte. `cmd/gui/` contiene la parte Go: bindings, sesiones, bloqueos, planificación y eventos. Los flujos que tocan varios paquetes viven en `pkg/ops`; la configuración, las credenciales, los proveedores, git y el estado viven en los demás paquetes de `pkg/`.

El mismo paquete `cmd/gui`, compilado con la etiqueta `gitboxserver`, se convierte en `gitbox-server`. El modo remoto instala ese servidor en otro host por SSH y lo maneja desde la ventana local, de modo que los clones de un host se gestionan con las credenciales y la configuración del propio host. `GitboxApp` lleva dentro los binarios del servidor, así que no se descarga nada.

La app ejecuta solo herramientas que ya están en la máquina: `git`, Git Credential Manager, `ssh`, `ssh-keygen`, `ssh-add`, editores, terminales y WSL en Windows. Gitbox gestiona identidades, credenciales y clones; el [README](../../readme.md) define el alcance del producto.

## Conceptos básicos

### Cuentas, fuentes y repositorios

<p align="center">
  <img src="../diagrams/config-model.png" alt="Modelo de configuración, versión 6. La configuración contiene Global (raíces, valores por defecto de credenciales, preferencias del cliente), Accounts (quién: proveedor, URL, usuario, identidad, tipo de credencial) y Sources (qué: cuenta, carpeta, raíz). Cada fuente contiene repositorios con clave org/repo que heredan la identidad y el tipo de credencial. La ruta del clon es raíz / carpeta de la fuente / carpeta de la organización / carpeta del clon." width="800" />
</p>

Una cuenta es una identidad en un servidor. Una fuente es lo que clono de una cuenta, y una cuenta puede alimentar varias fuentes, por ejemplo dos organizaciones bajo un mismo login. Los repositorios usan claves `org/repo`, y la clave se convierte en la estructura de carpetas bajo una raíz de clones. [config-reference.md](config-reference.md) describe cada clave, las reglas de carpetas, la migración y las copias de seguridad.

### Modelo de credenciales

Cada tipo de credencial se basta por sí solo para su cuenta, y cada clon lleva su propia configuración de credenciales en `.git/config`. Una línea vacía `credential.helper =` anula los helpers global y de sistema, y a continuación va el helper del tipo. Un clon nunca depende de `~/.gitconfig` para autenticarse.

- **Token** guarda el token de acceso personal en un fichero por cuenta, `~/.config/gitbox/credentials/<key>`, en formato git-credential-store. Gitbox lo lee para las llamadas a la API, y cada clon apunta `credential.helper = store --file <path>` a él.
- **GCM** establece `credential.helper = manager` con `username` y `provider` por host, además de `credential.credentialStore`. GCM guarda el secreto en el almacén de credenciales del sistema operativo.
- **SSH** solo anula los helpers y encamina el clon a través de una entrada `Host gitbox-<key>` en `~/.ssh/config`. El descubrimiento puede usar un token opcional guardado en el mismo tipo de fichero que el de una cuenta de token.

Un cambio de credencial sigue un orden fijo: verificar la nueva credencial, guardar la cuenta, reparar cada clon y después retirar lo que dejó el tipo anterior. Un renombrado prepara copias de las credenciales y después renombra la carpeta de la cuenta, antes de cambiar las referencias; un pase de reconcile vuelve a enlazar los clones cuya carpeta se movió antes de guardar. Ordenar mueve del mismo modo a la carpeta de su cuenta un clon adoptado desde otro sitio: primero la carpeta, después la configuración. La cuenta registra una `credential_transition` pendiente, solo con identificadores, para que una reparación o limpieza interrumpida se reanude. [credentials.md](credentials.md) explica la parte del usuario y la tabla de limpieza.

### Estado deseado y reconciliación

`gitbox.json` es el estado deseado: las cuentas, fuentes y repositorios que deben existir, y las raíces de clones donde viven. El descubrimiento pregunta a un proveedor qué repositorios existen y añade los que el usuario elige. Solo añade, bajo demanda, y nunca elimina.

La reconciliación es su contrapartida en disco. `pkg/reconcile` vuelve a leer qué clones existen bajo las raíces, adopta en su sitio los que reconoce, vuelve a enlazar los que se han movido y deja el resto en **Clones sin ubicar**. Conserva los ficheros del árbol de trabajo y conserva los repositorios cuyos clones faltan. Las rutas de los clones se comparan con las reglas de mayúsculas y minúsculas de cada sistema de ficheros (`pkg/pathkey`), así que Gitbox rechaza un destino que colisiona antes de colocar, adoptar o volver a enlazar un clon.

## Mapa de paquetes

| Paquete | Responsable de |
| --- | --- |
| `cmd/gui` | La app: bindings, sesiones, preferencias, planificación, planificador de fetch, eventos, frontera de errores; con `-tags gitboxserver`, el servidor. |
| `cmd/gui/frontend` | La ventana Svelte (consulta [Frontend](#frontend)). |
| `cmd/gui/serverbin` | Los binarios comprimidos de `gitbox-server` que lleva una compilación `serverbin`, cada uno fijado por SHA-256. Su comando `gen` se ejecuta después de `scripts/build-server.sh`. |
| `pkg/ops` | Operaciones de varios paquetes: alta, renombrado, borrado y descarte de cuentas; cambio y borrado de credenciales; configuración SSH; planificación de clones (`PlanClone`, luego `ClonePlan.Run`); descubrimiento; creación de repositorios; reconfiguración de clones. |
| `pkg/config` | El fichero v6: tipos, migración, validación, guardado seguro, copias de seguridad, protección entre procesos, preferencias del cliente, rutas de clones, claves desconocidas. |
| `pkg/credential` | Ficheros de token, auditoría de permisos, resolución de tokens de API, claves SSH y entradas de configuración, informe del agente, configuración de credenciales por repositorio, comprobación del helper global de GCM. |
| `pkg/provider` | Clientes de las API de los proveedores: listados, autenticación y caducidad de tokens, creación de repositorios, organizaciones, cabezas de rama, pull requests. |
| `pkg/git` | Todo proceso git: ejecutor, errores tipados, cancelación, lecturas de estado, el grafo del historial, commit y push en el camino feliz, cabezas remotas, reutilización de conexiones SSH. |
| `pkg/status` | Estados de los clones y su prioridad, detección de raíces sin conexión, anidamiento de clones dentro de contenedores, worktrees enlazados de cada clon. |
| `pkg/freshness` | Política pura de fetch: qué clones necesitan un fetch y por qué. `pkg/freshness/probe` recoge los datos. |
| `pkg/heal` | Reparación idempotente y prueba del `.git/config` de un clon, y la comprobación de configuración insegura. |
| `pkg/identity` | `user.name` y `user.email` por repositorio, y la comprobación de la identidad global. |
| `pkg/adopt` | Búsqueda de clones sin seguimiento bajo las raíces y su puntuación frente a las cuentas. |
| `pkg/reconcile` | El plan de reconciliación del disco: volver a enlazar, adoptar o dejar sin ubicar. |
| `pkg/workspace` | Ficheros `.code-workspace` de VS Code de los clones contenedores. Nunca los crea ni los edita. |
| `pkg/recipe` | Recetas portables de la flota: exportación, plan de importación y aplicación. |
| `pkg/gitignore` | El bloque gestionado en el gitignore global. |
| `pkg/doctor` | Detección de herramientas externas, pistas de instalación y comprobaciones previas por tipo de credencial. |
| `pkg/diag` | El paquete de diagnóstico anonimizado y su redacción que falla cerrada. |
| `pkg/update` | Comprobación de releases, verificación de firma y checksums, instalación, vuelta atrás y relanzamiento. |
| `pkg/terminals` | Catálogo de terminales y shells por sistema operativo, detección, perfiles, emparejamiento de perfiles de Windows Terminal y WezTerm. |
| `pkg/launch` | Plantillas de argumentos para lanzar un perfil y envolver un harness de IA en un shell. |
| `pkg/harness` | El catálogo integrado de harnesses de IA que guía la detección de herramientas de línea de comandos y de apps de escritorio de IA, y las carpetas de harness por cuenta. |
| `pkg/i18n` | Normaliza los códigos de idioma a `en` o `es`. |
| `pkg/pathkey` | Comparación de rutas con las reglas de mayúsculas y minúsculas de cada sistema de ficheros, conservando la grafía guardada. |
| `pkg/usererr` | `UserError`, la única forma de error que puede salir del proceso. |
| `pkg/rpc` | El protocolo entre ventana y servidor: framing, cliente, servidor, repetición, diario de eventos. |
| `pkg/remote` | Ejecución de `ssh`, sondeo del host, instalación y verificación, daemon, recolección de basura, desinstalación. |
| `internal/secretcheck` | Comprobación solo para tests que señala los campos exportados que parecen secretos. |
| `test/sshd` | El contenedor SSH para los tests de integración del modo remoto. |
| `test/fakeforge` | Una API de Gitea falsa y un servidor git smart HTTP para el canario del token por SSH. |
| `test/fleetbench` | Un benchmark del coste del refresco y de **Fetch de todo** sobre una flota de prueba. |

Tres reglas de capas se cumplen en todo el mapa. `pkg/ops` nunca toma un bloqueo ni llama a `config.Save`; un cambio de credencial o un renombrado se persiste mediante un callback de commit que aporta quien lo llama, y `TestLayeringNoSaveInPkg` falla cuando un paquete fuera de `pkg/config` guarda. Todo proceso git arranca mediante `git.Run`. Todo `exec.Command` de `cmd/gui` llama a `git.HideWindow`, así que en Windows no parpadea ninguna consola.

El ejecutor de git pide a git un comportamiento en inglés y no interactivo, limita la salida que conserva y, al cancelar, detiene todo el árbol de procesos: un grupo de procesos con `SIGTERM` y luego `SIGKILL` en Unix, un Job Object en Windows. Las lecturas de estado usan `git --no-optional-locks`, así que las comprobaciones en segundo plano nunca toman el bloqueo del índice. En macOS, `GitBin()` prefiere el git de Homebrew, porque las apps gráficas heredan un `PATH` mínimo. El fetch y el pull en macOS y Linux reutilizan conexiones SSH mediante una carpeta privada de control master, una por alias SSH. `ssh` ignora un socket que dejó un master muerto y abre una conexión nueva, y los hooks que git ejecuta durante un fetch o un pull heredan las opciones de reutilización en `GIT_SSH_COMMAND`, lo cual es inofensivo.

Guardar versión y Publicar son las únicas escrituras que Gitbox hace en el historial de un clon, y las dos se quedan en el camino feliz. `git.CommitContext` vuelve a leer el árbol de trabajo, lo rechaza con un motivo tipado (un HEAD separado, conflictos, una operación en curso, preparación parcial, una selección o un HEAD que se ha movido, un firmante que pediría algo) y, si no, ejecuta `git commit --only` exactamente sobre las rutas elegidas. El mensaje entra por stdin, los hooks se ejecutan, la identidad de la cuenta se impone con las variables `GIT_AUTHOR_*` y `GIT_COMMITTER_*`, y el proceso se ejecuta sin terminal, así que nada puede pedir datos. Antes de un commit firmado, una sonda firma una carga de prueba con el mismo ejecutor y un plazo límite, y un firmante que necesita una entrada rechaza el guardado en lugar de quedarse colgado. `git.PushContext` se ejecuta tras un fetch con la misma puerta del clon y el mismo hueco de transferencia que **Fetch** y **Pull**: solo hace push cuando la rama va por delante y no por detrás, como un `git push` sencillo de la rama actual a su upstream, nunca forzado. Un fallo conserva su código de git (`hook_rejected`, `signing_failed`, `protected_branch`, `push_rejected`, `diverged`, `write_denied`) y ninguna salida de git. En un host remoto las dos son mutaciones servidas que un host de solo lectura rechaza.

Los clientes de los proveedores difieren en cómo se autentican:

| Proveedor | API | Autenticación |
| --- | --- | --- |
| GitHub | REST v3, GraphQL | Token Bearer; GitHub Enterprise funciona |
| GitLab | REST v4, GraphQL | Cabecera `PRIVATE-TOKEN`; el autoalojado funciona |
| Gitea, Forgejo | REST `/api/v1` | Token, con Basic como alternativa |
| Bitbucket | REST v2 | Token de API Bearer; solo Cloud |

GitHub y GitLab informan de la caducidad del token, y la ventana avisa con 14 días de antelación. Las capacidades opcionales (`RepoCreator`, `OrgLister`, `BranchHeadsProvider`) son aserciones de tipo, así que un proveedor las añade de una en una.

## El diseño de cmd/gui

### Bindings y flags

`cmd/gui` expone los métodos que el frontend llama mediante bindings de TypeScript generados. [`bound_methods.txt`](../../cmd/gui/testdata/bound_methods.txt) los enumera por área, y `TestBoundSurface` lo compara con los métodos exportados de `App` y con los ficheros generados. Cuando cambio la API del renderer, actualizo el inventario y regenero los bindings con `wails build`.

`main.go` lee sus flags antes de que arranque Wails: `--version`, `--list-server-targets`, `--test-mode`, `--print-timing` y el `--wait-pid=<pid>` que pasa el relanzamiento tras una actualización. `remote.go` añade `--remote <alias>`, `--remotes-window`, `--open-session <id>`, `--show-log` y `--prefs-file=<path>`, solo para tests. Los retirados `--experimental-remote` y `--multi-session` se ignoran, así que los accesos directos antiguos siguen funcionando.

### Costura del backend y sesiones

`App` hace dos trabajos que mantengo separados, para que el modo remoto pueda ejecutar el primero en otro host:

- **El trabajo** (configuración, git, credenciales, proveedores) está detrás de la interfaz `Backend`. El backend de una sesión es `localBackend` para este ordenador y `RemoteBackend` para un host. `SessionManager` guarda las sesiones, con clave `local` o `remote:<alias>`, y cada binding que hace trabajo resuelve el backend de la sesión a la que se dirige.
- **La ventana** (geometría, diálogos, el actualizador, el arranque automático, el lanzamiento de apps locales) es el shell local y nunca pasa por `Backend`. `gitbox-server` aloja su sesión en un shell sin interfaz y sin ventana.

`classification.go` marca cada binding, método solo de backend y evento como LOCAL, REMOTE o MIXED, e indica si cambia el estado en el host. Los tests de guarda comprueban que la tabla lo cubre todo y que concuerda con `Backend`. Un binding MIXED reparte su trabajo: `GetConfig`, por ejemplo, devuelve la configuración del backend con las preferencias de este ordenador superpuestas.

Lo que un binding puede hacer depende de las capacidades de su sesión, nunca del proceso de la ventana. Una sesión local ofrece el gestor de archivos, el selector de carpetas, GCM, el arranque automático, las recetas, el diagnóstico, la comprobación de actualizaciones y la edición de los perfiles de terminal de este ordenador; una sesión remota ofrece los editores, terminales y harnesses de IA que abre por SSH. `SessionCall(session, method, args)` ejecuta el cuerpo REMOTE o MIXED en cualquier sesión abierta, así que una llamada termina en la sesión en la que empezó aunque la ventana cambie de pestaña.

La ventana principal muestra hasta 8 sesiones como pestañas o como una píldora. La ✕ de una pestaña desconecta su sesión. **Cerrar esta sesión** en la píldora la oculta mientras su conexión y su bloqueo de propietario siguen vivos durante 10 minutos, siempre que persista el master SSH. Una sesión está abierta en un solo proceso a la vez: tiene un bloqueo de propietario bajo la carpeta de configuración, y una petición de ella desde otro proceso se traspasa con `--open-session`. La geometría de la ventana se guarda bajo la sesión por defecto de la ventana, nunca bajo la pestaña en pantalla. Al salir, la ventana principal guarda sus hosts abiertos en `global.open_sessions`, en el orden de pestañas que la ventana comunica con `SetTabOrder`. El siguiente arranque los vuelve a abrir en segundo plano (`restoreSessions` en `restore.go`): retiene cada sesión, las anuncia con `session:held` para que la ventana adopte sus pestañas sin mostrarlas, y muestra la que estaba en pantalla en cuanto conecta, salvo que otra pestaña haya ocupado la pantalla entretanto.

### Preferencias del cliente y del dominio

Parte de `global` describe la máquina que muestra la ventana, no el host que tiene los datos. `config.ClientPrefs` nombra esas claves: tema, idioma, plan de pull, ventana, barra lateral, editores, listas de terminales, intervalo de la comprobación rápida, remotos, tinte remoto, `local`, vista de sesiones y sesiones abiertas. Todo lo demás son datos del dominio, incluido el estado plegado de cuentas y repositorios en `collapsed`.

`cmd/gui` solo toca las claves del cliente mediante su almacén de preferencias. En local es la única configuración en memoria. El gestor de terminales es una página de la sesión local y guarda mediante ese almacén, así que sus cambios llegan a todos los menús al momento. Una sesión remota guarda las preferencias en el `gitbox.json` de este ordenador, aparte de la configuración del backend, y se niega a guardar encima de un fichero que no pudo cargar. En el lado del servidor, `config.StripClientPrefs` quita las claves del cliente de lo que envía y `config.PreserveClientPrefs` conserva las del propio host al guardar, así que un host que también ejecuta GitboxApp conserva su tema y sus editores.

El intervalo de la comprobación rápida, la antigüedad máxima del fetch, el barrido en reposo, el plan de pull, la barra lateral y la geometría de la ventana son por sesión: `global.local` para este ordenador y cada entrada de `remotes[]` para un host, con las claves generales como respaldo. Un único resolvedor los convierte en los ajustes del planificador. Una sesión remota envía sus ajustes al host con `SetFreshness`, y un daemon los guarda en `state/freshness.json` para que se mantengan sin ninguna ventana conectada.

### Propiedad del estado y guardados

Dentro de un proceso, `cmd/gui` es el único propietario de la configuración. Tiene el bloqueo de la sesión mientras lee o cambia la configuración viva, y solo él guarda. El trabajo que se ejecuta después de soltar el bloqueo, como la comprobación del sistema o la configuración SSH, toma una copia separada y escribe su resultado mediante un único paso de commit que aplica el cambio bajo el bloqueo, guarda y restaura la configuración si cualquiera de los dos falla. Un escritor sustituye un bloque de credenciales por un valor nuevo en lugar de escribir a través de un puntero compartido.

Varios procesos pueden escribir el mismo fichero: la ventana principal, las ventanas remotas y un servidor en el mismo host. Cada uno toma una huella de los bytes que lee. Antes de guardar toma `gitbox.json.lock`, esperando hasta dos segundos, y vuelve a comprobar el fichero. Fusiona los cambios que solo tocan preferencias y disposición, y conserva la geometría de ventana más reciente. Un conflicto del dominio recarga el fichero e informa de que el cambio pendiente no se guardó. Un bloqueo de más de 30 segundos solo se elimina tras confirmar que su propietario ya no existe. La reparación y la restauración comprueban el fichero que sustituyen.

### Planificación y límites

Cada sesión guarda su trabajo periódico en su propio registro de tareas: las comprobaciones de la flota (ciclo de fetch y refresco de pull requests, que nunca se ejecuta más a menudo que cada cinco minutos) y, en local, la detección de asistentes cada 10 minutos. El registro del shell de la ventana contiene la comprobación de actualizaciones, cada seis horas. Cerrar una sesión cancela su registro; una sesión remota conectada a un daemon no mantiene ningún temporizador de flota, porque el daemon ejecuta las comprobaciones.

`limits.go` acota el trabajo: 20 segundos para el estado local de un clon, 120 para un fetch o un pull, 15 para las lecturas de configuración previas y cinco segundos de espera al apagar. Un clone no tiene límite y se detiene cuando se cierra la app. Cerrar la app cancela todo lo que esté en curso, hasta los procesos git y lo que estos arrancaron.

La sesión local guarda su último estado en `status-snapshot.json`, legible solo por el propietario y sin texto de error, URL ni salida de proveedores. Una instantánea más reciente que el intervalo de la comprobación rápida (como mínimo cinco minutos) y tomada para la misma revisión de configuración pinta las filas en el siguiente arranque.

### Eventos

Todo evento pasa por un único `EventSink`. Cada evento lleva su sesión; los eventos de la sesión por defecto van sin etiqueta en el cable. Los eventos de larga duración llevan además la revisión de configuración del host, un ID de operación estable y una secuencia que crece por proceso. La instantánea de arranque registra la última secuencia junto con la configuración, así que el renderer descarta los eventos que la instantánea ya cubre y los de revisiones anteriores. Ejecuto `go generate ./cmd/gui` para actualizar los tipos de eventos de TypeScript.

Un clone o un pull que termina bien muestra **Comprobando…** hasta que llega su `status:one` con el mismo ID de operación, así que una comprobación más antigua nunca sobrescribe un resultado más nuevo. Un cambio de rama, un guardado o una publicación no tienen evento final: su comprobación llega como `status:action`, que la ventana aplica al instante antes de recargar el clone abierto.

## Canal de fetch

![Canal de fetch. Los disparadores (temporizador de la comprobación rápida, Fetch de todo, arranque, recuperación de la red, barrido en reposo, fetch explícito) alimentan el planificador de la sesión, que ejecuta la comprobación rápida y encola los clones por host según su prioridad. El despachador los ejecuta con plazas globales y por host detrás de la protección de red; cada trabajo repara .git/config, ejecuta git fetch --prune y emite fetch:done y status:one. En un host, el daemon ejecuta el mismo planificador. Cuando un servidor vuelve a responder, el vigilante de red inicia un nuevo ciclo.](../diagrams/fetch-pipeline.png)

Cada sesión tiene un planificador de fetch. El temporizador de la comprobación rápida, **Fetch de todo**, el arranque y la recuperación de la red ejecutan un ciclo de fetch; un fetch explícito envía un solo clon. El planificador de una sesión remota se ejecuta en el servidor de su host.

Un ciclo decide primero qué clones necesitan un fetch. `pkg/freshness` es política pura; un test falla si importa `os/exec`, `net/http`, `pkg/git` o `pkg/provider`. Vigila la rama por defecto de origin y el upstream de la rama activa. Se salta un clon cuyas refs de seguimiento remoto coinciden con origin; una cabeza cambiada, una rama desaparecida o una ref que falta hace fetch de ese clon. Las cuentas de GitHub y GitLab con token responden en lotes del proveedor. Gitea, Forgejo y Bitbucket usan un `ls-remote` por clon, y una cuenta con soporte de lotes pero sin token hace fetch. Siempre que la comprobación no puede demostrar que un clon no ha cambiado, el clon hace fetch con un motivo tipado. Un clon cuyo último fetch (la hora de `FETCH_HEAD`) es anterior a la antigüedad máxima, 24 horas por defecto, también hace fetch. La comprobación supone el refspec de fetch por defecto.

Las consultas de la comprobación comparten las plazas de fetch y la protección de red, con un límite de 10 segundos cada una. Un `ls-remote` que agota el tiempo marca su servidor como perdido durante el ciclo; una petición al proveedor que agota el tiempo solo envía los clones de su cuenta al fetch de respaldo.

El planificador mantiene una cola de prioridad por host (primero el fetch explícito, luego los cambios, los respaldos, la antigüedad máxima y el barrido en reposo) y la vacía con el límite de transferencias de ese host. El despachador impone ocho transferencias en total y dos por host, o el menor `fetch_concurrency` entre las cuentas de ese host. Los fetch, los pull y las descargas de clones comparten estas plazas, y cada host se vacía de forma independiente, así que un host lento deja sitio a los demás. Cada trabajo sigue el único camino de fetch: reparar `.git/config` con `pkg/heal` y luego `git fetch --prune`.

La protección de red detiene el trabajo contra un servidor que ha dejado de responder. Una comprobación de alcance es una conexión TCP, limitada a tres segundos y reutilizada durante 10 segundos. Mientras hay trabajo en curso, un monitor se conecta cada tres segundos y cancela el trabajo de un servidor que se ha caído; las filas omitidas informan de `git.offline` y vuelven a su estado anterior. Un vigilante reintenta cada servidor caído cada 30 segundos y arranca un ciclo de fetch cuando uno responde.

El barrido en reposo es una petición más al planificador. Mientras la sesión está ausente (sin nadie mirando, o con todas las ventanas sin foco o inactivas durante cinco minutos), hace fetch de un clon cada vez en el orden de la flota, cada uno con su último fetch hace al menos una hora (o la mitad de la antigüedad máxima), saltándose los clones que tienen un fichero de bloqueo de git. Sus eventos llevan `background`, así que la ventana no muestra ningún indicador de actividad.

Alrededor del planificador:

- El pull comparte con el fetch y la reparación la barrera por ruta, vuelve a comprobar el clon y ejecuta `git pull --ff-only --no-autostash --prune`. La vista previa de **Pull de todo** no ejecuta ningún comando git; su plan se vuelve a comprobar al confirmar y funciona una sola vez.
- El barrido de existencia del upstream ejecuta cuatro peticiones a la vez, 10 segundos cada una, 30 segundos por barrido y al menos 60 segundos entre barridos.
- Cada sesión guarda en caché los tokens de API un máximo de 10 minutos mientras la credencial no cambie, y nunca guarda en caché una búsqueda fallida.
- El refresco de pull requests ejecuta dos cuentas a la vez y conserva el último resultado bueno si falla.

## Funcionamiento interno del modo remoto

[remote-mode.md](remote-mode.md) explica el modo remoto desde el lado del usuario: hosts, instalación, daemon, recolección de basura, desinstalación y códigos de error. Esta sección cubre el diseño.

### Servidor y protocolo

`gitbox-server` es `cmd/gui` compilado con `-tags gitboxserver` y `CGO_ENABLED=0`, porque un segundo binario no puede importar `package main`. Todo fichero que importa Wails lleva `//go:build !gitboxserver`, y la comprobación de salud compila el servidor para Linux, macOS y Windows en amd64 y arm64.

`serve --stdio` atiende a un cliente por stdin y stdout, `run` es el daemon de cada compilación y `proxy` le retransmite una conexión, arrancándolo cuando ninguno responde. `--version` y `--doctor` informan sobre el host. Stdout lleva solo el protocolo.

- **Framing.** `pkg/rpc` envía JSON-RPC 2.0 tras la cabecera `Content-Length` de LSP. Una trama contiene como máximo 16 MiB y sus cabeceras 1 KiB; una cabecera mal formada cierra la conexión.
- **Handshake.** El servidor escribe cuatro bytes mágicos y un saludo con versión, commit, sistema operativo, arquitectura y PID. El cliente se salta hasta 1 MiB de banner del shell de login antes de los bytes mágicos. Salvo que la versión y el commit coincidan exactamente, el servidor se niega con `version_mismatch`, así que cada host ejecuta la misma compilación que la ventana.
- **Peticiones.** El servidor responde a una lista cerrada de métodos con parámetros posicionales y sin lotes. Una mutación fuera de la lista nunca sale del cliente.
- **Latido y repetición.** El cliente hace ping cada 10 segundos y da el enlace por muerto tras tres fallos. Las mutaciones llevan un ID de petición; el servidor recuerda los últimos 256 resultados (un daemon, durante 10 minutos) y responde con ellos a una repetición. Las mutaciones de configuración que se ejecutan dos veces fallan como `config.exists` o `config.not_found`.
- **Eventos.** Los eventos de progreso se condensan en uno por operación cada 100 ms. La cola de salida admite 1.024 mensajes y descarta primero el progreso, nunca un evento `*:done` ni una respuesta.
- **Trabajo largo.** El clone y el pull se ejecutan dentro de su petición en el servidor, así que cancelar la petición o cerrar la conexión detiene los procesos git. Un clone matado sin más aparece como incompleto en la reconciliación y nunca se elimina.

### Daemon

Una sesión remota se conecta mediante el daemon del host. Escucha en un socket unix `0600` dentro de una carpeta `0700`, rechaza a pares de otro usuario y no abre ningún puerto TCP. Mantiene una sola sesión durante toda su vida, así que una conexión caída no cancela nada. Los eventos que terminan una operación van a un diario de 1.000; un cliente que se reconecta continúa desde la última secuencia que vio, o se entera del hueco. El daemon ejecuta las comprobaciones de la flota con el intervalo que fijó la última ventana, barre los clones mientras ningún cliente lo usa y sale tras 24 horas sin clientes y sin nada en marcha. Cuando el daemon no se puede usar, el proxy atiende la sesión por sí mismo e indica el motivo.

En el cliente, `RemoteBackend` implementa `Backend` con una llamada por método. Una llamada puede durar lo que su trabajo más cinco segundos. Tras un enlace muerto, la sesión hace hasta tres intentos, a los 2, 5 y 10 segundos, cada uno verificado como una primera conexión, y reanuda los eventos desde el último recibido. Una llamada larga cuyo enlace se cayó vuelve a preguntar con su primer ID de petición, así que el daemon responde con el resultado del primer intento.

### Invariantes del arranque por SSH

- `pkg/remote` ejecuta solo el `ssh` del sistema en modo batch y nunca pasa `StrictHostKeyChecking`, `UserKnownHostsFile` ni `-F`. Deciden la configuración y el `known_hosts` del usuario; `TestNoConfigOverrideInProduction` mantiene esa línea.
- En macOS y Linux reutiliza el control master del usuario o mantiene el suyo propio durante 10 minutos. La primera conexión tras un enlace perdido termina antes su propio master (`ssh -O exit`), así que abre una conexión nueva e inicia sesión otra vez. Un login que sigue esperando tras 75 segundos se detiene con `ssh_login`, y uno que tarda más de tres segundos indica a la ventana que señale la solicitud de aprobación del agente.
- Cada comando remoto es un script POSIX de una línea enviado como `sh -c '<script>'` con argumentos entre comillas simples, así que cualquier shell de login lo deja pasar. La salida que el cliente analiza va tras un marcador `\0GBX\0`, así que un `.bashrc` ruidoso no puede corromperla.
- Un comando calcula el hash del servidor instalado y solo lo arranca cuando el hash es igual al que fija el cliente; el cliente lo vuelve a comparar. Una instalación comprueba el espacio libre con `df -Pk`, transmite el binario a un fichero temporal privado, calcula su hash con el primero de `shasum`, `sha256sum` u `openssl` que tenga el host (`shasum` primero, porque todo macOS lo trae), lo ejecuta una vez con `--version` (lo que detecta montajes `noexec`) y lo mueve a su sitio de forma atómica. Un fichero final incorrecto falla con `hash_mismatch` y nunca se sustituye en silencio.
- La comprobación detecta corrupción, una subida truncada y un fichero sustituido por error. No puede detener a un atacante que ya ejecuta código como el usuario remoto y cambia el fichero entre la comprobación y el arranque; frente a eso, el cliente trata como no fiable todo lo que dice el servidor.
- Todo vive bajo `~/.gitbox-server` o el `server_dir` del remoto, en carpetas `0700`, nunca en `/tmp`. Se rechaza una raíz que sea el home o `/`.
- El servidor recoge su propia basura bajo un bloqueo `mkdir` que funciona en NFS, y elimina las carpetas de compilación cuyos marcadores de uso han caducado. Un servidor en marcha refresca su marcador cada 60 segundos, y un marcador cuenta como vivo durante 10 minutos. Un bloqueo de recolección de más de cinco minutos y el fichero temporal de una subida de más de una hora cuentan como abandonados. La recolección y la desinstalación solo tocan nombres que crea Gitbox.

### Secretos en el cable

`CredentialStoreToken` es el único método cuyos parámetros llevan un secreto. `rpc.SecretParams` marca su posición en ambos extremos, ninguno de los dos registra los parámetros de las peticiones y el token viaja una sola vez, de la ventana al fichero de credenciales del host. `TestTokenCanary` sigue un token aleatorio por todos los flujos de credenciales y repositorios, en proceso y por SSH, y solo lo encuentra ahí. Las claves SSH no necesitan marcador: el host genera el par, se queda la clave privada y devuelve solo la clave pública y las huellas; `TestPrivateKeyNeverOnWire` intercepta ambas direcciones para demostrarlo.

## Frontend

`Window.svelte` es la ventana: el shell de su sesión por defecto y, en la ventana principal, la barra de pestañas o la píldora y un shell por cada sesión abierta. `App.svelte` es el shell de una sesión. Un `SessionController` (`lib/session/controller.ts`) es responsable del enrutador de eventos de esa sesión, del registro de ejecuciones y del ciclo de vida: carga de la configuración, pasada de estado de arranque, reconciliación y una conexión remota.

Cada sesión tiene su propio conjunto de stores (`lib/session/bundle.ts`), y `activeSession` nombra el que está en pantalla. Las exportaciones de `lib/stores.ts` son proxies de solo lectura que lo siguen. Un controlador escribe solo en su propio conjunto, y una acción captura el conjunto y el puente de su sesión (`bridgeFor`) antes de su primer `await`; un test falla cuando un fichero escribe a través de un proxy.

El puente (`lib/bridge.ts`) envuelve los bindings generados y sigue las capacidades de la sesión: `use:ro` atenúa los controles que cambiarían un host de solo lectura, y el puente rechaza esas llamadas como última defensa. `lib/events.ts` mantiene una suscripción de Wails por nombre de evento y entrega cada evento al enrutador de su sesión.

- `lib/components/` contiene las partes del panel, renderizadas a partir de props, incluida la barra de estado inferior (`Footer.svelte`). `lib/modals/` contiene un componente por diálogo.
- `lib/status-messages.ts` decide qué muestra la barra de estado de dos líneas y en qué orden; todo aviso, error y mensaje de progreso pasa por ahí.
- `lib/presentation.ts` clasifica cada fila (etiqueta, color, acción, rango de atención), `lib/views.ts` construye las vistas y los recuentos, y `lib/repo-tree.ts` construye el árbol anidado de clones. Cada uno tiene un fichero `node:test`.
- `lib/palette.ts` guarda los colores de estado de la paleta Primer de GitHub para cada tema. `style.css` los refleja como tokens `--state-*`, con sus canales RGB y los tonos de énfasis `--fill-*` para los botones, y `lib/css-colors.test.mjs` mantiene ambos sincronizados y rechaza los colores retirados.

Toda cadena visible para el usuario pasa por `$t()` de `lib/i18n.ts`, que contiene los catálogos en inglés y en español con las mismas claves, variantes `<key>.remote` para las sesiones remotas y `<key>.one` para un recuento de 1. Una frase con código en línea o énfasis se queda en una sola entrada que renderiza `Rich.svelte`. `i18n.test.mjs` falla con texto escrito a mano y con claves que faltan o son desconocidas.

## Modelo de seguridad

### Secretos en reposo

- `gitbox.json` no contiene ningún secreto: solo URL, usuarios, rutas y preferencias.
- Los tokens viven en texto plano en ficheros git-credential-store bajo `~/.config/gitbox/credentials/`, `0600` dentro de una carpeta `0700` en Unix y controlados por ACL en Windows. Un único escritor los sustituye de forma atómica. Una auditoría solo de metadatos informa de la exposición y de los permisos que no puede verificar, sin repararlos.
- Las credenciales de GCM viven en el almacén de credenciales del sistema operativo; las claves SSH son ficheros normales de `~/.ssh/`.
- Las URL de clonado y los argumentos de los procesos nunca contienen un token. Un clone fallido deja su destino en su sitio e informa de la ruta sin reescribir `origin`.
- Los ficheros versionados del repositorio no contienen nombres de host, usuarios, correos ni tokens reales.

### Frontera de errores

Un texto de error que llega a la ventana, a un evento o al fichero de configuración nunca contiene un secreto. En el origen, `pkg/git` construye cada error como un `*git.GitError` con el subcomando, un código tipado, una pista y el código de salida, y `pkg/provider` construye un `*provider.ProviderError` con el estado HTTP, una clase, el método y el host. Los argumentos, la salida de git, las URL, las cabeceras y los cuerpos de respuesta se quedan fuera; solo los clasificadores del mismo paquete, como `git.IsUpstreamGoneError`, leen la salida en bruto. Quien llama pregunta por el tipo (`errors.As`, `provider.IsNotFound`) y nunca compara el mensaje.

En la frontera, `toUserError` en `cmd/gui/errors.go` convierte cualquier error en un `usererr.UserError`: un código, una pista del catálogo y un detalle limpio de credenciales y limitado a 300 caracteres. Los campos de los DTO y las cargas de los eventos usan `userMsg(err)` o `userText(…)`; un test de guarda falla cuando un binding llama él mismo a `.Error()`. Las pistas son claves del catálogo, `error.git.<code>` o `error.provider.<class>`, cada una con entradas en inglés y en español. El frontend nunca analiza el texto de un error: un fetch fallido lleva su código y su host como datos.

### Embudo del navegador y datos no fiables

Un enlace o una ruta pueden venir del servidor de un host, de la API de un proveedor o de la configuración, así que la ventana los trata a todos como no fiables.

- `OpenExternal` es el único código que abre un enlace. Acepta `https`, o `http` después de que el usuario confirme la dirección completa, con host, sin información de usuario, sin caracteres de control y con un máximo de 2.048 bytes. El frontend llega al navegador solo a través de `lib/external.ts`, y la comprobación `funnel` de `scripts/health.sh` falla con cualquier otro uso.
- Las cadenas del servidor y de la configuración se renderizan como texto. `{@html}` solo se permite para el marcado de tiempo de compilación que figura en `health.sh`.
- En una ventana remota, una ruta nombra una carpeta en el host. El cliente nunca la resuelve, comprueba su forma, la entrecomilla para el shell del host y solo la abre mediante `pkg/remote`. Los harnesses de IA deben pasar la lista de permitidos del catálogo, y el nombre de la variable de una carpeta de harness sale del catálogo de esta compilación, nunca del host.
- Las apps de escritorio de IA (`kind: "desktop"`) son locales del ordenador que las detecta. La detección solo lee el sistema de archivos y el registro, nunca un proceso ni la red: el repositorio de paquetes del usuario bajo `HKCU` en Windows, el bundle en `/Applications` o `~/Applications` en macOS, y el archivo `.desktop` en las carpetas XDG, Flatpak y Snap en Linux. La lista de permitidos del catálogo nunca acepta una app de escritorio. `OpenInAIDesktopApp` construye la línea de comandos solo con la fila del catálogo (`DesktopApp.LaunchArgv` en `pkg/harness`): la ventana envía el nombre de la app y una carpeta, que debe ser un directorio absoluto y existente, y la carpeta solo rellena el hueco `{folder}`, codificado como URL, del enlace de carpeta de la app. Una ventana remota rechaza la llamada, el servidor no la sirve, y las ventanas remotas dejan las apps de escritorio fuera de las filas y los menús.
- Los resultados se decodifican en sus tipos de Go, los eventos retransmitidos en las formas que emite esta compilación, y todo lo desconocido se descarta. Una ventana remota acepta como máximo 10.000 repositorios y 1.000 cuentas.
- El texto de error de un servidor se vuelve a limpiar en el cliente, y un código o una pista solo sobreviven cuando parecen un identificador.

## Principios de diseño

- Las acciones son verbos que hacen lo que dicen; nadie necesita conocer las tripas de git.
- El estado se actualiza en cuanto se conoce, el trabajo largo muestra su progreso, y **Fetch de todo** y **Pull de todo** indican su alcance e informan en la barra de estado.
- Silencioso por defecto: los errores, los avisos y los clones que requieren atención destacan, los clones limpios se quedan tranquilos.
- Las listas siguen el orden del fichero de configuración, las acciones son idempotentes, los errores dicen qué hacer a continuación y los tokens nunca se muestran.
- Gitbox nunca borra un fichero de bloqueo de git, y un pull o un clone interrumpido se queda como lo dejó git.
- Cada regla de esta página tiene detrás un test de guarda o una comprobación de salud.
