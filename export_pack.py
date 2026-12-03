"""Export the server's mods (a snapshot for the launcher bundle) to stdout.

Правило проекта: AutoModpack в клиентском bundle быть не должно — ни его
bootstrap-JAR, ни моды из его manifest. Клиент получает ровно тот набор,
что лежит в mods на сервере; любые другие источники запрещены.

Запускать в ~/mc/data на сервере: python3 export_pack.py > bundle.new.zip
"""

import json
from pathlib import Path
import sys
import zipfile

MANIFEST = Path(".neoforge-manifest.json")
NEOFORGE_VERSION = "21.1.268"


def main():
    forge = json.loads(MANIFEST.read_bytes())["forgeVersion"]
    if forge != NEOFORGE_VERSION:
        raise ValueError(f"Server NeoForge is {forge}; update the launcher first")

    paths = {}
    for source in sorted(Path("mods").glob("*.jar")):
        if "automodpack" in source.name.lower():
            raise ValueError(f"AutoModpack jar в mods не ожидается: {source}")
        paths[source.name] = source
    if not paths:
        raise ValueError("в ./mods нет JAR — снимок пустой, отменено")

    with zipfile.ZipFile(sys.stdout.buffer, "w", zipfile.ZIP_STORED) as archive:
        for name, source in paths.items():
            archive.write(source, f"mods/{name}")
    print(f"{len(paths)} mods exported", file=sys.stderr)


if __name__ == "__main__":
    main()
