# NekoWall en un pendrive, paso a paso

Con la versión portable llevas NekoWall y tus fondos en un pendrive y lo usas en cualquier PC con Linux **sin
instalarlo**. Todo lo suyo (ajustes, biblioteca, miniaturas) se queda dentro de la carpeta del pendrive, y al terminar el
escritorio de ese PC vuelve a quedar como estaba.

> Resumen para quien tenga prisa: descomprime `nekowall-…-portable-linux-x86_64.tar.gz` en el pendrive, abre la carpeta
> y haz doble clic en `nekowall-gui`. Si no abre, ejecuta `./install.sh` dentro de esa carpeta (instala lo que le falte
> al PC) y vuelve a intentarlo.

## 1. Lo que necesitas

- Un **pendrive** con algo de espacio libre: NekoWall ocupa unos 20 MB, y tus fondos lo que ocupen ellos (los vídeos y
  las escenas pesan bastante: cuenta con varios GB si vas a llevar muchos).
- Un **PC con Linux** de 64 bits y un sistema no muy antiguo: glibc 2.34 y Qt 6.8 o más nuevos (Debian 13, Fedora 41,
  Ubuntu 25.04, Arch, Void…; Debian 12 y Ubuntu 24.04 se quedan cortos).
  NekoWall funciona en KDE Plasma, MATE, XFCE, LXQt, Wayfire, niri, sway, Hyprland, labwc, i3, Openbox y similares.
- El archivo de la versión portable: `nekowall-<versión>-portable-linux-x86_64.tar.gz`, de la página de
  [versiones de NekoWall](https://github.com/LostXXI/nekowall/releases) en GitHub.

### ¿Qué formato debe tener el pendrive?

El formato es la forma en que el pendrive guarda los archivos. Casi todos vienen de fábrica en **FAT32** o **exFAT**.

| Formato | ¿Funciona? |
| --- | --- |
| **NTFS** (el de Windows) | Sí, todo. Lo hemos probado. Se lee también en Windows. |
| **ext4** (el de Linux) | Sí, todo. Solo se lee en Linux. |
| **FAT32 / exFAT** | Casi todo: NekoWall, tus fondos y Wallhaven funcionan, pero **no se pueden descargar fondos del Workshop de Steam** (SteamCMD necesita cosas que esos formatos no tienen). |

Si ya tienes cosas en el pendrive **no lo formatees**: formatear lo borra todo. Si quieres cambiar el formato, copia
antes lo tuyo a otro sitio. En KDE se hace con *Gestor de particiones* (KDE Partition Manager); en GNOME o MATE, con
*Discos*: elige el pendrive, «Formatear partición» y NTFS.

## 2. Poner NekoWall en el pendrive

1. Conecta el pendrive. El escritorio lo **monta** solo (lo prepara para usarlo) y suele abrirlo en el gestor de
   archivos (Dolphin en KDE, Caja en MATE, Thunar en XFCE…). Si no, ábrelo desde la barra lateral del gestor de
   archivos.
2. Copia ahí el archivo `nekowall-…-portable-linux-x86_64.tar.gz`.
3. Descomprímelo: clic derecho sobre el archivo → **Extraer aquí** (en KDE: *Extraer → Extraer archivo aquí*).
   Aparece una carpeta `nekowall-…-portable-linux-x86_64`. Puedes cambiarle el nombre, por ejemplo a `NekoWall`.
4. Ya puedes borrar el `.tar.gz`.

Dentro de la carpeta verás:

| Archivo o carpeta | Qué es |
| --- | --- |
| `nekowall-gui` | El programa: **este es el que abres**. |
| `nekowall` | El núcleo (lo usa la ventana; también sirve desde la terminal). |
| `portable` | Un archivo que le dice a NekoWall «guarda todo aquí, no en el PC». No lo borres. |
| `install.sh` | Instala en el PC lo que le falte para que NekoWall funcione (no instala NekoWall). |
| `desinstalar.sh` | Deja el PC como estaba y borra los datos de NekoWall del pendrive (tus fondos se quedan). |
| `LEEME.txt` | Un resumen de esto. |
| `datos/` | Aparece al usarlo: ajustes, biblioteca y miniaturas. |
| `nekowallpapers/` | Aparece al usarlo: los fondos que descargas o copias. Puedes meter aquí tus imágenes y vídeos. |

## 3. Abrirlo en un PC

1. Conecta el pendrive y abre su carpeta `NekoWall`.
2. Haz **doble clic en `nekowall-gui`**.
   - KDE puede preguntar qué hacer con el archivo: elige **Ejecutar**.
   - Si se abre un editor de texto o no pasa nada, usa la terminal (siguiente apartado).

### Desde la terminal

Abre una terminal (en KDE: *Konsole*) y escribe:

```sh
cd "/run/media/$USER/NOMBRE-DEL-PENDRIVE/NekoWall"
./nekowall-gui
```

Cambia `NOMBRE-DEL-PENDRIVE` por el nombre con que aparece el pendrive (el que ves en el gestor de archivos; en Debian
y Ubuntu la carpeta suele ser `/media/$USER/…` en vez de `/run/media/$USER/…`). Un truco: escribe `cd ` (con el
espacio), arrastra la carpeta `NekoWall` desde el gestor de archivos a la terminal y pulsa Intro.

### La primera vez en un PC: `install.sh`

NekoWall necesita algunos programas del sistema (Qt para la ventana, ffmpeg y mpv para los vídeos…). Muchos PC ya
los tienen. Si NekoWall no abre, o te dice que falta algo, ejecuta en la carpeta del pendrive:

```sh
./install.sh
```

- Mira qué escritorio usas y **solo instala lo que falte**, con el gestor de paquetes de tu sistema. Te pedirá tu
  contraseña (la de `sudo`) para eso. NekoWall en sí no se instala: se sigue usando desde el pendrive.
- Solo hace falta una vez por PC. No actualiza el sistema.

## 4. Usarlo: el «modo prueba»

La portable empieza en **modo prueba**, pensado para usarla en un PC que no es tuyo:

- Los fondos que pongas son **solo para esta sesión**: al cerrar sesión o apagar, el escritorio vuelve a como estaba,
  **aunque ya no esté el pendrive**.
- No se añade nada al arranque del PC ni se registran atajos de teclado.
- Si el PC usa otro programa de fondos (Waywallen, swww…), NekoWall no lo desactiva: su fondo vuelve al terminar.
- En KDE Plasma, las escenas de Wallpaper Engine se ven en vivo (con el ratón, el sonido y la cámara que sigue al
  ratón) con el fondo «NekoWall · Escena», que la portable trae en su carpeta `plasma/`. Como Plasma solo carga los
  fondos de sus carpetas, la primera vez que pones una escena se copia a `~/.local/share/plasma/wallpapers` (unos
  130 KB); al terminar la prueba, y con `./desinstalar.sh`, se quita. Si NekoWall ya está instalado en ese PC, se usa
  el suyo y no se copia nada.

¿Es tu PC y quieres que el fondo se quede? En NekoWall: **Ajustes → Versión portable → Mantener el fondo al iniciar
sesión**. Desde entonces se comporta como la instalada. Para eso el pendrive tiene que estar conectado al iniciar
sesión: si no, los vídeos y las escenas no arrancan (las imágenes sí se quedan).

## 5. Terminar y quitar el pendrive

1. **Cierra NekoWall.** Si tienes un fondo de prueba puesto, pregunta:
   - **Quitar el fondo**: el escritorio vuelve ya a como estaba (recomendado si vas a desconectar el pendrive, porque
     los vídeos y las escenas se leen del pendrive mientras se ven).
   - **Dejarlo hasta cerrar sesión**: el fondo sigue hasta que cierres sesión.
2. **Expulsa el pendrive** antes de desconectarlo: en el gestor de archivos, el botón ⏏ junto al pendrive (o clic
   derecho → *Expulsar* / *Desmontar*). Si dice que está «en uso», es que algo del pendrive sigue abierto: comprueba que
   cerraste NekoWall y que no hay un vídeo de fondo de NekoWall puesto.

## 6. Problemas frecuentes

**«Permiso denegado» al abrirlo.** Algunos sistemas montan el pendrive sin permiso para ejecutar programas. Prueba en
este orden:

1. En la terminal, dentro de la carpeta: `chmod +x nekowall nekowall-gui install.sh desinstalar.sh` y vuelve a probar
   (en NTFS, FAT32 y exFAT esto no cambia nada; pasa al siguiente).
2. Desmonta el pendrive y vuelve a montarlo permitiendo ejecutar:
   ```sh
   udisksctl unmount -b /dev/sdX1
   udisksctl mount -b /dev/sdX1 -o exec
   ```
   (`/dev/sdX1` es el pendrive: lo ves con `lsblk`, por su tamaño).
3. Último recurso: copia la carpeta `NekoWall` del pendrive a tu carpeta personal y ábrela desde ahí. Sigue siendo
   portable (lo guarda todo en su carpeta); al terminar, vuelve a copiarla al pendrive para llevarte los cambios.

**Abre pero dice que la versión de glibc o de Qt es muy antigua.** El sistema de ese PC es anterior a lo que necesita
NekoWall (glibc 2.34 y Qt 6.8 o más nuevos: Debian 12 y Ubuntu 24.04, por ejemplo, no sirven).

**Los fondos no aparecen tras mover la carpeta.** No hace falta hacer nada: al abrir NekoWall desde el sitio nuevo
actualiza las rutas solo. Si un fondo estaba fuera de la carpeta del pendrive (por ejemplo en el disco del PC), en otro
PC no estará.

**Las descargas del Workshop de Steam no funcionan.** Si el pendrive es FAT32 o exFAT, es por el formato (ver el
apartado 1). Con NTFS o ext4 funcionan: la primera vez NekoWall descarga SteamCMD dentro de `datos/`.

## 7. Dejar el PC como estaba (por completo)

Si usaste *Mantener el fondo al iniciar sesión* y ya no quieres NekoWall en ese PC, ejecuta en la carpeta del pendrive:

```sh
./desinstalar.sh
```

Devuelve el fondo original, quita el arranque y los atajos, y borra `datos/` (la biblioteca y los ajustes). **Tus
fondos de `nekowallpapers/` se quedan.** Con `./desinstalar.sh --dry-run` ves antes lo que haría, sin hacerlo.

Más detalles técnicos en [DETALLES](DETALLES.md#versión-portable).
