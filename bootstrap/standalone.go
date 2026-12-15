package bootstrap

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	laravel "go.laravel.com"

	"app/public"
	"app/services"
)

const DefaultStandalonePort = 8742

// LaunchMode describes how the ottomap binary was invoked.
type LaunchMode struct {
	Standalone bool
	MapFile    string
	Host       string
	Port       int
	PortSet    bool
	NoOpen     bool
}

// ParseLaunchArgs inspects os.Args[1:] to decide whether ottomap should run in
// standalone desktop mode (local server + embedded assets + auto-launch browser)
// or delegate to Laravel's standard CLI/server runner.
func ParseLaunchArgs(args []string, hasDotEnv bool) (LaunchMode, error) {
	hosted := strings.EqualFold(os.Getenv("OTTOMAP_HOSTED"), "true") || os.Getenv("OTTOMAP_HOSTED") == "1"
	prod := strings.EqualFold(os.Getenv("APP_ENV"), "production")
	forceStandalone := strings.EqualFold(os.Getenv("OTTOMAP_STANDALONE"), "true") || os.Getenv("OTTOMAP_STANDALONE") == "1"
	noBrowserEnv := strings.EqualFold(os.Getenv("OTTOMAP_NO_BROWSER"), "true") || os.Getenv("OTTOMAP_NO_BROWSER") == "1"

	if len(args) == 0 {
		if forceStandalone || (!hasDotEnv && !hosted && !prod) {
			return LaunchMode{
				Standalone: true,
				Host:       "127.0.0.1",
				Port:       DefaultStandalonePort,
				NoOpen:     noBrowserEnv,
			}, nil
		}
		return LaunchMode{}, nil
	}

	// If the first argument looks like a standalone flag or a .ottomap file path,
	// parse standalone launcher flags. Otherwise delegate to Laravel's CLI router.
	first := args[0]
	isLauncherFlag := first == "--port" || strings.HasPrefix(first, "--port=") ||
		first == "--host" || strings.HasPrefix(first, "--host=") ||
		first == "--no-open" || strings.HasPrefix(first, "--no-open=") ||
		first == "-port" || strings.HasPrefix(first, "-port=") ||
		first == "-no-open"
	isMapArg := looksLikeMapPath(first)

	if !isLauncherFlag && !isMapArg {
		return LaunchMode{}, nil
	}

	fs := flag.NewFlagSet("ottomap", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	host := fs.String("host", "127.0.0.1", "Host interface to bind")
	port := fs.Int("port", DefaultStandalonePort, "TCP port to bind (falls back to an ephemeral port if busy)")
	noOpen := fs.Bool("no-open", noBrowserEnv, "Do not automatically open the browser")

	if err := fs.Parse(args); err != nil {
		return LaunchMode{}, err
	}

	portSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portSet = true
		}
	})

	mode := LaunchMode{
		Standalone: true,
		Host:       *host,
		Port:       *port,
		PortSet:    portSet,
		NoOpen:     *noOpen,
	}
	if fs.NArg() > 0 {
		mode.MapFile = fs.Arg(0)
	}
	return mode, nil
}

func looksLikeMapPath(arg string) bool {
	if strings.HasSuffix(strings.ToLower(arg), ".ottomap") {
		return true
	}
	if strings.Contains(arg, string(filepath.Separator)) {
		if info, err := os.Stat(arg); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// RunStandalone boots Ottomap as a self-contained single-binary local server:
// extracts embedded frontend assets, configures zero-dependency local defaults,
// binds 127.0.0.1:8742 (or an ephemeral port if busy), and optionally opens the browser.
func RunStandalone(mode LaunchMode) error {
	runtimeDir, err := os.MkdirTemp("", "ottomap-runtime-*")
	if err != nil {
		return fmt.Errorf("create runtime dir: %w", err)
	}
	defer os.RemoveAll(runtimeDir)

	if err := prepareEmbeddedAssets(runtimeDir); err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getwd: %w", err)
	}

	openPath := "/"
	if mode.MapFile != "" {
		absMap, err := filepath.Abs(mode.MapFile)
		if err != nil {
			return fmt.Errorf("resolve map path: %w", err)
		}
		if _, err := os.Stat(absMap); err != nil {
			return fmt.Errorf("open %s: %w", absMap, err)
		}
		_ = os.Setenv("OTTOMAP_MAPS_DIR", filepath.Dir(absMap))
		_ = os.Setenv("OTTOMAP_SINGLE_FILE", absMap)
		base := strings.TrimSuffix(filepath.Base(absMap), filepath.Ext(absMap))
		openPath = "/maps/" + services.Slugify(base)
	} else if os.Getenv("OTTOMAP_MAPS_DIR") == "" {
		_ = os.Setenv("OTTOMAP_MAPS_DIR", cwd)
	}

	if err := applyZeroDependencyDefaults(runtimeDir); err != nil {
		return err
	}

	listener, err := listenStandalone(mode.Host, mode.Port, mode.PortSet)
	if err != nil {
		return err
	}
	defer listener.Close()

	baseURL := "http://" + listener.Addr().String()
	_ = os.Setenv("APP_URL", baseURL)

	app, err := laravel.New(Options())
	if err != nil {
		return fmt.Errorf("boot ottomap: %w", err)
	}
	defer app.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Handler:           app,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	served := make(chan error, 1)
	go func() {
		err := srv.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		served <- err
	}()

	targetURL := baseURL + openPath
	fmt.Fprintf(os.Stderr, "Ottomap running at %s (maps: %s)\nPress Ctrl+C to stop.\n", targetURL, os.Getenv("OTTOMAP_MAPS_DIR"))

	if !mode.NoOpen {
		go openBrowser(targetURL)
	}

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return <-served
	}
}

// EnsureCLIEnv configures minimal in-memory defaults and embedded assets when
// running CLI subcommands or hosted mode from a standalone binary without a repo checkout.
func EnsureCLIEnv() (cleanup func(), err error) {
	cleanup = func() {}

	// Extract embedded public assets if public/build/manifest.json is missing on disk.
	basePath := os.Getenv("APP_BASE_PATH")
	if basePath == "" {
		basePath = "."
	}
	manifestPath := filepath.Join(basePath, "public", "build", "manifest.json")
	if _, statErr := os.Stat(manifestPath); errors.Is(statErr, os.ErrNotExist) && public.HasBuild() {
		if _, envErr := os.Stat(filepath.Join(basePath, ".env")); errors.Is(envErr, os.ErrNotExist) && os.Getenv("APP_BASE_PATH") == "" {
			runtimeDir, mkErr := os.MkdirTemp("", "ottomap-runtime-*")
			if mkErr != nil {
				return cleanup, fmt.Errorf("create runtime dir: %w", mkErr)
			}
			cleanup = func() { _ = os.RemoveAll(runtimeDir) }
			if err := prepareEmbeddedAssets(runtimeDir); err != nil {
				cleanup()
				return func() {}, err
			}
			if err := applyZeroDependencyDefaults(runtimeDir); err != nil {
				cleanup()
				return func() {}, err
			}
			return cleanup, nil
		}
		// Hosted deployment with APP_BASE_PATH or .env but no copied public/ directory:
		// materialize embedded assets into <basePath>/public.
		if err := public.ExtractTo(filepath.Join(basePath, "public")); err != nil {
			return cleanup, fmt.Errorf("extract embedded public assets: %w", err)
		}
	}

	return cleanup, nil
}

func prepareEmbeddedAssets(runtimeDir string) error {
	if !public.HasBuild() {
		return nil
	}
	if err := public.ExtractTo(filepath.Join(runtimeDir, "public")); err != nil {
		return fmt.Errorf("extract embedded assets: %w", err)
	}
	return nil
}

func applyZeroDependencyDefaults(runtimeDir string) error {
	if err := os.MkdirAll(filepath.Join(runtimeDir, "storage", "app"), 0o755); err != nil {
		return fmt.Errorf("create runtime storage: %w", err)
	}

	setDefaultEnv("APP_NAME", "Ottomap")
	setDefaultEnv("APP_ENV", "local")
	setDefaultEnv("APP_DEBUG", "false")
	setDefaultEnv("APP_BASE_PATH", runtimeDir)
	setDefaultEnv("LOG_CHANNEL", "stderr")
	setDefaultEnv("DATABASE_URL", "sqlite::memory:")
	setDefaultEnv("SESSION_DRIVER", "memory")
	setDefaultEnv("CACHE_STORE", "memory")
	setDefaultEnv("QUEUE_CONNECTION", "sync")
	setDefaultEnv("BROADCAST_CONNECTION", "discard")
	setDefaultEnv("INERTIA_SSR", "false")
	setDefaultEnv("OTEL_SDK_DISABLED", "true")

	if os.Getenv("APP_KEY") == "" {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return fmt.Errorf("generate app key: %w", err)
		}
		_ = os.Setenv("APP_KEY", "base64:"+base64.StdEncoding.EncodeToString(raw))
	}
	return nil
}

func setDefaultEnv(key, value string) {
	if os.Getenv(key) == "" {
		_ = os.Setenv(key, value)
	}
}

func listenStandalone(host string, port int, strictPort bool) (net.Listener, error) {
	addr := fmt.Sprintf("%s:%d", host, port)
	ln, err := net.Listen("tcp", addr)
	if err == nil || strictPort {
		return ln, err
	}
	return net.Listen("tcp", fmt.Sprintf("%s:0", host))
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
