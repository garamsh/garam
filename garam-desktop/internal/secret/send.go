package secret

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// redacted is what stands for a value cut out of an answer or an error.
const redacted = "[secret]"

// methods are the methods a request through the hub may have.
var methods = []string{
	http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
}

func (s *service) Send(ctx context.Context, bot string, r Request) (Response, error) {
	kept, err := s.repository.Get(ctx, r.Secret)
	if err != nil {
		return Response{}, err
	}
	if kept.Kind == KindOther {
		// It has no site, and the owner is asked for no grant of it.
		return Response{}, ErrNoRoute
	}
	if err := s.requests.UseSecret(ctx, bot, kept.ID); err != nil {
		return Response{}, err
	}
	method, err := checkMethod(r.Method)
	if err != nil {
		return Response{}, err
	}
	target, err := checkURL(r.URL)
	if err != nil {
		return Response{}, err
	}
	if !allows(kept.Sites, target) {
		return Response{}, errorx.Wrap(ErrNotASite, "send to "+target.Host)
	}
	if err := s.requests.ReachSite(ctx, bot, strings.ToLower(target.Hostname())); err != nil {
		return Response{}, err
	}
	if len(r.Body) > MaxBodyBytes {
		return Response{}, ErrBody
	}
	if !holdsPlaceholder(r) {
		return Response{}, ErrNoPlaceholder
	}
	value, err := s.keyring.Get(ctx, ref(kept.ID))
	if err != nil {
		return Response{}, err
	}
	request, err := build(ctx, method, target, r, value)
	if err != nil {
		return Response{}, err
	}
	return s.send(request, value)
}

// checkMethod answers method in capitals, GET where it is empty.
func checkMethod(method string) (string, error) {
	if method == "" {
		return http.MethodGet, nil
	}
	method = strings.ToUpper(method)
	for _, m := range methods {
		if m == method {
			return m, nil
		}
	}
	return "", ErrMethod
}

// checkURL reads raw as an https URL with a host, no user and no
// fragment, Placeholder nowhere in its host.
func checkURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" ||
		strings.Contains(u.Host, Placeholder) {
		return nil, ErrURL
	}
	return u, nil
}

// holdsPlaceholder reports whether r holds Placeholder in its URL,
// there also escaped, a header or its body.
func holdsPlaceholder(r Request) bool {
	if escapedPlaceholder.MatchString(r.URL) || strings.Contains(r.Body, Placeholder) {
		return true
	}
	for _, v := range r.Headers {
		if strings.Contains(v, Placeholder) {
			return true
		}
	}
	return false
}

// escapedPlaceholder is Placeholder as it is, or as a URL escapes it.
var escapedPlaceholder = regexp.MustCompile(`(?i)%7B%7Bsecret%7D%7D|\{\{secret\}\}`)

// build makes the request to target with value where r holds
// Placeholder, in the URL also escaped, where the value goes escaped.
// The value is put in the URL after its host was checked, and the host
// is checked again, so no value moves the request to another host.
func build(ctx context.Context, method string, target *url.URL, r Request, value Value) (*http.Request, error) {
	put := func(s string) string { return strings.ReplaceAll(s, Placeholder, string(value)) }
	filled, err := url.Parse(escapedPlaceholder.ReplaceAllLiteralString(target.String(), url.QueryEscape(string(value))))
	if err != nil || filled.Host != target.Host || filled.Scheme != target.Scheme {
		return nil, ErrURL
	}
	var body io.Reader
	if r.Body != "" {
		body = strings.NewReader(put(r.Body))
	}
	request, err := http.NewRequestWithContext(ctx, method, filled.String(), body)
	if err != nil {
		return nil, errorx.New(errorx.KindInvalidArgument, cut(err.Error(), value))
	}
	for name, v := range r.Headers {
		request.Header.Set(name, put(v))
	}
	return request, nil
}

// send sends request and reads the answer, value cut out of it.
func (s *service) send(request *http.Request, value Value) (Response, error) {
	answer, err := s.client.Do(request)
	if err != nil {
		return Response{}, failure(err, value)
	}
	defer func() { _ = answer.Body.Close() }()
	body, truncated, err := read(answer.Body, value)
	if err != nil {
		return Response{}, failure(err, value)
	}
	response := Response{
		Status: answer.StatusCode, Headers: map[string]string{}, Body: string(body), Truncated: truncated,
	}
	for name, values := range answer.Header {
		response.Headers[name] = cut(strings.Join(values, ", "), value)
	}
	if !utf8.Valid(body) {
		response.Body, response.Encoding = base64.StdEncoding.EncodeToString(body), "base64"
	}
	return response, nil
}

// read reads at most MaxBodyBytes of body with value cut out of it, as
// cut cuts it, and reports whether there was more. It reads as many
// bytes again as the value holds, so a value the limit would split is
// cut out whole.
func read(body io.Reader, value Value) ([]byte, bool, error) {
	limit := MaxBodyBytes + len(value)
	data, err := io.ReadAll(io.LimitReader(body, int64(limit)+1))
	if err != nil {
		return nil, false, err
	}
	truncated := len(data) > limit
	if truncated {
		data = withoutPartial(data[:limit], value)
	}
	data = []byte(cut(string(data), value))
	if len(data) > MaxBodyBytes {
		data, truncated = data[:MaxBodyBytes], true
	}
	if truncated {
		data = wholeRunes(data)
	}
	return data, truncated, nil
}

// withoutPartial drops the end of data that starts value, which the
// rest of a body read in full would have finished.
func withoutPartial(data []byte, value Value) []byte {
	for n := min(len(value)-1, len(data)); n > 0; n-- {
		if bytes.HasSuffix(data, []byte(value[:n])) {
			return data[:len(data)-n]
		}
	}
	return data
}

// wholeRunes drops a rune a cut split at the end of data.
func wholeRunes(data []byte) []byte {
	for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax; i-- {
		if utf8.RuneStart(data[i]) {
			if !utf8.FullRune(data[i:]) {
				return data[:i]
			}
			break
		}
	}
	return data
}

// failure answers err, a request that failed, with value cut out of its
// text: a URL that carried the value names it.
func failure(err error, value Value) error {
	kind := ErrUnreachable
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		kind = ErrTimeout
	}
	return errorx.Wrap(kind, cut(err.Error(), value))
}

// cut answers s with value cut out, as it is and as a URL escapes it.
func cut(s string, value Value) string {
	s = strings.ReplaceAll(s, string(value), redacted)
	return strings.ReplaceAll(s, url.QueryEscape(string(value)), redacted)
}
