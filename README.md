# Bridge CLI

`bridge` is the Go client for the Minecraft Bridge Mod. It uses newline-delimited JSON over TLS 1.3. The Mod decides which calls the authenticated credential and server role allow.

## Build and install

Use Go 1.24 or later. PowerShell 7 runs the release build on Windows, Linux, or macOS.

```sh
go build -o bridge ./cmd/bridge
go test ./...
pwsh -File scripts/release.ps1 -Version v0.1.0
```

The release script writes standalone binaries and `SHA256SUMS` to `dist`. It targets Windows, Linux and macOS on amd64 and arm64. Given the release files, install the local OS/architecture binary for an explicit version in one command.

```powershell
pwsh -File scripts/install.ps1 -Version v0.1.0 -ReleaseDirectory dist
```

```sh
sh scripts/install.sh v0.1.0 dist
```

Both installers verify the binary SHA-256 using the release manifest and print the installed path. The default destination is `%LOCALAPPDATA%/mc-harness-bridge/bin` on Windows and `$HOME/.local/bin` on Linux and macOS. Add the destination to PATH or invoke the printed path directly.

## Profiles

Profiles live in `mc-harness-bridge/profiles` under the OS user configuration directory. Set `BRIDGE_CONFIG_DIR` or pass `--config DIRECTORY` to use a different directory. CLI flags go before the command. `--profile NAME` selects a profile, with `default` used when omitted.

```sh
bridge profile set source '{"address":"game.example:25565","caFile":"server-ca.pem","tokenEnv":"BRIDGE_SOURCE_TOKEN","role":"source"}'
bridge profile list
bridge profile get source
bridge --profile source info
```

The profile accepts `tokenEnv` or `tokenFile`. Relative credential and certificate file paths resolve under the profile directory. With `caFile` configured, the TLS client trusts the certificates in that PEM file. With it omitted, the client uses the system trust store. The hostname or IP in `address` must match the server certificate. `role` records which Mod instance the profile targets.

Use `bridge gui` and open the loopback URL printed in the JSON output to create, edit, or delete profiles in a browser. For instance setup, profiles can store `instance`, `gameDir`, `versionDir`, `javaPath`, and `jvmOptions`. The Harness uses those values when constructing Java commands.

```sh
bridge profile import-hmcl local /path/to/game-settings.json /path/to/.minecraft fabric-26.2
```

Pass an HMCL per-instance game-settings JSON file and its game root/version ID. The importer populates the instance and version directories, and imports the running directory, explicit custom Java path, and JVM options when available. Fill inherited or auto-selected values in the Bridge profile. [HMCL game settings schema](https://github.com/HMCL-dev/HMCL/blob/main/docs/schemas/instance-game-settings/1.0.0.json)

## Requests

Commands print `{"ok":true,"result":...}` or `{"ok":false,"error":{"code":"...","message":"..."}}` on standard output. Exit codes are 0 for success, 1 for local or transport errors, 2 for invalid arguments, and 3 for RPC errors returned by the Mod. Pass `-` in place of an inline JSON object to read it from standard input. Use `--timeout 10m` before the command to change the default five-minute request timeout.

```sh
bridge --profile source world query '{"player":"Alex"}'
bridge --profile source chat reply '{"player":"Alex","message":"The snapshot is ready."}'
bridge --profile source snapshot create
bridge --profile source snapshot create '{"rectangle":{"dimension":"minecraft:overworld","minX":0,"minZ":0,"maxX":1,"maxZ":1}}'
bridge --profile source snapshot list
bridge --profile source snapshot download SNAPSHOT_ID BYTE_SIZE SHA256 local-snapshot.zip
bridge --profile analysis analysis status
bridge --profile analysis analysis pause
bridge --profile analysis analysis step '{"ticks":5}'
bridge --profile analysis analysis resume
bridge --profile analysis rpc info '{}'
```

Every `snapshot create` call captures the current world and returns metadata for the new snapshot. To retrieve an earlier snapshot, run `snapshot list` and use a retained entry's `snapshotId`, `size`, and `sha256` with `snapshot download`. The download reads the ZIP stored under that ID, checks its size and SHA-256, then renames the verified file into place. A failed download preserves an existing destination file.

Use `bridge --profile source rpc snapshot.read '{"snapshotId":"SNAPSHOT_ID","offset":0,"length":65536}'` to read a byte range of a retained snapshot directly. The result includes base64 data, the offset, the total size, and the end-of-file flag.

## Prepare an analysis instance

The Harness can extract the downloaded archive into its analysis run directory using its own tools. Use `bridge init-analysis RUN_DIR OWNER_UUID CERT KEY MANIFEST` to generate the analysis Mod config and a token file for that run directory. Supply absolute paths to the server TLS certificate, private key, and snapshot manifest. The command requires new config and token paths and prints both generated paths as JSON. Create an analysis CLI profile with the printed `tokenFile` and the address and certificate that the analysis server will use. Start Java with the analysis run directory as the working directory and use the analysis RPCs once the Mod has loaded the snapshot.
