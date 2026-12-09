# WLSelector · Detalles

Todo lo que no hace falta para instalar WLSelector con `./install.sh`: funciones, instalación manual,
uso desde la terminal y notas de desarrollo. Para instalar, mira el [README](../README.md).

## Funciones

- **Selector rápido** (`Meta+Alt+W`): vídeos en un carrusel horizontal (←/→) e imágenes en uno vertical (↑/↓);
  Enter aplica, F marca favorito, Esc cierra. Fondo de cristal desenfocado e ilustración opcional.
- **Biblioteca**: búsqueda, filtros (animados / estáticos / favoritos), orden, miniaturas en caché,
  importar archivos o carpetas (también arrastrando), quitar con «deshacer». Los archivos **no se copian**
  ni se modifican: se indexan donde están.
- **Varias pantallas**: cada pantalla tiene su fondo. Por defecto se aplica en la pantalla de la ventana
  (el selector se abre en la pantalla del ratón); la tecla **P** del selector o la lista «Esta pantalla /
  Pantalla N / Todas» de la biblioteca eligen otra. En MATE se compone una imagen para todo el escritorio
  (Caja solo admite una) y hay un reproductor de vídeo por pantalla, cada uno con su propia pausa. En KDE
  se cambia el escritorio de Plasma de esa pantalla. *Probado con dos pantallas en KDE (equipo real) y
  en MATE (máquina virtual).*
- **Carpetas vigiladas**: las carpetas añadidas se revisan al abrir WLSelector y, mientras está abierto, al
  cambiar: lo que copies aparece solo y lo que borres desaparece. Lo que quitas a mano no vuelve.
- **Carpetas de la biblioteca** (*Ajustes → Biblioteca*): la lista de carpetas con cuántos fondos tiene cada una, para
  abrirlas, añadir otra o quitarla. Quitar una carpeta la deja de revisar y quita sus fondos de la biblioteca (los
  archivos no se tocan; los que también están en otra carpeta añadida se quedan).
- **Gestor de archivos** (*Ajustes → Biblioteca*): con cuál se abren las carpetas desde WLSelector (botones «Abrir» y
  «Mostrar en la carpeta», y las carpetas de los iconos del escritorio). «Automático» usa el predeterminado del sistema;
  la lista son los gestores instalados (los programas que abren carpetas y se presentan como gestor de archivos).
- **Carpeta propia**: `WLSelector` dentro de la carpeta de Imágenes (`XDG_PICTURES_DIR`, normalmente
  `~/Pictures`; quien venía de NekoWall sigue con la suya, `nekowallpapers`). Se crea la primera vez y se vigila
  siempre; el botón **Mis fondos** la abre. Si la dejas de
  vigilar (`wlselector folders --forget …`), no se vuelve a crear.
- **Workshop**: busca en [Wallhaven](https://wallhaven.cc) (API pública, sin cuenta ni clave) por texto o
  etiqueta, con orden (populares, recientes, top del mes, aleatorio), categorías (anime, general, personas) y
  «Para mi pantalla» (tu resolución o más). El panel de cada fondo muestra la imagen grande, sus etiquetas
  (clic = buscar esa etiqueta), autor y enlace a Wallhaven. Las descargas se guardan como
  `<carpeta propia>/wallhaven-<id>.jpg|png` (mientras bajan, como archivo oculto `.part`) y aparecen solas en la
  biblioteca; «Descargar y aplicar» lo pone de fondo al terminar. **Siempre solo contenido apto (SFW)**, sin
  opción para cambiarlo. No se conecta a internet hasta que abres la página. Para que vaya rápido: las búsquedas se
  guardan en `~/.cache/wlselector/busquedas` (repetir una búsqueda es instantáneo; «Recientes» caduca a los 15 min
  y «Aleatorio» no se guarda), la página siguiente se pide por adelantado, las miniaturas se guardan en
  `~/.cache/wlselector/workshop` (máx. 200 MB) y si Wallhaven falla (502/503) se reintenta cada medio segundo.
  **Cada día a las 23:59** se borran las búsquedas y las miniaturas guardadas (si WLSelector estaba cerrado, al
  abrirlo). Las descargas no se tocan.
- **Descargar con enlace** (botón azul en la cabecera de la Biblioteca): descarga un fondo desde un enlace (YouTube, Reddit, X, Vimeo, una página
  con un vídeo incrustado o un enlace directo a un vídeo o imagen) con **yt-dlp**. La ventana tiene la vista
  previa fija a la izquierda (miniatura y, con ▶, el vídeo en baja calidad sin descargarlo; necesita
  `qt6-multimedia`) y a la derecha los formatos de menor a mayor, con el de tu pantalla ya marcado. Por cada
  altura se elige el formato más liviano de reproducir entre los que tu gráfica decodifica (H.264, luego VP9; AV1
  solo si no hay otro), y cada formato dice si tu gráfica lo decodifica. Se
  descarga a la carpeta propia, sin audio salvo que marques **Con audio** (la casilla aparece si el sitio tiene
  sonido y recuerda lo último elegido; con yt-dlp se le añade el mejor audio, en AAC si existe para que quepa en el
  MP4). Si el sitio da una sola versión, WLSelector ofrece versiones más
  pequeñas convirtiendo el vídeo tras descargarlo. MoeWalls no se puede analizar (su botón de descarga usa un
  código propio): descarga en su web y arrastra el archivo. También: `wlselector-gui --link=<enlace>` abre esa ventana con el enlace ya analizado.
- **Fondos oficiales de neko-void**: en neko-void, `/usr/share/backgrounds` (paquete `neko-backgrounds`) se
  vincula sola la primera vez. Si la quitas, no vuelve.
- **Vídeos grandes o en un formato que tu gráfica no decodifica**: al importar un vídeo mayor que tu pantalla (p. ej. 4K)
  o en un formato que tu gráfica no decodifica (p. ej. AV1 en una Intel UHD 620) ofrece crear una copia junto al
  original: a tu resolución (30 o 60 fps) o del mismo tamaño, y en el formato que elijas entre los que tu gráfica
  decodifica (ver [Tu equipo y los vídeos](#tu-equipo-y-los-vídeos)). También desde clic derecho → «Optimizar para mi
  pantalla…».
- **Imágenes grandes**: las imágenes más grandes que tu pantalla muestran el botón **Ajustar** (también en
  clic derecho → «Ajustar a mi pantalla»). Crea una copia recortada al tamaño exacto de la pantalla más grande
  (como la muestra el escritorio: escalada hasta cubrirla y centrada), en JPG de máxima calidad, p. ej.
  `fondo (1920x1080).jpg`, junto al original (o en la carpeta propia si la del original es del sistema). La biblioteca
  usa la copia, conserva el favorito y, si era el fondo puesto, lo cambia por la copia. El original no se borra.
  Ejemplo medido: 1915×2456 PNG de 10,1 MB → 1,7 MB (SSIM 0,979) en 0,7 s.
- **Ajustar vídeos**: los vídeos también tienen **Ajustar**, con la misma ventana (la vista previa muestra un
  fotograma): mover, escala, estirar y relleno desenfocado o negro. Crea `vídeo (1920x1080).mp4` junto al original con
  ese encuadre en cada fotograma, el audio tal cual, los fps del vídeo (hasta 60) y el formato que mejor decodifica tu
  gráfica. Como con las imágenes, se parte siempre del original y la copia anterior se borra. En equipos con gráfica
  antigua sale a 720p y 30 fps como mucho.
- **Ahorro**: pausa del vídeo con ventanas maximizadas / activas / visibles y con batería baja.
- **Sonido de los vídeos** (*Ajustes → Vídeo*, o `wlselector video-settings --sound on --volume 40`): apagado por
  defecto. Encendido, el vídeo de fondo suena con ese volumen y se calla cuando el vídeo se pausa. En KDE lo aplica el
  plugin de vídeo (sus opciones `MuteMode` y `Volume`); en X11, MATE, niri y wlroots, mpv, y los cambios llegan al
  momento por su socket (sin reiniciar el vídeo).
- **Colores del sistema según el fondo** (opcional; *Ajustes → Colores del sistema* o `wlselector colors on`): mira
  [cómo funciona](#colores-del-sistema-según-el-fondo).
- **CLI** (`wlselector`) para usar todo desde la terminal o desde scripts.
- Cerrado no ocupa memoria: no deja procesos en segundo plano.

## Opciones de install.sh

`--dry-run` (muestra lo que haría sin tocar nada) · `--kde` / `--mate` / `--xfce` / `--lxqt` / `--x11` / `--niri` / `--wlroots` (forzar escritorio) ·
`--deps-only` (solo dependencias) · `--uninstall` (desinstalar) · `--yes` o `-y` (sin preguntas) · `--help`. Los nombres en español de
versiones anteriores (`--simular`, `--solo-dependencias`, `--si`) siguen funcionando. Usa `sudo` o `doas` solo para instalar paquetes; no lo
ejecutes como root.

## Instalación manual

Solo si no quieres usar `./install.sh` o no estás en Void (cambia `xbps-install` por el instalador de tu
distribución; los nombres de paquetes pueden variar).

### Instalar en KDE Plasma

#### 1. Dependencias

```bash
sudo xbps-install -S git go gcc pkg-config qt6-base-devel qt6-declarative-devel qt6-svg \
    qt6-wayland layer-shell-qt kf6-qqc2-desktop-style \
    ffmpeg6 glib qt6-multimedia libkf6screen yt-dlp
```

En **Debian 13**:

```bash
sudo apt install git golang-go build-essential pkgconf qt6-base-dev qt6-declarative-dev qt6-svg-plugins \
    qml6-module-qtquick qml6-module-qtquick-controls qml6-module-qtquick-templates qml6-module-qtquick-layouts \
    qml6-module-qtquick-window qml6-module-qtquick-dialogs qml6-module-qtquick-effects qml6-module-qtqml-workerscript \
    qml6-module-qtcore xdg-utils ffmpeg libglib2.0-bin yt-dlp \
    qt6-wayland qml6-module-org-kde-layershell qml6-module-org-kde-desktop qml6-module-qtmultimedia libkscreen-bin
```

Su Go es el 1.24 y WLSelector necesita el 1.25: si `go build` se queja de la versión, compila con `GOTOOLCHAIN=go1.25.14 go build …`
y Go descarga esa versión solo para compilar. Debian trae Qt 6.8: las sombras que en Qt 6.9 se dibujan con `RectangularShadow` se hacen ahí con
`MultiEffect` (`app/qml/Sombra.qml` elige solo).

Para vídeo en KDE, mira [el plugin](../README.md#paso-4--solo-kde-cierra-sesión-y-vuelve-a-entrar) en el README.

#### 2. Compilar e instalar

Ver [Compilar](#compilar-todos-los-escritorios) e [Instalar el programa](#instalar-el-programa-todos-los-escritorios).

#### 3. Atajo Meta+Alt+W

El acceso del menú ya lleva el atajo: **cierra sesión y vuelve a entrar** una vez para que KDE lo active.
Para cambiarlo: *Ajustes del sistema → Teclado → Atajos → WLSelector*.

- En **Plasma 6.3** (Debian 13) los colores del sistema funcionan, pero las ventanas que ya están abiertas (WLSelector, Dolphin…)
  muestran el color de énfasis del cambio anterior hasta el siguiente: es cosa de esa versión de Plasma (en la 6.8 cambian al
  momento). Plasma 6.3 tampoco guarda `AccentColor` en `kdeglobals`: mezcla el énfasis en los colores del esquema.
- *Probado en una máquina virtual con Debian 13.8 (Plasma 6.3.6, Qt 6.8.2, KF 6.13, Go 1.24.4 → 1.25.14): `./install.sh`
  (apt, matugen descargado), imagen, vídeo con Smart Video Wallpaper Reborn 2.17, selector (sombras con `MultiEffect`),
  Meta+Alt+W tras reiniciar, colores del sistema y `./install.sh --uninstall` (quitó los 55 paquetes que puso, y nada más).*

### Instalar en MATE

#### 1. Dependencias

```bash
sudo xbps-install -S git go gcc pkg-config qt6-base-devel qt6-declarative-devel qt6-svg \
    ffmpeg6 glib mpv xwinwrap xprop xdotool xrandr wmctrl qt6-multimedia yt-dlp
```

(En neko-void usa `doas` en lugar de `sudo` si así lo elegiste al instalar.)

#### 2. Compilar e instalar

Ver [Compilar](#compilar-todos-los-escritorios) e [Instalar el programa](#instalar-el-programa-todos-los-escritorios).

#### 3. Atajo Meta+Alt+W

Abre WLSelector → **Ajustes → Registrar atajo**: funciona al momento, sin cerrar sesión. Registra dos atajos:
**Meta+Alt+W** (selector) y **Meta+Alt+D** (mostrar escritorio, ver abajo). También puedes crearlos a mano en
*Centro de control → Atajos de teclado* con los comandos `wlselector-gui --hud` y `wlselector peek`.

#### Cosas a saber en MATE

- Caja no puede dibujar sus iconos con fondo transparente, así que con un **vídeo** de fondo el vídeo **tapa
  los iconos de Caja** (siguen ahí: el clic derecho y el doble clic llegan a Caja a través del vídeo).
- **Iconos y vídeo a la vez:** `./install.sh` lo ofrece la primera vez; después, *Ajustes → Iconos del escritorio → Usar los iconos del escritorio de WLSelector*
  (o `wlselector mate-desktop-icons on --gui ~/.local/bin/wlselector-gui`). WLSelector dibuja el escritorio por su
  cuenta, **encima** del vídeo, imitando a Caja (ver «Iconos del escritorio en MATE» más abajo). Al
  desactivarlo vuelve el escritorio de Caja tal como estaba.
- Sin esa opción, **Meta+Alt+D** (`wlselector peek`) pausa y oculta el vídeo para ver los iconos de Caja encima
  de un fotograma del mismo vídeo; vuelve a pulsarlo para seguir.
- El vídeo se pausa solo según tus ventanas y la batería (*Ajustes → Vídeo: pausa y ahorro*) y vuelve a
  arrancar al iniciar sesión.
- Sin compositor con desenfoque, el selector usa un fondo oscuro en lugar de cristal.

### Instalar en XFCE, LXQt o un gestor de ventanas de X11

#### 1. Dependencias

Las mismas que en MATE, de los repositorios de tu distribución.

#### 2. Compilar e instalar

Mira [Compilar](#compilar-todos-los-escritorios) e [Instalar el programa](#instalar-el-programa-todos-los-escritorios).

#### 3. Atajo Meta+Alt+W y arranque

```bash
~/.local/bin/wlselector x11-shortcut --gui ~/.local/bin/wlselector-gui     # con --remove los quita
```

| Escritorio | Dónde se escribe |
| --- | --- |
| XFCE | Atajos de teclado de XFCE (también Meta+Alt+D) |
| LXQt | Atajos globales de LXQt (también Meta+Alt+D) |
| i3 | `~/.config/i3/config` (o `~/.i3/config`) |
| Openbox | `~/.config/openbox/autostart` y `rc.xml` |
| IceWM | `~/.icewm/startup` (solo lo lee la sesión «IceWM Session») y `keys` |
| JWM | `~/.jwmrc` |
| bspwm | `~/.config/bspwm/bspwmrc` y `~/.config/sxhkd/sxhkdrc` (hace falta `sxhkd` en marcha) |
| Fluxbox | `~/.fluxbox/startup` y `keys` |
| Otros | Arranque en `~/.config/autostart/wlselector-x11.desktop`; el atajo se añade a mano |

En los archivos solo se añade un bloque marcado «WLSelector (inicio…)» … «WLSelector (fin)». Si no tenías el archivo, se parte
del del sistema.

#### Cómo funciona en X11

- **Imágenes**: en XFCE las pone xfdesktop (`xfconf`, por pantalla y en todos los espacios de trabajo); en LXQt, pcmanfm-qt. Donde
  no hay programa de escritorio, WLSelector las dibuja en la ventana raíz (`_XROOTPMAP_ID`): no hacen falta feh ni nitrogen.
- **Vídeos**: `mpv` + `xwinwrap` por pantalla, como en MATE. El vigilante `wlselector _x11-video` los pausa y los vuelve a lanzar
  si se cierran solos.
- **Iconos del escritorio**: el vídeo tapa los de XFCE y LXQt. Para verlos juntos, activa en Ajustes los iconos de WLSelector
  (o `wlselector x11-desktop-icons on --gui …`). Necesitan un compositor: XFCE trae uno; en los demás, por ejemplo `picom`. No
  funcionan en los gestores de mosaico (i3, bspwm).
- **Estado**: `~/.config/wlselector/x11.conf`. Al iniciar sesión, `wlselector _x11-restore` vuelve a poner los fondos.
- *Probado en una máquina virtual con Void: XFCE, LXQt, i3, Openbox, IceWM, JWM, bspwm y Fluxbox, con imagen, vídeo, pausa, selector
  y vuelta del fondo al entrar. Dos pantallas reales en XFCE, LXQt, i3 y Fluxbox. El escritorio de pcmanfm (GTK, el de LXDE) está
  escrito, pero sin probar.*

### Instalar en niri

#### 1. Dependencias

```bash
sudo xbps-install -S git go gcc pkg-config qt6-base-devel qt6-declarative-devel qt6-svg \
    ffmpeg6 glib yt-dlp mpvpaper awww layer-shell-qt qt6-wayland qt6-multimedia
```

#### 2. Compilar e instalar

Igual que en los otros escritorios (abajo). Después registra el atajo y el arranque:

```bash
~/.local/bin/wlselector niri-shortcut --gui ~/.local/bin/wlselector-gui
```

Eso crea `~/.config/niri/wlselector.kdl` (atajo **Meta+Alt+W**, `spawn-at-startup` que restaura el vídeo de
fondo al iniciar sesión y una regla para que la ventana principal se abra maximizada) y añade `include "wlselector.kdl"` al final de `config.kdl`. niri lo aplica al momento.
Para quitarlo: borra ese archivo y la línea `include`.

#### Cómo funciona en niri

- **Pantallas**: `niri msg -j outputs`.
- **Imágenes**: si **Noctalia** está en marcha (la trae neko-void niri), `noctalia msg wallpaper-set
  [pantalla] <ruta>`: Noctalia hace la transición y genera los colores del sistema a partir del fondo. Sin
  Noctalia, **awww** (`awww img`, WLSelector arranca `awww-daemon` si hace falta).
- **Vídeos**: un **mpvpaper** por pantalla en la capa `bottom` (encima del fondo y debajo de las ventanas),
  en bucle, con el sonido según Ajustes. Debajo se pone un fotograma del vídeo, así los colores de Noctalia siguen al vídeo.
- **Pausa**: el vigilante `wlselector _niri-video` mira cada segundo las ventanas del escritorio activo de cada
  pantalla y pausa ese vídeo según Ajustes (ventana maximizada / activa / cualquiera / nunca, y batería
  baja). Medido en la VM: 40 % de CPU con el vídeo a la vista y 0 % con una ventana maximizada encima.
- **Estado**: `~/.config/wlselector/niri.conf`. Al iniciar sesión, `wlselector _niri-restore` vuelve a poner los
  vídeos (las imágenes las recuerdan Noctalia/awww).
- **Selector rápido**: la versión Wayland (layer-shell), igual que en KDE.
- *Probado en una máquina virtual con neko-void niri (niri 26.04, Noctalia 5.2.1), también con dos pantallas:
  imagen en una y vídeo en la otra, dos vídeos distintos, pausa por pantalla y el selector rápido abriéndose
  en la pantalla activa. Workshop, Descargar con enlace (con vista previa) y la descarga también funcionan.*

### Instalar con Wayfire, sway, labwc, Hyprland o river (wlroots) — también en Arch / Artix

`./install.sh` detecta estos compositores (o usa `--wlroots`). En **Arch/Artix** instala con `pacman`:

```bash
sudo pacman -S --needed git base-devel go qt6-base qt6-declarative ffmpeg glib2 yt-dlp \
    swaybg wlr-randr layer-shell-qt qt6-wayland qt6-multimedia
yay -S mpvpaper lswt        # están en AUR (vídeos de fondo y su pausa)
```

(En Artix, algunos vienen de los repos de Arch: instala `artix-archlinux-support` si pacman no los encuentra.)
En Void: `sudo xbps-install -S mpvpaper swaybg wlr-randr lswt layer-shell-qt qt6-wayland qt6-multimedia`.

Después de compilar, `~/.local/bin/wlselector wlr-shortcut --gui ~/.local/bin/wlselector-gui` deja el fondo
restaurándose al iniciar sesión y el atajo **Meta+Alt+W**: en **Wayfire**, en `wayfire.ini` (`[autostart]` y `[command]`);
en **sway**, en `~/.config/sway/config`; en **labwc**, en `~/.config/labwc/autostart` y `rc.xml`; en **Hyprland**, en
`~/.config/hypr/hyprland.lua` (las versiones nuevas, con `hl.on("hyprland.start", …)` y `hl.bind("SUPER + ALT + W", …)`) o
en `hyprland.conf` (las anteriores, con `exec-once` y `bind`). En sway, labwc e Hyprland es un bloque marcado
«WLSelector (inicio…)» … «WLSelector (fin)»; si no tenías ese archivo, se parte del del sistema. En river el arranque va por
el autostart XDG y el atajo se añade a mano.

#### Cómo funciona con wlroots

- **Pantallas**: `wlr-randr --json`.
- **Iconos del escritorio con pcmanfm-qt** (`pcmanfm-qt --desktop`): pcmanfm-qt pinta su propio fondo bajo
  los iconos, así que cualquier otro programa de fondos (swaybg, Waywallen…) o queda tapado o tapa los
  iconos. WLSelector lo detecta y le pone el fondo **a pcmanfm-qt** (`--set-wallpaper`): iconos y fondo se ven a
  la vez. Con pcmanfm-qt hay un solo fondo para todas las pantallas. Con un **vídeo**, el vídeo va encima
  de su escritorio (como en MATE): para ver los iconos, pon una imagen.
- **Iconos del escritorio de WLSelector** (alternativa; Ajustes → «Usar los iconos del escritorio de WLSelector», o
  `wlselector wlr-desktop-icons on --gui ~/.local/bin/wlselector-gui`): WLSelector muestra la carpeta **Escritorio**
  en una capa transparente (layer-shell «bottom») **encima del vídeo** (mpvpaper en «background»), así iconos y
  fondo animado se ven a la vez. **Imita al escritorio de pcmanfm-qt 2.5** y usa sus mismos archivos
  (`~/.config/pcmanfm-qt/default/`), así que se puede volver a pcmanfm-qt sin perder nada:
  - `settings.conf`: tamaño de icono, letra, color del texto y su sombra, márgenes de celda y del área de
    trabajo, orden (nombre/tipo/tamaño/fecha, ascendente, carpetas primero, ocultos al final), mostrar ocultos,
    clic simple, descripciones emergentes, «fijar todos», `HideItems-<pantalla>`, confirmar papelera/borrado,
    miniaturas, accesos Inicio/Papelera/Equipo/Red (la Papelera se actualiza: vacía / N elementos).
  - `desktop-items-<pantalla>.conf`: la posición de cada icono fijado. Un escritorio por pantalla, como
    pcmanfm-qt en Wayland. La rejilla se calcula igual (13 caracteres de ancho × 3 líneas, `removeBottomGap`,
    `alignToGrid`), así que los iconos quedan en el mismo sitio (comprobado lado a lado en la VM, a 1440×900
    y 1920×1080). Si dos iconos caen en la misma celda (posiciones guardadas a otra resolución), pcmanfm-qt
    los reparte en el orden de su `std::unordered_map`: WLSelector reproduce ese orden (hash de libstdc++ y sus
    cubetas primas; comprobado contra el mapa real de C++ con 3 a 700 nombres).
  - Iconos del tema con el mismo orden de búsqueda que GIO/libfm-qt: el nombre, sus versiones más cortas
    («a-b-c», «a-b», «a») y luego las `-symbolic` (Adwaita solo trae algunos iconos en simbólico).
  - Probado contra pcmanfm-qt 2.5 (Artix) y 2.4.1 (Void): 42 + 13 casos idénticos (resoluciones de 800×600
    a 4K, vertical, ultrapanorámica, escalas 1,25–2 e iconos/letras/márgenes distintos).
  - Ratón: clic selecciona, doble clic abre (o un clic con «clic simple»), Ctrl/Mayús, recuadro de selección,
    arrastrar para recolocar (queda fijo y se guarda), soltar sobre una carpeta (mueve) o la Papelera,
    soltar archivos desde otro programa (mueve si es el mismo disco, copia si no; se leen `text/uri-list` y
    `libfm/files` porque sin xdg-desktop-portal Qt da la lista vacía).
  - Teclado: flechas, Inicio/Fin, RePág/AvPág, Intro, Supr (papelera), Mayús+Supr (borrar), F2 (renombrar
    en el sitio; en lanzadores cambia `Name=`), Ctrl+A/C/X/V, Ctrl+Mayús+N, Ctrl+H, Esc, tecla Menú.
  - Menús de pcmanfm-qt en español: archivo (Abrir, Abrir con ▸ según mimeapps, Cortar, Copiar, Copiar ruta,
    Pegar en carpeta, Papelera, Eliminar, Renombrar, Fijar en la posición actual, Propiedades), Papelera
    (Abrir, Fijar, Vaciar) y escritorio (Pegar, Seleccionar todo, Invertir, Crear nuevo ▸, Ordenar ▸,
    Mostrar ocultos, Ocultar iconos, Crear lanzador…, Preferencias del escritorio…) + abrir en el gestor de
    archivos, terminal aquí y cambiar el fondo. Las carpetas se abren con tu gestor de archivos
    predeterminado (el de `inode/directory` en `mimeapps.list`: Dolphin, Thunar…).
  - «Preferencias del escritorio» propias (las de pcmanfm-qt no abren sin su escritorio) que escriben en su
    `settings.conf`. Sin pcmanfm-qt se usa `~/.config/wlselector/escritorio/` con el mismo formato.
  - Al activarlo, en Wayfire la línea de `pcmanfm-qt --desktop` de `[autostart]` queda comentada (vuelve al
    desactivarlo) y se añade `wlselector_desktop = … --desktop`; en otros, autostart XDG. Proceso aparte
    (`wlselector-gui --desktop`), una sola instancia. No hace: arrastrar iconos hacia otros programas.
- **Sin pcmanfm-qt**: imágenes con **awww** (si está) o **swaybg** (uno por pantalla).
- **Vídeos**: **mpvpaper** por pantalla, con el sonido según Ajustes y sin la configuración personal de mpv; debajo, un fotograma.
- **Pausa**: `wlselector _wlr-video` mira las ventanas con **lswt** (maximizadas, activas, visibles) y pausa
  según Ajustes.
- **No uses otro gestor de fondos a la vez** (Waywallen, swaybg en el autostart del compositor…): pelearían
  por el fondo.
- **Vídeo con los iconos de pcmanfm-qt**: al poner un vídeo, WLSelector le pone a pcmanfm-qt un SVG
  transparente en mosaico (`~/.cache/wlselector/transparente.svg`, el mismo truco que usan los de Waywallen) y
  mpvpaper va en la capa «background», debajo. Como pcmanfm-qt también usa esa capa y queda encima lo último
  que se abre, si su escritorio es anterior al vídeo WLSelector lo reabre: con ventanas de pcmanfm-qt abiertas,
  `--desktop-off` / `--desktop` (mismo proceso); sin ninguna, lo reinicia con su misma línea de arranque
  (con `--desktop-off` se cerraría entero), comprueba que sigue vivo y reintenta (salida en
  `~/.cache/wlselector/pcmanfm.log`). Nunca le manda órdenes a un pcmanfm-qt con menos de 3 s en marcha: al
  iniciar sesión, una orden adelantada se quedaba como instancia principal y su escritorio se cerraba. Resultado: SUS iconos encima del vídeo en
  movimiento. Ojo: con un fondo de *color* transparente (`BgColor=#00000000`) Wayfire deja de pedirle
  fotogramas al vídeo y se congela; con el SVG en mosaico no. Con una imagen, se la pone a pcmanfm-qt.
- **Perfil y entorno de pcmanfm-qt**: se leen de su línea de arranque (`[autostart]` de Wayfire o autostart
  XDG), p. ej. `env XDG_CURRENT_DESKTOP=LXQt pcmanfm-qt --desktop --profile=lxqt`, o del proceso en marcha.
- *Probado en una máquina virtual con Artix (runit) + Wayfire 0.11 + pcmanfm-qt 2.5, también con la
  configuración de un usuario real (perfil `lxqt`, `XDG_CURRENT_DESKTOP=LXQt`, «fijar todos», márgenes
  propios): `./install.sh --yes` (pacman + yay), imagen, vídeo con sus iconos encima, pausa con ventana
  maximizada, Meta+Alt+W, ventana principal y restaurar al reiniciar.*

### Compilar (todos los escritorios)

```bash
git clone https://github.com/LostXXI/wlselector.git
cd wlselector

# 1) Núcleo y CLI → build/wlselector
go build -trimpath -ldflags "-s -w" -o build/wlselector ./cmd/wlselector

# 2) Interfaz gráfica (Qt/QML) → build/wlselector-gui
go build -trimpath -ldflags "-s -w" -o build/wlselector-gui ./cmd/wlselector-gui
```

Hace falta Go 1.25 o posterior.

Comprobar que todo funciona (opcional): `go test ./...`. Probarlo sin instalar:

```bash
./build/wlselector import ~/Pictures/Wallpapers   # indexa tu carpeta de fondos
./build/wlselector-gui                            # ventana principal
./build/wlselector-gui --hud                      # selector rápido
```

### Instalar el programa (todos los escritorios)

Para tu usuario, sin `sudo`. Copia los dos programas **a la misma carpeta** (la interfaz busca `wlselector` a su
lado) y crea el acceso del menú:

```bash
mkdir -p ~/.local/bin ~/.local/share/applications
install -m755 build/wlselector build/wlselector-gui ~/.local/bin/

cat > ~/.local/share/applications/wlselector.desktop <<EOF
[Desktop Entry]
Type=Application
Name=WLSelector
GenericName=Gestor de fondos de pantalla
Comment=Cambia fondos de pantalla estáticos y animados
Exec=$HOME/.local/bin/wlselector-gui
Icon=preferences-desktop-wallpaper
Terminal=false
Categories=Settings;DesktopSettings;Qt;
Actions=hud;

[Desktop Action hud]
Name=Selector rápido
Exec=$HOME/.local/bin/wlselector-gui --hud
X-KDE-Shortcuts=Meta+Alt+W
EOF
```

En KDE ejecuta además `kbuildsycoca6` para que el menú lo vea al momento, y enlázalo en `kglobalaccel` para el atajo (Plasma 6.3
solo lee `X-KDE-Shortcuts` desde ahí):

```bash
mkdir -p ~/.local/share/kglobalaccel
ln -sf ../applications/wlselector.desktop ~/.local/share/kglobalaccel/wlselector.desktop
```

**Icono propio:** guarda tu imagen como `~/.local/share/icons/hicolor/256x256/apps/wlselector.png` y vuelve a ejecutar
`./install.sh` (o pon `Icon=wlselector` en el acceso). El instalador la usa y no la cambia al actualizar. Si te habías
puesto uno para NekoWall (`nekowall.png`, el nombre de antes), el instalador lo renombra a `wlselector.png`.

## Versión

El número está en un solo sitio, el archivo `VERSION` (ahora `0.1.0`), que va dentro de los dos programas al compilar.
`wlselector --version` y `wlselector-gui --version` lo muestran, igual que *Ajustes → Acerca de*. Si el código no es
exactamente el de esa versión publicada (la etiqueta `v0.1.0` de git), lleva detrás el commit: `0.1.0+3a1b2c4`, y
`.modificado` si había cambios sin commit. Go apunta esos datos solo al compilar; con el código descargado de una
versión (sin git) sale el número a secas. Para sacar otra versión: cambiar `VERSION` (y `version=` en
`packaging/void/wlselector/template`), hacer el commit y la etiqueta `vX.Y.Z`.

## Versión portable

Si junto a `wlselector` y `wlselector-gui` hay un archivo llamado `portable` (vacío), WLSelector no escribe nada en tu carpeta
personal: sus ajustes, la biblioteca, las cachés, SteamCMD y los ajustes de la ventana van en la carpeta `datos/` de al
lado (`datos/config`, `datos/share`, `datos/cache`), y los fondos nuevos en `fondos/` (en las de cuando se llamaba
NekoWall, `nekowallpapers/`), también al lado. Sirve
para llevarlo en un USB o probarlo sin instalarlo. `wlselector status` dice si es la versión portable.

- **Cambiar de ruta:** si la carpeta se mueve o se copia, o el USB se monta en otro sitio, al abrirla WLSelector actualiza
  las rutas de los fondos de dentro (y sus miniaturas). Los fondos de fuera de la carpeta siguen donde estaban.
- **Modo prueba** (lo normal en la portable): los fondos que pongas son **solo para esta sesión**. WLSelector no añade
  nada al arranque del escritorio ni registra atajos, y antes del primer fondo guarda cómo estaba el escritorio en un
  script, `~/.cache/wlselector-prueba/restaurar.sh` (fuera del pendrive), con un arranque de un solo uso
  (`~/.config/autostart/wlselector-prueba.desktop`; en Wayfire, la clave `wlselector_prueba` de `[autostart]`; en niri,
  `~/.config/niri/wlselector-prueba.kdl` incluido desde `config.kdl`). Al iniciar la próxima sesión, aunque el pendrive
  ya no esté, ese script deja el escritorio como estaba y se borra con su arranque. Lo que guarda depende del
  escritorio: en Plasma, el complemento de fondo de cada escritorio y los ajustes de ese complemento y de los que usa
  WLSelector (imagen y vídeo); en MATE, `org.mate.background`; en XFCE, las propiedades `last-image` e `image-style` de
  xfconf; con pcmanfm-qt (Wayfire, LXQt), `Wallpaper` y `WallpaperMode` de su perfil; con Noctalia (niri), el fondo de
  cada pantalla; con awww, la imagen de cada pantalla; en gestores de ventanas de X11 sin programa de escritorio, el
  fondo de feh (`~/.fehbg`) o de nitrogen (`nitrogen --restore`). Los vídeos (mpvpaper, la ventana de vídeo de X11)
  son programas: se acaban con la sesión.
  - Si no hay nada que guardar (el fondo era solo de la ventana raíz, sin feh ni nitrogen), no se escribe ningún
    arranque: el script va en la carpeta de la sesión (`$XDG_RUNTIME_DIR/wlselector/prueba.sh`) con el número de la
    sesión gráfica (`XDG_SESSION_ID`), y en otra sesión la prueba se da por terminada.
  - Tras la prueba, WLSelector olvida los fondos que apuntó en `datos/` (la marca `datos/config/wlselector/prueba-puesta`):
    no los muestra como puestos.
  - **Al cerrar la ventana** con un fondo de prueba puesto, WLSelector pregunta: *Quitar el fondo* (el escritorio queda
    ya como estaba, y se cierran los vídeos y el awww que abrió WLSelector) o *Dejarlo hasta cerrar sesión*. También
    en *Ajustes → Versión portable → Quitar ahora el fondo de prueba* o con `wlselector trial end`.
  - **Otros programas de fondos** (Waywallen, swww, wpaperd, hyprpaper, linux-wallpaperengine, Variety, Komorebi o un
    mpvpaper ajeno): WLSelector no los desactiva. Avisa arriba de la ventana de que su fondo se pondrá encima mientras
    pruebas y de que al terminar vuelve el tuyo.
  - **Mantener el fondo al iniciar sesión** (*Ajustes → Versión portable*, o `wlselector trial keep on`): la portable se
    comporta como la instalada (arranque y atajo apuntando a la carpeta portable). Si había un fondo de prueba, se
    queda. Se guarda en `datos/config/wlselector/mantener-al-iniciar`. Al desactivarlo se quita el arranque.
  - El fondo que tenía el escritorio antes de WLSelector (para `wlselector desktop-reset`) se apunta por equipo: el mismo
    pendrive en otro PC no le devuelve el fondo del primero. Con un fondo de prueba puesto, `desktop-reset` (y
    `./desinstalar.sh`) usan el script de la prueba.
- **Lo del escritorio** con *Mantener el fondo al iniciar sesión* (el fondo puesto, el arranque y los atajos) sigue
  donde lo busca cada escritorio, apuntando a la carpeta portable. Si el USB no está conectado al iniciar sesión, los
  vídeos no arrancan.
- **Quitarla:** `./desinstalar.sh` dentro de la carpeta quita lo que dejó en el escritorio y borra `datos/`; tus fondos se
  quedan en `fondos/`. Después se puede borrar la carpeta.
  Si en el mismo equipo también hay un WLSelector instalado, el desinstalador de la portable solo detiene los programas
  de su carpeta y solo quita los arranques que apuntan a ella.
- **Cachés de Qt y de la gráfica** (el QML compilado y los sombreadores): también en `datos/cache`, no en `~/.cache`.
  Los programas que abre WLSelector (gestor de archivos, navegador) no heredan esas rutas.
- **Probado en un USB con NTFS** (montado con ntfs-3g en Debian 13): la biblioteca SQLite, las miniaturas, la
  interfaz y mover la carpeta funcionan.
- En USB con FAT32 o exFAT, SteamCMD no funciona (necesita permisos de ejecución y enlaces simbólicos): usa ext4 o
  descarga los fondos de Steam desde una versión instalada.

## Desinstalar

`desinstalar.sh` (instalado también como `~/.local/bin/wlselector-desinstalar`; `./install.sh --uninstall` lo llama). Sirve
para la versión compilada con `install.sh`, la precompilada y la portable. Opciones: `--dry-run` (solo muestra lo que
haría), `--yes`, `--keep-packages`.

1. **El fondo:** `wlselector desktop-reset`. La primera vez que WLSelector pone un fondo apunta el que tenía el escritorio
   (`original_path` en la biblioteca; solo si no es de la biblioteca ni una imagen que compuso WLSelector). Al desinstalar
   vuelve ese; si no consta o ya no existe, el predeterminado: en KDE el del tema global (Breeze: «Next») con el plugin de
   imágenes, en MATE `gsettings reset`, en XFCE se quitan sus `last-image`, en pcmanfm sin imagen y, sin programa de
   escritorio, la ventana raíz en negro; en wlroots y niri se cierran los swaybg/mpvpaper de WLSelector (awww en negro).
2. Para los vídeos y SteamCMD, devuelve los iconos a pcmanfm-qt o Caja, quita los colores del sistema si los seguía al
   fondo, y quita el arranque y los atajos (autostart, `wayfire.ini`, `niri/wlselector.kdl`, atajos de MATE y de KDE en
   `kglobalshortcutsrc`) y, en KDE, el icono fijado en la barra de tareas (`desktop-reset --uninstall`). Si el instalador
   desactivó otro gestor de fondos, ofrece volver a activarlo. `wayfire.ini` queda sin nada de WLSelector: ni sus claves ni
   sus comentarios «# wlselector (desactivado…)» (el escritorio de pcmanfm-qt vuelve siempre; el otro gestor de fondos, si
   dices que no, se queda desactivado con un `#` normal), ni las secciones que quedaron vacías, ni la copia
   `wayfire.ini.antes-de-wlselector`.
3. Borra los programas (también `wlselector-desinstalar`), el acceso del menú y del escritorio, y lo compilado (`build/`,
   con el Go descargado) en la carpeta del código: `install.sh` apunta cuál es en `~/.local/share/wlselector/instalador/codigo`.
   También el matugen y el plugin de vídeo de KDE, si los puso `install.sh`, y los ajustes que Plasma guardaba del plugin.
4. **Paquetes:** `install.sh` compara los paquetes instalados antes y después, y apunta solo los nuevos en
   `~/.local/share/wlselector/instalador/paquetes` (con sus dependencias y los de AUR). Al desinstalar propone quitar los de
   esa lista que ya no necesita ningún otro paquete. Puedes escribir los que quieras conservar. Lo que estaba
   antes de WLSelector no está en la lista, así que no se toca.
   - Versiones anteriores de `install.sh` no apuntaban nada. En Arch/Artix se deduce de `/var/log/pacman.log`; en Void no se
     puede saber, y el script lo dice en vez de adivinar.
5. Borra la biblioteca, los ajustes y las cachés: `~/.local/share/wlselector/` (SteamCMD, la sesión de Steam y las
   descargas), `~/.config/wlselector/` (también los ajustes de la ventana, `wlselector.conf`), `~/.cache/wlselector/`
   (miniaturas, vistas previas, Workshop) y `$XDG_RUNTIME_DIR/wlselector`. Si se quedó algún paquete o el plugin, se
   conserva solo su registro, para poder quitarlos otro día. **Los fondos no se borran nunca.**

## Atajos de la ventana

Ctrl+F buscar · Ctrl+O añadir archivos · Ctrl+Mayús+O añadir carpeta · Ctrl+H selector · F5 recargar ·
Ctrl+Z deshacer «quitar» · en la rejilla: Enter aplicar, F favorito, Supr quitar. En **Ajustes** puedes elegir
cuándo se pausa el vídeo, qué hacer con vídeos grandes y la ilustración del selector.

## Uso desde la terminal

```text
wlselector import <ruta>...            Indexa archivos o carpetas (sin copiar)
wlselector list [--video|--static] [--favorites] [--search TEXTO] [--json]
wlselector apply <id|ruta> [--monitor PANTALLA]   Aplica un fondo (en todas las pantallas o en una)
wlselector monitors                    Pantallas conectadas y el fondo de cada una
wlselector next | previous | restore [--monitor PANTALLA]   Siguiente / anterior / volver al anterior
wlselector favorite <id> [--off]       Marca o desmarca favorito
wlselector remove <id>                 Quita de la biblioteca (no borra el archivo)
wlselector sync                        Busca fondos nuevos (o borrados) en las carpetas añadidas
wlselector folders [--forget <ruta>]   Carpetas que se revisan, con cuántos fondos (o deja de revisar una)
wlselector folders --remove <ruta>     Quita una carpeta de la biblioteca con sus fondos (no borra archivos)
wlselector status [--json]             Escritorio, capacidades y fondo actual
wlselector thumbs [--force]            Genera las miniaturas que falten
wlselector optimize <id|ruta> [--height 1080] [--fps 30] [--replace-in-library]
wlselector video-settings [--pause-mode 0-3] [--battery on|off] [--battery-level N]
wlselector relocate <carpeta-vieja> <carpeta-nueva>   Tras mover una carpeta de fondos
wlselector mate-desktop-icons on|off|status --gui RUTA   MATE: iconos de WLSelector (imitan a Caja) encima del vídeo
wlselector gpu [auto|old|normal]       Modo para gráficas antiguas (sin nada: dice cuál se usa)
wlselector hw [--json] [--refresh]     Gráficas y formatos de vídeo que decodifica cada una
wlselector help
```

Variables: `WLSELECTOR_DB` (ruta de la biblioteca), `WLSELECTOR_CLI` (ruta de `wlselector` para la interfaz),
`WLSELECTOR_REDUCED_MOTION=1` (sin animaciones; también se respeta «Velocidad de animación = 0» de KDE).

## Colores del sistema según el fondo

Desactivado por defecto. Se activa en *Ajustes → Colores del sistema* o con `wlselector colors on`. Necesita `matugen` y, fuera de
KDE, `adw-gtk3` (en Arch, `adw-gtk-theme`); para las carpetas, `papirus-icon-theme`. `./install.sh` pregunta si los instala.
Debian no tiene `matugen`: `./install.sh` ofrece descargar el binario oficial (versión y suma SHA-256 fijas en el script) en
`~/.local/bin`, y `--uninstall` lo quita. WLSelector busca también en `~/.local/bin` aunque no esté en el PATH de la sesión.

- **De dónde salen los colores**: [Matugen](https://github.com/InioX/matugen) analiza la imagen (en un vídeo, un fotograma; con
  varias pantallas, el fondo de la principal). No usa ni cambia tu configuración de Matugen. Tarda cerca de un segundo, aparte:
  el fondo cambia igual de rápido.
- **Programas GTK 3**: un tema propio, `WLSelector-a` o `WLSelector-b`, en `~/.local/share/themes`: es adw-gtk3 con otros colores. Los dos
  nombres se alternan para que los programas abiertos lo vuelvan a leer (en i3, Openbox y similares hay que reabrirlos).
- **Programas GTK 4**: un bloque marcado en `~/.config/gtk-4.0/gtk.css`. Se ve al volver a abrirlos.
- **Carpetas**: un tema de iconos propio en `~/.local/share/icons` que hereda de Papirus y pinta solo las carpetas, con el color
  exacto. No usa `papirus-folders`, que cambia los archivos del sistema, necesita permisos de administrador y tiene 25 colores.
- **KDE Plasma**: solo el color de énfasis (`plasma-apply-colorscheme --accent-color`).
- **niri con Noctalia**: no se puede activar, porque Noctalia ya lo hace.
- **sway, labwc…**: la sesión necesita D-Bus (`dbus-run-session sway`); sin él, GTK no guarda el tema y WLSelector lo avisa.
- **Tono** (`--tone`): como el tema que tenías, oscuro o claro.
- **Al desactivarlo** vuelven el tema y los iconos que tenías (guardados en `~/.config/wlselector/colors.conf`) y se borran los temas de
  WLSelector. El desinstalador hace lo mismo.
- Los bordes de las ventanas dependen del gestor y no cambian en todos los escritorios. Los programas Qt no cambian, salvo en KDE.
- *Probado en una máquina virtual con XFCE, MATE, LXQt, i3 y labwc. En KDE, la orden se probó con una configuración aparte.*

## Tu equipo y los vídeos

Un vídeo de fondo se reproduce bien y gasta poco si lo decodifica la **gráfica**; si no, lo hace el procesador, que gasta
más batería y puede ir a tirones. Qué formatos decodifica depende de la gráfica **y de su controlador de vídeo**: la misma
gráfica puede decodificar unos u otros según el controlador instalado, o ninguno si falta. Por eso WLSelector no usa una
tabla por modelo: se lo pregunta al controlador con **VA-API** (lo mismo que enseña `vainfo`, sin necesitarlo instalado).

- Reconoce cada tarjeta en `/sys/class/drm`: **integrada o dedicada**, su nombre (de `pci.ids`) y cuál **dibuja el
  escritorio**, que es la que reproduce el fondo (en un portátil con dos gráficas, casi siempre la integrada; usar la
  dedicada la mantendría despierta y gastaría batería).
- La pregunta a VA-API se hace en un proceso aparte (`wlselector _va-probe`): un controlador defectuoso no puede cerrar
  WLSelector. El resultado se guarda en `~/.cache/wlselector/hardware.json` y se repite solo si cambian las tarjetas, los
  controladores o ffmpeg (o con `wlselector hw --refresh` / «Volver a analizar» en Ajustes).
- **Al convertir** (al importar, «Optimizar para mi pantalla…» y «Descargar con enlace») solo se ofrecen los formatos que
  la gráfica decodifica y que tu ffmpeg sabe crear (H.264, HEVC, VP9, MPEG-2), con el más conveniente marcado: H.264, que
  se convierte rápido. Un vídeo que la gráfica ya decodifica no se convierte si no cambia de tamaño.
- **Sin controlador de vídeo** (o con una gráfica antigua) se ofrecen los dos formatos más ligeros para el procesador:
  H.264 fácil de decodificar (`-tune fastdecode`) y MPEG-2 (aún más ligero, pero el archivo ocupa unas 3 veces más). Ajustes
  dice qué paquete instalar (p. ej. `intel-media-driver`) con un botón para copiar la orden.
- **NVIDIA** con su controlador propio no responde a VA-API sin `nvidia-vaapi-driver`; entonces se supone H.264 y HEVC
  (todas las NVIDIA desde 2015; mpv las usa con NVDEC) y Ajustes sugiere instalarlo.

Medido en una Intel UHD 620 con `intel-media-driver` 26.4: decodifica H.264, HEVC y VP9 (de 10 bits), VP8 y MPEG-2;
**no** AV1 ni VC-1/WMV9. Con 20 s de un vídeo a 720p y 30 fps, decodificando con un núcleo del procesador: H.264 normal
7,6 % de un núcleo, H.264 fácil 3,7 %, MPEG-2 2,4 % (pero 15 MB frente a 5,8).

En **Ajustes → Tu equipo y los vídeos** se ven las gráficas, lo que decodifica cada una y el formato que usan las
conversiones («Automático» sigue a la gráfica). `wlselector hw` lo dice en la terminal.

## Fondos de Wallpaper Engine (Workshop de Steam)

En **Workshop → Steam · Wallpaper Engine** se busca en el Workshop de Wallpaper Engine sin salir de WLSelector: texto,
orden (populares de la semana, recientes, más suscritos, mejor valorados), tipo (vídeos o escenas), género y
resolución. **Mis suscripciones** enseña los fondos a los que estás suscrito en Steam que
SteamCMD ya bajó a tu equipo (al instalar Wallpaper Engine con tu cuenta los baja todos): se usan sin volver a
descargarlos, también sin conexión. Al elegir un fondo se abre «Descargar con enlace» con él. También puedes pegar ahí el
enlace (`https://steamcommunity.com/sharedfiles/filedetails/?id=…`) o solo el número: WLSelector enseña el título, la
miniatura y los formatos (el original y conversiones a tamaños menores o a un formato que tu gráfica decodifique).
El botón **Suscribirse en Steam…** abre la página del fondo en el cliente de Steam (si está instalado; si no, en el
navegador): al pulsar «Suscribirse» allí, queda en tu perfil de Steam. WLSelector no se suscribe por su cuenta porque
necesitaría tu sesión web de Steam, y nunca la pide.

- **Solo Wallpaper Engine:** la búsqueda va siempre al Workshop de Wallpaper Engine (app 431960) y se descarta cualquier
  resultado de otra aplicación; un enlace del Workshop de otro juego da un error. Tampoco salen los ajustes (*Preset*),
  los recursos (*Asset*), los fondos web ni los programas.
- **Sin clave de Steam:** la búsqueda lee la página pública del Workshop (la misma que ves en el navegador), que trae los
  resultados en un bloque de datos; los detalles de cada fondo salen de la API pública de Steam. Si Valve cambia esa
  página, WLSelector lo dice («hace falta actualizar WLSelector») en vez de enseñar resultados raros.
- **Miniaturas fijas:** muchas vistas previas son GIF animados que empiezan en negro (un fundido). En la cuadrícula se
  enseña un fotograma del medio que no sea oscuro, guardado como JPG pequeña (5-35 KB) en `~/.cache/wlselector/steam-miniaturas`
  (lo que no se usa en 30 días se borra). Así no ocupan memoria: un GIF animado guarda todos sus fotogramas (~7 MB). El
  GIF se reproduce al elegir el fondo, en la ventana de descarga. Solo se preparan las que se ven, de 6 en 6.

- **Sin Wallpaper Engine ni Steam:** se usa **SteamCMD**, el descargador oficial de Valve para la terminal. Hace falta una
  cuenta de Steam que tenga Wallpaper Engine (Steam solo deja descargar su Workshop a quien lo tiene). SteamCMD se
  descarga la primera vez que inicias sesión (unos 200 MB, en `~/.local/share/wlselector/steamcmd`, sin permisos de
  administrador) y se ejecuta con esa carpeta como `HOME`, así que no crea `~/Steam`.
- **Es de 32 bits:** necesita `glibc-32bit libgcc-32bit` en Void (repositorio `void-repo-multilib`), `lib32gcc-s1` en
  Debian o `lib32-gcc-libs` en Arch (repositorio multilib). `install.sh` lo ofrece (opcional) y, al final, también
  descargar SteamCMD e iniciar sesión en Steam desde la terminal (las dos preguntas son opcionales y por defecto «no»).
- **La contraseña no se guarda:** se escribe con el botón **Iniciar sesión en Steam** (en la pestaña Steam de Workshop, en
  *Ajustes → Cuenta de Steam* y en «Descargar con enlace») o en `wlselector steam login`,
  se le pasa a SteamCMD por su entrada (nunca en la línea de órdenes) y se olvida. SteamCMD guarda solo un permiso de
  sesión, como la app de Steam, y con él descarga sin volver a preguntar. Si Steam lo pide, se escribe el código de
  Steam Guard (del correo o de la app del móvil). «Cerrar sesión» revoca ese permiso y borra la configuración.
- **Solo queda el vídeo:** tras descargar, el vídeo se mueve a la carpeta propia (y se convierte si elegiste otro tamaño o
  formato) y la carpeta que dejó SteamCMD se borra. El fondo funciona sin conexión. Una suscripción que ya estaba en el
  equipo no se toca: se copia su vídeo.
- **Contenido para adultos:** los fondos clasificados como *Questionable* o *Mature* están bloqueados al principio, como
  en Steam: no se descargan y su miniatura no se enseña. Se activa en *Ajustes → Cuenta de Steam* confirmando que eres
  mayor de edad (o con `wlselector steam adult on`). Solo afecta a Steam: el Workshop de Wallhaven sigue siendo solo apto.
- **Escenas:** son imágenes por capas con efectos (olas, pulso, viento en el pelo, rayos de luz…) que Wallpaper Engine
  dibuja en tiempo real. WLSelector las dibuja con su propio motor (`internal/scene`) y las graba en un **vídeo en bucle de
  30 s** a la altura elegida (o la de la escena, hasta 2160p), con un fundido de 2 s entre el final y el principio para
  que no se note el salto, en el formato que mejor decodifica tu gráfica. En un portátil con Intel UHD 620, 30 s en
  1080p tardan unos 20 s.
  - **Hace falta Wallpaper Engine instalado con SteamCMD** (unos 770 MB, en la carpeta de SteamCMD): las escenas usan
    sus shaders base y sus efectos, que WLSelector no distribuye. No se abre ni se ejecuta: solo se leen sus archivos.
  - **Cómo dibuja:** lee el `scene.pkg` (formato documentado por RePKG, licencia MIT; el lector es propio) y sus
    texturas `.tex` (RGBA, DXT1/3/5, máscaras de 1 y 2 canales, PNG/JPG incrustados, LZ4, hojas de sprites de GIF). Los
    shaders de Wallpaper Engine (GLSL con funciones de HLSL) se compilan con OpenGL 3.0 tras añadirles unas
    definiciones (`mul`, `frac`, `lerp`, `saturate`…) y arreglar lo que HLSL perdona y GLSL no. Se dibuja sin ventana
    (EGL «surfaceless» de Mesa, cargado con purego, sin cgo), así que funciona igual en X11, Wayland o sin escritorio.
  - **Partículas** (`internal/scene/particles.go`, propio, a partir de la documentación pública del editor de partículas
    y de los archivos de las escenas): emisores en esfera y en caja (ritmo, ráfaga, duración, retraso), inicializadores
    (vida, tamaño, color, opacidad, velocidad, giro, velocidad angular, velocidad turbulenta; con exponente), operadores
    (movimiento con gravedad y frenado, fundidos, cambios de opacidad, tamaño y color, oscilaciones, turbulencia con
    ruido, giro, vórtice, atracción a puntos de control fijos), dibujo como sprites (hojas de sprites en secuencia o al
    azar), estelas y cuerdas, mezcla aditiva o translúcida, texturas de 1 y 2 canales como opacidad (igual que Wallpaper
    Engine), hijos (fijos, que siguen a cada partícula, al nacer y al morir) y los cambios de la capa (cantidad, ritmo,
    vida, tamaño, opacidad, velocidad, color y brillo; un color distinto del blanco sustituye al de las partículas). Se
    simulan en la CPU a paso fijo (1/fps) y de forma determinista, empezando unos segundos antes (lo que dure una
    partícula, hasta 20 s, o su «starttime») para que el vídeo no empiece vacío; el fundido del final usa una segunda
    simulación idéntica, así el bucle enlaza. En vivo, las que siguen al ratón van con él y las que reaccionan al
    sonido salen a su ritmo. Las que deforman lo de detrás (burbujas, gotas: refracción) leen una copia de la escena
    desplazada según su textura de normales; también hay partículas en fila entre dos puntos (rayos eléctricos), en
    estrella alrededor de un punto y con estela (estrellas fugaces). Probado con las 42 escenas
    con partículas de una biblioteca real y comparado con las vistas previas de sus autores.
  - **En vivo** (si el escritorio sabe; si no, el bucle grabado): la escena se dibuja en cada momento con el ratón
    (paralaje, efectos y partículas que lo siguen, scripts) y el **sonido**. El **paralaje** (el efecto 3D: las capas
    se desplazan con el ratón según su profundidad) mueve cada capa, con el ratón en un borde de la pantalla,
    profundidad × cantidad × influencia del ratón × media escena: así las escenas más altas que la pantalla se
    recorren de arriba abajo, como en Wallpaper Engine. Las capas enganchadas a otra se mueven con ella (no tienen
    profundidad propia). En X11 y en KDE Plasma sigue al ratón también encima de las ventanas: en Plasma (Wayland
    no deja a ningún programa saber dónde está el ratón) KWin se lo cuenta al fondo con un pequeño script que se
    carga mientras hay una escena puesta y se quita con ella, sin tocar la configuración de KWin (como mucho 30
    avisos por segundo, y solo cuando el ratón se mueve). En los demás compositores Wayland (sway, Wayfire,
    Hyprland, niri…), solo sobre el escritorio: encima de una ventana se queda donde estaba. Los clics y los
    eventos de las capas, en todos, solo sobre el escritorio. **La cámara sigue al ratón** (opción de WLSelector:
    Wallpaper Engine no la tiene; Ajustes → Escenas, apagada de serie, y en las opciones de cada escena «como en
    Ajustes», «sí» con su propia fuerza o «no»): la escena se ve ampliada (fuerza 105–130 %, 110 % de serie) y la
    vista se desliza suave hacia donde va el ratón (alcanza la mitad del camino en unos 0,25 s). Con el ratón en
    un borde, ese borde de la vista coincide con el de la escena sin cámara: nunca asoman bordes vacíos. Va en la
    proyección, así que todo se sigue dibujando a la resolución de la pantalla (nítido), y los clics, los scripts,
    los efectos y las partículas que siguen al ratón miden con la misma vista. Se suma al paralaje del autor y
    funciona en cualquier escena, lo tenga o no. Los cambios se notan al momento, sin volver a poner la escena; la
    vista previa de las opciones la muestra con el ratón en el centro. Sonido: lo que suena en la salida por defecto se
    escucha con `pw-record` (PipeWire) o `parec` (PulseAudio), solo mientras se ve una escena que lo usa (efectos
    «shake» y «pulse» con respuesta al audio, partículas, visualizadores hechos con scripts o shaders propios), y se
    deja de escuchar a los 3 s de pausarse. No se graba ni se guarda nada: se analizan los últimos ~40 ms (FFT propia
    en 16, 32 y 64 bandas, de graves a agudos, escaladas a lo fuerte que sonó hace poco). Se puede apagar en *Ajustes →
    Escenas → Reaccionar al sonido* o con `wlselector scene settings --sound off`.
    La **música y los sonidos que traen** algunas escenas (lluvia, truenos, reproductores hechos con scripts) suenan
    con mpv, con el mismo ajuste que el sonido de los vídeos (apagado de serie) y su volumen, que se puede cambiar con
    la escena puesta; se pausan cuando la escena deja de verse. Los archivos se sacan del paquete a
    `$XDG_RUNTIME_DIR/wlselector/sonidos-*` (en memoria) solo si van a sonar, y se borran al quitar la escena.
    Los **clics** (botones, menús y ventanas que se arrastran en algunas escenas) llegan con el botón izquierdo solo
    cuando se pulsa sobre el escritorio: un clic sobre una ventana o un panel no toca la escena (en X11 se mira qué
    hay bajo el ratón; en Wayland y en Plasma lo dice el propio escritorio). Responden las capas que esperan esos
    clics, aunque haya una decoración encima, como en Wallpaper Engine. Lo que los scripts guardan (`localStorage`:
    qué botón se pulsó, dónde se dejó una ventana) se recuerda entre sesiones, en `~/.local/share/wlselector/escenas/`.
    Los scripts también pueden cambiar con la música el ritmo de las partículas, encender y apagar efectos y
    ajustar el resplandor de la escena.
  - **Integración multimedia** (10 de 80 escenas: reproductores, títulos, portadas): en vivo, las escenas que la usan
    saben qué suena en los reproductores del escritorio (Spotify, el navegador, Elisa, VLC… cualquiera que hable
    MPRIS, el estándar de Linux) y lo reciben sus scripts como en Wallpaper Engine: título, artista, disco, si suena
    o está en pausa, por dónde va (una vez por segundo) y los colores de la portada (el principal, el segundo, el
    tercero, uno para escribir encima y el de más contraste). Las capas con la portada (`$mediaThumbnail`, y la
    anterior para los fundidos) la muestran; sin nada sonando se ve la imagen del autor. Se lee por D-Bus con un
    cliente propio, solo mientras se ve una escena que lo usa; no controla los reproductores ni guarda nada. La
    portada se lee del archivo que da el reproductor o se baja de su dirección (Spotify la tiene en internet), solo
    si la escena la muestra. Si hay varios, manda el que empezó a sonar el último. Se puede apagar en *Ajustes →
    Escenas → Mostrar lo que suena en los reproductores* o con `wlselector scene settings --media off`.
    Los scripts también ponen en marcha las animaciones de la escena (`getAnimation`: `play`, `stop`, `pause`,
    `setFrame`), como las que hacen aparecer la portada nueva.
  - **Resplandor (bloom)**: lo más claro de la escena se desenfoca y se suma encima, con los shaders de Wallpaper
    Engine. Las escenas «HDR» se dibujan en coma flotante (lo que brilla más que el blanco resplandece) y su
    resplandor se calcula en luz lineal; su brillo cuadra con las vistas previas de los autores.
  - **Vídeos dentro de la escena** (en algunas, el fondo entero es un vídeo 4K): ffmpeg lo decodifica en bucle al
    tamaño en que se dibuja; el vídeo se guarda una vez en `~/.cache/wlselector/videos-de-escenas/` (los que no se usan
    en un mes se borran). Los **rayos de luz** (capas de forma con el efecto `lightshafts`) se dibujan: su luz se
    suma a la escena.
  - **Marionetas** (el «puppet warp» de Wallpaper Engine: pelo que se mece, respiración, parpadeos, colas): la
    imagen se deforma con su esqueleto y sus animaciones, que se mezclan o se suman según sus capas de animación
    (con su ritmo, peso y visibilidad, también las ligadas a opciones). Los efectos se aplican a la imagen sin
    deformar, como en Wallpaper Engine (sus máscaras están pintadas sobre ella), y la malla se pone al final: así
    se montan también las marionetas hechas como recortables (cara, flequillo y mano repartidos por la imagen).
    Las capas enganchadas a un punto del esqueleto lo siguen; los huesos con físicas rebotan (un muelle con la masa,
    rigidez y rozamiento del autor), y los scripts pueden mover huesos (arrastrarlos con el ratón), darles impulsos
    y manejar las capas de animación (`getAnimationLayer`, `createAnimationLayer`, `playSingleAnimation`).
  - **Lo que aún no dibuja:** las deformaciones por vértice de algunas marionetas («blend shapes»; la malla se ve
    sin ellas) y algunos efectos de terceros con código que solo acepta HLSL. Se dibuja sin ello y se avisa:
    antes de descargar si la escena ya está en el equipo, y al terminar si no.
- **Fondos web y programas:** no se pueden usar.

## Gráficas antiguas

Con una gráfica de OpenGL 2.1 o menos (Intel hasta la primera generación de Core, Radeon anteriores a la HD 2000 y NVIDIA
hasta la GeForce 7), la aceleración puede colgar el controlador (`i915 GPU hang`). WLSelector la reconoce por su
identificador PCI, sin abrir OpenGL para preguntarlo, y entonces:

- La ventana, el selector y los iconos se dibujan **con el procesador** (`QT_QUICK_BACKEND=software`), sin efectos.
- Los vídeos se decodifican con el procesador (`hwdec=no`) y mpv usa el escalado más simple. mpv sigue mostrando el
  vídeo con la gráfica: es la única parte que aún usa OpenGL.
- Al importar o convertir vídeos propone una copia de 720p y 30 fps en H.264 fácil de decodificar (`-tune fastdecode`).

`wlselector gpu` dice qué modo se usa; `wlselector gpu old` y `wlselector gpu normal` lo fuerzan, y `auto` vuelve a detectarlo
(también con la variable `WLSELECTOR_GPU`). Comprobado en máquinas virtuales forzando el modo; falta probarlo en un equipo con
una de esas gráficas.

## Limitaciones conocidas

- Escritorios soportados: **KDE Plasma 6 (Wayland)**, **MATE**, **XFCE**, **LXQt** y los gestores de ventanas de X11 (i3, Openbox,
  IceWM, JWM, bspwm, Fluxbox…), **niri** y los compositores wlroots (Wayfire, sway, labwc…). GNOME, Cinnamon y COSMIC, no.
- En MATE, con un vídeo de fondo los iconos de Caja quedan tapados (funcionan, pero no se ven): usa los iconos de
  WLSelector o Meta+Alt+D.
- En X11 sin compositor con desenfoque el selector usa un fondo oscuro en lugar de cristal.
- En KDE, los vídeos necesitan el plugin Smart Video Wallpaper Reborn. `./install.sh` ofrece instalarlo para el usuario
  (`~/.local/share/plasma/wallpapers`, con `kpackagetool6`): versión 2.17.0 de GitHub con su suma SHA-256 fija en el script,
  probada en Plasma 6.3 y 6.8. Queda apuntado en `~/.local/share/wlselector/instalador/plugin-video` y `--uninstall` lo quita,
  salvo que el fondo de KDE lo esté usando y no confirmes (con `--yes`, se queda).

## Licencia

**PolyForm Noncommercial 1.0.0** (texto completo en [`LICENSE`](../LICENSE)). © 2026 Lost (LostXXI).

- Puedes usar, estudiar, modificar y compartir WLSelector para **cualquier fin no comercial** (uso personal,
  estudio, organizaciones sin ánimo de lucro…).
- **No** se puede vender ni usar para ganar dinero sin permiso del autor.
- Quien lo comparta (o comparta una versión modificada) debe incluir la licencia y la línea
  `Required Notice: Copyright © 2026 Lost (LostXXI) …` del archivo `LICENSE`.
- Cada archivo de código lleva su identificador `SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0` y la
  línea de autoría.

Las bibliotecas y programas que usa WLSelector (Qt, mpv, ffmpeg, yt-dlp, FreeType, goja —MIT— para los scripts de las
escenas…) conservan sus propias licencias.

---

## Paquete para Void / neko-void

`packaging/void/wlselector/` es una plantilla de `xbps-src`. Con ella se instala WLSelector sin compilar nada en cada equipo.

Para publicar una versión:

1. Crea y sube la etiqueta: `git tag v0.1.0 && git push origin v0.1.0`.
2. Copia la carpeta `wlselector` en `srcpkgs/` de [void-packages](https://github.com/void-linux/void-packages), pon en `version` el
   número de la etiqueta y calcula la suma del archivo: `xgensum -i wlselector` (del paquete `xtools`).
3. Pruébala: `./xbps-src pkg wlselector` y `sudo xbps-install --repository=hostdir/binpkgs wlselector`.
4. Para neko-void, mándala a [neko-pkgs](https://github.com/Neko-Void-Linux/neko-pkgs) con un *pull request* (lee antes su
   `CONTRIBUTING.md` y su política sobre IA: piden que la descripción la escribas tú y que los commits vayan firmados con `git commit -s`).

El paquete no instala los programas de vídeo, porque dependen del escritorio: los indica al instalarse. Tampoco toca la
configuración de cada usuario. Antes de quitarlo, cada uno puede devolver su escritorio a como estaba con `wlselector colors off`,
`wlselector x11-shortcut --remove` y, si usa los iconos de WLSelector, desactivándolos en Ajustes.

## Notas de desarrollo

### Arquitectura
Todo es Go, salvo el QML y un puente pequeño con Qt en C++, `internal/qml/puente.cpp` (cgo lo compila: no hay cmake ni moc).

- `internal/backend`: el contrato de cada escritorio. `internal/paper`: el modelo de un fondo.
- `internal/library`: biblioteca SQLite (`mattn/go-sqlite3`, con SQLite incluido).
- `internal/core`: orquestación (aplicar, siguiente/anterior, restaurar).
- `internal/wlr` y `internal/niri`: compositores wlroots y niri. `internal/pause`: cuándo se pausa y opciones de mpv.
- `internal/mate`: backend de MATE. Imágenes: gsettings `org.mate.background picture-filename`. Vídeo
  (`video.go`): `xwinwrap` (ventana tipo escritorio, sin entrada `-ni`) + `mpv` en bucle (con el sonido según Ajustes), ENCIMA de la
  ventana de escritorio de Caja. Marco sube Caja al cerrarse cualquier ventana: el vigilante escucha los cambios
  de apilado (`xprop -spy _NET_CLIENT_LIST_STACKING`) y sube el vídeo con `xdotool windowraise` (~50 ms, sin tocar
  Caja; recrear el escritorio de Caja queda como último recurso). Vídeo→vídeo se cambia por IPC (`loadfile`)
  en el mismo mpv; al pasar a imagen se cambia primero el fondo de Caja y luego se quita el vídeo. `stop` mata
  el vigilante y todos sus descendientes por /proc (no depende del grupo de procesos). Los clics atraviesan
  el vídeo hasta Caja. Caja pinta el fondo estático bajo los iconos (pseudo-transparencia), por eso no puede
  mostrarlos sobre el vídeo: `peek` desmapea y pausa el vídeo; bajo él Caja muestra un fotograma del vídeo. Un proceso propio `wlselector _mate-video` pausa
  por IPC de mpv según las ventanas (xprop: maximizada/completa, activa, cualquiera, nunca) y la batería; se
  relanza al iniciar sesión con `~/.config/autostart/wlselector-video.desktop`. Estado y ajustes en
  `~/.config/wlselector/mate.conf`.
- `internal/x11`: XFCE, LXQt y gestores de ventanas de X11. `internal/xvideo`: el vídeo en X11 (vigilante, mpv y xwinwrap), común con
  MATE. `internal/xwin`: lo que se habla directamente con X11 (xgb): orden de las ventanas y fondo de la ventana raíz.
- `internal/rcfile`: el bloque marcado de WLSelector en los archivos de configuración ajenos, y edición de `.ini`.
- `internal/colors`: colores del sistema según el fondo.
- `internal/plasma`: backend de KDE Plasma (`plasma-apply-wallpaperimage` para imágenes; script por
  D-Bus a `org.kde.plasmashell /PlasmaShell evaluateScript` para el plugin de vídeo).
- `internal/apps`: programas predeterminados (`mimeapps.list`) y lanzadores. `internal/gpu`: gráficas antiguas.
- `internal/appimage`: saca el icono de un AppImage sin ejecutarlo (lector de squashfs).
- `internal/wepkg`: lector de los paquetes de Wallpaper Engine (`scene.pkg`) y sus texturas `.tex`.
- `internal/scene`: motor de escenas (capas, efectos con los shaders de Wallpaper Engine, animaciones) con OpenGL sin
  ventana; graba el bucle con ffmpeg.
- `internal/steam`: SteamCMD (instalar, iniciar sesión leyendo sus preguntas, descargar del Workshop de Wallpaper Engine),
  la búsqueda en la página pública del Workshop, la API pública de los fondos y `project.json`.
- `internal/hw`: tarjetas gráficas (integrada/dedicada), lo que decodifica cada una (VA-API con purego) y a qué formato convertir.
- `internal/workshop`: búsquedas en Wallhaven, caché y descargas.
- `internal/icons`: iconos del escritorio (modelo común, pcmanfm-qt y Caja). `internal/caja`: colocación y dibujo como Caja.
- `cmd/wlselector`: la CLI (y `media.go`: ffprobe/ffmpeg).
- `cmd/wlselector-gui`: la interfaz. Llama a la CLI con `--json` en segundo plano, así la ventana nunca se bloquea.
- `internal/qml`: el puente. QML escribe en `Native.call` y la respuesta se lee en `NativeAnswer.text`, un objeto JS que
  QML no vigila (leída en la propia propiedad, las expresiones se repetían en bucle). Qt vive en el hilo principal; las
  goroutines entran con `qml.Post`.
- `app/qml`: el QML, incluido en el programa con `go:embed`. El selector es `Hud.qml`; en Wayland, si existe
  `org.kde.layershell`, se carga `HudWayland.qml` (el mismo HUD + layer-shell). En X11 es una ventana a pantalla completa
  siempre encima.

### Decisiones
- La CLI se analiza a mano para minimizar dependencias.
- Plasma conserva la configuración de plugins inactivos (p. ej. `Image=`), por eso `current()` se guía por
  `wallpaperplugin=` y no por la última clave vista.
- Si `plasmashell` está colgado, `/PlasmaShell` no existe y WLSelector informa «plasmashell no responde por D-Bus».
- Conversión de vídeo con `libx264` a prioridad baja (`nice -n 10`): en Intel UHD 620 + iHD + ffmpeg 6.1,
  `scale_vaapi` falla al redimensionar y el camino híbrido VA-API fue más lento y con archivos más grandes.
- Un atajo de servicio registrado en caliente por D-Bus en kglobalaccel no lanza el programa hasta volver a
  iniciar sesión; por eso el `.desktop` lleva `X-KDE-Shortcuts`. En Plasma 6 kglobalaccel vive dentro de `kwin_wayland`
  (reiniciar `plasma-kglobalaccel.service` no recarga nada). Plasma 6.8 encuentra el atajo en `applications/`; Plasma 6.3 no
  (ni siquiera en la entrada principal), solo en `kglobalaccel/`, que es donde lo ponen las aplicaciones de KDE. Por eso
  `install.sh` (y el paquete de Void, en `/usr/share/kglobalaccel`) deja ahí un enlace al `.desktop`.

### Estilo del selector (Dark Aero)
Ventana transparente con desenfoque de KWin (`KWindowEffects::enableBlurBehind`, opcional vía
KF6WindowSystem), paneles de cristal con brillo, acento turquesa (#39C5BB), halo (`RectangularShadow`) en la
tarjeta activa. La ilustración opcional la elige el usuario en Ajustes; se copia a
`~/.local/share/wlselector/mascota.*` y se «hornea» una vez (recortada y fundida) en
`~/.cache/wlselector/hud-art-*.png`, de modo que el selector dibuja una sola imagen sin efectos.

### Iconos de los AppImage

En el escritorio, un AppImage se ve con su propio icono, como en los gestores de archivos. `internal/appimage` lo lee sin
ejecutar el AppImage: el archivo es un ELF pequeño con un squashfs pegado detrás, y el icono es `.DirIcon` en su raíz
(normalmente un enlace a un PNG o SVG). Lector propio de squashfs 4.0 (gzip y zstd); para zstd se usa el descompresor que
trae Go para las secciones comprimidas de los ELF (`debug/elf`), envolviendo cada bloque en un ELF mínimo en memoria, así
no hace falta otra librería. Comprueba todos los tamaños y posiciones (un AppImage puede venir de cualquier sitio; probado
con archivos estropeados a propósito). El icono se guarda en `~/.cache/wlselector/iconos-appimage/` y solo se vuelve a leer
si el archivo cambia (o si cambia el lector: la versión del lector va en la clave de la caché). Los AppImage comprimidos
con xz, lz4 o lzo (raros) y los de tipo 1 (ISO 9660, antiguos) se ven con el icono genérico.

**En el gestor de archivos (pcmanfm-qt, Caja, Thunar, Nautilus…):** la ventana de WLSelector y sus iconos del escritorio
dejan un miniaturizador (especificación de miniaturas de freedesktop) en
`~/.local/share/thumbnailers/wlselector-appimage.thumbnailer`, que llama a `wlselector-gui --appimage-thumb %i %o %s`: el
mismo lector y Qt sin ventana (`QT_QPA_PLATFORM=offscreen`) dibujan el icono en PNG (los SVG a su tamaño; ~40 ms por
AppImage). Así los AppImage también tienen su icono cuando el escritorio es el de pcmanfm-qt (lo predeterminado en
wlroots) o Caja. Apunta al programa con su ruta completa: si se mueve la carpeta portable, se actualiza al abrir WLSelector.
Si ya hay otro miniaturizador para `application/vnd.appimage`, WLSelector no pone el suyo; la versión portable tampoco
sustituye el de un WLSelector instalado en el equipo (al desconectar el pendrive, los iconos se perderían). El
desinstalador lo quita (el portable, solo si es el suyo). pcmanfm-qt solo lee los miniaturizadores al arrancar: cuando
WLSelector pone o cambia el suyo, reinicia el escritorio de pcmanfm-qt (`pcmanfm-qt --desktop`, con sus mismos argumentos
y entorno) para que los AppImage del escritorio cambien de icono enseguida (probado en Artix + Wayfire). Dolphin no usa
miniaturizadores de este tipo. Para que se vea, el gestor de archivos tiene que tener las miniaturas activadas y su
límite de tamaño tiene que dejar pasar el AppImage: pcmanfm-qt no limita los miniaturizadores externos
(`MaxExternalThumbnailFileSize=-1`), pero Caja trae 10 MB (*Preferencias → Vista previa → Solo para archivos menores
de*) y casi todos los AppImage pesan más; WLSelector no cambia ese ajuste por su cuenta (probado en MATE subiéndolo).

### Iconos del escritorio en MATE (imitación de Caja)

`wlselector-gui --desktop` en X11 abre una ventana transparente (Marco compone) que imita el escritorio de
Caja 1.28. El código está en `internal/caja/layout.go` (colocación, traducida de `caja-icon-container.c` y
`caja-icon-canvas-item.c`), `internal/caja/caja.go` (nombres, ajustes y archivos) y `internal/caja/gtk.go` (las funciones
de Pango, cairo, GIO y AT-SPI, que se cargan al ejecutar con `purego`: no hacen falta para compilar) y
`internal/icons/caja.go` (qué iconos hay y dónde, y el modelo); la ventana es `app/qml/DesktopIconsX11.qml` y el contenido,
compartido con la de Wayland (pcmanfm-qt), `app/qml/DesktopIconsContent.qml`.

- **Lo mismo que lee Caja:** GSettings `org.mate.caja.desktop` (letra, límite de líneas, iconos de Equipo,
  Carpeta personal, Papelera y Red), `org.mate.caja.icon-view` (zoom, pies de icono), `org.mate.caja.preferences`
  (clic simple, ocultos, confirmar papelera, miniaturas, «texto en los iconos»), `org.mate.interface` (tema de
  iconos y letra del sistema) y `org.mate.font-rendering`; el DPI exacto de XSETTINGS (`Xft/DPI`, p. ej.
  96,246, no 96); los nombres de los iconos especiales traducidos por Caja (gettext, dominio `caja`) y los
  textos de sus menús.
- **Posiciones:** las de Caja, en sus metadatos (`metadata::caja-icon-position` de GVfs y
  `~/.config/caja/desktop-metadata` para los especiales), y se guardan ahí al moverlos: se puede cambiar
  entre Caja y WLSelector sin perder nada. Se respetan «Mantener alineado» (rejilla 78×20 de Caja al soltar)
  y «Bloquear la posición de los iconos».
- **Colocación de los iconos sin posición**, comprobada contra Caja por accesibilidad (AT-SPI): Caja coloca
  como un contenedor genérico (letra del sistema, límite de líneas de las vistas, zoom estándar), ordenando
  por nombre con las carpetas primero (`g_utf8_collate_key_for_filename`), y busca el primer hueco libre
  columna a columna; después aplica la letra, el límite y el zoom del escritorio sin recolocar (con otro
  zoom recorta cada icono a la pantalla). Los nombres se miden y se **dibujan con Pango** igual que Caja
  (espacios de ancho cero tras `_ - .`, cortes por palabra y letra, «…»), con su sombra
  (`text-shadow: 1px 1px` negro al 80 %).
- **Al activarlo** se leen por AT-SPI las posiciones que tiene Caja en pantalla y se guardan (Caja no
  siempre guarda las de los iconos que coloca él solo), y se apaga su escritorio
  (`org.mate.background show-desktop-icons false`); al desactivarlo se restaura el valor anterior.
- **Capas de X11:** la ventana es de tipo escritorio (`_NET_WM_WINDOW_TYPE_DESKTOP`) y con los iconos de
  WLSelector el vídeo (xwinwrap) también (`-fdt`): Marco deja las dos en su capa más baja y «Mostrar
  escritorio» no las oculta. Los iconos se mantienen encima del vídeo reaccionando a cada cambio de
  `_NET_CLIENT_LIST_STACKING`. Sin los iconos de WLSelector el vídeo vuelve a ser una ventana normal «debajo»
  (para que un clic en Caja no la tape).
- Verificado en la VM neko-mate: nombres con distintas letras, límites de líneas y zooms (72 y 96: 21/21;
  32: 20/21, un caso límite de Pango), posiciones guardadas también fuera de pantalla o solapadas (21/21),
  capturas píxel a píxel (iconos idénticos y nombres en la misma posición), arrastre con «Mantener
  alineado» y vuelta a Caja con la misma posición, recuadro de selección, menús, «Mostrar escritorio»,
  1280×800 y 1920×1080, y arranque tras reiniciar. La única diferencia visible es el suavizado de color de
  las letras: Caja las dibuja sobre su propio fondo opaco y WLSelector sobre una ventana transparente.

### Pruebas en MATE
Máquina virtual QEMU/KVM con la ISO de neko-void MATE (X11, Caja + Marco + mate-panel): aplicar imágenes
(CLI, ventana y selector con teclado), «Registrar atajo» y Meta+Alt+W, vídeo de fondo (se mueve, pausa con
ventana maximizada y en modo «ventana activa», vuelve a imagen restaurando iconos, sobrevive a un reinicio)
comprobados con capturas de la VM. El rendimiento del vídeo no se midió: la VM decodifica por software.

### Rendimiento (Intel i7-8550U, UHD 620, 1920×1080)
- WLSelector cerrado: 0 MiB. Selector: ~62 MiB (PSS) y ~190 ms hasta el primer fotograma (enchufado).
  Ventana principal: ~73 MiB, sin crecimiento apreciable tras horas abierta. Cada llamada a la CLI: 7-8 ms.
- Optimización del selector: 87,5 → 61,5 MiB y 211 → 198 ms (medianas de 8 aperturas alternadas) al hornear
  la ilustración, sustituir el `MultiEffect` del fondo por una miniatura de 48 px ampliada y decodificar las
  tarjetas a 420 px.
- Fondo de vídeo (plasmashell): imagen estática 0,6 % CPU / 361 MiB · vídeo 4K 25,8 % / 497 MiB ·
  el mismo vídeo a 1080p30 22,0 % / 397 MiB · en pausa 3,1 %. Decodificar por VA-API cuesta ~3 %; el resto
  es la tubería de Qt Multimedia del plugin.
- Probado sin ganancia útil: estilo Fusion (−2 MiB), `MALLOC_ARENA_MAX=2`, `QSG_RENDER_LOOP=basic`.
- En batería (gobernador `powersave`) los tiempos de apertura varían mucho (280-800 ms).
