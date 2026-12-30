// Package signin gets a YouTube Music session without MuseFlow ever seeing a
// password. The user signs in to Google in their own Edge or Chrome, opened
// with a throwaway profile and otherwise completely normally: nothing is
// attached to it or controls it. Once its title says YouTube Music it is closed,
// as its close button would; the user may also close it. The app then opens that
// profile once more, off screen and with no page, reads the YouTube cookie,
// and deletes the profile.
package signin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Address is Google's sign-in page, returning to YouTube Music.
const Address = "https://accounts.google.com/ServiceLogin?service=youtube&uilel=3&continue=https%3A%2F%2Fwww.youtube.com%2Fsignin%3Faction_handle_signin%3Dtrue%26app%3Ddesktop%26next%3Dhttps%253A%252F%252Fmusic.youtube.com%252F"

// ErrNotSignedIn means the window was closed without a session in it.
var ErrNotSignedIn = errors.New("the window was closed before you signed in")

const profilePrefix = "museflow-signin-"

// Options change how the window is opened; the zero value is what the app
// uses. Extra arguments go to the window the user sees.
type Options struct {
	Browser string   // path of a Chromium-based browser
	URL     string   // page to open
	Extra   []string // further arguments
	Timeout time.Duration
	// Done is how the window's title begins once signing in is over.
	Done string
}

// FindBrowser looks for a browser that can be asked for its cookies.
func FindBrowser() (string, bool) {
	if runtime.GOOS == "linux" {
		home, _ := os.UserHomeDir()
		return findLinux(home, exec.LookPath, fileExists)
	}
	var roots []string
	for _, variable := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if v := os.Getenv(variable); v != "" {
			roots = append(roots, v)
		}
	}
	for _, place := range []string{
		`Microsoft\Edge\Application\msedge.exe`,
		`Google\Chrome\Application\chrome.exe`,
		`BraveSoftware\Brave-Browser\Application\brave.exe`,
	} {
		for _, root := range roots {
			path := filepath.Join(root, place)
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				return path, true
			}
		}
	}
	for _, name := range []string{"msedge", "google-chrome", "chromium"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, true
		}
	}
	return "", false
}

// sweep removes profiles that an earlier run could not. One still in use
// cannot be removed, and is left.
func sweep(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, profilePrefix+"*"))
	for _, profile := range old {
		if info, err := os.Stat(profile); err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.RemoveAll(profile)
		}
	}
}

// remove deletes the profile, which holds a signed-in session. The browser
// lets go of its files a moment after it ends.
func remove(profile string) error {
	var err error
	for range 40 {
		if err = os.RemoveAll(profile); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// Window opens the browser for the user to sign in, waits until they close it,
// and returns the Cookie header for YouTube. The profile is deleted before it
// returns.
func Window(ctx context.Context, o Options) (header string, err error) {
	if o.Browser == "" {
		found, ok := FindBrowser()
		if !ok {
			return "", errors.New("signing in needs Microsoft Edge, Google Chrome, Brave or Chromium")
		}
		o.Browser = found
	}
	if o.URL == "" {
		o.URL = Address
	}
	if o.Done == "" {
		o.Done = "YouTube Music"
	}
	if o.Timeout == 0 {
		o.Timeout = 10 * time.Minute
	}
	home, _ := os.UserHomeDir()
	parent := profileParent(o.Browser, home, fileExists)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	sweep(parent)
	profile, err := os.MkdirTemp(parent, profilePrefix)
	if err != nil {
		return "", err
	}
	defer func() {
		if removeErr := remove(profile); removeErr != nil && err == nil {
			err = fmt.Errorf("signed in, but the temporary browser profile %s could not be deleted: %w", profile, removeErr)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	if err := show(ctx, o, profile); err != nil {
		return "", err
	}
	return read(ctx, o.Browser, profile)
}

// profileArgs keep a browser to the throwaway profile and quiet.
func profileArgs(profile string) []string {
	args := []string{"--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check",
		"--disable-sync", "--disable-background-mode",
		// Edge would otherwise put the Windows account into the new profile.
		"--disable-features=msImplicitSignin"}
	if runtime.GOOS == "linux" {
		// Without this the browser waits on the desktop keyring, which may
		// prompt, and the window and the reader may encrypt cookies differently.
		// The profile is this user's alone and is deleted at once.
		args = append(args, "--password-store=basic")
	}
	return args
}

// show runs an ordinary browser window until the user closes it.
func show(ctx context.Context, o Options, profile string) error {
	args := append(profileArgs(profile), "--window-size=520,760")
	args = append(append(args, o.Extra...), o.URL)
	cmd := exec.CommandContext(ctx, o.Browser, args...)
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("the browser did not start: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	err := finish(cmd.Process.Pid, o.Done, exited)
	if ctx.Err() != nil {
		return stopped(ctx)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return err
	}
	return nil
}

// finish waits for the browser to end, closing it once it shows the page that
// follows signing in.
func finish(process int, done string, exited <-chan error) error {
	// The page is given a moment to store what it received.
	const settle = 3 * time.Second
	var since time.Time
	for {
		select {
		case err := <-exited:
			return err
		case <-time.After(500 * time.Millisecond):
		}
		switch {
		case done == "" || !arrived(process, done):
			since = time.Time{}
		case since.IsZero():
			since = time.Now()
		case time.Since(since) >= settle:
			closeAll(process)
		}
	}
}

// read opens the profile without a window to take the YouTube session from it.
// It loads no page.
func read(ctx context.Context, browser, profile string) (header string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	// The window's browser may still be letting go of the profile.
	_ = os.Remove(filepath.Join(profile, "DevToolsActivePort"))
	// Port 0: the browser picks one and writes it into the profile. It listens
	// on this computer only, for the moment the cookie is being read.
	args := append(profileArgs(profile), "--headless=new", "--remote-debugging-port=0", "about:blank")
	cmd := exec.Command(browser, args...)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("the browser did not start: %w", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	var tools *devtools
	defer func() {
		// Ask the browser to close, then insist.
		if tools != nil {
			tools.shut()
		}
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-exited
		}
	}()
	tools, err = connect(ctx, profile, exited)
	if err != nil {
		return "", err
	}
	cookies, err := tools.cookies()
	if err != nil {
		return "", err
	}
	header, ok := session(cookies, time.Now())
	if !ok {
		return "", ErrNotSignedIn
	}
	return header, nil
}

func stopped(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("the sign-in window was open too long; try again")
	}
	return ctx.Err()
}

type cookie struct {
	Name    string  `json:"name"`
	Value   string  `json:"value"`
	Domain  string  `json:"domain"`
	Expires float64 `json:"expires"`
}

// session joins the YouTube cookies into a header, when they hold a signed-in
// session. Cookies of other sites, Google's own included, are not taken.
func session(all []cookie, now time.Time) (string, bool) {
	var pairs []string
	at := map[string]int{}
	signedIn := false
	for _, c := range all {
		domain := strings.TrimPrefix(c.Domain, ".")
		if domain != "youtube.com" && !strings.HasSuffix(domain, ".youtube.com") {
			continue
		}
		if c.Expires > 0 && time.Unix(int64(c.Expires), 0).Before(now) || strings.ContainsAny(c.Name+c.Value, ";\r\n") {
			continue
		}
		if c.Name == "SAPISID" && c.Value != "" {
			signedIn = true
		}
		pair := c.Name + "=" + c.Value
		if i, ok := at[c.Name]; ok {
			pairs[i] = pair
			continue
		}
		at[c.Name] = len(pairs)
		pairs = append(pairs, pair)
	}
	return strings.Join(pairs, "; "), signedIn
}

type devtools struct {
	ws   *socket
	next int
}

// connect waits for the browser to say where its DevTools listen.
func connect(ctx context.Context, profile string, exited <-chan struct{}) (*devtools, error) {
	file := filepath.Join(profile, "DevToolsActivePort")
	for {
		if data, err := os.ReadFile(file); err == nil {
			lines := strings.Fields(string(data))
			if len(lines) >= 2 {
				if _, err := strconv.Atoi(lines[0]); err == nil {
					ws, err := dial(ctx, net.JoinHostPort("127.0.0.1", lines[0]), lines[1])
					if err != nil {
						return nil, err
					}
					return &devtools{ws: ws}, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil, stopped(ctx)
		case <-exited:
			return nil, errors.New("the browser closed before the session could be read")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (d *devtools) call(method string, params, result any) error {
	d.next++
	id := d.next
	request := map[string]any{"id": id, "method": method}
	if params != nil {
		request["params"] = params
	}
	raw, err := json.Marshal(request)
	if err != nil {
		return err
	}
	_ = d.ws.conn.SetDeadline(time.Now().Add(10 * time.Second))
	if err := d.ws.send(raw); err != nil {
		return err
	}
	for {
		raw, err := d.ws.receive()
		if err != nil {
			return err
		}
		var reply struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &reply) != nil || reply.ID != id {
			continue // an event, not the answer
		}
		if reply.Error != nil {
			return errors.New("the browser said: " + reply.Error.Message)
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(reply.Result, result)
	}
}

func (d *devtools) cookies() ([]cookie, error) {
	var out struct {
		Cookies []cookie `json:"cookies"`
	}
	err := d.call("Storage.getCookies", nil, &out)
	return out.Cookies, err
}

func (d *devtools) shut() {
	_ = d.call("Browser.close", nil, nil)
	d.ws.Close()
}
