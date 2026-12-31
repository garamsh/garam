package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// requireWebView ends the app with the reason where its window cannot be
// drawn, which would otherwise end it saying nothing.
func requireWebView() {
	if os.Getenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER") != "" || webViewPresent(webViewVersion) {
		return
	}
	text, err := windows.UTF16PtrFromString(webViewMissing(strings.HasPrefix(systemLocale(), "ko")))
	title, titleErr := windows.UTF16PtrFromString("garam")
	if err == nil && titleErr == nil {
		_, _ = windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
	}
	os.Exit(1)
}

func webViewVersion(wholePC bool, path string) (string, error) {
	root := registry.CURRENT_USER
	if wholePC {
		root = registry.LOCAL_MACHINE
	}
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer func() { _ = key.Close() }()
	version, _, err := key.GetStringValue("pv")
	return version, err
}
