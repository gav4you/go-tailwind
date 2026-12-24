
### Programs to download

| System | File |
|---|---|
| Windows | `gotw-windows-x64.zip`, or `gotw-windows-arm64.zip` for a PC with an ARM chip |
| Mac | `gotw-macos-arm64.tar.gz`, or `gotw-macos-x64.tar.gz` for a Mac with an Intel chip |
| Linux | `gotw-linux-x64.tar.gz`, or `gotw-linux-arm64.tar.gz` for an ARM machine |
| Linux on other processors | `gotw-linux-x86.tar.gz` (Intel and AMD, 32-bit), `gotw-linux-arm.tar.gz` (ARM, 32-bit), `gotw-linux-riscv64.tar.gz`, `gotw-linux-ppc64le.tar.gz` (POWER), `gotw-linux-s390x.tar.gz` (IBM Z) |
| FreeBSD, NetBSD, OpenBSD | `gotw-freebsd-x64.tar.gz`, `gotw-netbsd-x64.tar.gz`, `gotw-openbsd-x64.tar.gz`, and the same with `arm64`, which nobody has tested |

Each has the commands `gotw` and `gotwjs` in it and needs nothing else, not even Go. They are not signed, so Windows and macOS warn about them. To check that a file was built by GitHub from this source: `gh attestation verify <file> --owner gav4you`. If you aren't logged in to GitHub, download `provenance.intoto.jsonl` too, and add `--bundle provenance.intoto.jsonl`.
