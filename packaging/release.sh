#!/bin/sh
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
# Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
# packaging/release.sh — prepara los archivos de una versión para GitHub Releases, en dist/:
#
#   wlselector-<versión>-linux-x86_64.tar.gz           precompilada: bin/ + plasma/ + install.sh (instala sin compilar)
#   wlselector-<versión>-portable-linux-x86_64.tar.gz  portable: se usa desde su carpeta; todo se guarda en datos/
#                                                       (en KDE, el fondo de escenas de plasma/ se copia al usarlo)
#   SHA256SUMS                                          sumas para comprobar las descargas
#
#   packaging/release.sh              compila, pasa las pruebas y empaqueta
#   packaging/release.sh --borrador   permite cambios sin commit (la versión sale «0.1.0+hash.modificado»)
#   packaging/release.sh --sin-pruebas
#
# Compílalo en Debian 13 (Qt 6.8, glibc 2.41): lo compilado ahí funciona con ese Qt o uno más nuevo (Void, Arch,
# Fedora…). Compilado en un sistema con Qt 6.11, no arrancaría en Debian 13. Necesita lo mismo que compilar con
# install.sh (./install.sh --deps-only).

set -eu

DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$DIR"

V='\033[1;32m'; A='\033[1;33m'; R='\033[1;31m'; N='\033[0m'
[ -t 1 ] || { V=''; A=''; R=''; N=''; }
paso()  { printf "${V}==>${N} %s\n" "$*"; }
aviso() { printf "${A}aviso:${N} %s\n" "$*"; }
error() { printf "${R}error:${N} %s\n" "$*" >&2; exit 1; }

BORRADOR=0
PRUEBAS=1
for a in "$@"; do
    case "$a" in
        --borrador|--draft) BORRADOR=1 ;;
        --sin-pruebas|--no-tests) PRUEBAS=0 ;;
        -h|--help) sed -n '4,17p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) error "opción desconocida: $a (prueba --help)" ;;
    esac
done

VERSION=$(tr -d ' \n' < VERSION)
[ -n "$VERSION" ] || error "el archivo VERSION está vacío."
ARQ=$(uname -m)
[ "$ARQ" = x86_64 ] || aviso "compilando para $ARQ: los nombres de los archivos lo dirán."

# shellcheck disable=SC1091
DISTRO=$(. /etc/os-release 2>/dev/null && echo "${ID:-}:${VERSION_ID:-}")
[ "$DISTRO" = debian:13 ] || aviso "no es Debian 13 ($DISTRO): lo compilado solo funcionará con un Qt igual o más nuevo que el de aquí."

# Sin cambios a medias: lo publicado tiene que ser exactamente un commit (y, si es la etiqueta, la versión sale limpia).
if [ -d .git ] && command -v git >/dev/null 2>&1; then
    if [ -n "$(git status --porcelain)" ] && [ "$BORRADOR" = 0 ]; then
        error "hay cambios sin commit. Haz commit (o usa --borrador para una prueba)."
    fi
    git describe --tags --exact-match >/dev/null 2>&1 || aviso "este commit no tiene la etiqueta v$VERSION: la versión dirá también el commit."
fi

# ── Compilar (como install.sh: todo lo de Go se queda en build/) ────────────
export GOPATH="$DIR/build/go" GOMODCACHE="$DIR/build/go/mod" GOCACHE="$DIR/build/go/cache" GOFLAGS="-modcacherw" GOTOOLCHAIN=local
GOCONF="${XDG_CONFIG_HOME:-$HOME/.config}"
[ -d "$GOCONF/go" ] || GOCONF="$DIR/build/go/config"
go() { XDG_CONFIG_HOME="$GOCONF" command go "$@"; }
command -v go >/dev/null 2>&1 || error "falta Go (./install.sh --deps-only lo instala)."
PIDE=$(sed -n 's/^go \([0-9][0-9.]*\).*/\1/p' go.mod)
TIENE=$(go env GOVERSION 2>/dev/null | sed 's/^go//')
if [ -n "$PIDE" ] && [ -n "$TIENE" ] && [ "$(printf '%s\n%s\n' "$PIDE" "$TIENE" | sort -V | head -n 1)" != "$PIDE" ]; then
    export GOTOOLCHAIN="go$PIDE"
    paso "Tu Go es el $TIENE y WLSelector necesita el $PIDE: Go lo descargará en build/."
fi

if [ "$PRUEBAS" = 1 ]; then
    paso "Pruebas…"
    go vet ./...
    go test ./... >/dev/null || { go test ./... 2>&1 | grep -v '^ok\|no test files' | tail -40; error "fallan las pruebas."; }
fi

SALIDA="$DIR/build/release"
rm -rf "$SALIDA"
mkdir -p "$SALIDA"
paso "Compilando WLSelector $VERSION…"
go build -trimpath -ldflags "-s -w" -o "$SALIDA/wlselector" ./cmd/wlselector
go build -trimpath -ldflags "-s -w" -o "$SALIDA/wlselector-gui" ./cmd/wlselector-gui
# El fondo de escenas en vivo de KDE (módulo C++ para Qt): compilado aquí, sirve con este Qt o uno más nuevo.
paso "Compilando el fondo de escenas en vivo para KDE…"
packaging/plasma-escena/compilar.sh "$SALIDA/org.wlselector.escena" >/dev/null \
    || error "no se pudo compilar el fondo de escenas para KDE (hacen falta g++ y las cabeceras de Qt 6: Quick, Qml y DBus)."
ESCENA_SO="$SALIDA/org.wlselector.escena/contents/ui/escena/libwlselectorescena.so"

# La versión que dicen los programas (wlselector-gui --version no abre la ventana: sale antes).
DICE=$("$SALIDA/wlselector" --version | sed 's/^WLSelector //')
[ "$("$SALIDA/wlselector-gui" --version | sed 's/^WLSelector //')" = "$DICE" ] || error "wlselector y wlselector-gui dicen versiones distintas."
if [ "$DICE" != "$VERSION" ] && [ "$BORRADOR" = 0 ]; then
    error "los programas dicen «$DICE» y VERSION dice «$VERSION»: publica desde la etiqueta v$VERSION sin cambios."
fi
NOMBRE_VERSION=$(echo "$DICE" | tr '+' '-')

# Lo que necesitan de la máquina donde se usan: glibc y Qt (la versión más alta que piden sus símbolos).
GLIBC=$(objdump -T "$SALIDA/wlselector-gui" "$SALIDA/wlselector" 2>/dev/null | grep -o 'GLIBC_[0-9.]*' | sort -Vu | tail -n 1 | sed 's/GLIBC_//')
QT=$(objdump -T "$SALIDA/wlselector-gui" "$ESCENA_SO" 2>/dev/null | grep -o 'Qt_6\.[0-9]*' | sort -Vu | tail -n 1 | sed 's/Qt_//')

# ── Empaquetar ──────────────────────────────────────────────────────────────
DIST="$DIR/dist"
mkdir -p "$DIST"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
# Archivos reproducibles: mismo dueño, orden y fecha (la del commit) en cada compilación.
FECHA=$( { [ -d .git ] && git log -1 --format=@%ct 2>/dev/null; } || echo "@$(stat -c %Y VERSION)")
empaquetar() { # empaquetar CARPETA ARCHIVO
    tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="$FECHA" -C "$TMP" -cf - "$1" | gzip -9n > "$DIST/$2"
}
requisitos="Requisitos: Linux $ARQ con glibc ${GLIBC:-?} o más nueva y Qt ${QT:-6} o más nuevo (Debian 13, Void, Arch, Fedora 41…)."

# 1. Precompilada: bin/ + install.sh (que la detecta y no compila).
P="wlselector-$NOMBRE_VERSION-linux-$ARQ"
mkdir -p "$TMP/$P/bin" "$TMP/$P/packaging" "$TMP/$P/docs" "$TMP/$P/plasma"
cp "$SALIDA/wlselector" "$SALIDA/wlselector-gui" "$TMP/$P/bin/"
cp -r "$SALIDA/org.wlselector.escena" "$TMP/$P/plasma/"
cp install.sh desinstalar.sh README.md LICENSE VERSION "$TMP/$P/"
cp packaging/wlselector.desktop "$TMP/$P/packaging/"
cp docs/DETALLES.md "$TMP/$P/docs/"
cat > "$TMP/$P/LEEME.txt" <<EOF
WLSelector $DICE — versión precompilada

Instalar:     ./install.sh            (instala las dependencias que falten y copia WLSelector a ~/.local/bin;
                                       no compila nada)
Desinstalar:  wlselector-desinstalar  (o ./desinstalar.sh desde esta carpeta)

$requisitos
Más información en README.md y docs/DETALLES.md.
EOF
chmod 755 "$TMP/$P/install.sh" "$TMP/$P/desinstalar.sh" "$TMP/$P/bin/"*
empaquetar "$P" "$P.tar.gz"

# 2. Portable: los programas junto al archivo «portable»; los datos, en datos/ dentro de la carpeta.
Q="wlselector-$NOMBRE_VERSION-portable-linux-$ARQ"
mkdir -p "$TMP/$Q/packaging" "$TMP/$Q/plasma"
cp "$SALIDA/wlselector" "$SALIDA/wlselector-gui" install.sh desinstalar.sh LICENSE "$TMP/$Q/"
cp -r "$SALIDA/org.wlselector.escena" "$TMP/$Q/plasma/"
cp packaging/wlselector.desktop "$TMP/$Q/packaging/"
cat > "$TMP/$Q/portable" <<EOF
Este archivo marca la versión portable: WLSelector guarda la biblioteca, los ajustes y las cachés en datos/ (aquí
dentro) y los fondos que descarga en fondos/. Si lo borras, WLSelector usará las carpetas de tu usuario.
EOF
cat > "$TMP/$Q/LEEME.txt" <<EOF
WLSelector $DICE — versión portable

Abrir:        ./wlselector-gui      (desde esta carpeta, o con doble clic)
Dependencias: ./install.sh          (solo instala las que falten: Qt, ffmpeg, mpv… según tu escritorio;
                                     WLSelector no se instala, se usa desde aquí)
Quitar:       ./desinstalar.sh      (devuelve el fondo del escritorio, quita el arranque y los atajos y borra
                                     datos/; después borra la carpeta)

Todo se queda dentro de esta carpeta: datos/ (biblioteca, ajustes, cachés) y fondos/ (descargas). Si la
mueves a otro sitio o a otro disco, WLSelector la sigue: los fondos de dentro se encuentran solos.

Modo prueba: al principio, los fondos que pongas son solo para esta sesión. No se añade nada al arranque y, al
iniciar la próxima sesión (o al cerrar WLSelector eligiendo «Quitar el fondo»), el escritorio queda como estaba,
aunque el pendrive ya no esté. Otros programas de fondos (Waywallen, swww…) no se desactivan.
Para que los fondos se queden: Ajustes → Versión portable → «Mantener el fondo al iniciar sesión». Entonces el
arranque y el atajo Meta+Alt+W apuntan a esta carpeta: si la mueves, ábrelo una vez desde el sitio nuevo.

¿No abre con doble clic? En una terminal, dentro de esta carpeta: ./wlselector-gui
Tutorial paso a paso (formato del pendrive, «permiso denegado», expulsarlo…):
https://github.com/LostXXI/wlselector/blob/main/docs/PORTABLE-USB.md

$requisitos
EOF
chmod 755 "$TMP/$Q/install.sh" "$TMP/$Q/desinstalar.sh" "$TMP/$Q/wlselector" "$TMP/$Q/wlselector-gui"
empaquetar "$Q" "$Q.tar.gz"

(cd "$DIST" && sha256sum "$P.tar.gz" "$Q.tar.gz" > SHA256SUMS)

echo
paso "Listo en $DIST:"
(cd "$DIST" && ls -l --block-size=K "$P.tar.gz" "$Q.tar.gz" SHA256SUMS | awk '{print "   " $5 "  " $9}')
echo "   $requisitos"
echo
echo "Para publicarlo (desde la carpeta del código, con la etiqueta en GitHub):"
echo "   git tag -a v$VERSION -m \"WLSelector $VERSION\" && git push origin v$VERSION"
NOTAS="packaging/notas/v$VERSION.md"
[ -f "$NOTAS" ] || { aviso "faltan las notas de la versión: escríbelas en $NOTAS"; NOTAS="<notas.md>"; }
echo "   gh release create v$VERSION dist/$P.tar.gz dist/$Q.tar.gz dist/SHA256SUMS --title \"WLSelector $VERSION\" --notes-file $NOTAS"
