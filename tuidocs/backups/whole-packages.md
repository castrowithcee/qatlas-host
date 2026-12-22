---
title: "5. Package sources and packages"
order: 25
keywords: [packages, sources, apt, dnf]
screens: [backups/whole/packages]
---
# 5. Package sources and packages

Each foreign package source comes with its own signing key, then the packages you had chosen are installed from the sources. A package that no source offers is named and the others are installed. Sources of another distribution or release are not ticked. Kernels, drivers and packages of the provider never come.

No package is removed, and nothing that is here is replaced. Same on the command line: `sudo qhost backup restore-packages`.
