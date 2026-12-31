package main

// The keys the WebView2 runtime writes its version under, for the whole
// PC and for one person, as Microsoft names them for telling whether it
// is installed.
const (
	webViewOfThePC   = `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	webViewOfAPerson = `Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
)

// webViewPresent reports whether the runtime the window is drawn with is
// installed, as version reads it under a key of the PC or of the person.
func webViewPresent(version func(wholePC bool, key string) (string, error)) bool {
	for _, at := range []struct {
		wholePC bool
		key     string
	}{{true, webViewOfThePC}, {false, webViewOfAPerson}} {
		if v, err := version(at.wholePC, at.key); err == nil && v != "" && v != "0.0.0.0" {
			return true
		}
	}
	return false
}

// webViewMissing is what the app says before it ends, in the computer's
// language.
func webViewMissing(korean bool) string {
	if korean {
		return "garam을 열 수 없습니다. 이 PC에 Microsoft Edge WebView2 런타임이 없습니다. microsoft.com에서 설치한 뒤 다시 열어 주세요."
	}
	return "garam can’t open: this PC has no Microsoft Edge WebView2 Runtime. Install it from microsoft.com, then open garam again."
}
