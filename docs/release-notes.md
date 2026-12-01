# Upcoming release notes

- **Mirrors are gone from Gitbox.** Gitbox no longer has the Mirrors view, its checks or its setup. Mirrors I already set up keep running on their provider, and I manage them in the provider's own settings. The config moves to version 6: the first save drops the `mirrors` section, after the usual dated backup, and older builds can't read the new file.
- **Manage remote hosts…** opens the host list under **This computer** in the main window, including when I start from a remote session. **Back** or **Esc** returns to my local dashboard.
