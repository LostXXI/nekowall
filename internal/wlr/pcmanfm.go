// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package wlr

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/rcfile"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Convivencia con pcmanfm-qt, que en estos escritorios suele dibujar los iconos.

// desktopPids son los pcmanfm-qt que están dibujando el escritorio.
func desktopPids() []int {
	var out []int
	for _, p := range sys.PidsOf("pcmanfm-qt") {
		for _, a := range sys.Cmdline(p) {
			if strings.HasPrefix(a, "--desktop") {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

func PcmanfmDesktop() bool { return len(desktopPids()) > 0 }

// launch es cómo se arranca el escritorio de pcmanfm-qt: variables de entorno delante
// (`env XDG_CURRENT_DESKTOP=LXQt …`) y perfil (`--profile=lxqt`, `--profile lxqt`, `-p lxqt`).
type launch struct {
	env     []string // «CLAVE=valor»
	profile string
}

var envVar = regexp.MustCompile(`^[A-Za-z0-9_]+=`)

func parseLaunch(cmd string) launch {
	var l launch
	toks := strings.Fields(cmd)
	for i := range toks {
		toks[i] = strings.Trim(toks[i], `"'`)
	}
	for len(toks) > 0 && (toks[0] == "env" || envVar.MatchString(toks[0])) {
		if toks[0] != "env" {
			l.env = append(l.env, toks[0])
		}
		toks = toks[1:]
	}
	for i, t := range toks {
		if p, ok := strings.CutPrefix(t, "--profile="); ok {
			l.profile = p
		} else if (t == "--profile" || t == "-p") && i+1 < len(toks) {
			l.profile = toks[i+1]
		}
	}
	return l
}

// profileArg es la opción de perfil (vacía si no usa ninguno).
func (l launch) profileArg() []string {
	if l.profile == "" {
		return nil
	}
	return []string{"--profile=" + l.profile}
}

// prefix es «env A=B C=D » (o "") para escribir en una línea de arranque.
func (l launch) prefix() string {
	if len(l.env) == 0 {
		return ""
	}
	return "env " + strings.Join(l.env, " ") + " "
}

// command es un programa con ese entorno y ese perfil.
func (l launch) command(program string, args ...string) *exec.Cmd {
	c := exec.Command(program, append(args, l.profileArg()...)...)
	c.Env = append(os.Environ(), l.env...)
	return c
}

// currentLaunch: cómo está arrancado pcmanfm-qt o, si no está en marcha, cómo se arranca al iniciar sesión.
func currentLaunch() launch {
	auto := parseLaunch(autostartCommand())
	if pids := desktopPids(); len(pids) > 0 {
		// El entorno del proceso no se ve en su línea de órdenes: se toma de la del arranque.
		auto.profile = parseLaunch(strings.Join(sys.Cmdline(pids[0]), " ")).profile
	}
	return auto
}

func isDesktopCommand(c string) bool {
	if !strings.Contains(c, "pcmanfm-qt") || strings.Contains(c, "--desktop-off") || strings.Contains(c, "--desktop-pref") {
		return false
	}
	return strings.Contains(c, "--desktop") || strings.Contains(" "+strings.Join(strings.Fields(c), " ")+" ", " -d ")
}

// autostartCommand es la línea que arranca el escritorio de pcmanfm-qt, activa o comentada por WLSelector, en el
// `[autostart]` de Wayfire o en un autostart XDG ("" si no hay).
func autostartCommand() string {
	for _, line := range sys.Lines(sys.ReadText(wayfireIni())) {
		line = strings.TrimSpace(strings.TrimPrefix(line, offMark))
		if _, cmd, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") && isDesktopCommand(cmd) {
			return strings.TrimSpace(cmd)
		}
	}
	for _, f := range autostartFiles() {
		if e := desktopExec(f); isDesktopCommand(e) {
			return e
		}
	}
	return ""
}

const systemAutostart = "/etc/xdg/autostart"

func userAutostart() string { return filepath.Join(sys.ConfigHome(), "autostart") }

func autostartFiles() []string {
	var out []string
	for _, d := range []string{userAutostart(), systemAutostart} {
		fs, _ := os.ReadDir(d) // ya viene ordenado
		for _, f := range fs {
			if strings.HasSuffix(f.Name(), ".desktop") {
				out = append(out, filepath.Join(d, f.Name()))
			}
		}
	}
	return out
}

func desktopExec(path string) string {
	for _, l := range sys.Lines(sys.ReadText(path)) {
		if e, ok := strings.CutPrefix(strings.TrimSpace(l), "Exec="); ok {
			return strings.TrimSpace(e)
		}
	}
	return ""
}

// procStart es el momento de arranque de un proceso (en «ticks» desde el arranque del sistema) y los segundos que
// lleva en marcha. ok = false si ya no existe.
func procStart(pid int) (start uint64, age float64, ok bool) {
	stat := sys.ReadText("/proc/" + strconv.Itoa(pid) + "/stat")
	// El nombre va entre paréntesis y puede tener espacios: los campos empiezan tras el último ')'.
	f := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
	up := strings.Fields(sys.ReadText("/proc/uptime"))
	if len(f) < 20 || len(up) == 0 {
		return 0, 0, false
	}
	start, err1 := strconv.ParseUint(f[19], 10, 64)
	uptime, err2 := strconv.ParseFloat(up[0], 64)
	return start, uptime - float64(start)/100, err1 == nil && err2 == nil // USER_HZ = 100 en Linux
}

func young(pid int) bool { _, age, ok := procStart(pid); return ok && age < 3 }

// waitReady espera a que el escritorio de pcmanfm-qt lleve unos segundos en marcha antes de mandarle órdenes.
// Recién arrancado aún no atiende por D-Bus, y una orden nuestra se quedaría como «instancia principal»: el
// pcmanfm-qt de verdad le cedería el escritorio y se cerraría (pasaba al iniciar sesión).
func waitReady() {
	sys.WaitFor(50, 100*time.Millisecond, func() bool {
		for _, p := range desktopPids() {
			if young(p) {
				return false
			}
		}
		return true
	})
}

func settingsConf(profile string) string {
	if profile == "" {
		profile = "default"
	}
	return filepath.Join(sys.ConfigHome(), "pcmanfm-qt", profile, "settings.conf")
}

// PcmanfmSetWallpaper cambia el fondo del pcmanfm-qt en marcha, salvo que ya sea ese archivo con ese modo.
func PcmanfmSetWallpaper(file, mode string) error {
	conf := map[string]string{}
	for _, l := range sys.Lines(sys.ReadText(settingsConf(currentLaunch().profile))) {
		if k, v, ok := strings.Cut(l, "="); ok {
			if k = strings.TrimSpace(k); conf[k] == "" {
				conf[k] = strings.TrimSpace(v)
			}
		}
	}
	if conf["Wallpaper"] == file && conf["WallpaperMode"] == mode {
		return nil
	}
	waitReady()
	_, err := sys.Run("pcmanfm-qt", "--set-wallpaper", file, "--wallpaper-mode", mode)
	return err
}

// transparentSVG es el truco de los usuarios de pcmanfm-qt para ver un fondo animado detrás de sus iconos.
func transparentSVG() (string, error) {
	p := filepath.Join(sys.CacheDir(), "transparente.svg")
	if sys.IsFile(p) {
		return p, nil
	}
	if err := os.MkdirAll(sys.CacheDir(), 0o755); err != nil {
		return "", err
	}
	return p, os.WriteFile(p, []byte("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"16\" height=\"16\"/>\n"), 0o644)
}

// raisePcmanfmDesktop: pcmanfm-qt pone su escritorio en la capa «background», la misma que mpvpaper, y dentro de
// una capa queda encima lo último que se abre. Si su escritorio es anterior al vídeo, se cierra y se vuelve a abrir
// (con su perfil y entorno) para que sus iconos queden encima del vídeo.
func raisePcmanfmDesktop(monitors []string) {
	pids := desktopPids()
	if len(pids) == 0 {
		return
	}
	var newest uint64
	for _, p := range sys.PidsOf("mpvpaper") {
		if s, _, ok := procStart(p); ok {
			newest = max(newest, s)
		}
	}
	if s, _, ok := procStart(pids[0]); ok && newest > 0 && s > newest {
		return // arrancó después del vídeo: ya está encima
	}
	// Recién arrancado (p. ej. al iniciar sesión) puede no atender aún las órdenes por D-Bus.
	sys.WaitFor(40, 100*time.Millisecond, func() bool { return !young(pids[0]) })
	// Esperar a que mpvpaper esté en marcha (su socket) y a que muestre su capa.
	sys.WaitFor(40, 100*time.Millisecond, func() bool {
		for _, m := range monitors {
			if !sys.Exists(pause.PaperSocket(m)) {
				return false
			}
		}
		return true
	})
	time.Sleep(500 * time.Millisecond)
	l := currentLaunch()
	if pcmanfmHasWindows() {
		// Mismo proceso (sus ventanas siguen abiertas): cerrar y reabrir solo el escritorio, por D-Bus.
		sys.RunBounded(l.command("pcmanfm-qt", "--desktop-off"), 3*time.Second)
		sys.RunBounded(l.command("pcmanfm-qt", "--desktop"), 3*time.Second)
		return
	}
	restartPcmanfm(pids, l)
}

// pcmanfmHasWindows dice si tiene carpetas abiertas: si no, con --desktop-off se cerraría entero.
func pcmanfmHasWindows() bool {
	out, _ := sys.Run("lswt", "-j")
	v, _ := jsonv.Parse([]byte(out))
	for _, t := range v.Get("toplevels").List() {
		if strings.Contains(t.Get("app-id").StrOr(""), "pcmanfm") {
			return true
		}
	}
	return false
}

// restartPcmanfm cierra pcmanfm-qt y lo vuelve a abrir con su misma línea de arranque, aparte de WLSelector.
func restartPcmanfm(pids []int, l launch) {
	cmd := autostartCommand()
	if cmd == "" {
		cmd = l.prefix() + strings.Join(sys.Cmdline(pids[0]), " ")
	}
	for _, p := range pids {
		sys.Term(p)
	}
	sys.WaitFor(30, 100*time.Millisecond, func() bool {
		for _, p := range pids {
			if sys.Alive(p) {
				return false
			}
		}
		return true
	})
	// Si el viejo aún no soltó su nombre en D-Bus, el nuevo se cree segundo y se cierra: comprobar y reintentar.
	time.Sleep(400 * time.Millisecond)
	os.MkdirAll(sys.CacheDir(), 0o755)
	for range 3 {
		c := exec.Command("sh", "-c", cmd)
		if f, err := os.OpenFile(filepath.Join(sys.CacheDir(), "pcmanfm.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			c.Stdout, c.Stderr = f, f
			defer f.Close()
		}
		if _, err := sys.Detach(c); err != nil {
			return
		}
		time.Sleep(2500 * time.Millisecond)
		if PcmanfmDesktop() {
			return
		}
	}
}

// ── Iconos del escritorio de WLSelector ───────────────────────────────────────

const (
	offMark = "# wlselector (desactivado mientras se usan los iconos de WLSelector): "
	xdgMark = "X-WLSelector-Disabled=true"
)

// DesktopIconsEnabled dice si están activados los iconos de WLSelector.
func DesktopIconsEnabled() bool { return sys.ReadState(statePath())["desktop_icons"] == "true" }

// SetDesktopIcons activa o desactiva los iconos del escritorio de WLSelector (ahora y al iniciar sesión). Con on, el
// escritorio de pcmanfm-qt se desactiva (su línea queda comentada y se restaura al desactivarlos).
func SetDesktopIcons(on bool, gui string) (string, error) {
	// Mismo entorno y perfil con que arranca el escritorio de pcmanfm-qt: así los iconos de WLSelector usan el mismo
	// tema, los mismos ajustes y posiciones.
	l := currentLaunch()
	st := sys.ReadState(statePath())
	st["desktop_icons"] = strconv.FormatBool(on)
	if err := st.Write(statePath()); err != nil {
		return "", err
	}
	args := strings.Join(append([]string{"--desktop"}, l.profileArg()...), " ")

	// Autostart XDG (sway, labwc, Hyprland con xdg-autostart…).
	if err := os.MkdirAll(userAutostart(), 0o755); err != nil {
		return "", err
	}
	f := filepath.Join(userAutostart(), "wlselector-escritorio.desktop")
	if on {
		text := "[Desktop Entry]\nType=Application\nName=WLSelector (iconos del escritorio)\nExec=" + l.prefix() +
			"\"" + gui + "\" " + args + "\nNotShowIn=KDE;MATE;GNOME;XFCE;\nNoDisplay=true\n"
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			return "", err
		}
	} else {
		os.Remove(f)
	}
	if err := toggleXDG(on); err != nil {
		return "", err
	}
	// Wayfire: su propio [autostart].
	if ini := wayfireIni(); sys.IsFile(ini) {
		text := toggleWayfire(sys.ReadText(ini), on)
		if on {
			text = rcfile.IniSet(text, "autostart", "wlselector_desktop", l.prefix()+gui+" "+args)
		} else {
			text = rcfile.IniRemove(text, "autostart", "wlselector_desktop")
		}
		if err := sys.WriteIfChanged(ini, text); err != nil {
			return "", err
		}
	}
	// Ahora mismo: cambiar un escritorio por el otro.
	if on {
		for _, p := range desktopPids() {
			sys.Term(p)
		}
		sys.Detach(l.command(gui, "--desktop"))
		return "Iconos del escritorio de WLSelector activados (encima del fondo animado)", nil
	}
	for _, p := range sys.PidsOf("wlselector-gui") {
		if sys.Subcommand(p, "--desktop") {
			sys.Term(p)
		}
	}
	if sys.Has("pcmanfm-qt") && autostartCommand() != "" {
		// Si hay un vídeo de fondo, el escritorio de pcmanfm-qt vuelve transparente para que se vea.
		if svg, err := transparentSVG(); err == nil && len(st.Keys("pid.")) > 0 {
			conf := settingsConf(l.profile)
			text := rcfile.IniSet(rcfile.IniSet(sys.ReadText(conf), "Desktop", "Wallpaper", svg), "Desktop", "WallpaperMode", "tile")
			os.MkdirAll(filepath.Dir(conf), 0o755)
			os.WriteFile(conf, []byte(text), 0o644)
		}
		sys.Detach(l.command("pcmanfm-qt", "--desktop"))
	}
	return "Iconos del escritorio de WLSelector desactivados: vuelve el escritorio de pcmanfm-qt", nil
}

// toggleWayfire comenta las líneas de `[autostart]` que arrancan el escritorio de pcmanfm-qt (on) o las restaura.
func toggleWayfire(text string, on bool) string {
	var out []string
	in := false
	for _, line := range sys.Lines(text) {
		if name, ok := rcfile.Section(line); ok {
			in = name == "autostart"
		}
		t := strings.TrimSpace(line)
		if on && in && !strings.HasPrefix(t, "#") && strings.Contains(t, "pcmanfm-qt") &&
			(strings.Contains(t, "--desktop") || strings.Contains(t, " -d")) {
			line = offMark + line
		} else if !on {
			line = strings.TrimPrefix(line, offMark)
		}
		out = append(out, line)
	}
	return rcfile.JoinLines(out)
}

// toggleXDG desactiva el autostart XDG del escritorio de pcmanfm-qt con Hidden=true (en ~/.config/autostart, con
// una copia si el original es de /etc/xdg/autostart) y lo restaura al desactivar los iconos de WLSelector.
func toggleXDG(on bool) error {
	for _, f := range autostartFiles() {
		text := sys.ReadText(f)
		ours := strings.Contains(text, xdgMark)
		mine := filepath.Dir(f) == userAutostart()
		if !isDesktopCommand(desktopExec(f)) {
			continue
		}
		if on && !ours {
			target := filepath.Join(userAutostart(), filepath.Base(f))
			if !mine && sys.Exists(target) {
				continue // ya hay una copia del usuario: se trata esa
			}
			if err := os.WriteFile(target, []byte(strings.TrimRight(text, " \t\r\n")+"\nHidden=true\n"+xdgMark+"\n"), 0o644); err != nil {
				return err
			}
		} else if !on && ours && mine {
			system := filepath.Join(systemAutostart, filepath.Base(f))
			if sys.IsFile(system) && !strings.Contains(sys.ReadText(system), xdgMark) {
				os.Remove(f) // era una copia nuestra del de /etc
				continue
			}
			var keep []string
			for _, l := range sys.Lines(text) {
				if t := strings.TrimSpace(l); t != "Hidden=true" && t != xdgMark {
					keep = append(keep, l)
				}
			}
			if err := os.WriteFile(f, []byte(rcfile.JoinLines(keep)), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// PcmanfmRestoreScript (modo prueba): si pcmanfm-qt dibuja el escritorio, las órdenes que le devuelven su fondo de
// ahora (WLSelector lo cambia: la imagen, o un SVG transparente para ver el vídeo debajo). "" si no lo dibuja.
func PcmanfmRestoreScript() string {
	if !PcmanfmDesktop() {
		return ""
	}
	profile := currentLaunch().profile
	conf := settingsConf(profile)
	text := sys.ReadText(conf)
	file, mode := rcfile.IniGet(text, "Desktop", "Wallpaper"), rcfile.IniGet(text, "Desktop", "WallpaperMode")
	if mode == "" {
		mode = "stretch"
	}
	set := "pcmanfm-qt"
	if profile != "" {
		set += " --profile=" + sys.ShellQuote(profile)
	}
	if file != "" {
		set += " --set-wallpaper " + sys.ShellQuote(file)
	}
	set += " --wallpaper-mode " + sys.ShellQuote(mode)
	// Al iniciar sesión, si su escritorio aún no está, se cambia su archivo de ajustes antes de que lo lea.
	sed := "sed -i " + sys.ShellQuote("/^\\[Desktop\\]/,/^\\[/{s|^Wallpaper=.*|Wallpaper="+sedEscape(file)+"|;s|^WallpaperMode=.*|WallpaperMode="+
		sedEscape(mode)+"|}") + " " + sys.ShellQuote(conf)
	return "# pcmanfm-qt: el fondo de su escritorio\n" +
		"i=0; while [ $i -lt 20 ] && ! pgrep -f " + sys.ShellQuote("pcmanfm-qt.*--desktop") + " >/dev/null 2>&1; do i=$((i+1)); sleep 1; done\n" +
		"if pgrep -f " + sys.ShellQuote("pcmanfm-qt.*--desktop") + " >/dev/null 2>&1; then " + set + "; else " + sed + "; fi"
}

// sedEscape protege lo que es especial en el reemplazo de `s|…|…|` de sed.
func sedEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `|`, `\|`, `&`, `\&`).Replace(s)
}
