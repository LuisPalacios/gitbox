# Upcoming release notes

- A clone in **Error** now says why where I look: a red message in the status bar names the clone and the cause, with **Show** to open it, and the cause sits at the top of its **History**, **Changes** and **Git configuration** tabs. **History** no longer says **All up to date** for it, and the tooltip of **Error** names the cause.
- On Windows, a clone that fails because the project holds names Windows does not allow, such as a folder that ends in a space or a file with `|` or `:` in its name, says **Some names in this project are not valid on Windows** and how to fix them, instead of a generic checkout failure.
