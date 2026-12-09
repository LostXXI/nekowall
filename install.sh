#!/bin/sh
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
# Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
# install.sh — instala las dependencias de WLSelector en Void Linux / neko-void (xbps), en Arch / Artix
# (pacman; solo con compositores wlroots) o en Debian 13 (apt; solo con KDE Plasma) y, si quieres,
# compila e instala el programa para tu usuario. En la versión precompilada (con bin/wlselector) no compila:
# instala solo lo necesario para ejecutarlo.
#
#   ./install.sh                 detecta el escritorio y pregunta en cada paso
#   ./install.sh --kde | --mate | --xfce | --lxqt | --x11 | --niri | --wlroots  fuerza el escritorio
#                                (wlroots = Wayfire, sway, labwc, Hyprland, river…; x11 = i3, Openbox, IceWM, JWM, bspwm…)
#   ./install.sh --deps-only     solo instala las dependencias
#   ./install.sh --uninstall     desinstala WLSelector y los paquetes que instaló este script (los que ya tenías, no);
#                                es lo mismo que ./desinstalar.sh o, una vez instalado, wlselector-desinstalar
#   ./install.sh --yes  (-y)     responde «sí» a todo (sin preguntas)
#   ./install.sh --dry-run       muestra lo que haría, sin instalar ni cambiar nada
#   ./install.sh --help  (-h)    muestra esta ayuda
#
# No lo ejecutes como root: compila con tu usuario y solo usa sudo/doas para instalar paquetes.

set -eu

DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
# Versión precompilada (packaging/release.sh): trae los programas en bin/ y no el código.
PRECOMPILADO=0
[ -x "$DIR/bin/wlselector" ] && [ -x "$DIR/bin/wlselector-gui" ] && [ ! -f "$DIR/go.mod" ] && PRECOMPILADO=1
# Versión portable: los programas junto a este script y el archivo «portable». Aquí solo se instalan las dependencias
# (la portable no se instala: se usa desde su carpeta).
PORTABLE=0
[ -x "$DIR/wlselector" ] && [ -f "$DIR/portable" ] && [ ! -f "$DIR/go.mod" ] && PRECOMPILADO=1 PORTABLE=1

# ── Paquetes ────────────────────────────────────────────────────────────────
COMUNES="git go gcc qt6-base-devel qt6-declarative-devel qt6-svg xdg-utils ffmpeg6 glib yt-dlp"
KDE="qt6-wayland layer-shell-qt kf6-qqc2-desktop-style qt6-multimedia libkf6screen mpv"   # mpv: los sonidos de las escenas
command -v pkg-config >/dev/null 2>&1 || COMUNES="$COMUNES pkg-config"     # o pkgconf, que hace lo mismo
MATE="mpv xwinwrap xprop xdotool xrandr wmctrl qt6-multimedia"
X11="$MATE"      # XFCE, LXQt y gestores de ventanas de X11
NIRI="mpvpaper awww layer-shell-qt qt6-wayland qt6-multimedia"
WLR="mpvpaper swaybg wlr-randr lswt layer-shell-qt qt6-wayland qt6-multimedia"
# Arch / Artix (pacman). mpvpaper y lswt están en AUR: se instalan con yay o paru si los hay.
ARCH_COMUNES="git base-devel go qt6-base qt6-declarative qt6-svg xdg-utils ffmpeg glib2 yt-dlp"
ARCH_WLR="swaybg wlr-randr layer-shell-qt qt6-wayland qt6-multimedia"
ARCH_AUR="mpvpaper lswt"
# Debian 13 «trixie» (apt; por ahora solo KDE Plasma). Su Go es el 1.24: al compilar, Go descarga la versión que hace falta.
DEB_COMUNES="git golang-go build-essential pkgconf qt6-base-dev qt6-declarative-dev qt6-svg-plugins qml6-module-qtquick
    qml6-module-qtquick-controls qml6-module-qtquick-templates qml6-module-qtquick-layouts qml6-module-qtquick-window
    qml6-module-qtquick-dialogs qml6-module-qtquick-effects qml6-module-qtqml-workerscript qml6-module-qtcore xdg-utils
    ffmpeg libglib2.0-bin yt-dlp"
DEB_KDE="qt6-wayland qml6-module-org-kde-layershell qml6-module-org-kde-desktop qml6-module-qtmultimedia libkscreen-bin mpv"
# Opcional: colores del sistema según el fondo (en KDE basta matugen).
COLORES="matugen adw-gtk3 papirus-icon-theme"
ARCH_COLORES="matugen adw-gtk-theme papirus-icon-theme"
# Debian no tiene matugen: se descarga el binario oficial (comprobando su suma) a ~/.local/bin.
MATUGEN_VERSION=4.2.0
MATUGEN_SHA256=a2e3b50e49ed6439999ba3c252ed04fabd98ee4e9d12e5e5dff2e66370569751
# Fondos de vídeo en KDE: el plugin «Smart Video Wallpaper Reborn» (no está en los repositorios). Versión y suma fijas;
# probado con Plasma 6.3 (Debian 13) y 6.8.
PLUGIN_VIDEO=luisbocanegra.smart.video.wallpaper.reborn
PLUGIN_VERSION=2.17.0
PLUGIN_SHA256=25c13564016b495bc20949df0b798e7afd897945b7956a739a9c926b6f9cb9c0

# ── Opciones ────────────────────────────────────────────────────────────────
ESCRITORIO=""
SOLO_DEPS=0
SI=0
SIMULAR=0
QUITAR=0
for a in "$@"; do
    case "$a" in
        --kde) ESCRITORIO=kde ;;
        --mate) ESCRITORIO=mate ;;
        --xfce|--lxqt|--x11|--i3|--openbox|--icewm|--jwm|--bspwm|--fluxbox) ESCRITORIO=x11 ;;
        --niri) ESCRITORIO=niri ;;
        --wlroots|--wayfire|--sway|--labwc|--hyprland|--river) ESCRITORIO=wlroots ;;
        # (los nombres en español siguen funcionando, por compatibilidad)
        --deps-only|--solo-dependencias) SOLO_DEPS=1 ;;
        --yes|-y|--si|--sí) SI=1 ;;
        --dry-run|--simular) SIMULAR=1 ;;
        --uninstall|--desinstalar) QUITAR=1 ;;
        -h|--help|--ayuda) sed -n '4,18p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) echo "Opción desconocida: $a (prueba --help)" >&2; exit 1 ;;
    esac
done

# Desinstalar es cosa de desinstalar.sh (sirve también para la versión precompilada y la portable).
if [ "$QUITAR" = 1 ]; then
    [ -f "$DIR/desinstalar.sh" ] || { echo "error: falta desinstalar.sh junto a install.sh" >&2; exit 1; }
    set --
    [ "$SI" = 0 ] || set -- "$@" --yes
    [ "$SIMULAR" = 0 ] || set -- "$@" --dry-run
    exec sh "$DIR/desinstalar.sh" "$@"
fi

# ── Utilidades ──────────────────────────────────────────────────────────────
if [ -t 1 ]; then V='\033[1;32m'; A='\033[1;33m'; R='\033[1;31m'; N='\033[0m'; else V=''; A=''; R=''; N=''; fi
paso()  { printf "${V}==>${N} %s\n" "$*"; }
aviso() { printf "${A}aviso:${N} %s\n" "$*"; }
error() { printf "${R}error:${N} %s\n" "$*" >&2; exit 1; }

# Ejecuta un comando, o solo lo muestra con --dry-run.
hacer() {
    if [ "$SIMULAR" = 1 ]; then printf '   [simulado] %s\n' "$*"; else "$@"; fi
}

preguntar() { # preguntar "¿Texto?" → 0 = sí
    [ "$SI" = 1 ] && return 0
    [ "$SIMULAR" = 1 ] && { printf '%s [S/n] (simulado: sí)\n' "$1"; return 0; }
    printf '%s [S/n] ' "$1"
    read -r r || r=n
    case "$r" in ""|s|S|si|sí|Si|Sí|y|Y) return 0 ;; *) return 1 ;; esac
}

preguntar_no() { # como preguntar, pero por defecto NO (también con --yes)
    [ "$SI" = 1 ] && return 1
    [ "$SIMULAR" = 1 ] && { printf '%s [s/N] (simulado: no)\n' "$1"; return 1; }
    printf '%s [s/N] ' "$1"
    read -r r || r=n
    case "$r" in s|S|si|sí|Si|Sí|y|Y) return 0 ;; *) return 1 ;; esac
}

bajar() { # bajar URL → a la salida estándar
    if command -v curl >/dev/null 2>&1; then curl -fsSL "$1"
    elif command -v wget >/dev/null 2>&1; then wget -qO- "$1"
    else return 1; fi
}

# matugen para Debian, que no lo tiene: el binario oficial, comprobando su suma, en ~/.local/bin. Queda apuntado para
# que --uninstall lo quite.
instalar_matugen() {
    [ "$SIMULAR" = 1 ] && { echo "   [simulado] descargar matugen $MATUGEN_VERSION en ~/.local/bin"; return 0; }
    TM=$(mktemp -d)
    if bajar "https://github.com/InioX/matugen/releases/download/v$MATUGEN_VERSION/matugen-$MATUGEN_VERSION-x86_64.tar.gz" > "$TM/m.tar.gz" \
       && echo "$MATUGEN_SHA256  $TM/m.tar.gz" | sha256sum -c --quiet - >/dev/null 2>&1 \
       && tar -xzf "$TM/m.tar.gz" -C "$TM" matugen && mkdir -p "$HOME/.local/bin" \
       && install -m755 "$TM/matugen" "$HOME/.local/bin/matugen"; then
        mkdir -p "$(dirname "$REGISTRO")" && echo "$HOME/.local/bin/matugen" > "$(dirname "$REGISTRO")/matugen"
        rm -rf "$TM"
        paso "matugen $MATUGEN_VERSION instalado en ~/.local/bin."
    else
        rm -rf "$TM"
        return 1
    fi
}

# El plugin de vídeo de KDE, para tu usuario (~/.local/share/plasma/wallpapers), comprobando su suma. Queda apuntado para
# que --uninstall lo quite.
instalar_plugin_video() {
    [ "$SIMULAR" = 1 ] && { echo "   [simulado] descargar Smart Video Wallpaper Reborn $PLUGIN_VERSION e instalarlo para tu usuario"; return 0; }
    TP=$(mktemp -d)
    DESTINO="${XDG_DATA_HOME:-$HOME/.local/share}/plasma/wallpapers/$PLUGIN_VIDEO"
    if bajar "https://github.com/luisbocanegra/plasma-smart-video-wallpaper-reborn/releases/download/v$PLUGIN_VERSION/plasma-smart-video-wallpaper-reborn-v$PLUGIN_VERSION.tar.gz" > "$TP/p.tar.gz" \
       && echo "$PLUGIN_SHA256  $TP/p.tar.gz" | sha256sum -c --quiet - >/dev/null 2>&1 \
       && mkdir "$TP/plugin" && tar -xzf "$TP/p.tar.gz" -C "$TP/plugin" \
       && grep -q "\"$PLUGIN_VIDEO\"" "$TP/plugin/metadata.json"; then
        if command -v kpackagetool6 >/dev/null 2>&1; then
            kpackagetool6 -t Plasma/Wallpaper -i "$TP/plugin" >/dev/null 2>&1
        else
            mkdir -p "$(dirname "$DESTINO")" && cp -r "$TP/plugin" "$DESTINO"
        fi
    fi
    rm -rf "$TP"
    [ -f "$DESTINO/metadata.json" ] || return 1
    mkdir -p "$(dirname "$REGISTRO")" && echo "$DESTINO" > "$(dirname "$REGISTRO")/plugin-video"
    paso "Plugin de vídeo (Smart Video Wallpaper Reborn $PLUGIN_VERSION) instalado para tu usuario."
}

# ── Comprobaciones ──────────────────────────────────────────────────────────
[ "$(id -u)" = 0 ] && error "no lo ejecutes como root: usa tu usuario (el script pedirá sudo/doas cuando haga falta)."
if command -v xbps-install >/dev/null 2>&1; then
    GESTOR=xbps
elif command -v pacman >/dev/null 2>&1; then
    GESTOR=pacman
elif command -v apt-get >/dev/null 2>&1 && command -v dpkg-query >/dev/null 2>&1; then
    GESTOR=apt
    # shellcheck disable=SC1091
    DISTRO=$(. /etc/os-release 2>/dev/null && echo "${ID:-}:${VERSION_ID:-}")
    case "$DISTRO" in
        debian:1[3-9]*|debian:[2-9][0-9]*|debian:) ;;          # 13 o posterior (sin número: testing / sid)
        debian:*) error "hace falta Debian 13 o posterior: tu Debian trae un Qt demasiado antiguo para WLSelector." ;;
        *) aviso "WLSelector está probado en Debian 13; en ${DISTRO%%:*} algunos paquetes pueden llamarse distinto." ;;
    esac
else
    error "este script es para Void Linux (xbps), Arch/Artix (pacman) o Debian 13 (apt). En otro sistema instala a mano lo de docs/DETALLES.md."
fi

# doas si está configurado (lo usa neko-void), si no sudo.
if command -v doas >/dev/null 2>&1 && [ -e /etc/doas.conf ]; then
    ROOT=doas
elif command -v sudo >/dev/null 2>&1; then
    ROOT=sudo
elif command -v doas >/dev/null 2>&1; then
    ROOT=doas
else
    [ "$GESTOR" != apt ] || error "no encontré sudo. Instálalo y date permiso (como root: su -c 'apt-get install sudo && adduser $(id -un) sudo'), cierra sesión y vuelve a entrar."
    error "no encontré sudo ni doas para instalar paquetes."
fi
# En Debian, si al instalarlo se puso contraseña de root, el usuario no está en el grupo sudo.
if [ "$GESTOR" = apt ] && [ "$ROOT" = sudo ] && ! id -nG | tr ' ' '\n' | grep -qx sudo; then
    aviso "tu usuario no está en el grupo «sudo»: si sudo no te deja, ejecuta  su -c 'adduser $(id -un) sudo'  y vuelve a entrar."
fi

# ── Registro de paquetes ────────────────────────────────────────────────────
# Se apuntan los paquetes que aparecen por culpa de este script (con sus dependencias), para que --uninstall quite esos y
# solo esos: los que ya estaban antes no se tocan nunca.
REGISTRO="${XDG_DATA_HOME:-$HOME/.local/share}/wlselector/instalador/paquetes"
# WLSelector se llamaba NekoWall: si hay una instalación suya, se muda en el paso 3 (al instalar). Hasta entonces, el
# registro sigue en su carpeta, para que se mude con ella (y si no se instala, NekoWall sigue como estaba).
if [ ! -d "${XDG_DATA_HOME:-$HOME/.local/share}/wlselector" ] && [ -d "${XDG_DATA_HOME:-$HOME/.local/share}/nekowall" ]; then
    REGISTRO="${XDG_DATA_HOME:-$HOME/.local/share}/nekowall/instalador/paquetes"
fi
ANTES=""
instalados() {
    case "$GESTOR" in
        pacman) pacman -Qq ;;
        apt) dpkg-query -W -f='${db:Status-Abbrev} ${Package}\n' | awk '$1 == "ii" { print $2 }' ;;
        *) xbps-query -l | awk '{print $2}' | sed 's/-[^-]*$//' ;;
    esac | LC_ALL=C sort -u
}
apuntar() { # añade al registro lo instalado desde que se llamó a empezar_registro
    [ -n "$ANTES" ] && [ -f "$ANTES" ] || return 0
    mkdir -p "$(dirname "$REGISTRO")"
    NUEVOS=$(instalados | LC_ALL=C comm -13 "$ANTES" -)
    [ -z "$NUEVOS" ] || { { cat "$REGISTRO" 2>/dev/null || true; printf '%s\n' "$NUEVOS"; } | LC_ALL=C sort -u > "$REGISTRO.tmp" && mv "$REGISTRO.tmp" "$REGISTRO"; }
    rm -f "$ANTES"; ANTES=""
}
empezar_registro() {
    [ "$SIMULAR" = 1 ] && return 0
    ANTES=$(mktemp); instalados > "$ANTES"
    trap apuntar EXIT          # también si falla a medias
    trap 'exit 130' INT TERM
}

# Marca de los gestores de fondos que WLSelector desactiva en wayfire.ini (desinstalar.sh la quita).
MARCA="# wlselector (desactivado: otro gestor de fondos): "


if [ -z "$ESCRITORIO" ]; then
    case "$(printf '%s' "${XDG_CURRENT_DESKTOP:-}" | tr '[:upper:]' '[:lower:]')" in
        *kde*) ESCRITORIO=kde ;;
        *mate*) ESCRITORIO=mate ;;
        *niri*) ESCRITORIO=niri ;;
        *wayfire*|*sway*|*labwc*|*hyprland*|*river*|*wlroots*) ESCRITORIO=wlroots ;;
        *xfce*|*lxqt*) [ -n "${WAYLAND_DISPLAY:-}" ] || ESCRITORIO=x11 ;;
    esac
fi
# Si XDG_CURRENT_DESKTOP no lo dice (vacío, o p. ej. «LXQt» puesto para pcmanfm-qt), el compositor en marcha.
if [ -z "$ESCRITORIO" ]; then
    for c in wayfire sway labwc Hyprland river dwl; do
        pgrep -x "$c" >/dev/null 2>&1 && { ESCRITORIO=wlroots; break; }
    done
    [ -z "$ESCRITORIO" ] && pgrep -x niri >/dev/null 2>&1 && ESCRITORIO=niri
    for c in i3 openbox icewm jwm bspwm fluxbox herbstluftwm awesome dwm qtile xmonad spectrwm; do
        if [ -z "$ESCRITORIO" ] && [ -n "${DISPLAY:-}" ] && pgrep -x "$c" >/dev/null 2>&1; then ESCRITORIO=x11; fi
    done
fi
if [ -z "$ESCRITORIO" ]; then
    aviso "no reconozco tu escritorio (XDG_CURRENT_DESKTOP=${XDG_CURRENT_DESKTOP:-vacío})."
    echo "WLSelector funciona en KDE Plasma, MATE, XFCE, LXQt, gestores de ventanas de X11 (i3, Openbox, IceWM, JWM…), niri y"
    echo "compositores wlroots (Wayfire, sway, labwc…). Elige con --kde, --mate, --xfce, --lxqt, --x11, --niri o --wlroots."
    exit 1
fi

case "$ESCRITORIO" in
    kde) NOMBRE="KDE Plasma"; PAQUETES="$COMUNES $KDE" ;;
    mate) NOMBRE="MATE"; PAQUETES="$COMUNES $MATE" ;;
    x11) NOMBRE="X11 (${XDG_CURRENT_DESKTOP:-gestor de ventanas})"; PAQUETES="$COMUNES $X11" ;;
    niri) NOMBRE="niri"; PAQUETES="$COMUNES $NIRI" ;;
    wlroots) NOMBRE="wlroots (${XDG_CURRENT_DESKTOP:-Wayfire/sway/labwc…})"; PAQUETES="$COMUNES $WLR" ;;
esac
if [ "$GESTOR" = pacman ]; then
    [ "$ESCRITORIO" = wlroots ] || error "en Arch/Artix, por ahora WLSelector solo se instala con compositores wlroots (Wayfire, sway, labwc…)."
    PAQUETES="$ARCH_COMUNES $ARCH_WLR"
elif [ "$GESTOR" = apt ]; then
    [ "$ESCRITORIO" = kde ] || error "en Debian, por ahora WLSelector solo se instala con KDE Plasma."
    PAQUETES="$DEB_COMUNES $DEB_KDE"
fi

# Precompilado: sin lo de compilar (Go, gcc, git, pkg-config); las bibliotecas de Qt, sin sus cabeceras.
if [ "$PRECOMPILADO" = 1 ]; then
    case "$GESTOR" in
        xbps) PAQUETES=$(echo $PAQUETES | sed 's/\bqt6-base-devel\b/qt6-base/; s/\bqt6-declarative-devel\b/qt6-declarative/') ;;
        apt) PAQUETES=$(echo $PAQUETES | sed 's/\bqt6-base-dev\b/libqt6widgets6 libqt6network6 qt6-qpa-plugins/; s/\bqt6-declarative-dev\b/libqt6quickcontrols2-6/') ;;
    esac
    PAQUETES=$(for p in $PAQUETES; do case "$p" in git|go|golang-go|gcc|base-devel|build-essential|pkg-config|pkgconf) ;; *) echo "$p" ;; esac; done | tr '\n' ' ')
fi

paso "Escritorio: $NOMBRE · paquetes con: $GESTOR · permisos con: $ROOT$( [ "$PRECOMPILADO" = 1 ] && echo ' · versión precompilada')$( [ "$SIMULAR" = 1 ] && echo ' · MODO SIMULACIÓN')"

empezar_registro

# ── 1. Dependencias (Arch / Artix) ──────────────────────────────────────────
if [ "$GESTOR" = pacman ]; then
    FALTAN=""
    for p in $PAQUETES; do
        pacman -Qq "$p" >/dev/null 2>&1 || pacman -Qqg "$p" >/dev/null 2>&1 || FALTAN="$FALTAN $p"
    done
    if [ -z "$FALTAN" ]; then
        paso "Todas las dependencias de los repositorios ya están instaladas."
    else
        paso "Faltan:$FALTAN"
        preguntar "¿Instalarlas ahora con $ROOT pacman?" || error "sin estas dependencias WLSelector no se puede compilar ni usar."
        # shellcheck disable=SC2086
        hacer $ROOT pacman -S --needed $( [ "$SI" = 1 ] && echo --noconfirm ) $FALTAN \
            || error "no se pudieron instalar (en Artix, algunos paquetes vienen de los repos de Arch: instala artix-archlinux-support)."
    fi
    FALTAN_AUR=""
    for p in $ARCH_AUR; do pacman -Qq "$p" >/dev/null 2>&1 || FALTAN_AUR="$FALTAN_AUR $p"; done
    if [ -n "$FALTAN_AUR" ]; then
        AUR=""
        command -v paru >/dev/null 2>&1 && AUR=paru
        command -v yay >/dev/null 2>&1 && AUR=yay
        if [ -n "$AUR" ]; then
            if preguntar "Faltan$FALTAN_AUR (de AUR: vídeos de fondo y su pausa). ¿Instalarlos con $AUR?"; then
                # shellcheck disable=SC2086
                hacer $AUR -S --needed $( [ "$SI" = 1 ] && echo --noconfirm ) $FALTAN_AUR || aviso "no se pudieron instalar$FALTAN_AUR"
            fi
        else
            aviso "faltan$FALTAN_AUR, que están en AUR (mpvpaper = vídeos de fondo; lswt = pausarlos)."
            echo "      Instálalos con tu ayudante de AUR (yay -S$FALTAN_AUR) o a mano con makepkg. Sin ellos,"
            echo "      WLSelector funciona igual con imágenes."
        fi
    fi
fi

# Tema de iconos: sin ninguno (solo hicolor), los iconos del escritorio de WLSelector saldrían vacíos.
if [ "$ESCRITORIO" = wlroots ] || [ "$ESCRITORIO" = niri ] || [ "$ESCRITORIO" = x11 ]; then
    TEMAS=$(for d in /usr/share/icons/* "$HOME/.local/share/icons"/* "$HOME/.icons"/*; do
                [ -f "$d/index.theme" ] && [ -d "$d/scalable" -o -d "$d/48x48" -o -d "$d/32x32" ] && basename "$d"
            done 2>/dev/null | grep -vx 'hicolor\|default\|locolor' | head -1)
    if [ -z "$TEMAS" ]; then
        aviso "no hay ningún tema de iconos instalado: se instalará Adwaita (para los iconos de archivos y carpetas)."
        if [ "$GESTOR" = pacman ]; then
            hacer $ROOT pacman -S --needed $( [ "$SI" = 1 ] && echo --noconfirm ) adwaita-icon-theme || aviso "no se pudo instalar adwaita-icon-theme"
        else
            hacer $ROOT xbps-install -Sy adwaita-icon-theme || aviso "no se pudo instalar adwaita-icon-theme"
        fi
    fi
fi

# ── 1. Dependencias (Debian) ────────────────────────────────────────────────
if [ "$GESTOR" = apt ]; then
    FALTAN=""
    for p in $PAQUETES; do
        dpkg-query -W -f='${db:Status-Abbrev}' "$p" 2>/dev/null | grep -q '^ii' || FALTAN="$FALTAN $p"
    done
    if [ -z "$FALTAN" ]; then
        paso "Todas las dependencias ya están instaladas."
    else
        paso "Faltan:$FALTAN"
        preguntar "¿Instalarlas ahora con $ROOT apt-get?" || error "sin estas dependencias WLSelector no se puede compilar ni usar."
        # «apt-get update» solo descarga la lista de paquetes al día: no actualiza nada del sistema.
        hacer $ROOT apt-get update || aviso "no se pudo actualizar la lista de paquetes: lo intento con la que hay."
        # shellcheck disable=SC2086
        hacer $ROOT apt-get install $( [ "$SI" = 1 ] && echo -y ) $FALTAN \
            || error "no se pudieron instalar las dependencias (mira el mensaje de apt arriba)."
    fi
fi

# ── 1. Dependencias (Void) ──────────────────────────────────────────────────
FALTAN=""
[ "$GESTOR" = xbps ] && {
for p in $PAQUETES; do
    xbps-query "$p" >/dev/null 2>&1 || FALTAN="$FALTAN $p"
done
if [ -z "$FALTAN" ]; then
    paso "Todas las dependencias ya están instaladas."
else
    paso "Faltan:$FALTAN"
    preguntar "¿Instalarlas ahora con $ROOT xbps-install?" || error "sin estas dependencias WLSelector no se puede compilar ni usar."
    # shellcheck disable=SC2086
    if ! hacer $ROOT xbps-install -Sy $FALTAN; then
        # Causa típica en Void: el sistema no está al día y los repos ya traen otras versiones
        # («broken, unresolvable shlib …»). Lo único que se actualiza aquí es el propio xbps (no toca el
        # núcleo ni los drivers). Actualizar TODO el sistema NUNCA lo hace este script, ni con --yes:
        # puede instalar un núcleo nuevo y recompilar drivers DKMS (NVIDIA, Wi-Fi…); si uno falla, el
        # equipo puede no arrancar. Eso lo decide y lo hace el usuario.
        if xbps-install -nu 2>/dev/null | grep -q "^xbps-[0-9]"; then
            paso "Hay una versión nueva de xbps: actualizo solo xbps (no toca el núcleo ni los drivers) y reintento."
            hacer $ROOT xbps-install -Suy xbps || true
            # shellcheck disable=SC2086
            hacer $ROOT xbps-install -Sy $FALTAN && OK_XBPS=1
        fi
        if [ "${OK_XBPS:-0}" != 1 ]; then
            PENDIENTES=$(xbps-install -nu 2>/dev/null | wc -l)
            [ "$PENDIENTES" -gt 0 ] || error "no se pudieron instalar las dependencias (mira el mensaje de xbps arriba)."
            echo
            aviso "tu sistema tiene $PENDIENTES actualizaciones pendientes y Void no deja instalar paquetes nuevos"
            echo "      hasta ponerlo al día (por eso salen errores como «unresolvable shlib»)."
            echo "      Este instalador NO actualiza el sistema por ti, porque eso puede cambiar el núcleo y"
            echo "      recompilar drivers, y es mejor que lo hagas tú con calma:"
            NUCLEO=$(xbps-install -nu 2>/dev/null | awk '{print $1}' | grep -E '^linux[0-9.]*-[0-9]' | tr '\n' ' ')
            DKMS=$(xbps-query -l 2>/dev/null | awk '{print $2}' | grep -E -- '-dkms-[0-9]' | tr '\n' ' ')
            [ -n "$NUCLEO" ] && echo "        · Incluye un NÚCLEO NUEVO: $NUCLEO"
            [ -n "$DKMS" ] && echo "        · Tienes drivers DKMS que se recompilarán para él: $DKMS" \
                           && echo "          Si alguno falla al compilar, NO reinicies: arréglalo antes (o arranca luego el núcleo"\
                           && echo "          anterior desde GRUB → «Advanced options for Void»)."
            echo
            echo "      1. Actualiza:   $ROOT xbps-install -Su   (lee bien lo que muestra antes de aceptar)"
            echo "      2. Reinicia y comprueba que todo arranca bien."
            echo "      3. Vuelve a ejecutar:   ./install.sh"
            exit 1
        fi
    fi
fi
}

# Colores del sistema según el fondo (opcional; después se activa en Ajustes).
[ "$GESTOR" = pacman ] && COLORES="$ARCH_COLORES"
[ "$ESCRITORIO" = kde ] && COLORES=matugen
[ "$GESTOR" = apt ] && COLORES=""                 # (matugen, más abajo)
FALTAN=""
for p in $COLORES; do
    if [ "$GESTOR" = pacman ]; then pacman -Qq "$p"; else xbps-query "$p"; fi >/dev/null 2>&1 || FALTAN="$FALTAN $p"
done
if [ -n "$FALTAN" ] && preguntar_no "¿Instalar también lo que hace falta para que los colores del sistema sigan al fondo? (opcional:$FALTAN)"; then
    # shellcheck disable=SC2086
    if [ "$GESTOR" = pacman ]; then hacer $ROOT pacman -S --needed $FALTAN; else hacer $ROOT xbps-install -Sy $FALTAN; fi \
        || aviso "no se pudieron instalar$FALTAN (WLSelector funciona igual sin ellos)."
fi
if [ "$GESTOR" = apt ] && ! command -v matugen >/dev/null 2>&1 && [ ! -x "$HOME/.local/bin/matugen" ]; then
    if [ "$(uname -m)" != x86_64 ]; then
        aviso "los colores del sistema según el fondo necesitan matugen, que no está en Debian y solo tiene binario para x86_64."
    elif preguntar_no "¿Descargar matugen $MATUGEN_VERSION (github.com/InioX/matugen) para que los colores del sistema sigan al fondo? (opcional)"; then
        instalar_matugen || aviso "no se pudo descargar o comprobar matugen: no se ha instalado (WLSelector funciona igual sin él)."
    fi
fi

# Steam (opcional): SteamCMD, el descargador oficial de Valve con el que WLSelector baja fondos del Workshop de Wallpaper
# Engine, es un programa de 32 bits. WLSelector lo descarga solo al iniciar sesión; aquí van solo sus librerías.
tiene_32bit() {
    for f in /lib/ld-linux.so.2 /usr/lib32/ld-linux.so.2 /lib32/ld-linux.so.2 /usr/lib/ld-linux.so.2; do [ -e "$f" ] && return 0; done
    return 1
}
if [ "$(uname -m)" = x86_64 ] && ! tiene_32bit \
   && preguntar_no "¿Instalar las librerías de 32 bits que necesita SteamCMD para descargar fondos del Workshop de Steam? (opcional)"; then
    case "$GESTOR" in
        xbps)   # están en el repositorio multilib de Void: primero se añade el repositorio y luego se instalan
            { hacer $ROOT xbps-install -Sy void-repo-multilib && hacer $ROOT xbps-install -Sy glibc-32bit libgcc-32bit; } \
                || aviso "no se pudieron instalar: los fondos de Steam no se podrán descargar (lo demás funciona igual)." ;;
        apt)
            hacer $ROOT apt-get install $( [ "$SI" = 1 ] && echo -y ) lib32gcc-s1 \
                || aviso "no se pudo instalar lib32gcc-s1: los fondos de Steam no se podrán descargar (lo demás funciona igual)." ;;
        pacman)
            if grep -q '^\[multilib\]' /etc/pacman.conf 2>/dev/null; then
                hacer $ROOT pacman -S --needed $( [ "$SI" = 1 ] && echo --noconfirm ) lib32-gcc-libs \
                    || aviso "no se pudo instalar lib32-gcc-libs: los fondos de Steam no se podrán descargar."
            else
                aviso "lib32-gcc-libs está en el repositorio multilib, que no tienes activado. Actívalo en /etc/pacman.conf"
                echo "      (quita el # de las líneas [multilib] e Include) e instálalo con: sudo pacman -Sy lib32-gcc-libs"
            fi ;;
    esac
fi

apuntar

# El yt-dlp de Debian se queda en la versión con la que salió, y YouTube cambia a menudo.
if [ "$GESTOR" = apt ] && command -v yt-dlp >/dev/null 2>&1; then
    YTDLP=$(yt-dlp --version 2>/dev/null || true)
    if [ "${YTDLP%%.*}" -lt "$(date +%Y)" ] 2>/dev/null; then
        aviso "tu yt-dlp ($YTDLP) es antiguo: si falla al descargar vídeos de YouTube, instala el de trixie-backports."
    fi
fi

if [ "$ESCRITORIO" = kde ] && [ ! -d "/usr/share/plasma/wallpapers/$PLUGIN_VIDEO" ] \
   && [ ! -d "${XDG_DATA_HOME:-$HOME/.local/share}/plasma/wallpapers/$PLUGIN_VIDEO" ]; then
    if preguntar "¿Instalar para tu usuario el plugin «Smart Video Wallpaper Reborn»? (KDE lo necesita para fondos de VÍDEO y no está en los repositorios)"; then
        instalar_plugin_video || aviso "no se pudo descargar o comprobar el plugin de vídeo: no se ha instalado."
    fi
    if [ "$SIMULAR" != 1 ] && [ ! -d "${XDG_DATA_HOME:-$HOME/.local/share}/plasma/wallpapers/$PLUGIN_VIDEO" ]; then
        echo "      Para instalarlo a mano: clic derecho en el escritorio → Configurar escritorio y fondo → Obtener nuevos"
        echo "      complementos… → búscalo. Sin él, WLSelector funciona igual con imágenes."
    fi
fi

# Que las escenas reaccionen a la música: el sonido del sistema se lee con pw-record (PipeWire) o parec (PulseAudio).
if ! command -v pw-record >/dev/null 2>&1 && ! command -v parec >/dev/null 2>&1; then
    aviso "no encuentro pw-record (PipeWire) ni parec (PulseAudio): las escenas no reaccionarán a la música (lo demás sí funciona)."
fi
[ "$PORTABLE" = 1 ] && { paso "Listo: abre WLSelector con  $DIR/wlselector-gui  (todo se guarda en $DIR/datos)."; exit 0; }
[ "$SOLO_DEPS" = 1 ] && { paso "Listo (solo dependencias)."; exit 0; }

# ── 2. Compilar ─────────────────────────────────────────────────────────────
if [ "$PRECOMPILADO" = 1 ]; then
    PROGRAMAS="$DIR/bin"
    paso "Versión precompilada: no hace falta compilar."
else
PROGRAMAS="$DIR/build"
[ -f "$DIR/go.mod" ] || error "ejecuta el script desde la carpeta del código de WLSelector (o desde la versión precompilada)."
preguntar "¿Compilar WLSelector ahora? (unos minutos la primera vez)" || { paso "Listo. Para compilar más tarde, mira el README."; exit 0; }

cd "$DIR"
# Todo lo que descarga y genera Go se queda en build/, no en tu carpeta personal (GOPATH: ahí guarda lo que comprueba en
# sum.golang.org).
export GOPATH="$DIR/build/go" GOMODCACHE="$DIR/build/go/mod" GOCACHE="$DIR/build/go/cache" GOFLAGS="-modcacherw" GOTOOLCHAIN=local
# Go también apunta contadores de uso en ~/.config/go (telemetría local: no se envían). Si nunca has usado Go (no existe esa
# carpeta), van a build/; si ya la tienes, se respeta, porque ahí está tu configuración de Go.
GOCONF="${XDG_CONFIG_HOME:-$HOME/.config}"
[ -d "$GOCONF/go" ] || GOCONF="$DIR/build/go/config"
go() { XDG_CONFIG_HOME="$GOCONF" command go "$@"; }
# Si tu Go es más antiguo que el que pide go.mod (Debian 13 trae el 1.24), Go descarga la última versión de esa serie
# (comprobada con sum.golang.org) y también la guarda en build/. Tu Go no se toca.
PIDE=$(sed -n 's/^go \([0-9][0-9.]*\).*/\1/p' go.mod)
TIENE=$(go env GOVERSION 2>/dev/null | sed 's/^go//')
if [ -n "$PIDE" ] && [ -n "$TIENE" ] && [ "$(printf '%s\n%s\n' "$PIDE" "$TIENE" | sort -V | head -n 1)" != "$PIDE" ]; then
    SERIE=$(echo "$PIDE" | cut -d. -f1,2)
    ULTIMA=$(bajar https://proxy.golang.org/golang.org/toolchain/@v/list 2>/dev/null \
             | sed -n "s/^v0\.0\.1-\(go$SERIE\.[0-9]*\)\.$(go env GOHOSTOS)-$(go env GOHOSTARCH)\$/\1/p" | sort -V | tail -n 1)
    export GOTOOLCHAIN="${ULTIMA:-auto}"
    paso "Tu Go es el $TIENE y WLSelector necesita el $PIDE: Go descargará ${ULTIMA:-esa versión} en build/ (solo para compilar)."
fi
paso "Compilando el núcleo…"
hacer go build -trimpath -ldflags "-s -w" -o build/wlselector ./cmd/wlselector
paso "Compilando la interfaz…"
hacer go build -trimpath -ldflags "-s -w" -o build/wlselector-gui ./cmd/wlselector-gui
fi

# ── 3. Instalar para tu usuario ─────────────────────────────────────────────
preguntar "¿Instalar WLSelector en ~/.local/bin y añadirlo al menú?" || { paso "Compilado en $DIR (sin instalar)."; exit 0; }

BIN="$HOME/.local/bin"
APPS="$HOME/.local/share/applications"

# ── Mudanza desde NekoWall (el nombre de antes) ─────────────────────────────
# Si NekoWall está instalado: se apagan sus iconos del escritorio y se quitan sus arranques y atajos (con su propio
# programa, que sabe dónde los puso), se cierran sus programas, se borran y se mudan sus carpetas: se mueven, no se
# copian (instantáneo aunque SteamCMD ocupe gigas), y la sesión de Steam sigue abierta. La carpeta de fondos
# (nekowallpapers) no se toca. Al final, `wlselector _mudanza` vuelve a poner el fondo de cada pantalla.
CONF="${XDG_CONFIG_HOME:-$HOME/.config}"
DATOS="${XDG_DATA_HOME:-$HOME/.local/share}"
CACHE="${XDG_CACHE_HOME:-$HOME/.cache}"
MUDANZA=0
ICONOS_VIEJOS=""
# mudar_carpeta VIEJA NUEVA: la mueve; si NUEVA ya existe, mueve lo que le falte (lo que tengan las dos se queda).
mudar_carpeta() {
    [ -d "$1" ] || return 0
    if [ ! -e "$2" ]; then hacer mv -T "$1" "$2"; return 0; fi
    for x in "$1"/* "$1"/.[!.]*; do
        [ -e "$x" ] || continue
        [ -e "$2/${x##*/}" ] || hacer mv -T "$x" "$2/${x##*/}"
    done
    [ "$SIMULAR" = 1 ] || rmdir "$1" 2>/dev/null || true
}
if [ -x "$BIN/nekowall" ] || [ -d "$CONF/nekowall" ] || [ -d "$DATOS/nekowall" ]; then
    MUDANZA=1
    paso "WLSelector se llamaba NekoWall: paso lo tuyo al nombre nuevo (ajustes, biblioteca, fondos y sesión de Steam se conservan)…"
    if [ -x "$BIN/nekowall" ]; then
        for e in x11 wlr mate; do
            if [ "$("$BIN/nekowall" $e-desktop-icons status 2>/dev/null)" = on ]; then
                ICONOS_VIEJOS="$ICONOS_VIEJOS $e"
                hacer "$BIN/nekowall" $e-desktop-icons off --gui "$BIN/nekowall-gui" || true
            fi
        done
        # XFCE, LXQt, i3, Openbox, sway, labwc… (las versiones que no conocen la orden no los ponían: no hay nada que quitar)
        if "$BIN/nekowall" help 2>&1 | grep -q 'x11-shortcut'; then
            hacer "$BIN/nekowall" x11-shortcut --remove || true
        fi
    fi
    # Sus programas instalados (vídeos de fondo, escenas, la ventana; una portable de NekoWall en marcha no se toca). Los
    # patrones empiezan por el programa: no alcanzan a un editor o una terminal que tenga «nekowall» en su orden.
    DE_BIN=$(printf '%s' "$BIN" | sed 's/[][\.*^$+?(){}|]/\\&/g')
    hacer pkill -f "^($DE_BIN/)?nekowall(-gui)?( |\$)" || true
    hacer pkill -f '^[^ ]*mpvpaper .*input-ipc-server=.*nekowall' || true
    hacer pkill -f '^[^ ]*xwinwrap .*input-ipc-server=.*nekowall' || true
    # Lo que queda de su arranque y sus atajos, sus programas y su menú.
    for f in nekowall-x11 nekowall-fondo nekowall-escritorio nekowall-video nekowall; do hacer rm -f "$CONF/autostart/$f.desktop"; done
    if grep -qsE '^[[:space:]]*(nekowall|nekowall_desktop|binding_nekowall|command_nekowall)[[:space:]]*=' "$CONF/wayfire.ini"; then
        hacer sed -i -E '/^[[:space:]]*(nekowall|nekowall_desktop|binding_nekowall|command_nekowall)[[:space:]]*=/d' "$CONF/wayfire.ini"
    fi
    if [ -f "$CONF/niri/nekowall.kdl" ]; then
        hacer sed -i '/^\/\/ NekoWall (fondos y atajo Meta+Alt+W)$/d; /^[[:space:]]*include "nekowall\.kdl"[[:space:]]*$/d' "$CONF/niri/config.kdl"
        hacer rm -f "$CONF/niri/nekowall.kdl"
    fi
    if command -v dconf >/dev/null 2>&1; then
        for k in nekowall nekowall-peek; do
            [ -z "$(dconf list "/org/mate/desktop/keybindings/$k/" 2>/dev/null)" ] || hacer dconf reset -f "/org/mate/desktop/keybindings/$k/"
        done
    fi
    for g in "nekowall.desktop" "services][nekowall.desktop"; do    # el atajo de KDE (Plasma 5 y 6)
        if grep -qsxF "[$g]" "$CONF/kglobalshortcutsrc"; then
            if [ "$SIMULAR" = 1 ]; then echo "   [simulado] quitar [$g] de $CONF/kglobalshortcutsrc"
            else awk -v g="[$g]" '/^\[/ { fuera = ($0 == g) } !fuera' "$CONF/kglobalshortcutsrc" > "$CONF/kglobalshortcutsrc.tmp" \
                 && mv "$CONF/kglobalshortcutsrc.tmp" "$CONF/kglobalshortcutsrc"; fi
        fi
    done
    hacer rm -f "$BIN/nekowall" "$BIN/nekowall-gui" "$BIN/nekowall-desinstalar" "$APPS/nekowall.desktop" \
        "$DATOS/kglobalaccel/nekowall.desktop" "$DATOS/thumbnailers/nekowall-appimage.thumbnailer"
    ESC_VIEJO="$(xdg-user-dir DESKTOP 2>/dev/null || echo "$HOME/Desktop")/nekowall.desktop"
    grep -qs '^Exec=.*nekowall-gui' "$ESC_VIEJO" && hacer rm -f "$ESC_VIEJO"
    # Las marcas con las que desactivó otros gestores de fondos (para volver a activarlos al desinstalar): con el nombre nuevo.
    if grep -qsF "# nekowall (desactivado: otro gestor de fondos): " "$CONF/wayfire.ini"; then
        hacer sed -i "s|^# nekowall (desactivado: otro gestor de fondos): |$MARCA|" "$CONF/wayfire.ini"
    fi
    for f in $(grep -ls '^X-NekoWall-Otro-Gestor=true$' "$CONF"/autostart/*.desktop 2>/dev/null); do
        hacer sed -i 's/^X-NekoWall-Otro-Gestor=true$/X-WLSelector-Otro-Gestor=true/' "$f"
    done
    [ ! -f "$CONF/wayfire.ini.antes-de-nekowall" ] || hacer mv "$CONF/wayfire.ini.antes-de-nekowall" "$CONF/wayfire.ini.antes-de-wlselector"
    # Sus carpetas, con lo de dentro que llevaba el nombre o la ruta de antes.
    for c in "$CONF" "$DATOS" "$CACHE"; do mudar_carpeta "$c/nekowall" "$c/wlselector"; done
    [ -f "$CONF/wlselector/nekowall.conf" ] && [ ! -e "$CONF/wlselector/wlselector.conf" ] \
        && hacer mv "$CONF/wlselector/nekowall.conf" "$CONF/wlselector/wlselector.conf"
    hacer rm -rf "$CACHE/wlselector/nekowall"       # la caché de Qt: se regenera sola
    for f in steamapps config; do
        f="$DATOS/wlselector/steamcmd/home/Steam/$f/libraryfolders.vdf"
        grep -qsF "$DATOS/nekowall/" "$f" && hacer sed -i "s|$DATOS/nekowall/|$DATOS/wlselector/|g" "$f"
    done
    REGISTRO="$DATOS/wlselector/instalador/paquetes"
fi

hacer mkdir -p "$BIN" "$APPS"
hacer install -m755 "$PROGRAMAS/wlselector" "$PROGRAMAS/wlselector-gui" "$BIN/"
hacer install -m755 "$DIR/desinstalar.sh" "$BIN/wlselector-desinstalar"     # para quitarlo aunque ya no tengas el código
# Dónde está el código: el desinstalador borra también lo compilado (build/, con el Go descargado).
if [ "$SIMULAR" = 0 ] && [ "$PRECOMPILADO" = 0 ]; then mkdir -p "$(dirname "$REGISTRO")" && echo "$DIR" > "$(dirname "$REGISTRO")/codigo"; fi

# Escenas de Wallpaper Engine en vivo en KDE: el fondo «WLSelector · Escena», con un módulo C++ que se compila aquí para
# tu versión de Qt (el de un paquete ya compilado sirve si tu Qt es igual o más nuevo).
if [ "$ESCRITORIO" = kde ]; then
    PAQ_ESC=""
    if [ -d "$DIR/plasma/org.wlselector.escena" ]; then
        PAQ_ESC="$DIR/plasma/org.wlselector.escena"
    elif [ "$PRECOMPILADO" = 0 ]; then
        paso "Compilando el fondo de escenas en vivo para KDE…"
        if hacer "$DIR/packaging/plasma-escena/compilar.sh" "$DIR/build/org.wlselector.escena" >/dev/null; then
            PAQ_ESC="$DIR/build/org.wlselector.escena"
        else
            aviso "no se pudo compilar el fondo de escenas en vivo: las escenas se verán como bucle grabado."
        fi
    fi
    if [ -n "$PAQ_ESC" ]; then
        DEST_ESC="$HOME/.local/share/plasma/wallpapers/org.wlselector.escena"
        hacer rm -rf "$DEST_ESC"
        hacer mkdir -p "$(dirname "$DEST_ESC")"
        hacer cp -r "$PAQ_ESC" "$DEST_ESC"
    fi
fi

# El icono: si hay uno llamado «wlselector» en los temas (el que se haya puesto el usuario), ese; si no, el genérico de fondos.
# El que se había puesto para NekoWall, su nombre de antes («nekowall»), pasa a llamarse «wlselector»: en sus carpetas de
# iconos se renombra (y se rehace la caché de iconos de GTK, si la había); en las del sistema se usa con su nombre.
ICONO=""
for d in "${XDG_DATA_HOME:-$HOME/.local/share}/icons" "$HOME/.icons"; do
    if [ -n "$(find "$d" \( -name wlselector.png -o -name wlselector.svg \) 2>/dev/null | head -n 1)" ]; then ICONO=wlselector; break; fi
    VIEJOS=$(find "$d" \( -name nekowall.png -o -name nekowall.svg \) 2>/dev/null || true)
    [ -n "$VIEJOS" ] || continue
    printf '%s\n' "$VIEJOS" | while IFS= read -r f; do hacer mv "$f" "$(dirname "$f")/wlselector.${f##*.}"; done
    for c in "$d"/*/icon-theme.cache; do
        if [ -f "$c" ] && command -v gtk-update-icon-cache >/dev/null 2>&1; then
            hacer gtk-update-icon-cache -f -q -t "$(dirname "$c")" || true
        fi
    done
    ICONO=wlselector
    break
done
for n in wlselector nekowall; do
    [ -z "$ICONO" ] || break
    for d in /usr/local/share/icons /usr/share/icons; do
        if [ -n "$(find "$d" \( -name $n.png -o -name $n.svg \) 2>/dev/null | head -n 1)" ]; then ICONO=$n; break; fi
    done
done
[ -n "$ICONO" ] || ICONO=preferences-desktop-wallpaper

DESKTOP=$(sed "s|^Exec=wlselector-gui|Exec=$BIN/wlselector-gui|; s|^Icon=.*|Icon=$ICONO|" "$DIR/packaging/wlselector.desktop")
if [ "$SIMULAR" = 1 ]; then
    echo "   [simulado] escribir $APPS/wlselector.desktop"
else
    printf '%s\n' "$DESKTOP" > "$APPS/wlselector.desktop"
fi

# Icono en el escritorio (opcional). La carpeta cambia según el idioma: «Escritorio», «Desktop»…
CARPETA_ESC=$(xdg-user-dir DESKTOP 2>/dev/null || true)
{ [ -n "$CARPETA_ESC" ] && [ "$CARPETA_ESC" != "$HOME" ]; } || CARPETA_ESC="$HOME/Desktop"
if [ -d "$CARPETA_ESC" ] && preguntar "¿Poner también un icono de WLSelector en el escritorio ($CARPETA_ESC)?"; then
    if [ "$SIMULAR" = 1 ]; then
        echo "   [simulado] escribir $CARPETA_ESC/wlselector.desktop"
    else
        printf '%s\n' "$DESKTOP" > "$CARPETA_ESC/wlselector.desktop"
        chmod +x "$CARPETA_ESC/wlselector.desktop"   # sin esto MATE y KDE lo tratan como «no confiable»
        # «De confianza»: metadata::trusted (Caja, Nautilus) y metadata::trust (pcmanfm-qt / libfm); necesita gvfs.
        if command -v gio >/dev/null 2>&1; then
            gio set "$CARPETA_ESC/wlselector.desktop" metadata::trusted true 2>/dev/null || true
            gio set "$CARPETA_ESC/wlselector.desktop" metadata::trust true 2>/dev/null || true
        fi
    fi
fi

# ── Otros gestores de fondos (se pelearían con WLSelector por el fondo) ──────────
# Waywallen, swww/awww, wpaperd, hyprpaper, mpvpaper… arrancados por el usuario: se ofrece desactivarlos
# (su línea queda comentada con una marca, así se puede volver atrás) y cerrarlos.
if [ "$ESCRITORIO" = wlroots ] || [ "$ESCRITORIO" = niri ]; then
    OTROS="waywallen swww-daemon wpaperd hyprpaper"
    INI="${XDG_CONFIG_HOME:-$HOME/.config}/wayfire.ini"
    EN_INI=""
    [ -f "$INI" ] && EN_INI=$(grep -n -i -E "^[^#]*=.*($(echo $OTROS | tr ' ' '|'))" "$INI" | grep -v "_wlr-restore\|wlselector" || true)
    AUTO_XDG=$(grep -l -i -E "^Exec=.*($(echo $OTROS | tr ' ' '|'))" "${XDG_CONFIG_HOME:-$HOME/.config}"/autostart/*.desktop 2>/dev/null | xargs -r grep -L "^Hidden=true" 2>/dev/null || true)
    EN_MARCHA=""
    # Waywallen suele ser una AppImage: se busca en la línea de órdenes, sin distinguir mayúsculas.
    pgrep -i -f waywallen >/dev/null 2>&1 && EN_MARCHA=" waywallen"
    for o in swww-daemon wpaperd hyprpaper; do pgrep -x "$o" >/dev/null 2>&1 && EN_MARCHA="$EN_MARCHA $o"; done
    if [ -n "$EN_INI$AUTO_XDG$EN_MARCHA" ]; then
        aviso "hay otro gestor de fondos que se pelearía con WLSelector:"
        [ -n "$EN_INI" ] && printf '      %s: %s\n' "$INI" "$EN_INI"
        for f in $AUTO_XDG; do echo "      $f"; done
        [ -n "$EN_MARCHA" ] && echo "      en marcha:$EN_MARCHA"
        if preguntar "¿Desactivarlo? (su línea de arranque queda comentada, se puede volver a activar)"; then
            if [ -n "$EN_INI" ] && [ "$SIMULAR" = 0 ]; then
                cp "$INI" "$INI.antes-de-wlselector"
                for n in $(printf '%s\n' "$EN_INI" | cut -d: -f1); do
                    sed -i "${n}s|^|$MARCA|" "$INI"
                done
            fi
            for f in $AUTO_XDG; do
                if [ "$SIMULAR" = 1 ]; then echo "   [simulado] Hidden=true en $f"; else printf 'Hidden=true\nX-WLSelector-Otro-Gestor=true\n' >> "$f"; fi
            done
            for o in $EN_MARCHA; do
                if [ "$o" = waywallen ]; then hacer pkill -i -f waywallen || true; else hacer pkill -x "$o" || true; fi
            done
            paso "Desactivado (copia de wayfire.ini en $INI.antes-de-wlselector)."
        fi
    fi
fi

# ── 4. Atajos ───────────────────────────────────────────────────────────────
if [ "$ESCRITORIO" = mate ]; then
    KB=org.mate.control-center.keybinding
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/wlselector/" name "'WLSelector · Selector rápido'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/wlselector/" action "'\"$BIN/wlselector-gui\" --hud'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/wlselector/" binding "'<Mod4><Alt>w'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/wlselector-peek/" name "'WLSelector · Mostrar escritorio'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/wlselector-peek/" action "'\"$BIN/wlselector\" peek'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/wlselector-peek/" binding "'<Mod4><Alt>d'"
    ATAJOS="Meta+Alt+W abre el selector y Meta+Alt+D muestra los iconos con un vídeo de fondo (ya funcionan)."
    # Caja no puede enseñar sus iconos encima de un vídeo: se ofrecen los de WLSelector. Solo una vez (al actualizar se respeta
    # lo que el usuario tenga puesto) y solo si tiene iconos en el escritorio.
    PREGUNTADO="$(dirname "$REGISTRO")/iconos-mate"
    if [ ! -f "$PREGUNTADO" ] && [ "$(gsettings get org.mate.background show-desktop-icons 2>/dev/null)" = true ]; then
        echo "   Con un vídeo de fondo, los iconos de Caja quedan tapados. WLSelector puede dibujarlos encima, iguales y en el mismo sitio."
        if preguntar "¿Usar los iconos de WLSelector? (se cambia en Ajustes cuando quieras)"; then
            hacer "$BIN/wlselector" mate-desktop-icons on --gui "$BIN/wlselector-gui" || aviso "no se pudieron activar; puedes hacerlo en Ajustes → Iconos del escritorio."
        fi
        hacer mkdir -p "$(dirname "$PREGUNTADO")"
        hacer touch "$PREGUNTADO"
    fi
elif [ "$ESCRITORIO" = x11 ]; then
    # Arranque al iniciar sesión y atajos: en los ajustes de XFCE o LXQt, o en el archivo del gestor de ventanas.
    hacer "$BIN/wlselector" x11-shortcut --gui "$BIN/wlselector-gui" || aviso "no se pudo registrar el atajo; hazlo en Ajustes → «Registrar atajo»."
    ATAJOS="Meta+Alt+W abre el selector. En XFCE y LXQt, Meta+Alt+D muestra los iconos con un vídeo de fondo."
elif [ "$ESCRITORIO" = wlroots ]; then
    # Arranque al iniciar sesión (autostart XDG y, en Wayfire, sway y labwc, su archivo) y atajo Meta+Alt+W.
    hacer "$BIN/wlselector" wlr-shortcut --gui "$BIN/wlselector-gui"
    ATAJOS="En Wayfire, sway, labwc e Hyprland, Meta+Alt+W abre el selector. En river añade el atajo a mano (docs/DETALLES.md)."
elif [ "$ESCRITORIO" = niri ]; then
    # ~/.config/niri/wlselector.kdl: atajo Meta+Alt+W y restaurar el fondo de vídeo al iniciar sesión.
    hacer "$BIN/wlselector" niri-shortcut --gui "$BIN/wlselector-gui"
    ATAJOS="Meta+Alt+W abre el selector (niri ya lo está usando)."
else
    # El atajo va en el .desktop (X-KDE-Shortcuts). Plasma 6.8 lo lee de applications/; el 6.3 (Debian 13), solo de
    # kglobalaccel/, como hacen las aplicaciones de KDE: un enlace allí sirve para los dos.
    hacer mkdir -p "$(dirname "$APPS")/kglobalaccel"
    hacer ln -sf ../applications/wlselector.desktop "$(dirname "$APPS")/kglobalaccel/wlselector.desktop"
    command -v kbuildsycoca6 >/dev/null 2>&1 && hacer kbuildsycoca6 >/dev/null 2>&1 || true
    ATAJOS="Cierra sesión y vuelve a entrar una vez para que KDE active Meta+Alt+W (selector)."
fi

# ── Fin de la mudanza desde NekoWall ────────────────────────────────────────
# Sus iconos del escritorio vuelven (ya con WLSelector) y el fondo de cada pantalla se pone de nuevo con WLSelector. En
# KDE, el lanzador de NekoWall fijado en la barra de tareas (si lo había) pasa a ser el de WLSelector, en su sitio.
if [ "$MUDANZA" = 1 ]; then
    for e in $ICONOS_VIEJOS; do
        hacer "$BIN/wlselector" $e-desktop-icons on --gui "$BIN/wlselector-gui" \
            || aviso "no se pudieron volver a poner los iconos del escritorio: actívalos en Ajustes → Iconos del escritorio."
    done
    hacer "$BIN/wlselector" _mudanza $( [ "$ESCRITORIO" = kde ] && echo --pin ) \
        || aviso "no se pudo volver a poner el fondo de alguna pantalla: elígelo de nuevo en WLSelector."
fi

# ── Steam (opcional) ────────────────────────────────────────────────────────
# SteamCMD, el descargador oficial de Valve, para los fondos del Workshop de Wallpaper Engine. Va a
# ~/.local/share/wlselector/steamcmd (sin permisos de administrador). Si no se descarga ahora, WLSelector lo hace la primera
# vez que se inicia sesión en Steam. La contraseña la pide SteamCMD y no se guarda.
STEAMCMD="${XDG_DATA_HOME:-$HOME/.local/share}/wlselector/steamcmd"
if [ "$(uname -m)" = x86_64 ] && { tiene_32bit || [ "$SIMULAR" = 1 ]; } && [ ! -x "$STEAMCMD/linux32/steamcmd" ] \
   && preguntar_no "¿Descargar SteamCMD (unos 200 MB) para bajar fondos del Workshop de Wallpaper Engine? (opcional; también se puede más tarde desde WLSelector)"; then
    if hacer "$BIN/wlselector" steam install; then
        if preguntar_no "¿Iniciar sesión en Steam ahora? (hace falta una cuenta con Wallpaper Engine; la contraseña no se guarda)"; then
            hacer "$BIN/wlselector" steam login \
                || aviso "no se inició sesión: puedes hacerlo en WLSelector → Ajustes → Cuenta de Steam (o en la pestaña Steam de Workshop)."
        fi
    else
        aviso "no se pudo descargar SteamCMD: WLSelector lo intentará de nuevo al iniciar sesión en Steam."
    fi
fi

# ── Fin ─────────────────────────────────────────────────────────────────────
echo
if [ "$SIMULAR" = 1 ]; then paso "Simulación terminada: no se ha instalado ni cambiado nada."; exit 0; fi
paso "WLSelector $("$BIN/wlselector" --version 2>/dev/null | sed 's/^WLSelector //') instalado."
echo "   • Ábrelo desde el menú (WLSelector) o con:  $BIN/wlselector-gui"
echo "   • $ATAJOS"
echo "   • Primer paso: «Añadir carpeta…» con tus fondos."
case ":$PATH:" in
    *":$BIN:"*) ;;
    # (Debian, Ubuntu…: ~/.profile ya lo añade si la carpeta existe, y ahora existe)
    *) if grep -qs '\.local/bin' "$HOME/.profile"; then
           echo "   • Para usar «wlselector» en la terminal, cierra sesión y vuelve a entrar (o usa $BIN/wlselector)."
       else
           aviso "$BIN no está en tu PATH: para usar «wlselector» en la terminal, añádelo a tu ~/.bashrc."
       fi ;;
esac
