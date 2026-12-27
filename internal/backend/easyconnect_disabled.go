//go:build !easyconnect

package backend

// EasyConnectEnabled reports whether the legacy EasyConnect backend is linked
// into this build (disabled by default; rebuild with -tags easyconnect to enable).
const EasyConnectEnabled = false
