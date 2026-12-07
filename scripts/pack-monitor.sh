#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(CDPATH="" cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT_DIR"

OUT_DIR=""
RUN_TEST=0
PACK_ALL=0
TARGETS=()

usage() {
  cat <<'EOF'
Usage: ./scripts/pack-monitor.sh [options] <monitor-dir>...
       ./scripts/pack-monitor.sh --all [options]

Validate and package Event Monitor event directories into importable .zip packages.

Options:
  --all                 Package every subdirectory containing manifest.json under monitors/
  --out <dir>           Output directory for generated .zip files (default: monitors/dist)
  --test                Dry-run each entry script with sample stdin JSON and verify protocol output
  -h, --help            Show this help message

Examples:
  ./scripts/pack-monitor.sh monitors/ppflight-lift-s3
  ./scripts/pack-monitor.sh --test examples/hello-monitor --out build/monitors
  ./scripts/pack-monitor.sh --all
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --all)
      PACK_ALL=1
      shift
      ;;
    --out)
      OUT_DIR="${2:-}"
      shift 2
      ;;
    --test)
      RUN_TEST=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    -*)
      echo "error: unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
    *)
      TARGETS+=("$1")
      shift
      ;;
  esac
done

if [[ "$PACK_ALL" -eq 1 ]]; then
  if [[ -d "${ROOT_DIR}/monitors" ]]; then
    while IFS= read -r manifest; do
      TARGETS+=("$(dirname "$manifest")")
    done < <(find "${ROOT_DIR}/monitors" -mindepth 2 -maxdepth 2 -name manifest.json | sort)
  fi
fi

if [[ "${#TARGETS[@]}" -eq 0 ]]; then
  echo "error: no monitor directory specified (pass a path or --all)" >&2
  usage >&2
  exit 1
fi

if [[ -z "$OUT_DIR" ]]; then
  OUT_DIR="${ROOT_DIR}/monitors/dist"
fi

if ! command -v python3 >/dev/null 2>&1; then
  echo "error: python3 is required" >&2
  exit 1
fi

python3 - "$OUT_DIR" "$RUN_TEST" "${TARGETS[@]}" <<'PY'
import json
import os
import re
import stat
import subprocess
import sys
import zipfile
from datetime import datetime, timezone
from pathlib import Path

out_dir = Path(sys.argv[1]).resolve()
run_test = sys.argv[2] == "1"
targets = [Path(p).resolve() for p in sys.argv[3:]]

SKIP_NAMES = {".DS_Store", ".git", "__pycache__", "node_modules", "dist"}
SKIP_SUFFIXES = {".pyc", ".pyo", ".zip"}


def fail(msg: str):
    print(f"error: {msg}", file=sys.stderr)
    sys.exit(1)


def safe_slug(name: str) -> str:
    slug = re.sub(r"[^a-zA-Z0-9._\-\u4e00-\u9fff]+", "-", name).strip("-")
    return slug or "monitor"


def validate_and_pack(src_dir: Path):
    if not src_dir.is_dir():
        fail(f"monitor directory does not exist: {src_dir}")

    manifest_path = src_dir / "manifest.json"
    if not manifest_path.is_file():
        fail(f"{src_dir.name}: missing manifest.json")

    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except Exception as e:
        fail(f"{src_dir.name}: invalid manifest.json: {e}")

    entry = str(manifest.get("entry") or "").strip()
    if not entry:
        fail(f"{src_dir.name}: manifest.json missing 'entry'")

    runtime = str(manifest.get("runtime") or "shell").strip()
    if runtime not in ("shell", "executable"):
        fail(f"{src_dir.name}: manifest.json 'runtime' must be 'shell' or 'executable', got {runtime!r}")

    entry_path = (src_dir / entry).resolve()
    try:
        entry_path.relative_to(src_dir)
    except ValueError:
        fail(f"{src_dir.name}: entry path escapes package directory: {entry}")

    if not entry_path.is_file():
        fail(f"{src_dir.name}: entry file not found: {entry}")

    entry_bytes = entry_path.read_bytes()
    if len(entry_bytes) == 0:
        fail(f"{src_dir.name}: entry file is empty: {entry}")

    if runtime == "executable" and not entry_bytes.startswith(b"#!") and not os.access(entry_path, os.X_OK):
        print(f"warn: {src_dir.name}/{entry} has runtime='executable' without a shebang (#!)", file=sys.stderr)

    sched = manifest.get("default_schedule")
    if sched is not None:
        kind = sched.get("kind")
        if kind not in ("interval", "once"):
            fail(f"{src_dir.name}: invalid default_schedule.kind: {kind!r}")
        if kind == "interval" and int(sched.get("every_seconds") or 0) < 1:
            fail(f"{src_dir.name}: default_schedule.every_seconds must be >= 1")

    if run_test:
        print(f"==> Testing {src_dir.name} ({runtime}: {entry})")
        sample_in = json.dumps({
            "event_id": "pack-test",
            "run_id": "pack-test-1",
            "now": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "previous_state": {},
            "config": {},
        })
        cmd = [str(entry_path)] if runtime == "executable" else ["/bin/sh", str(entry_path)]
        if runtime == "executable":
            os.chmod(entry_path, entry_path.stat().st_mode | stat.S_IXUSR)
        timeout = int(manifest.get("timeout_seconds") or 30)
        proc = subprocess.run(
            cmd,
            input=sample_in,
            text=True,
            capture_output=True,
            cwd=str(src_dir),
            timeout=max(timeout, 5),
        )
        if proc.returncode != 0:
            fail(f"{src_dir.name}: test exited with code {proc.returncode}: {proc.stderr.strip()}")
        try:
            out = json.loads(proc.stdout.strip())
        except Exception as e:
            fail(f"{src_dir.name}: stdout is not valid JSON ({e}): {proc.stdout[:200]!r}")
        if out.get("status") not in ("matched", "not_matched", "error"):
            fail(f"{src_dir.name}: invalid status in output: {out.get('status')!r}")
        print(f"    status={out['status']} summary={out.get('summary', '')!r}")

    out_dir.mkdir(parents=True, exist_ok=True)
    pkg_root = safe_slug(src_dir.name)
    version = str(manifest.get("version") or "").strip()
    zip_name = f"{pkg_root}-{version}.zip" if version else f"{pkg_root}.zip"
    zip_path = out_dir / zip_name

    file_count = 0
    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for root, dirs, files in os.walk(src_dir):
            dirs[:] = sorted(d for d in dirs if d not in SKIP_NAMES)
            for fname in sorted(files):
                if fname in SKIP_NAMES or Path(fname).suffix.lower() in SKIP_SUFFIXES:
                    continue
                full = Path(root) / fname
                if full.is_symlink():
                    continue
                rel = full.relative_to(src_dir)
                arcname = f"{pkg_root}/{rel.as_posix()}"
                zi = zipfile.ZipInfo(arcname)
                st = full.stat()
                zi.date_time = datetime.fromtimestamp(st.st_mtime).timetuple()[:6]
                mode = stat.S_IMODE(st.st_mode)
                if full.resolve() == entry_path:
                    mode |= 0o755
                zi.external_attr = (stat.S_IFREG | mode) << 16
                zf.writestr(zi, full.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)
                file_count += 1

    size_kb = zip_path.stat().st_size / 1024
    print(f"✓ Packed {src_dir.name} ({file_count} files) -> {zip_path} ({size_kb:.1f} KB)")


for target in targets:
    validate_and_pack(target)
PY
