"""Export the client jars listed in AutoModpack's manifest to stdout."""

import hashlib
import json
from pathlib import Path, PurePosixPath
import sys
import zipfile


def main():
    manifest = json.loads(Path("automodpack/host-modpack/automodpack-content.json").read_bytes())
    if (manifest["mcVersion"], manifest["loader"], manifest["loaderVersion"]) != (
        "1.21.1", "neoforge", "21.1.267"
    ):
        raise ValueError("Unexpected Minecraft/NeoForge version; update the launcher first")

    paths = {}
    for record in manifest["list"]:
        path = PurePosixPath(record["file"].lstrip("/"))
        if len(path.parts) != 2 or path.parts[0] != "mods" or path.suffix != ".jar" or any(
            c in path.name for c in "\\:"
        ):
            raise ValueError(f"Unexpected client entry: {path}")
        candidates = [Path(path), Path("automodpack/host-modpack/main") / path]
        paths[path.as_posix()] = next(
            f for f in candidates if f.is_file() and hashlib.sha1(f.read_bytes()).hexdigest() == record["sha1"]
        )

    (bootstrap,) = Path("mods").glob("automodpack-*.jar")
    paths[bootstrap.as_posix()] = bootstrap
    with zipfile.ZipFile(sys.stdout.buffer, "w", zipfile.ZIP_STORED) as archive:
        for name, source in paths.items():
            archive.write(source, name)
    print(f"{len(paths)} mods exported", file=sys.stderr)


if __name__ == "__main__":
    main()
