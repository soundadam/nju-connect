package desktopui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// appWindowSizeArg is the initial outer window size: a compact connected panel
// (~340x304 content) plus typical OS title bar and borders. app.js also tracks
// the rendered panel height so expanding/collapsing sections leaves no blank void.
const appWindowSizeArg = "--window-size=356,344"

// ValidateLoopbackLaunchURL verifies rawURL is strictly an http:// loopback URL.
func ValidateLoopbackLaunchURL(rawURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "http" {
		return "", errors.New("launch URL must use http:// on loopback")
	}
	host, port, err := net.SplitHostPort(parsed.Host)
	if err != nil || port == "" {
		return "", errors.New("launch URL must include loopback host and port")
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("refusing non-loopback launch host %q", host)
	}
	return parsed.String(), nil
}

// OpenAppWindow opens the loopback Control Panel in a compact chromeless desktop
// app window (`--app=<url>`) when a Chromium-based browser (Edge/Chrome/Chromium)
// is present, falling back cleanly to the OS default URL handler.
func OpenAppWindow(launchURL string) error {
	safeURL, err := ValidateLoopbackLaunchURL(launchURL)
	if err != nil {
		return err
	}

	switch runtime.GOOS {
	case "windows":
		return openAppWindowWindows(safeURL)
	case "linux":
		return openAppWindowLinux(safeURL)
	case "darwin":
		return openAppWindowDarwin(safeURL)
	default:
		return fmt.Errorf("unsupported platform %s", runtime.GOOS)
	}
}

func openAppWindowWindows(safeURL string) error {
	for _, bin := range findWindowsAppBrowsers() {
		cmd := exec.Command(bin, "--app="+safeURL, appWindowSizeArg)
		configureChildCommand(cmd)
		if err := cmd.Start(); err == nil {
			go func() { _ = cmd.Wait() }()
			return nil
		}
	}
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", safeURL)
	configureChildCommand(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func findWindowsAppBrowsers() []string {
	var candidates []string
	envRoots := []string{
		os.Getenv("ProgramFiles(x86)"),
		os.Getenv("ProgramFiles"),
		os.Getenv("LocalAppData"),
	}
	relPaths := []string{
		filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join("Chromium", "Application", "chrome.exe"),
	}
	for _, root := range envRoots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		for _, rel := range relPaths {
			full := filepath.Join(root, rel)
			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				candidates = append(candidates, full)
			}
		}
	}
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			candidates = append(candidates, p)
		}
	}
	return candidates
}

func openAppWindowLinux(safeURL string) error {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		// Headless session; skip GUI browser launch without error.
		return nil
	}
	appBrowsers := []string{
		"chromium",
		"chromium-browser",
		"google-chrome",
		"google-chrome-stable",
		"microsoft-edge",
		"microsoft-edge-stable",
		"brave-browser",
	}
	for _, name := range appBrowsers {
		if bin, err := exec.LookPath(name); err == nil {
			cmd := exec.Command(bin, "--app="+safeURL, appWindowSizeArg)
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}
	if bin, err := exec.LookPath("xdg-open"); err == nil {
		cmd := exec.Command(bin, safeURL)
		if err := cmd.Start(); err == nil {
			go func() { _ = cmd.Wait() }()
			return nil
		}
	}
	return nil
}

func openAppWindowDarwin(safeURL string) error {
	macAppBrowsers := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
	}
	for _, bin := range macAppBrowsers {
		if isExecutableFile(bin) {
			cmd := exec.Command(bin, "--app="+safeURL, appWindowSizeArg)
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}
	cmd := exec.Command("open", safeURL)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// OpenExternalHTTPSURL opens a validated https:// URL (such as NJU Unified OAuth)
// in the user's default browser. Non-HTTPS schemes are strictly rejected.
func OpenExternalHTTPSURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" {
		return errors.New("refusing to open non-HTTPS external URL")
	}
	safe := parsed.String()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", safe)
		configureChildCommand(cmd)
	case "darwin":
		cmd = exec.Command("open", safe)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New("no graphical DISPLAY available; copy the OAuth URL manually")
		}
		bin, err := exec.LookPath("xdg-open")
		if err != nil {
			return err
		}
		cmd = exec.Command(bin, safe)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// InstanceRecord stores the active loopback launch URL in an owner-only state file
// so launching a second instance focuses/opens the existing tray instance cleanly.
type InstanceRecord struct {
	PID       int    `json:"pid"`
	BaseURL   string `json:"base_url"`
	LaunchURL string `json:"launch_url"`
}

// StateDir returns the nju-connect configuration directory (`$NJU_CONNECT_CONFIG_DIR`
// or `os.UserConfigDir()/nju-connect`).
func StateDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("NJU_CONNECT_CONFIG_DIR")); override != "" && filepath.IsAbs(override) {
		return override, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "nju-connect"), nil
}

// WriteInstanceRecord atomically writes `desktop-ui.json` with 0600 permissions.
func WriteInstanceRecord(dir string, rec InstanceRecord) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	target := filepath.Join(dir, "desktop-ui.json")
	tmp := fmt.Sprintf("%s.tmp.%d", target, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return target, nil
}

// TryOpenExistingInstance checks whether a live loopback server recorded in
// `desktop-ui.json` responds to `/healthz`, and if so opens its Control Panel.
func TryOpenExistingInstance(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "desktop-ui.json"))
	if err != nil {
		return false
	}
	var rec InstanceRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return false
	}
	launchURL, err := ValidateLoopbackLaunchURL(rec.LaunchURL)
	if err != nil {
		return false
	}
	baseURL, err := ValidateLoopbackLaunchURL(rec.BaseURL)
	if err != nil {
		return false
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(strings.TrimRight(baseURL, "/") + "/healthz")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	_ = OpenAppWindow(launchURL)
	return true
}
