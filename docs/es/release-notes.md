# Notas de la próxima versión

- Puedo elegir una herramienta de IA por defecto, y el botón rápido de cada clon, worktree y cuenta la abre. Hasta ahora el botón rápido ofrecía siempre la primera herramienta de la lista.
- **Preferencias › Herramientas de IA › Gestor** abre una página de herramientas de IA, junto al gestor de Terminales. En ella fijo o quito la predeterminada, oculto o muestro una herramienta, añado, edito y borro las mías, y vuelvo a detectar, sin editar `gitbox.json` a mano.
- Gitbox detecta las apps de escritorio de IA, ChatGPT (que incluye Codex) y Claude Desktop, y las lista en su propio grupo. Con una como predeterminada, el botón rápido la abre: ChatGPT en Windows y macOS empieza un hilo nuevo en la carpeta del clon, y una app que no admite carpeta se abre o pasa a primer plano, con un aviso que lo dice. Las apps de escritorio solo se ejecutan en este ordenador y nunca aparecen en la ventana de un host remoto.
- Gitbox ya no comprueba con qué cuenta actúa la CLI de GitHub (`gh`) después de un lanzamiento, así que su aviso ya no se apila en la barra de estado. Cada terminal o herramienta de IA es responsable de su propia cuenta de `gh`.
