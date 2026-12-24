
### Programs to download

| System | File |
|---|---|
| Windows | `gotw-windows-x64.zip`, or `gotw-windows-arm64.zip` for a PC with an ARM chip |
| Mac | `gotw-macos-arm64.tar.gz`, or `gotw-macos-x64.tar.gz` for a Mac with an Intel chip |
| Linux | `gotw-linux-x64.tar.gz`, or `gotw-linux-arm64.tar.gz` for an ARM machine |

Each has the commands `gotw` and `gotwjs` in it and needs nothing else, not even Go. They are not signed, so Windows and macOS warn about them. To check that a file was built by GitHub from this source: `gh attestation verify <file> --owner gav4you`.
