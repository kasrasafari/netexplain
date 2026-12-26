"""Scan only publishable files, index blobs and committed Git history."""
import os
from pathlib import Path
import stat
import subprocess
import tempfile


def git(*args):
    return subprocess.check_output(["git", *args])


def records(*args):
    return [os.fsdecode(item) for item in git(*args, "-z").split(b"\0") if item]


def allowed(name):
    path = Path(name)
    if path.is_absolute() or ".." in path.parts or path.parts[0] in {
        ".local", "review_package", ".git", "__pycache__"
    }:
        raise SystemExit("FAIL: unsafe publication path")
    if path.name.startswith(".env") or path.suffix.lower() in {
        ".zip", ".key", ".pem", ".pfx", ".p12", ".exe", ".log", ".pyc"
    }:
        raise SystemExit("FAIL: private or generated publication candidate")
    return path


def scan(label, files, modern):
    if not files:
        print(f"NOT APPLICABLE: {label} has no entries", flush=True)
        return
    with tempfile.TemporaryDirectory(dir=".local/tmp") as tmp:
        for name, blob in files.items():
            src = allowed(name)
            if blob is None:
                if src.resolve() != Path.cwd() / src or not stat.S_ISREG(src.lstat().st_mode):
                    raise SystemExit("FAIL: non-regular working file")
                data = src.read_bytes()
            else:
                data = git("cat-file", "blob", blob)
            if data.startswith((b"MZ", b"\x7fELF", b"PK\x03\x04")):
                raise SystemExit("FAIL: unexpected binary in publication candidates")
            dest = Path(tmp) / src
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(data)
        args = ["dir", tmp] if modern else ["detect", "--no-git", "--source", tmp]
        subprocess.run(["gitleaks", *args, "--redact", "--no-banner"], check=True)
        print(f"PASS: {label} ({len(files)} files)", flush=True)


def main():
    if Path(git("rev-parse", "--show-toplevel").decode().strip()) != Path.cwd():
        raise SystemExit("FAIL: run at Git checkout root")
    if records("ls-files", "--cached", "--ignored", "--exclude-standard"):
        raise SystemExit("FAIL: index contains ignored files")
    modern = subprocess.run(["gitleaks", "dir", "--help"], stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL).returncode == 0
    work = dict.fromkeys(records("ls-files", "--cached", "--others", "--exclude-standard"))
    staged = {}
    for entry in records("ls-files", "--stage"):
        meta, name = entry.split("\t", 1)
        mode, digest, stage = meta.split()
        if mode not in {"100644", "100755"} or stage != "0":
            raise SystemExit("FAIL: index contains a link, submodule or conflict")
        staged[name] = digest
    scan("publication candidates", work, modern)
    scan("index", staged, modern)
    if int(git("rev-list", "--all", "--count")) == 0:
        print("NOT APPLICABLE: no committed history")
        return
    if git("rev-parse", "--is-shallow-repository").strip() != b"false":
        raise SystemExit("BLOCKED: full Git history required")
    args = ["git", "."] if modern else ["detect", "--source", "."]
    subprocess.run(["gitleaks", *args, "--log-opts=--all", "--redact", "--no-banner"], check=True)
    print("PASS: all available Git history")


if __name__ == "__main__":
    main()
