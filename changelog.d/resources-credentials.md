### Security

- Refuse to ship a symbolic link, and a file of the app's `resources/` directory that looks like a credential — a private key's or key store's name, or a PEM private-key block — naming the file and the `resources.allow` way out (#2720).

### Changed

- Leave the dotfiles and dot-directories of the app's `resources/` directory out of every package, as the source tree's walk does, unless `resources.allow` names them (#2720).
