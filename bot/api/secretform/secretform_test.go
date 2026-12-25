package secretform_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/secretform"
)

func TestHolds(t *testing.T) {
	assert.True(t, secretform.Holds("fix the login\npassword: swordfish"))
	assert.True(t, secretform.Holds("-----BEGIN X-----"))
	assert.True(t, secretform.Holds("push with https://kim:pw@host/x"))
	assert.False(t, secretform.Holds("Rotate the password of the database"))
}

func TestFind_ValuesAndNames(t *testing.T) {
	for line, secrets := range map[string][]string{
		`PASSWORD="hunter2`:                       {"hunter2"},
		"DB_PASSWORD=Xy7,9kQp;zz":                 {"Xy7,9kQp;zz"},
		`"password": "ab\"cdEFgh"`:                {"cdEFgh"},
		`{\"password\": \"ab\\\"cdEFgh\"}`:        {"cdEFgh"},
		"password: correct horse battery":         {"correct horse battery"},
		"Authorization: Custom abc123":            {"Custom abc123"},
		"Cookie: a=x; b=hunter3":                  {"hunter3"},
		"PGPASSWORD=hunter2":                      {"hunter2"},
		"DB_PASS=hunter2":                         {"hunter2"},
		"API_KEYS=hunter2":                        {"hunter2"},
		"APIToken: hunter2":                       {"hunter2"},
		"DBPassword=hunter2":                      {"hunter2"},
		"password1=hunter2":                       {"hunter2"},
		"OPENAI_API_KEY=hunter2":                  {"hunter2"},
		"AccountKey=hunter2":                      {"hunter2"},
		"curl -u kim:hunter2 https://host":        {"hunter2"},
		"curl --user 'kim:hunter 2' https://host": {"hunter 2"},
		"mysql -h db -uroot -phunter2 app":        {"hunter2"},
		"mysqldump -p'hunter 2' app":              {"hunter 2"},
	} {
		left := []byte(line)
		for _, at := range secretform.Find(line) {
			for i := at.Start; i < at.End; i++ {
				left[i] = 0
			}
		}
		for _, secret := range secrets {
			assert.NotContains(t, string(left), secret, line)
		}
	}
	for _, line := range []string{
		"jq .items[].key", "primary key: id", "sort key=name", "--- PASS: TestLogin (0.00s)",
		"docker run -u 1000:1000 image", "mkdir -p /srv/app", "diff -u a.txt b.txt",
	} {
		assert.Empty(t, secretform.Find(line), line)
	}
}

// A line of the length a place looks through takes a moment, whatever repeats in it.
func TestFind_TakesTimeInProportionToTheLine(t *testing.T) {
	for _, part := range []string{
		"a=", "a:b", "key=", "x://", `password="`, `token=\"`, "--token ", "-u a:", `-u "a:`, "mysql -p",
		"Authorization: ", "eyJ", "-----BEGIN ", "a",
	} {
		line := strings.Repeat(part, 256<<10/len(part))
		began := time.Now()

		secretform.Find(line)

		assert.Less(t, time.Since(began), 2*time.Second, part)
	}
}
