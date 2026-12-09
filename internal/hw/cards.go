// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package hw

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Card es una tarjeta gráfica, tal como la ve el núcleo en /sys/class/drm.
type Card struct {
	Vendor     string `json:"vendor"`     // «Intel», «AMD», «NVIDIA»…
	Name       string `json:"name"`       // «UHD Graphics 620» (de pci.ids; vacío si no está)
	ID         string `json:"id"`         // «8086:5917»
	Driver     string `json:"driver"`     // controlador del núcleo: i915, xe, amdgpu, radeon, nouveau, nvidia…
	Primary    bool   `json:"primary"`    // la que dibuja el escritorio
	Integrated bool   `json:"integrated"` // integrada en el procesador (si no, dedicada)
	Virtual    bool   `json:"virtual"`    // de una máquina virtual
	Old        bool   `json:"old"`        // antigua (OpenGL 2.1 o menos): los vídeos los decodifica el procesador
	Render     string `json:"render"`     // /dev/dri/renderD128 (vacío si no tiene)
	VA         VA     `json:"va"`         // lo que decodifica según VA-API

	vendorID, deviceID uint64
}

// Label es el nombre para mostrar: «Intel UHD Graphics 620».
func (c Card) Label() string {
	if c.Name == "" {
		return c.Vendor + " (" + c.ID + ")"
	}
	return c.Vendor + " " + c.Name
}

var vendorNames = map[uint64]string{0x8086: "Intel", 0x1002: "AMD", 0x10de: "NVIDIA", 0x1af4: "Virtio", 0x1234: "QEMU",
	0x15ad: "VMware", 0x80ee: "VirtualBox", 0x1b36: "QEMU"}

// readCards lee las tarjetas de root (/sys/class/drm). pciIDs es la base de datos de nombres (puede no existir).
func readCards(root, pciIDs string) []Card {
	var out []Card
	dirs, _ := filepath.Glob(filepath.Join(root, "card[0-9]*"))
	slices.Sort(dirs)
	for _, d := range dirs {
		if strings.Contains(filepath.Base(d), "-") { // card0-eDP-1: una salida de la tarjeta, no otra tarjeta
			continue
		}
		dev := filepath.Join(d, "device")
		num := func(name string) uint64 {
			n, _ := strconv.ParseUint(strings.TrimSpace(sys.ReadText(filepath.Join(dev, name))), 0, 64)
			return n
		}
		c := Card{vendorID: num("vendor"), deviceID: num("device")}
		if c.vendorID == 0 {
			continue
		}
		c.ID = hex4(c.vendorID) + ":" + hex4(c.deviceID)
		if l, err := os.Readlink(filepath.Join(dev, "driver")); err == nil {
			c.Driver = filepath.Base(l)
		}
		c.Primary = strings.TrimSpace(sys.ReadText(filepath.Join(dev, "boot_vga"))) == "1"
		if r, _ := filepath.Glob(filepath.Join(dev, "drm", "renderD*")); len(r) > 0 {
			c.Render = "/dev/dri/" + filepath.Base(r[0])
		}
		c.Vendor = vendorNames[c.vendorID]
		vendor, name := pciName(pciIDs, c.vendorID, c.deviceID)
		if c.Vendor == "" {
			if c.Vendor = vendor; c.Vendor == "" {
				c.Vendor = "Gráfica"
			}
		}
		c.Name = name
		c.Old = gpu.IsOld(c.vendorID, c.deviceID)
		c.Virtual = slices.Contains([]uint64{0x1af4, 0x1234, 0x15ad, 0x80ee, 0x1b36}, c.vendorID)
		c.Integrated = integrated(c, num("mem_info_vram_total"))
		if slices.ContainsFunc(out, func(o Card) bool { return o.Render != "" && o.Render == c.Render }) {
			continue
		}
		out = append(out, c)
	}
	// Sin boot_vga (algunas máquinas virtuales, placas ARM), la que dibuja es la primera.
	if len(out) > 0 && !slices.ContainsFunc(out, func(c Card) bool { return c.Primary }) {
		out[0].Primary = true
	}
	return out
}

// integrated distingue las integradas de las dedicadas. Intel: todas integradas salvo las Arc; NVIDIA: dedicadas; AMD: no
// hay un dato directo, así que se mira la memoria propia (las integradas reservan poca de la del sistema, 2 GiB como
// mucho). Es orientativo: WLSelector elige según la que dibuja el escritorio, sea cual sea.
func integrated(c Card, vram uint64) bool {
	d := c.deviceID
	in := func(from, to uint64) bool { return d >= from && d <= to }
	switch c.vendorID {
	case 0x8086:
		return !(in(0x4905, 0x4908) || in(0x5690, 0x56bf) || in(0xe202, 0xe2ff)) // DG1, Arc A, Arc B
	case 0x1002:
		return vram > 0 && vram <= 2<<30
	}
	return false
}

// pciName busca el fabricante y el modelo en pci.ids. Del modelo se queda con lo que va entre corchetes, que es el nombre
// comercial: «WhiskeyLake-U GT2 [UHD Graphics 620]» → «UHD Graphics 620».
func pciName(file string, vendor, device uint64) (string, string) {
	f, err := os.Open(file)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	v, dv := hex4(vendor), "\t"+hex4(device)+"  "
	var vendorName string
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := s.Text()
		if vendorName == "" {
			if name, ok := strings.CutPrefix(line, v+"  "); ok {
				vendorName = name
			}
			continue
		}
		if line != "" && line[0] != '\t' && line[0] != '#' { // empieza otro fabricante
			break
		}
		if name, ok := strings.CutPrefix(line, dv); ok {
			if i, j := strings.IndexByte(name, '['), strings.LastIndexByte(name, ']'); i >= 0 && j > i {
				name = name[i+1 : j]
			}
			return vendorName, name
		}
	}
	return vendorName, ""
}

func hex4(n uint64) string {
	s := strconv.FormatUint(n, 16)
	return strings.Repeat("0", max(4-len(s), 0)) + s
}

// pciIDsFile es la base de datos de nombres de dispositivos PCI (paquete hwdata o pciutils).
func pciIDsFile() string {
	for _, f := range []string{"/usr/share/hwdata/pci.ids", "/usr/share/misc/pci.ids", "/usr/share/pci.ids"} {
		if sys.IsFile(f) {
			return f
		}
	}
	return ""
}
