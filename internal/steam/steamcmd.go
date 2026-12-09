// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package steam descarga fondos del Workshop de Wallpaper Engine con SteamCMD, el descargador oficial de Valve para la
// terminal: sin el cliente de Steam, sin Proton y sin abrir Wallpaper Engine. Hace falta una cuenta de Steam que tenga
// Wallpaper Engine.
//
// SteamCMD vive en ~/.local/share/wlselector/steamcmd y se ejecuta con HOME=<esa carpeta>/home, así guarda ahí su
// configuración y la sesión (si no, crearía ~/Steam). WLSelector nunca guarda la contraseña: se le pasa a SteamCMD por su
// entrada y SteamCMD guarda solo un permiso de sesión, como el cliente de Steam.
package steam

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/sys"
)

// AppID es Wallpaper Engine en Steam.
const AppID = "431960"

const tarURL = "https://steamcdn-a.akamaihd.net/client/installer/steamcmd_linux.tar.gz"

// Dir es la carpeta de SteamCMD.
func Dir() string { return filepath.Join(sys.DataDir(), "steamcmd") }

func home() string      { return filepath.Join(Dir(), "home") }
func script() string    { return filepath.Join(Dir(), "steamcmd.sh") }
func steamDir() string  { return filepath.Join(home(), "Steam") }
func configVDF() string { return filepath.Join(steamDir(), "config", "config.vdf") }

// ContentDir es donde SteamCMD deja los fondos descargados (una carpeta por número del Workshop).
func ContentDir() string { return filepath.Join(steamDir(), "steamapps", "workshop", "content", AppID) }

// EngineAssets es la carpeta assets de Wallpaper Engine instalado con SteamCMD ("" si no está). Las escenas la
// necesitan: sus shaders base y los efectos que trae Wallpaper Engine están ahí (WLSelector no los distribuye).
func EngineAssets() string {
	for _, d := range []string{
		filepath.Join(steamDir(), "steamapps", "common", "wallpaper_engine", "assets"),
		filepath.Join(Dir(), "linux32", "steamapps", "content", "app_"+AppID, "depot_431961", "assets"), // download_depot
		filepath.Join(steamDir(), "steamapps", "content", "app_"+AppID, "depot_431961", "assets"),
	} {
		if sys.IsFile(filepath.Join(d, "shaders", "genericimage2.frag")) {
			return d
		}
	}
	return ""
}

func downloadingDir() string {
	return filepath.Join(steamDir(), "steamapps", "workshop", "downloads", AppID)
}

// Installed dice si SteamCMD está descargado.
func Installed() bool {
	return sys.IsFile(script()) && sys.IsFile(filepath.Join(Dir(), "linux32", "steamcmd"))
}

// Has32Bit dice si el sistema puede ejecutar SteamCMD, que es un programa de 32 bits.
func Has32Bit() bool {
	for _, p := range []string{"/lib/ld-linux.so.2", "/usr/lib32/ld-linux.so.2", "/lib32/ld-linux.so.2", "/usr/lib/ld-linux.so.2"} {
		if sys.Exists(p) {
			return true
		}
	}
	return false
}

// ErrNo32Bit explica qué instalar si faltan las librerías de 32 bits.
var ErrNo32Bit = errors.New("SteamCMD es un programa de 32 bits y faltan sus librerías. Instálalas y vuelve a intentarlo: " +
	"Void: sudo xbps-install -S void-repo-multilib && sudo xbps-install -S glibc-32bit libgcc-32bit · Debian: sudo apt install lib32gcc-s1 · " +
	"Arch: sudo pacman -S lib32-gcc-libs (con el repositorio multilib activado)")

// command prepara SteamCMD con su carpeta propia como HOME.
func command(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, script(), args...)
	env := []string{"HOME=" + home()}
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "HOME=") {
			env = append(env, e)
		}
	}
	c.Env, c.Dir = env, Dir()
	return c
}

// Install descarga SteamCMD (unos 2 MB) y deja que se actualice solo (unos 200 MB más). status recibe qué está haciendo.
func Install(status func(string)) error {
	if !Has32Bit() {
		return ErrNo32Bit
	}
	if err := os.MkdirAll(home(), 0o755); err != nil {
		return err
	}
	status("Descargando SteamCMD de Valve…")
	tmp := filepath.Join(Dir(), ".steamcmd.part.tar.gz")
	defer os.Remove(tmp)
	if _, stderr, err := sys.Exec("curl", "-fsSL", "--proto", "=https", "--retry", "3", "-A", "WLSelector/0.1", "-o", tmp, tarURL); err != nil {
		return fmt.Errorf("no se pudo descargar SteamCMD: %s", sys.LastLine(stderr, err.Error()))
	}
	if _, stderr, err := sys.Exec("tar", "-xzf", tmp, "-C", Dir()); err != nil {
		return fmt.Errorf("no se pudo descomprimir SteamCMD: %s", sys.LastLine(stderr, err.Error()))
	}
	status("SteamCMD se está actualizando (solo la primera vez, unos 200 MB)…")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	out, err := command(ctx, "+quit").CombinedOutput()
	if err != nil || !Installed() {
		return fmt.Errorf("SteamCMD no pudo actualizarse: %s", sys.LastLine(clean(string(out)), fmt.Sprint(err)))
	}
	return nil
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// clean quita los códigos de color de la salida de SteamCMD.
func clean(s string) string { return ansi.ReplaceAllString(s, "") }

// Account es la cuenta con la que se inició sesión ("" si ninguna).
func Account() string {
	v := parseVDF(sys.ReadText(configVDF()))
	accounts, _ := v.path("InstallConfigStore", "Software", "Valve", "Steam", "Accounts").(vdf)
	for name := range accounts {
		return name
	}
	return ""
}

// LoggedIn dice si SteamCMD tiene guardada una sesión (para entrar sin contraseña).
func LoggedIn() bool {
	if Account() == "" {
		return false
	}
	cache, _ := parseVDF(sys.ReadText(configVDF())).path("InstallConfigStore", "Software", "Valve", "Steam", "ConnectCache").(vdf)
	return len(cache) > 0
}

// Logout cierra la sesión: se la revoca a Steam (si se puede) y se borran la configuración y los datos de la cuenta.
func Logout() error {
	if user := Account(); user != "" && Installed() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		command(ctx, "+@NoPromptForPassword", "1", "+login", user, "+logout", "+quit").Run()
		cancel()
	}
	for _, d := range []string{"config", "userdata"} {
		if err := os.RemoveAll(filepath.Join(steamDir(), d)); err != nil {
			return err
		}
	}
	return nil
}

// Remove borra SteamCMD entero (con la sesión y lo que quedara a medio descargar).
func Remove() error {
	Logout()
	return os.RemoveAll(Dir())
}

// ErrNeedLogin: no hay sesión guardada (o caducó).
var ErrNeedLogin = errors.New("hay que iniciar sesión en Steam (Ajustes → Cuenta de Steam)")

var (
	successRe = regexp.MustCompile(`Success\. Downloaded item (\d+) to "([^"]+)"`)
	failRe    = regexp.MustCompile(`ERROR! Download item (\d+) failed \(([^)]*)\)`)
	loginFail = regexp.MustCompile(`(?:FAILED|ERROR) \(([^)]*)\)`)
)

// Download descarga un fondo del Workshop y devuelve su carpeta. size es lo que ocupa (de Details), para el avance;
// progress recibe el porcentaje. No pregunta nada: sin sesión guardada devuelve ErrNeedLogin.
func Download(id string, size int64, progress func(pct int)) (string, error) {
	if !Installed() {
		return "", errors.New("falta SteamCMD: inicia sesión en Steam desde Ajustes → Cuenta de Steam")
	}
	user := Account()
	if user == "" {
		return "", ErrNeedLogin
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
	defer cancel()
	c := command(ctx, "+@NoPromptForPassword", "1", "+login", user, "+workshop_download_item", AppID, id, "+quit")
	var out strings.Builder
	c.Stdout, c.Stderr = &out, io.Discard
	if err := c.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	tick := time.NewTicker(700 * time.Millisecond)
	defer tick.Stop()
	last := -1
	for running := true; running; {
		select {
		case err := <-done:
			running = false
			if err != nil && ctx.Err() != nil {
				return "", errors.New("la descarga tardó demasiado")
			}
		case <-tick.C:
			if size > 0 {
				got := dirSize(filepath.Join(downloadingDir(), id)) + dirSize(filepath.Join(ContentDir(), id))
				if pct := int(min(got*100/size, 99)); pct != last {
					last = pct
					progress(pct)
				}
			}
		}
	}
	return parseDownload(clean(out.String()), id)
}

// parseDownload interpreta lo que respondió SteamCMD a una descarga.
func parseDownload(out, id string) (string, error) {
	if m := successRe.FindStringSubmatch(out); m != nil && m[1] == id {
		return m[2], nil
	}
	if strings.Contains(out, "Cached credentials not found") || strings.Contains(out, "No cached credentials") {
		return "", ErrNeedLogin
	}
	if m := loginFail.FindStringSubmatch(out); m != nil && !failRe.MatchString(out) {
		return "", loginError(m[1])
	}
	if m := failRe.FindStringSubmatch(out); m != nil {
		switch m[2] {
		case "File Not Found":
			return "", errors.New("ese fondo ya no existe en el Workshop")
		case "Access Denied", "No Subscription", "Failure":
			return "", errors.New("Steam no dejó descargarlo (" + m[2] + "): ¿tu cuenta tiene Wallpaper Engine? Si el fondo es " +
				"privado o solo para amigos, tampoco se puede")
		}
		return "", errors.New("Steam no pudo descargarlo: " + m[2])
	}
	return "", errors.New("SteamCMD no terminó la descarga: " + sys.LastLine(out, "sin respuesta"))
}

// loginError traduce los motivos de fallo del inicio de sesión.
func loginError(reason string) error {
	switch {
	case strings.Contains(reason, "Invalid Password"), strings.Contains(reason, "Illegal password"):
		return errors.New("contraseña incorrecta")
	case strings.Contains(reason, "Rate Limit"):
		return errors.New("demasiados intentos: Steam pide esperar un rato (unos 30 minutos) antes de volver a probar")
	case strings.Contains(reason, "Invalid Login Auth Code"), strings.Contains(reason, "Two-factor code mismatch"),
		strings.Contains(reason, "Account Logon Denied"):
		return errors.New("código de Steam Guard incorrecto")
	case strings.Contains(reason, "Expired"):
		return errors.New("el código de Steam Guard caducó: pide uno nuevo")
	case strings.Contains(reason, "No cached credentials"):
		return ErrNeedLogin
	}
	return errors.New("Steam no dejó iniciar sesión: " + reason)
}
