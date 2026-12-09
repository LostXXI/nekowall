// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package media

// Un cliente mínimo del bus de sesión de D-Bus: lo justo para leer los reproductores (MPRIS) y, en las pruebas, hacer
// de uno. Escrito a partir de la especificación (https://dbus.freedesktop.org/doc/dbus-specification.html): mensajes
// en el orden de bytes de la máquina que los manda, autenticación EXTERNAL, tipos básicos, arreglos, diccionarios,
// estructuras y variantes.

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// objectPath y signature son los tipos «o» y «g» (al leer se devuelven como string).
type (
	objectPath string
	signature  string
)

const (
	msgCall   = 1
	msgReturn = 2
	msgError  = 3
	msgSignal = 4

	flagNoReply = 1
)

type message struct {
	typ     byte
	flags   byte
	serial  uint32
	path    string
	iface   string
	member  string
	errName string
	replyTo uint32
	dest    string
	sender  string
	sig     string
	body    []any
}

// conn es una conexión al bus. Un hilo lee todo lo que llega: las respuestas van a quien las espera y las señales (y
// las llamadas, si hacemos de servicio) a una cola sin límite, para que leerlas nunca bloquee una llamada.
type conn struct {
	c      net.Conn
	wmu    sync.Mutex
	serial atomic.Uint32
	name   string // el nombre único que dio el bus (:1.42)

	mu     sync.Mutex
	waits  map[uint32]chan *message
	queue  []*message // señales y llamadas que llegaron
	notify chan struct{}
	done   chan struct{}
	err    error
}

// sessionAddress es la dirección del bus de sesión.
func sessionAddress() string {
	if a := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); a != "" {
		return a
	}
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return "unix:path=" + d + "/bus"
	}
	return ""
}

// dial se conecta al bus de esa dirección («unix:path=…» o «unix:abstract=…»; varias separadas por «;»), se
// autentica y se presenta (Hello).
func dial(address string) (*conn, error) {
	if address == "" {
		return nil, errors.New("no hay bus de sesión de D-Bus")
	}
	var last error = errors.New("dirección de D-Bus sin transporte unix")
	for _, a := range strings.Split(address, ";") {
		rest, ok := strings.CutPrefix(a, "unix:")
		if !ok {
			continue
		}
		kv := map[string]string{}
		for _, p := range strings.Split(rest, ",") {
			if k, v, ok := strings.Cut(p, "="); ok {
				kv[k] = unescapeAddress(v)
			}
		}
		target := kv["path"]
		if target == "" && kv["abstract"] != "" {
			target = "@" + kv["abstract"]
		}
		if target == "" {
			continue
		}
		nc, err := net.DialTimeout("unix", target, 2*time.Second)
		if err != nil {
			last = err
			continue
		}
		c, err := start(nc)
		if err != nil {
			nc.Close()
			last = err
			continue
		}
		return c, nil
	}
	return nil, last
}

func unescapeAddress(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func start(nc net.Conn) (*conn, error) {
	nc.SetDeadline(time.Now().Add(3 * time.Second))
	uid := hex.EncodeToString([]byte(strconv.Itoa(os.Getuid())))
	if _, err := nc.Write([]byte("\x00AUTH EXTERNAL " + uid + "\r\n")); err != nil {
		return nil, err
	}
	// la respuesta se lee de byte en byte: lo que venga después de BEGIN ya son mensajes
	var line []byte
	one := make([]byte, 1)
	for len(line) < 512 {
		if _, err := nc.Read(one); err != nil {
			return nil, err
		}
		line = append(line, one[0])
		if one[0] == '\n' {
			break
		}
	}
	if !strings.HasPrefix(string(line), "OK ") {
		return nil, fmt.Errorf("D-Bus no aceptó la autenticación: %q", strings.TrimSpace(string(line)))
	}
	if _, err := nc.Write([]byte("BEGIN\r\n")); err != nil {
		return nil, err
	}
	nc.SetDeadline(time.Time{})
	c := &conn{c: nc, waits: map[uint32]chan *message{}, notify: make(chan struct{}, 1), done: make(chan struct{})}
	go c.read()
	r, err := c.call("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "Hello", "")
	if err != nil {
		c.close()
		return nil, err
	}
	if len(r.body) > 0 {
		c.name, _ = r.body[0].(string)
	}
	return c, nil
}

func (c *conn) close() {
	c.c.Close()
	<-c.done
}

// read reparte lo que llega hasta que se cierra la conexión.
func (c *conn) read() {
	r := bufio.NewReader(c.c)
	var err error
	for {
		var m *message
		if m, err = readMessage(r); err != nil {
			break
		}
		switch m.typ {
		case msgReturn, msgError:
			c.mu.Lock()
			ch := c.waits[m.replyTo]
			delete(c.waits, m.replyTo)
			c.mu.Unlock()
			if ch != nil {
				ch <- m
			}
		case msgSignal, msgCall:
			c.mu.Lock()
			c.queue = append(c.queue, m)
			c.mu.Unlock()
			select {
			case c.notify <- struct{}{}:
			default:
			}
		}
	}
	c.mu.Lock()
	c.err = err
	for k, ch := range c.waits {
		close(ch)
		delete(c.waits, k)
	}
	c.mu.Unlock()
	close(c.done)
}

// take saca lo que hay en la cola de señales y llamadas.
func (c *conn) take() []*message {
	c.mu.Lock()
	defer c.mu.Unlock()
	q := c.queue
	c.queue = nil
	return q
}

func (c *conn) send(m *message) (uint32, error) {
	m.serial = c.serial.Add(1)
	b, err := m.encode()
	if err != nil {
		return 0, err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err = c.c.Write(b)
	return m.serial, err
}

// call llama a un método y espera la respuesta (2 s como mucho).
func (c *conn) call(dest, path, iface, member, sig string, args ...any) (*message, error) {
	m := &message{typ: msgCall, dest: dest, path: path, iface: iface, member: member, sig: sig, body: args}
	ch := make(chan *message, 1)
	m.serial = c.serial.Add(1)
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return nil, c.err
	}
	c.waits[m.serial] = ch
	c.mu.Unlock()
	b, err := m.encode()
	if err == nil {
		c.wmu.Lock()
		c.c.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, err = c.c.Write(b)
		c.wmu.Unlock()
	}
	if err != nil {
		c.mu.Lock()
		delete(c.waits, m.serial)
		c.mu.Unlock()
		return nil, err
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return nil, errors.New("se cerró la conexión con D-Bus")
		}
		if r.typ == msgError {
			text := r.errName
			if len(r.body) > 0 {
				if s, ok := r.body[0].(string); ok {
					text += ": " + s
				}
			}
			return nil, errors.New(text)
		}
		return r, nil
	case <-time.After(2 * time.Second):
		c.mu.Lock()
		delete(c.waits, m.serial)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s.%s no respondió", iface, member)
	}
}

// ── Mensajes ────────────────────────────────────────────────────────────────

const maxMessage = 32 << 20

func readMessage(r io.Reader) (*message, error) {
	head := make([]byte, 16)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	var order binary.ByteOrder
	switch head[0] {
	case 'l':
		order = binary.LittleEndian
	case 'B':
		order = binary.BigEndian
	default:
		return nil, fmt.Errorf("mensaje de D-Bus con orden de bytes desconocido %q", head[0])
	}
	bodyLen, fieldsLen := order.Uint32(head[4:]), order.Uint32(head[12:])
	if bodyLen > maxMessage || fieldsLen > maxMessage {
		return nil, errors.New("mensaje de D-Bus demasiado grande")
	}
	headerEnd := pad8(16 + int(fieldsLen))
	full := make([]byte, headerEnd+int(bodyLen))
	copy(full, head)
	if _, err := io.ReadFull(r, full[16:]); err != nil {
		return nil, err
	}
	m := &message{typ: head[1], flags: head[2], serial: order.Uint32(head[8:])}
	d := &decoder{b: full, off: 12, order: order}
	fields, err := d.decode("a(yv)")
	if err != nil {
		return nil, err
	}
	list, _ := fields.([]any)
	for _, f := range list {
		st, _ := f.([]any)
		if len(st) != 2 {
			continue
		}
		code, _ := st[0].(byte)
		switch v := st[1].(type) {
		case string:
			switch code {
			case 1:
				m.path = v
			case 2:
				m.iface = v
			case 3:
				m.member = v
			case 4:
				m.errName = v
			case 6:
				m.dest = v
			case 7:
				m.sender = v
			case 8:
				m.sig = v
			}
		case uint32:
			if code == 5 {
				m.replyTo = v
			}
		}
	}
	d.off = headerEnd
	for rest := m.sig; rest != ""; {
		var one string
		if one, rest, err = nextType(rest); err != nil {
			return nil, err
		}
		v, err := d.decode(one)
		if err != nil {
			return nil, err
		}
		m.body = append(m.body, v)
	}
	return m, nil
}

func pad8(n int) int { return (n + 7) &^ 7 }

func (m *message) encode() ([]byte, error) {
	body := &encoder{}
	for rest, i := m.sig, 0; rest != ""; i++ {
		one, r, err := nextType(rest)
		if err != nil {
			return nil, err
		}
		rest = r
		if i >= len(m.body) {
			return nil, errors.New("faltan argumentos para la firma " + m.sig)
		}
		if err := body.encode(one, m.body[i]); err != nil {
			return nil, err
		}
	}
	var fields []any
	add := func(code byte, v any) { fields = append(fields, []any{code, v}) }
	if m.path != "" {
		add(1, objectPath(m.path))
	}
	if m.iface != "" {
		add(2, m.iface)
	}
	if m.member != "" {
		add(3, m.member)
	}
	if m.errName != "" {
		add(4, m.errName)
	}
	if m.replyTo != 0 {
		add(5, m.replyTo)
	}
	if m.dest != "" {
		add(6, m.dest)
	}
	if m.sig != "" {
		add(8, signature(m.sig))
	}
	h := &encoder{}
	h.b = append(h.b, 'l', m.typ, m.flags, 1)
	h.b = binary.LittleEndian.AppendUint32(h.b, uint32(len(body.b)))
	h.b = binary.LittleEndian.AppendUint32(h.b, m.serial)
	if err := h.encode("a(yv)", fields); err != nil {
		return nil, err
	}
	h.align(8)
	return append(h.b, body.b...), nil
}

// nextType separa el primer tipo completo de una firma.
func nextType(sig string) (string, string, error) {
	if sig == "" {
		return "", "", errors.New("firma vacía")
	}
	switch sig[0] {
	case 'a':
		inner, rest, err := nextType(sig[1:])
		return "a" + inner, rest, err
	case '(', '{':
		closer := map[byte]byte{'(': ')', '{': '}'}[sig[0]]
		depth := 0
		for i := 0; i < len(sig); i++ {
			switch sig[i] {
			case '(', '{':
				depth++
			case ')', '}':
				depth--
				if depth == 0 {
					if sig[i] != closer {
						return "", "", errors.New("firma mal cerrada: " + sig)
					}
					return sig[:i+1], sig[i+1:], nil
				}
			}
		}
		return "", "", errors.New("firma sin cerrar: " + sig)
	}
	if !strings.ContainsRune("ybnqiuxtdsoghv", rune(sig[0])) {
		return "", "", fmt.Errorf("tipo de D-Bus desconocido %q", sig[0])
	}
	return sig[:1], sig[1:], nil
}

// splitTypes separa una lista de tipos completos («sv» → s, v).
func splitTypes(sig string) ([]string, error) {
	var out []string
	for sig != "" {
		one, rest, err := nextType(sig)
		if err != nil {
			return nil, err
		}
		out = append(out, one)
		sig = rest
	}
	return out, nil
}

func alignOf(t byte) int {
	switch t {
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 'h', 's', 'o', 'a':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	}
	return 1
}

// ── Escribir ────────────────────────────────────────────────────────────────

type encoder struct{ b []byte }

func (e *encoder) align(n int) {
	for len(e.b)%n != 0 {
		e.b = append(e.b, 0)
	}
}

// sigOf da la firma con que se escribe un valor de Go dentro de una variante.
func sigOf(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return "s", nil
	case objectPath:
		return "o", nil
	case signature:
		return "g", nil
	case bool:
		return "b", nil
	case byte:
		return "y", nil
	case int32:
		return "i", nil
	case uint32:
		return "u", nil
	case int64, int:
		return "x", nil
	case uint64:
		return "t", nil
	case float64:
		return "d", nil
	case []string:
		return "as", nil
	case map[string]any:
		return "a{sv}", nil
	case []any:
		return "av", nil
	default:
		return "", fmt.Errorf("no sé escribir %T en D-Bus", x)
	}
}

func (e *encoder) encode(sig string, v any) error {
	bad := func() error { return fmt.Errorf("valor %T para el tipo %s de D-Bus", v, sig) }
	switch sig[0] {
	case 'y':
		b, ok := v.(byte)
		if !ok {
			return bad()
		}
		e.b = append(e.b, b)
	case 'b':
		b, ok := v.(bool)
		if !ok {
			return bad()
		}
		e.align(4)
		e.b = binary.LittleEndian.AppendUint32(e.b, map[bool]uint32{false: 0, true: 1}[b])
	case 'i', 'u', 'h':
		var n uint32
		switch x := v.(type) {
		case int32:
			n = uint32(x)
		case uint32:
			n = x
		default:
			return bad()
		}
		e.align(4)
		e.b = binary.LittleEndian.AppendUint32(e.b, n)
	case 'x', 't':
		var n uint64
		switch x := v.(type) {
		case int64:
			n = uint64(x)
		case int:
			n = uint64(x)
		case uint64:
			n = x
		default:
			return bad()
		}
		e.align(8)
		e.b = binary.LittleEndian.AppendUint64(e.b, n)
	case 'd':
		f, ok := v.(float64)
		if !ok {
			return bad()
		}
		e.align(8)
		e.b = binary.LittleEndian.AppendUint64(e.b, math.Float64bits(f))
	case 's', 'o':
		var s string
		switch x := v.(type) {
		case string:
			s = x
		case objectPath:
			s = string(x)
		default:
			return bad()
		}
		e.align(4)
		e.b = binary.LittleEndian.AppendUint32(e.b, uint32(len(s)))
		e.b = append(append(e.b, s...), 0)
	case 'g':
		var s string
		switch x := v.(type) {
		case string:
			s = x
		case signature:
			s = string(x)
		default:
			return bad()
		}
		e.b = append(append(append(e.b, byte(len(s))), s...), 0)
	case 'v':
		s, err := sigOf(v)
		if err != nil {
			return err
		}
		e.b = append(append(append(e.b, byte(len(s))), s...), 0)
		return e.encode(s, v)
	case '(':
		fields, ok := v.([]any)
		if !ok {
			return bad()
		}
		types, err := splitTypes(sig[1 : len(sig)-1])
		if err != nil {
			return err
		}
		if len(types) != len(fields) {
			return bad()
		}
		e.align(8)
		for i, t := range types {
			if err := e.encode(t, fields[i]); err != nil {
				return err
			}
		}
	case 'a':
		elem := sig[1:]
		e.align(4)
		at := len(e.b)
		e.b = append(e.b, 0, 0, 0, 0)
		e.align(alignOf(elem[0]))
		begin := len(e.b)
		if elem[0] == '{' {
			kv, err := splitTypes(elem[1 : len(elem)-1])
			if err != nil || len(kv) != 2 {
				return fmt.Errorf("diccionario de D-Bus mal escrito: %s", sig)
			}
			m, ok := v.(map[string]any)
			if !ok {
				return bad()
			}
			for _, k := range slices.Sorted(maps.Keys(m)) {
				e.align(8)
				if err := e.encode(kv[0], k); err != nil {
					return err
				}
				if err := e.encode(kv[1], m[k]); err != nil {
					return err
				}
			}
		} else {
			var items []any
			switch x := v.(type) {
			case []any:
				items = x
			case []string:
				for _, s := range x {
					items = append(items, s)
				}
			case []byte:
				for _, b := range x {
					items = append(items, b)
				}
			default:
				return bad()
			}
			for _, it := range items {
				if err := e.encode(elem, it); err != nil {
					return err
				}
			}
		}
		binary.LittleEndian.PutUint32(e.b[at:], uint32(len(e.b)-begin))
	default:
		return fmt.Errorf("tipo de D-Bus desconocido %q", sig[0])
	}
	return nil
}

// ── Leer ────────────────────────────────────────────────────────────────────

type decoder struct {
	b     []byte
	off   int
	order binary.ByteOrder
	depth int
}

var errShort = errors.New("mensaje de D-Bus cortado")

func (d *decoder) align(n int) error {
	for d.off%n != 0 {
		d.off++
	}
	if d.off > len(d.b) {
		return errShort
	}
	return nil
}

func (d *decoder) take(n int) ([]byte, error) {
	if n < 0 || d.off+n > len(d.b) {
		return nil, errShort
	}
	b := d.b[d.off : d.off+n]
	d.off += n
	return b, nil
}

// decode lee un valor de un tipo completo: números como en Go (byte, int32, uint32, int64, uint64, float64), cadenas,
// rutas y firmas como string, «as» como []string, diccionarios como map[string]any (las claves que no son cadenas,
// en texto), estructuras y demás arreglos como []any, y las variantes como su valor.
func (d *decoder) decode(sig string) (any, error) {
	d.depth++
	defer func() { d.depth-- }()
	if d.depth > 64 {
		return nil, errors.New("mensaje de D-Bus demasiado anidado")
	}
	switch sig[0] {
	case 'y':
		b, err := d.take(1)
		if err != nil {
			return nil, err
		}
		return b[0], nil
	case 'n', 'q':
		if err := d.align(2); err != nil {
			return nil, err
		}
		b, err := d.take(2)
		if err != nil {
			return nil, err
		}
		if sig[0] == 'n' {
			return int32(int16(d.order.Uint16(b))), nil
		}
		return uint32(d.order.Uint16(b)), nil
	case 'b', 'i', 'u', 'h':
		if err := d.align(4); err != nil {
			return nil, err
		}
		b, err := d.take(4)
		if err != nil {
			return nil, err
		}
		n := d.order.Uint32(b)
		switch sig[0] {
		case 'b':
			return n != 0, nil
		case 'i':
			return int32(n), nil
		}
		return n, nil
	case 'x', 't', 'd':
		if err := d.align(8); err != nil {
			return nil, err
		}
		b, err := d.take(8)
		if err != nil {
			return nil, err
		}
		n := d.order.Uint64(b)
		switch sig[0] {
		case 'x':
			return int64(n), nil
		case 'd':
			return math.Float64frombits(n), nil
		}
		return n, nil
	case 's', 'o':
		if err := d.align(4); err != nil {
			return nil, err
		}
		b, err := d.take(4)
		if err != nil {
			return nil, err
		}
		s, err := d.take(int(d.order.Uint32(b)) + 1)
		if err != nil {
			return nil, err
		}
		return string(s[:len(s)-1]), nil
	case 'g':
		b, err := d.take(1)
		if err != nil {
			return nil, err
		}
		s, err := d.take(int(b[0]) + 1)
		if err != nil {
			return nil, err
		}
		return string(s[:len(s)-1]), nil
	case 'v':
		s, err := d.decode("g")
		if err != nil {
			return nil, err
		}
		inner := s.(string)
		one, rest, err := nextType(inner)
		if err != nil || rest != "" {
			return nil, fmt.Errorf("variante de D-Bus con firma %q", inner)
		}
		return d.decode(one)
	case '(':
		types, err := splitTypes(sig[1 : len(sig)-1])
		if err != nil {
			return nil, err
		}
		if err := d.align(8); err != nil {
			return nil, err
		}
		out := make([]any, 0, len(types))
		for _, t := range types {
			v, err := d.decode(t)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case 'a':
		if err := d.align(4); err != nil {
			return nil, err
		}
		b, err := d.take(4)
		if err != nil {
			return nil, err
		}
		n := int(d.order.Uint32(b))
		elem := sig[1:]
		if err := d.align(alignOf(elem[0])); err != nil {
			return nil, err
		}
		end := d.off + n
		if n > maxMessage || end > len(d.b) {
			return nil, errShort
		}
		if elem[0] == '{' {
			kv, err := splitTypes(elem[1 : len(elem)-1])
			if err != nil || len(kv) != 2 {
				return nil, fmt.Errorf("diccionario de D-Bus con firma %q", elem)
			}
			m := map[string]any{}
			for d.off < end {
				if err := d.align(8); err != nil {
					return nil, err
				}
				k, err := d.decode(kv[0])
				if err != nil {
					return nil, err
				}
				v, err := d.decode(kv[1])
				if err != nil {
					return nil, err
				}
				m[fmt.Sprint(k)] = v
			}
			return m, nil
		}
		if elem == "s" || elem == "o" {
			var out []string
			for d.off < end {
				v, err := d.decode(elem)
				if err != nil {
					return nil, err
				}
				out = append(out, v.(string))
			}
			return out, nil
		}
		var out []any
		for d.off < end {
			v, err := d.decode(elem)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	return nil, fmt.Errorf("tipo de D-Bus desconocido %q", sig[0])
}
