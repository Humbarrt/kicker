# Example kicker module repository

A complete repository for third-party kicker modules (spec 11), as described in
[docs/repositories.md](../../docs/repositories.md). Copy this folder to a repository of your own:

```
kicker-repository.json                 name, author, public key – read when an admin adds the repository
kicker-release.pub                     your public key (keep the .key secret), checked by the workflow
modules/led-strip/                     one PlatformIO project per module
  platformio.ini                       [kicker]: manifest, version, name, description, docs, capabilities
  capabilities/example.kicker~led_strip@1.schema.json   the capability's own schema
  src/main.cpp
.github/workflows/release.yml          builds, writes and signs release.json on a tag
```

The LED strip is a 12 V RGB strip on three MOSFETs. It is the same module the kicker's simulator
shows with `kicker serve --sim --sim-third-party`, so its device panel can be tried without
hardware.
