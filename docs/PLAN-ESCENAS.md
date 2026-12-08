# Plan: escenas de Wallpaper Engine en NekoWall (en vivo, no vídeos)

Plan vivo: las casillas se marcan a medida que se hace cada parte. Lo revisa Lost.

## Dónde estamos

- NekoWall ya tiene motor propio (`internal/scene`, `internal/wepkg`): capas de imagen, sólidas y de composición, efectos
  de varias pasadas con los shaders de la escena y de la instalación de Wallpaper Engine (no se distribuyen), hojas de
  sprites, animaciones y partículas.
- Hoy ese motor solo **graba** la escena en un vídeo de 30 s en bucle al descargarla. La escena se pierde: en la
  biblioteca queda un .mp4.

## Qué queremos (mejor que Waywallen)

Waywallen dibuja las escenas con un complemento aparte (open-wallpaper-engine, GPL-2.0: se puede leer su documentación,
no copiar su código). Necesita Vulkan 1.1, solo funciona en Wayland y dibuja por defecto a 15 fps y 1280×720.

NekoWall:

1. **La escena es un fondo de verdad** en la biblioteca, no un vídeo: se guarda la carpeta de la escena.
2. **Ajustes de cada escena** con vista previa: las propiedades que dejó el autor (casillas, colores, deslizadores,
   listas, textos), con sus condiciones («solo si…») y grupos; botón «Valores del autor»; cada fondo guarda los suyos.
3. **En vivo en el escritorio**: X11 (Waywallen no lo tiene), compositores Wayland con layer-shell (niri, Wayfire,
   Hyprland, sway, labwc) y KDE Plasma con un complemento de fondo propio.
4. **Ajustes generales**: fps (15/30/60/los de la pantalla), calidad (dibujar al 50–100 % y ampliar), las pausas que
   ya existen (ventana maximizada, batería) e «Interacción en vivo» (ratón y música).
5. **Respaldo automático**: si la gráfica no puede con el modo en vivo (o con batería, si se elige), se usa el vídeo en
   bucle que ya sabemos grabar, con las propiedades elegidas. Así funciona en más equipos que Waywallen.

## Fases

### Fase A — Escenas como fondo, con sus ajustes (sin cambiar aún cómo se ven en el escritorio)

- [x] A1. **Propiedades en el motor.** Leer `general.properties` de `project.json` (bool, color, slider, combo,
  textinput, group, text, scenetexture) y aplicar los valores elegidos a la escena. En el `scene.json` hay tres formas
  de enlace (medido en las 80 escenas de Lost):
  - `{"user": "nombre", "value": …}` (visible, color, alpha, constantes de efectos, partículas, textos…);
  - `{"user": {"name": "art", "condition": "0"}, "value": …}` (visible solo si la lista vale eso);
  - anidadas (`"value": {"user": …}`).
  Condiciones de visibilidad de las propiedades (`customspec.value == true`, `&&`, `||`, `!`, comparaciones): un
  evaluador pequeño. Textos con HTML (enlaces de donaciones del autor): se muestran como texto, sin cargar imágenes.
- [x] A2. **Órdenes**: `nekowall scene props <id>` (lista con tipos, valores y condiciones; `--json`),
  `scene set <id> nombre=valor…`, `scene reset <id>`, `scene frame <id> --out x.png --size 640x360 [--time s]`.
  Valores guardados en `~/.config/nekowall/escenas/<id>.json` (o `datos/` en la portable).
- [x] A3. **La escena en la biblioteca**: al descargarla se guarda su carpeta en `nekowallpapers/<título>/`
  (`project.json`, `scene.pkg`, vista previa). Tipo nuevo de fondo `scene`; miniatura desde la vista previa (o un
  fotograma dibujado). «Importar mis suscripciones» también trae escenas. *(Hecho salvo eso último: por ahora, una a una
  desde el Workshop o añadiendo una carpeta con escenas.)*
- [x] A4. **Aplicar una escena** (mientras no haya modo en vivo): se graba el bucle con sus propiedades en la caché
  (`escenas/<id>-<valores>.mp4`) y se pone como vídeo. Si las propiedades cambian, se vuelve a grabar.
- [x] A5. **Ventana «Ajustar escena»**: vista previa fija arriba (un fotograma dibujado por el motor, que se renueva al
  cambiar algo) y las opciones en un panel desplazable; «Valores del autor», «Aplicar». Las piezas que aún no se
  dibujan (textos, relojes, marionetas) se avisan.

### Fase B — En vivo en X11 y Wayland (layer-shell)

- [x] B1. Proceso `nekowall _scene` que dibuja la escena cada fotograma (el mismo motor, sin grabar) con límite de fps.
- [x] B2. X11: la escena va por una tubería (FIFO, vídeo y4m) al mismo mpv+xwinwrap de los vídeos
  (`internal/livefeed`, `nekowall _scene --fifo`); ratón leído de X11.
- [x] B3. Wayland (niri, Wayfire, sway, labwc…): igual, con mpvpaper. Sin ratón (Wayland no deja leerlo).
- [x] B4. Pausas, varias pantallas y «mostrar escritorio»: las de los vídeos (mpv deja de leer y la escena se
  detiene). fps y calidad: los de Ajustes (`escenas/ajustes.json`).
- [ ] B5. Respaldo: gráfica sin OpenGL 3 o «con batería, vídeo» → el bucle grabado.

### Fase C — KDE Plasma

- [x] C1. Complemento de fondo propio de NekoWall para Plasma 6 que muestre lo que dibuja `nekowall _scene`
  (`packaging/plasma-escena`: paquete `org.nekowall.escena` + módulo C++ `NekoScene`, lo compila `install.sh`).
- [x] C2. Respaldo: sin el complemento, con la gráfica antigua o con «Escenas en vivo» desactivado, el bucle grabado.
- [x] C3. Pausas (las de los vídeos: maximizada/activa/visible/nunca y batería), fps y calidad en Ajustes.
- [x] C4. Probado dentro de Plasma: plasmashell ~21 % de CPU a 1080p/30 fps (antes 80 %).

### Fase D — Interacción y piezas que faltan

- [ ] D1. Ratón: paralaje y efectos que siguen al cursor.
- [ ] D2. Música (PipeWire): efectos y partículas que reaccionan al sonido.
- [x] D3. Textos y relojes; SceneScript básico (los usos más comunes).
- [ ] D4. Imagen propia del usuario (`scenetexture`).
- [x] D5a. Modelos 3D quietos (`.mdl` sin esqueleto) y luces de punto.
- [ ] D5b. Marionetas (`.mdl` con esqueleto y animaciones), si da tiempo: no están documentadas.

## Decisiones tomadas

- Nada de código GPL (open-wallpaper-engine, linux-wallpaperengine): solo documentación pública y lo medido en las
  escenas.
- Los shaders de Wallpaper Engine se leen de la instalación del usuario; no se distribuyen.
- Orden elegido por Lost (2026-12-07): primero en vivo en Plasma; luego textos y relojes, SceneScript (con goja, MIT,
  aprobado), marionetas y música; X11 y layer-shell después.
- Lo que aún no se dibuja se avisa siempre; nunca una escena «quieta» sin decirlo.

## Registro

- 2026-12-07: plan escrito; empieza la fase A (A1).
- 2026-12-07: A1 y A2 hechos (`internal/scene/props.go`, `cmd/nekowall/escena.go`, pruebas en `props_test.go`).
  - Las 80 escenas cargan y se dibujan; ahora se aplican los valores de `project.json` (antes, los del scene.json):
    4 de 80 cambian, y se parecen más a la vista previa del autor (p. ej. «Dark Miku (Neon)» pasa de rojo a cian).
  - `scene frame` tarda ~0,4 s con 640×360: sirve para la vista previa de la ventana.
  - Algunas opciones solo se notan con música (capas con el efecto `pulse`): llegarán con D2.
- 2026-12-07: A3, A4 y A5 hechos e instalados en el PC de Lost.
  - Biblioteca: una carpeta con `project.json` de tipo escena (y su `scene.pkg`) es un solo fondo de tipo `scene`; su
    vista previa no se lista aparte. Miniatura desde la vista previa del autor; tamaño = el de la carpeta.
  - Descargar una escena del Workshop guarda la carpeta en `nekowallpapers/<título>/` (antes: un .mp4).
  - Aplicar: el núcleo pide el bucle (`~/.local/share/nekowall/escenas/<id>-<resumen>.mp4`, 30 s, a la altura de la
    pantalla más alta) y se lo da al escritorio como vídeo; el estado, «anterior» y `status` hablan de la escena. Los
    bucles viejos de esa escena se borran si ya no se ven. 1080p: ~36 s la primera vez; después, al momento.
  - Ventana: «✦ Escena», filtro «Escenas», botón «Opciones» y clic derecho → «Ajustar escena…» (vista previa fija con un
    fotograma real + opciones en panel desplazable; «Valores del autor», «Guardar», «Guardar y aplicar»).
  - Las escenas que ya se habían convertido a vídeo siguen siendo vídeos: para tenerlas como escenas, volver a
    descargarlas desde el Workshop.
- 2026-12-07: revisada «miku cybercore / frutiger» (la primera que bajó Lost como escena):
  - Arreglado: modos de mezcla de color (`colorBlendMode`, 32 modos con las fórmulas de `common_blending.h` de la
    instalación): el globo ya no lleva un recuadro blanco. Mejoran también otras 3 de las 80 de prueba.
  - Arreglado: los modelos 3D (`model`) se omitían sin avisar; ahora se avisan. Miku es un modelo 3D fijo (MDLV0021, 8
    materiales, sin esqueleto): se propone dibujarlo como siguiente paso (formato sin documentar).
  - Sigue faltando: el reloj (texto + SceneScript: necesita el modo en vivo), las luces, el paralaje del ratón.
  - Los bucles ya grabados se vuelven a grabar solos (versión 2 del grabado).
- 2026-12-07: escenas en vivo en KDE Plasma (B1, C1–C3), instalado en el PC de Lost.
  - `nekowall _scene <escena> --shm … --size … --fps …` dibuja cada fotograma en memoria compartida
    (`internal/scene/live.go`: cabecera de 4096 bytes + dos fotogramas BGRA; latido, pausa y ratón en la cabecera).
    1080p a 29–30 fps, ~10 % de CPU, arranca en 0,4 s; se cierra solo si el lector desaparece 20 s.
  - Fondo de Plasma «NekoWall · Escena» (`org.nekowall.escena`): lanza `_scene` al tamaño real de la pantalla, sube
    cada fotograma a la gráfica, se pausa con las reglas de NekoWall (probado: maximizada → 0 fps, «nunca» → 30 fps).
  - Al aplicar una escena en Plasma ya no se graba el bucle: va en vivo. `nekowall scene settings [--live on|off]
    [--fps N] [--quality 0.25-1]` y la sección «Escenas de Wallpaper Engine» de Ajustes.
  - Primera prueba en Plasma: plasmashell al ~80 % de CPU por convertir RGBA → BGRA cada fotograma. Arreglado
    (el motor entrega BGRA: el módulo pasa de ~25 % a ~10 % medido fuera de Plasma); se ve al reiniciar plasmashell.
  - Segunda mejora: el fotograma ya no se copia en el hilo principal (la imagen apunta a la memoria compartida, que
    se libera cuando ninguna textura la usa). En el Plasma de Lost: plasmashell 80 % → 50 % (BGRA) → ~21 % (sin copia;
    hilo principal 3,5 %, hilo de dibujo 13,5 %) + 15 % del proceso `_scene`. Bajar más pediría QRhi (cabeceras
    privadas de Qt: en Debian, un paquete de desarrollo más).
- 2026-12-08: D3 hecho (textos, relojes y SceneScript) y compatibilidad general; instalado en el PC de Lost.
  - Textos con FreeType (por purego, sin cgo): fuentes del paquete, de Wallpaper Engine o del sistema (fc-match),
    emojis en color y caracteres de otra fuente cuando a la principal le faltan. Tamaño y posición calibrados con la
    vista previa del autor (reloj de 2222621610 a 1–5 px).
  - SceneScript con goja (MIT): `init`/`update`, eventos de música sin música, `thisLayer`/`thisScene`, crear y borrar
    capas, temporizadores, módulos `import`/`export`, rutas `__workshopId`. Un script que falla 30 veces seguidas se
    avisa; a las 300 se apaga.
  - Shaders «relajados» (`internal/scene/relax.go`): si un shader no compila tal cual, se reescribe con lo que HLSL
    hace por su cuenta (conversiones de tipo, `%` con decimales, varyings que se escriben o cambian de tamaño,
    constantes que dependen de opciones, `#endif` sobrantes, mix/pow/texSample2D con tamaños mezclados) y se prueba con
    GLSL 4.00. De 13 efectos que no compilaban en las 80 de prueba quedan 0. Los que ya compilaban no se tocan.
  - Valores de efectos animados con fotogramas clave (p. ej. la intro de «Signalis LSTR UI», que antes se quedaba en
    negro) y el zoom de la cámara (`general.zoom`).
  - Escenas completas de las 80 de prueba: 48 → 55. Lo que más falta: marionetas .mdl (12), refracción (6),
    partículas que deforman el fondo (6), música (D2).
  - Los bucles grabados se vuelven a grabar solos (versión 3 del grabado).
- 2026-12-08: revisada «miku cybercore / frutiger (2)» en vivo (Lost: «sigue sin funcionar»):
  - El reloj salía cruzado: SceneScript usa los ángulos en grados y la escena en radianes; se convierten. Las capas
    giradas en x/y (inclinadas en 3D) ya se dibujan inclinadas (vistas de frente, sin perspectiva).
  - La sombra que crea su script salía con otra letra: las capas de texto ya dan `font` a los scripts.
  - El ratón no llegaba: la capa del escritorio de Plasma queda encima del fondo. El módulo mira el ratón en toda la
    ventana del escritorio (filtro de eventos, sin quitarle nada a los iconos). El motor se lo pasa a los shaders
    (`g_PointerPosition`, `…Last`, `g_ParallaxPosition`), a los scripts y al paralaje de cámara (aproximado: no hay
    fórmula pública). Comprobado en el escritorio de Lost: la posición llega.
  - Partículas con el punto de control 0 «sigue al ratón» (`flags` 1): en vivo nacen en el cursor y la atracción
    hacia el ratón funciona (la nube y la estela del centro de esta escena). Sin ratón y en los vídeos, como antes.
  - Sigue faltando Miku (modelo 3D .mdl) y las luces.
- 2026-12-08: modelos 3D quietos (D5a), para que salga Miku:
  - Lector del `.mdl` sin esqueleto (medido en los archivos; ver el comentario de `internal/scene/model.go`), con
    prueba propia. Los que tienen esqueleto (marionetas) se siguen avisando.
  - Se dibujan con profundidad sobre la escena, en proyección plana como las capas, con la textura de cada material,
    la luz ambiente y del cielo de la escena y hasta 4 luces (caída y sombreado «toon» como los shaders de WE; sin
    brillos ni reflejos). Los scripts los pueden mover, girar y escalar; el paralaje de cámara también.
  - Los ángulos de los modelos están en radianes, igual que las capas: comprobado con la vista previa del autor (el
    pelo de Miku hacia la derecha).
  - 80 escenas: 55 completas; ya ninguna avisa de «modelos 3D» ni «luces». Versión 4 del grabado.
- 2026-12-08: memoria y escenas en vivo en todos los escritorios:
  - Fuga arreglada: los búferes de trabajo se guardaban por tamaño y nunca se soltaban; las capas que cambian de
    tamaño (escalas animadas, scripts que siguen al ratón) creaban unos nuevos en cada fotograma. En el escritorio de
    Lost la escena de Miku llegó a 3,3 GB de memoria de gráfica (sale de la RAM en las Intel). Ahora se sueltan los
    que no se usaron en el fotograma anterior: ~250–370 MB estables.
  - Fase B hecha con mpv: `nekowall _scene --fifo` convierte cada fotograma a YUV 4:2:0 en la gráfica y lo escribe
    en una tubería por pantalla; xwinwrap+mpv (X11) o mpvpaper (Wayland) la reproducen como un vídeo. Imagen fija
    debajo y colores del sistema: un fotograma dibujado (`pause.StillFrame` sabe de escenas).
  - Probado en VMs: MATE, XFCE, LXQt, i3, Openbox, IceWM, JWM, bspwm (dos pantallas, ratón), labwc, sway, niri
    (Noctalia) y Wayfire; vuelve sola al iniciar sesión (MATE, labwc). En pausa, 0 % de CPU.
