#!/usr/bin/env bash
# Zero-dependency Debian 2.0 (.deb) binary package builder using Python 3 stdlib.
# Works identically on Linux and macOS without dpkg-deb or fakeroot.
#
# Usage:
#   scripts/build-deb.sh <version> <deb-arch: amd64|arm64> <stage-dir> <output-deb>
set -euo pipefail

version=${1:?usage: scripts/build-deb.sh <version> <amd64|arm64> <stage-dir> <output-deb>}
deb_arch=${2:?missing deb architecture (amd64 or arm64)}
stage_dir=${3:?missing stage directory}
out_deb=${4:?missing output .deb path}

case "$deb_arch" in
    amd64|arm64) ;;
    x86_64) deb_arch=amd64 ;;
    aarch64) deb_arch=arm64 ;;
    *) echo "unsupported Debian architecture: $deb_arch" >&2; exit 64 ;;
esac

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$(dirname "$out_deb")"

python3 - "$version" "$deb_arch" "$stage_dir" "$out_deb" "$repo_root" <<'PY'
import gzip
import hashlib
import io
import math
import os
import sys
import tarfile

version, deb_arch, stage_dir, out_deb, repo_root = sys.argv[1:6]
mtime = int(os.environ.get("SOURCE_DATE_EPOCH", "0"))

# Debian policy 5.6.12: prerelease hyphen (-alpha.1) becomes tilde (~alpha.1)
# so dpkg --compare-versions sorts 1.2.0~alpha.1 before 1.2.0.
deb_version = version.replace("-", "~", 1)

cli_bin = os.path.join(stage_dir, "nju-connect")
if not os.path.isfile(cli_bin):
    raise SystemExit(f"missing CLI binary in stage directory: {cli_bin}")

desktop_bin = os.path.join(stage_dir, "nju-connect-desktop")

def resolve_asset(name: str, fallback_rel: str) -> str:
    staged = os.path.join(stage_dir, name)
    if os.path.isfile(staged):
        return staged
    fallback = os.path.join(repo_root, fallback_rel)
    if os.path.isfile(fallback):
        return fallback
    raise SystemExit(f"missing asset {name} (checked {staged} and {fallback})")

desktop_entry = resolve_asset("nju-connect.desktop", "packaging/linux/nju-connect.desktop")
svg_icon = resolve_asset("nju-connect.svg", "packaging/linux/nju-connect.svg")
systemd_unit = resolve_asset("nju-connect.service", "packaging/linux/nju-connect.service")

entries = []  # (deb_rel_path_without_leading_slash, host_src_or_bytes, mode)

def add_file(rel_path: str, src, mode: int):
    entries.append((rel_path.lstrip("/"), src, mode))

add_file("usr/bin/nju-connect", cli_bin, 0o755)
if os.path.isfile(desktop_bin):
    add_file("usr/bin/nju-connect-desktop", desktop_bin, 0o755)

add_file("usr/share/applications/nju-connect.desktop", desktop_entry, 0o644)
add_file("usr/share/icons/hicolor/scalable/apps/nju-connect.svg", svg_icon, 0o644)
add_file("usr/lib/systemd/user/nju-connect.service", systemd_unit, 0o644)

for doc_name in ("README.md", "README.en.md", "LICENSE", "THIRD_PARTY_NOTICES"):
    src = os.path.join(stage_dir, doc_name)
    if not os.path.isfile(src):
        src = os.path.join(repo_root, doc_name)
    if os.path.isfile(src):
        add_file(f"usr/share/doc/nju-connect/{doc_name}", src, 0o644)

copyright_text = (
    "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\n"
    "Upstream-Name: nju-connect\n"
    "Source: https://github.com/soundadam/nju-connect\n\n"
    "Files: *\n"
    "Copyright: soundadam and contributors\n"
    "License: AGPL-3.0-or-later\n"
    " See /usr/share/doc/nju-connect/LICENSE and THIRD_PARTY_NOTICES.\n"
).encode("utf-8")
add_file("usr/share/doc/nju-connect/copyright", copyright_text, 0o644)

licenses_dir = os.path.join(stage_dir, "third_party_licenses")
if os.path.isdir(licenses_dir):
    for fname in sorted(os.listdir(licenses_dir)):
        fpath = os.path.join(licenses_dir, fname)
        if os.path.isfile(fpath):
            add_file(f"usr/share/doc/nju-connect/third_party_licenses/{fname}", fpath, 0o644)

# Build data.tar.gz with explicit root-owned parent directories and md5sums
data_raw = io.BytesIO()
created_dirs = set()
md5_lines = []
total_bytes = 0

def add_tar_dir(tf: tarfile.TarFile, rel_dir: str):
    if rel_dir in created_dirs:
        return
    ti = tarfile.TarInfo(name=rel_dir)
    ti.type = tarfile.DIRTYPE
    ti.mode = 0o755
    ti.uid = 0
    ti.gid = 0
    ti.uname = "root"
    ti.gname = "root"
    ti.mtime = mtime
    tf.addfile(ti)
    created_dirs.add(rel_dir)

with tarfile.open(fileobj=data_raw, mode="w", format=tarfile.GNU_FORMAT) as tf:
    add_tar_dir(tf, "./")
    for rel_path, src, mode in entries:
        parts = rel_path.split("/")
        cur = "."
        for part in parts[:-1]:
            cur = f"{cur}/{part}"
            add_tar_dir(tf, cur + "/")

        if isinstance(src, (bytes, bytearray)):
            payload = bytes(src)
        else:
            with open(src, "rb") as f:
                payload = f.read()

        total_bytes += len(payload)
        md5_hex = hashlib.md5(payload).hexdigest()
        md5_lines.append(f"{md5_hex}  {rel_path}\n")

        ti = tarfile.TarInfo(name=f"./{rel_path}")
        ti.type = tarfile.REGTYPE
        ti.mode = mode
        ti.size = len(payload)
        ti.uid = 0
        ti.gid = 0
        ti.uname = "root"
        ti.gname = "root"
        ti.mtime = mtime
        tf.addfile(ti, io.BytesIO(payload))

def gzip_deterministic(raw_bytes: bytes) -> bytes:
    buf = io.BytesIO()
    with gzip.GzipFile(filename="", mode="wb", fileobj=buf, compresslevel=9, mtime=mtime) as gz:
        gz.write(raw_bytes)
    return buf.getvalue()

data_tar_gz = gzip_deterministic(data_raw.getvalue())

installed_kib = max(1, math.ceil(total_bytes / 1024))
control_text = (
    f"Package: nju-connect\n"
    f"Version: {deb_version}\n"
    f"Section: net\n"
    f"Priority: optional\n"
    f"Architecture: {deb_arch}\n"
    f"Installed-Size: {installed_kib}\n"
    f"Maintainer: soundadam <hello@soundadam.com>\n"
    f"Homepage: https://soundadam.com/projects/nju-connect/\n"
    f"Recommends: ca-certificates\n"
    f"Suggests: xdg-utils\n"
    f"Description: Nanjing University campus VPN client with local SOCKS5 proxy\n"
    f" Native campus VPN client for Nanjing University supporting EasyConnect\n"
    f" and aTrust gateways without modifying system routes, DNS, or firewall rules.\n"
    f" Includes the nju-connect CLI, systemd user service, and desktop control panel.\n"
).encode("utf-8")
md5sums_text = "".join(md5_lines).encode("utf-8")

control_raw = io.BytesIO()
with tarfile.open(fileobj=control_raw, mode="w", format=tarfile.GNU_FORMAT) as tf:
    created_dirs.clear()
    add_tar_dir(tf, "./")
    for cname, cbytes in (("./control", control_text), ("./md5sums", md5sums_text)):
        ti = tarfile.TarInfo(name=cname)
        ti.type = tarfile.REGTYPE
        ti.mode = 0o644
        ti.size = len(cbytes)
        ti.uid = 0
        ti.gid = 0
        ti.uname = "root"
        ti.gname = "root"
        ti.mtime = mtime
        tf.addfile(ti, io.BytesIO(cbytes))

control_tar_gz = gzip_deterministic(control_raw.getvalue())

def ar_member(name: str, payload: bytes) -> bytes:
    if len(name) > 16:
        raise ValueError(f"ar member name too long: {name}")
    header = (
        f"{name:<16}"
        f"{mtime:<12d}"
        f"{0:<6d}"
        f"{0:<6d}"
        f"{'100644':<8}"
        f"{len(payload):<10d}"
        "`\n"
    ).encode("ascii")
    if len(header) != 60:
        raise AssertionError(f"invalid ar header size: {len(header)}")
    pad = b"\n" if (len(payload) % 2 == 1) else b""
    return header + payload + pad

with open(out_deb, "wb") as out:
    out.write(b"!<arch>\n")
    out.write(ar_member("debian-binary", b"2.0\n"))
    out.write(ar_member("control.tar.gz", control_tar_gz))
    out.write(ar_member("data.tar.gz", data_tar_gz))
PY
