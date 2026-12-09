# WLSelector

Pon **imágenes y vídeos** como fondo de pantalla en **Void Linux** / neko-void, con **KDE Plasma**, **MATE**, **XFCE**, **LXQt**, **niri** o
un gestor de ventanas (i3, Openbox, IceWM, JWM, bspwm, Fluxbox, Wayfire, sway, labwc…).
También fuera de neko-void: **Debian 13** con **KDE Plasma**, y **Arch / Artix** con **Wayfire**, sway, labwc u otro
compositor wlroots.
Trae un buscador de fondos (**Workshop**) y un **instalador de fondos con enlaces**: pegas un enlace (YouTube,
Reddit…) y lo descarga en la calidad que elijas.

> **Antes se llamaba NekoWall.** Si lo tenías instalado, al instalar WLSelector se muda solo: tus ajustes, tu
> biblioteca, tus favoritos, SteamCMD y tu sesión de Steam pasan al nombre nuevo, y tu fondo sigue puesto (ver
> [Actualizar desde NekoWall](#actualizar-desde-nekowall)).

## Instalación paso a paso

### Paso 1 · Comprueba tu escritorio

Abre una terminal y escribe:

```bash
echo $XDG_CURRENT_DESKTOP
```

- Si sale **KDE**, **MATE**, **XFCE**, **LXQt**, **niri**, **wayfire**, **sway**, **labwc**, **Hyprland** o un gestor de
  ventanas de X11 (**i3**, **Openbox**, **IceWM**, **JWM**, **bspwm**, **Fluxbox**…) → sigue al paso 2. Si no sale nada y usas uno
  de esos, también.
- Si sale **GNOME**, **Cinnamon** o **COSMIC** → todavía no es compatible, lo siento.

### Paso 2 · Descarga WLSelector

```bash
git clone https://github.com/LostXXI/wlselector.git
cd wlselector
```

> **Sin compilar:** en [Releases](https://github.com/LostXXI/wlselector/releases) está la versión **precompilada**
> (`wlselector-<versión>-linux-x86_64.tar.gz`: descomprímela y sigue con el paso 3; el instalador no compila nada) y la
> **portable** (`…-portable-…`: se usa desde su carpeta o un USB, sin instalar; lee su `LEEME.txt`). Necesitan glibc 2.34
> y Qt 6.8 o más nuevos.

> ¿Sale `git: command not found`? Instálalo primero con `sudo xbps-install -S git` (o `doas` en vez de `sudo`);
> en Debian, con `sudo apt install git`.

### Paso 3 · Ejecuta el instalador

```bash
./install.sh
```

Responde **S** (sí) a todas las preguntas y escribe tu contraseña cuando la pida.
Tarda unos minutos: instala lo que falte y compila el programa. Cuando termine, WLSelector estará en el
menú de aplicaciones.

> Si sale un error con **«unresolvable shlib»**, tu sistema necesita actualizarse. El instalador **no lo hace por ti**
> (actualizar puede cambiar el núcleo y recompilar drivers como NVIDIA): te avisa de qué se actualizaría.
> Actualiza tú con `sudo xbps-install -Su`, reinicia, comprueba que todo arranca y vuelve a ejecutar `./install.sh`.

> **Debian 13 con KDE Plasma:** el instalador usa `apt` (solo ejecuta `apt-get update`, que trae la lista de paquetes al
> día: no actualiza el sistema). Debian trae Go 1.24 y WLSelector necesita el 1.25: Go lo descarga solo para compilar y lo
> guarda en la carpeta `build/`, sin tocar el tuyo. `matugen` (colores del sistema según el fondo) no está en Debian:
> el instalador ofrece descargar el binario oficial en `~/.local/bin`, comprobando su suma. Si al instalar Debian pusiste
> contraseña de root, tu usuario no puede usar `sudo`: ejecuta `su -c 'adduser TU_USUARIO sudo'`, cierra sesión y vuelve a entrar.

> **Arch / Artix con Wayfire, sway, labwc…:** el instalador detecta el compositor aunque `XDG_CURRENT_DESKTOP`
> diga otra cosa (p. ej. `LXQt`), instala lo de los repos con `pacman` y `mpvpaper`/`lswt` con `yay` o `paru`.
> Si usas **Waywallen** u otro gestor de fondos (swww, wpaperd, hyprpaper), te ofrece desactivarlo: su línea
> de arranque queda comentada (con copia `wayfire.ini.antes-de-wlselector`). Si usas los iconos de
> **pcmanfm-qt**, no hay que tocar nada: WLSelector pone el vídeo detrás de ellos.

**Opciones del instalador** (se pueden combinar, por ejemplo `./install.sh --yes --niri`):

| Opción | Qué hace |
|---|---|
| `--yes` o `-y` | Responde «sí» a todo: instala sin hacer preguntas |
| `--dry-run` | Muestra lo que haría, sin instalar ni cambiar nada (para mirar antes) |
| `--uninstall` | Desinstala WLSelector sin dejar restos (igual que `desinstalar.sh`; mira [Desinstalar](#actualizar-o-desinstalar)) |
| `--deps-only` | Solo instala los paquetes que faltan, sin compilar WLSelector |
| `--kde` / `--mate` / `--xfce` / `--lxqt` / `--x11` / `--niri` / `--wlroots` | Elige el escritorio a mano (normalmente lo detecta solo; `--x11` = i3, Openbox, IceWM, JWM…; `--wlroots` = Wayfire, sway, labwc…) |
| `--help` o `-h` | Muestra esta ayuda |

### Paso 4 · Solo KDE: cierra sesión y vuelve a entrar

Hazlo **una vez**, para que funcione el atajo **Meta+Alt+W**. (En los demás no hace falta: el atajo funciona al momento.)

**Vídeos de fondo en KDE:** necesitan el plugin *Smart Video Wallpaper Reborn*. Si no lo tienes, el instalador pregunta si
lo instala para tu usuario (descarga la versión oficial y comprueba su suma). Si dijiste que no, vuelve a ejecutar
`./install.sh`, o instálalo a mano: clic derecho en el escritorio → **Configurar el escritorio y el fondo de pantalla…** →
**Obtener nuevos complementos…** → búscalo → **Instalar**. Sin él, las imágenes funcionan igual.

### Paso 5 · Añade tus fondos

1. Abre **WLSelector** desde el menú.
2. Copia tus imágenes y vídeos en la carpeta **`WLSelector`**, dentro de tu carpeta de **Imágenes**
   (`~/Pictures/WLSelector`; si venías de NekoWall, `~/Pictures/nekowallpapers`). WLSelector la crea solo y lo que
   copies ahí **aparece automáticamente**.
   El botón **Mis fondos** la abre. ¿Ya tienes tus fondos en otra carpeta? Usa **Añadir carpeta…**.
   ¿No tienes fondos? Entra en **Workshop** (menú de la izquierda) y descárgalos con un clic.
3. Pulsa **Aplicar** en el que quieras. ¡Listo! 🎉

## Versión portable

¿Quieres llevar WLSelector en un USB o probarlo sin instalarlo? Pon un archivo vacío llamado `portable` junto a `wlselector` y
`wlselector-gui`: todo lo suyo (ajustes, biblioteca, cachés) se guarda en la carpeta `datos` de al lado y los fondos nuevos
en `fondos`, también al lado. Si mueves la carpeta, la biblioteca la sigue. Para quitarlo, `./desinstalar.sh`
dentro de la carpeta.

La portable empieza en **modo prueba**: los fondos son solo para esta sesión, no se añade nada al arranque y, al iniciar
la próxima sesión (o al cerrar WLSelector eligiendo *Quitar el fondo*), el escritorio queda como estaba, aunque el
pendrive ya no esté. Si usas otro programa de fondos (Waywallen, swww…), no se desactiva. Para que los fondos se queden,
activa *Ajustes → Versión portable → Mantener el fondo al iniciar sesión*. Más detalles en [DETALLES](docs/DETALLES.md#versión-portable).

📖 **Tutorial paso a paso:** [WLSelector en un pendrive](docs/PORTABLE-USB.md) (formato del pendrive, abrirlo, el modo
prueba, expulsarlo y qué hacer si no abre).

## Atajos de teclado

*Meta = tecla Windows.*

| Atajo | Qué hace |
| --- | --- |
| **Meta+Alt+W** | Abre el selector rápido (desde cualquier sitio) |
| ← → / ↑ ↓ | En el selector: moverse entre vídeos / imágenes |
| **Enter** · **Esc** | En el selector: aplicar · cerrar |
| **P** | En el selector, con varias pantallas: elegir en cuál se aplica (o en todas) |
| **Meta+Alt+D** | En MATE, XFCE y LXQt, con un vídeo que tapa los iconos: verlos (otra vez para volver) |

## Si algo no funciona

| Problema | Solución |
| --- | --- |
| Meta+Alt+W no hace nada en KDE | Cierra sesión y vuelve a entrar una vez |
| En KDE los vídeos no se aplican | Falta el plugin de vídeo: vuelve a ejecutar `./install.sh` y responde «s» (paso 4) |
| En MATE no veo los iconos con un vídeo de fondo | El instalador te ofrece los iconos de WLSelector; si dijiste que no, activa *Ajustes → Iconos del escritorio → Usar los iconos del escritorio de WLSelector*: se ven encima del vídeo, igual que los de Caja (o pulsa **Meta+Alt+D** para verlos un momento) |
| En XFCE o LXQt no veo los iconos con un vídeo de fondo | Activa *Ajustes → Iconos del escritorio → Usar los iconos del escritorio de WLSelector*, o pulsa **Meta+Alt+D**. En LXQt hace falta un compositor, por ejemplo `picom` |
| En IceWM el fondo no vuelve al entrar | Elige la sesión **IceWM Session** en la pantalla de entrada: la otra no ejecuta los programas de inicio |
| En bspwm no funciona Meta+Alt+W | Tiene que estar en marcha `sxhkd`, el programa que lleva los atajos |
| Equipo antiguo: la imagen se congela o la gráfica se reinicia | WLSelector detecta las gráficas antiguas (OpenGL 2.1 o menos) y usa un modo seguro. Si no detecta la tuya, ejecuta `~/.local/bin/wlselector gpu old` y vuelve a poner el fondo. Para volver a lo normal: `wlselector gpu auto` |
| `wlselector: command not found` | Añade `export PATH="$HOME/.local/bin:$PATH"` a tu `~/.bashrc` (el menú y los atajos funcionan igual) |

¿Otra cosa? Abre un [*issue*](https://github.com/LostXXI/wlselector/issues) y pega lo que sale al ejecutar
`~/.local/bin/wlselector status`.

## Actualizar o desinstalar

**Actualizar:** dentro de la carpeta `wlselector`, ejecuta `git pull` y después `./install.sh`.

**Icono propio:** guarda tu imagen como `~/.local/share/icons/hicolor/256x256/apps/wlselector.png` y vuelve a ejecutar
`./install.sh`: el menú, el escritorio y la barra de tareas usan tu icono en vez del genérico de fondos.

### Actualizar desde NekoWall

WLSelector se llamaba NekoWall. En la carpeta del código de siempre, `git pull` y `./install.sh` (GitHub redirige
el repositorio viejo al nuevo). El instalador lo ve y muda lo tuyo:

- Tus **ajustes, biblioteca y favoritos, SteamCMD con tu sesión de Steam y las cachés** pasan de `nekowall` a
  `wlselector` (en `~/.config`, `~/.local/share` y `~/.cache`). Se mueven, no se copian: es instantáneo.
- Se quitan el programa `nekowall`, su arranque y sus atajos, y se ponen los de WLSelector (Meta+Alt+W sigue igual;
  en KDE, cierra sesión y vuelve a entrar una vez). En KDE, si tenías NekoWall fijado en la barra de tareas, en su
  sitio queda WLSelector.
- Si te habías puesto un **icono propio** para NekoWall (`nekowall.png` en `~/.local/share/icons`), pasa a llamarse
  `wlselector.png` y WLSelector lo usa en el menú, en el escritorio y en la barra de tareas.
- El fondo de cada pantalla se vuelve a poner, ya con WLSelector (en KDE, también el de las pantallas que ahora no
  están conectadas).
- **Tu carpeta de fondos sigue siendo `~/Pictures/nekowallpapers`**: no se mueve ni se renombra (las instalaciones
  nuevas usan `~/Pictures/WLSelector`).

La versión portable muda sus ajustes, su biblioteca y su SteamCMD (la carpeta `datos`) la primera vez que la abres.

**Desinstalar:** en cualquier carpeta,

```bash
wlselector-desinstalar
```

(o `./desinstalar.sh` dentro de la carpeta `wlselector`, que es lo mismo que `./install.sh --uninstall`). No deja restos:

- **Quita el fondo que puso WLSelector.** Vuelve el que tenía tu escritorio antes de usarlo por primera vez o, si no se sabe
  (instalaciones anteriores a esta versión), el predeterminado del escritorio. Los vídeos se paran.
- Borra el programa, sus atajos y su arranque, y devuelve los iconos a tu escritorio de siempre.
- Borra sus ajustes, la biblioteca, las cachés y miniaturas, SteamCMD y tu sesión de Steam.
- Te enseña los **paquetes que instaló WLSelector** y te pregunta si los quitas. Los que ya tenías antes, o los que ahora usa
  otro programa, no se tocan (`--keep-packages` los deja todos). En KDE también quita el plugin de vídeo, si lo instaló él.

**Tus fondos no se tocan:** `~/Pictures/WLSelector` (o `~/Pictures/nekowallpapers`, si venías de NekoWall) y las
carpetas que añadiste se quedan donde están. Para mirar antes
sin cambiar nada, añade `--dry-run`.

---

## ¿Qué es WLSelector y cómo funciona?

WLSelector es un gestor de fondos de pantalla. Reúne tus imágenes y vídeos en una **biblioteca** con
miniaturas y te deja cambiarlos con un clic o con el **selector rápido** (Meta+Alt+W), que muestra tus
fondos en dos carruseles: vídeos en horizontal e imágenes en vertical.

- **No copia tus archivos**: solo recuerda dónde están.
- **Tiene su propia carpeta** (`~/Pictures/WLSelector`) y **vigila tus carpetas**: si copias o borras
  fondos en ellas, la biblioteca se actualiza sola.
- **Workshop**: busca y descarga fondos de [Wallhaven](https://wallhaven.cc) sin salir de WLSelector (solo
  contenido apto). Se guardan en su carpeta y aparecen solos en la biblioteca.
- **Instalador de fondos con enlaces** («Descargar con enlace», el botón azul de la Biblioteca): pega un
  enlace de YouTube, Reddit, una página con vídeo o un archivo directo, mira la vista previa y elige la
  calidad (de menor a mayor). Se descarga sin audio, o con él si marcas «Con audio».
- **Fondos de Wallpaper Engine** (Workshop de Steam): en *Workshop → Steam · Wallpaper Engine* buscas y exploras su
  Workshop (por popularidad, género, resolución…) y ves tus suscripciones; también puedes pegar el enlace de un fondo en
  «Descargar con enlace». Solo se usa el Workshop de Wallpaper Engine: el de otros juegos no. Hace falta una cuenta de Steam con Wallpaper Engine, pero **no hay que abrirlo** ni instalar Steam: WLSelector
  usa SteamCMD, el descargador oficial de Valve, y se queda solo con el vídeo, que funciona sin conexión. El contenido
  para adultos está bloqueado hasta que lo actives en *Ajustes → Cuenta de Steam*. Las **escenas** (imágenes con
  efectos animados, partículas, textos y relojes, scripts, modelos 3D y marionetas) WLSelector las dibuja él mismo, en
  vivo: reaccionan al ratón (el paralaje de su autor y, si quieres, una **cámara que sigue al ratón**: *Ajustes →
  Escenas* o las opciones de cada escena), a la música y a lo que suena en los reproductores. Con una gráfica antigua
  se ven como un vídeo en bucle. Necesitan Wallpaper Engine instalado con SteamCMD (usa sus shaders, sin abrirlo).
- **Varias pantallas**: cada una puede tener su propio fondo (imagen o vídeo). El fondo se aplica en la
  pantalla donde está el ratón, o eliges otra (o todas) con el botón del selector o de la biblioteca.
- **Colores según el fondo** (opcional, desactivado al principio): *Ajustes → Colores del sistema*. Al cambiar de fondo,
  los programas GTK y las carpetas toman los colores de la imagen; en KDE, el color de énfasis. Al desactivarlo vuelve
  tu tema.
- **Se adapta a tu gráfica**: averigua qué gráficas tienes (integrada y dedicada) y qué formatos de vídeo decodifica
  cada una. Al importar o descargar un vídeo que tu gráfica no decodifica (p. ej. AV1), te ofrece convertirlo a uno que
  sí, con el más conveniente marcado. Lo ves en *Ajustes → Tu equipo y los vídeos*.
- **Ahorra batería**: pausa el vídeo de fondo cuando una ventana lo tapa o la batería está baja.
- **Cerrado no gasta memoria**: no deja nada funcionando en segundo plano.
- Detecta solo tu escritorio: en **KDE** usa las herramientas de Plasma, en **MATE, XFCE, LXQt y los
  gestores de X11** reproduce el vídeo con `mpv` detrás de tus ventanas y en **niri** pone las imágenes con Noctalia (o awww) y los vídeos con
  `mpvpaper`. Con Noctalia, los colores del sistema siguen al fondo.

Está hecho en Go, con la interfaz en Qt/QML. Instalación manual, uso desde la terminal y detalles
técnicos: [docs/DETALLES.md](docs/DETALLES.md).

## Licencia

© 2026 **Lost (LostXXI)**. WLSelector usa la licencia **PolyForm Noncommercial 1.0.0** ([`LICENSE`](LICENSE)):
puedes usarlo, modificarlo y compartirlo libremente **sin fines comerciales**. Venderlo o usarlo para ganar
dinero requiere permiso del autor.
