#!/bin/sh
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
# Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall
# desinstalar.sh — quita NekoWall sin dejar restos: el fondo que dejó puesto (vuelve el que tenía el escritorio antes o,
# si no se sabe, el predeterminado), el programa, el arranque y los atajos, sus ajustes, la biblioteca, las cachés,
# SteamCMD con tu sesión de Steam y los paquetes que instaló install.sh (los que ya tenías, no). Tus fondos (la carpeta
# nekowallpapers y las que añadiste) no se tocan.
#
#   ./desinstalar.sh                 (o nekowall-desinstalar, si lo instalaste) pregunta antes de empezar
#   ./desinstalar.sh --keep-packages deja los paquetes que instaló install.sh
#   ./desinstalar.sh --yes  (-y)     sin preguntas
#   ./desinstalar.sh --dry-run       muestra lo que haría, sin quitar ni cambiar nada
#   ./desinstalar.sh --help  (-h)    muestra esta ayuda
#
# Sirve para NekoWall instalado con install.sh, la versión precompilada y la portable (en esta solo quita lo que dejó
# en el escritorio y su carpeta «datos»).

set -eu

DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SI=0
SIMULAR=0
PAQUETES=1
for a in "$@"; do
    case "$a" in
        --yes|-y|--si|--sí) SI=1 ;;
        --dry-run|--simular) SIMULAR=1 ;;
        --keep-packages|--conservar-paquetes) PAQUETES=0 ;;
        --uninstall|--desinstalar) ;;     # (llega así desde install.sh --uninstall)
        -h|--help|--ayuda) sed -n '4,16p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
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

# borrar_seccion ARCHIVO GRUPO: quita «[GRUPO]» y sus claves de un archivo .ini (p. ej. el atajo de KDE).
borrar_seccion() {
    [ -f "$1" ] && grep -qxF "[$2]" "$1" || return 0
    if [ "$SIMULAR" = 1 ]; then echo "   [simulado] quitar [$2] de $1"; return 0; fi
    awk -v g="[$2]" '/^\[/ { fuera = ($0 == g) } !fuera' "$1" > "$1.nekowall-tmp" && mv "$1.nekowall-tmp" "$1"
}

# borrar_grupos ARCHIVO TEXTO: quita de un .ini los grupos cuyo nombre contiene TEXTO.
borrar_grupos() {
    [ -f "$1" ] && grep -qF "$2" "$1" || return 0
    if [ "$SIMULAR" = 1 ]; then echo "   [simulado] quitar los grupos $2 de $1"; return 0; fi
    awk -v t="$2" '/^\[/ { fuera = (index($0, t) > 0) } !fuera' "$1" > "$1.nekowall-tmp" && mv "$1.nekowall-tmp" "$1"
}

# limpiar_wayfire ARCHIVO: deja wayfire.ini como estaba antes de NekoWall, sin ningún comentario suyo:
#  - quita sus claves (arranque, iconos del escritorio y atajo);
#  - las líneas que comentó: el escritorio de pcmanfm-qt (iconos) vuelve siempre; otro gestor de fondos, si el usuario
#    quiere; si no, se queda desactivado con un «#» normal, sin el texto de NekoWall;
#  - las secciones que quedaron vacías ([autostart], [command]) y las líneas en blanco del final;
#  - la copia «wayfire.ini.antes-de-nekowall» que hizo install.sh.
limpiar_wayfire() {
    [ -f "$1" ] || return 0
    if grep -qF "$MARCA" "$1"; then
        if preguntar "NekoWall desactivó otro gestor de fondos en wayfire.ini. ¿Volver a activarlo?"; then
            hacer sed -i "s|^$MARCA||" "$1"
        else
            hacer sed -i "s|^$MARCA|# |" "$1"
        fi
    fi
    if [ "$SIMULAR" = 1 ]; then
        echo "   [simulado] quitar de $1 las claves y los comentarios de NekoWall y las secciones vacías"
    else
        awk -v marca="$MARCA_ICONOS" '
            index($0, marca) == 1 { $0 = substr($0, length(marca) + 1) }
            /^[[:space:]]*(nekowall|nekowall_desktop|binding_nekowall|command_nekowall)[[:space:]]*=/ { next }
            /^[[:space:]]*\[/ { soltar(); cab = $0; hay = 1; n = 0; next }
            hay { buf[++n] = $0; next }
            { blancos($0) }
            function blancos(l) { if (l ~ /^[[:space:]]*$/) { pend++ } else { while (pend > 0) { print ""; pend-- } print l } }
            function soltar(  i, lleno) {
                if (!hay) return
                for (i = 1; i <= n; i++) if (buf[i] !~ /^[[:space:]]*$/) lleno = 1
                if (lleno) { blancos(cab); for (i = 1; i <= n; i++) blancos(buf[i]) }
                hay = 0
            }
            END { soltar() }
        ' "$1" > "$1.nekowall-tmp" && cat "$1.nekowall-tmp" > "$1" && rm -f "$1.nekowall-tmp"
    fi
    [ -f "$1.antes-de-nekowall" ] && hacer rm -f "$1.antes-de-nekowall"
    return 0
}

[ "$(id -u)" = 0 ] && error "no lo ejecutes como root: NekoWall está instalado para tu usuario (se pedirá sudo/doas para quitar paquetes)."

BIN="$HOME/.local/bin"
CONF="${XDG_CONFIG_HOME:-$HOME/.config}"
DATOS="${XDG_DATA_HOME:-$HOME/.local/share}"
CACHE="${XDG_CACHE_HOME:-$HOME/.cache}"
REGISTRO="$DATOS/nekowall/instalador/paquetes"
MARCA="# nekowall (desactivado: otro gestor de fondos): "
MARCA_ICONOS="# nekowall (desactivado mientras se usan los iconos de NekoWall): "   # internal/wlr/pcmanfm.go (offMark)
PLUGIN_VIDEO=luisbocanegra.smart.video.wallpaper.reborn

# Los programas: junto a este script (precompilada, portable o código) o en ~/.local/bin.
CLI=""
GUI=""
for d in "$DIR/bin" "$DIR" "$BIN" "$DIR/build"; do
    [ -z "$CLI" ] && [ -x "$d/nekowall" ] && CLI="$d/nekowall"
    [ -z "$GUI" ] && [ -x "$d/nekowall-gui" ] && GUI="$d/nekowall-gui"
done

# La versión portable (un archivo «portable» junto a los programas) guarda lo suyo en su carpeta «datos».
PORTABLE=""
[ -f "$DIR/portable" ] && PORTABLE="$DIR"

# Gestor de paquetes y permisos (solo para quitar lo que instaló install.sh).
GESTOR=""
if command -v xbps-install >/dev/null 2>&1; then GESTOR=xbps
elif command -v pacman >/dev/null 2>&1; then GESTOR=pacman
elif command -v apt-get >/dev/null 2>&1 && command -v dpkg-query >/dev/null 2>&1; then GESTOR=apt
fi
ROOT=sudo
if command -v doas >/dev/null 2>&1 && { [ -e /etc/doas.conf ] || ! command -v sudo >/dev/null 2>&1; }; then ROOT=doas; fi
instalados() {
    case "$GESTOR" in
        pacman) pacman -Qq ;;
        apt) dpkg-query -W -f='${db:Status-Abbrev} ${Package}\n' | awk '$1 == "ii" { print $2 }' ;;
        xbps) xbps-query -l | awk '{print $2}' | sed 's/-[^-]*$//' ;;
    esac | LC_ALL=C sort -u
}

# ── Paquetes ────────────────────────────────────────────────────────────────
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
    elif [ "$GESTOR" = apt ]; then
        # Los que dependen de cada uno (Depends y Pre-Depends: los que apt quitaría con él; las recomendaciones, no).
        while read -r p; do
            echo "$p $(apt-cache rdepends --installed --no-recommends --no-suggests --no-conflicts --no-breaks --no-replaces \
                       --no-enhances "$p" 2>/dev/null | sed -n '3,$s/^[ |]*//p' | sed 's/:.*//' | tr '\n' ' ')"
        done < "$1"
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
        [ -s "$REGISTRO" ] || [ "$GESTOR" != xbps ] || aviso "si instalaste NekoWall con una versión anterior, no quedó apuntado qué paquetes añadió: quítalos a mano si quieres."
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
    case "$GESTOR" in pacman) QUITA=pacman ;; apt) QUITA=apt-get ;; *) QUITA=xbps-remove ;; esac
    if preguntar "¿Quitarlos con $ROOT $QUITA?"; then
        LISTA=$(cat "$T/quitar")
        if [ "$GESTOR" = apt ]; then
            # Antes, un ensayo: si apt quisiera llevarse algo que no está en la lista, no se quita nada.
            # shellcheck disable=SC2086
            FUERA=$(LC_ALL=C apt-get -s remove $LISTA 2>/dev/null | awk '/^Remv /{print $2}' | sed 's/:.*//' \
                    | LC_ALL=C sort -u | LC_ALL=C comm -23 - "$T/quitar")
            if [ -n "$FUERA" ]; then
                aviso "apt quitaría también paquetes que no instaló NekoWall ($(echo $FUERA)): no se ha borrado ninguno."
                rm -rf "$T"; return 0
            fi
            # shellcheck disable=SC2086
            hacer $ROOT apt-get remove -y $LISTA || { aviso "apt-get no pudo quitarlos."; rm -rf "$T"; return 0; }
        elif [ "$GESTOR" = pacman ]; then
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
        paso "Se quedan. Puedes volver a lanzar el desinstalador cuando quieras."
    fi
    rm -rf "$T"
}

# ── Desinstalar ─────────────────────────────────────────────────────────────
if [ -n "$PORTABLE" ]; then
    preguntar "¿Quitar NekoWall portable? Se quita lo que dejó en el escritorio y se borran su carpeta «datos» (ajustes, biblioteca, cachés, SteamCMD y tu sesión de Steam). Tus fondos se quedan." || exit 0
else
    preguntar "¿Desinstalar NekoWall? Se borran el programa, sus ajustes, la biblioteca, las cachés, SteamCMD y tu sesión de Steam. Tus fondos se quedan." || exit 0
fi

# 1. El fondo que dejó puesto, los vídeos y los iconos del escritorio.
paso "Quitando el fondo de NekoWall…"
if [ -n "$CLI" ]; then
    hacer "$CLI" desktop-reset --uninstall || aviso "no se pudo quitar el fondo: elige otro en los ajustes de tu escritorio."
else
    aviso "no encuentro el programa nekowall: el fondo que puso se queda (cámbialo en los ajustes de tu escritorio)."
fi
paso "Deteniendo NekoWall…"
# (Los patrones empiezan por el programa: no alcanzan a un editor o una terminal que tenga «nekowall» en su orden.)
# Versión portable: solo los programas de su carpeta (si también está instalado, el instalado sigue en marcha).
if [ -n "$PORTABLE" ]; then
    DE_AQUI=$(printf '%s' "$PORTABLE" | sed 's/[][\.*^$+?(){}|]/\\&/g')
    hacer pkill -f "^$DE_AQUI/nekowall(-gui)?( |\$)" || true
else
    hacer pkill -f '^[^ ]*nekowall _(wlr|niri|mate|x11)-video' || true
    hacer pkill -f '^[^ ]*nekowall-gui( |$)' || true
fi
hacer pkill -f '^[^ ]*mpvpaper .*input-ipc-server=.*nekowall' || true
hacer pkill -f '^[^ ]*xwinwrap .*input-ipc-server=.*nekowall' || true
hacer pkill -f '^[^ ]*steamcmd' -U "$(id -u)" 2>/dev/null || true
for f in "$CONF"/pcmanfm-qt/*/settings.conf; do
    if grep -q '^Wallpaper=.*nekowall/transparente\.svg' "$f" 2>/dev/null; then
        hacer sed -i 's|^Wallpaper=.*nekowall/transparente\.svg.*|Wallpaper=|; s|^WallpaperMode=.*|WallpaperMode=none|' "$f"
        pgrep -f 'pcmanfm-qt.*--desktop' >/dev/null 2>&1 && hacer pcmanfm-qt --wallpaper-mode none || true
    fi
done
if [ -n "$CLI" ]; then
    # Si los colores del sistema siguen al fondo, vuelven el tema y los iconos de antes.
    ! grep -q '^on=1' "$CONF/nekowall/colors.conf" 2>/dev/null || hacer "$CLI" colors off \
        || aviso "no se pudo volver al tema anterior: elígelo en los ajustes de tu escritorio."
    # (los de XFCE y LXQt devuelven los iconos del escritorio; si hay algún aviso, no importa)
    for e in x11 wlr mate; do
        [ "$("$CLI" $e-desktop-icons status 2>/dev/null)" = on ] && hacer "$CLI" $e-desktop-icons off --gui "${GUI:-nekowall-gui}" || true
    done
fi

# 2. Arranque y atajos.
paso "Quitando el arranque y los atajos…"
[ -z "$CLI" ] || hacer "$CLI" x11-shortcut --remove || true      # XFCE, LXQt, i3, Openbox, sway, labwc…
for f in nekowall-x11 nekowall-fondo nekowall-escritorio nekowall-video nekowall; do
    f="$CONF/autostart/$f.desktop"
    [ -f "$f" ] || continue
    # La portable solo quita los suyos (los que apuntan a su carpeta), no los de un NekoWall instalado.
    if [ -z "$PORTABLE" ] || grep -qF "$PORTABLE/" "$f"; then hacer rm -f "$f"; fi
done
limpiar_wayfire "$CONF/wayfire.ini"
# El miniaturizador de los AppImage (iconos en el gestor de archivos). La portable, solo si es el suyo.
MINI="$DATOS/thumbnailers/nekowall-appimage.thumbnailer"
if [ -f "$MINI" ] && { [ -z "$PORTABLE" ] || grep -qF "$PORTABLE/" "$MINI"; }; then
    hacer rm -f "$MINI"
    [ "$SIMULAR" = 1 ] || rmdir "$DATOS/thumbnailers" 2>/dev/null || true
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
borrar_seccion "$CONF/kglobalshortcutsrc" nekowall.desktop      # el atajo de KDE (Plasma 5 y 6)
borrar_seccion "$CONF/kglobalshortcutsrc" "services][nekowall.desktop"

# Versión portable: no instaló nada fuera de su carpeta (ni programas ni paquetes); sus datos están dentro. En KDE,
# solo el fondo de escenas en vivo, que copia a la carpeta de Plasma al poner una escena (con la marca
# .nekowall-portable: el que instaló install.sh no se toca).
if [ -n "$PORTABLE" ]; then
    ESC_DIR="$HOME/.local/share/plasma/wallpapers/org.nekowall.escena"
    if [ -f "$ESC_DIR/.nekowall-portable" ]; then
        if ! grep -qs "^wallpaperplugin=org.nekowall.escena\$" "$CONF/plasma-org.kde.plasma.desktop-appletsrc" \
           || preguntar_no "Tu fondo de KDE sigue siendo una escena de NekoWall: si lo quitas, el escritorio se queda sin fondo hasta que elijas otro. ¿Quitarlo igualmente?"; then
            hacer rm -rf "$ESC_DIR"
            borrar_grupos "$CONF/plasma-org.kde.plasma.desktop-appletsrc" "[Wallpaper][org.nekowall.escena]"
            if command -v dbus-send >/dev/null 2>&1; then
                hacer dbus-send --session --dest=org.kde.KWin /Scripting org.kde.kwin.Scripting.unloadScript \
                    string:nekowall-raton 2>/dev/null || true
            fi
        fi
    fi
    paso "Borrando los ajustes, la biblioteca, las cachés y SteamCMD de la versión portable…"
    if [ -d "$PORTABLE/datos" ]; then hacer chmod -R u+w "$PORTABLE/datos"; hacer rm -rf "$PORTABLE/datos"; fi
    hacer rm -rf "${XDG_RUNTIME_DIR:-${TMPDIR:-/tmp}}/nekowall"
    echo
    if [ "$SIMULAR" = 1 ]; then paso "Simulación terminada: no se ha quitado ni cambiado nada."; exit 0; fi
    paso "NekoWall portable quitado. Tus fondos siguen en $PORTABLE/nekowallpapers."
    echo "   Ya puedes borrar la carpeta $PORTABLE (guarda antes nekowallpapers si quieres conservar los fondos)."
    exit 0
fi

# 3. El programa.
paso "Borrando el programa…"
hacer rm -f "$BIN/nekowall" "$BIN/nekowall-gui" "$BIN/nekowall-desinstalar" "$DATOS/applications/nekowall.desktop" "$DATOS/kglobalaccel/nekowall.desktop"
[ "$SIMULAR" = 1 ] || rmdir "$DATOS/kglobalaccel" 2>/dev/null || true
ESC=$(xdg-user-dir DESKTOP 2>/dev/null || true)
{ [ -n "$ESC" ] && [ "$ESC" != "$HOME" ]; } || ESC="$HOME/Desktop"
grep -q '^Exec=.*nekowall-gui' "$ESC/nekowall.desktop" 2>/dev/null && hacer rm -f "$ESC/nekowall.desktop"
command -v kbuildsycoca6 >/dev/null 2>&1 && hacer kbuildsycoca6 >/dev/null 2>&1 || true
# Lo compilado en la carpeta del código: esta, si es la del código, y la que apuntó install.sh al instalar.
for c in "$DIR" "$(cat "$(dirname "$REGISTRO")/codigo" 2>/dev/null || true)"; do
    [ -n "$c" ] && [ -f "$c/go.mod" ] && grep -q '^module github.com/LostXXI/nekowall' "$c/go.mod" || continue
    for d in build target app/build; do
        # (la versión de Go que se descarga para compilar queda de solo lectura: sin chmod, rm no puede borrarla)
        [ ! -d "$c/$d" ] || { hacer chmod -R u+w "$c/$d"; hacer rm -rf "$c/$d"; }
    done
    [ "$c" = "$DIR" ] || CODIGO="$c"
done
hacer rm -f "$(dirname "$REGISTRO")/codigo"

hacer rm -f "$(dirname "$REGISTRO")/iconos-mate"
if [ -f "$(dirname "$REGISTRO")/matugen" ]; then      # el matugen que descargó install.sh (Debian)
    hacer rm -f "$(cat "$(dirname "$REGISTRO")/matugen")" "$(dirname "$REGISTRO")/matugen"
fi
# El fondo de escenas en vivo de KDE (lo instala install.sh). Si es el fondo puesto, Plasma se quedaría sin fondo: el
# paso 1 ya lo cambió por el original (desktop-reset); si no pudo, se pregunta.
ESC_DIR="$HOME/.local/share/plasma/wallpapers/org.nekowall.escena"
if [ -d "$ESC_DIR" ]; then
    if ! grep -qs "^wallpaperplugin=org.nekowall.escena\$" "$CONF/plasma-org.kde.plasma.desktop-appletsrc" \
       || preguntar_no "Tu fondo de KDE sigue siendo una escena de NekoWall: si lo quitas, el escritorio se queda sin fondo hasta que elijas otro. ¿Quitarlo igualmente?"; then
        hacer rm -rf "$ESC_DIR"
        borrar_grupos "$CONF/plasma-org.kde.plasma.desktop-appletsrc" "[Wallpaper][org.nekowall.escena]"
        # El script que le cuenta el ratón al fondo se va con la última escena; por si plasmashell se cerró de golpe y
        # quedó cargado en KWin (no está en su configuración: solo en marcha).
        if command -v dbus-send >/dev/null 2>&1; then
            hacer dbus-send --session --dest=org.kde.KWin /Scripting org.kde.kwin.Scripting.unloadScript \
                string:nekowall-raton 2>/dev/null || true
        fi
    fi
fi
if [ -f "$(dirname "$REGISTRO")/plugin-video" ]; then  # el plugin de vídeo de KDE que instaló install.sh
    PLUGIN_DIR=$(cat "$(dirname "$REGISTRO")/plugin-video")
    # Si el fondo de KDE lo sigue usando (no se pudo cambiar), al quitarlo el escritorio se quedaría sin fondo.
    # (en la simulación el paso 1 no ha quitado el vídeo, pero lo habría hecho)
    if { [ "$SIMULAR" = 1 ] && [ -n "$CLI" ]; } || ! grep -qs "^wallpaperplugin=$PLUGIN_VIDEO\$" "$CONF/plasma-org.kde.plasma.desktop-appletsrc" \
       || preguntar_no "Tu fondo de KDE sigue siendo un vídeo: si quitas el plugin, el escritorio se queda sin fondo hasta que elijas otro. ¿Quitarlo igualmente?"; then
        case "$PLUGIN_DIR" in */plasma/wallpapers/"$PLUGIN_VIDEO") hacer rm -rf "$PLUGIN_DIR" ;; esac
        hacer rm -f "$(dirname "$REGISTRO")/plugin-video"
        # Y sus ajustes, que Plasma guarda aunque el plugin ya no esté (la lista de vídeos…).
        borrar_grupos "$CONF/plasma-org.kde.plasma.desktop-appletsrc" "[Wallpaper][$PLUGIN_VIDEO]"
    else
        paso "El plugin de vídeo se queda. Cuando cambies el fondo, vuelve a ejecutar el desinstalador para quitarlo."
    fi
fi

# 4. Los paquetes que trajo install.sh.
if [ "$PAQUETES" = 1 ] && [ -n "$GESTOR" ]; then
    desinstalar_paquetes
elif [ -s "$REGISTRO" ]; then
    paso "Los paquetes que instaló install.sh se quedan (--keep-packages)."
fi

# 5. Sus datos: ajustes, biblioteca, cachés (miniaturas, Workshop, Steam), SteamCMD y la sesión de Steam.
paso "Borrando ajustes, biblioteca, cachés y SteamCMD…"
RUNTIME="${XDG_RUNTIME_DIR:-${TMPDIR:-/tmp}}/nekowall"
hacer rm -rf "$CONF/nekowall" "$CACHE/nekowall" "$RUNTIME"
if [ -d "$DATOS/nekowall" ]; then
    hacer chmod -R u+w "$DATOS/nekowall"       # (SteamCMD deja archivos de solo lectura)
    # Si quedó un paquete o el plugin de vídeo, su registro hace falta para quitarlos otro día.
    if [ -f "$REGISTRO" ] || [ -f "$(dirname "$REGISTRO")/plugin-video" ]; then
        hacer find "$DATOS/nekowall" -mindepth 1 -maxdepth 1 ! -name instalador -exec rm -rf {} +
    else
        hacer rm -rf "$DATOS/nekowall"
    fi
fi

echo
if [ "$SIMULAR" = 1 ]; then paso "Simulación terminada: no se ha quitado ni cambiado nada."; exit 0; fi
paso "NekoWall desinstalado. Tus fondos siguen en su sitio."
[ ! -f "$DIR/go.mod" ] || echo "   El código sigue en $DIR: bórralo cuando quieras."
[ -z "${CODIGO:-}" ] || echo "   El código sigue en $CODIGO: bórralo cuando quieras."
exit 0
