# Usar Gitbox

> Para el uso diario: qué hace cada parte de la ventana, cómo mantiene Gitbox los clones sincronizados y qué hacer cuando una fila requiere atención.

Esta guía continúa donde termina [Primeros pasos](getting-started.md). Las preferencias, los terminales, los workspaces y las actualizaciones están en [Personalizar Gitbox](customizing.md).

## La ventana principal

La ventana apila la barra del logo, las pestañas de sesión, una tarjeta de contenido con la barra lateral y la vista, y la barra de estado.

La barra del logo contiene el logo **GitBox**, que pliega la barra lateral; la [píldora de actualización](customizing.md#actualizaciones-y-vuelta-atrás) cuando hay una versión nueva; **Pull de todo** y **Fetch de todo**; **Modo borrar** (icono de la papelera); el botón de tema, que alterna entre Sistema, Claro y Oscuro; y **Preferencias** (icono del engranaje).

Las pestañas muestran **Este ordenador** y cada host remoto que la ventana tiene abierto, y el siguiente arranque vuelve a abrir esos hosts. [Modo remoto](remote-mode.md) cubre los hosts, las pestañas, la píldora de sesión y el color del host; todo lo que describe esta guía funciona igual en la pestaña de un host. Una franja de 4 px corona la tarjeta de contenido: gris en este ordenador, el color del host en un host remoto.

La barra de estado mantiene dos líneas. La primera muestra el mensaje más urgente: una sesión bloqueada, después los errores, la pull request seleccionada, los avisos, el progreso y la información. La segunda muestra los recuentos de clones en vivo y deja sitio a un segundo mensaje urgente. **+N avisos** muestra el resto.

En macOS la ventana no tiene fila de título: los controles de la ventana están en la barra del logo, arrastrar la barra del logo o el espacio alrededor de las pestañas mueve la ventana, y un doble clic ahí sigue el ajuste de barra de título del sistema. Windows y Linux mantienen el marco del sistema. La ventana se abre con 1040 px de ancho, se reduce hasta 640 × 480, crece tanto como la pantalla con el contenido ocupándola y recuerda su tamaño y su posición; una posición que queda fuera de la pantalla, por ejemplo tras desconectar un monitor, se vuelve a centrar en la pantalla principal.

**Esc** o un clic en la ventana atenuada cierra un diálogo, salvo que esté ocupado o espere una elección. Las filas, los nombres de cuenta y las insignias responden a **Intro** y **Espacio** cuando se llega a ellos con **Tab**. Los enlaces se abren en el navegador: `https` al momento, `http` después de un diálogo que muestra la dirección completa; los demás enlaces se rechazan.

### La barra lateral

![La barra lateral y la vista Requiere atención: un grupo Credenciales con una cuenta que falla y Arreglar credencial, y después los clones agrupados en Requiere atención, Trabajo local y Por detrás · listo para pull](../../assets/screenshot-attention.png)

- **Requiere atención** muestra las cuentas cuya credencial necesita un arreglo en **Credenciales**, y después los clones que necesitan una acción en **Requiere atención**, **Trabajo local**, **Por detrás · listo para pull** y **No clonado**, con una cabecera por cuenta. Un clon anidado en el contenedor de otra cuenta muestra una etiqueta "en *padre*". Una fila sale de la vista en cuanto queda bien.
- **Todos los repos** muestra todos los clones por cuenta.
- **Cuentas** muestra cada cuenta con su logo, su salud y su recuento de atención. Selecciona una para abrir su vista.
- **Más** contiene **Añadir cuenta** y, cuando hay clones que Gitbox no pudo ubicar, **Encontrados en disco**.

El logo, **⌘B** en macOS o **Ctrl+B** en los demás sistemas pliega la barra lateral a un riel de logos de proveedor con su marca de salud; pasa el ratón por uno para ver los detalles y haz clic para cambiar. Por debajo de 780 px de ancho la barra lateral siempre es un riel. El atajo no hace nada mientras se escribe, durante la configuración inicial ni en la pantalla de recuperación de la configuración. Gitbox recuerda la vista y el plegado entre reinicios, por sesión.

### La tarjeta de cuenta

La vista de una cuenta empieza con una tarjeta:

1. La marca de salud y el nombre, que abre **Editar cuenta**, más el proveedor y el menú ⋯.
2. La salud: **La credencial funciona**, **Funciona, con un aviso**, **Sin conexión · no se llega al servidor**, **La credencial ha fallado** o **Sin credencial configurada**. El botón de al lado arregla el problema: **Reintentar**, **Arreglar credencial** o **Configurar credencial**.
3. Los recuentos, y después **Buscar** para añadir los repositorios del proveedor, **Crear** para crear uno y **Pull** para los clones de esta cuenta. **Buscar** y **Crear** necesitan una credencial que llegue a la API del proveedor, así que una cuenta SSH necesita un token complementario ([Credenciales](credentials.md)). Pasa el ratón por un botón desactivado para ver el motivo.

Cuando un token de GitHub o GitLab caduca en 14 días o menos, la salud indica **El token caduca en N días** en naranja y aparece **Cambiar token**. Gitea, Forgejo y Bitbucket no informan de la caducidad. Una credencial rota tiñe la tarjeta de rojo, y un aviso de naranja.

### Plegar y desplegar

Haz clic en la cabecera de una cuenta en **Todos los repos** o **Requiere atención** para plegar sus clones. La cabecera sigue mostrando los recuentos de clones y de atención, así que un plegado nunca oculta un problema. Un clon con clones debajo muestra un chevron ▾ en lugar de su punto de estado; haz clic en él para plegar sus hijos. Los plegados persisten en `global.collapsed` ([Referencia de configuración](config-reference.md)).

## Estados de las filas

![Filas de clones en los estados habituales (por detrás, al día, no clonado, cambios locales, rama local, por delante y divergido), con una anotación sobre una insignia de rama](../../assets/annotated-statuses.png)

- **Al día** (verde): coincide con su upstream.
- **N por detrás** (magenta): hay commits nuevos para hacer pull.
- **N cambios locales · protegidos** (naranja): trabajo sin commit que Gitbox nunca toca.
- **N por delante** (azul): commits sin push todavía.
- **Divergido**, **Conflicto**, **Upstream eliminado**, **Error** (rojo): haz clic en el nombre para ver los detalles.
- **No clonado** (gris): **Clonar** lo descarga.
- **Raíz no disponible** (gris): falta la raíz de clonado, por ejemplo una unidad desconectada.
- **Rama local** (verde): una rama de funcionalidad sin upstream, lo cual es normal. Un clon sin `origin/HEAD` y sin `main` ni `master` no tiene una rama predeterminada que Gitbox pueda nombrar, así que sus ramas también aparecen aquí.
- **No upstream** (gris): la rama predeterminada no tiene upstream y requiere atención.
- **HEAD desacoplado** (gris): el clon está en un commit, no en una rama, así que no tiene nada que comparar con su upstream; aparece en **Trabajo local**.

Una insignia de rama marca un clon que no está en su rama predeterminada, y una insignia roja `desacoplado` un HEAD desacoplado. Cuando algunas filas necesitan una acción, las demás se atenúan ligeramente.

## Mantener los clones sincronizados

### Pull de todo

**Pull de todo** ejecuta `git pull --ff-only --no-autostash --prune` en cada clon limpio que va por detrás, y después clona los proyectos cuya carpeta falta. **Pull** en la tarjeta de una cuenta hace lo mismo para una cuenta, y el **Pull** de una fila (marcado **solo FF**) para un clon.

Justo antes de cada pull, Gitbox vuelve a comprobar el árbol de trabajo y omite un clon con cambios locales, conflictos o una operación en curso. Nunca hace stash: si un editor escribe durante el pull y Git lo rechaza, la fila informa del nuevo trabajo local. Pasa el ratón por el estado para ver por qué se omitió un clon. Mientras se ejecuta un pull, los demás botones de pull están desactivados.

Con **Mostrar plan antes de Pull de todo** activado (desactivado por defecto), **Pull de todo** primero muestra cada proyecto y su acción prevista, y avisa cuando la última comprobación puede estar desfasada. **Cancelar** cierra el plan; **Continuar** vuelve a comprobar cada actualización y la ejecuta. El resultado cuenta los proyectos omitidos desde que se abrió el plan.

### Fetch de todo

**Fetch de todo** busca commits nuevos sin hacer pull. Gitbox pregunta a cada servidor qué ha cambiado (las cuentas de GitHub y GitLab con token en lotes, las demás con un `ls-remote` por clon), y después hace fetch de los clones que cambiaron, de los que no puede verificar y de los que llevan un día sin fetch, podando las ramas borradas. El **Fetch** de una fila siempre hace fetch.

La barra de estado muestra el progreso y después el resultado: los clones con fetch, con pull o clonados, los que ahora van por detrás, los omitidos o los fallidos, y si los cambios locales quedaron intactos. Los errores se quedan hasta que se descartan o se arreglan.

### Comprobaciones automáticas

Tres ajustes por sesión, en **Preferencias → Este ordenador → Actualizaciones**, mantienen los clones al día:

- **Comprobación rápida** (No, 1, 5, 15 o 30 minutos; 5 por defecto) hace fetch solo de los clones cuya rama predeterminada o cuyo upstream en uso cambió. Vuelve a comprobar las credenciales y las pull requests como mucho cada 5 minutos.
- **Antigüedad máxima del fetch** (1, 6, 12 o 24 horas; 24 por defecto) da un fetch completo con poda a un clon más antiguo.
- **Barrido en reposo** hace un fetch completo de cada clon, de uno en uno, mientras Gitbox está oculto, minimizado, sin foco o sin tocar durante 5 minutos. Omite los clones con fetch en la última hora (30 minutos con una antigüedad máxima de 1 hora) y los clones con un archivo de bloqueo de Git, y deja de iniciar fetches cuando el usuario vuelve.

**No** desactiva todas las comprobaciones automáticas de red; **Fetch de todo** sigue funcionando. Las versiones anteriores guardaban No como un valor vacío que ahora se lee como 5 minutos, así que elige No de nuevo si hace falta.

Una cuenta de GitHub o GitLab sin token, y un clon con un refspec de fetch personalizado, hacen fetch en cada comprobación. Un fetch desde un terminal también reinicia el reloj de antigüedad máxima. Si Gitbox no puede restaurar la identidad, el origin o el aislamiento de credenciales de un clon, avisa y omite el fetch de ese clon.

### Cuando la red no funciona

Antes del trabajo de red, una conexión corta por servidor indica si responde; el trabajo para un servidor que no responde espera. Durante el trabajo, Gitbox prueba cada servidor cada 3 segundos y detiene el trabajo contra uno que se cae. La barra de estado nombra los servidores y ofrece **Reintentar**, y Gitbox reintenta en silencio cada 30 segundos aproximadamente. Los demás servidores siguen funcionando.

### Abrir Gitbox de nuevo

Si se vuelve a abrir dentro del intervalo de la comprobación rápida (al menos 5 minutos, 15 con la comprobación desactivada) y con la configuración sin cambios, Gitbox muestra el último estado al momento y lo actualiza a medida que informan las comprobaciones. Guarda ese estado en `status-snapshot.json`, que solo puede leer su propietario y que no contiene texto de errores, URL ni tokens.

### Archivos de bloqueo y trabajo interrumpido

Las comprobaciones en segundo plano nunca toman el bloqueo del índice de Git y siguen funcionando mientras existe un `index.lock`. Gitbox nunca borra un archivo de bloqueo y deja un pull o un clonado interrumpido tal como lo dejó Git. Un clon detenido antes de terminar aparece como incompleto: borra su carpeta y clónalo de nuevo.

## Detalles del clon

Haz clic en el nombre de un clon que requiere atención para abrirlo. **Preferencias › Apariencia › Clon abierto** elige dónde se muestra, y también el selector de tres iconos a la derecha del clon abierto, que mantiene el clon abierto en su nuevo sitio:

- **Dividida** (por defecto) muestra el clon junto a la lista. Su fila sigue marcada en la lista con su estado y sus acciones, así que la cabecera del clon muestra solo **Volver** y su nombre.
- **Página** muestra el clon sobre la lista. La cabecera repite la fila del clon con todas las acciones que ofrece en la lista: los lanzadores, **Fetch**, **Pull**, el menú **⋯** y las acciones de reparación.
- **En línea** abre el clon debajo de su fila, con el selector a la derecha de sus pestañas.

En **Dividida** y **En línea**, **↑** y **↓** abren el clon de arriba o de abajo en la lista tal como se muestra, y se detienen en cada extremo. **Volver** o **Esc** regresa a la lista con la misma posición de desplazamiento y el foco en la fila de ese clon. En la pestaña de un host, el clon muestra los datos de ese host.

El clon abierto tiene tres pestañas: **Cambios**, **Historial** y **Configuración git**. Siempre se abre en **Historial**.

**Cambios** muestra la rama con sus recuentos por delante y por detrás, los commits entrantes, los archivos modificados y los archivos sin seguimiento, según la última comprobación. Abrirlo nunca hace fetch ni pull. Encima tiene el formulario completo de **Guardar versión** y **Publicar**, descritos en [Guardar una versión y publicar](#guardar-una-versión-y-publicar).

**Historial** muestra las versiones del clon como un grafo vertical, de la más nueva a la más antigua: cada rama local y remota, sus fusiones y adónde apunta cada rama. Leerlo nunca hace fetch, nunca descarga objetos que falten en un clon parcial y nunca cambia el clon, en sesiones locales y en hosts remotos, incluidos los de solo lectura. Cada refresco del clon lo vuelve a leer, conservando el historial anterior ya cargado, así que una rama creada o borrada en un terminal aparece tras el siguiente refresco.

- **Estás aquí** marca la versión en la que está el clon y lleva el nombre de la rama en la que estás, como **Estás aquí · main**: una etiqueta sólida en verde menta en el tema oscuro, una etiqueta verde pálido con borde verde y un punto en el tema claro, un halo en su nodo y una franja del mismo tono en su fila.
- **Cambios sin guardar**, un nodo discontinuo encima, aparece cuando el clon tiene archivos modificados o nuevos.
- Un anillo azul hueco marca una versión **Sin publicar** todavía, y un nodo discontinuo con una etiqueta **Entrante** y una flecha hacia abajo marca una versión que tiene el servidor y le falta al clon.
- Los nombres de rama son píldoras; la nube marca hasta dónde llega la copia en el servidor de la rama actual, y la píldora de esa copia toma un tono más suave de **Estás aquí**. Una casa marca la rama por defecto y su copia en origin; mientras estoy en otra rama, la píldora de la rama por defecto se vuelve azul claro y su copia en origin un azul aún más claro, para encontrarlas de un vistazo en el historial.
- El nombre de cada autor toma uno de dos colores, y el color cambia cada vez que el autor cambia respecto a la fila de arriba. Un cambio de persona también dibuja una línea fina en el color del nuevo autor a lo largo de la fila, y un commit de la misma persona que el de arriba atenúa el nombre, así que los nombres que destacan son los cambios.
- **Cargar historial anterior** lee las 200 versiones siguientes, hasta las últimas 10.000. Solo se dibujan las filas visibles, así que los historiales largos se desplazan con fluidez. El ancho del grafo se ajusta a las ramas de las filas visibles y el texto se desliza a su lado cuando ese ancho crece o se estrecha.
- La línea encima del grafo nombra el único siguiente paso para el estado del clon, como **Todo al día**, **Cambios sin guardar** o **Entrante**, y lo ofrece: **Guardar versión…** abre el formulario de guardado dentro de la línea y empuja el grafo hacia abajo, **Publicar** se ejecuta en la línea y **Traer actualizaciones** ejecuta el **Pull** de la fila. Cerrada, la línea siempre reserva sitio para dos líneas, así que el grafo no se mueve cuando cambian el clon o la rama.
- **Términos git**, activado por defecto, muestra la palabra de Git junto a cada etiqueta sencilla (`HEAD`, `working tree`, `ahead`, `behind`) y el hash corto de cada versión. Al desactivarlo se ocultan en todas las páginas de clon.
- Con el movimiento reducido activado en el sistema, cada transición se convierte en un fundido breve.

Haz clic o clic derecho en la píldora de una rama para abrir su menú, o pulsa la tecla de menú o Mayús+F10 con la píldora enfocada. Haz clic derecho en una versión para abrir el menú de esa versión. El menú pregunta antes al clon qué acciones aplican, y una acción que no puede ejecutarse muestra un candado y una frase que dice por qué, como **Guarda antes tus 3 cambios.**

- **Cambiar a esta rama** lleva el clon a esa rama con `git switch`. Solo se ejecuta cuando el clon no tiene cambios sin guardar, ni conflictos, ni un merge o rebase en curso, y nunca hace fetch ni pregunta nada.
- En una rama remota como `origin/feature`, crea una rama local `feature` que sigue a la remota. Cuando ya existe una `feature` local que sigue a otra cosa, la entrada queda bloqueada y lo dice.
- Una rama que tiene activa otra carpeta del clon (un worktree enlazado) queda bloqueada, y la frase nombra esa carpeta.
- Los clones parciales y los clones con archivos de Git LFS quedan bloqueados, porque cambiar de rama podría descargar archivos: cámbialos en tu terminal.
- En una versión, **Cambiar a esta versión** queda bloqueada: cambiar a una sola versión se queda en tu terminal.
- Tras un cambio de rama, **Estás aquí** se desliza a su nueva fila, y la barra de estado dice cuántos archivos cambiaron en la carpeta, con **Volver** para devolver el clon a la rama en la que estaba. Un cambio rechazado deja su motivo en la barra de estado hasta que lo descartas.
- En la pestaña de un host, el cambio de rama se ejecuta en ese host. Un host de solo lectura muestra el cambio bloqueado y lo rechaza.

**Configuración git** muestra **Contenido explicado de .git/config**: cada valor que Git usa para el autor del commit, la URL de fetch, los helpers de credenciales y el nombre de usuario de inicio de sesión, con su origen. Un valor que difiere de la cuenta se resalta con el motivo, como un `user.email` en la configuración del repositorio. **Reparar** aplica el mantenimiento de clones de Gitbox, **Corregir credencial** abre la pantalla de credenciales (también se ofrece cuando la última comprobación falló o el token caduca en 14 días o menos), **Abrir .git/config** abre el archivo y **Comprobar de nuevo** lo vuelve a leer.

### Guardar una versión y publicar

Guardo y publico el camino feliz desde la ventana; todo lo demás se queda en mi terminal o editor.

- **Guardar versión** hace un commit de los archivos que elijo. Los archivos modificados empiezan elegidos y los nuevos sin elegir. Describo la versión y pulso **Guardar versión**, o Cmd+Enter en macOS y Ctrl+Enter en el resto. El mensaje llega a Git sin cambios, los hooks se ejecutan y nada se prepara por partes, se enmienda ni se omite.
- **Se guarda como** nombra el nombre y el correo de la cuenta: Gitbox escribe cada versión como la cuenta, diga lo que diga la configuración del clon. Solo lo rechaza cuando no puede confirmar esa identidad, por una sobrescritura o un `.git/config` ilegible; una credencial que no se ha comprobado hace poco sigue guardando, porque no cambia a quién nombra la versión.
- El formulario lo rechaza con un candado y una frase, nunca en rojo, en una versión separada, con conflictos, con un merge o rebase en curso, con un archivo preparado a medias, con una clave de firma que necesita una contraseña o un toque, o con un clon que ha cambiado desde que lo abrí. **Cambios** lista cada comprobación.
- **Publicar** ejecuta un `git push` sencillo de la rama actual. Gitbox hace fetch antes y solo publica cuando el clon ya tiene todas las versiones del servidor, así que solo añade versiones y nunca sobrescribe ninguna. Al pasar el puntero por encima dibuja la nube adonde van las versiones.
- Una rama sin copia en el servidor pregunta antes: **Crear y publicar** la crea en el servidor y la sigue desde entonces.
- Cuando el servidor tiene versiones nuevas, **Traer actualizaciones** ejecuta **Pull** (solo avance rápido). Cuando los dos lados tienen versiones nuevas, Publicar muestra un candado y **Abrir terminal**.
- Un hook que lo rechaza, un fallo de firma, una rama protegida, un push que el servidor rechaza o una cuenta sin permiso de escritura tienen cada uno su explicación y pasan el siguiente paso a la terminal o a la pantalla de credenciales. Los [scopes del token](credentials.md#scopes-del-token-por-capacidad) indican lo que necesita cada proveedor.
- Un host remoto de solo lectura atenúa Guardar versión y Publicar y dice por qué.

### Insignias de pull requests

Con **PR / revisiones** activado, las filas muestran 📝 con las pull requests abiertas de las que la cuenta es autora y 👀 con las que esperan su revisión. Haz clic en una insignia para recorrerlas en la barra de estado con **Siguiente PR**, un enlace a cada una, un enlace a todas las pull requests en el proveedor y **Cerrar**. "La lista puede estar incompleta." significa que el proveedor devolvió una lista parcial.

## Qué significan los mensajes

| Mensaje | Qué hacer |
| --- | --- |
| No se puede conectar con el servidor, La operación de Git agotó el tiempo de espera, El servidor tardó demasiado en responder | Comprueba la conexión y haz clic en **Reintentar**. |
| Debes iniciar sesión | Haz clic en **Arreglar credencial**. |
| Al token le faltan permisos | Haz clic en **Abrir página de tokens** y crea un token con los permisos indicados. |
| Acceso denegado, El servidor no encontró el recurso, No se encuentra el repositorio en línea | Comprueba que el elemento existe y que la cuenta tiene acceso. |
| Servidor ocupado, inténtalo más tarde, El servidor ha devuelto un error | Espera y después **Reintentar**. |
| Cambios en el clon | **Abrir en el editor**: Gitbox solo actualiza clones limpios. |
| Las ramas necesitan una fusión, Hay conflictos pendientes, No hay rama de seguimiento | **Abrir terminal** y arréglalo con una herramienta de Git. |
| El repositorio está ocupado | Otro proceso de Git lo tiene bloqueado. Espera y después **Reintentar**. |
| Se canceló la operación de Git | Iníciala de nuevo. |
| Repositorio Git no disponible | Comprueba que la carpeta configurada contiene el clon. |
| No se encuentra la copia en línea | Comprueba el acceso. **Volver a añadir el repositorio en línea…** crea un repositorio en línea vacío, y el historial del clon se publica aparte con una herramienta de Git. **Dejar de mostrar este proyecto** conserva la carpeta. |
| Unidad desconectada | Vuelve a conectar la unidad o monta la carpeta. |
| Gitbox ha pausado este clon por seguridad | La configuración propia del clon fija `core.hooksPath` fuera del clon, `core.fsmonitor` a un programa, o una regla `url.*.insteadOf` que envía el origin a otro sitio. Abre **Cómo arreglarlo**, ejecuta el primer comando para encontrar el ajuste, quítalo si nadie lo añadió a propósito y vuelve a hacer fetch. La configuración global y de sistema de Git nunca pausa un clon. |
| Algo ha fallado | **Mostrar detalles** cuando esté disponible. |

## Clones encontrados en disco

Gitbox escanea las raíces de clonado al arrancar, al recibir el foco la ventana, después de **Fetch de todo** y cuando cambian las raíces. Un clon que reconoce se une a su cuenta en el sitio, un clon movido conserva su entrada, uno borrado muestra **No clonado** y uno bajo una raíz que falta muestra **Raíz no disponible**. Gitbox nunca mueve un clon.

Un clon se reconoce cuando una cuenta de su servidor puntúa por encima de todas las demás y por encima de una simple coincidencia de servidor: el propietario de la URL es igual al nombre de usuario (+3), el clon está en la carpeta de la cuenta (+5), la URL HTTPS incluye el nombre de usuario (+10) o `credential.<url>.username` lo nombra (+10). Los clones adoptados reciben aislamiento de credenciales, la identidad de la cuenta y una URL remota que coincide.

![El diálogo Clones sin ubicar: un aviso de carpetas omitidas con Mostrar carpetas y después tres clones con sus motivos (sin remoto, ninguna cuenta en este servidor, coinciden varias cuentas), un selector Cuenta con Adoptar, Añadir cuenta, botones de carpeta y de terminal, e Ignorar](../../assets/screenshot-found-on-disk.png)

El resto espera en **Clones sin ubicar**, que se abre desde **Encontrados en disco**, con un motivo:

- **solo coincide el servidor** o **coinciden varias cuentas**: elige la cuenta.
- **ninguna cuenta en este servidor**: **Añadir cuenta** y después **Adoptar**.
- **sin remoto**: ejecuta `git remote add origin <url>` en un terminal.
- **ya gestionado en otra ruta**: ignora la copia extra.
- **un worktree de git de otro clon**: adopta en su lugar el clon principal.
- **Este clon cambió durante el escaneo.**: haz clic en **Volver a escanear**.

**Adoptar** coloca el clon en la cuenta elegida. **Ignorar** lo oculta; **Mostrar ignorados** muestra los clones ignorados con **Dejar de ignorar**. Cada fila tiene botones de carpeta y de terminal para inspeccionar antes el clon.

La lista también agrupa las carpetas que el escaneo omitió. Las raíces se escanean con ocho niveles de profundidad y los contenedores hasta su profundidad de escaneo anidado; **Escanear N niveles** aumenta esa profundidad en uno. **Mostrar carpetas** las muestra. Las carpetas ilegibles necesitan que se revisen sus permisos.

Si Gitbox no puede reparar la configuración de un clon adoptado, **Requiere atención** explica por qué; corrige la causa y haz clic en **Reintentar reparación**.

## Acciones del clon

Una fila clonada tiene tres botones de lanzamiento: el primer harness de IA, el primer editor y el perfil de terminal predeterminado. Su menú ⋯ contiene:

1. **Abrir**: **Ir al repo** y **Mostrar en Finder** (**Mostrar en el Explorador** en Windows, **Mostrar en el gestor de archivos** en Linux).
2. **Abrir con**: todos los harnesses y editores, el perfil de terminal predeterminado y los preferidos. La herramienta del botón de la fila lleva la etiqueta **predeterminado**. En una fila que aún no está clonada, estas entradas indican que primero hay que clonar.
3. **Mantenimiento**: **Limpiar ramas**, **Marcar como contenedor multi-repo** o **Desmarcar como contenedor multi-repo**, **Elegir workspace…** y **Volver a buscar clones anidados** ([Personalizar Gitbox](customizing.md#workspaces-de-vs-code-y-contenedores-multi-repo)).
4. **Dejar de mostrar este proyecto** y **Eliminar carpeta del clon…**.

![El menú ⋯ de un clon con las secciones Abrir, Abrir con y Mantenimiento, Dejar de mostrar este proyecto y Eliminar carpeta del clon…](../../assets/screenshot-menu.png)

**Limpiar ramas** muestra una vista previa de las ramas obsoletas como **Upstream eliminado**, **Fusionadas** y **Squashed**, y borra solo las fusionadas, después de comprobar de nuevo cada punta. Las ramas que están en uso en otro worktree, en un rebase o un bisect, o que son la predeterminada, se quedan. Revisa los demás grupos con **Abrir en una terminal**.

### Worktrees enlazados

En **Todos los repos** y en la vista de una cuenta, cada worktree enlazado de un clon aparece en su propia fila debajo del clon, ordenado por nombre de carpeta. La fila muestra el nombre y la ruta de la carpeta, la rama o **HEAD desacoplado**, una etiqueta **bloqueado** cuando `git worktree lock` lo protege, y **cambios locales** con los recuentos de modificados, sin seguimiento y en conflicto, o **sin cambios locales**. **cambios sin comprobar** significa que Gitbox se quedó sin tiempo al leerlo; la próxima comprobación lo completa.

La fila tiene los tres botones de lanzamiento del clon y un menú ⋯ con **Mostrar en Finder** (o en el Explorador, o en el gestor de archivos) y **Abrir con**. Abren la carpeta del worktree, como la cuenta del clon, con el mismo aviso de la CLI de GitHub que el clon. Un worktree cuya carpeta ya no existe muestra **falta la carpeta** y solo su ruta; Git guarda su registro hasta que se poda en un terminal. Por encima de 32 worktrees, una línea indica **y N worktrees enlazados más**.

Gitbox solo enumera los worktrees: crearlos, quitarlos y podarlos sigue siendo cosa de Git. Una carpeta de worktree encontrada bajo una raíz de clonado nunca se une a una cuenta como clon.

## Acciones de la cuenta

El menú ⋯ de la cuenta, en su tarjeta y en su cabecera de **Todos los repos**, actúa sobre la carpeta de la cuenta: **Ir a la cuenta**, **Mostrar en Finder** (o en el Explorador, o en el gestor de archivos), **Abrir con**, **Buscar proyectos**, **Crear repo**, **Editar cuenta…**, **Cambiar credencial…** y **Eliminar cuenta**. La carpeta existe en cuanto hay un clon dentro.

### Crear repositorios

**Crear** o **Crear repo** pide el **Propietario**, un **Nombre** (letras, dígitos, `.`, `_`, `-`; los espacios se convierten en guiones), una **Descripción**, **Privado** (activado por defecto) y **Clonar después de crear** (activado, lo que convierte el botón en **Crear y clonar**). Con varias raíces, **Raíz de clonado** elige el destino.

### Editar una cuenta

**Editar cuenta…** cambia la **Clave de cuenta** (letras, números y guiones; un cambio de nombre conserva las carpetas y mueve las credenciales, con **Reintentar** si falla un paso), el proveedor, la URL, el nombre de usuario, el nombre, el correo y la rama predeterminada, y **Fetches a la vez**. **Predeterminado (2)** evita que un servidor lento retrase a los demás; las cuentas de un mismo servidor comparten sus huecos y gana el valor más bajo, con 8 fetches como máximo en total. **Carpetas de los harnesses de IA** da a un harness su propia carpeta para esta cuenta ([Personalizar Gitbox](customizing.md#carpetas-de-harness-por-cuenta)); una que falta o no es válida señala la tarjeta de cuenta.

**Cambiar credencial…** verifica y guarda una credencial nueva antes de actualizar los clones y limpiar la anterior. **Eliminar la credencial {type} actual** borra el secreto. Consulta [Credenciales](credentials.md).

### Mover un repositorio a otra cuenta

Gitbox no transfiere repositorios; usa la transferencia del proveedor. Para copiar uno a otro proveedor, ejecuta `git clone --bare <source-url>` y después `git push --all <destination-url>` y `git push --tags <destination-url>` hacia un destino vacío. Después añádelo con **Buscar**.

## Quitar proyectos y cuentas

**Dejar de mostrar este proyecto** quita la entrada y conserva la carpeta. **Mostrar ignorados** en **Clones sin ubicar** la recupera.

**Eliminar carpeta del clon…** borra la carpeta y la entrada después de **Sí, eliminar para siempre**. Cuando el upstream ha desaparecido, el clon puede ser la única copia que queda, y los commits sin push y los cambios locales se pierden para siempre. Un clon que contiene otro repositorio o worktrees enlazados necesita un tratamiento aparte. Si la carpeta no se puede quitar, la entrada se queda.

**Eliminar cuenta** pide el nombre de la cuenta y después quita la cuenta, su token y su clave SSH con su entrada `Host`. Las carpetas de los clones se quedan salvo que se seleccione **Eliminar también del disco las carpetas de los clones gestionados**; si una no se puede quitar, la cuenta se queda para reintentarlo.

El icono de la papelera activa el modo borrar: cada fila recibe una ✕ que pregunta antes de quitar, y la barra de estado ofrece **Salir**. En la pestaña de un host, todo esto actúa sobre el host.

## Editar gitbox.json a mano

Gitbox vuelve a cargar `gitbox.json` cuando su ventana recupera el foco. Cuando una edición externa y un guardado de Gitbox tocan el mismo ajuste, Gitbox conserva la edición externa y ofrece **Reintentar**. Consulta la [Referencia de configuración](config-reference.md).
