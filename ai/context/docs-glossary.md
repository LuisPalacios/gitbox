---
read-when: Before writing user docs or UI text that names a Git concept, or changing a catalog label this glossary quotes.
---

# Documentation glossary

Each row maps the plain term the user docs use to its Git term and to the label Gitbox shows, quoted from `cmd/gui/frontend/src/lib/i18n.ts` by key. The user docs lead with the plain term and give the Git term once, as the History tab does with **Git terms** on ([docs-voice.md](docs-voice.md)). A count shows as N, as in the docs. When a catalog label in a row changes, I update the row and every doc that quotes it.

## Projects and accounts

| Plain term | Git term | Key | English label | Spanish label |
| --- | --- | --- | --- | --- |
| project | repository | `discover.title` | Find projects | Buscar proyectos |
| download a project | clone | `onboard.downloadProject` | Download a project | Descargar un proyecto |
| clone (a project on this computer) | clone | `repo.clone` | Clone | Clonar |
| use a folder that is already there | existing clone | `onboard.adoptProject` | Use an existing project | Usar un proyecto existente |
| account | identity and credential | `account.add` | Add account | Añadir cuenta |
| account identity | `user.name`, `user.email` | `save.identityOk` | Account identity | Identidad de la cuenta |
| credential | credential helper, token or SSH key | `health.fix.change` | Fix credential | Arreglar credencial |
| folders for clones | clone roots | `settings.roots` | Clone roots | Raíces de clonado |

## Keeping clones up to date

| Plain term | Git term | Key | English label | Spanish label |
| --- | --- | --- | --- | --- |
| check for updates | fetch | `repo.fetchOrigin` | Fetch | Fetch |
| check every clone | fetch | `top.fetchAll` | Fetch all | Fetch de todo |
| bring in updates | pull, fast-forward only | `publish.bringIn` | Bring in updates | Traer actualizaciones |
| update one clone | pull, fast-forward only | `repo.pull` | Pull | Pull |
| update every clone | pull, fast-forward only | `top.pullAll` | Pull all | Pull de todo |
| up to date | up to date | `status.upToDate` | Up to date | Al día |
| new versions on the server | behind | `status.behind` | N behind | N por detrás |
| versions not published yet | ahead | `status.ahead` | N ahead | N por delante |
| changed files | working tree changes | `status.localChanges` | N local changes | N cambios locales |
| both sides have new versions | diverged | `status.diverged` | Diverged | Divergido |
| a branch only on this computer | branch without upstream | `repo.localBranch` | Local branch | Rama local |
| on a saved version, not a branch | detached HEAD | `status.detached` | Detached HEAD | HEAD desacoplado |

## The clone page

| Plain term | Git term | Key | English label | Spanish label |
| --- | --- | --- | --- | --- |
| where the clone shows | layout | `settings.cloneLayout` | Opened clone | Clon abierto |
| beside the list | split layout | `settings.cloneLayoutSplit` | Split | Dividida |
| over the list | page layout | `settings.cloneLayoutPage` | Page | Página |
| under its row | inline layout | `settings.cloneLayoutInline` | Inline | En línea |
| changes | status | `proof.changes` | Changes | Cambios |
| history | log, commit graph | `detail.history` | History | Historial |
| Git settings of the clone | `.git/config` | `proof.tab` | Git configuration | Configuración git |
| show the Git words | Git terms | `history.gitTerms` | Git terms | Términos git |
| more history | older commits | `history.loadOlder` | Load older history | Cargar historial anterior |

## History graph

| Plain term | Git term | Key | English label | Spanish label |
| --- | --- | --- | --- | --- |
| version | commit | `history.list` | Versions of this clone | Versiones de este clon |
| where I am | HEAD | `history.youAreHere` | You are here | Estás aquí |
| unsaved changes | working tree | `history.unsaved` | Unsaved changes | Cambios sin guardar |
| not published | ahead | `history.unpublished` | Not published | Sin publicar |
| incoming | behind | `history.incoming` | Incoming | Entrante |
| branch | branch | `history.branchTip` | A branch in this clone | Una rama de este clon |
| branch on the server | remote-tracking branch | `history.remoteTip` | A branch on the server | Una rama en el servidor |
| the cloud: how far my branch on the server reaches | upstream | `history.cloudTip` | Your branch on the server reaches this version | Tu rama en el servidor llega hasta esta versión |
| not on the server yet | no upstream | `history.step.noUpstream.title` | Not on the server yet | Aún no está en el servidor |
| the server's branch is gone | upstream gone | `history.step.upstreamGone.title` | The server's branch is gone | La rama del servidor ya no existe |
| conflicts | conflict | `history.step.conflict.title` | Conflicts to resolve | Conflictos por resolver |
| all up to date | up to date | `history.step.upToDate.title` | All up to date | Todo al día |

## Switching, saving and publishing

| Plain term | Git term | Key | English label | Spanish label |
| --- | --- | --- | --- | --- |
| switch branch | switch | `history.action.switch` | Switch to this branch | Cambiar a esta rama |
| go back to the previous branch | switch back | `history.goBack` | Go back | Volver |
| save a version | commit | `save.button` | Save version | Guardar versión |
| describe the version | commit message | `save.message` | Describe this version | Describe esta versión |
| files to save | staged files | `save.files` | Files to save | Archivos que guardar |
| new file | untracked | `save.new` | new | nuevo |
| publish | push | `publish.button` | Publish | Publicar |
| another folder of the same clone | linked worktree | `worktree.tip` | Linked worktree of this clone at {path} | Worktree enlazado de este clon en {path} |
