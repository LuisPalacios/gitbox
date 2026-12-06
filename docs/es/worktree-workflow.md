# Flujo de trabajo con worktrees

> Para contribuidores que trabajan con Claude Code o Codex: qué escribo, apruebo y fusiono cuando varias sesiones de agente trabajan en varios issues a la vez, cada una en su propio worktree.

Cada issue tiene su propia sesión, su rama y su worktree bajo `~/.wt/<repo>/<N>-<slug>` (`%USERPROFILE%\.wt` en Windows). La variable de entorno `GITBOX_WT_ROOT` mueve esa raíz a otra carpeta absoluta, como una de un [Dev Drive](multiplatform.md#un-dev-drive-en-windows); debe ser una carpeta real, sin enlaces ni junctions en el camino. Las skills ejecutan cada comando `gh` como la cuenta dueña de `origin` mediante `scripts/gh-as-owner.sh`, sin cambiar la cuenta activa de `gh` para otras sesiones, se detienen antes de cada push, PR y merge, y se encargan de la mecánica. Escribo `/skill` en Claude Code y `$skill` en Codex.

## Issues independientes y work units

El trabajo es un issue independiente o una work unit (etiqueta `work-unit`) cuyas tareas son sus sub-issues directos de GitHub, sin niveles más profundos.

- `/wu-container <description>` redacta una work unit con su propósito, problema, requisitos de alto nivel y criterios de aceptación. `/wu-container --independent <description>` redacta un issue independiente.
- `/wu-tasks <N>` propone tareas que cubren los criterios de aceptación de la work unit, con dependencias y orden, y enlaza las que apruebo como sub-issues nativos.

Las dos me enseñan los borradores antes de que nada llegue a GitHub.

## Un issue por sesión

En una sesión nueva en el clon principal escribo `/work-issue 42`. La skill muestra el título, las etiquetas, la rama (`fix`, `feat` o `chore` según la etiqueta, seguido de `/<N>-<slug>`) y la ruta del worktree, y tras mi confirmación crea el worktree desde `origin/main`. El issue 43 tiene una segunda sesión. Volver a ejecutar `/work-issue <N>` retoma el trabajo en la fase correcta.

Un plan existente va en el segundo argumento: una ruta de archivo, una URL o `issue` para una sección `Plan`, `Implementation`, `Approach` o `Proposed solution`. Un plan que nombra archivos, verificación y decisiones clave se adopta; uno parcial se completa conmigo. Apruebo el plan antes de cualquier cambio de código.

## Acceso único

`~/.wt` queda fuera de la carpeta de la sesión, así que cada herramienta necesita un permiso una vez por máquina. Con `GITBOX_WT_ROOT` definida, el permiso nombra esa carpeta. La skill muestra el cambio exacto y solo lo aplica si digo que sí:

- **Claude Code:** `~/.wt` en `permissions.additionalDirectories` y `Edit(~/.wt/**)` en `~/.claude/settings.json`. Claude Code me pide confirmar esa escritura.
- **Codex:** con acceso completo al sistema de archivos no hace falta nada. En modo `workspace-write`, `~/.wt` y las cachés de Go van en `writable_roots` de `~/.codex/config.toml`, más reglas de permiso en `~/.codex/rules/default.rules` para `git add`, `git fetch origin` y un commit sin hooks. Relanzo Codex tras el permiso.

Cuando lo rechazo, usa un permiso de sesión (`/add-dir <worktree>` en Claude Code, `--add-dir <worktree>` en Codex), después prueba las escrituras, git, Go y las herramientas de build, y pide lo que falte en una sola petición. Ninguna regla de permiso cubre un push, un PR, un rebase ni un comando `gh`.

## Ejecuciones desatendidas

Cuando la sesión nunca pide permisos (Claude Code en modo auto o `claude --dangerously-skip-permissions`, Codex con `codex -a never`), o añado `unattended` tras el número, la ejecución no pregunta nada. Escribe su plan en la conversación, implementa, verifica, ejecuta el gate y se detiene con un único informe: commits, resultados, el smoke check y el comando de publicación. Una decisión que no puede tomar termina la ejecución con ese informe. Nunca aplica por sí misma el permiso único.

## Las puertas que respondo

En una ejecución atendida, la skill se detiene para mí aquí:

1. **Issue y ruta:** confirmo el issue, la rama y el worktree.
2. **Plan:** confirmo el resumen y después apruebo el plan.
3. **Smoke test:** cuando pasan `go vet`, las pruebas enfocadas, el build de la GUI y `./scripts/gate.sh`, me da el binario, una comprobación concreta y el comando de push. Respondo "push it" o informo de lo que se ha roto.
4. **Sincronización:** cuando `origin/main` ha avanzado, ofrece `git rebase origin/main`, que repite la verificación y el smoke test.
5. **Push:** sube la rama e informa del resultado del gate sobre el commit.
6. **PR:** muestra un título y un cuerpo anonimizados con `Closes #<N>`, y abre el PR tras mi aprobación.

Nunca hace merge.

## Un lote de tareas

`/wu-coordinate-tasks <N>` convierte la sesión actual en supervisora de las tareas directas de una work unit:

```text
/wu-coordinate-tasks <N>
/wu-coordinate-tasks <N> --count 30 --concurrency 20 --active <issues>
/wu-coordinate-tasks <N> --resume <owner>
```

El número de la work unit es obligatorio, también al retomar. Solo, equivale a `--count 3 --concurrency 3 --active none`; la concurrencia tiene un máximo de 25 y baja según la capacidad, las dependencias y los conflictos de archivos. La supervisora anuncia primero las opciones efectivas. `--active` nombra los issues que otras sesiones tienen asignados. La invocación autoriza solo trabajo local; `--publish` añade los push y los PR, `--update-work-unit` añade la actualización de casillas del contenedor, y nada autoriza un merge. Las reservas cubren un clon y sus worktrees, no otras máquinas, y los smoke tests de la GUI se ejecutan de uno en uno.

## Estado compartido entre worktrees

Los árboles de código están aislados, pero esto no:

- `~/.config/gitbox/gitbox.json`, el agente SSH, Git Credential Manager y la config global de git. Nunca ejecuto la configuración de credenciales ni los flujos de primer arranque en dos sesiones a la vez.
- El fixture de proveedores: `go test -short ./...` funciona bien en paralelo, pero la prueba de escenario de `go test ./...` se ejecuta en una sola sesión cada vez.
- Las ramas: git rechaza la misma rama en dos worktrees, y nunca subo una rama remota desde dos worktrees.

Un worktree dentro de una raíz de clones aparece en GitboxApp en **Clones sin ubicar** como **un worktree de git de otro clon**. Gitbox nunca lo adopta; lo dejo, pulso **Ignorar** o mantengo `~/.wt` fuera de todas las raíces de clones.

## Merge

`/merge-pr <PR#>` se ejecuta en cualquier sesión. Se detiene ante trabajo sin commit o sin subir en el worktree, ofrece un rebase cuando `main` ha avanzado y exige un gate superado en el commit head y ningún check de GitHub fallido. Me muestra `gh pr merge <PR#> --squash` y espera mi visto bueno. Después borra la rama remota, elimina el worktree y la rama local, y me dice cuánto va por detrás el `main` del clon principal, con el comando para actualizarlo. Nunca hace checkout, pull ni reset de nada en el clon principal.

### Fusionar varios PR con un solo gate

`/merge-pr 14 12 13` deduce el orden (los PR apilados después de su base, el resto por número), los apila sobre `origin/main` en un worktree temporal y ejecuta un solo gate sobre la punta. Después hace force push de cada rama en su posición de la pila y hace squash merge en orden, de modo que cada merge deja un árbol que el gate ha probado. Nombrar varios PR es mi visto bueno para todo ello. Un PR inutilizable, un conflicto sin solución, un carril que falla o un head que se ha movido hacen que vuelva a un gate por PR.

## Limpieza

Para trabajo abandonado o una sesión que se ha caído:

```bash
git worktree remove ~/.wt/gitbox/42-my-slug           # se niega si hay cambios; añade --force para forzarlo
git worktree prune                                     # olvida los worktrees borrados del disco
git branch -D fix/42-my-slug
git worktree list
```

## FAQ

**¿Puedo trabajar sin un issue?** No. Para trabajo exploratorio abro antes un issue `chore` breve.

**¿Qué pasa si abandono el trabajo a mitad del flujo?** Dejo el worktree; `/work-issue <N>` lo retoma más tarde.

**¿Cómo sigo en otra máquina?** Subo la rama y hago checkout de ella allí.

**¿Qué pasa si `/merge-pr` se detiene tras el merge?** Lo vuelvo a ejecutar; ve el PR fusionado y pasa directamente a la limpieza.
