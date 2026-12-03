package runtime

import (
	"context"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

// In an SSH-launched Runner do not invoke go-keyring on a locked or missing
// item: its Unlock method can prompt for desktop interaction indefinitely.
// This check uses the same local session bus and collection selection as the
// existing keyring reader, never unlocks anything, and fails closed. The
// library still handles reads/writes; the item could re-lock after this check.
func antigravityUnlockedKeyringReady() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := dbus.Connect(os.Getenv("DBUS_SESSION_BUS_ADDRESS"), dbus.WithContext(ctx))
	if err != nil {
		return false
	}
	defer conn.Close()
	return antigravityKeyringMetadataReady(func(path dbus.ObjectPath, method string, args []any, dest ...any) error {
		return conn.Object("org.freedesktop.secrets", path).CallWithContext(ctx, method, 0, args...).Store(dest...)
	})
}

func antigravityKeyringMetadataReady(call func(dbus.ObjectPath, string, []any, ...any) error) bool {
	const service = dbus.ObjectPath("/org/freedesktop/secrets")
	const login = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")
	const defaultCollection = dbus.ObjectPath("/org/freedesktop/secrets/aliases/default")
	const get = "org.freedesktop.DBus.Properties.Get"

	var collections dbus.Variant
	if err := call(service, get, []any{"org.freedesktop.Secret.Service", "Collections"}, &collections); err != nil {
		return false
	}
	paths, ok := collections.Value().([]dbus.ObjectPath)
	if !ok {
		return false
	}
	collection := defaultCollection
	for _, path := range paths {
		if path == login {
			collection = login
			break
		}
	}
	unlocked := func(path dbus.ObjectPath, iface string) bool {
		var value dbus.Variant
		if err := call(path, get, []any{iface, "Locked"}, &value); err != nil {
			return false
		}
		locked, ok := value.Value().(bool)
		return ok && !locked
	}
	if !unlocked(collection, "org.freedesktop.Secret.Collection") {
		return false
	}
	var matches []dbus.ObjectPath
	attrs := map[string]string{"username": "antigravity", "service": "gemini"}
	if err := call(collection, "org.freedesktop.Secret.Collection.SearchItems", []any{attrs}, &matches); err != nil || len(matches) != 1 {
		return false
	}
	return unlocked(matches[0], "org.freedesktop.Secret.Item")
}
