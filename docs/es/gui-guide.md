<p align="center">
  <img src="../../assets/screenshot-advanced.png" alt="Gitbox: la barra lateral de cuentas y la vista Requiere atención" width="800" />
</p>

# Gitbox desktop — guía de usuario

Gitbox es una app de escritorio que mantiene tus proyectos Git organizados y al día, incluso cuando trabajas con varias cuentas en GitHub, GitLab, Gitea, Forgejo y Bitbucket.

Esta guía cubre todo, desde el primer arranque hasta el uso diario.

## Instalación

Descarga el instalador para tu plataforma desde la página de [Releases](https://github.com/LuisPalacios/gitbox/releases):

- **Windows** — `gitbox-win-amd64-setup.exe` instala `GitboxApp.exe` en Program Files con accesos en el menú Inicio.
- **macOS** — `gitbox-macos-arm64.dmg` o `gitbox-macos-amd64.dmg`, para macOS 13 Ventura o posterior. Abre el DMG y ejecuta su script de instalación desde Terminal.
- **Linux** — `gitbox-x86_64.AppImage`, autocontenido: descárgalo y ejecútalo.

También puedes descargar un archivo ZIP (`gitbox-<platform>-<arch>.zip`) y extraerlo a mano. Cada uno contiene solo la app: `GitboxApp.exe`, `GitboxApp.app` o `GitboxApp`.

> **macOS:** Apple no firma la app. El DMG incluye un script "Install Gitbox" que copia `GitboxApp.app` a `/Applications/` y elimina los flags de cuarentena. Ejecuta `bash "/Volumes/gitbox/Install Gitbox.command"` desde Terminal. Para una instalación manual, ejecuta `xattr -cr /path/to/GitboxApp.app`.

Gitbox llama a herramientas que ya están en el sistema: **Git** en tu PATH y [Git Credential Manager](https://github.com/git-ecosystem/git-credential-manager) para las cuentas GCM. **Preferencias → Herramientas → Diagnóstico → Comprobación del sistema** lista lo que falte con el comando de instalación para tu SO. Consulta [Comprobación del sistema](#comprobación-del-sistema).

### Script de bootstrap

En macOS, Linux o Windows (Git Bash), el script de bootstrap descarga la última release e instala la app:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/LuisPalacios/gitbox/main/scripts/bootstrap.sh)
```

Usa `--version <tag>` para una release concreta o `--prefix <dir>` para cambiar el directorio de instalación (por defecto `~/bin`; macOS instala `GitboxApp.app` en `/Applications/`).

En Linux el script también registra la app en el menú Activities, para que puedas buscar "Gitbox" o arrastrarla al dock. Omítelo con `--no-desktop`, o ejecútalo más tarde por separado:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/LuisPalacios/gitbox/main/scripts/register-gitbox.sh)
```

Pasa `--uninstall` al mismo script para eliminar la entrada del menú. Las actualizaciones desde la app y las ejecuciones posteriores del bootstrap no necesitan volver a registrarla.

En Windows el setup exe y el script de bootstrap son alternativas: el setup exe instala en Program Files con una entrada en el menú Inicio; el script de bootstrap, en `~/bin` sin ninguna. Elige uno. Cuando el script de bootstrap encuentra una copia del setup exe, avisa de que el menú Inicio sigue abriendo esa copia y la deja donde está. También detecta una instalación a medio quitar (una entrada de desinstalación cuyos archivos ya no existen) e imprime los comandos para limpiarla.

Los hosts headless no pueden ejecutar la app. Ahí, `--cli-only` instala la última CLI `gitbox` 1.x de la línea de mantenimiento v1. El script la elige por su cuenta en Linux cuando no está definida ni `DISPLAY` ni `WAYLAND_DISPLAY`.

### Linux AppImage

Descarga la AppImage, dale permiso de ejecución y ejecútala:

```bash
chmod +x gitbox-x86_64.AppImage
./gitbox-x86_64.AppImage
```

La app necesita un entorno de escritorio con servidor de pantalla (X11 o Wayland).

## Paso 1: primer arranque

La primera vez que abres Gitbox, una configuración guiada corta te lleva por tres pasos:

1. **¿Dónde guardas tus proyectos?** — elige tu primera **raíz de clonado**, la carpeta donde viven tus proyectos en disco, como `~/00.git` o `C:\repos`. La vista previa muestra la estructura de carpetas y cuenta los proyectos cercanos. Los clones existentes conservan su ubicación. Elige **Configuración guiada** para seguir con los dos pasos siguientes, u **Omitir y abrir gitbox** para ir directamente al panel. Las dos opciones guardan la carpeta. Puedes añadir más raíces después en Preferencias.
2. **Conecta dónde están guardados tus proyectos** — elige GitHub, GitLab, Bitbucket o la tarjeta **Forgejo** y **Gitea** (después elige cuál y escribe la dirección del servidor). Escribe tu usuario, tu nombre y tu email. El nombre y el email vienen rellenos desde tu identidad global de git cuando la tiene, y aparecen en los cambios que guardes. Gitbox sugiere un nombre para la carpeta de la cuenta, como `github-alice`. Elige **Editar nombre de carpeta** para cambiarlo antes de iniciar sesión. Haz clic en **Iniciar sesión con el navegador** e inicia sesión. Gitbox usa Git Credential Manager (GCM) para esto.
3. **Elige tu primer proyecto** — comprueba el proveedor, el servidor y el usuario conectados. Elige un proyecto para descargar o uno de los clones existentes para esa cuenta. Cuando la raíz ya tiene clones, el paso empieza en **Usar un proyecto existente**; **Descargar un proyecto** cambia a una descarga. Comprueba la carpeta exacta del proyecto y confirma. Cuando el proyecto esté listo, abre el panel. Puedes añadir más proyectos desde la vista de la cuenta.

Si GCM no está instalado, el paso 2 muestra cómo instalarlo y ofrece **Usar un token**, que enlaza a la página donde creas un token y te pide pegarlo. Si el inicio de sesión falla, puedes usar **Reintentar**, cambiar a un token o volver atrás con **Cambiar los datos**.

También puedes usar **Omitir por ahora** en los pasos 2 y 3 y añadir cuentas más tarde. Tras omitir, **Requiere atención** muestra **Añadir cuenta**, que abre el formulario de la cuenta. Si sales después del primer paso, el siguiente arranque abre la pantalla principal; termina desde **Añadir cuenta** en la barra lateral.

En los arranques posteriores, Gitbox muestra tus clones, preferencias y la anidación de contenedores al instante, antes de que terminen las comprobaciones de estado. Los indicadores giratorios marcan los clones que todavía está comprobando o a los que está haciendo fetch.

## Paso 2: añadir cuentas

Una cuenta le dice a Gitbox quién eres en un servidor concreto, por ejemplo tu cuenta de GitHub o el GitLab de tu empresa.

**Añadir cuenta** en la barra lateral abre el formulario de la cuenta, que también ofrece SSH y te deja elegir la clave de cuenta. Rellena:

1. **Clave de cuenta** — un nombre corto que eliges, como `github-personal`. También se convierte en el nombre de la carpeta en disco.
2. **Proveedor** — GitHub, GitLab, Gitea, Forgejo o Bitbucket.
3. **URL** — la dirección del servidor. Para GitHub es `https://github.com`.
4. **Usuario de Git** — tu nombre de cuenta en ese servicio.
5. **Nombre y Email** — la identidad que usan tus commits de Git.
6. **Tipo de credencial** — cómo se autentica Gitbox (ver más abajo).

### Configurar credenciales

Después de crear la cuenta, Gitbox necesita una forma de iniciar sesión en tu proveedor. Hay tres opciones:

- **GCM (Git Credential Manager)** — la más sencilla. Gitbox abre tu navegador para que inicies sesión. Es la mejor para GitHub y GitLab.
- **Token (personal access token)** — creas un token en el sitio web de tu proveedor y lo pegas en Gitbox. La app te dice qué URL visitar y qué permisos seleccionar.
- **SSH** — Gitbox genera un par de claves. Copias la clave pública y la añades a los ajustes de tu proveedor; la app te da el enlace directo.

Cuando la credencial funciona, la entrada de la cuenta en la barra lateral y su tarjeta indican **La credencial funciona** junto a una marca verde. Para los detalles de cada tipo y sus permisos, consulta [credentials.md](credentials.md).

## Paso 3: encontrar y añadir proyectos

Selecciona la cuenta en la barra lateral y haz clic en **Buscar** en su tarjeta, o elige **Buscar proyectos…** en el menú ⋯ de la cuenta. Gitbox pide a tu proveedor todos los repositorios que tu cuenta puede ver y los lista de la A a la Z.

- **Campo de búsqueda** — escribe para filtrar la lista.
- **Seleccionar todo** — selecciona todo lo visible, respetando el filtro.
- **Ya añadidos** — los repos que ya están en tu config aparecen atenuados y no se pueden seleccionar de nuevo.

Elige los que quieras y haz clic en **Añadir y Pull**. Gitbox los guarda en tu config y los clona en la raíz de clonado de la cuenta. Con dos o más raíces, primero pregunta a cuál van.

Discovery solo añade repos a tu config; nunca los elimina.

## Día a día

Cierra cualquier diálogo con **Escape** o haciendo clic fuera de él, sobre la ventana atenuada. Los diálogos ocupados o que necesitan una decisión explícita (un clon en curso, una confirmación en marcha) siguen abiertos hasta que terminan. Los nombres de cuenta, las filas de repo y las insignias de organización también responden a **Enter** y **Espacio** cuando llegas a ellos con **Tab**.

Si otra ventana o un editor cambia el archivo de configuración mientras trabajo, Gitbox conserva la edición externa. El aviso ofrece **Reintentar** para ajustes como los indicadores de pull requests, la comprobación del gitignore global y la profundidad del escaneo anidado.

Con los indicadores de PR activados, las filas muestran insignias con los conteos de tus PR abiertos (📝) y de los PR que esperan tu revisión (👀). Haz clic en una insignia para ver los PR.

### Configuración git

Hago clic en un proyecto clonado, incluso si su árbol de trabajo está limpio, y selecciono la pestaña **Configuración git**. Un recuadro con aspecto de archivo titulado **Contenido explicado de .git/config** enumera cada valor que Git usa para el clon con un nombre en lenguaje claro, su clave de Git y su origen: la configuración del repositorio, la configuración global, la cuenta de Gitbox u otro ámbito de Git, como un archivo incluido. Cubre el nombre y el correo de autor de los commits, la URL de descarga, los gestores de credenciales y, en las cuentas con token y GCM, el usuario de acceso. El recuadro muestra un valor solo cuando coincide con la cuenta y oculta cualquier otro valor. El panel lee la configuración en el equipo que aloja el clon.

Cuando todos los valores coinciden con la cuenta, el panel muestra una confirmación y un enlace **Comprobar de nuevo**. Una nota indica cuándo Gitbox no tiene ninguna verificación de credenciales satisfactoria reciente. Si la última verificación falló o el token caduca en 14 días o menos, el panel también ofrece **Corregir credencial**.

Cuando un valor no coincide, el panel resalta su fila y explica el motivo, por ejemplo un `author.email` en la configuración del repositorio que anula el correo de la cuenta. Uso **Reparar** para aplicar el mantenimiento habitual del clon, **Corregir credencial** para abrir los ajustes de credenciales de la cuenta o **Abrir .git/config** para editar la configuración compartida de Git del clon local. En una ventana remota edito el archivo en el equipo que aloja el clon. Selecciono **Comprobar de nuevo** después de hacer una edición manual.

### Vista completa

El panel muestra la barra del logo, las pestañas de sesión y, debajo, una tarjeta redondeada con la barra lateral, la vista seleccionada y la franja de estado inferior. El logo de GitBox del extremo izquierdo pliega la barra lateral. La [píldora de actualización](#notificación-de-actualización) aparece junto al título GitBox. Los botones Pull de todo, Fetch de todo, Modo borrar, tema y Preferencias están a la derecha.

La franja de estado inferior reserva dos líneas desde el arranque, así que la barra lateral y el comienzo de la vista seleccionada se quedan en su sitio. La primera línea queda vacía cuando no hay nada que comunicar. Da prioridad al bloqueo de la sesión, luego a los errores, al pull request seleccionado, a los avisos, al progreso y a los mensajes informativos. La segunda línea muestra normalmente los recuentos en directo de clones y mirrors. Cede temporalmente el sitio a un segundo mensaje urgente o a los detalles que abro, y luego recupera los recuentos actuales. **+N avisos** me permite revisar los demás mensajes pendientes en esa línea. La franja no alterna los mensajes por sí sola.

La tarjeta lleva una banda de 4 px en su borde superior: gris en este ordenador y del color del equipo en un equipo remoto, así que cambiar de sesión nunca mueve el contenido. En macOS la ventana no tiene fila de título: los controles de la ventana están a la izquierda de la barra del logo, arrastrar la barra del logo o el espacio libre alrededor de las pestañas mueve la ventana, y un doble clic ahí hace lo que indica el ajuste del sistema para el doble clic en la barra de título: ampliar, rellenar, minimizar o nada. En Windows y Linux la ventana conserva el marco del sistema.

La ventana se abre con 1040 px de ancho la primera vez y puede encogerse hasta 640 × 480. No crece más allá de la barra lateral más 1100 px de contenido, y al plegar la barra lateral su ancho pasa al contenido.

### La barra lateral

La barra lateral de la izquierda elige qué muestra el área principal:

- **Requiere atención** — primero las cuentas cuya credencial necesita un arreglo, cada una con su botón de arreglo, y después cada repo que te necesita, agrupados como necesita ayuda, trabajo local, por detrás y no clonado. Dentro de cada grupo, las filas quedan bajo una cabecera por cuenta, en orden alfabético. Un contenedor anida los clones que tiene al lado, como en Todos los repos; un clon cuyo contenedor está en otro grupo muestra una etiqueta "en \<parent\>". Una fila que pasa a estar bien mientras miras, después de un clonado o un pull por ejemplo, sale de la vista al momento. Cuando nada te necesita, la vista lo dice.
- **Todos los repos** — cada clon, agrupado por cuenta, en orden alfabético.
- **Cuentas** — una entrada por cuenta con el logo de su proveedor, una pequeña marca de salud, su nombre, su salud en palabras y cuántos repos te necesitan. Haz clic en una para abrir la vista de la cuenta.
- **Más** — bajo el separador inferior, todo lo que no es una cuenta:
  - **Añadir cuenta** — consulta el [Paso 2](#paso-2-añadir-cuentas).
  - **Encontrados en disco** — aparece cuando Gitbox encuentra clones en disco que no ha podido ubicar por su cuenta, con cuántos son, o cuando has ignorado alguno. Abre **Clones sin ubicar** (consulta [Clones encontrados en disco](#clones-encontrados-en-disco)).
  - **Mirrors** — consulta [Mirrors](#mirrors).

El logo de GitBox de arriba a la izquierda, o ⌘B en macOS y Ctrl+B en el resto, pliega la barra lateral a un riel de iconos. El riel mantiene los logos de los proveedores con su marca de salud y su conteo de atención; al pasar el ratón sobre uno se ven el nombre de la cuenta y su salud, y un clic cambia a ella. En una ventana de menos de 780 px la barra lateral siempre se muestra como el riel, y el logo abre la barra lateral completa sobre el contenido hasta que eliges una vista. ⌘B y Ctrl+B funcionan en todas las sesiones: en la pestaña de este ordenador, en la pestaña de un equipo y en una ventana remota, y cada sesión guarda su propia barra lateral plegada. No hacen nada mientras escribo en un campo, durante la configuración inicial ni en la pantalla de error de configuración.

Gitbox recuerda la última vista y la barra lateral plegada entre reinicios, y cada sesión conserva su propia barra lateral plegada. Si esa cuenta ya no existe, se abre Requiere atención en su lugar. Renombrar una cuenta conserva su vista.

### Entender la tarjeta de cuenta

La vista de una cuenta empieza con una tarjeta de tres líneas:

1. **Marca de salud y nombre** a la izquierda; haz clic en el nombre para editar la cuenta. El proveedor y el menú ⋯ de la cuenta están a la derecha.
2. **Salud en palabras**: La credencial funciona, Funciona, con un aviso, Sin conexión · no se llega al servidor, La credencial ha fallado o Sin credencial configurada. Cuando algo necesita arreglo, el botón de la derecha lo hace: **Reintentar** vuelve a comprobar una cuenta sin conexión, y **Arreglar credencial** o **Configurar credencial** abren la pantalla de credenciales. Al pasar el ratón sobre las palabras se ven el tipo de credencial y sus mensajes.
3. **Conteos**: cuántos repos tiene la cuenta y cuántos te necesitan. **Buscar** descubre repos y **+ Crear** crea uno. Ambos se deshabilitan, con el motivo al pasar el ratón, cuando la credencial no llega a la API del proveedor. **Pull** actualiza solo los clones de esta cuenta (consulta [Pull de todo](#pull-de-todo)).

Cuando a un token de GitHub o GitLab que funciona le quedan 14 días o menos para caducar, la salud en palabras pasa a **El token caduca en N días** en naranja, y **Cambiar token** abre la pantalla de credenciales. La entrada de la barra lateral y su tooltip dicen lo mismo. Al pasar el ratón sobre las palabras también se ve la fecha de caducidad de cualquier token que la tenga. Las APIs de Gitea, Forgejo y Bitbucket no informan de la caducidad de los tokens, así que esas cuentas nunca muestran este aviso.

Una credencial ausente o rota tiñe la tarjeta de rojo claro, y un aviso la tiñe de naranja. Los clones de la cuenta siguen a la tarjeta, en orden alfabético. Un clon anidado en el contenedor de otra cuenta aparece aquí con una etiqueta "en \<parent\>"; **Todos los repos** lo mantiene bajo su contenedor, mientras que sus acciones siguen usando su propia cuenta.

### Contraer y expandir

La vista **Todos los repos** se pliega a dos niveles, y la vista de una cuenta también pliega los clones padre:

- **Grupos de cuenta** — cada cuenta va en su propia tarjeta suave, aquí y en **Requiere atención**. Su nombre, en mayúsculas y en el color de su proveedor (GitHub índigo, GitLab naranja, Gitea verde, Forgejo rojo, Bitbucket azul), queda en la columna de los puntos de estado de debajo, junto al triángulo ▾ relleno que cuelga a su izquierda. Haz clic en la barra de cabecera o en el nombre para plegar su lista de clones. La cabecera siempre muestra cuántos clones contiene y cuántos requieren atención, plegada o no, así que un problema nunca queda oculto tras un pliegue. El menú ⋯ de la cabecera sigue funcionando y nunca pliega el grupo.
- **Clones con clones debajo** — un clon que tiene clones anidados o carpetas de workspace aún sin clonar bajo él muestra un chevron ▾ de línea en lugar de su punto de estado, así que su nombre queda alineado con el de sus hermanos; sus palabras de estado siguen diciendo cómo está. Haz clic en el chevron para plegar todo lo que hay debajo, a cualquier profundidad. Cuando el clon tiene actualizaciones, cambios locales u otros detalles que revisar, su nombre abre el panel de detalle; en caso contrario, su nombre también pliega los hijos. Una fila plegada muestra cuántas filas oculta y cuántas de ellas requieren atención.

Gitbox recuerda lo que pliegas entre reinicios (`global.collapsed` en `gitbox.json`) y olvida las entradas de cuentas o clones que borras o renombras.

### Mantener proyectos sincronizados

#### Comprobación automática

Gitbox vigila tus proyectos y muestra su estado:

- **Al día** (verde) — coincide con el remoto.
- **N por detrás** (magenta) — el remoto tiene N commits nuevos que puedes traer.
- **N cambios locales · protegidos** (naranja) — tienes trabajo sin commitear, y nada en Gitbox lo toca.
- **N por delante** (azul) — tienes N commits que no has subido con push.
- **Divergido**, **Conflicto**, **Upstream eliminado** y **Error** (rojo) — el repo necesita una revisión; haz clic en él para ver los detalles.
- **No clonado** (gris) — el repo todavía no está en este ordenador; **Clonar** lo descarga.
- **Raíz no disponible** (gris) — su raíz de clonado no está, por ejemplo un disco desconectado. No se pierde nada: el repo vuelve cuando vuelve la raíz.
- **Rama local** (verde) — en una feature branch sin upstream tracking, lo cual es normal.
- **No upstream** (gris) — la rama predeterminada no tiene upstream tracking y requiere atención. Gitbox espera a identificar la rama predeterminada antes de contabilizar una rama sin upstream como guardada o que requiere atención.

Los clones aparecen siempre en orden alfabético del nombre que muestra la fila, también los anidados. Cuando alguna fila de una lista te necesita, las filas sin nada que hacer se atenúan ligeramente hasta que pasas el ratón por encima, para que los problemas destaquen.

Un repo con checkout en una rama no predeterminada muestra una pequeña insignia de rama junto a su nombre, como `feature-xyz`. Un detached HEAD muestra una insignia roja `desacoplado`.

#### Pull de todo

Haz clic en **Pull de todo** (icono de flecha hacia abajo) en la barra del logo para comprobar si hay actualizaciones para los clones configurados. Gitbox actualiza los clones limpios que están por detrás de su upstream conocido con `git pull --ff-only --no-autostash --prune` y luego clona los repositorios cuyo destino no existe. El botón **Pull · solo FF** de una fila por detrás comprueba las mismas condiciones locales y puede descubrir commits más recientes en el upstream al pulsarlo.

**Pull** en la tarjeta de una cuenta hace lo mismo solo con los clones de esa cuenta y no toca ninguna otra cuenta. Sigue la misma preferencia de plan y las mismas reglas de seguridad, y tanto el progreso como el resultado nombran la cuenta en la franja de estado inferior. Mientras se ejecuta cualquier pull, Gitbox deshabilita Pull de todo y el **Pull** de todas las cuentas. El **Pull** de una cuenta se deshabilita cuando ninguno de sus clones está por detrás o falta, se oculta en el modo de borrado y no está disponible mientras un equipo remoto está desconectado.

**Pull de todo** solo abre primero un plan si lo activo. El plan indica cada repositorio, la acción prevista y el motivo para omitirlo, si lo hay. En Preferencias, **Mostrar plan antes de Pull de todo** es Sí o No, y No por defecto; un valor `auto` que guardaron versiones anteriores se lee como No. Gitbox guarda la elección de la sesión que muestra la ventana, en `global.local.show_pull_plan` para este ordenador o en la entrada del remoto para un equipo remoto; una sesión sin elección propia usa `global.show_pull_plan`.

El plan usa la última comprobación completa del estado local. Gitbox avisa de que el plan puede estar desactualizado si falta la comprobación, si corresponde a una configuración anterior o si se hizo antes de un fetch. **Cancelar** lo cierra. **Continuar** vuelve a comprobar las descargas y actualizaciones previstas antes de iniciarlas. Los nuevos candidatos esperan a la siguiente ejecución. El resultado cuenta los proyectos que Gitbox pensaba cambiar pero tuvo que omitir, por ejemplo si edité archivos después de abrir el plan.

El estado da prioridad a los conflictos sin resolver y a los cambios locales sobre el historial de la rama. Antes de un pull, Gitbox vuelve a comprobar el árbol de trabajo y omite el clon si encuentra cambios locales, conflictos o una operación en curso. Pasa el puntero sobre el estado de la fila para ver por qué Gitbox lo omitió. El resultado cuenta estas omisiones por separado de los fallos. Un editor aún puede escribir después de la última comprobación. Si Git rechaza el pull porque la edición coincide con la actualización, la fila muestra el nuevo trabajo local sin guardarlo en el stash.

#### Qué significan los mensajes

La vista Requiere atención, los detalles del clon, la tarjeta de la cuenta y el asistente de configuración explican qué ha bloqueado una operación. Gitbox ofrece una acción cuando puede realizarla desde esa pantalla.

| Mensaje | Qué puedo hacer |
| --- | --- |
| No se puede conectar con el servidor | Reviso la conexión y pulso **Reintentar**. |
| Debes iniciar sesión | Pulso **Arreglar credencial** para revisar o sustituir la credencial de la cuenta. |
| Al token le faltan permisos | Pulso **Abrir página de tokens** y uso los permisos indicados para ese proveedor. |
| Servidor ocupado, inténtalo más tarde | Espero. Gitbox ofrece **Reintentar** cuando termina la espera indicada por el servidor. |
| Cambios en el clon | Uso **Abrir en el editor** para revisar los cambios por los que Gitbox omitió la actualización. |
| Las ramas necesitan una fusión | Uso **Abrir terminal** para revisar los historiales con mi herramienta Git. |
| No se encuentra la copia en línea | Primero compruebo el acceso. Si el proveedor y la cuenta lo permiten, **Volver a añadir el repositorio en línea** abre un formulario para crear un repositorio en línea vacío. El clon se queda en el disco. Publico su historial por separado con mi herramienta Git. También puedo usar **Dejar de mostrar este proyecto** en el menú del clon para conservar la carpeta y quitar su entrada. |
| Unidad desconectada | Vuelvo a conectar la unidad o monto la carpeta. |
| Gitbox ha pausado este clon por seguridad | La configuración de Git propia del clon apunta `core.hooksPath` fuera del clon, asigna un programa a `core.fsmonitor` o tiene una regla `url.*.insteadOf` que envía `origin` a otro sitio. La fila nombra el ajuste y dónde está. Abro **Cómo arreglarlo**, copio los comandos, ejecuto el primero para ver el ajuste, lo quito si no lo añadí a propósito y vuelvo a hacer fetch. **Abrir terminal** abre un terminal en el clon. Los ajustes de mi configuración global o de sistema de Git nunca pausan un clon. |
| Algo ha fallado | Puedo usar **Mostrar detalles** si hay un diagnóstico disponible. |

#### Fetch de todo

Haz clic en **Fetch de todo** (icono ↻) para consultar todos los remotos en busca de commits nuevos sin hacer pull. Los indicadores de estado se actualizan para que veas qué cambió antes de hacer pull.

Gitbox pregunta primero a cada servidor qué clones cambiaron: una petición por lote de repositorios para las cuentas de GitHub y GitLab con token, y una consulta ligera por clon para los demás proveedores. Después solo hace fetch de los clones cuya rama por defecto o rama activa cambió, de cualquier clon que no pueda verificar así y de cualquier clon sin fetch desde hace un día, lo que además elimina las ramas borradas en el servidor. Cuando nada cambió, la comprobación no hace ningún fetch. Un fetch de un solo clon desde su fila siempre hace fetch.

#### Progreso y resultados

Mientras se ejecuta Fetch de todo, Pull de todo o el pull de una cuenta, la franja de estado inferior muestra su alcance y progreso. Al terminar, el resultado incluye los clones descargados, actualizados o clonados, los que quedaron por detrás, los que se omitieron por falta de conexión o por seguridad, los fallos y si los cambios locales quedaron intactos. Los mensajes informativos y de éxito desaparecen tras unos segundos. Los errores se quedan hasta que los descartas o Gitbox resuelve su causa. Los fetch del arranque y los periódicos muestran un resultado cuando algo cambia o falla.

Al terminar un clonado o pull, la fila muestra **Comprobando…** mientras Gitbox comprueba los archivos locales. Si encuentra cambios, la fila muestra sus cambios locales.

Otras acciones informan de sus errores de la misma forma, por ejemplo una herramienta que no se abre o un mirror que no se puede añadir.

#### Comprobaciones automáticas

Gitbox mantiene los clones al día en tres niveles, cada uno configurado por sesión en **Preferencias → Este ordenador → Actualizaciones**:

- **Comprobación rápida** — cada 1, 5, 15 o 30 minutos, 5 por defecto, Gitbox compara la rama por defecto y el upstream de la rama actual de cada clon con origin y hace fetch solo de los clones que cambiaron, o que no puede demostrar que no cambiaron. También vuelve a comprobar la salud de las credenciales en segundo plano como mucho cada 5 minutos. El estado de los mirrors y los pull requests siguen el mismo intervalo, nunca más a menudo que cada 5 minutos.
- **Antigüedad máxima del fetch** — un clon cuyo último fetch tiene más de 1, 6, 12 o 24 horas (24 por defecto) recibe un fetch completo con prune en la siguiente comprobación rápida, así que una rama borrada en el upstream desaparece.
- **Barrido en reposo** — mientras no uso Gitbox, hace fetch completo de cada clon, de uno en uno, en el orden de la flota, y sigue donde se quedó. Gitbox cuenta como sin usar cuando su ventana está oculta, minimizada o sin foco, o no recibe ninguna entrada durante 5 minutos; el daemon de un host remoto sin ninguna ventana conectada también cuenta. El barrido se salta los clones con fetch en la última hora (30 minutos con una antigüedad máxima de 1 hora) y los clones donde git tiene un fichero de bloqueo, que reintenta más tarde. No muestra indicador de progreso, tarjeta ni notificación: las filas se actualizan cuando cambian los estados, y un fallo solo se ve en el estado del clon y en el diagnóstico. Cuando vuelvo, no inicia ningún fetch más; un fetch que ya está en marcha termina en segundo plano sin bloquear lo que pido.

**No** en la comprobación rápida desactiva toda comprobación automática de red: ninguna comprobación al arrancar, ninguna cuando un servidor vuelve, ningún fetch por antigüedad máxima y ningún barrido en reposo. **Fetch de todo** y **Fetch** siguen funcionando. Una config sin el ajuste usa 5 minutos, y un valor existente conserva su intervalo. Builds anteriores podían guardar No como ningún valor, que ahora se lee como 5 minutos: si habías elegido No, vuelve a elegirlo.

Las comprobaciones del arranque, las periódicas y las manuales comparten un único ciclo de refresco. El estado local aparece en cuanto terminan las comprobaciones de Git; el indicador de fetch sigue activo hasta que terminan también las comprobaciones de credenciales y de proveedores. Un proveedor lento o inaccesible nunca convierte un clon conocido en un upstream ausente. Si Gitbox no puede restaurar la identidad, el origin o el aislamiento de credenciales configurados de un clon, muestra un aviso y omite el fetch de ese clon.

Cuando no hay red, Gitbox se detiene en vez de intentarlo con cada clon. Antes de que salga cualquier trabajo de red (una comprobación, un pull, un clone, una comprobación de mirrors o de PRs), una conexión corta por servidor dice si el servidor está ahí. Si no lo está, no se intenta nada de lo encolado para ese servidor. Mientras hay trabajo en marcha, Gitbox prueba cada 3 segundos los servidores que está usando; si uno deja de responder, también se detiene el trabajo en curso contra él. La franja de estado inferior nombra los servidores a los que Gitbox no llega y ofrece **Reintentar** para volver a probar la red en el momento. Mientras tanto Gitbox lo sigue intentando en segundo plano sin molestar, más o menos cada 30 segundos. Cuando el servidor responde, el aviso desaparece y la comprobación que se detuvo se ejecuta sola. Los servidores que siguen respondiendo continúan funcionando mientras otro está caído.

#### Volver a abrir Gitbox

Cuando sales de Gitbox y lo vuelves a abrir poco después, la ventana puede mostrar en el acto el estado que tenía. El último estado cuenta como reciente durante el intervalo de la comprobación rápida, nunca menos de 5 minutos, o 15 minutos cuando la comprobación rápida está desactivada, y solo mientras la config sea la misma que cuando Gitbox salió. Gitbox vuelve a leer igualmente cada working tree, y la comprobación del arranque solo hace fetch de los clones que cambiaron, como cualquier comprobación. Las credenciales, los mirrors y los pull requests se comprueban como en cualquier arranque. Si el estado guardado es demasiado antiguo o se guardó antes de un cambio de configuración, la ventana espera a las comprobaciones actuales. Gitbox guarda el último estado en `status-snapshot.json`, junto a `gitbox.json`, legible solo por ti y sin texto de error, URL ni token. Los hosts remotos guardan su propio estado en el host.

#### Ver detalles

Haz clic en el nombre de un repo que muestre actualizaciones disponibles, cambios locales, conflictos u otros problemas. Un panel se abre justo debajo de su fila; haz clic otra vez en el nombre para cerrarlo. Su pestaña **Cambios** es la predeterminada para un clon que requiere atención, y su pestaña **Configuración git** explica la [configuración git](#configuración-git) del clon. En **Cambios** puedo revisar:

- La rama actual y cuántos commits voy por delante o por detrás.
- Cada commit entrante, del más reciente al más antiguo, con su autor y mensaje. Son los commits del upstream de la rama actual que mi rama local no contiene.
- Cada archivo cambiado, con un icono de lo que ocurrió (añadido, eliminado, renombrado, modificado).
- Cualquier archivo sin seguimiento.

El panel mantiene un tamaño compacto y permite recorrer la lista completa con scroll. Conserva los detalles de los archivos pendientes junto a los commits entrantes cuando existen ambos. La lista refleja la última comprobación de actualizaciones; **Fetch de todo** la refresca. Abrir el panel no ejecuta fetch ni pull, y **Pull** sigue siendo la acción explícita que incorpora los cambios entrantes al clon.

El panel se refresca cuando Gitbox detecta cambios nuevos y se cierra cuando el clon ya no requiere atención. Cambiar de repositorio mientras cargan los detalles nunca sustituye la nueva selección por un resultado anterior.

### Clones encontrados en disco

Gitbox mantiene `gitbox.json` al día con los clones bajo tus raíces de clonado. Lo comprueba al arrancar, cuando la ventana recupera el foco, tras un **Fetch de todo** manual y cuando cambian las raíces:

- **Los clones nuevos que reconoce** se añaden solos, en su sitio; Gitbox nunca los mueve. Un clon cuenta como reconocido cuando exactamente una cuenta coincide con él y algo más allá del servidor lo confirma: el owner es el usuario de la cuenta, está bajo la carpeta de esa cuenta en una raíz, o su URL remota o su `credential.<url>.username` nombra la cuenta.
- **Clones movidos** — cuando la carpeta de un repo seguido ha desaparecido pero aparece un clon del mismo repo en otro lugar bajo una raíz, Gitbox apunta la entrada al nuevo sitio en lugar de listarlo dos veces.
- **Los clones borrados** siguen listados como **No clonado**, para que puedas clonarlos de nuevo o borrar la entrada.
- **Los repos bajo una raíz que falta** se leen como **Raíz no disponible** y se dejan en paz hasta que la raíz vuelve.

Para cada clon añadido, Gitbox configura el aislamiento de credenciales por repo, fija `user.name` y `user.email` a partir de la cuenta y reescribe la URL remota para que coincida con el tipo de credencial.

Todo lo demás espera en **Clones sin ubicar**, que se abre desde **Encontrados en disco** en la barra lateral. Cada fila dice por qué Gitbox no ha podido ubicarlo, y una fila que no puedes adoptar dice qué hacer a continuación:

- **solo coincide el servidor** — una cuenta en ese servidor, pero nada más vincula el clon a ella, como el proyecto de otra persona clonado para leerlo.
- **coinciden varias cuentas** — dos o más cuentas en el mismo servidor empatan.
- **ninguna cuenta en este servidor** — la fila nombra el servidor y ofrece **Añadir cuenta**, con el formulario iniciado a partir de ese servidor cuando Gitbox puede deducirlo. Una vez creada la cuenta, la fila ofrece **Adoptar** sin cerrar la lista.
- **sin remoto** — sin `origin`, así que el clon no se puede adoptar. Añade uno en una terminal con `git remote add origin <url>`; Gitbox vuelve a escanear cuando regresas.
- **ya gestionado en otra ruta** — un segundo checkout de un repo que Gitbox ya sigue. La fila nombra la ruta gestionada; ignora la copia adicional.
- **un worktree de git de otro clon** — un worktree sigue a su clon principal y no se adopta por separado. La fila nombra el clon principal cuando Gitbox puede leerlo; adopta ese.
- **Este clon cambió durante el escaneo.** Gitbox conservó la configuración más reciente y programó otro escaneo. Pulsa **Volver a escanear** para actualizar la lista.

Donde una cuenta puede aplicarse, elígela y haz clic en **Adoptar**; el clon se une a esa cuenta en su sitio. **Ignorar** oculta un clon para siempre, y **Mostrar ignorados** lista los ignorados, donde todavía puedes **Adoptar** uno o usar **Dejar de ignorar**. Las rutas ignoradas se guardan en `global.ignored_clones`. La introducción menciona la adopción solo cuando alguna fila visible se puede adoptar. Las reglas de puntuación detrás del emparejamiento de cuenta están en [Arquitectura › pkg/adopt](architecture.md#pkgadopt--discovery-de-repos-huérfanos).

Para revisar un clon antes de decidir, cada fila, incluidas las ignoradas, tiene los botones de carpeta y terminal de una fila de clon: uno muestra la carpeta en el gestor de archivos y el otro la abre con el perfil de terminal predeterminado. En una ventana remota el botón de carpeta queda desactivado y la terminal se abre en el host.

Si Gitbox adopta un clon pero no puede reparar su configuración de Git, conserva el clon en la cuenta. Abre **Requiere atención** para ver qué clon necesita una reparación y qué ha fallado. Una vez resuelta la causa, pulsa **Reintentar reparación** en la fila del clon. Gitbox comprueba los ajustes antes de hacer fetch.

## Acciones de repo y de cuenta

### Acciones de clones

Cada fila de repo clonado tiene tres botones de lanzamiento: tu primer AI harness, tu primer editor y tu perfil de terminal predeterminado. Cada uno muestra el logo de la herramienta cuando Gitbox lo conoce (Claude, Codex, Gemini, Cursor, VS Code, Zed y cada app de terminal que Gitbox detecta) o un icono genérico, y su nombre al pasar el ratón.

Junto a ellos, el **menú ⋯** es una lista plana por secciones, sin submenús:

1. **Abrir** — **Ir al repo** abre el repo en el proveedor, y **Mostrar en Finder** (el Explorador, o el gestor de archivos en Linux) abre su carpeta.
2. **Abrir con** — cada AI harness y editor, y después el perfil de terminal predeterminado y los marcados como Preferido, cada uno con su logo. La herramienta que usa el botón de lanzamiento propio de la fila lleva una etiqueta **predeterminado**.
3. **Mantenimiento** — **Limpiar ramas**, **Marcar como contenedor multi-repo** o **Desmarcar como contenedor multi-repo**, **Elegir workspace…** en un contenedor con archivos de workspace, y **Volver a buscar clones anidados**.
4. **Dejar de mostrar este proyecto** y **Eliminar carpeta del clon…**.

<p align="center">
  <img src="../../assets/screenshot-menu.png" alt="El menú ⋯ de un clon: Abrir, Abrir con cada AI harness, editor y terminal, Mantenimiento y las opciones para dejar de gestionar o eliminar el clon" width="560" />
</p>

El editor y el AI harness predeterminados son las primeras entradas de `global.editors` y `global.ai_harnesses` en `gitbox.json`; reordena esos arrays para cambiarlos, y el menú sigue el orden de la config. La terminal predeterminada es el perfil marcado como Predeterminado en **Preferencias → Herramientas → Terminales → Gestor** (consulta [Editores y perfiles de terminal](#editores-y-perfiles-de-terminal)).

Cuando el clon no ha terminado o su estado todavía no se ha cargado, las entradas de carpeta, editor, terminal y AI harness dicen que primero hay que clonar en lugar de no hacer nada.

**🧹 Limpiar ramas** muestra las ramas locales obsoletas en tres grupos:

- **Upstream desaparecido** — desapareció el upstream configurado para la rama. Su último commit local aún puede contener trabajo sin fusionar.
- **Fusionadas** — la rama predeterminada contiene los commits de la rama.
- **Squashed** — los árboles de ambos extremos son idénticos, o la rama predeterminada contiene parches equivalentes y aún coincide con la rama en cada ruta que esta modificó. Si Gitbox no puede verificar un squash, la rama se conserva en el clon. En un clon parcial, Gitbox comprueba únicamente los objetos que ya están en disco.

Revisa la lista antes de confirmar. Gitbox solo elimina ramas fusionadas. Antes de borrar, comprueba que el commit coincide con el de la vista previa y que la rama sigue fusionada tanto en la predeterminada como en el upstream o, si no tiene upstream, en `HEAD`. Las ramas abiertas en otro árbol de trabajo, implicadas en un rebase o bisect, o elegidas como predeterminadas se conservan en el clon. Para las ramas con el upstream desaparecido o con cambios equivalentes a un squash, usa **Abrir en una terminal** para abrir el perfil predeterminado en el clon y revísalas en tu cliente Git.

### Acciones de cuenta

Cada cuenta tiene un **menú ⋯**: en su tarjeta en la vista de la cuenta, y en la cabecera de su grupo en **Todos los repos**. Usa las mismas secciones que el menú de repo, aplicadas a la carpeta de la cuenta (`<root>/<account-key>`, en la raíz de clonado de la cuenta) en lugar de a un clon concreto:

- **Ir a la cuenta** — abre la página de perfil o de grupo de la cuenta en el proveedor, como `https://github.com/<username>`.
- **Mostrar en Finder** (el Explorador, o el gestor de archivos) — abre la carpeta de la cuenta, útil para búsquedas entre repos y ediciones multi-repo.
- **Abrir con** — las mismas entradas de AI harness, editor y terminal que el menú de repo, abiertas en la carpeta de la cuenta. Aquí no hay Limpiar ramas.
- **Cuenta** — **Buscar proyectos…** y **Crear repo…**, deshabilitadas cuando la credencial no llega a la API del proveedor; **Editar cuenta…**; y **Cambiar credencial…**.

La carpeta de la cuenta solo existe cuando hay algo clonado bajo la cuenta. Hasta entonces, las entradas de carpeta y editor no hacen nada y las de terminal y AI harness muestran "account folder does not exist", así que clona al menos un repo primero.

### Editores y perfiles de terminal

Gitbox detecta VS Code y Zed en tu PATH al arrancar y los escribe en `global.editors` con sus rutas completas. Añade cualquier otro editor a mano con su `name` y su `command`. Cursor y otros IDE agénticos aparecen entre los [AI harnesses](#acciones-de-ai-harness), no entre los editores.

Las terminales usan perfiles. Al arrancar, Gitbox detecta las apps de terminal y los shells instalados, los escribe en `global.terminal_apps` y `global.shells`, y los combina en perfiles lanzables en `global.terminal_profiles`:

- **Windows** — terminales: Windows Terminal, WezTerm, Alacritty, Tabby, ConEmu, Hyper, Mintty y ZOC. Shells: PowerShell 7 y 5, Command Prompt, Git Bash y WSL. Un perfil empareja una terminal con un shell, por ejemplo `Windows Terminal — PowerShell 7`.
- **macOS** — iTerm2, Terminal, Warp, Kitty, Ghostty, WezTerm y Alacritty. Un perfil es solo la terminal y ejecuta tu login shell (Zsh, Bash, Fish o Dash).
- **Linux** — GNOME Terminal, Konsole, Terminator, Foot, Alacritty, Kitty, Tilda, Guake y xterm. Un perfil es solo la terminal y ejecuta tu login shell (Bash, Zsh, Fish, Ksh o Dash).

**Preferencias → Herramientas → Terminales → Gestor** abre el editor de perfiles en su propia ventana, que se cierra con la ventana principal. Lista las apps de terminal y los shells detectados (solo lectura) y los perfiles. En cada perfil puedes:

- Marcarlo como **Predeterminado** (el botón de terminal de la fila y la etiqueta **predeterminado** del menú), **Preferido** (listado bajo **Abrir con**) u **Oculto**.
- Editar su nombre, su terminal y su shell, añadir tus propios perfiles o eliminar los que añadiste.
- Hacer clic en **Volver a detectar** para recoger shells, terminales o entradas `launch_menu` de WezTerm nuevos sin reiniciar.

La re-detección conserva tus flags, renombrados, args editados a mano y los perfiles que añadiste. Para pasar flags extra a un perfil, edita sus `args` en `gitbox.json`.

En Windows, los perfiles de shell desnudo que abren un shell sin app de terminal (`pwsh.exe`, `powershell.exe`, `cmd.exe`, `wsl.exe`) están ocultos por defecto y solo aparecen por sí mismos cuando no hay ninguna terminal moderna instalada. Muestra uno en el Gestor para tener un acceso directo.

#### Perfiles de Windows Terminal y WezTerm

Estas dos terminales se lanzan a través de tu propia configuración de terminal cuando pueden, así que el shell se abre con la fuente, los colores y los ajustes de arranque que configuraste allí.

- **Windows Terminal** — un perfil coincide con el perfil de WT que tiene el mismo nombre de shell, como `PowerShell 7`, o con el de esa distro WSL. Se abre como pestaña nueva en tu ventana de WT más reciente. Los perfiles de WT ocultos y los de una fuente de perfiles desactivada nunca coinciden. Gitbox lee `settings.json` de la instalación de la Store (`%LOCALAPPDATA%\Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\`), después de Preview y después de la instalación sin empaquetar (`%LOCALAPPDATA%\Microsoft\Windows Terminal\`), y recoge los cambios en el siguiente lanzamiento.
- **WezTerm** — en todos los SO, cada entrada de `config.launch_menu` en `wezterm.lua` se convierte en un perfil, y al lanzarlo se ejecutan los `args` propios de esa entrada. Los callbacks de selector en Lua (`color_scheme` por entrada, hooks de `mux.spawn_window`) no se ejecutan, porque solo se disparan cuando eliges la entrada desde el propio launcher de WezTerm.

Sin coincidencia, Gitbox usa los argumentos de lanzamiento genéricos de la terminal. Las reglas de emparejamiento están en [Arquitectura › Cómo funciona el emparejamiento de lanzamiento](architecture.md#cómo-funciona-el-emparejamiento-de-lanzamiento).

### Acciones de AI harness

Los AI CLI harnesses (Claude Code, Codex, Antigravity, Aider, Cursor Agent, OpenCode, …) son programas interactivos que necesitan una terminal. Cada uno que encuentra Gitbox aparece bajo **Abrir con** en los menús ⋯ de repo y de cuenta, y el primero es el botón de lanzamiento de IA de la fila.

Al hacer clic en uno se abre el **perfil de terminal predeterminado** en la carpeta y se ejecuta el harness dentro del shell de ese perfil. Se aplican los archivos de arranque y el PATH de tu shell (`nvm` y `npm` en macOS y Linux, Git Bash en Windows), y acabas en un prompt interactivo cuando el harness termina. Los perfiles emparejados de Windows Terminal y WezTerm mantienen su fuente y sus colores. Para cambiar de host, marca otro perfil como Predeterminado en **Preferencias → Herramientas → Terminales → Gestor**.

En macOS, Terminal e iTerm2 ejecutan el harness mediante AppleScript, así que la primera ejecución puede pedir permiso de Automation. Warp, Kitty, Ghostty y Alacritty en macOS no pueden ejecutar un comando al lanzarse: con uno de ellos como perfil predeterminado, una entrada de harness muestra un error con el nombre del perfil. Marca iTerm2, Terminal o WezTerm como Predeterminado en su lugar.

Gitbox busca harnesses en segundo plano poco después de abrirse la ventana, cada diez minutos y cuando la ventana recupera el foco, así que una herramienta recién instalada aparece sin reiniciar. Además de PATH, busca en `~/.local/bin`, en los prefijos de Homebrew en macOS y en carpetas de instalación propias de cada herramienta, como `%LOCALAPPDATA%\agy\bin` para Antigravity en Windows. Los harnesses encontrados van a `global.ai_harnesses`, cada uno con un `name`, un `command` y un array opcional `args` para los flags del harness, como `["--model", "sonnet-4.6"]`.

Cuando desinstalas un harness, desaparece del menú pero se queda en la config, así que reinstalarlo, incluso en otro sitio del disco, lo devuelve con tus `args`. Las entradas que añades a mano se ocultan igual cuando su `command` deja de resolverse, pero Gitbox nunca las reescribe. La lista de herramientas que busca Gitbox se describe en [Directorio de herramientas agénticas](agentic-tools-directory.md).

### Crear repositorios

Haz clic en **+ Crear** en la tarjeta de la cuenta, o elige **Crear repo…** en el menú ⋯ de la cuenta, para crear un repositorio en el proveedor sin salir de Gitbox. El diálogo pide:

- **Propietario** — tu usuario personal más las organizaciones que informa la API del proveedor.
- **Nombre** — solo se permiten `a-z`, `A-Z`, `0-9`, `.`, `_` y `-`. Los demás caracteres se eliminan, y los espacios se convierten en guiones mientras escribes.
- **Descripción** — un resumen opcional de una línea.
- **Privado** — marcado por defecto. Desmárcalo para un repo público.
- **Clonar después de crear** — marcado por defecto. Gitbox añade entonces el repo a tu config y lo clona al momento, y el botón dice **Crear y clonar** en lugar de **Crear**.
- **Raíz de clonado** — aparece cuando tienes dos o más raíces de clonado y la casilla de clonar está marcada. Por defecto es la raíz de la cuenta.

La creación funciona con todos los proveedores y tipos de credencial, con el mismo token de API que usa discovery.

### Editar una cuenta

Haz clic en el nombre de la cuenta en su tarjeta, o elige **Editar cuenta…** en el menú ⋯ de la cuenta. Puedes cambiar:

- **Clave de cuenta** — al renombrarla, Gitbox conserva las carpetas de los clones, migra las credenciales administradas y actualiza las referencias a la cuenta. Si falla un paso, resuelvo el problema y hago clic en **Reintentar**.
- **Proveedor** — por si elegiste el equivocado.
- **Todos los demás campos** — URL, usuario, nombre, email, rama predeterminada.
- **Fetches a la vez** — cuántos fetches pueden ejecutarse a la vez contra el servidor de la cuenta. **Predeterminado (2)**, el valor recomendado que muestra la lista, evita que un servidor lento o inalcanzable retrase a los demás. Las cuentas del mismo servidor comparten sus turnos y se aplica el valor más bajo que fije cualquiera de ellas; una cuenta en **Predeterminado** no cuenta. Gitbox nunca ejecuta más de 8 fetches a la vez en total.

### Gestionar credenciales

Elige **Cambiar credencial…** en el menú ⋯ de la cuenta para abrir la pantalla de credenciales. Cuando la credencial necesita un arreglo, el botón de la tarjeta de la cuenta y el de Requiere atención abren la misma pantalla. Para cada tipo de credencial y sus permisos, consulta [credentials.md](credentials.md).

#### Cambiar tipo de credencial

Elige GCM, Token o SSH en el desplegable y sigue los pasos de configuración. Gitbox verifica la credencial nueva, guarda el cambio, actualiza los clones existentes y elimina los artefactos sin uso del método anterior.

#### Eliminar una credencial

Mientras ves el tipo de credencial actual, haz clic en el botón rojo **Eliminar** para borrar todos los datos de autenticación guardados, por ejemplo para empezar limpio después de que caducara un token. La tarjeta se vuelve entonces roja e indica **Sin credencial configurada**; haz clic en **Configurar credencial** para empezar de nuevo.

### Transferir un repositorio entre cuentas o proveedores

Usa la opción de transferencia del proveedor cuando esté disponible. Para copiar refs a un repositorio nuevo en otro proveedor, revisa el destino, crea un clon de espejo con `git clone --mirror <source-url>` y ejecuta `git push --mirror <destination-url>` desde él. Usa un destino vacío, porque el push de espejo también elimina las refs del destino que faltan en el origen. Al terminar, importa el repositorio de destino desde la cuenta correspondiente en Gitbox.

### Eliminar repos y cuentas

Abre el menú ⋯ del proyecto y elige **Dejar de mostrar este proyecto**. Gitbox quita el proyecto de su lista y conserva la carpeta y su contenido en el disco. Para volver a gestionar el clon, abre **Clones sin ubicar**, selecciona **Mostrar ignorados** y deja de ignorarlo.

El mismo menú ofrece **Eliminar carpeta del clon…**. Confirma la eliminación permanente para quitar tanto la carpeta como la entrada del proyecto. Gitbox conserva la entrada y muestra el error si no puede verificar o eliminar la carpeta. Un clon que contiene otro repo de Git o tiene árboles de trabajo vinculados debe gestionarse por separado.

El **icono de papelera** de la barra del logo activa el modo borrar. La franja de estado inferior explica el modo y ofrece **Salir**. Cada fila de cuenta, proyecto y mirror termina entonces con la misma ✕ pequeña, y su punto de estado sigue visible. Al pasar el ratón por una ✕, se rellena de rojo. En un proyecto, la ✕ inicia **Dejar de mostrar este proyecto**; en una cuenta, inicia **Eliminar cuenta**; y en un mirror, quita el grupo o el proyecto del mirror. Cada ✕ pide confirmación antes.

En el menú ⋯ de la cuenta, elige **Eliminar cuenta** y escribe su nombre. La confirmación enumera los sources, proyectos y mirrors afectados. Gitbox elimina la cuenta, su token guardado y su clave SSH con su entrada `Host`, y conserva por defecto las carpetas de sus clones en el disco. Marca **Eliminar también del disco las carpetas de los clones gestionados** y confirma para eliminar también esas carpetas. Si alguna carpeta no se puede eliminar, Gitbox enumera los errores y conserva la cuenta para que puedas resolverlos y volver a intentarlo. Es posible que ya haya eliminado algunas carpetas.

En una ventana remota, estas acciones afectan a la cuenta, las entradas de los proyectos y las carpetas de los clones del host conectado.

## Mirrors

Los mirrors mantienen copias de seguridad de repos en otro proveedor, por ejemplo haciendo push desde un Forgejo de homelab a GitHub. Los proveedores replican los repos en el lado del servidor mediante sus APIs; nada se clona en local. Los mirrors son opcionales.

### La vista Mirrors

**Mirrors** bajo **Más** en la barra lateral abre la vista: una cabecera con los botones **Descubrir** y **Comprobar todo**, las tarjetas de grupos mirror y, debajo, la lista de detalle de mirrors.

### Tarjetas de mirror

Cada grupo mirror se muestra como un chip (punto de estado y par de cuentas) que se abre en una tarjeta; haz clic fuera de ella o pulsa **Escape** para volver a plegarla. La tarjeta muestra:

- **Punto de estado** — verde cuando todos los repos están activos, rojo cuando hay errores, ámbar en caso contrario.
- **Etiqueta MIRROR** con los mirrors `active/total` del grupo, con el color del punto.
- **Par de cuentas**, como `forgejo ↔ github`.
- **Comprobar** — verifica el estado de sincronización comparando los commits HEAD de los dos lados.

Un chip **+** después de las tarjetas crea un grupo mirror nuevo.

### Conteo de mirrors

Cuando hay mirrors configurados, la segunda línea de la franja de estado inferior suele mostrar cuántos están activos, como `activos/total mirrors`, en rojo si algún mirror tiene errores. La entrada **Mirrors** de la barra lateral los abre.

### Acciones de mirror

- **Descubrir** — escanea todos los pares de cuentas en busca de mirrors existentes, con confianza decreciente: API de push mirror (confirmed), flag de pull mirror (likely) y coincidencia de nombre (possible). Una barra de progreso muestra el avance de cada cuenta. Los repos que ya están en tu config se marcan como **configurado** y aparecen atenuados. Añade los demás uno a uno con **+ Añadir**, o todos a la vez con **Aplicar a la configuración**.
- **Comprobar todo** — comprueba el estado de sincronización de cada grupo mirror.

### Lista de detalle de mirror

Bajo las tarjetas, cada grupo lista sus repos replicados con:

- La dirección, como `origin → backup (mirror)`.
- El estado de sincronización, como Sincronizado OK o La copia va por detrás del origen.
- Un icono de aviso cuando el repo de copia es público.
- **Configurar** para los repos que todavía no se han configurado mediante la API.
- **+ Repo** para añadir repos al grupo.

El escaneo ordinario de una raíz llega hasta ocho niveles de carpetas. Abre **Clones sin ubicar** para ver las carpetas que omitió Gitbox, incluso si no encontró clones sin asociar. Las agrupa por la raíz, el contenedor o la carpeta de workspace cuyo escaneo las omitió, y dice por qué:

- **Más profundas que la profundidad de escaneo anidado de un contenedor o carpeta de workspace** — no se revisaron las carpetas por debajo de esa profundidad, así que cualquier clon entre ellas queda oculto. **Escanear N niveles** sube en uno la profundidad de escaneo anidado, como en **Raíces de clonado**, y vuelve a escanear con la lista aún abierta.
- **Más profundas que los ocho niveles de una raíz** — sube un clon de nivel si debe aparecer.
- **Ilegibles** — revisa los permisos de las carpetas.

**Mostrar carpetas** lista las carpetas de cada grupo, relativas a su raíz, contenedor o carpeta de workspace.

## Workspaces de VS Code y contenedores multi-repo

Un **contenedor multi-repo** es un clon que contiene otros clones en su árbol de trabajo, por ejemplo un repo de proyecto cuyo `.code-workspace` agrupa varios clones hermanos. Los workspaces viven en la lista de clones, en el contenedor que los contiene; no hay una vista de workspaces aparte. Gitbox nunca crea, edita ni borra archivos `.code-workspace`: son tuyos.

### Los archivos de workspace crean contenedores

Un clon con un archivo `.code-workspace` en su raíz se convierte en contenedor por su cuenta, y Gitbox registra ese archivo en `repo.workspace`. Cuando la raíz contiene dos o más, Gitbox pregunta con cuál se abre el contenedor. Hasta que eliges, la fila muestra un aviso **elegir workspace**, y **Elegir workspace…** en el menú ⋯ lo cambia más tarde. Gitbox recuerda tu elección en `repo.workspace_preferred`. Si falta el archivo preferido, otro puede ocupar su lugar. Gitbox olvida tu elección cuando dos lecturas correctas consecutivas de la raíz del clon confirman que falta el archivo. Si Gitbox no puede leer la raíz, conserva el último workspace conocido y atenúa el icono 📁. Pasa el ratón sobre el icono para ver el archivo de workspace y si está desactualizado.

Gitbox comprueba al arrancar, cuando la ventana recupera el foco, tras un Fetch de todo manual y después de que cambies las raíces de clonado, así que un archivo de workspace nuevo convierte su clon en contenedor la próxima vez que vuelvas a Gitbox. Si el archivo desaparece, Gitbox borra `repo.workspace` y mantiene el contenedor.

### Clones bajo un contenedor

Cada clon dentro del árbol de trabajo de un contenedor aparece debajo de él, sangrado, y se pliega con él. Gitbox los busca hasta la **profundidad de escaneo anidado** por debajo del contenedor, y hasta esa misma profundidad bajo cada carpeta que el workspace lista dentro del contenedor. Los clones anidados se unen a su cuenta y organización reales en su sitio, se guardan con una `clone_folder` absoluta dentro del contenedor y nunca se mueven. Una carpeta que el archivo de workspace lista dentro del contenedor y que todavía no está en disco aparece como una fila atenuada **sin clonar** con su ruta, salvo que esté dentro de otro clon, como un submódulo sin hacer checkout. Las carpetas que el workspace lista fuera del contenedor mantienen su sitio normal bajo su propia cuenta.

Si un enlace dentro del contenedor apunta fuera de él, Gitbox muestra una fila atenuada **Fuera del contenedor** y omite esa carpeta en la búsqueda automática. Pulsa **Buscar en disco** para buscar clones sin seguimiento en la carpeta de destino. Después elige una cuenta y confirma cada clon que quieras seguir. Gitbox lee hasta 1 MiB por archivo de workspace. Si no puede leer o interpretar el archivo, o si este supera el límite, pasa el ratón sobre el icono de workspace del contenedor para ver los detalles.

Los nombres de un contenedor con archivo de workspace, de los clones que ese archivo lista y de sus carpetas sin clonar aparecen en azul, así ves de un vistazo lo que abre VS Code. Un clon anidado que el workspace no lista mantiene el color normal.

### Abrir un contenedor

En un contenedor con archivo de workspace, el botón de editor abre el archivo `.code-workspace` en lugar de la carpeta cuando el editor es VS Code o un fork suyo (VS Code Insiders, VSCodium, Cursor, Windsurf). Los demás editores abren la carpeta. Los editores del menú ⋯ se comportan igual.

### Contenedores sin archivo de workspace

Puedes marcar un clon sin archivo de workspace desde el menú ⋯ de la fila del repo, bajo **Mantenimiento**: **Marcar como contenedor multi-repo**, **Desmarcar como contenedor multi-repo** y **Volver a buscar clones anidados** una vez que es contenedor. Un contenedor con archivo de workspace no tiene la entrada Desmarcar, porque el archivo es lo que lo convierte en contenedor. El diálogo **Raíces de clonado** de Preferencias fija la **profundidad de escaneo anidado**: cuántos niveles por debajo de un contenedor busca Gitbox, por defecto 1 (los hijos inmediatos del contenedor).

El layout estándar es `<root>/<account>/<org|user>/<repo>`. Un clon encontrado en ese sitio bajo cualquier raíz de clonado se adopta en su sitio bajo esa raíz. Un clon encontrado en otro lugar de una raíz también se añade donde está, con una `clone_folder` absoluta. Gitbox nunca mueve un clon.

## Preferencias y mantenimiento

### Preferencias

Haz clic en el **icono de engranaje** para abrir **Preferencias**. La página ocupa el lugar de la vista actual dentro de la tarjeta de contenido, y la barra lateral sigue ahí. **Volver**, el engranaje otra vez o **Esc** regresan a la vista de la que vengo, y una vista de la barra lateral abre esa vista.

El índice de la izquierda lista las secciones y sus grupos; al hacer clic en uno, la página se desplaza hasta él. El campo de búsqueda de arriba filtra las opciones por nombre, explicación y palabras relacionadas: al escribir `fetch` quedan la comprobación rápida, la antigüedad máxima del fetch y el barrido en reposo, y con `terminal` quedan los terminales. Cada opción tiene un botón **?** que abre debajo una explicación en lenguaje sencillo.

**General** reúne las preferencias de la propia app:

- **Apariencia → Idioma** — English o Español. El cambio se aplica al momento.
- **Apariencia → Tema** — Sistema, Claro u Oscuro, elegido entre miniaturas que muestran cada tema.
- **Apariencia → Sesiones** — Pestañas, Píldora o Ventanas, elegido entre miniaturas: cómo muestra la ventana principal los ordenadores que gestiona (consulta [Sesiones y pestañas](#sesiones-y-pestañas)). Pestañas y Píldora se aplican al momento; un cambio a Ventanas o desde Ventanas se aplica la próxima vez que arranque Gitbox, y la opción lo indica hasta entonces. Solo la ventana principal tiene esta opción.
- **Inicio → Ejecutar al inicio** — abre Gitbox al iniciar sesión, donde la plataforma lo permite.

**Este ordenador** reúne las preferencias de la config que gestiona la sesión. En la pestaña o la ventana de un equipo remoto, la sección se llama **Equipo** y el alias, y sus opciones pertenecen a ese equipo. **Comprobación rápida**, **Antigüedad máxima del fetch**, **Barrido en reposo** y **Mostrar plan antes de Pull de todo** pertenecen a la sesión en pantalla: cambiarlas no afecta a las demás sesiones, y una sesión que nunca las cambió usa el valor general o el valor por defecto.

- **Configuración → Configuración** — la ruta a tu archivo de config, con un botón **Abrir en editor**.
- **Configuración → Receta de flota** — **Exportar receta** e **Importar receta** llevan cuentas y proyectos de un ordenador a otro (consulta [Recetas de flota portátiles](#recetas-de-flota-portátiles)).
- **Clones → Raíces de clonado** — las carpetas donde viven los proyectos, la predeterminada primero, con un botón **Cambiar** (consulta [Raíces de clonado](#raíces-de-clonado)).
- **Actualizaciones → Comprobación rápida** — elige No, 1m, 5m, 15m o 30m para comprobar repositorios, mirrors y pull requests (consulta [Comprobaciones automáticas](#comprobaciones-automáticas)); el estado de los mirrors y los pull requests nunca se comprueban más a menudo que cada 5 minutos. El intervalo de cada comprobación empieza cuando termina la anterior. [Comprobación del sistema](#comprobación-del-sistema) muestra el último resultado, si hay una comprobación en curso y su próxima hora programada.
- **Actualizaciones → Antigüedad máxima del fetch** — 1h, 6h, 12h o 24h: el máximo tiempo que un clon pasa sin un fetch completo.
- **Actualizaciones → Barrido en reposo** — Sí o No para el fetch completo de cada clon mientras no uso Gitbox.
- **Actualizaciones → Mostrar plan antes de Pull de todo** — Sí o No para el plan previo al pull masivo (consulta [Pull de todo](#pull-de-todo)).
- **Pull requests → PR / revisiones** — muestra las insignias con los conteos de tus PR abiertos y de las solicitudes de revisión. Selecciona una insignia para ver los PR y sus enlaces en la franja de estado inferior. Si está activado, **Incluir borradores** cuenta también los PR en borrador.
- **Git global → Gitignore global** — la comprobación automática de `~/.gitignore_global` al arrancar (consulta [Aviso de gitignore global](#aviso-de-gitignore-global)).

**Herramientas** reúne las utilidades:

- **Terminales → Terminales** — **Gestor** abre el editor de perfiles de terminal (consulta [Editores y perfiles de terminal](#editores-y-perfiles-de-terminal)).
- **Diagnóstico → Comprobación del sistema** — **Ejecutar** abre la página [Comprobación del sistema](#comprobación-del-sistema) y muestra su último resultado junto al botón.

**Acerca de** muestra la **Versión** actual de la app, y el **Autor** con un enlace al repositorio de GitHub.

### Comprobación del sistema

**Preferencias → Herramientas → Diagnóstico → Comprobación del sistema** abre una página en lugar de las opciones, con el índice todavía a la izquierda. Cada vez que se abre vuelve a ejecutar la comprobación, y **Volver a comprobar** en su cabecera la repite sin cambiar ningún permiso. La página muestra:

- **Resumen** — fichas con las herramientas encontradas, los hallazgos de permisos de credenciales y las comprobaciones en segundo plano.
- **Permisos de los archivos de credenciales** — cada hallazgo, con la ruta, el problema y la acción sugerida.
- **Tiempos de arranque** — una barra por cada etapa del arranque con sus milisegundos desde que se abre la aplicación, incluidas la primera fila de repositorio, el primer estado, la pasada completa de estados y la primera tarea de red de la flota programada.
- **Comprobaciones en segundo plano** — cada comprobación programada, su último resultado, si está en curso y su próxima hora programada.
- **Herramientas externas** — cada herramienta que usa Gitbox (`git`, `git-credential-manager`, `ssh`, `ssh-keygen`, `ssh-add` y `wsl` en Windows): dónde está instalada y su versión, o para qué sirve y un comando de instalación cuando falta. Una herramienta que tu config necesita aparece como requerida.

En una ventana local, **Exportar diagnóstico…** en la cabecera muestra la vista previa del JSON. Selecciona **Guardar JSON…** para elegir un archivo en este ordenador. Gitbox guarda exactamente el contenido de la vista previa. El archivo describe la estructura de la configuración sin ningún dato identificativo: cuentas, equipos, fuentes, clones, raíces y mirrors aparecen como marcadores como `account-1`, `host-1`, `repo-1` y `root-1`, numerados dentro del archivo, con su proveedor, tipo de credencial, indicadores y último estado. Los ajustes globales conservan su valor cuando son opciones, como el tema o el intervalo de la comprobación rápida; las rutas, URL, nombres de equipo, nombres y comandos solo aparecen como un recuento o como presentes. El archivo incluye además versiones, códigos y tiempos de operaciones recientes con el marcador del clon que falló, la profundidad de la cola de fetch, el estado del planificador y los tiempos de arranque. Puedes adjuntar el archivo guardado a un informe de error.

Al arrancar, Gitbox comprueba los permisos de las credenciales sin leer el contenido de los tokens. Si detecta exposición, la franja de estado inferior muestra un aviso. **Revisar permisos** abre Comprobación del sistema. La auditoría informa de problemas y permisos que no puede verificar; nunca los repara automáticamente. Consulta [Permisos de los archivos de credenciales](credentials.md#permisos-de-los-archivos-de-credenciales).

Los flujos de añadir cuenta y cambiar credencial ejecutan la misma comprobación de herramientas: si eliges el tipo de credencial `gcm` en una máquina sin Git Credential Manager, un banner amarillo muestra el comando de instalación en lugar de un fallo de autenticación críptico más tarde.

### Raíces de clonado

Gitbox guarda los clones bajo una o más **raíces de clonado**, por ejemplo `~/00.git` para el trabajo diario y un disco más grande para proyectos grandes. Cada clon vive en `<root>/<account>/<org|user>/<repo>`. La primera raíz es la predeterminada, y las cuentas nuevas clonan en ella.

Abre **Preferencias → Este ordenador → Clones** y luego **Cambiar** junto a **Raíces de clonado** para gestionarlas. Cada fila muestra la carpeta, cuántos repos viven bajo ella y una insignia **Predeterminada** en la predeterminada. Una raíz que no está en disco aparece tachada.

Si dos entradas registradas apuntan a la misma carpeta, **Requiere atención** muestra ambos nombres. Revisa sus carpetas de clonado y corrige la entrada en conflicto. Gitbox conserva ambos registros y sus rutas originales.

- **+ Añadir raíz…** — elige una carpeta; Gitbox la crea si no existe.
- **Hacer predeterminada** — las cuentas nuevas clonan en esta raíz a partir de ahora. Las cuentas que ya usan la predeterminada anterior siguen en ella, y ningún clon se mueve.
- **✕** — quita una raíz. Cuando todavía viven repos bajo ella, Gitbox pregunta si olvidarlos; sus archivos se quedan en disco.

Con dos o más raíces, un clonado explícito pregunta una vez adónde va: el **Clonar** de una fila, **Buscar → Añadir y Pull** y los proyectos que eliges al añadir una cuenta. La opción por defecto es la raíz de la cuenta, y la cuenta la recuerda para su siguiente clonado. **Crear repositorio** muestra la misma opción como un campo. **Pull de todo** prescinde del selector de raíz. Los clones ausentes van a la raíz de su cuenta.

El mismo diálogo fija la **profundidad de escaneo anidado** para los [contenedores multi-repo](#contenedores-sin-archivo-de-workspace).

### Recetas de flota portátiles

En la ventana principal, abre **Preferencias → Este ordenador → Configuración → Receta de flota → Exportar receta**. Revisa el JSON exacto antes de guardarlo. La receta contiene servidores de proveedores, nombres de usuario, tipos de credenciales, proyectos registrados, definiciones de mirrors e identificadores lógicos de raíz. Gitbox omite las claves de cuenta locales, las identidades de autor de Git, las credenciales y las carpetas absolutas de clonado. Al importar, un clon con una carpeta específica de la máquina usa la estructura de carpetas habitual.

En la máquina de destino, configura sus raíces de clonado y elige **Importar receta**. Asigna cada identificador a una raíz local e introduce el nombre y el correo del autor de Git para cada cuenta nueva. Revisa la tabla antes de aplicar los cambios. Resuelve primero los destinos ocupados o las asignaciones ambiguas. Gitbox conserva las entradas existentes y solo añade configuración. Usa **Reparar credencial** para iniciar sesión y descarga los proyectos que quieras.

### Remotos

El modo remoto gestiona los repositorios de otro ordenador por SSH. Está siempre activo: en la vista de pestañas el **+** tras las pestañas abre y gestiona los equipos, y en la vista de píldora y en ventanas separadas lo hace el selector de equipo junto al título. Las Preferencias no listan equipos: gestiono los equipos desde el menú **+** o el selector. La sección **Equipo** de Preferencias pertenece al equipo en pantalla, en su pestaña o en su ventana (consulta [Preferencias](#preferencias)).

Fuera de la vista de pestañas, el selector de equipo dice qué ordenador muestra la ventana: **Este ordenador**, o el alias y el estado de la conexión de un equipo. Su menú lista este ordenador y los equipos ya añadidos, cada uno con su estado. Elegir un equipo lo muestra en la ventana, o en una ventana propia en ventanas separadas, sin una segunda conexión (consulta [Sesiones y pestañas](#sesiones-y-pestañas)). Elegir **Este ordenador** muestra este ordenador o, en una ventana remota, trae la ventana principal al frente. **Gestionar equipos remotos…** abre la ventana Equipos remotos. El selector no añade equipos.

La ventana Equipos remotos es una ventana propia, que abre **Gestionar equipos remotos…** en el menú **+** o en el selector. Se abre con los equipos ya añadidos y mientras tanto lee la configuración de SSH. Cerrarla solo la oculta, así que vuelve a abrirse en el acto; Gitbox la termina tras diez minutos oculta. Muestra, para el equipo elegido, su sistema, la versión de su servidor y su última conexión, que Gitbox registra cada vez que la ventana de ese equipo se conecta. Tras **Conectar**, y mientras un equipo se conecta, sigue su estado cada segundo; cuando el inicio de sesión espera al agente SSH, lo indica, y con 1Password me pide aprobar la petición desde su icono en la barra de menús o en la bandeja.

- **Añadir** — escribe el alias de `ssh_config` del host, o elige una línea de mi configuración de SSH, y, si su carpeta home no permite ejecutar programas, una carpeta del servidor. La ventana lista una línea por cada entrada `Host` de `~/.ssh/config` y de los archivos que incluye, con todos los nombres de la entrada, recortada para que nunca ocupe dos líneas. Elegir una línea rellena su primer nombre, el que va tras `Host`. Una entrada cuyo primer nombre es un patrón o ya está añadido no aparece. Al escribir, las líneas se filtran y se completa el primer alias que empieza por lo escrito: **Tab** o **→** lo aceptan. Gitbox solo lee la configuración de SSH, y comprueba el alias con `ssh -G`, que detecta una configuración de ssh rota pero no un host desconocido.
- **Conectar** — abre el remoto como pestaña de la ventana principal o, cuando la ventana principal no está en marcha, en una ventana propia, con el título `gitbox · <alias>`. Cuando el equipo está abierto, en una pestaña o en su propia ventana, el botón dice **Ir a su ventana** y trae esa ventana al frente con el equipo en pantalla. La primera conexión instala `gitbox-server` en el host. Hasta que el servidor responde, la ventana muestra la conexión, con **Desconectar** y **Ver registro**. Cuando se cae la conexión, por ejemplo al cerrar la tapa del portátil, el host sigue con su trabajo y la ventana vuelve a conectarse por sí sola, hasta tres veces, y después muestra lo que terminó mientras tanto (consulta [Cuando la conexión se cae durante una acción larga](remote-mode.md#cuando-la-conexión-se-cae-durante-una-acción-larga)).
- **Registro de conexión** — trae al frente el equipo, en su pestaña o en su ventana, con su registro de conexión. El registro vive con el equipo abierto, así que el botón está desactivado mientras el equipo no está abierto en ninguna parte.
- **Editor** — el editor en el que este remoto abre las carpetas: **Automático**, o uno de los editores configurados que abren carpetas remotas, como VS Code.
- **Menú contextual** — un clic derecho sobre un equipo de la lista, o la tecla de menú o **Mayús+F10**, abre su menú: **Conectar** o **Ir a su ventana**, **Registro de conexión**, y dos acciones que explican lo que hacen. **Desinstalar el servidor de gitbox…** borra el servidor instalado en el equipo, tras una confirmación, y pregunta otra vez cuando otra ventana todavía lo usa; los repositorios y el `gitbox.json` del equipo se quedan, y el equipo sigue en la lista con su servidor como **No instalado**. **Quitar de esta lista** olvida el remoto en este ordenador, con su editor y su carpeta del servidor, tras una confirmación; en el equipo no cambia nada. **⌘-clic** (**Ctrl-clic** en Windows y Linux) añade o quita un equipo de la selección y **Mayús-clic** selecciona un rango; el menú de una selección de varios equipos desinstala el servidor de todos ellos o los quita todos. Mientras desinstala, un inicio de sesión que espera al agente SSH aparece con el nombre del equipo, con el aviso de 1Password cuando ese es el agente, y un inicio de sesión que sigue esperando a los 75 segundos hace fallar ese equipo.
- **Color de las ventanas remotas** — el color que tiñe la barra lateral de cada ventana remota y pestaña de equipo, desplegada o como carril, en claro y en oscuro, y rellena la banda sobre el contenido, la pestaña seleccionada del equipo y la insignia del alias, para distinguir de un vistazo un equipo remoto de este ordenador. Elijo uno de seis colores (azul, el predeterminado, verde azulado, violeta, ámbar, rosa y verde), o **Volver al azul**, y la vista previa muestra el resultado. Las ventanas remotas abiertas y las pestañas de equipo de la ventana principal cambian en menos de un segundo, sin reconectar, y una pestaña que no está en pantalla muestra el color nuevo cuando cambio a ella. El color es una preferencia de este ordenador: nunca llega al `gitbox.json` de un host.

En una ventana remota, el onboarding y **Raíces** aceptan una carpeta escrita para el host en lugar del diálogo de carpetas: la línea bajo el campo dice a qué la resuelve el host.

Un host sin `gitbox.json` abre el onboarding de la primera ejecución, titulado **Configura gitbox en** y el alias. La carpeta, la cuenta y el primer proyecto se configuran en el host, o solo la carpeta con **Omitir y abrir gitbox**, y el host guarda su propio `gitbox.json`, y crea `~/.config/gitbox/` cuando falta. No se escribe nada allí hasta que elijo la carpeta, así que desconectar antes deja el host como estaba. Cuando la conexión se cae durante el onboarding, la ventana muestra la tarjeta de conexión; la siguiente conexión pregunta otra vez al host y abre el panel si la carpeta se guardó, o el onboarding en caso contrario.

Una vez conectada, la ventana del remoto, o la pestaña del equipo, es la ventana completa de Gitbox, que muestra y cambia el host:

- **Qué funciona** — el estado, **Fetch de todo**, **Fetch**, los detalles del repositorio, las insignias de pull requests, el estado de los espejos, **Buscar proyectos**, las comprobaciones de credenciales y **Comprobación del sistema**, todo ejecutado en el host. También los cambios de la configuración del host: editar, renombrar y borrar cuentas, las raíces, los grupos de espejos, añadir repositorios descubiertos a la configuración, ignorar clones, los ajustes y los arreglos de la configuración de git del host, y reparar o restaurar su `gitbox.json`. Añadir una cuenta y configurar sus credenciales también se ejecutan allí: un token se guarda en el host, y una clave SSH se crea y se queda allí, con su clave pública copiada al portapapeles de este ordenador (consulta [Hosts remotos](credentials.md#hosts-remotos)). Clonar, actualizar, borrar clones y crear repositorios, la limpieza, la configuración de espejos, la adopción y la reconciliación también se ejecutan en el host. Su daemon mantiene en marcha las operaciones largas cuando la conexión se cae. Un enlace de PR se abre en el navegador de este ordenador.
- **Abrir carpetas** — VS Code, un perfil de terminal y un AI harness abren la carpeta en el host: VS Code con su extensión Remote-SSH, y el terminal y el harness en un terminal local que ejecuta `ssh -t` hasta la carpeta. En Windows un perfil de WezTerm o Alacritty abre el terminal en su propia app, y cualquier otro perfil en una consola nueva. Los demás editores aparecen atenuados con «Este editor no puede abrir carpetas en hosts remotos», y con un editor elegido para el remoto, el resto aparece atenuado con «Este remoto se abre en el editor elegido en la ventana Equipos remotos». **Mostrar en Finder** o **Mostrar en el Explorador**, la carpeta de la cuenta y **Abrir en editor** del archivo de configuración aparecen atenuados con «No disponible para hosts remotos».
- **Qué está desactivado** — el arranque automático está apagado en esta ventana. Enfoca una acción desactivada o coloca el puntero sobre ella para ver el motivo en la franja de estado inferior. GCM no se ofrece, porque un host lo rechaza. El idioma, el tema y la barra lateral son preferencias de este ordenador y siguen funcionando. La ventana local y las ventanas remotas las comparten: un cambio en una aparece en otra la siguiente vez que recupera el foco, y el guardado de ninguna ventana lo deshace.
- **El selector** — en una ventana remota el selector de equipo muestra el alias, el sistema del host y el estado de la conexión. Su menú también abre el registro de conexión; en la pestaña de un equipo, lo abre el menú **+**. Un **!** rojo significa que el host envió una lista más larga de lo que la ventana muestra.
- **El tinte** — la barra lateral lleva un tinte suave del color elegido en la ventana Equipos remotos, y la banda sobre el contenido, la pestaña seleccionada del equipo y la insignia del alias del selector de equipo toman un tono sólido del color, con un texto que mantiene 4,5:1. La barra del logo, el contenido, las tarjetas y los colores de estado quedan como en la ventana local, cuya banda es gris.
- **Reconectar** — cuando la conexión se cae, el último estado se queda en pantalla, atenuado. La franja de estado inferior muestra el estado de la conexión y ofrece **Conectar** cuando puedes reintentar a mano. Las acciones vuelven cuando Gitbox actualiza el estado de los clones del host.
- **Enlaces** — un enlace `https` se abre enseguida. Un enlace `http`, como el de una cuenta de Gitea en la red local, se abre tras un diálogo que muestra la dirección completa. Cualquier otro tipo de enlace se rechaza. Esto vale también para la ventana principal.

Antes, `ssh <alias>` tiene que entrar sin pedir nada. Un host sin `gitbox.json` recibe uno mediante el onboarding de arriba. [Modo remoto](remote-mode.md) explica la configuración, qué se instala y dónde, qué funciona en un remoto, qué hace una conexión caída con un clon, el registro de conexión y cada código de error.

### Sesiones y pestañas

La ventana principal muestra cada ordenador que gestiona en una pestaña propia, una sesión. Se abre con una pestaña, **Este ordenador**, y cada equipo que abro añade una pestaña a su lado. Las pestañas están bajo la barra del logo. Cada pestaña muestra el nombre de su sesión y cuántos de sus clones necesitan atención. La pestaña en pantalla toma el color de su sesión y se une a la banda de la tarjeta de contenido que tiene debajo; las demás pestañas son redondeadas, se oscurecen al pasar el ratón, y la pestaña de un equipo muestra una marca de su color. Las flechas, **Inicio** y **Fin** mueven entre pestañas. En la vista de pestañas, ⌘1 a ⌘8 en macOS (Ctrl+1 a Ctrl+8 en el resto) eligen de la primera a la octava pestaña y ⌘9 (Ctrl+9) la última, ⌘T (Ctrl+T) abre el menú **+** con su campo de búsqueda listo, y ⌘W (Ctrl+W) desconecta el equipo en pantalla, como hace su ✕; en **Este ordenador** no hace nada, y nunca cierra la ventana. Estas teclas no hacen nada en la vista de píldora, en una ventana separada, mientras escribo en un campo ni con un diálogo abierto.

**Preferencias → General → Apariencia → Sesiones** elige cómo muestra la ventana principal sus sesiones: **Pestañas**, la opción por defecto, **Píldora** o **Ventanas**. Pestañas y Píldora mantienen todas las sesiones en la ventana principal. **Ventanas** abre cada equipo en una ventana propia, como hace `GitboxApp --remote <alias>`, y la ventana principal se queda solo con **Este ordenador**. Cada ventana es un proceso propio, así que un cambio a Ventanas o desde Ventanas se aplica la próxima vez que arranque Gitbox. Gitbox guarda la elección en `global.session_view`. En todas las vistas un equipo está abierto en una sola ventana a la vez: pedir un equipo que otra ventana tiene abierto trae esa ventana al frente.

- **Abrir un equipo** — elegir un equipo en el menú **+** tras las pestañas, o **Conectar** en la ventana Equipos remotos, abre el equipo como pestaña, o muestra su pestaña si ya está abierta. La pestaña de un equipo funciona como la ventana remota de arriba: su tinte, lo que funciona y lo que está desactivado.
- **El menú +** — el campo de arriba busca entre los equipos, o acepta un alias SSH, un nombre de equipo o `user@host`: **Conectar a** lo guarda tal como lo escribí y conecta, y con `user@host` ssh inicia sesión como ese usuario. Un valor que empieza por `-` o contiene más de una `@` me pide añadir una entrada `Host` para él en `~/.ssh/config` y escribir su alias. El menú lista los equipos abiertos en esta ventana y los equipos guardados, cada uno con su estado. **Conectar a un equipo SSH…** lista las entradas `Host` de mi configuración SSH aún no añadidas, **Ver el registro de conexión** abre el registro del equipo en pantalla, y **Gestionar equipos remotos…** abre la ventana Equipos remotos.
- **Cada pestaña por su cuenta** — cada pestaña guarda sus propias cuentas, repositorios, avisos, diálogos y estado. Un diálogo que dejo abierto en una pestaña espera allí mientras trabajo en otra, porque la barra de pestañas queda por encima de él. Una pestaña oculta sigue con sus comprobaciones, así que está al día cuando vuelvo.
- **Preferencias por pestaña** — la sección **Este ordenador** o **Equipo** de Preferencias pertenece a la pestaña en pantalla; la sección **General** pertenece a la app y vale para todas las pestañas (consulta [Preferencias](#preferencias)).
- **Cerrar una pestaña** — la ✕ de la pestaña de un equipo desconecta el equipo y cierra su pestaña; abrir de nuevo el equipo vuelve a conectar. La pestaña **Este ordenador** no tiene ✕.
- **Orden de las pestañas** — arrastrar la pestaña de un equipo la mueve entre las pestañas de equipos, y **Mayús+←** o **Mayús+→** mueve un puesto la que tiene el foco. **Este ordenador** se queda siempre la primera y el **+** el último, y el menú **+** lista los equipos abiertos en el mismo orden. El orden dura mientras Gitbox está abierto: un equipo que abro después se añade al final.
- **Hasta ocho sesiones** — la ventana tiene hasta ocho sesiones, incluidas las que la píldora cerró y siguen conectadas. En el límite, abrir un equipo termina la más antigua de ellas para hacer sitio; sin ninguna, el equipo no se abre y Gitbox me pide cerrar una antes.
- **Un equipo que otra ventana tiene abierto** — un equipo está abierto en una sola ventana a la vez, así que Gitbox nunca mantiene dos conexiones con él. Cuando una ventana propia (`GitboxApp --remote <alias>`) ya tiene el equipo, elegirlo trae esa ventana al frente en lugar de abrir una pestaña. Lanzar `GitboxApp --remote <alias>` mientras la ventana principal tiene el equipo muestra su pestaña en lugar de abrir una segunda ventana.
- **La actualización** — la píldora de actualización se queda en la barra del logo al cambiar de pestaña, y el aviso tras una actualización interrumpida queda por encima de todas las pestañas, porque los dos atañen a la app (consulta [Notificación de actualización](#notificación-de-actualización)).

#### Píldora de sesión

Con **Píldora** elegida en **Preferencias → General → Apariencia → Sesiones**, la ventana muestra las mismas sesiones sin la barra de pestañas. El selector de equipo junto al título, la píldora de sesión, nombra la sesión en pantalla y cuenta las otras sesiones que la ventana mantiene abiertas a su lado, por ejemplo **+2**.

- **Cambiar de sesión** — elegir un equipo o **Este ordenador** en el menú de la píldora cambia la ventana en el sitio. Cada sesión sigue por su cuenta, como con pestañas: sus cuentas, repositorios, avisos, diálogos y estado. Un diálogo que dejo abierto en una sesión espera allí: la píldora queda por encima de él, así que cambiar de sesión nunca lo cierra, y al volver lo encuentro como lo dejé. Los demás botones de la barra del logo esperan hasta que el diálogo se cierra. Una sesión oculta sigue con sus comprobaciones.
- **Lo que dice el menú** — la sesión en pantalla dice **En pantalla**, un equipo sin sesión dice **Sin abrir**, y una cerrada aún conectada dice **Cerrada, aún conectada**.
- **Cerrar** — **Cerrar esta sesión** en el menú cierra la sesión en pantalla, y se muestra **Este ordenador**. El equipo sigue conectado durante 10 minutos: elegirlo de nuevo dentro de ese tiempo lo devuelve tal como lo dejé, sin una carga nueva. Pasados 10 minutos la conexión termina. **Este ordenador** nunca se cierra.
- **Cambiar la vista** — pasar de pestañas a la píldora de sesión y al revés se aplica al momento, mantiene la sesión en pantalla y no recarga nada.

#### Ventanas separadas

Con **Ventanas** elegida en **Preferencias → General → Apariencia → Sesiones**, cada equipo tiene una ventana propia, y la ventana principal muestra solo **Este ordenador**, sin barra de pestañas.

- **Abrir un equipo** — elegir un equipo en el selector de equipo, o **Conectar** en la ventana Equipos remotos, abre el equipo en una ventana propia, titulada `gitbox · <alias>`, o trae su ventana al frente si ya está abierta. La ventana del equipo funciona como la ventana remota de arriba.
- **Cambiar la vista** — cada ventana es un proceso propio, así que un cambio a **Ventanas** o desde **Ventanas** se aplica la próxima vez que arranque Gitbox. Hasta entonces la opción **Sesiones** de Preferencias lo indica, y las ventanas abiertas conservan su vista.

### Notificación de actualización

Gitbox comprueba si hay actualizaciones al arrancar y cada seis horas mientras está abierto. Cuando hay una versión más nueva, aparece una píldora ámbar junto al título GitBox en la barra del logo. Haz clic en ella para descargar y aplicar la actualización en su sitio. Gitbox verifica la firma y el checksum de la release y rechaza una actualización que falle cualquiera de las dos comprobaciones; consulta [Firma de releases](release-signing.md). Reemplaza solo lo que ya está instalado junto a la app (en macOS, el bundle `GitboxApp.app` completo) y se reinicia en la nueva versión. Si la nueva versión no puede arrancar por su cuenta, la píldora lo indica: haz clic en **Salir** y vuelve a abrir la app. La píldora aparece en cada arranque hasta que actualizas; la ✕ la oculta hasta el siguiente arranque.

Si el primer arranque se interrumpe, vuelve a abrir Gitbox. Elige **Volver a la versión anterior** para restaurarla o **Conservar esta versión** después de comprobar que funciona. Gitbox conserva la copia durante un máximo de siete días y comprueba su integridad antes de restaurarla.

La AppImage de Linux solo avisa: al hacer clic en la píldora se abre la página de la release, y tú descargas la nueva AppImage y sustituyes el archivo antiguo.

El actualizador sigue la release que GitHub marca como latest, así que una GUI v1 pasa a v2 de la misma forma.

### Aviso de identidad global

Si tu `~/.gitconfig` tiene un `user.name` o un `user.email` global, la franja de estado inferior muestra un aviso naranja, porque una identidad global puede sobrescribir las identidades por repo que Gitbox configura para cada cuenta. Haz clic en **Quitar** para limpiar esas entradas, o descarta el aviso con **✕**.

### Aviso de credential helper global

Cuando al menos una cuenta usa GCM, Gitbox comprueba que tu `~/.gitconfig` global tiene un `credential.helper` que resuelve a Git Credential Manager (`manager`, el heredado `manager-core` o una ruta absoluta al binario `git-credential-manager`) y `credential.credentialStore` fijado para tu SO (`keychain` en macOS, `wincredman` en Windows, `secretservice` en Linux). Si un ajuste requiere atención, la franja de estado inferior nombra el problema. Sin un helper de GCM, el inicio de sesión cae en un prompt de terminal y falla en la app con `fatal: could not read Password ... Device not configured`.

Haz clic en **Configurar** para corregir las dos entradas en un paso. Gitbox también guarda los mismos valores por defecto en `gitbox.json`, así que la comprobación sigue pasando aunque `~/.gitconfig` se edite después. Descarta el aviso con **✕** para gestionarlo a mano.

### Aviso de gitignore global

La franja de estado inferior muestra un aviso cuando falta `~/.gitignore_global`, su bloque recomendado está desactualizado, hay patrones gestionados duplicados fuera del bloque o `core.excludesfile` no está definido. **Instalar** escribe un bloque seleccionado de patrones de basura del SO (`.DS_Store`, `Thumbs.db`, `*~`, …), apunta `core.excludesfile` a él y guarda una copia con marca de tiempo `.bak-YYYYMMDD-HHMMSS` de cualquier archivo existente, conservando las tres últimas. Los patrones y comentarios que añades fuera del bloque gestionado sobreviven a cada reinstalación.

**Preferencias → Este ordenador → Git global → Gitignore global** activa o desactiva la comprobación automática al arrancar (`global.check_global_gitignore`). El botón **Instalar** siempre funciona, sea cual sea el ajuste. El formato del bloque gestionado está en [Arquitectura › pkg/gitignore](architecture.md#pkggitignore--autorreparación-del-gitignore-global).

## Consejos

- **Posición de la ventana** — Gitbox recuerda el tamaño y la posición de su ventana. Si la ventana fuera a abrirse fuera de la pantalla, por ejemplo después de desconectar un monitor, se centra en tu pantalla principal.
- **Ediciones externas** — cuando editas `gitbox.json` a mano, la app recoge los cambios cuando su ventana recupera el foco.
- **La misma config que v1** — la app lee `~/.config/gitbox/gitbox.json`, el mismo archivo que usaba v1. Las versiones de config anteriores migran a la versión 5 al cargarse, y el siguiente guardado escribe el formato nuevo.
- **Copias de seguridad automáticas** — cada guardado significativo deja una copia fechada como `gitbox-20260401-143025.json` junto a la config, y la pantalla de recuperación restaura cualquiera de ellas con un clic. Consulta [Formato de config](architecture.md#4-formato-de-config-v5).

## Ver también

- [Credenciales](credentials.md) — tipos de credencial, permisos y resolución de problemas
- [Referencia del archivo de config](architecture.md#4-formato-de-config-v5) — cada clave de `gitbox.json`
- [Arquitectura](architecture.md) — diseño técnico
