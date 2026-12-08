# Upcoming release notes

- A clone whose files Git could not write on this computer shows **Error** with **The files are not on this computer**, instead of listing every file as a local change. On Windows that happens when the project holds names the system does not allow, such as a folder that ends in a space or a file with `|` or `:` in its name. The failed clone's notice says the same, and Pull all skips the clone.
