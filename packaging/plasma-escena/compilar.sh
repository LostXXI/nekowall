#!/bin/sh
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
# Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
# Compila el módulo C++ del fondo de Plasma «WLSelector · Escena» y arma el paquete en <destino> (por defecto
# build/org.wlselector.escena). Necesita g++ y las cabeceras de Qt 6 (Quick, Qml y DBus), las mismas que la ventana.
set -eu
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
OUT=${1:-"$DIR/../../build/org.wlselector.escena"}
MOC=""
for m in "$(pkg-config --variable=libexecdir Qt6Core 2>/dev/null)/moc" /usr/lib/qt6/libexec/moc /usr/lib64/qt6/libexec/moc \
         /usr/lib/x86_64-linux-gnu/qt6/libexec/moc "$(command -v moc-qt6 2>/dev/null || true)"; do
    [ -x "$m" ] && { MOC=$m; break; }
done
[ -n "$MOC" ] || { echo "falta moc de Qt 6 (paquete de desarrollo de Qt 6)" >&2; exit 1; }
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
"$MOC" $(pkg-config --cflags-only-I Qt6Qml Qt6Quick Qt6DBus) "$DIR/escena.cpp" -o "$TMP/escena.moc"
rm -rf "$OUT"
mkdir -p "$OUT"
cp -r "$DIR/paquete/." "$OUT/"
g++ -std=c++17 -O2 -fPIC -shared -I"$TMP" "$DIR/escena.cpp" -o "$OUT/contents/ui/escena/libwlselectorescena.so" \
    $(pkg-config --cflags --libs Qt6Quick Qt6Qml Qt6DBus)
echo "$OUT"
