package githubread

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/lib/errorx"
)

// logLimit is the most bytes of a job's log that are read to reach its
// end, and logWait the longest that takes.
const (
	logLimit = 256 << 20
	logWait  = 5 * time.Minute
)

// of is the path of part of repository.
func of(repository string, part ...string) []string {
	owner, name, _ := strings.Cut(repository, "/")
	return append([]string{"repos", owner, name}, part...)
}

// read asks for JSON and decodes it into into.
func (s session) read(ctx context.Context, into any, path []string, params url.Values) error {
	got, _, cut, err := s.ask(ctx, http.MethodGet, path, jsonAnswer, nil, params)
	if err != nil {
		return err
	}
	if cut {
		return errTooBig
	}
	if err := json.Unmarshal(got, into); err != nil {
		return errLater
	}
	return nil
}

// paged is the parameters of one page of per items, and the number of
// the page after.
func paged(after string, per int) (url.Values, int, error) {
	at := 1
	if after != "" {
		var err error
		if at, err = strconv.Atoi(after); err != nil || at < 1 {
			return nil, 0, errorx.New(errorx.KindInvalidArgument, "after is not one an answer gave")
		}
	}
	return url.Values{"per_page": {strconv.Itoa(per)}, "page": {strconv.Itoa(at)}}, at + 1, nil
}

// logEnd answers the last answerLimit bytes of the log at path, and
// whether more stands before them. GitHub answers a log with the
// address of a file, which is read without the sign-in.
func (s session) logEnd(ctx context.Context, path []string) (end []byte, cut bool, err error) {
	at, err := url.Parse(s.api)
	if err != nil {
		return nil, false, errorx.Wrap(err, "read GitHub's address")
	}
	var file *url.URL
	err = s.connectors.WithToken(ctx, s.connector, func(token connectors.Token) error {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, at.JoinPath(path...).String(), nil)
		if err != nil {
			return errorx.Wrap(err, "ask GitHub")
		}
		request.Header.Set("Accept", jsonAnswer)
		request.Header.Set("Authorization", "Bearer "+string(token))
		answer, err := s.client.Do(request)
		if err != nil {
			return errLater
		}
		defer func() { _ = answer.Body.Close() }()
		if answer.StatusCode != http.StatusFound {
			return s.refusal(answer)
		}
		file, err = answer.Location()
		if err != nil || file.Scheme != "https" && file.Scheme != at.Scheme {
			return errLater
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, logWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, file.String(), nil)
	if err != nil {
		return nil, false, errorx.Wrap(err, "ask for a log")
	}
	// The client's own limit on a request counts the body too.
	patient := *s.client
	patient.Timeout = 0
	answer, err := patient.Do(request)
	if err != nil {
		return nil, false, errLater
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return nil, false, errUnshown
	}
	chunk := make([]byte, 64<<10)
	for read := 0; ; {
		n, err := answer.Body.Read(chunk)
		if read += n; read > logLimit {
			return nil, false, errTooBig
		}
		end = append(end, chunk[:n]...)
		if len(end) > 2*answerLimit {
			end, cut = append(end[:0], end[len(end)-answerLimit:]...), true
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, errLater
		}
	}
	if len(end) > answerLimit {
		end, cut = end[len(end)-answerLimit:], true
	}
	return end, cut, nil
}
