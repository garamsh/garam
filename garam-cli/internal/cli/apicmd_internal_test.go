package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
)

// TestAPIOperations_PlaceEveryOperationOfTheSpecification is the
// coverage check ADR-0122 asks for, for each specification the CLI
// derives from: every operation it declares is a derived command, a
// hand-written one, excluded with a reason, or pending, and in exactly
// one of those. A pending operation derives no command yet.
func TestAPIOperations_PlaceEveryOperationOfTheSpecification(t *testing.T) {
	for _, tc := range []struct {
		spec, config string
		ops          []apiOperation
		declared     int
	}{
		// The counts docs/architecture/cli.md §Coverage states; an
		// operation added or removed changes both.
		{"../../../api/openapi.yaml", "commands.yaml", apiOperations, 594},
	} {
		t.Run(tc.config, func(t *testing.T) {
			raw, err := os.ReadFile(tc.spec)
			require.NoError(t, err)
			var spec struct {
				Paths map[string]map[string]any `yaml:"paths"`
			}
			require.NoError(t, yaml.Unmarshal(raw, &spec))
			rawCfg, err := os.ReadFile(tc.config)
			require.NoError(t, err)
			var cfg struct {
				Exclude map[string]string `yaml:"exclude"`
				Hand    map[string]string `yaml:"hand"`
				Pending []string          `yaml:"pending"`
			}
			require.NoError(t, yaml.Unmarshal(rawCfg, &cfg))

			placed := map[string]int{}
			for _, op := range tc.ops {
				placed[op.ID]++
			}
			for id := range cfg.Exclude {
				placed[id]++
			}
			for id := range cfg.Hand {
				placed[id]++
			}
			for _, id := range cfg.Pending {
				placed[id]++
			}
			declared := 0
			for _, item := range spec.Paths {
				for method, op := range item {
					// A path item's parameters sit beside its operations.
					fields, ok := op.(map[string]any)
					if !ok {
						continue
					}
					id, _ := fields["operationId"].(string)
					if id == "" {
						continue
					}
					declared++
					assert.Equal(t, 1, placed[id], "%s %s is placed once", strings.ToUpper(method), id)
					delete(placed, id)
				}
			}
			assert.Empty(t, placed, "every name %s places is an operation of the specification", tc.config)
			assert.Equal(t, tc.declared, declared)
		})
	}
}

// signedInTo writes a credentials file signed in to endpoint under a
// fresh XDG_CONFIG_HOME, as garam login leaves one.
func signedInTo(t *testing.T, endpoint string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(string(envXDGConfigHome), dir)
	path := filepath.Join(dir, "garam", "credentials")
	require.NoError(t, session.New(cliApp, endpoint, path, nil).Store.Update(func(file *session.File) (bool, error) {
		file.Endpoints[endpoint] = &session.Entry{
			AccessToken: "access", AccessExpiresAt: time.Now().Add(time.Hour),
			RefreshToken: "refresh", RefreshExpiresAt: time.Now().Add(24 * time.Hour), Org: "acme",
		}
		return true, nil
	}))
}

// runRoot runs one garam command and answers its stdout, its stderr
// and what it returned.
func runRoot(t *testing.T, args ...string) (string, string, *cobra.Command, error) {
	t.Helper()
	root := NewRootCommand()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)
	cmd, err := root.ExecuteC()
	return stdout.String(), stderr.String(), cmd, err
}

const issuedKey = `{"key":{"kid":"kid-1","algorithm":"RS256","state":"active","issuedAt":"2026-10-20T00:00:00Z"},` +
	`"privateKeyPem":"-----BEGIN PRIVATE KEY-----\nMIIsecretkeymaterial\n-----END PRIVATE KEY-----\n",` +
	`"clientId":"grn:acme/iam/operator/hosted","tokenUrl":"https://machine.garam.test/oauth/token"}`

// keyServer answers issueOperatorKey and counts the issues it served.
func keyServer(t *testing.T) (*httptest.Server, *atomic.Int32, *[]byte) {
	t.Helper()
	var issued atomic.Int32
	var sent []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/orgs/acme/operators/hosted/keys" {
			http.NotFound(w, r)
			return
		}
		sent, _ = io.ReadAll(r.Body)
		issued.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(issuedKey))
	}))
	t.Cleanup(srv.Close)
	return srv, &issued, &sent
}

// TestOperatorsKeysIssue_WritesTheKeyToAFileAndNoSecretToStdout: the
// answer reaches the file --out names, created at mode 0600, and
// stdout carries its kid and no key material, in either output form.
// The file's contents are the control that the key was answered at
// all, so its absence from stdout is the redaction's doing.
func TestOperatorsKeysIssue_WritesTheKeyToAFileAndNoSecretToStdout(t *testing.T) {
	srv, issued, sent := keyServer(t)
	signedInTo(t, srv.URL)
	for _, output := range []string{"table", "json"} {
		t.Run(output, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "key.json")
			stdout, stderr, _, err := runRoot(t, "operators", "keys", "issue", "hosted",
				"--rotation", "planned", "--out", out, "--endpoint", srv.URL, "-o", output)
			require.NoError(t, err, stderr)

			info, err := os.Stat(out)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
			written, err := os.ReadFile(out)
			require.NoError(t, err)
			assert.Contains(t, string(written), "BEGIN PRIVATE KEY", "the file holds the key")
			assert.JSONEq(t, `{"rotation":"planned"}`, string(*sent))

			assert.Contains(t, stdout, "kid-1")
			for _, secret := range []string{"PRIVATE KEY", "MIIsecretkeymaterial", "privateKeyPem"} {
				assert.NotContains(t, stdout, secret)
				assert.NotContains(t, stderr, secret)
			}
			assert.Contains(t, stderr, out)
		})
	}
	assert.EqualValues(t, 2, issued.Load())
}

// TestOperatorsKeysIssue_RefusesWithoutAFileOrOverAnExistingOne: no
// --out sends nothing, and an existing file sends nothing either and
// is kept, so a key is never issued into nowhere: with --rotation
// immediate that would leave the operator keyless. The successful issue
// above is the control that the server is reachable.
func TestOperatorsKeysIssue_RefusesWithoutAFileOrOverAnExistingOne(t *testing.T) {
	srv, issued, _ := keyServer(t)
	signedInTo(t, srv.URL)

	_, _, cmd, err := runRoot(t, "operators", "keys", "issue", "hosted", "--rotation", "planned", "--endpoint", srv.URL)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--out")
	assert.Equal(t, ExitInvalid, ExitCode(cmd, err))
	assert.EqualValues(t, 0, issued.Load(), "nothing is issued without a file to put it in")

	out := filepath.Join(t.TempDir(), "key.json")
	require.NoError(t, os.WriteFile(out, []byte("earlier"), 0o600))
	_, _, cmd, err = runRoot(t, "operators", "keys", "issue", "hosted", "--rotation", "planned", "--out", out, "--endpoint", srv.URL)
	require.Error(t, err)
	assert.Equal(t, ExitConflict, ExitCode(cmd, err))
	assert.EqualValues(t, 0, issued.Load(), "nothing is issued while the file it would go to exists")
	kept, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Equal(t, "earlier", string(kept), "an existing file is never overwritten")
}

// TestOperatorsKeysIssue_LeavesNoFileWhereNoKeyWasIssued: the file is
// created before the request and removed when garam refuses or cannot
// be reached, so what --out names exists only holding an answer. The
// issue that succeeds, above, is the control that the file is kept.
func TestOperatorsKeysIssue_LeavesNoFileWhereNoKeyWasIssued(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"type":"about:blank","title":"Conflict","status":409,"kind":"failed_precondition","detail":"no token endpoint is configured","reason":"key_issuance_unconfigured"}`))
	}))
	t.Cleanup(refusing.Close)
	gone := httptest.NewServer(http.NotFoundHandler())
	goneURL := gone.URL
	gone.Close()

	for name, endpoint := range map[string]string{"refused": refusing.URL, "unreachable": goneURL} {
		t.Run(name, func(t *testing.T) {
			signedInTo(t, endpoint)
			out := filepath.Join(t.TempDir(), "key.json")
			_, _, _, err := runRoot(t, "operators", "keys", "issue", "hosted", "--rotation", "planned", "--out", out, "--endpoint", endpoint)
			require.Error(t, err)
			_, statErr := os.Stat(out)
			assert.True(t, errors.Is(statErr, os.ErrNotExist), "no file is left where no key was issued: %v", statErr)
		})
	}
}

// TestAPICommand_ReadsAWrappedListAsRows: listOperatorKeys answers an
// object holding the list, and the table's rows are the list's items.
func TestAPICommand_ReadsAWrappedListAsRows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/orgs/acme/operators/hosted/keys", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"keys":[{"kid":"kid-1","algorithm":"RS256","state":"active","issuedAt":"2026-10-20T00:00:00Z"},` +
			`{"kid":"kid-2","algorithm":"RS256","state":"revoked","issuedAt":"2026-10-19T00:00:00Z"}]}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	stdout, stderr, _, err := runRoot(t, "operators", "keys", "list", "hosted", "--endpoint", srv.URL)
	require.NoError(t, err, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 3, stdout)
	assert.Regexp(t, `^KID\s+ALGORITHM\s+STATE`, lines[0])
	assert.Regexp(t, `^kid-1\s+RS256\s+active`, lines[1])
	assert.Regexp(t, `^kid-2\s+RS256\s+revoked`, lines[2])

	stdout, _, _, err = runRoot(t, "operators", "keys", "list", "hosted", "--endpoint", srv.URL, "-o", "json")
	require.NoError(t, err)
	var doc map[string][]map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &doc), "-o json is the API's own answer")
	assert.Len(t, doc["keys"], 2)
}

// TestAPICommand_ReadsTheRowsTheConfigurationNames: a list of every
// organization answers its rows beside how each organization went, and
// the table's rows are the list's own. One that was not read is named
// beside the table.
func TestAPICommand_ReadsTheRowsTheConfigurationNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/me/org-mail", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"mail":[{"id":"mail-1","org":"acme","orgName":"Acme"}],` +
			`"orgs":[{"org":"acme","name":"Acme","state":"read"},{"org":"zeta","name":"Zeta","state":"slow"},` +
			`{"org":"yarn","name":"Yarn","state":"unavailable"}]}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	stdout, stderr, _, err := runRoot(t, "me", "org-mail", "list", "--endpoint", srv.URL)
	require.NoError(t, err, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 2, stdout)
	assert.Regexp(t, `^ID\s+ORG`, lines[0])
	assert.Regexp(t, `^mail-1\s+acme`, lines[1])
	assert.Equal(t, "zeta did not answer in time and is not in the list.\n"+
		"yarn could not be read and is not in the list.\n", stderr)

	_, stderr, _, err = runRoot(t, "me", "org-mail", "list", "--endpoint", srv.URL, "-o", "json")
	require.NoError(t, err)
	assert.Empty(t, stderr, "the JSON has them itself")
}

// TestAuditRecordsList_ReadsAPageAndSaysARefusal: the generated command
// lists the organization's audit records as rows and passes the page it
// is asked for on; an organization it may not read is a failure, not an
// empty table. The first read is the control.
func TestAuditRecordsList_ReadsAPageAndSaysARefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/orgs/globex/audit-records" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"type":"about:blank","title":"Forbidden","status":403,"kind":"permission_denied","detail":"not allowed"}`))
			return
		}
		assert.Equal(t, "/api/v1/orgs/acme/audit-records", r.URL.Path)
		assert.Equal(t, "2", r.URL.Query().Get("pageSize"))
		_, _ = w.Write([]byte(`{"records":[{"id":9,"kind":"write","firstAt":"2026-11-17T00:00:00Z",` +
			`"lastAt":"2026-11-17T00:00:00Z","count":1,"subject":"grn:root/iam/user/ada",` +
			`"action":"iam:policy.create","outcome":"created","policyIds":["p-1"]}],"nextPageToken":"n"}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	stdout, stderr, _, err := runRoot(t, "audit-records", "list", "--page-size", "2", "--endpoint", srv.URL)
	require.NoError(t, err, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 2, stdout)
	assert.Regexp(t, `^ID\s+KIND`, lines[0])
	assert.Regexp(t, `^9\s+write`, lines[1])

	_, _, _, err = runRoot(t, "audit-records", "list", "--org", "globex", "--endpoint", srv.URL)
	require.Error(t, err, "a refusal is said, not shown as empty")
}

// TestExitCode_ReportsAUserCommandsFailureByKind, and a server
// command's by 1 as before.
func TestExitCode_ReportsAUserCommandsFailureByKind(t *testing.T) {
	user := &cobra.Command{Annotations: map[string]string{userCommandAnnotation: "true"}}
	for kind, want := range map[errorx.Kind]int{
		errorx.KindUnauthenticated:    ExitUnauthenticated,
		errorx.KindPermissionDenied:   ExitPermissionDenied,
		errorx.KindNotFound:           ExitNotFound,
		errorx.KindAlreadyExists:      ExitConflict,
		errorx.KindFailedPrecondition: ExitConflict,
		errorx.KindInvalidArgument:    ExitInvalid,
		errorx.KindUnavailable:        ExitUnavailable,
		errorx.KindInternal:           ExitFailure,
	} {
		assert.Equal(t, want, ExitCode(user, errorx.New(kind, "x")), kind.String())
	}
	assert.Equal(t, ExitUsage, ExitCode(user, errors.New("unknown flag: --nope")), "cobra's own refusal is a usage error")
	assert.Equal(t, 0, ExitCode(user, nil))
	assert.Equal(t, ExitFailure, ExitCode(&cobra.Command{}, errorx.New(errorx.KindNotFound, "x")), "a server command ends with 1")
}

// TestAPICommand_TakesAnArgumentBeginningWithADashAfterTheSeparator: a
// kid is base64url and may begin with "-". After "--" it is the
// argument it is, which is what the command's help says; without it
// cobra reads it as a flag and refuses, which is the control.
func TestAPICommand_TakesAnArgumentBeginningWithADashAfterTheSeparator(t *testing.T) {
	var revoked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		revoked = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	_, _, cmd, err := runRoot(t, "operators", "keys", "revoke", "hosted", "-plRY5S", "--endpoint", srv.URL)
	require.Error(t, err)
	assert.Equal(t, ExitUsage, ExitCode(cmd, err))
	assert.Empty(t, revoked, "nothing is sent")

	_, stderr, _, err := runRoot(t, "operators", "keys", "revoke", "--endpoint", srv.URL, "--", "hosted", "-plRY5S")
	require.NoError(t, err, stderr)
	assert.Equal(t, "/api/v1/orgs/acme/operators/hosted/keys/-plRY5S", revoked)
}

// TestAPICommand_SendsNullForTheWordWhereThePropertyMayBeNull: a group
// moves to the top by a null parent, and a name that may not be null is
// the word itself.
func TestAPICommand_SendsNullForTheWordWhereThePropertyMayBeNull(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"grn":"grn:acme/iam/group/shop","name":"null","orgGrn":"grn:root/iam/org/acme","parent":null}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	for _, c := range []struct{ parent, want string }{
		{"null", `{"name":"null","parent":null}`},
		{"grn:acme/iam/group/sales", `{"name":"null","parent":"grn:acme/iam/group/sales"}`},
	} {
		_, stderr, _, err := runRoot(t, "groups", "update", "shop", "--name", "null", "--parent", c.parent, "--endpoint", srv.URL)
		require.NoError(t, err, stderr)
		assert.JSONEq(t, c.want, sent)
	}
}

// TestAPICommand_UnderAHandWrittenNounReadsItsFlags: orgs is a
// hand-written noun (it holds orgs use), and the derived orgs get
// beside it reads the --endpoint and --org that noun binds. Answered at
// the endpoint named is the property; a command reading its own unbound
// flags would have gone to the default endpoint instead.
func TestAPICommand_UnderAHandWrittenNounReadsItsFlags(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"grn":"grn:root/iam/org/globex","name":"Globex","createdAt":"2026-10-20T00:00:00Z"}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	stdout, stderr, _, err := runRoot(t, "orgs", "get", "globex", "--endpoint", srv.URL)
	require.NoError(t, err, stderr)
	assert.Equal(t, "/api/v1/orgs/globex", asked)
	assert.Regexp(t, `(?m)^NAME\s+Globex$`, stdout)
}

// TestInvitationsCreate_WritesTheTokenToAFileAlone: an invitation's
// token is a credential (ADR-0122), so it reaches the file --out names
// and no output; the role it grants is the control that the answer was
// printed at all.
func TestInvitationsCreate_WritesTheTokenToAFileAlone(t *testing.T) {
	const token = "inv_9f2ac1b40d8e7a35c0ffee"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/orgs/acme/invitations", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"token":"` + token + `","orgGrn":"grn:root/iam/org/acme","role":"member",` +
			`"expiresAt":"2026-10-27T00:00:00Z","createdAt":"2026-10-20T00:00:00Z"}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)
	out := filepath.Join(t.TempDir(), "invitation.json")

	stdout, stderr, _, err := runRoot(t, "invitations", "create", "--role", "member", "--out", out, "--endpoint", srv.URL, "-o", "json")
	require.NoError(t, err, stderr)
	written, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(written), token)
	assert.Contains(t, stdout, `"role": "member"`)
	assert.NotContains(t, stdout, token)
	assert.NotContains(t, stderr, token)
}

// TestInvitationsGet_SendsNoSession: reading an invitation asks for no
// session (security: [] in the specification), so the command sends
// none and runs signed out. orgs get beside it, which does, is the
// control that the session would have been sent.
func TestInvitationsGet_SendsNoSession(t *testing.T) {
	presented := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented[r.URL.Path] = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"org":"grn:root/iam/org/acme","orgName":"Acme","role":"member","state":"pending","expiresAt":"2026-10-27T00:00:00Z"}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	_, stderr, _, err := runRoot(t, "invitations", "get", "--endpoint", srv.URL, "--", "inv_token")
	require.NoError(t, err, stderr)
	_, _, _, err = runRoot(t, "orgs", "get", "acme", "--endpoint", srv.URL)
	require.NoError(t, err)
	assert.Empty(t, presented["/api/v1/invitations/inv_token"], "no session is sent where none is asked for")
	assert.Equal(t, "Bearer access", presented["/api/v1/orgs/acme"])
}

// TestNounCommand_RefusesAnUnknownWordAsAUsageError: an unknown word or
// a stray argument under a derived noun (operators), a hand-written one
// (bots, orgs) or the top level exits 2 naming the word, and sends no
// request. A noun given no word prints its help and exits 0, and a
// known command under the same noun still runs, which are the controls.
func TestNounCommand_RefusesAnUnknownWordAsAUsageError(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"grn":"grn:root/iam/org/globex","name":"Globex","createdAt":"2026-10-20T00:00:00Z"}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	for name, words := range map[string][]string{
		"derived noun":             {"operators", "bogus"},
		"nested derived noun":      {"operators", "keys", "frobnicate", "x"},
		"derived noun, two levels": {"groups", "members", "nonsense"},
		"hand-written noun":        {"bots", "bogus"},
		"hand-written orgs noun":   {"orgs", "bogus"},
		"top level":                {"nosuchcmd"},
		"stray argument":           {"operators", "stray"},
	} {
		t.Run(name, func(t *testing.T) {
			if len(words) > 1 {
				words = append(words, "--endpoint", srv.URL)
			}
			_, _, cmd, err := runRoot(t, words...)
			require.Error(t, err)
			assert.Equal(t, ExitUsage, ExitCode(cmd, err))
			assert.Contains(t, err.Error(), "unknown command")
		})
	}
	assert.Zero(t, asked.Load(), "nothing is sent")

	for _, noun := range []string{"operators", "bots", "orgs"} {
		stdout, _, _, err := runRoot(t, noun)
		require.NoError(t, err, noun)
		assert.Contains(t, stdout, "Usage:", noun)
	}
	stdout, stderr, _, err := runRoot(t, "orgs", "get", "globex", "--endpoint", srv.URL)
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "Globex")
	assert.Equal(t, int32(1), asked.Load())
}

// TestCoworkNodesFileGet_SendsTheRangeAsHeaders: a header parameter is
// a flag named after it, and its value reaches the request.
func TestCoworkNodesFileGet_SendsTheRangeAsHeaders(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)

	_, stderr, _, err := runRoot(t, "cowork", "nodes", "file", "get", "n1",
		"--version", "2", "--range", "bytes=0-1", "--if-range", `"tag"`, "--endpoint", srv.URL)
	require.NoError(t, err, stderr)

	require.NotNil(t, got)
	assert.Equal(t, "bytes=0-1", got.Header.Get("Range"))
	assert.Equal(t, `"tag"`, got.Header.Get("If-Range"))
	assert.Equal(t, "2", got.URL.Query().Get("version"))
}

// A photo is the address of a picture, so no table has a column of it.
func TestAPIOperations_ShowNoPhotoColumn(t *testing.T) {
	for _, op := range apiOperations {
		for _, column := range op.Columns {
			assert.NotEqual(t, "photo", column, op.ID)
		}
	}
}

// TestAPICommand_DropsTheTokenGaramRefuses: a derived command treats a
// 401 as every other call of the session does, so the next one renews.
func TestAPICommand_DropsTheTokenGaramRefuses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, srv.URL)
	path := filepath.Join(os.Getenv(string(envXDGConfigHome)), "garam", "credentials")
	token := func() string {
		var held string
		require.NoError(t, session.New(cliApp, srv.URL, path, nil).Store.Update(func(f *session.File) (bool, error) {
			held = f.Endpoints[srv.URL].AccessToken
			return false, nil
		}))
		return held
	}
	require.NotEmpty(t, token(), "control")

	_, _, _, err := runRoot(t, "operators", "keys", "issue", "hosted", "--rotation", "planned",
		"--out", filepath.Join(t.TempDir(), "key.json"), "--endpoint", srv.URL)

	require.Error(t, err)
	assert.Empty(t, token())
}
