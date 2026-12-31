#!/bin/bash
# Loads binder, which Android needs and Fly's kernel leaves out. Built once per kernel.
set -euo pipefail
grep -qw binder /proc/filesystems && exit 0
release=$(uname -r); version=${release%%-*}; suffix=${release#"$version"}
id=$(md5sum < /proc/version | cut -c1-12)
module=/data/binder/$release-$id.ko
if [ ! -s "$module" ]; then
  echo "building binder for $release"
  work=/data/kernel; rm -rf "$work"; mkdir -p "$work/binder" /data/binder
  curl -fsSL "https://cdn.kernel.org/pub/linux/kernel/v${version%%.*}.x/linux-$version.tar.xz" | tar xJ -C "$work"
  src=$work/linux-$version
  zcat /proc/config.gz > "$src/.config"
  sed -i "s/^CONFIG_LOCALVERSION=.*/CONFIG_LOCALVERSION=\"$suffix\"/" "$src/.config"
  make -C "$src" -s olddefconfig
  make -C "$src" -s -j"$(nproc)" modules_prepare
  cp "$src"/drivers/android/{binder_alloc.h,binder_internal.h,binder_trace.h,dbitmap.h} "$work/binder/"
  (cd "$work/binder" && python3 /lab/shim.py "$src/drivers/android/")
  make -C "$src" M="$work/binder" KBUILD_MODPOST_WARN=1 modules > "$work/build.log" 2>&1 || { grep -E 'error' "$work/build.log"; exit 1; }
  cp "$work/binder/binder_linux.ko" "$module"; rm -rf "$work"
fi
# Forced: it carries no checksums of the kernel's own functions, which Fly doesn't publish.
insmod -f "$module"
grep -w binder /proc/filesystems
