# Plan: escenas de Wallpaper Engine en WLSelector (en vivo, no vídeos)

Plan vivo: las casillas se marcan a medida que se hace cada parte. Lo revisa Lost.

## Dónde estamos

- WLSelector ya tiene motor propio (`internal/scene`, `internal/wepkg`): capas de imagen, sólidas y de composición, efectos
  de varias pasadas con los shaders de la escena y de la instalación de Wallpaper Engine (no se distribuyen), hojas de
  sprites, animaciones y partículas.
- Hoy ese motor solo **graba** la escena en un vídeo de 30 s en bucle al descargarla. La escena se pierde: en la
  biblioteca queda un .mp4.

## Qué queremos (mejor que Waywallen)

Waywallen dibuja las escenas con un complemento aparte (open-wallpaper-engine, GPL-2.0: se puede leer su documentación,
no copiar su código). Necesita Vulkan 1.1, solo funciona en Wayland y dibuja por defecto a 15 fps y 1280×720.

WLSelector:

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
- [x] A2. **Órdenes**: `wlselector scene props <id>` (lista con tipos, valores y condiciones; `--json`),
  `scene set <id> nombre=valor…`, `scene reset <id>`, `scene frame <id> --out x.png --size 640x360 [--time s]`.
  Valores guardados en `~/.config/wlselector/escenas/<id>.json` (o `datos/` en la portable).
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

- [x] B1. Proceso `wlselector _scene` que dibuja la escena cada fotograma (el mismo motor, sin grabar) con límite de fps.
- [x] B2. X11: la escena va por una tubería (FIFO, vídeo y4m) al mismo mpv+xwinwrap de los vídeos
  (`internal/livefeed`, `wlselector _scene --fifo`); ratón leído de X11.
- [x] B3. Wayland (niri, Wayfire, sway, labwc, Hyprland…): igual, con mpvpaper. Ratón: E1.
- [x] B4. Pausas, varias pantallas y «mostrar escritorio»: las de los vídeos (mpv deja de leer y la escena se
  detiene). fps y calidad: los de Ajustes (`escenas/ajustes.json`).
- [ ] B5. Respaldo: gráfica sin OpenGL 3 o «con batería, vídeo» → el bucle grabado.

### Fase C — KDE Plasma

- [x] C1. Complemento de fondo propio de WLSelector para Plasma 6 que muestre lo que dibuja `wlselector _scene`
  (`packaging/plasma-escena`: paquete `org.wlselector.escena` + módulo C++ `WLScene`, lo compila `install.sh`).
- [x] C2. Respaldo: sin el complemento, con la gráfica antigua o con «Escenas en vivo» desactivado, el bucle grabado.
- [x] C3. Pausas (las de los vídeos: maximizada/activa/visible/nunca y batería), fps y calidad en Ajustes.
- [x] C4. Probado dentro de Plasma: plasmashell ~21 % de CPU a 1080p/30 fps (antes 80 %).

### Fase D — Interacción y piezas que faltan

- [x] D1. Ratón: paralaje y efectos que siguen al cursor (los clics, en E3).
- [ ] D2. Música: efectos y partículas que reaccionan al sonido (→ E2).
- [x] D3. Textos y relojes; SceneScript básico (los usos más comunes).
- [ ] D4. Imagen propia del usuario (`scenetexture`).
- [x] D5a. Modelos 3D quietos (`.mdl` sin esqueleto) y luces de punto.
- [x] D5b. Marionetas (`.mdl` con esqueleto y animaciones): hechas en E5.

### Fase E — Ratón, sonido y lo que falta (pedido de Lost, 2026-12-08)

Recuento de las 80 escenas descargadas (qué usa cada una, mirando su `scene.json`, sus scripts y sus partículas):

| Qué | Escenas | Hoy |
| --- | ---: | --- |
| Ratón: paralaje de cámara | 16 | ✔ en todos los escritorios (en X11 y Plasma, también sobre las ventanas) |
| Cámara que sigue al ratón (de WLSelector) | todas | ✔ (Ajustes y opciones de cada escena) |
| Ratón: partículas que siguen al cursor | 23 | ✔ |
| Ratón: efectos «xray», «cursorripple», «depthparallax» | 7 | ✔ |
| Ratón: scripts con `input.cursorWorldPosition` | 3 | ✔ |
| Ratón: **clics** (scripts con `cursorClick/Down/Up/Move/Enter/Leave`) | 9 | ✘ botones, menús, arrastrar |
| Sonido: efectos «shake» y «pulse» con «respuesta al audio» | 10 | ✘ quietos |
| Sonido: partículas que salen al ritmo | 3 | ✘ no salen |
| Sonido: scripts con `engine.registerAudioBuffers` | 16 | ✘ todo a cero |
| Marionetas (`.mdl` con esqueleto: pelo, respiración) | 12 | ✔ (E5) |
| Partículas que deforman el fondo (refracción) | 6 | ✘ |
| Partículas en fila entre puntos / estelas de cuerda | 3 / 2 | a medias |
| Rayos de luz / vídeos dentro de la escena | 2 / 2 | ✘ |

- [x] E1. Ratón en Wayland (`internal/wl`: superficie transparente encima del fondo; sway, niri, Wayfire,
  Hyprland; en labwc no, para no tapar su menú del clic derecho) e Hyprland en Arch (arranque y Meta+Alt+W en
  `hyprland.lua` o `hyprland.conf`).
- [x] E2. **Sonido**: lo que suena en la salida por defecto, capturado con `pw-record` (PipeWire) o `parec`
  (PulseAudio), solo mientras se dibuja una escena que lo usa; FFT propia en Go; 16, 32 y 64 bandas de graves a
  agudos, escaladas a lo fuerte que sonó hace poco (lo fuerte ≈ 1, en silencio 0), como dice la documentación de WE.
  - Shaders: `g_AudioSpectrum16/32/64Left/Right` (efectos «shake» y «pulse» y los shaders propios de la escena).
  - Scripts: `engine.registerAudioBuffers(n)` → `left`, `right`, `average` (Float32Array) al día en cada fotograma.
  - Partículas: `audioprocessingmode` en emisores, inicializadores y operadores (como los shaders: media de las
    bandas elegidas, `audioprocessingbounds` y `audioprocessingexponent`).
  - Ajuste «Reaccionar al sonido» (encendido). En pausa no se captura nada; no se graba ni se guarda nada.
- [x] E3. **Clics**: el botón izquierdo desde cada escritorio (Plasma: el módulo; Wayland: la superficie del ratón;
  X11: `QueryPointer`, solo sobre el escritorio). `input.cursorLeftDown` y los eventos `cursorEnter/Leave/Move/Down/
  Up/Click` en capas de imagen y de texto (por su rectángulo, como WE), con `worldPosition` y `localPosition`.
  Solo compiten las capas que esperan eventos: en «Jane Doe V2» un marco sin script queda encima del botón de
  ajustes y en WE el botón funciona. `localStorage` guardado por escena (los scripts recuerdan dónde se arrastró algo
  o qué botón se pulsó). Probado en Hyprland (Anime Console: cerrar calendario y ventana día/noche) y en XFCE (un clic
  sobre una terminal encima del botón no lo pulsa; sobre el escritorio, sí). Plasma: falta reinstalar el módulo.
- [x] E4. Lo pequeño que falta: refracción de partículas, partículas en fila y estelas de cuerda, rayos de luz,
  vídeos dentro de la escena, pasadas «copy» de los efectos.
- [x] E6. **Sonidos de la escena** (23 de 80 traen música o ambiente propio: lluvia, lofi, reproductores hechos con
  scripts): capas «sound» en bucle, al azar o una vez, con su volumen; siguen el ajuste de sonido de los vídeos
  (apagado de serie) y se pausan con la escena. Scripts: `play`, `pause`, `stop`, `isPlaying`, `volume`.
- [x] E7. **Paralaje a la escala de WE y lo que faltaba del sonido** (Lost: «faltan las que reaccionan con sonido y
  las que se mueven con el mouse dando un efecto 3D»):
  - El paralaje movía las capas 5 veces menos que Wallpaper Engine: ahora profundidad × cantidad × influencia ×
    (ratón − ½) × tamaño de la escena. Comprobado con las escenas más altas que la pantalla (con el ratón arriba o
    abajo se llega justo al borde de la imagen, dentro del 0,4 %) y con los márgenes que dejan los autores.
  - Resplandor (`general.bloom`, 9 escenas): normal con downsample_quarter_bloom + desenfoques a ⅛ + suma; HDR
    (2 escenas) en coma flotante con hdr_downsample (BLOOM, UPSAMPLE) en luz lineal y las ampliaciones sumadas al
    primer nivel (encadenadas, como scatterⁿ, Neon skull salía blanca).
  - Scripts en los ajustes del resplandor, en los cambios de la capa de partículas (`instanceoverride`: el ritmo que
    sigue a la música) y en la visibilidad de los efectos.
- [x] E8. **Integración multimedia** (10 escenas): `internal/media` lee los reproductores por MPRIS con un cliente de
  D-Bus propio (autenticación EXTERNAL, tipos básicos, arreglos, diccionarios y variantes; probado con un
  dbus-daemon propio y con el bus real). Elige el que empezó a sonar el último; la posición se pregunta cada segundo
  (MPRIS no la avisa) y `Seeked` marca los saltos. Portada de `mpris:artUrl` (file://, https://, data:) a 512 px como
  mucho, con cinco colores (los más presentes que se distinguen, texto y contraste según WCAG).
  - Scripts: `mediaStatusChanged`, `mediaPropertiesChanged`, `mediaThumbnailChanged`, `mediaPlaybackChanged` y
    `mediaTimelineChanged` cuando cambian (al empezar, todos: sin reproductores, «no suena nada»).
  - Texturas `$mediaThumbnail` y `$mediaPreviousThumbnail` (`usertextures` de materiales, pasadas e instancias),
    con la imagen del autor mientras no hay portada.
  - Lo que hizo falta por el camino, general: `getAnimation` de verdad (`play`, `stop`, `pause`, `isPlaying`,
    `getFrame`, `setFrame`; `startpaused`, animaciones con nombre y las que van juntas con `parent`/`children`),
    animaciones `relative` (se suman al valor), `thisObject` de los scripts de efectos (el efecto: `visible`, sus
    valores y su animación; antes era la capa y esconder un efecto escondía la capa), capas sólidas con imagen
    (`instance.textures`) y `#elif X == 32;` en shaders.
  - Ajuste nuevo: *Mostrar lo que suena en los reproductores* (`--media on|off`, encendido de serie).
- [x] E5. Marionetas (D5b): esqueleto y animaciones del `.mdl` (sin documentar), capas de animación (mezcla, suma,
  velocidad) y scripts de huesos.
  - El `.mdl`, medido en las 40 marionetas de 12 escenas (MDLV0013 a 0023; el formato está explicado al principio
    de `internal/scene/puppet.go`): malla con 4 huesos y 4 pesos por vértice, esqueleto (MDLS, matrices respecto
    al padre; desde la 2, un JSON de físicas por hueso), puntos de enganche (MDAT) y animaciones (MDLA: por hueso
    y fotograma, posición, giro y escala; modos `loop`, `mirror` y `single`).
  - Deformación en la CPU (pose × inversa del reposo, con los pesos) y la malla se dibuja al poner la capa en la
    escena: los efectos van antes, sobre la imagen sin deformar (las máscaras de los ojos de Jane Doe caen donde
    están los ojos en la imagen, no donde los pone la malla). Tres marionetas son «atlas» (15, 9 y 23 piezas
    desplazadas) y la malla se sale del rectángulo de la capa.
  - Capas de animación de la escena (`rate`, `blend`, `visible` ligada a opciones, `additive`) y de los scripts
    (`getAnimationLayer`, `createAnimationLayer`, `playSingleAnimation`, `destroyAnimationLayer`).
  - Scripts de huesos (`getBoneTransform`/`setBoneTransform` en coordenadas de la escena, los locales, ángulos y
    origen; valen para un fotograma) y físicas: muelle con `m`, `ts`/`tf` y `rs`/`rf`; los fijados por un script
    guardan su velocidad y rebotan al soltarlos (`applyBonePhysicsImpulse`, `resetBonePhysicsSimulation`).
  - Capas enganchadas (`attachment`) a un punto de enganche o a un hueso.
  - Falta: deformaciones por vértice (blend shapes, MDLV ≥ 21; hoy no las usa ningún script) y la gravedad de
    las físicas (sin escala conocida; los autores colocan los huesos ya en reposo).

## Decisiones tomadas

- Nada de código GPL (open-wallpaper-engine, linux-wallpaperengine): solo documentación pública y lo medido en las
  escenas.
- Los shaders de Wallpaper Engine se leen de la instalación del usuario; no se distribuyen.
- Orden elegido por Lost (2026-12-07): primero en vivo en Plasma; luego textos y relojes, SceneScript (con goja, MIT,
  aprobado), marionetas y música; X11 y layer-shell después.
- Lo que aún no se dibuja se avisa siempre; nunca una escena «quieta» sin decirlo.

## Registro

- 2026-12-07: plan escrito; empieza la fase A (A1).
- 2026-12-07: A1 y A2 hechos (`internal/scene/props.go`, `cmd/wlselector/escena.go`, pruebas en `props_test.go`).
  - Las 80 escenas cargan y se dibujan; ahora se aplican los valores de `project.json` (antes, los del scene.json):
    4 de 80 cambian, y se parecen más a la vista previa del autor (p. ej. «Dark Miku (Neon)» pasa de rojo a cian).
  - `scene frame` tarda ~0,4 s con 640×360: sirve para la vista previa de la ventana.
  - Algunas opciones solo se notan con música (capas con el efecto `pulse`): llegarán con D2.
- 2026-12-07: A3, A4 y A5 hechos e instalados en el PC de Lost.
  - Biblioteca: una carpeta con `project.json` de tipo escena (y su `scene.pkg`) es un solo fondo de tipo `scene`; su
    vista previa no se lista aparte. Miniatura desde la vista previa del autor; tamaño = el de la carpeta.
  - Descargar una escena del Workshop guarda la carpeta en `nekowallpapers/<título>/` (antes: un .mp4).
  - Aplicar: el núcleo pide el bucle (`~/.local/share/wlselector/escenas/<id>-<resumen>.mp4`, 30 s, a la altura de la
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
  - `wlselector _scene <escena> --shm … --size … --fps …` dibuja cada fotograma en memoria compartida
    (`internal/scene/live.go`: cabecera de 4096 bytes + dos fotogramas BGRA; latido, pausa y ratón en la cabecera).
    1080p a 29–30 fps, ~10 % de CPU, arranca en 0,4 s; se cierra solo si el lector desaparece 20 s.
  - Fondo de Plasma «WLSelector · Escena» (`org.wlselector.escena`): lanza `_scene` al tamaño real de la pantalla, sube
    cada fotograma a la gráfica, se pausa con las reglas de WLSelector (probado: maximizada → 0 fps, «nunca» → 30 fps).
  - Al aplicar una escena en Plasma ya no se graba el bucle: va en vivo. `wlselector scene settings [--live on|off]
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
  - Fase B hecha con mpv: `wlselector _scene --fifo` convierte cada fotograma a YUV 4:2:0 en la gráfica y lo escribe
    en una tubería por pantalla; xwinwrap+mpv (X11) o mpvpaper (Wayland) la reproducen como un vídeo. Imagen fija
    debajo y colores del sistema: un fotograma dibujado (`pause.StillFrame` sabe de escenas).
  - Probado en VMs: MATE, XFCE, LXQt, i3, Openbox, IceWM, JWM, bspwm (dos pantallas, ratón), labwc, sway, niri
    (Noctalia) y Wayfire; vuelve sola al iniciar sesión (MATE, labwc). En pausa, 0 % de CPU.
- 2026-12-08: Hyprland (Arch) y sonido (E1 y E2):
  - Hyprland 0.57 ya usa `hyprland.lua` (Lua): WLSelector añade ahí el arranque (`hl.on("hyprland.start", …)`) y el
    atajo; con `hyprland.conf` (versiones anteriores), `exec-once` y `bind`. Probado en una VM nueva de Arch con
    Hyprland (`~/VMs/arch-hyprland`, puerto 2229): `install.sh` por pacman+yay, la escena de Miku con ratón y de vuelta
    sola al reiniciar.
  - `internal/audio`: captura con `pw-record` o `parec` (sin dependencias nuevas) y FFT propia; la escena lo pide solo
    si algo lo usa y se cierra a los 3 s sin pedirlo (en pausa). Shaders (`g_AudioSpectrum16/32/64Left/Right`),
    scripts (`registerAudioBuffers`: Float32Array al día) y partículas (`audioprocessingmode` en emisores,
    inicializadores y operadores). Ajuste «Reaccionar al sonido» (`--sound on|off`).
  - De paso: las capas que crea un script con un modelo «autosize» toman el tamaño de su imagen (los visualizadores de
    barras no se veían) y el shader propio del material de una capa se aplica como primera pasada (barras de color).
  - Probado en la VM con un ritmo en una salida virtual: Off-White (barras), Dark Miku (pulso); en pausa no queda
    nada escuchando; una escena sin sonido no captura. 80 escenas: 56 completas.
- 2026-12-08: clics (E3):
  - El botón izquierdo llega desde Plasma (bit 4 y contador de pulsaciones en la memoria compartida), Wayland (la
    superficie del ratón del propio WLSelector) y X11 (`QueryPointer`; solo cuenta sobre el escritorio: la raíz o una
    ventana `_NET_WM_WINDOW_TYPE_DESKTOP`, como la de Caja o xfdesktop).
  - `internal/scene/pointer.go`: eventos con captura mientras se mantiene pulsado (como WE); `storage.go`:
    `localStorage` por escena, guardado como mucho una vez por segundo.
  - Jane Doe V2: el botón de ajustes abre y cierra su menú. Anime Console 2.0 en Hyprland y XFCE: los botones cierran
    sus ventanas; con una terminal encima, el clic no pasa.
  - Lo que falta para que algunos reproductores de música respondan: las capas de sonido (E6).
- 2026-12-08: sonidos de la escena (E6):
  - `internal/audio/player.go`: un mpv por sonido que suena (`--no-video`, sin la configuración del usuario, nombre
    «WLSelector» en el mezclador), manejado por su socket: pausa, volumen, bucle. Con el sonido apagado no arranca nada,
    pero los scripts ven los sonidos como si sonaran (un reproductor no salta de canción en canción). Sin fotogramas
    durante medio segundo, todo en pausa. Ojo: mpv 0.42 no acepta `--pause=false`.
  - `internal/scene/sound.go`: modos «loop» (en orden), «random» (uno al azar cada mintime–maxtime s) y «single»,
    «startsilent», volumen; scripts: `play`, `pause`, `stop`, `isPlaying`, `volume`. `enumerateLayers` devuelve también
    las capas que no se dibujan (así los reproductores encuentran sus canciones) y `solid` se puede cambiar.
  - Probado en Hyprland con una salida virtual (QEMU con `-audiodev none`): la música de 3395860220 suena al 24 %
    (60 % de la capa × 40 % elegido), se pausa con el fondo y se cierra al apagar el sonido.
- 2026-12-08: lo pequeño que faltaba (E4). 80 escenas: 66 completas (antes 56); las demás, marionetas.
  - Refracción de partículas (6 escenas): como el combo REFRACT de WE, la partícula lee una copia de la escena
    desplazada por su textura de normales (x en el alfa, y en el verde, máscara en el rojo; RG88: x verde, y rojo),
    `refract_amount` (0,05 si no lo dice), su opacidad y la máscara, y la tiñe con su color.
  - `mapsequencebetweencontrolpoints` (en fila entre dos puntos, «repeat» o «mirror», con `bounds`),
    `mapsequencearoundcontrolpoint` (velocidad en estrella) y `ropetrail` (cada partícula con su recorrido). Los
    puntos de control con flags & 2 están en coordenadas de la escena, y la capa los mueve con «controlpointN».
  - Efectos con pasadas `"command": "copy"` (desenfoque de movimiento): en el scene.json solo cuentan las pasadas
    con material.
  - Vídeos dentro de la escena (2, el fondo entero): ffmpeg en bucle al tamaño de dibujo; en vivo no se le espera.
  - Rayos de luz: capas `"shape": "quad"` sin tamaño → el de la escena, con el efecto en `DIRECTDRAW`.
- 2026-12-08: paralaje y lo que faltaba del sonido (E7). 80 escenas: 68 completas (antes 66); las demás, marionetas.
  - En el PC de Lost el programa instalado era de antes de E1 (sin captura de sonido): por eso nada reaccionaba.
  - Paralaje ×5 (la fórmula de arriba). Resplandor normal y HDR con los shaders de WE. Scripts en `general`
    (bloom), `instanceoverride` y `effects[].visible`.
  - Las escenas Mature vuelven a las pruebas (pedido de Lost); se comprueban con números.
- 2026-12-08: integración multimedia (E8). Las 10 escenas probadas con una canción falsa (título, portada a cuadros
  y colores): títulos, ventanas «/media», marquesinas, portadas con su fundido y fondos que toman el color de la
  portada. 80 escenas: 68 completas; las 12 restantes, solo marionetas.
- 2026-12-08: marionetas (E5). 80 escenas: 80 completas (antes 68). Tres cosas generales por el camino:
  - Los rayos de luz de capas de forma (`DIRECTDRAW`) se suman a la escena: el shader los deja con la opacidad
    ya puesta en el color (modo 31, «añadir», sobre nada); mezclados como capa normal oscurecían (Jane Doe).
  - Los puntos de enganche (MDAT) y `attachment` en capas y partículas (los rayos de los ojos de Jane Doe).
  - Los enteros que vienen de JavaScript llegan como `int64`: las matrices de los scripts se leen con `ToFloat`.
- 2026-12-08: el paralaje sigue al ratón también encima de las ventanas en Plasma (Lost: «que funcione siempre en
  los fondos con esa opción»). Antes solo sobre el escritorio (el complemento solo ve el ratón en su ventana).
  - KWin: script JS cargado en marcha por D-Bus (`/Scripting` `loadScript` + `start`; `unloadScript` con la
    última escena) que manda `workspace.cursorPos` a `org.wlselector.Escena /Cursor Move("x,y")` (texto: `callDBus`
    falla con algunos números), agrupado cada 33 ms con `QTimer`. Probado en KWin 6.8.
  - Memoria compartida: bit 3 del estado del lector = en esta pantalla pero encima de una ventana (vale para el
    paralaje y los efectos; los clics, solo con el bit 1). Compatible con el lector y el dibujante antiguos.
  - `cameraparallax` dentro de `{"value": …}` también cuenta (`truthy` lee mapas). Docs de WE: las capas con
    padre no tienen profundidad propia (ya era así). 80/80 completas; las imágenes, iguales.
- 2026-12-08: **la cámara sigue al ratón** (Lost: «que el mouse se mueve y es como si una cámara siguiera el
  mouse»; lo de K/DA 2275152935 era su GIF de vista previa, la escena no lo hace). Opción de WLSelector para todas
  las escenas (Lost eligió: solo escenas; ajuste general + por escena; fuerza media 110 %).
  - `internal/scene/camera.go`: ampliación z y punto de mira en −1..1 suavizados (constante 0,35 s); `view()` da
    la escala y el centro, y lo usan `projection`, `cursorWorld` y el tamaño de las capas (nítidas al ampliar).
    El centro se mueve como mucho w/2k·(1 − 1/z): con el ratón en el borde se ve justo el borde de la vista sin
    cámara. `Scene.SetCamera` es atómico: se cambia mientras se dibuja.
  - `cmd/wlselector/camara.go`: `scene settings --camera on|off --camera-zoom 105-130`; en cada escena
    `wlselector_camara` (0 como en Ajustes, 1 sí, 2 no) y `wlselector_camara_fuerza`, en un grupo «WLSelector» al final
    de sus opciones (la ventana de opciones las muestra sin cambios en QML). En vivo se relee cada segundo si
    cambian los archivos. No entran en el resumen del bucle grabado (solo cuentan las del autor).
  - Probado: cinco posiciones del ratón en K/DA y Miku cybercore; vista previa; en vivo con un lector falso de la
    memoria compartida (ratón sobre una ventana, y quitada a mitad: vuelve sola). 80/80, iguales sin cámara.
- 2026-12-08: **la portable y la precompilada llevan el fondo de escenas de KDE** (no lo llevaban: la portable las
  veía como bucle grabado y la precompilada no tenía qué instalar). `release.sh` lo compila (con Qt DBus) y lo
  mete en `plasma/org.wlselector.escena`; la portable lo copia a la carpeta de fondos de Plasma al poner una escena
  (`internal/plasma/escena.go`, con la marca `.wlselector-portable`; si hay uno de install.sh no se toca; si es de otra
  portable y distinto, se cambia). El script del modo prueba y `desinstalar.sh` de la portable lo quitan (y el
  script de KWin). Los fondos de Plasma del usuario se buscan en `$XDG_DATA_HOME` (donde los busca Plasma).
