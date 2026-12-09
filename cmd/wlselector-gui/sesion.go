// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/LostXXI/wlselector/internal/qml"
)

// session es el selector rápido de una sola instancia: si ya hay uno abierto, se le pide que se cierre y este proceso
// termina sin arrancar siquiera Qt. Así, pulsar Meta+Alt+W muchas veces lo abre y lo cierra en vez de amontonar ventanas.
type session struct {
	l    net.Listener
	post func(func()) // qml.Post (otra cosa en las pruebas)
	// Se ejecutan en el hilo principal. onPress: acaba de llegar una pulsación, la ventana ya puede empezar a irse. Después, una
	// de las otras dos: onToggle (se cierra) u onStay (llegó otra enseguida: se queda).
	onPress, onToggle, onStay func()
}

func hudSocket() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, fmt.Sprintf("wlselector-hud-%d.sock", os.Getuid()))
}

// takeTurn coge el candado con el que las pulsaciones muy seguidas deciden de una en una (si no, dos procesos que arrancan a
// la vez podían no verse). Devuelve la función que lo suelta.
func takeTurn() func() {
	f, err := os.OpenFile(hudSocket()+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { f.Close() }
}

// openSession devuelve nil si había un selector abierto (y le pide que se cierre).
func openSession() *session {
	path := hudSocket()
	defer takeTurn()()
	if c, err := net.DialTimeout("unix", path, 200*time.Millisecond); err == nil {
		c.Close()
		return nil
	}
	os.Remove(path) // resto de un selector que no pudo limpiar
	l, err := net.Listen("unix", path)
	if err != nil {
		return &session{post: qml.Post} // sin instancia única, pero se abre
	}
	s := &session{l: l, post: qml.Post}
	go s.serve()
	return s
}

// serve cuenta las pulsaciones. Las que llegan muy juntas se cuentan todas antes de decidir (se espera 80 ms por si llega
// otra): un número impar cierra y uno par deja el selector como está.
func (s *session) serve() {
	presses := make(chan struct{})
	go func() {
		defer close(presses)
		for {
			c, err := s.l.Accept()
			if err != nil {
				return
			}
			c.Close()
			presses <- struct{}{}
		}
	}()
	for range presses {
		s.run(func() func() { return s.onPress })
		if s.settle(presses) {
			s.run(func() func() { return s.onToggle })
		} else {
			s.run(func() func() { return s.onStay })
		}
	}
}

// run ejecuta uno de los avisos, si ya está puesto (se ponen desde el hilo principal).
func (s *session) run(f func() func()) {
	s.post(func() {
		if f := f(); f != nil {
			f()
		}
	})
}

// settle decide tras la primera pulsación de un grupo. Si toca cerrar, deja de atender el atajo en ese mismo momento.
func (s *session) settle(presses <-chan struct{}) (closing bool) {
	n := 1
	count := func(quiet time.Duration) {
		for {
			select {
			case _, ok := <-presses:
				if !ok {
					return // el selector ya se está cerrando (Esc)
				}
				n++
			case <-time.After(quiet):
				return
			}
		}
	}
	count(80 * time.Millisecond)
	// Con el candado nadie más puede estar llamando: se cuentan las últimas y la siguiente pulsación ya abre otro.
	defer takeTurn()()
	count(5 * time.Millisecond)
	if n%2 == 1 {
		s.close()
		return true
	}
	return false
}

// close deja de atender el atajo: mientras el selector se cierra (animación de 0,15 s), la siguiente pulsación abre otro.
func (s *session) close() {
	if s.l != nil {
		s.l.Close() // también borra su socket
	}
}
