# Documentación

> Para todo el mundo: qué documento responde a cada pregunta y cuánto se tarda en leer cada uno.

[Read the documentation in English](../README.md)

¿Es la primera vez con Gitbox? Lee el [README](../../readme.md) para instalarlo. Después sigue [Primeros pasos](getting-started.md) hasta el historial de un primer proyecto. Los dos se leen en unos 10 minutos.

Para hacer una sola cosa, ve directo a ella:

- Ver qué proyectos me necesitan: [Usar Gitbox](gui-guide.md#ver-qué-clones-me-necesitan).
- Leer el historial de un proyecto: [Leer el historial de un clon](gui-guide.md#leer-el-historial-de-un-clon).
- Guardar una versión y publicarla: [Guardar una versión](gui-guide.md#guardar-una-versión).
- Arreglar una cuenta cuyo inicio de sesión dejó de funcionar: [Credenciales](credentials.md).

## Para usuarios

| Documento | Responde a | Tiempo de lectura |
| --- | --- | --- |
| [Primeros pasos](getting-started.md) | ¿Cómo paso del primer arranque al historial de un primer proyecto? | 5 min |
| [Usar Gitbox](gui-guide.md) | ¿Cómo mantengo los clones al día, leo su historial, cambio de rama, y guardo y publico una versión? | 20 min |
| [Personalizar](customizing.md) | ¿Dónde están las preferencias, los editores, las terminales, los harnesses de IA, los workspaces y las actualizaciones? | 15 min |
| [Credenciales](credentials.md) | ¿Qué tipo de credencial encaja con una cuenta y cómo arreglo una que falla? | 13 min |
| [Modo remoto](remote-mode.md) | ¿Cómo gestiono los clones de otro ordenador por SSH? | 14 min |
| [Referencia de configuración](config-reference.md) | ¿Qué significa cada clave de `gitbox.json` y cómo se gestionan las versiones y las copias de seguridad? | 8 min |
| [Notas de la próxima versión](release-notes.md) | ¿Qué cambia en la próxima release? | 1 min |

El [ejemplo comentado](../../json/gitbox.jsonc) muestra un `gitbox.json` completo, y el [JSON Schema](../../json/gitbox.schema.json) aporta validación y autocompletado a los editores.

## Para colaboradores

| Documento | Responde a | Tiempo de lectura |
| --- | --- | --- |
| [Guía de desarrollo](developer-guide.md) | ¿Cómo compilo Gitbox, sigo sus reglas de diseño y lo amplío? | 10 min |
| [Arquitectura](architecture.md) | ¿Cómo está construido Gitbox, paquete a paquete, en local y en un host remoto? | 23 min |
| [Pruebas](testing.md) | ¿Qué pruebas existen, cómo las ejecuto y qué debe pasar antes de un PR o de una release? | 12 min |
| [Multiplataforma](multiplatform.md) | ¿Cómo compilo, envío y hago smoke tests en mis hosts macOS, Linux y Windows? | 6 min |
| [Flujo de worktrees](worktree-workflow.md) | ¿Cómo trabajo issues en worktrees paralelos y hago su merge? | 6 min |

## Para mantenedores

| Documento | Responde a | Tiempo de lectura |
| --- | --- | --- |
| [Gate local](local-gate.md) | ¿Cómo se verifica un commit en tres plataformas antes de su merge y qué sigue ejecutándose en GitHub? | 6 min |
| [Publicar releases](releasing.md) | ¿Cómo versiono, firmo, notarizo y publico una release? | 8 min |
