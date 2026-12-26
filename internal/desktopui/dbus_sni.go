package desktopui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	dbusTypeMethodCall   byte = 1
	dbusTypeMethodReturn byte = 2
	dbusTypeError        byte = 3
	dbusTypeSignal       byte = 4

	dbusFlagNoReplyExpected byte = 0x01

	dbusFieldPath        byte  = 1
	dbusFieldInterface   byte  = 2
	dbusFieldMember      byte  = 3
	dbusFieldErrorName   byte  = 4
	dbusFieldReplySerial uint8 = 5
	dbusFieldDestination byte  = 6
	dbusFieldSender      byte  = 7
	dbusFieldSignature   byte  = 8

	sniObjectPath  = "/StatusNotifierItem"
	menuObjectPath = "/MenuBar"
	sniInterface   = "org.kde.StatusNotifierItem"
	menuInterface  = "com.canonical.dbusmenu"
)

// SNICallbacks connects a StatusNotifierItem session to the Desktop Control Panel.
type SNICallbacks struct {
	OnOpenPanel  func()
	OnConnect    func(BackendID)
	OnDisconnect func()
	OnQuit       func()
}

// ParseDBusSessionAddress extracts the Unix domain socket path (or abstract name)
// from `$DBUS_SESSION_BUS_ADDRESS`.
func ParseDBusSessionAddress(addr string) (network, socketAddr string, err error) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return "", "", errors.New("DBUS_SESSION_BUS_ADDRESS is empty")
	}
	// Multiple entries may be separated by ';'; pick the first unix: entry.
	for _, entry := range strings.Split(trimmed, ";") {
		entry = strings.TrimSpace(entry)
		if !strings.HasPrefix(entry, "unix:") {
			continue
		}
		params := strings.TrimPrefix(entry, "unix:")
		for _, kv := range strings.Split(params, ",") {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				continue
			}
			unescaped, uErr := url.QueryUnescape(v)
			if uErr == nil {
				v = unescaped
			}
			switch strings.TrimSpace(k) {
			case "path":
				if v != "" {
					return "unix", v, nil
				}
			case "abstract":
				if v != "" {
					return "unix", "@" + v, nil
				}
			}
		}
	}
	return "", "", fmt.Errorf("no unix transport found in DBUS_SESSION_BUS_ADDRESS %q", addr)
}

// SNIClient implements a pure-Go CGO_ENABLED=0 FreeDesktop/KDE StatusNotifierItem
// and com.canonical.dbusmenu responder over a D-Bus Unix stream connection.
type SNIClient struct {
	conn      net.Conn
	writeMu   sync.Mutex
	serial    atomic.Uint32
	callbacks SNICallbacks

	stateMu  sync.Mutex
	snap     PanelSnapshot
	menuRev  uint32
	uniqueID string
	busName  string
}

// StartSNIOverConn performs D-Bus SASL EXTERNAL authentication, `Hello()`,
// and `org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem`, then serves
// SNI properties, pixmap icons, and menu clicks until ctx ends or the bus closes.
func StartSNIOverConn(ctx context.Context, conn net.Conn, initial PanelSnapshot, cb SNICallbacks) (*SNIClient, error) {
	reader := bufio.NewReaderSize(conn, 32*1024)
	if err := dbusSASLHandshake(conn, reader, os.Getuid()); err != nil {
		_ = conn.Close()
		return nil, err
	}

	c := &SNIClient{
		conn:      conn,
		callbacks: cb,
		snap:      initial.Clone(),
		menuRev:   1,
	}

	// 1. org.freedesktop.DBus.Hello()
	helloSerial, err := c.sendCall("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "Hello", "", nil)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	helloReply, err := c.waitForReply(reader, helloSerial)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("D-Bus Hello failed: %w", err)
	}
	uniqueName, err := readSingleDBusString(helloReply.body)
	if err != nil || uniqueName == "" {
		_ = conn.Close()
		return nil, errors.New("invalid D-Bus Hello unique name")
	}
	c.uniqueID = uniqueName
	c.busName = uniqueName

	// 2. Best-effort RequestName("org.kde.StatusNotifierItem-<pid>-1")
	wellKnown := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	var reqBody dbusWriter
	reqBody.writeString(wellKnown)
	reqBody.writeUint32(0)
	if reqSerial, sErr := c.sendCall("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "RequestName", "su", reqBody.bytes()); sErr == nil {
		if rep, rErr := c.waitForReply(reader, reqSerial); rErr == nil && rep.msgType == dbusTypeMethodReturn && len(rep.body) >= 4 {
			if binary.LittleEndian.Uint32(rep.body[:4]) == 1 {
				c.busName = wellKnown
			}
		}
	}

	// 3. Register with org.kde.StatusNotifierWatcher
	var regBody dbusWriter
	regBody.writeString(c.busName)
	regSerial, err := c.sendCall(
		"org.kde.StatusNotifierWatcher",
		"/StatusNotifierWatcher",
		"org.kde.StatusNotifierWatcher",
		"RegisterStatusNotifierItem",
		"s",
		regBody.bytes(),
	)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if _, err := c.waitForReply(reader, regSerial); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("StatusNotifierWatcher unavailable: %w", err)
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	go c.serveLoop(reader)
	return c, nil
}

// UpdateSnapshot updates the icon pixmap, tooltip, and menu state and emits SNI signals.
func (c *SNIClient) UpdateSnapshot(snap PanelSnapshot) {
	c.stateMu.Lock()
	c.snap = snap.Clone()
	c.menuRev++
	rev := c.menuRev
	c.stateMu.Unlock()

	_ = c.sendSignal(sniObjectPath, sniInterface, "NewIcon", "", nil)
	_ = c.sendSignal(sniObjectPath, sniInterface, "NewToolTip", "", nil)

	var statusBody dbusWriter
	statusBody.writeString("Active")
	_ = c.sendSignal(sniObjectPath, sniInterface, "NewStatus", "s", statusBody.bytes())

	var menuBody dbusWriter
	menuBody.writeUint32(rev)
	menuBody.writeInt32(0)
	_ = c.sendSignal(menuObjectPath, menuInterface, "LayoutUpdated", "ui", menuBody.bytes())
}

// Close closes the underlying D-Bus socket.
func (c *SNIClient) Close() error {
	return c.conn.Close()
}

func dbusSASLHandshake(conn io.Writer, lineReader *bufio.Reader, uid int) error {
	uidHex := hex.EncodeToString([]byte(strconv.Itoa(uid)))
	if _, err := fmt.Fprintf(conn, "\x00AUTH EXTERNAL %s\r\n", uidHex); err != nil {
		return err
	}
	resp, err := lineReader.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(resp, "OK ") {
		return fmt.Errorf("D-Bus SASL auth rejected: %s", strings.TrimSpace(resp))
	}
	_, err = io.WriteString(conn, "BEGIN\r\n")
	return err
}

type dbusMessage struct {
	msgType     byte
	flags       byte
	serial      uint32
	path        string
	iface       string
	member      string
	errorName   string
	replySerial uint32
	destination string
	sender      string
	signature   string
	body        []byte
}

func (c *SNIClient) nextSerial() uint32 {
	for {
		s := c.serial.Add(1)
		if s != 0 {
			return s
		}
	}
}

func (c *SNIClient) sendCall(dest, path, iface, member, sig string, body []byte) (uint32, error) {
	serial := c.nextSerial()
	msg := encodeDBusMessage(dbusMessage{
		msgType:     dbusTypeMethodCall,
		serial:      serial,
		destination: dest,
		path:        path,
		iface:       iface,
		member:      member,
		signature:   sig,
		body:        body,
	})
	if err := c.writeRaw(msg); err != nil {
		return 0, err
	}
	return serial, nil
}

func (c *SNIClient) sendReturn(replyTo uint32, dest, sig string, body []byte) error {
	msg := encodeDBusMessage(dbusMessage{
		msgType:     dbusTypeMethodReturn,
		flags:       dbusFlagNoReplyExpected,
		serial:      c.nextSerial(),
		replySerial: replyTo,
		destination: dest,
		signature:   sig,
		body:        body,
	})
	return c.writeRaw(msg)
}

func (c *SNIClient) sendError(replyTo uint32, dest, errName, errText string) error {
	var b dbusWriter
	b.writeString(errText)
	msg := encodeDBusMessage(dbusMessage{
		msgType:     dbusTypeError,
		flags:       dbusFlagNoReplyExpected,
		serial:      c.nextSerial(),
		replySerial: replyTo,
		destination: dest,
		errorName:   errName,
		signature:   "s",
		body:        b.bytes(),
	})
	return c.writeRaw(msg)
}

func (c *SNIClient) sendSignal(path, iface, member, sig string, body []byte) error {
	msg := encodeDBusMessage(dbusMessage{
		msgType:   dbusTypeSignal,
		flags:     dbusFlagNoReplyExpected,
		serial:    c.nextSerial(),
		path:      path,
		iface:     iface,
		member:    member,
		signature: sig,
		body:      body,
	})
	return c.writeRaw(msg)
}

func (c *SNIClient) writeRaw(raw []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := c.conn.Write(raw)
	return err
}

func (c *SNIClient) waitForReply(r io.Reader, targetSerial uint32) (dbusMessage, error) {
	for {
		msg, err := readDBusMessage(r)
		if err != nil {
			return dbusMessage{}, err
		}
		if msg.msgType == dbusTypeMethodCall {
			c.handleMethodCall(msg)
			continue
		}
		if msg.replySerial != targetSerial {
			continue
		}
		if msg.msgType == dbusTypeError {
			errDetail, _ := readSingleDBusString(msg.body)
			return msg, fmt.Errorf("%s: %s", msg.errorName, errDetail)
		}
		return msg, nil
	}
}

func (c *SNIClient) serveLoop(r io.Reader) {
	for {
		msg, err := readDBusMessage(r)
		if err != nil {
			return
		}
		if msg.msgType == dbusTypeMethodCall {
			c.handleMethodCall(msg)
		}
	}
}

func (c *SNIClient) handleMethodCall(msg dbusMessage) {
	switch msg.path {
	case sniObjectPath:
		c.handleSNICall(msg)
	case menuObjectPath:
		c.handleMenuCall(msg)
	default:
		_ = c.sendError(msg.serial, msg.sender, "org.freedesktop.DBus.Error.UnknownObject", "unknown object path")
	}
}

func (c *SNIClient) handleSNICall(msg dbusMessage) {
	switch msg.iface {
	case "org.freedesktop.DBus.Introspectable":
		if msg.member == "Introspect" {
			var b dbusWriter
			b.writeString(sniIntrospectXML)
			_ = c.sendReturn(msg.serial, msg.sender, "s", b.bytes())
			return
		}
	case "org.freedesktop.DBus.Properties":
		switch msg.member {
		case "Get":
			_, prop, err := readTwoDBusStrings(msg.body)
			if err != nil {
				_ = c.sendError(msg.serial, msg.sender, "org.freedesktop.DBus.Error.InvalidArgs", err.Error())
				return
			}
			var b dbusWriter
			if !c.writeSNIPropertyVariant(&b, prop) {
				_ = c.sendError(msg.serial, msg.sender, "org.freedesktop.DBus.Error.UnknownProperty", prop)
				return
			}
			_ = c.sendReturn(msg.serial, msg.sender, "v", b.bytes())
			return
		case "GetAll":
			var b dbusWriter
			c.writeAllSNIProperties(&b)
			_ = c.sendReturn(msg.serial, msg.sender, "a{sv}", b.bytes())
			return
		}
	case sniInterface, "":
		switch msg.member {
		case "Activate", "SecondaryActivate":
			if c.callbacks.OnOpenPanel != nil {
				go c.callbacks.OnOpenPanel()
			}
			_ = c.sendReturn(msg.serial, msg.sender, "", nil)
			return
		case "ContextMenu", "Scroll":
			_ = c.sendReturn(msg.serial, msg.sender, "", nil)
			return
		}
	}
	_ = c.sendError(msg.serial, msg.sender, "org.freedesktop.DBus.Error.UnknownMethod", msg.member)
}

func (c *SNIClient) snapshotSummary() (PanelSnapshot, string) {
	c.stateMu.Lock()
	snap := c.snap.Clone()
	c.stateMu.Unlock()

	switch snap.Scenario {
	case ScenarioConnected:
		return snap, fmt.Sprintf("%s · Connected (%s)", snap.Backend.Title(), snap.SOCKSListen)
	case ScenarioConnecting, ScenarioReconnecting:
		return snap, fmt.Sprintf("%s · Connecting…", snap.Backend.Title())
	case ScenarioWaitingMFA:
		return snap, "Waiting for verification code"
	case ScenarioWaitingOAuth:
		return snap, "Waiting for NJU OAuth sign-in"
	case ScenarioCredentialRejected:
		return snap, "Authentication failed"
	case ScenarioTransportFailed:
		return snap, "Disconnected unexpectedly"
	default:
		return snap, "Disconnected"
	}
}

func (c *SNIClient) writeSNIPropertyVariant(w *dbusWriter, prop string) bool {
	snap, summary := c.snapshotSummary()
	switch prop {
	case "Category":
		w.writeVariantString("SystemServices")
	case "Id":
		w.writeVariantString("nju-connect")
	case "Title":
		w.writeVariantString("nju-connect")
	case "Status":
		w.writeVariantString("Active")
	case "IconName":
		w.writeVariantString("")
	case "ItemIsMenu":
		w.writeVariantBool(false)
	case "Menu":
		w.writeVariantObjectPath(menuObjectPath)
	case "IconPixmap":
		w.writeSignature("a(iiay)")
		writeIconPixmapArray(w, snap.IconState)
	case "ToolTip":
		w.writeSignature("(sa(iiay)ss)")
		w.align(8)
		w.writeString("")
		// Empty pixmap array (still pads to 8 after length=0 per D-Bus spec!)
		w.writeArray(8, func(_ *dbusWriter) {})
		w.writeString("nju-connect")
		w.writeString(summary)
	default:
		return false
	}
	return true
}

func (c *SNIClient) writeAllSNIProperties(w *dbusWriter) {
	props := []string{
		"Category", "Id", "Title", "Status",
		"IconName", "ItemIsMenu", "Menu", "IconPixmap", "ToolTip",
	}
	w.writeArray(8, func(aw *dbusWriter) {
		for _, name := range props {
			aw.align(8)
			aw.writeString(name)
			_ = c.writeSNIPropertyVariant(aw, name)
		}
	})
}

func writeIconPixmapArray(w *dbusWriter, state IconState) {
	const size = 32
	argb := RenderTrayIconARGBNetworkOrder(state, size)
	w.writeArray(8, func(aw *dbusWriter) {
		aw.align(8)
		aw.writeInt32(size)
		aw.writeInt32(size)
		aw.writeByteArray(argb)
	})
}

func (c *SNIClient) handleMenuCall(msg dbusMessage) {
	switch msg.iface {
	case "org.freedesktop.DBus.Properties":
		switch msg.member {
		case "Get":
			_, prop, _ := readTwoDBusStrings(msg.body)
			var b dbusWriter
			switch prop {
			case "Version":
				b.writeVariantUint32(3)
			case "Status":
				b.writeVariantString("normal")
			default:
				_ = c.sendError(msg.serial, msg.sender, "org.freedesktop.DBus.Error.UnknownProperty", prop)
				return
			}
			_ = c.sendReturn(msg.serial, msg.sender, "v", b.bytes())
			return
		case "GetAll":
			var b dbusWriter
			b.writeArray(8, func(aw *dbusWriter) {
				aw.align(8)
				aw.writeString("Version")
				aw.writeVariantUint32(3)
				aw.align(8)
				aw.writeString("Status")
				aw.writeVariantString("normal")
			})
			_ = c.sendReturn(msg.serial, msg.sender, "a{sv}", b.bytes())
			return
		}
	case menuInterface, "":
		switch msg.member {
		case "GetLayout":
			var b dbusWriter
			c.writeMenuLayout(&b)
			_ = c.sendReturn(msg.serial, msg.sender, "u(ia{sv}av)", b.bytes())
			return
		case "AboutToShow":
			var b dbusWriter
			b.writeBool(false)
			_ = c.sendReturn(msg.serial, msg.sender, "b", b.bytes())
			return
		case "Event":
			if id, eventType, ok := parseMenuEvent(msg.body); ok && eventType == "clicked" {
				c.dispatchMenuClick(id)
			}
			_ = c.sendReturn(msg.serial, msg.sender, "", nil)
			return
		}
	}
	_ = c.sendError(msg.serial, msg.sender, "org.freedesktop.DBus.Error.UnknownMethod", msg.member)
}

func (c *SNIClient) writeMenuLayout(w *dbusWriter) {
	c.stateMu.Lock()
	rev := c.menuRev
	c.stateMu.Unlock()
	snap, summary := c.snapshotSummary()

	w.writeUint32(rev)
	// Root item: (i a{sv} av)
	w.align(8)
	w.writeInt32(0)
	w.writeArray(8, func(pw *dbusWriter) {
		pw.align(8)
		pw.writeString("children-display")
		pw.writeVariantString("submenu")
	})

	type itemSpec struct {
		id      int32
		label   string
		enabled bool
		sep     bool
	}
	items := []itemSpec{
		{id: 1, label: "nju-connect · " + summary, enabled: false},
		{id: 2, label: "Open Control Panel", enabled: true},
		{id: 10, sep: true, enabled: true},
		{id: 3, label: "Connect EasyConnect", enabled: true},
		{id: 4, label: "Connect aTrust", enabled: true},
		{id: 5, label: "Disconnect", enabled: snap.ServiceEnabled},
		{id: 11, sep: true, enabled: true},
		{id: 6, label: "Quit", enabled: true},
	}

	w.writeArray(1, func(cw *dbusWriter) {
		for _, it := range items {
			cw.writeSignature("(ia{sv}av)")
			cw.align(8)
			cw.writeInt32(it.id)
			cw.writeArray(8, func(pw *dbusWriter) {
				if it.sep {
					pw.align(8)
					pw.writeString("type")
					pw.writeVariantString("separator")
				} else {
					pw.align(8)
					pw.writeString("label")
					pw.writeVariantString(it.label)
					pw.align(8)
					pw.writeString("enabled")
					pw.writeVariantBool(it.enabled)
				}
			})
			cw.writeArray(1, func(_ *dbusWriter) {})
		}
	})
}

func (c *SNIClient) dispatchMenuClick(id int32) {
	switch id {
	case 2:
		if c.callbacks.OnOpenPanel != nil {
			go c.callbacks.OnOpenPanel()
		}
	case 3:
		if c.callbacks.OnConnect != nil {
			go c.callbacks.OnConnect(BackendEasyConnect)
		}
	case 4:
		if c.callbacks.OnConnect != nil {
			go c.callbacks.OnConnect(BackendATrust)
		}
	case 5:
		if c.callbacks.OnDisconnect != nil {
			go c.callbacks.OnDisconnect()
		}
	case 6:
		if c.callbacks.OnQuit != nil {
			go c.callbacks.OnQuit()
		}
	}
}

func parseMenuEvent(body []byte) (int32, string, bool) {
	if len(body) < 8 {
		return 0, "", false
	}
	id := int32(binary.LittleEndian.Uint32(body[:4]))
	sLen := int(binary.LittleEndian.Uint32(body[4:8]))
	if sLen < 0 || 8+sLen > len(body) {
		return 0, "", false
	}
	return id, string(body[8 : 8+sLen]), true
}

// --- Low-level D-Bus wire encoder & decoder ---

type dbusWriter struct {
	buf []byte
}

func (w *dbusWriter) bytes() []byte { return w.buf }

func (w *dbusWriter) align(n int) {
	if n <= 1 {
		return
	}
	rem := len(w.buf) % n
	if rem != 0 {
		pad := n - rem
		for i := 0; i < pad; i++ {
			w.buf = append(w.buf, 0)
		}
	}
}

func (w *dbusWriter) writeByte(b byte) {
	w.buf = append(w.buf, b)
}

func (w *dbusWriter) writeUint32(v uint32) {
	w.align(4)
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], v)
	w.buf = append(w.buf, tmp[:]...)
}

func (w *dbusWriter) writeInt32(v int32) {
	w.writeUint32(uint32(v))
}

func (w *dbusWriter) writeBool(v bool) {
	if v {
		w.writeUint32(1)
	} else {
		w.writeUint32(0)
	}
}

func (w *dbusWriter) writeString(s string) {
	w.writeUint32(uint32(len(s)))
	w.buf = append(w.buf, s...)
	w.buf = append(w.buf, 0)
}

func (w *dbusWriter) writeSignature(sig string) {
	w.buf = append(w.buf, byte(len(sig)))
	w.buf = append(w.buf, sig...)
	w.buf = append(w.buf, 0)
}

func (w *dbusWriter) writeByteArray(data []byte) {
	w.writeUint32(uint32(len(data)))
	w.buf = append(w.buf, data...)
}

func (w *dbusWriter) writeArray(elemAlign int, fn func(aw *dbusWriter)) {
	w.align(4)
	lenPos := len(w.buf)
	w.buf = append(w.buf, 0, 0, 0, 0)
	w.align(elemAlign)
	start := len(w.buf)
	fn(w)
	arrLen := uint32(len(w.buf) - start)
	binary.LittleEndian.PutUint32(w.buf[lenPos:lenPos+4], arrLen)
}

func (w *dbusWriter) writeVariantString(s string) {
	w.writeSignature("s")
	w.writeString(s)
}

func (w *dbusWriter) writeVariantObjectPath(p string) {
	w.writeSignature("o")
	w.writeString(p)
}

func (w *dbusWriter) writeVariantUint32(v uint32) {
	w.writeSignature("u")
	w.writeUint32(v)
}

func (w *dbusWriter) writeVariantBool(v bool) {
	w.writeSignature("b")
	w.writeBool(v)
}

func encodeDBusMessage(m dbusMessage) []byte {
	var hdr dbusWriter
	hdr.writeByte('l')
	hdr.writeByte(m.msgType)
	hdr.writeByte(m.flags)
	hdr.writeByte(1) // protocol version 1
	hdr.writeUint32(uint32(len(m.body)))
	hdr.writeUint32(m.serial)

	hdr.writeArray(8, func(fw *dbusWriter) {
		if m.path != "" {
			fw.align(8)
			fw.writeByte(dbusFieldPath)
			fw.writeVariantObjectPath(m.path)
		}
		if m.iface != "" {
			fw.align(8)
			fw.writeByte(dbusFieldInterface)
			fw.writeVariantString(m.iface)
		}
		if m.member != "" {
			fw.align(8)
			fw.writeByte(dbusFieldMember)
			fw.writeVariantString(m.member)
		}
		if m.errorName != "" {
			fw.align(8)
			fw.writeByte(dbusFieldErrorName)
			fw.writeVariantString(m.errorName)
		}
		if m.replySerial != 0 {
			fw.align(8)
			fw.writeByte(dbusFieldReplySerial)
			fw.writeVariantUint32(m.replySerial)
		}
		if m.destination != "" {
			fw.align(8)
			fw.writeByte(dbusFieldDestination)
			fw.writeVariantString(m.destination)
		}
		if m.signature != "" {
			fw.align(8)
			fw.writeByte(dbusFieldSignature)
			fw.writeSignature("g")
			fw.writeSignature(m.signature)
		}
	})

	hdr.align(8)
	hdr.buf = append(hdr.buf, m.body...)
	return hdr.buf
}

func readDBusMessage(r io.Reader) (dbusMessage, error) {
	var fixed [16]byte
	if _, err := io.ReadFull(r, fixed[:]); err != nil {
		return dbusMessage{}, err
	}
	var bo binary.ByteOrder = binary.LittleEndian
	switch fixed[0] {
	case 'l':
		bo = binary.LittleEndian
	case 'B':
		bo = binary.BigEndian
	default:
		return dbusMessage{}, fmt.Errorf("invalid D-Bus endian flag %q", fixed[0])
	}

	bodyLen := bo.Uint32(fixed[4:8])
	serial := bo.Uint32(fixed[8:12])
	fieldsLen := bo.Uint32(fixed[12:16])
	if fieldsLen > 1<<20 || bodyLen > 8<<20 {
		return dbusMessage{}, errors.New("D-Bus message exceeds size limit")
	}

	paddedFields := int(fieldsLen)
	if rem := (16 + paddedFields) % 8; rem != 0 {
		paddedFields += 8 - rem
	}
	rest := make([]byte, paddedFields+int(bodyLen))
	if _, err := io.ReadFull(r, rest); err != nil {
		return dbusMessage{}, err
	}

	msg := dbusMessage{
		msgType: fixed[1],
		flags:   fixed[2],
		serial:  serial,
		body:    rest[paddedFields:],
	}
	parseDBusHeaderFields(&msg, rest[:fieldsLen], bo)
	return msg, nil
}

func parseDBusHeaderFields(msg *dbusMessage, buf []byte, bo binary.ByteOrder) {
	pos := 0
	alignPos := func(n int) {
		if rem := pos % n; rem != 0 {
			pos += n - rem
		}
	}
	for pos < len(buf) {
		alignPos(8)
		if pos+2 >= len(buf) {
			return
		}
		code := buf[pos]
		pos++
		sigLen := int(buf[pos])
		pos++
		if pos+sigLen+1 > len(buf) {
			return
		}
		sig := string(buf[pos : pos+sigLen])
		pos += sigLen + 1 // skip NUL

		switch sig {
		case "s", "o":
			alignPos(4)
			if pos+4 > len(buf) {
				return
			}
			sLen := int(bo.Uint32(buf[pos : pos+4]))
			pos += 4
			if sLen < 0 || pos+sLen+1 > len(buf) {
				return
			}
			val := string(buf[pos : pos+sLen])
			pos += sLen + 1
			switch code {
			case dbusFieldPath:
				msg.path = val
			case dbusFieldInterface:
				msg.iface = val
			case dbusFieldMember:
				msg.member = val
			case dbusFieldErrorName:
				msg.errorName = val
			case dbusFieldDestination:
				msg.destination = val
			case dbusFieldSender:
				msg.sender = val
			}
		case "u":
			alignPos(4)
			if pos+4 > len(buf) {
				return
			}
			val := bo.Uint32(buf[pos : pos+4])
			pos += 4
			if code == dbusFieldReplySerial {
				msg.replySerial = val
			}
		case "g":
			if pos >= len(buf) {
				return
			}
			gLen := int(buf[pos])
			pos++
			if pos+gLen+1 > len(buf) {
				return
			}
			val := string(buf[pos : pos+gLen])
			pos += gLen + 1
			if code == dbusFieldSignature {
				msg.signature = val
			}
		default:
			return
		}
	}
}

func readSingleDBusString(body []byte) (string, error) {
	if len(body) < 4 {
		return "", errors.New("short D-Bus string")
	}
	n := int(binary.LittleEndian.Uint32(body[:4]))
	if n < 0 || 4+n > len(body) {
		return "", errors.New("truncated D-Bus string")
	}
	return string(body[4 : 4+n]), nil
}

func readTwoDBusStrings(body []byte) (string, string, error) {
	s1, err := readSingleDBusString(body)
	if err != nil {
		return "", "", err
	}
	pos := 4 + len(s1) + 1
	if rem := pos % 4; rem != 0 {
		pos += 4 - rem
	}
	if pos > len(body) {
		return "", "", errors.New("missing second D-Bus string")
	}
	s2, err := readSingleDBusString(body[pos:])
	if err != nil {
		return "", "", err
	}
	return s1, s2, nil
}

const sniIntrospectXML = `<!DOCTYPE node PUBLIC "-//freedesktop//DTD D-BUS Object Introspection 1.0//EN"
"http://www.freedesktop.org/standards/dbus/1.0/introspect.dtd">
<node>
  <interface name="org.kde.StatusNotifierItem">
    <method name="Activate"><arg name="x" type="i" direction="in"/><arg name="y" type="i" direction="in"/></method>
    <method name="SecondaryActivate"><arg name="x" type="i" direction="in"/><arg name="y" type="i" direction="in"/></method>
    <property name="Category" type="s" access="read"/>
    <property name="Id" type="s" access="read"/>
    <property name="Title" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="Menu" type="o" access="read"/>
    <property name="ItemIsMenu" type="b" access="read"/>
    <property name="IconPixmap" type="a(iiay)" access="read"/>
    <signal name="NewIcon"/>
    <signal name="NewToolTip"/>
    <signal name="NewStatus"><arg name="status" type="s"/></signal>
  </interface>
</node>`

var _ = bytes.Compare
