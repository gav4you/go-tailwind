
### Programs to download

| System | File |
|---|---|
| Windows | `go4wind-windows-x64.zip`, or `go4wind-windows-arm64.zip` for a PC with an ARM chip |
| Mac | `go4wind-macos-arm64.tar.gz`, or `go4wind-macos-x64.tar.gz` for a Mac with an Intel chip |
| Linux | `go4wind-linux-x64.tar.gz`, or `go4wind-linux-arm64.tar.gz` for an ARM machine |
| Linux on other processors | `go4wind-linux-x86.tar.gz` (Intel and AMD, 32-bit), `go4wind-linux-arm.tar.gz` (ARM, 32-bit), `go4wind-linux-riscv64.tar.gz`, `go4wind-linux-ppc64le.tar.gz` (POWER), `go4wind-linux-s390x.tar.gz` (IBM Z) |
| FreeBSD, NetBSD, OpenBSD | `go4wind-freebsd-x64.tar.gz`, `go4wind-netbsd-x64.tar.gz`, `go4wind-openbsd-x64.tar.gz`, and the same with `arm64`, which nobody has tested |

Each has the commands `go4wind` and `go4windjs` in it and needs nothing else, not even Go. They are not signed, so Windows and macOS warn about them. To check that a file was built by GitHub from this source: `gh attestation verify <file> --owner gav4you`. If you aren't logged in to GitHub, download `provenance.intoto.jsonl` too, and add `--bundle provenance.intoto.jsonl`.
