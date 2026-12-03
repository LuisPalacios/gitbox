# Primeros pasos

> Para usuarios nuevos: cómo pasar del primer arranque de Gitbox al historial de un primer proyecto.

El primer arranque abre una configuración guiada corta, en tres pasos. Elijo una carpeta para mis proyectos, conecto una cuenta y descargo un primer proyecto. Después abro ese proyecto y leo su historial. Esta página lo recorre todo.

Instala Gitbox primero, como explica el [README](../../readme.md#install). Iniciar sesión con el navegador necesita Git Credential Manager (GCM). Un token o una clave SSH funcionan sin él.

## Paso 1: elegir la carpeta de proyectos

![La pantalla Bienvenido a gitbox en el paso 1 de 3: un campo para la carpeta de proyectos, un botón Examinar, una vista previa de dónde irán los proyectos y el botón Configuración guiada](../../assets/es/screenshot-onboarding.png)

La pantalla **Bienvenido a gitbox** pregunta dónde viven mis proyectos.

1. Escribe una carpeta, como `~/00.git` o `C:\repos`, o elige una con **Examinar**.
2. Revisa la vista previa bajo el campo. Muestra la ruta completa, la estructura `carpeta de la cuenta / organización / proyecto` y cuántos proyectos hay ya.
3. Elige **Configuración guiada** para seguir, u **Omitir y abrir gitbox** para ir directo a la ventana principal.

Las dos opciones guardan la carpeta. Gitbox pone dentro cada proyecto que descarga, y nunca mueve un proyecto que ya está allí. La carpeta debe admitir escritura. Puedo añadir más carpetas después en [Preferencias](customizing.md).

## Paso 2: conectar una cuenta

El segundo paso pregunta dónde están guardados mis proyectos y de quién es la cuenta.

1. Elige un recuadro: **GitHub**, **GitLab**, **Bitbucket**, o el recuadro de **Forgejo** y **Gitea**. En este último, elige cuál de los dos y escribe la **Dirección del servidor**.
2. Escribe el usuario en ese servicio y después el nombre y el **Email**. Gitbox los rellena con la identidad global de Git cuando la encuentra. Los muestra como autor de cada versión guardada con esta cuenta.
3. Revisa el **Nombre de la carpeta de la cuenta** que propone Gitbox, como `github-alexdev`. Elige **Editar nombre de carpeta** para cambiarlo. Admite letras, números y guiones.

Para Bitbucket, el campo pide el workspace en lugar del usuario. El workspace es el `<workspace>` de `bitbucket.org/<workspace>/<repo>`, y puede no coincidir con el usuario de Bitbucket.

### Iniciar sesión con el navegador o con un token

Elige **Iniciar sesión con el navegador** para abrir la página de inicio de sesión del proveedor a través de GCM. Inicia sesión allí. Gitbox espera y pasa al paso 3 en cuanto el inicio de sesión funciona.

Para usar un token de acceso personal en su lugar:

1. Elige **Usar un token** y después **Continuar con un token**.
2. Abre el enlace **Crear un token**. Abre la página de tokens del proveedor, y Gitbox enumera los permisos que necesita el token.
3. Crea el token, pégalo en **Token** y elige **Conectar**.

Cuando falta GCM, el paso lo dice y muestra el comando que lo instala en este sistema. Después de instalarlo, elige **Volver a comprobar**. **Usar un token** funciona sin GCM.

Cuando el inicio de sesión falla, Gitbox explica por qué. Ofrece **Reintentar**, **Usar un token** o **Cambiar los datos** para volver al formulario.

En un host remoto, la configuración pide un token, porque un inicio de sesión con el navegador no puede guardar su secreto allí. Consulta [Modo remoto](remote-mode.md).

Cada cuenta usa un solo tipo de credencial: un inicio de sesión con el navegador (GCM), un token o una clave SSH. [Qué tipo usar](credentials.md#qué-tipo-usar) me ayuda a elegir, y puedo cambiarlo más adelante.

## Paso 3: descargar un primer proyecto

El último paso confirma el proveedor, el servidor y el usuario que se han conectado. Después ofrece dos caminos:

- **Descargar un proyecto** enumera los proyectos (repositorios) que la cuenta puede ver en el proveedor.
- **Usar un proyecto existente** enumera los proyectos que ya están en mi carpeta y son de esta cuenta. El paso empieza aquí cuando encuentra alguno.

Elige un proyecto y después:

1. Revisa **Carpeta del proyecto**, que muestra adónde va el proyecto o dónde está ya. Aparece un filtro cuando la lista es larga.
2. Elige **Descargar** o **Usar**, seguido del nombre del proyecto.
3. Espera a que el proyecto esté listo y elige **Hecho** para abrir la ventana principal.

Un proyecto descargado en mi ordenador es un clon. Cuando la descarga falla, el paso nombra la causa y ofrece su arreglo. Un inicio de sesión de Git fallido muestra **Debes iniciar sesión** y ofrece **Arreglar credencial**, que vuelve a la credencial.

**Omitir por ahora**, en el paso 2 o en el 3, sale de la configuración y abre la ventana principal. Salir después del paso 1 tiene el mismo efecto. Mientras no hay ninguna cuenta, **Requiere atención** ofrece **Añadir cuenta**.

## Paso 4: orientarme en la ventana

![La ventana principal con llamadas numeradas sobre la barra del logo, las pestañas de sesión, la barra lateral, una tarjeta de cuenta, una fila de clon y la barra de estado](../../assets/es/annotated-window.png)

La ventana principal muestra cada clon y lo que necesita. Los números coinciden con las llamadas de la imagen:

1. La barra del logo contiene **Pull de todo** y **Fetch de todo**, que actualizan todos los clones, y **Preferencias**.
2. Las pestañas de sesión empiezan por **Este ordenador**. Cada host remoto que conecto tiene su propia pestaña.
3. La barra lateral muestra **Requiere atención**, **Todos los repos** y cada cuenta. **Requiere atención** enseña solo lo que me necesita.
4. La tarjeta de cuenta dice si la credencial funciona. **Buscar** añade más proyectos de la cuenta.
5. La fila del clon muestra su estado, como **Al día** o **3 por detrás**, y botones para abrirlo en un harness de IA, un editor o una terminal.
6. La barra de estado muestra el progreso y los errores en su primera línea, y los recuentos de clones en la segunda.

En los arranques siguientes, Gitbox muestra al momento los clones de la última vez. Un indicador giratorio marca cada clon que aún está comprobando.

## Paso 5: abrir el clon y leer su historial

![El primer clon abierto junto a la lista: Volver y su nombre arriba, las pestañas Cambios, Historial y Configuración git, y su historial como un grafo con Estás aquí en la versión actual](../../assets/es/screenshot-clone-split.png)

Haz clic en el nombre del clon nuevo. Su página se abre junto a la lista, en la pestaña **Historial**.

El historial muestra cada versión guardada (commit) como un punto sobre una línea, de la más nueva a la más antigua. Unas marcas me dicen cómo está el clon:

- **Estás aquí** marca la versión en la que está mi clon, con el nombre de la rama al lado.
- **Cambios sin guardar** va arriba cuando cambié archivos desde mi última versión.
- **Sin publicar** marca una versión que guardé y que el servidor aún no tiene.
- **Entrante** marca una versión que tiene el servidor y no tiene mi clon.

Un clon recién descargado no tiene ninguna de las tres últimas, así que la línea sobre el grafo dice **Todo al día**. Esa línea siempre nombra el siguiente paso, y lo ofrece como botón cuando lo hay.

**Volver** o **Esc** regresa a la lista. [Usar Gitbox](gui-guide.md#abrir-un-clon) explica la página del clon, las ramas, y cómo guardar y publicar una versión.

## Adónde ir después

- [Usar Gitbox](gui-guide.md): mantener los clones al día, leer el historial, guardar y publicar, añadir cuentas y proyectos.
- [Personalizar Gitbox](customizing.md): preferencias, carpetas de proyectos, editores, terminales, harnesses de IA y actualizaciones.
- [Credenciales](credentials.md): inicio de sesión con el navegador, tokens y claves SSH en profundidad, con resolución de problemas.
- [Modo remoto](remote-mode.md): gestionar los clones de otro ordenador por SSH.
