package versions_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

var made = time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)

func TestCompare_OrdersACandidateBeforeItsRelease(t *testing.T) {
	order := []string{"0.0.0-0", "0.0.0-dev", "0.1.0-rc.2", "0.1.0-rc.10", "0.1.0", "0.1.6", "0.2.0-dev.1", "0.2.0-rc.1", "0.2.0", "0.10.0"}
	for i, a := range order {
		assert.True(t, versions.Valid(a), a)
		for j, b := range order {
			assert.Equal(t, i < j, versions.Compare(a, b) < 0, "%s and %s", a, b)
		}
	}
	for _, v := range []string{"", "1", "1.2", "v1.2.3", "1.2.3+build", "../1.2.3", "latest"} {
		assert.False(t, versions.Valid(v), v)
	}
}

func TestReadBy_HoldsAFormToItsOldestReader(t *testing.T) {
	data := versions.Form{OldestReader: 5, Writes: 7}
	assert.True(t, data.ReadBy(versions.Form{OldestReader: 1, Writes: 5}))
	assert.True(t, data.ReadBy(versions.Form{OldestReader: 1, Writes: 9}))
	assert.False(t, data.ReadBy(versions.Form{OldestReader: 1, Writes: 4}))
}

func TestPartReport_OffersNoneUndoneOrBelowOneThatRan(t *testing.T) {
	part := versions.PartReport{Highest: "0.2.0", Refused: []string{"0.3.0"}}
	assert.False(t, part.Offers("0.1.0"))
	assert.True(t, part.Offers("0.2.0"))
	assert.False(t, part.Offers("0.3.0"))
	assert.True(t, part.Offers("0.3.1"))
	assert.True(t, versions.PartReport{}.Offers("0.1.0"))
}

func TestCheckFolder(t *testing.T) {
	key := versionstest.Key(t, made.Add(-time.Hour), 0)
	tests := []struct {
		name string
		// change edits the folder, or the manifest before it is signed.
		manifest func(*versions.Manifest)
		change   func(t *testing.T, dir string)
		want     error
	}{
		{name: "as it was signed"},
		{name: "a member added later", change: func(t *testing.T, dir string) { rewrite(t, dir, key, func(m map[string]any) { m["later"] = 1 }) }},
		{name: "a program added later", change: func(t *testing.T, dir string) {
			rewrite(t, dir, key, func(m map[string]any) {
				first := m["files"].([]any)[0].(map[string]any)
				m["files"] = append(m["files"].([]any), map[string]any{"path": "later", "size": first["size"], "mode": "0500", "sha256": first["sha256"]})
			})
			raw, err := os.ReadFile(filepath.Join(dir, versions.ACPAdapter))
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "later"), raw, 0o500)) //nolint:gosec // a program
		}},
		{name: "a changed program", change: func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, versions.Gateway), "sluice of 9.9.9")
		}, want: versions.ErrFolder},
		{name: "a longer program", change: func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, versions.Gateway), "sluice of 1.2.3 and more")
		}, want: versions.ErrFolder},
		{name: "a program anyone may write", change: func(t *testing.T, dir string) {
			require.NoError(t, os.Chmod(filepath.Join(dir, versions.Gateway), 0o777)) //nolint:gosec // the case
		}, want: versions.ErrFolder},
		{name: "a link for a program", change: func(t *testing.T, dir string) {
			path := filepath.Join(dir, versions.Gateway)
			require.NoError(t, os.Rename(path, filepath.Join(filepath.Dir(dir), "elsewhere")))
			require.NoError(t, os.Symlink("../elsewhere", path))
		}, want: versions.ErrFolder},
		{name: "a program missing", change: func(t *testing.T, dir string) {
			require.NoError(t, os.Remove(filepath.Join(dir, versions.Gateway)))
		}, want: versions.ErrFolder},
		{name: "a file more", change: func(t *testing.T, dir string) { write(t, filepath.Join(dir, "more"), "more") }, want: versions.ErrFolder},
		{name: "a changed update.json", change: func(t *testing.T, dir string) {
			path := filepath.Join(dir, versions.ManifestName)
			raw, err := os.ReadFile(path) //nolint:gosec // the test's
			require.NoError(t, err)
			write(t, path, string(raw)+" ")
		}, want: versions.ErrSignature},
		{name: "no signature", change: func(t *testing.T, dir string) {
			require.NoError(t, os.Remove(filepath.Join(dir, versions.SignatureName)))
		}, want: versions.ErrFolder},
		{name: "another version", manifest: func(m *versions.Manifest) { m.Version = "1.2.4" }, want: versions.ErrFolder},
		{name: "another product", manifest: func(m *versions.Manifest) { m.Product = "mvmd" }, want: versions.ErrManifest},
		{name: "another system", manifest: func(m *versions.Manifest) { m.System = "plan9" }, want: versions.ErrManifest},
		{name: "another architecture", manifest: func(m *versions.Manifest) { m.Architecture = "mips" }, want: versions.ErrManifest},
		{name: "a version to follow above its own", manifest: func(m *versions.Manifest) { m.Follows = "9.0.0" }, want: versions.ErrManifest},
		{name: "no system part", manifest: func(m *versions.Manifest) { m.SystemPart = 0 }, want: versions.ErrManifest},
		{name: "protocols out of order", manifest: func(m *versions.Manifest) { m.RunnerProtocols.Oldest = 2 }, want: versions.ErrManifest},
		{name: "a form nobody reads", manifest: func(m *versions.Manifest) { m.Data.App.OldestReader = 2 }, want: versions.ErrManifest},
		{name: "a program out of the folder", change: func(t *testing.T, dir string) {
			rewrite(t, dir, key, func(m map[string]any) { m["files"].([]any)[0].(map[string]any)["path"] = "../acp-adapter" })
		}, want: versions.ErrManifest},
		{name: "a program listed twice", change: func(t *testing.T, dir string) {
			rewrite(t, dir, key, func(m map[string]any) { m["files"] = append(m["files"].([]any), m["files"].([]any)[0]) })
		}, want: versions.ErrManifest},
		{name: "a program not listed", change: func(t *testing.T, dir string) {
			rewrite(t, dir, key, func(m map[string]any) { m["files"] = m["files"].([]any)[1:] })
		}, want: versions.ErrManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "1.2.3")
			m := versionstest.Manifest("1.2.3")
			if tt.manifest != nil {
				tt.manifest(&m)
			}
			versionstest.Write(t, dir, m, "", key)
			if tt.change != nil {
				tt.change(t, dir)
			}
			got, err := versions.CheckFolder(dir, "1.2.3", openpgp.EntityList{key})
			if tt.want != nil {
				assert.ErrorIs(t, err, tt.want)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "1.2.3", got.Version)
		})
	}
}

func TestCheckSigned(t *testing.T) {
	data := []byte("{}")
	day := 24 * time.Hour
	key, other := versionstest.Key(t, made.Add(-day), 0), versionstest.Key(t, made.Add(-day), 0)
	sign := func(k *openpgp.Entity, at time.Time) []byte { return versionstest.Sign(t, k, data, at) }
	short := versionstest.Key(t, made.Add(-2*day), day)
	inTime := sign(short, made.Add(-2*day+time.Hour))
	// Its holder can still sign, though this library would not.
	self := short.PrimaryIdentity().SelfSignature
	lifetime := self.KeyLifetimeSecs
	self.KeyLifetimeSecs = nil
	tooLate := sign(short, made)
	self.KeyLifetimeSecs = lifetime
	revoked := func(reason packet.ReasonForRevocation) (k *openpgp.Entity, before, after []byte) {
		k = versionstest.Key(t, made.Add(-2*day), 0)
		before, after = sign(k, made.Add(-day)), sign(k, made.Add(day))
		require.NoError(t, k.RevokeKey(reason, "", &packet.Config{Time: func() time.Time { return made }}))
		return k, before, after
	}
	stolen, stolenBefore, _ := revoked(packet.KeyCompromised)
	replaced, replacedBefore, replacedAfter := revoked(packet.KeySuperseded)

	tests := []struct {
		name       string
		signatures []byte
		keys       openpgp.EntityList
		refused    bool
		// expired is one that is good on the PC and no longer as a new one.
		expired bool
	}{
		{name: "by the key", signatures: sign(key, made), keys: openpgp.EntityList{key}},
		{name: "by another key", signatures: sign(other, made), keys: openpgp.EntityList{key}, refused: true},
		{name: "by nobody", keys: openpgp.EntityList{key}, refused: true},
		{name: "with no key on the PC", signatures: sign(key, made), refused: true},
		{name: "by one the PC knows after one it does not", signatures: append(sign(other, made), sign(key, made)...), keys: openpgp.EntityList{key}},
		{name: "by one the PC knows before one it does not", signatures: append(sign(key, made), sign(other, made)...), keys: openpgp.EntityList{key}},
		{name: "by one that was stolen and one that was not", signatures: append(bytes.Clone(stolenBefore), sign(key, made)...), keys: openpgp.EntityList{stolen, key}},
		{name: "before the key expired", signatures: inTime, keys: openpgp.EntityList{short}, expired: true},
		{name: "after the key expired", signatures: tooLate, keys: openpgp.EntityList{short}, refused: true},
		{name: "before the key was stolen", signatures: stolenBefore, keys: openpgp.EntityList{stolen}, refused: true},
		{name: "before the key was replaced", signatures: replacedBefore, keys: openpgp.EntityList{replaced}, expired: true},
		{name: "by one that expired and one that did not", signatures: append(bytes.Clone(inTime), sign(key, made)...), keys: openpgp.EntityList{short, key}},
		{name: "after the key was replaced", signatures: replacedAfter, keys: openpgp.EntityList{replaced}, refused: true},
		{name: "with something behind it", signatures: append(sign(other, made), "more"...), keys: openpgp.EntityList{key}, refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := versions.CheckSigned(data, tt.signatures, tt.keys)
			asNew := versions.CheckNew(data, tt.signatures, tt.keys, made.Add(time.Hour))
			if tt.refused {
				require.ErrorIs(t, err, versions.ErrSignature)
				require.ErrorIs(t, asNew, versions.ErrSignature)
				assert.NotErrorIs(t, asNew, versions.ErrExpired)
				return
			}
			if tt.expired {
				require.ErrorIs(t, asNew, versions.ErrExpired)
			} else {
				require.NoError(t, asNew)
			}
			assert.NoError(t, err)
		})
	}
	early := versions.CheckNew(data, sign(key, made), openpgp.EntityList{key}, made.Add(-2*day))
	require.ErrorIs(t, early, versions.ErrClock)
	assert.NotErrorIs(t, early, versions.ErrExpired)
	assert.ErrorIs(t, versions.CheckNew(data, sign(other, made), openpgp.EntityList{key}, made.Add(-2*day)), versions.ErrSignature, "the clock excuses no other key")
	assert.ErrorIs(t, versions.CheckSigned([]byte("{ }"), sign(key, made), openpgp.EntityList{key}), versions.ErrSignature, "a changed byte")
}

func TestReadKeys_ReadsTheKeyThePackageInstalls(t *testing.T) {
	keys, err := versions.ReadKeys("../../packaging/packages-key.asc")
	require.NoError(t, err)
	assert.Len(t, keys, 1)
	_, err = versions.ReadKeys("versions.go")
	assert.Error(t, err)
}

// write replaces what a file holds and keeps its mode.
func write(t *testing.T, path, content string) {
	t.Helper()
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
		require.NoError(t, os.Remove(path))
	}
	require.NoError(t, os.WriteFile(path, []byte(content), mode))
}

// rewrite edits an update.json as its maker could, and signs it again.
func rewrite(t *testing.T, dir string, key *openpgp.Entity, edit func(map[string]any)) {
	t.Helper()
	path := filepath.Join(dir, versions.ManifestName)
	raw, err := os.ReadFile(path) //nolint:gosec // the test's
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	edit(m)
	raw, err = json.Marshal(m)
	require.NoError(t, err)
	write(t, path, string(raw))
	write(t, filepath.Join(dir, versions.SignatureName), string(versionstest.Sign(t, key, raw, made)))
}
