// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/scene"
	"github.com/LostXXI/wlselector/internal/steam"
)

// Fondos del Workshop de Wallpaper Engine (ver internal/steam). Se descargan con «Descargar con enlace», igual que los
// de YouTube: link-info reconoce los enlaces del Workshop y link-download --format steam los baja con SteamCMD.

// steamCommand: `wlselector steam [status|install|login [CUENTA]|logout|adult on|off] [--json]`.
func steamCommand(o options) error {
	what := "status"
	if a := o.args(); len(a) > 0 {
		what = a[0]
	}
	switch what {
	case "status":
		st := map[string]any{"installed": steam.Installed(), "account": steam.Account(), "loggedIn": steam.LoggedIn(),
			"adult": steam.AdultAllowed(), "has32bit": steam.Has32Bit(), "dir": steam.Dir()}
		if o.has("--json") {
			printJSON(st)
			return nil
		}
		switch {
		case !steam.Installed():
			fmt.Println("SteamCMD no está descargado (se descarga al iniciar sesión).")
		case steam.LoggedIn():
			fmt.Printf("Sesión iniciada en Steam como «%s».\n", steam.Account())
		default:
			fmt.Println("Sin sesión de Steam: `wlselector steam login TU_CUENTA`.")
		}
		fmt.Printf("Contenido para adultos: %s\n", map[bool]string{true: "permitido", false: "bloqueado"}[steam.AdultAllowed()])
		return nil
	case "install":
		return steam.Install(func(s string) { fmt.Println(s) })
	case "login":
		return steamLoginTerminal(o)
	case "logout":
		return say("Sesión de Steam cerrada", steam.Logout())
	case "adult":
		a := o.args()
		if len(a) < 2 || (a[1] != "on" && a[1] != "off") {
			return errors.New("uso: wlselector steam adult on|off")
		}
		return say(map[bool]string{true: "Contenido para adultos permitido", false: "Contenido para adultos bloqueado"}[a[1] == "on"],
			steam.SetAdult(a[1] == "on"))
	case "remove":
		return say("SteamCMD borrado (con la sesión)", steam.Remove())
	case "search":
		page, err := o.integer("--page", 1)
		if err != nil {
			return err
		}
		q := steam.Query{Text: strings.Join(o.args()[1:], " "), Sort: o.or("--sort", "trend"), Type: o.or("--type", "video"),
			Resolution: o.or("--resolution", ""), Page: page}
		if g := o.or("--genre", ""); g != "" {
			q.Genres = strings.Split(g, ",")
		}
		r, err := steam.Browse(q)
		if err != nil {
			return err
		}
		if o.has("--json") {
			printJSON(r)
			return nil
		}
		fmt.Printf("Página %d de %d (%d fondos)\n", r.Page, r.Pages, r.Total)
		for _, it := range r.Items {
			fmt.Printf("  %-11s %-50.50s  %dx%d  %d MB\n", it.ID, it.Title, it.Width, it.Height, it.Size>>20)
		}
		return nil
	case "subscribed":
		items, err := steam.Subscribed()
		if o.has("--json") {
			printJSON(items)
			return err
		}
		for _, it := range items {
			fmt.Printf("  %-11s %-6s %-50.50s  %d MB\n", it.ID, it.Type, it.Title, it.Size>>20)
		}
		return err
	}
	return fmt.Errorf("uso: wlselector steam [status|login [CUENTA]|logout|adult on|off|search [TEXTO]|subscribed|remove] (no «%s»)", what)
}

// steamLoginTerminal inicia sesión en la terminal: SteamCMD pregunta la contraseña y el código directamente.
func steamLoginTerminal(o options) error {
	if !steam.Installed() {
		if err := steam.Install(func(s string) { fmt.Println(s) }); err != nil {
			return err
		}
	}
	user := ""
	if a := o.args(); len(a) > 1 {
		user = a[1]
	}
	if user == "" {
		fmt.Print("Cuenta de Steam (el nombre con el que entras, no el apodo): ")
		fmt.Scanln(&user)
	}
	l, err := steam.StartLogin(user)
	if err != nil {
		return err
	}
	ask := map[steam.Step]string{steam.NeedPassword: "Contraseña (no se ve al escribir): ",
		steam.NeedEmailCode: "Código de Steam Guard que te llegó por correo: ", steam.NeedAppCode: "Código de la app de Steam del móvil: "}
	for ev := range l.Events {
		switch ev.Step {
		case steam.LoggedInOK:
			fmt.Printf("Sesión iniciada como «%s». Ya puedes descargar fondos del Workshop.\n", steam.Account())
			return nil
		case steam.LoginFailed:
			return ev.Err
		default:
			fmt.Print(ask[ev.Step])
			answer, err := readSecret(ev.Step == steam.NeedPassword)
			if err != nil {
				l.Cancel()
				return err
			}
			if err := l.Answer(answer); err != nil {
				return err
			}
		}
	}
	return errors.New("SteamCMD se cerró sin iniciar sesión")
}

// readSecret lee una línea; si secret, sin que se vea en la terminal.
func readSecret(secret bool) (string, error) {
	if secret {
		if stty("-echo") == nil {
			defer func() { stty("echo"); fmt.Println() }()
		}
	}
	var s string
	_, err := fmt.Scanln(&s)
	return strings.TrimSpace(s), err
}

// stty cambia el modo de la terminal (p. ej. «-echo»: no enseñar lo que se escribe).
func stty(arg string) error {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return err
	}
	defer tty.Close()
	c := exec.Command("stty", arg)
	c.Stdin = tty
	return c.Run()
}

// ── Descargar con enlace ────────────────────────────────────────────────────

// steamLinkInfo es lo que enseña la ventana de «Descargar con enlace» de un fondo del Workshop.
func steamLinkInfo(id string) (map[string]any, error) {
	it, err := steam.Details(id)
	if err != nil {
		return nil, err
	}
	thumbnail := it.Preview
	if it.Adult && !steam.AdultAllowed() {
		thumbnail = "" // la vista previa de un fondo para adultos tampoco se enseña si no se aceptó
	}
	formats := []format{}
	local := steam.LocalDir(it.ID)
	var missing []string
	if it.Compatible {
		size := it.Size
		f := format{ID: "steam", Width: it.Width, Height: it.Height, Ext: "mp4", Codec: "Steam Workshop", Size: &size}
		if it.Type == "scene" {
			// la escena se dibuja a la resolución que se elija; sin la etiqueta de resolución, 1080p
			if f.Height <= 0 || f.Width <= 0 {
				f.Width, f.Height = 1920, 1080
			}
			f.Codec, f.Ext, f.Scene = "Escena", "", true
			if local != "" {
				if sc, err := scene.Load(local, steam.EngineAssets()); err == nil {
					missing = sc.Missing
					sc.Close()
				}
			}
			formats = []format{f} // se guarda la escena: se dibuja al ponerla, al tamaño de la pantalla
		} else {
			formats = addConversions([]format{f})
		}
	}
	if missing == nil {
		missing = []string{}
	}
	return map[string]any{
		"title": it.Title, "thumbnail": thumbnail, "webpage_url": "https://steamcommunity.com/sharedfiles/filedetails/?id=" + it.ID,
		"preview": "", "preview_codec": "", "image": false, "formats": roundFps(formats),
		"steam": map[string]any{"id": it.ID, "type": it.Type, "rating": it.Rating, "compatible": it.Compatible,
			"reason": it.Reason, "adult": it.Adult, "installed": steam.Installed(), "loggedIn": steam.LoggedIn(),
			"local":   local != "",
			"account": steam.Account(),
			// escenas: si falta Wallpaper Engine (sus shaders) y qué piezas no se verán (solo si ya está en el equipo)
			"needsEngine": it.Type == "scene" && steam.EngineAssets() == "", "missing": missing},
	}, nil
}

// withSteam baja el fondo con SteamCMD y deja su vídeo en tmpDir; si es una escena, la dibuja y graba en un vídeo en
// bucle. Lo que SteamCMD bajó para esto se borra después (queda solo el vídeo, en la carpeta de fondos); una suscripción que ya
// estaba en el equipo no se toca: se copia su vídeo.
func (d *download) withSteam(bar progress) (string, error) {
	id, ok := steam.IDFromURL(d.url)
	if !ok {
		return "", errors.New("no es un enlace del Workshop de Steam")
	}
	// Una suscripción que SteamCMD ya bajó se usa tal cual (también sin conexión); si no, se descarga.
	local := steam.LocalDir(id)
	it, err := steam.Details(id) // también aquí: la clasificación y el tipo se comprueban siempre, no solo en la ventana
	switch {
	case err != nil && local == "":
		return "", err
	case err == nil && !it.Compatible:
		return "", errors.New(it.Reason)
	case it.Type == "scene" && steam.EngineAssets() == "":
		return "", errNeedEngine
	}
	dir := local
	renderBar := wholeBar
	if dir == "" {
		dlBar := bar
		if it.Type == "scene" { // después se comprueba qué piezas no se dibujan
			dlBar, renderBar = progress{0, 90}, progress{90, 10}
		}
		dlBar.report(0)
		if dir, err = steam.Download(id, it.Size, dlBar.report); err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
	}
	p, err := steam.ReadProject(dir)
	if err != nil {
		return "", err
	}
	if (p.Rating == "Questionable" || p.Rating == "Mature") && !steam.AdultAllowed() { // sin conexión, lo dice project.json
		return "", errors.New("contenido para adultos (" + p.Rating + "): actívalo en Ajustes → Cuenta de Steam para usarlo")
	}
	if p.Type == "scene" {
		return d.keepScene(dir, local != "", renderBar)
	}
	if p.Type != "" && p.Type != "video" {
		return "", fmt.Errorf("el fondo descargado es de tipo «%s», no un vídeo ni una escena", p.Type)
	}
	video, err := steam.VideoFile(dir, p)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(d.tmpDir, "descarga"+strings.ToLower(filepath.Ext(video)))
	if local != "" {
		err = copyFile(video, dest)
	} else {
		err = move(video, dest)
	}
	if err != nil {
		return "", err
	}
	os.Chmod(dest, 0o644) // Steam los deja como ejecutables
	return dest, nil
}

var errNeedEngine = errors.New("para convertir escenas hace falta Wallpaper Engine instalado con SteamCMD (sus shaders; " +
	"unos 770 MB). WLSelector no lo abre: solo usa sus archivos")

// keepScene deja la escena (su carpeta entera) en tmpDir para guardarla en la carpeta de fondos: se dibuja al ponerla, con las
// opciones que elija el usuario. Una suscripción se copia (no se toca); lo que bajó SteamCMD para esto, se mueve.
func (d *download) keepScene(dir string, subscribed bool, bar progress) (string, error) {
	dest := filepath.Join(d.tmpDir, "escena")
	bar.report(0)
	if subscribed || os.Rename(dir, dest) != nil {
		if err := copyDir(dir, dest); err != nil {
			return "", err
		}
	} else { // movida tal cual: Steam deja los archivos como ejecutables
		filepath.WalkDir(dest, func(p string, e fs.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				os.Chmod(p, 0o644)
			}
			return nil
		})
	}
	if sc, err := scene.Load(dest, steam.EngineAssets()); err == nil {
		d.missing = append([]string{}, sc.Missing...)
		sc.Close()
	}
	bar.report(100)
	return dest, nil
}

// copyDir copia una carpeta con sus subcarpetas (sin enlaces simbólicos; los archivos, sin permiso de ejecución: Steam
// los deja así).
func copyDir(from, to string) error {
	return filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		switch {
		case e.IsDir():
			return os.MkdirAll(dst, 0o755)
		case e.Type().IsRegular():
			if err := copyFile(p, dst); err != nil {
				return err
			}
			return os.Chmod(dst, 0o644)
		}
		return nil
	})
}

// copyFile copia un archivo (sin tocar el original).
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		os.Remove(to)
	}
	return err
}
