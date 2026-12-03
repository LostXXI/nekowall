#!/bin/sh
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
# Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall
# install.sh — instala las dependencias de NekoWall en Void Linux / neko-void (xbps) o en Arch / Artix
# (pacman; solo con compositores wlroots) y, si quieres,
# compila e instala el programa para tu usuario.
#
#   ./install.sh                 detecta el escritorio y pregunta en cada paso
#   ./install.sh --kde | --mate | --xfce | --lxqt | --x11 | --niri | --wlroots  fuerza el escritorio
#                                (wlroots = Wayfire, sway, labwc, Hyprland, river…; x11 = i3, Openbox, IceWM, JWM, bspwm…)
#   ./install.sh --deps-only     solo instala las dependencias
#   ./install.sh --uninstall     desinstala NekoWall y los paquetes que instaló este script (los que ya tenías, no)
#   ./install.sh --yes  (-y)     responde «sí» a todo (sin preguntas)
#   ./install.sh --dry-run       muestra lo que haría, sin instalar ni cambiar nada
#   ./install.sh --help  (-h)    muestra esta ayuda
#
# No lo ejecutes como root: compila con tu usuario y solo usa sudo/doas para xbps-install.

set -eu

DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

# ── Paquetes ────────────────────────────────────────────────────────────────
COMUNES="git go gcc qt6-base-devel qt6-declarative-devel qt6-svg xdg-utils ffmpeg6 glib yt-dlp"
KDE="qt6-wayland layer-shell-qt kf6-qqc2-desktop-style qt6-multimedia libkf6screen"
command -v pkg-config >/dev/null 2>&1 || COMUNES="$COMUNES pkg-config"     # o pkgconf, que hace lo mismo
MATE="mpv xwinwrap xprop xdotool xrandr wmctrl qt6-multimedia"
X11="$MATE"      # XFCE, LXQt y gestores de ventanas de X11
NIRI="mpvpaper awww layer-shell-qt qt6-wayland qt6-multimedia"
WLR="mpvpaper swaybg wlr-randr lswt layer-shell-qt qt6-wayland qt6-multimedia"
# Arch / Artix (pacman). mpvpaper y lswt están en AUR: se instalan con yay o paru si los hay.
ARCH_COMUNES="git base-devel go qt6-base qt6-declarative qt6-svg xdg-utils ffmpeg glib2 yt-dlp"
ARCH_WLR="swaybg wlr-randr layer-shell-qt qt6-wayland qt6-multimedia"
ARCH_AUR="mpvpaper lswt"
# Opcional: colores del sistema según el fondo (en KDE basta matugen).
COLORES="matugen adw-gtk3 papirus-icon-theme"
ARCH_COLORES="matugen adw-gtk-theme papirus-icon-theme"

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
        -h|--help|--ayuda) sed -n '4,17p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) echo "Opción desconocida: $a (prueba --help)" >&2; exit 1 ;;
    esac
done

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

# ── Comprobaciones ──────────────────────────────────────────────────────────
[ "$(id -u)" = 0 ] && error "no lo ejecutes como root: usa tu usuario (el script pedirá sudo/doas cuando haga falta)."
if command -v xbps-install >/dev/null 2>&1; then
    GESTOR=xbps
elif command -v pacman >/dev/null 2>&1; then
    GESTOR=pacman
else
    error "este script es para Void Linux (xbps) o Arch/Artix (pacman). En otro sistema instala a mano lo de docs/DETALLES.md."
fi

# doas si está configurado (lo usa neko-void), si no sudo.
if command -v doas >/dev/null 2>&1 && [ -e /etc/doas.conf ]; then
    ROOT=doas
elif command -v sudo >/dev/null 2>&1; then
    ROOT=sudo
elif command -v doas >/dev/null 2>&1; then
    ROOT=doas
else
    error "no encontré sudo ni doas para instalar paquetes."
fi

# ── Registro de paquetes ────────────────────────────────────────────────────
# Se apuntan los paquetes que aparecen por culpa de este script (con sus dependencias), para que --uninstall quite esos y
# solo esos: los que ya estaban antes no se tocan nunca.
REGISTRO="${XDG_DATA_HOME:-$HOME/.local/share}/nekowall/instalador/paquetes"
ANTES=""
instalados() {
    if [ "$GESTOR" = pacman ]; then pacman -Qq; else xbps-query -l | awk '{print $2}' | sed 's/-[^-]*$//'; fi | LC_ALL=C sort -u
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

# ── Desinstalar ─────────────────────────────────────────────────────────────
MARCA="# nekowall (desactivado: otro gestor de fondos): "

# Lo que instaló una versión antigua de este script, que no llevaba registro: se deduce del registro de pacman. Ante la duda,
# el paquete se queda: «pacman -S --needed git base-devel» lo escribe cualquiera para instalar yay, así que una orden solo
# cuenta si todo lo que pide es de NekoWall y además incluye algo que casi nadie instala por su cuenta (marca). Los de AUR, solo
# si van después de una de esas órdenes; y lo necesario para compilarlos, solo si va justo antes de ellos.
segun_pacman_log() {
    LC_ALL=C awk -v lista=" git base-devel rust cmake go qt6-base qt6-declarative qt6-svg xdg-utils ffmpeg glib2 yt-dlp swaybg wlr-randr layer-shell-qt qt6-wayland qt6-multimedia " \
        -v marca=" swaybg wlr-randr layer-shell-qt " \
        -v aur=" mpvpaper lswt mpvpaper-debug lswt-debug " \
        -v compilar=" meson ninja mpv wayland wayland-protocols scdoc " '
        function olvidar(   p) { for (p in espera) delete espera[p] }
        /\[PACMAN\] Running / {
            modo = ""
            orden = $0; sub(/^.*Running ./, "", orden); sub(/.$/, "", orden)
            n = split(orden, w, " ")
            if (w[1] !~ /(^|\/)pacman$/) { olvidar(); next }
            if (w[2] ~ /^-D/) next                       # yay marca cosas como dependencia entre medias
            hay = 0; todos = 1; hay_marca = 0; todos_aur = 1; todos_compilar = 1; archivos = 0; necesita = 0
            for (i = 2; i <= n; i++) {
                p = w[i]
                if (p == "--config" || p == "--dbpath" || p == "--root") { i++; continue }
                if (p == "--needed") necesita = 1
                if (p == "-U" || p == "--upgrade") archivos = 1
                if (p ~ /^-/) continue
                sub(/^.*\//, "", p)
                if (p ~ /\.pkg\.tar/) sub(/-[^-]*-[^-]*-[^-]*\.pkg.*$/, "", p)
                hay = 1
                if (!index(lista, " " p " ")) todos = 0
                if (index(marca, " " p " ")) hay_marca = 1
                if (!index(aur, " " p " ")) todos_aur = 0
                if (!index(compilar, " " p " ")) todos_compilar = 0
            }
            if (!hay) { olvidar(); next }
            if (archivos) {
                if (visto && todos_aur) { modo = "si"; for (p in espera) hay_que[p] = 1 }
                olvidar()
            } else if (w[2] == "-S" && necesita && todos && hay_marca) { modo = "si"; visto = 1; olvidar() }
            else if (visto && todos_compilar) modo = "espera"
            else olvidar()
            next
        }
        /\[ALPM\] transaction (completed|failed|interrupted)/ { modo = "" }
        /\[ALPM\] installed / { if (modo == "si") hay_que[$4] = 1; else if (modo == "espera") espera[$4] = 1 }
        /\[ALPM\] removed / { delete hay_que[$4]; delete espera[$4] }      # si luego lo volvió a instalar el usuario, es suyo
        END { for (p in hay_que) print p }
    ' "${PACMAN_LOG:-/var/log/pacman.log}" 2>/dev/null | LC_ALL=C sort -u
}

# De una lista (una línea por paquete), los que se pueden quitar: los que no necesita nadie de fuera de la lista.
quitables() {
    if [ "$GESTOR" = pacman ]; then
        # shellcheck disable=SC2046
        LC_ALL=C pacman -Qi $(cat "$1") 2>/dev/null | awk -F' *: ' '/^Name /{n=$2} /^Required By/{print n, ($2=="None"?"":$2)}'
    else
        while read -r p; do
            echo "$p $(xbps-query -X "$p" 2>/dev/null | sed 's/-[^-]*$//' | tr '\n' ' ')"
        done < "$1"
    fi | awk '
        { nombre[NR] = $1; esta[$1] = 1; $1 = ""; quien[NR] = $0 }
        END {
            do {
                cambio = 0
                for (i = 1; i <= NR; i++) if (esta[nombre[i]]) {
                    n = split(quien[i], q, " ")
                    for (j = 1; j <= n; j++) if (!esta[q[j]]) { esta[nombre[i]] = 0; cambio = 1; break }
                }
            } while (cambio)
            for (i = 1; i <= NR; i++) if (esta[nombre[i]]) print nombre[i]
        }'
}

desinstalar_paquetes() {
    T=$(mktemp -d)
    { cat "$REGISTRO" 2>/dev/null || true; [ "$GESTOR" != pacman ] || segun_pacman_log; } | LC_ALL=C sort -u > "$T/lista"
    instalados | LC_ALL=C comm -12 - "$T/lista" > "$T/estan"     # los que siguen instalados
    if [ ! -s "$T/estan" ]; then
        paso "No hay paquetes que quitar: ninguno consta como instalado por este script."
        [ -s "$REGISTRO" ] || [ "$GESTOR" = pacman ] || aviso "si instalaste NekoWall con una versión anterior, no quedó apuntado qué paquetes añadió. Usa: $COMUNES"
        rm -rf "$T"; return 0
    fi
    while :; do
        quitables "$T/estan" | LC_ALL=C sort > "$T/quitar"
        LC_ALL=C comm -23 "$T/estan" "$T/quitar" > "$T/quedan"
        [ ! -s "$T/quedan" ] || { paso "Se quedan, porque otros programas los necesitan (o los elegiste tú):"; tr '\n' ' ' < "$T/quedan" | fold -s -w 90 | sed 's/^/      /'; echo; }
        [ -s "$T/quitar" ] || { paso "No queda ningún paquete por quitar."; rm -rf "$T"; return 0; }
        paso "Paquetes que instaló NekoWall y ya no necesita nadie ($(wc -l < "$T/quitar")):"
        tr '\n' ' ' < "$T/quitar" | fold -s -w 90 | sed 's/^/      /'; echo
        [ "$SI" = 1 ] || [ "$SIMULAR" = 1 ] && break
        printf 'Escribe los que quieras CONSERVAR (separados por espacios), o pulsa Intro para seguir: '
        read -r conservar || conservar=""
        [ -n "$conservar" ] || break
        for p in $conservar; do grep -vxF -- "$p" "$T/estan" > "$T/otra" || true; mv "$T/otra" "$T/estan"; done
    done
    if preguntar "¿Quitarlos con $ROOT $( [ "$GESTOR" = pacman ] && echo pacman || echo xbps-remove )?"; then
        LISTA=$(cat "$T/quitar")
        if [ "$GESTOR" = pacman ]; then
            # Sin -s: la lista ya trae sus dependencias, y así no se lleva nada que estuviera antes.
            # shellcheck disable=SC2086
            hacer $ROOT pacman -Rn --noconfirm $LISTA || { aviso "pacman no pudo quitarlos: no se ha borrado ninguno."; rm -rf "$T"; return 0; }
        else
            # shellcheck disable=SC2086
            hacer $ROOT xbps-remove -y $LISTA || { aviso "xbps-remove no pudo quitarlos."; rm -rf "$T"; return 0; }
        fi
        # Restos de compilar mpvpaper y lswt (AUR) y, de versiones anteriores, de Rust.
        for p in mpvpaper lswt; do
            grep -qx "$p" "$T/quitar" && hacer rm -rf "$HOME/.cache/yay/$p" "$HOME/.cache/paru/clone/$p"
        done
        if grep -qx 'rust\|cargo' "$T/quitar" && [ -d "$HOME/.cargo" ] && [ -z "$(ls -A "$HOME/.cargo/bin" 2>/dev/null)" ]; then
            hacer rm -rf "$HOME/.cargo/registry" "$HOME/.cargo/git" "$HOME/.cargo/.package-cache" "$HOME/.cargo/.package-cache-mutate" "$HOME/.cargo/.global-cache"
            [ "$SIMULAR" = 1 ] || rmdir "$HOME/.cargo/bin" "$HOME/.cargo" 2>/dev/null || true
        fi
        hacer rm -f "$REGISTRO"
        [ "$SIMULAR" = 1 ] || rmdir "$(dirname "$REGISTRO")" 2>/dev/null || true
    else
        paso "Se quedan. Puedes volver a lanzar ./install.sh --uninstall cuando quieras."
    fi
    rm -rf "$T"
}

desinstalar() {
    BIN="$HOME/.local/bin"
    CONF="${XDG_CONFIG_HOME:-$HOME/.config}"
    DATOS="${XDG_DATA_HOME:-$HOME/.local/share}"
    CACHE="${XDG_CACHE_HOME:-$HOME/.cache}"
    preguntar "¿Desinstalar NekoWall? (tus fondos no se tocan)" || exit 0

    # 1. Parar los vídeos de fondo y devolver los iconos al escritorio de siempre.
    paso "Deteniendo NekoWall…"
    # (Los patrones empiezan por el programa: no alcanzan a un editor o una terminal que tenga «nekowall» en su orden.)
    hacer pkill -f '^[^ ]*nekowall _(wlr|niri|mate|x11)-video' || true
    hacer pkill -f '^[^ ]*mpvpaper .*input-ipc-server=.*nekowall' || true
    hacer pkill -f '^[^ ]*xwinwrap .*input-ipc-server=.*nekowall' || true
    hacer pkill -f '^[^ ]*nekowall-gui( |$)' || true
    for f in "$CONF"/nekowall/*.conf; do
        [ ! -f "$f" ] || hacer sed -i '/^pid\./d' "$f"      # ya no hay vídeos: pcmanfm-qt no debe volver transparente
    done
    for f in "$CONF"/pcmanfm-qt/*/settings.conf; do
        if grep -q '^Wallpaper=.*nekowall/transparente\.svg' "$f" 2>/dev/null; then
            hacer sed -i 's|^Wallpaper=.*nekowall/transparente\.svg.*|Wallpaper=|; s|^WallpaperMode=.*|WallpaperMode=none|' "$f"
            pgrep -f 'pcmanfm-qt.*--desktop' >/dev/null 2>&1 && hacer pcmanfm-qt --wallpaper-mode none || true
        fi
    done
    if [ -x "$BIN/nekowall" ]; then
        # Si los colores del sistema siguen al fondo, vuelven el tema y los iconos de antes.
        ! grep -q '^on=1' "$CONF/nekowall/colors.conf" 2>/dev/null || hacer "$BIN/nekowall" colors off \
            || aviso "no se pudo volver al tema anterior: elígelo en los ajustes de tu escritorio."
        # (los de XFCE y LXQt devuelven los iconos del escritorio; si hay algún aviso, no importa)
        for e in x11 wlr mate; do
            [ "$("$BIN/nekowall" $e-desktop-icons status 2>/dev/null)" = on ] && hacer "$BIN/nekowall" $e-desktop-icons off --gui "$BIN/nekowall-gui" || true
        done
    fi

    # 2. Arranque y atajos.
    paso "Quitando el arranque y los atajos…"
    [ ! -x "$BIN/nekowall" ] || hacer "$BIN/nekowall" x11-shortcut --remove || true      # XFCE, LXQt, i3, Openbox, sway, labwc…
    hacer rm -f "$CONF/autostart/nekowall-x11.desktop" "$CONF/autostart/nekowall-fondo.desktop" "$CONF/autostart/nekowall-escritorio.desktop" "$CONF/autostart/nekowall-video.desktop"
    INI="$CONF/wayfire.ini"
    if [ -f "$INI" ]; then
        hacer sed -i -E '/^[[:space:]]*(nekowall|nekowall_desktop|binding_nekowall|command_nekowall)[[:space:]]*=/d' "$INI"
        if grep -qF "$MARCA" "$INI" && preguntar "NekoWall desactivó otro gestor de fondos en wayfire.ini. ¿Volver a activarlo?"; then
            hacer sed -i "s|^$MARCA||" "$INI"
        fi
    fi
    if [ -f "$CONF/niri/nekowall.kdl" ]; then
        hacer sed -i '/^\/\/ NekoWall (fondos y atajo Meta+Alt+W)$/d; /^[[:space:]]*include "nekowall\.kdl"[[:space:]]*$/d' "$CONF/niri/config.kdl"
        hacer rm -f "$CONF/niri/nekowall.kdl"
    fi
    for f in "$CONF"/autostart/*.desktop; do
        if grep -q '^X-NekoWall-Otro-Gestor=true' "$f" 2>/dev/null && preguntar "¿Volver a activar $(basename "$f" .desktop) al iniciar sesión?"; then
            hacer sed -i '/^X-NekoWall-Otro-Gestor=true$/d; /^Hidden=true$/d' "$f"
        fi
    done
    if command -v dconf >/dev/null 2>&1; then
        for k in nekowall nekowall-peek; do
            [ -z "$(dconf list "/org/mate/desktop/keybindings/$k/" 2>/dev/null)" ] || hacer dconf reset -f "/org/mate/desktop/keybindings/$k/"
        done
    fi

    # 3. El programa.
    paso "Borrando el programa…"
    hacer rm -f "$BIN/nekowall" "$BIN/nekowall-gui" "$DATOS/applications/nekowall.desktop"
    ESC=$(xdg-user-dir DESKTOP 2>/dev/null || true)
    { [ -n "$ESC" ] && [ "$ESC" != "$HOME" ]; } || ESC="$HOME/Desktop"
    grep -q '^Exec=.*nekowall-gui' "$ESC/nekowall.desktop" 2>/dev/null && hacer rm -f "$ESC/nekowall.desktop"
    command -v kbuildsycoca6 >/dev/null 2>&1 && hacer kbuildsycoca6 >/dev/null 2>&1 || true
    for d in build target app/build; do
        [ ! -d "$DIR/$d" ] || hacer rm -rf "$DIR/$d"
    done

    hacer rm -f "$(dirname "$REGISTRO")/iconos-mate"
    [ "$SIMULAR" = 1 ] || rmdir "$(dirname "$REGISTRO")" 2>/dev/null || true

    # 4. Los paquetes que trajo.
    desinstalar_paquetes

    # 5. Tus datos.
    if [ -d "$DATOS/nekowall" ] || [ -d "$CONF/nekowall" ] || [ -d "$CACHE/nekowall" ]; then
        if preguntar_no "¿Borrar también tu biblioteca (favoritos, carpetas añadidas) y los ajustes de NekoWall?"; then
            hacer rm -rf "$CONF/nekowall" "$CACHE/nekowall"
            if [ -f "$REGISTRO" ]; then      # se conservó algún paquete: su lista hace falta para quitarlo otro día
                hacer find "$DATOS/nekowall" -mindepth 1 -maxdepth 1 ! -name instalador -exec rm -rf {} +
            else
                hacer rm -rf "$DATOS/nekowall"
            fi
        else
            echo "   Se quedan en $DATOS/nekowall, $CONF/nekowall y $CACHE/nekowall."
        fi
    fi
    echo
    if [ "$SIMULAR" = 1 ]; then paso "Simulación terminada: no se ha quitado ni cambiado nada."; exit 0; fi
    paso "NekoWall desinstalado. Tus fondos siguen en su sitio."
    echo "   El código sigue en $DIR: bórralo cuando quieras."
    exit 0
}

[ "$QUITAR" = 0 ] || desinstalar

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
    echo "NekoWall funciona en KDE Plasma, MATE, XFCE, LXQt, gestores de ventanas de X11 (i3, Openbox, IceWM, JWM…), niri y"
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
    [ "$ESCRITORIO" = wlroots ] || error "en Arch/Artix, por ahora NekoWall solo se instala con compositores wlroots (Wayfire, sway, labwc…)."
    PAQUETES="$ARCH_COMUNES $ARCH_WLR"
fi

paso "Escritorio: $NOMBRE · paquetes con: $GESTOR · permisos con: $ROOT$( [ "$SIMULAR" = 1 ] && echo ' · MODO SIMULACIÓN')"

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
        preguntar "¿Instalarlas ahora con $ROOT pacman?" || error "sin estas dependencias NekoWall no se puede compilar."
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
            echo "      NekoWall funciona igual con imágenes."
        fi
    fi
fi

# Tema de iconos: sin ninguno (solo hicolor), los iconos del escritorio de NekoWall saldrían vacíos.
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
    preguntar "¿Instalarlas ahora con $ROOT xbps-install?" || error "sin estas dependencias NekoWall no se puede compilar."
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
FALTAN=""
for p in $COLORES; do
    if [ "$GESTOR" = pacman ]; then pacman -Qq "$p"; else xbps-query "$p"; fi >/dev/null 2>&1 || FALTAN="$FALTAN $p"
done
if [ -n "$FALTAN" ] && preguntar_no "¿Instalar también lo que hace falta para que los colores del sistema sigan al fondo? (opcional:$FALTAN)"; then
    # shellcheck disable=SC2086
    if [ "$GESTOR" = pacman ]; then hacer $ROOT pacman -S --needed $FALTAN; else hacer $ROOT xbps-install -Sy $FALTAN; fi \
        || aviso "no se pudieron instalar$FALTAN (NekoWall funciona igual sin ellos)."
fi

apuntar

if [ "$ESCRITORIO" = kde ] && [ ! -d /usr/share/plasma/wallpapers/luisbocanegra.smart.video.wallpaper.reborn ] \
   && [ ! -d "$HOME/.local/share/plasma/wallpapers/luisbocanegra.smart.video.wallpaper.reborn" ]; then
    aviso "para fondos de VÍDEO en KDE falta el plugin «Smart Video Wallpaper Reborn» (no está en los repos de Void)."
    echo "      Clic derecho en el escritorio → Configurar escritorio y fondo → Obtener nuevos complementos… → búscalo."
    echo "      Sin él, NekoWall funciona igual con imágenes."
fi

[ "$SOLO_DEPS" = 1 ] && { paso "Listo (solo dependencias)."; exit 0; }

# ── 2. Compilar ─────────────────────────────────────────────────────────────
[ -f "$DIR/go.mod" ] || error "ejecuta el script desde la carpeta del código de NekoWall."
preguntar "¿Compilar NekoWall ahora? (unos minutos la primera vez)" || { paso "Listo. Para compilar más tarde, mira el README."; exit 0; }

cd "$DIR"
# Todo lo que descarga y genera Go se queda en build/, no en tu carpeta personal.
export GOMODCACHE="$DIR/build/go/mod" GOCACHE="$DIR/build/go/cache" GOFLAGS="-modcacherw" GOTOOLCHAIN=local
paso "Compilando el núcleo…"
hacer go build -trimpath -ldflags "-s -w" -o build/nekowall ./cmd/nekowall
paso "Compilando la interfaz…"
hacer go build -trimpath -ldflags "-s -w" -o build/nekowall-gui ./cmd/nekowall-gui

# ── 3. Instalar para tu usuario ─────────────────────────────────────────────
preguntar "¿Instalar NekoWall en ~/.local/bin y añadirlo al menú?" || { paso "Compilado en $DIR (sin instalar)."; exit 0; }

BIN="$HOME/.local/bin"
APPS="$HOME/.local/share/applications"
hacer mkdir -p "$BIN" "$APPS"
hacer install -m755 build/nekowall build/nekowall-gui "$BIN/"

# El icono: si hay uno llamado «nekowall» en los temas (el que se haya puesto el usuario), ese; si no, el genérico de fondos.
ICONO=preferences-desktop-wallpaper
for d in "${XDG_DATA_HOME:-$HOME/.local/share}/icons" "$HOME/.icons" /usr/local/share/icons /usr/share/icons; do
    if [ -n "$(find "$d" \( -name nekowall.png -o -name nekowall.svg \) 2>/dev/null | head -n 1)" ]; then ICONO=nekowall; break; fi
done

DESKTOP=$(sed "s|^Exec=nekowall-gui|Exec=$BIN/nekowall-gui|; s|^Icon=.*|Icon=$ICONO|" "$DIR/packaging/nekowall.desktop")
if [ "$SIMULAR" = 1 ]; then
    echo "   [simulado] escribir $APPS/nekowall.desktop"
else
    printf '%s\n' "$DESKTOP" > "$APPS/nekowall.desktop"
fi

# Icono en el escritorio (opcional). La carpeta cambia según el idioma: «Escritorio», «Desktop»…
CARPETA_ESC=$(xdg-user-dir DESKTOP 2>/dev/null || true)
{ [ -n "$CARPETA_ESC" ] && [ "$CARPETA_ESC" != "$HOME" ]; } || CARPETA_ESC="$HOME/Desktop"
if [ -d "$CARPETA_ESC" ] && preguntar "¿Poner también un icono de NekoWall en el escritorio ($CARPETA_ESC)?"; then
    if [ "$SIMULAR" = 1 ]; then
        echo "   [simulado] escribir $CARPETA_ESC/nekowall.desktop"
    else
        printf '%s\n' "$DESKTOP" > "$CARPETA_ESC/nekowall.desktop"
        chmod +x "$CARPETA_ESC/nekowall.desktop"   # sin esto MATE y KDE lo tratan como «no confiable»
        # «De confianza»: metadata::trusted (Caja, Nautilus) y metadata::trust (pcmanfm-qt / libfm); necesita gvfs.
        if command -v gio >/dev/null 2>&1; then
            gio set "$CARPETA_ESC/nekowall.desktop" metadata::trusted true 2>/dev/null || true
            gio set "$CARPETA_ESC/nekowall.desktop" metadata::trust true 2>/dev/null || true
        fi
    fi
fi

# ── Otros gestores de fondos (se pelearían con NekoWall por el fondo) ──────────
# Waywallen, swww/awww, wpaperd, hyprpaper, mpvpaper… arrancados por el usuario: se ofrece desactivarlos
# (su línea queda comentada con una marca, así se puede volver atrás) y cerrarlos.
if [ "$ESCRITORIO" = wlroots ] || [ "$ESCRITORIO" = niri ]; then
    OTROS="waywallen swww-daemon wpaperd hyprpaper"
    INI="${XDG_CONFIG_HOME:-$HOME/.config}/wayfire.ini"
    EN_INI=""
    [ -f "$INI" ] && EN_INI=$(grep -n -i -E "^[^#]*=.*($(echo $OTROS | tr ' ' '|'))" "$INI" | grep -v "_wlr-restore\|nekowall" || true)
    AUTO_XDG=$(grep -l -i -E "^Exec=.*($(echo $OTROS | tr ' ' '|'))" "${XDG_CONFIG_HOME:-$HOME/.config}"/autostart/*.desktop 2>/dev/null | xargs -r grep -L "^Hidden=true" 2>/dev/null || true)
    EN_MARCHA=""
    # Waywallen suele ser una AppImage: se busca en la línea de órdenes, sin distinguir mayúsculas.
    pgrep -i -f waywallen >/dev/null 2>&1 && EN_MARCHA=" waywallen"
    for o in swww-daemon wpaperd hyprpaper; do pgrep -x "$o" >/dev/null 2>&1 && EN_MARCHA="$EN_MARCHA $o"; done
    if [ -n "$EN_INI$AUTO_XDG$EN_MARCHA" ]; then
        aviso "hay otro gestor de fondos que se pelearía con NekoWall:"
        [ -n "$EN_INI" ] && printf '      %s: %s\n' "$INI" "$EN_INI"
        for f in $AUTO_XDG; do echo "      $f"; done
        [ -n "$EN_MARCHA" ] && echo "      en marcha:$EN_MARCHA"
        if preguntar "¿Desactivarlo? (su línea de arranque queda comentada, se puede volver a activar)"; then
            if [ -n "$EN_INI" ] && [ "$SIMULAR" = 0 ]; then
                cp "$INI" "$INI.antes-de-nekowall"
                for n in $(printf '%s\n' "$EN_INI" | cut -d: -f1); do
                    sed -i "${n}s|^|$MARCA|" "$INI"
                done
            fi
            for f in $AUTO_XDG; do
                if [ "$SIMULAR" = 1 ]; then echo "   [simulado] Hidden=true en $f"; else printf 'Hidden=true\nX-NekoWall-Otro-Gestor=true\n' >> "$f"; fi
            done
            for o in $EN_MARCHA; do
                if [ "$o" = waywallen ]; then hacer pkill -i -f waywallen || true; else hacer pkill -x "$o" || true; fi
            done
            paso "Desactivado (copia de wayfire.ini en $INI.antes-de-nekowall)."
        fi
    fi
fi

# ── 4. Atajos ───────────────────────────────────────────────────────────────
if [ "$ESCRITORIO" = mate ]; then
    KB=org.mate.control-center.keybinding
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/nekowall/" name "'NekoWall · Selector rápido'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/nekowall/" action "'\"$BIN/nekowall-gui\" --hud'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/nekowall/" binding "'<Mod4><Alt>w'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/nekowall-peek/" name "'NekoWall · Mostrar escritorio'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/nekowall-peek/" action "'\"$BIN/nekowall\" peek'"
    hacer gsettings set "$KB:/org/mate/desktop/keybindings/nekowall-peek/" binding "'<Mod4><Alt>d'"
    ATAJOS="Meta+Alt+W abre el selector y Meta+Alt+D muestra los iconos con un vídeo de fondo (ya funcionan)."
    # Caja no puede enseñar sus iconos encima de un vídeo: se ofrecen los de NekoWall. Solo una vez (al actualizar se respeta
    # lo que el usuario tenga puesto) y solo si tiene iconos en el escritorio.
    PREGUNTADO="$(dirname "$REGISTRO")/iconos-mate"
    if [ ! -f "$PREGUNTADO" ] && [ "$(gsettings get org.mate.background show-desktop-icons 2>/dev/null)" = true ]; then
        echo "   Con un vídeo de fondo, los iconos de Caja quedan tapados. NekoWall puede dibujarlos encima, iguales y en el mismo sitio."
        if preguntar "¿Usar los iconos de NekoWall? (se cambia en Ajustes cuando quieras)"; then
            hacer "$BIN/nekowall" mate-desktop-icons on --gui "$BIN/nekowall-gui" || aviso "no se pudieron activar; puedes hacerlo en Ajustes → Iconos del escritorio."
        fi
        hacer mkdir -p "$(dirname "$PREGUNTADO")"
        hacer touch "$PREGUNTADO"
    fi
elif [ "$ESCRITORIO" = x11 ]; then
    # Arranque al iniciar sesión y atajos: en los ajustes de XFCE o LXQt, o en el archivo del gestor de ventanas.
    hacer "$BIN/nekowall" x11-shortcut --gui "$BIN/nekowall-gui" || aviso "no se pudo registrar el atajo; hazlo en Ajustes → «Registrar atajo»."
    ATAJOS="Meta+Alt+W abre el selector. En XFCE y LXQt, Meta+Alt+D muestra los iconos con un vídeo de fondo."
elif [ "$ESCRITORIO" = wlroots ]; then
    # Arranque al iniciar sesión (autostart XDG y, en Wayfire, sway y labwc, su archivo) y atajo Meta+Alt+W.
    hacer "$BIN/nekowall" wlr-shortcut --gui "$BIN/nekowall-gui"
    ATAJOS="En Wayfire, sway y labwc, Meta+Alt+W abre el selector. En Hyprland y river añade el atajo a mano (docs/DETALLES.md)."
elif [ "$ESCRITORIO" = niri ]; then
    # ~/.config/niri/nekowall.kdl: atajo Meta+Alt+W y restaurar el fondo de vídeo al iniciar sesión.
    hacer "$BIN/nekowall" niri-shortcut --gui "$BIN/nekowall-gui"
    ATAJOS="Meta+Alt+W abre el selector (niri ya lo está usando)."
else
    command -v kbuildsycoca6 >/dev/null 2>&1 && hacer kbuildsycoca6 >/dev/null 2>&1 || true
    ATAJOS="Cierra sesión y vuelve a entrar una vez para que KDE active Meta+Alt+W (selector)."
fi

# ── Fin ─────────────────────────────────────────────────────────────────────
echo
if [ "$SIMULAR" = 1 ]; then paso "Simulación terminada: no se ha instalado ni cambiado nada."; exit 0; fi
paso "NekoWall instalado."
echo "   • Ábrelo desde el menú (NekoWall) o con:  $BIN/nekowall-gui"
echo "   • $ATAJOS"
echo "   • Primer paso: «Añadir carpeta…» con tus fondos."
case ":$PATH:" in *":$BIN:"*) ;; *) aviso "$BIN no está en tu PATH: para usar «nekowall» en la terminal, añádelo a tu ~/.bashrc." ;; esac
