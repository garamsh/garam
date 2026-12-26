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
		`PASSWORD="hunter2`:                        {"hunter2"},
		"DB_PASSWORD=Xy7,9kQp;zz":                  {"Xy7,9kQp;zz"},
		`"password": "ab\"cdEFgh"`:                 {"cdEFgh"},
		`{\"password\": \"ab\\\"cdEFgh\"}`:         {"cdEFgh"},
		"password: correct horse battery":          {"correct horse battery"},
		"Authorization: Custom abc123":             {"Custom abc123"},
		"Cookie: a=x; b=hunter3":                   {"hunter3"},
		"PGPASSWORD=hunter2":                       {"hunter2"},
		"DB_PASS=hunter2":                          {"hunter2"},
		"API_KEYS=hunter2":                         {"hunter2"},
		"APIToken: hunter2":                        {"hunter2"},
		"DBPassword=hunter2":                       {"hunter2"},
		"password1=hunter2":                        {"hunter2"},
		"OPENAI_API_KEY=hunter2":                   {"hunter2"},
		"AccountKey=hunter2":                       {"hunter2"},
		"curl -u kim:hunter2 https://host":         {"hunter2"},
		"curl --user 'kim:hunter 2' https://host":  {"hunter 2"},
		"mysql -h db -uroot -phunter2 app":         {"hunter2"},
		"mysqldump -p'hunter 2' app":               {"hunter 2"},
		"curl -u kim:48213977":                     {"48213977"},
		"curl -su kim:hunter2 https://h":           {"hunter2"},
		"curl -sSLu kim:hunter2 https://h":         {"hunter2"},
		"curl -u 'a b:hunter2' https://h":          {"hunter2"},
		"sshpass -p hunter2 ssh h":                 {"hunter2"},
		"redis-cli -h db -a hunter2 ping":          {"hunter2"},
		"keytool -list -storepass hunter2":         {"hunter2"},
		"<password>hunter2</password>":             {"hunter2"},
		`{"name":"DB_PASSWORD","value":"hunter2"}`: {"hunter2"},
		"password： hunter2":                        {"hunter2"},
		"DB_PASS=48213977":                         {"48213977"},
		"DB_PASS=1234,hunter2":                     {"hunter2"},
		`DB_PASS="12 hunter2"`:                     {"12 hunter2"},
		"DB_PW=hunter2":                            {"hunter2"},
		"passcode: hunter2":                        {"hunter2"},
		"PASS: hunter2":                            {"hunter2"},
		"API key: hunter2":                         {"hunter2"},
		"Secret Access Key: hunter2":               {"hunter2"},
		"private key: hunter2":                     {"hunter2"},
		`os.environ["API_KEY"]="hunter2"`:          {"hunter2"},
		"config['password'] = 'hunter2'":           {"hunter2"},
		"OPENAI_KEY=hunter2":                       {"hunter2"},
		"STRIPE_KEY: hunter2":                      {"hunter2"},
		`password == "hunter2"`:                    {"hunter2"},
		`password='it'\''s hunter2'`:               {"hunter2"},
		`password="ab"hunter2`:                     {"hunter2"},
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
		"internal/auth/token.go:12:3: undefined: x", "max_tokens: 4096", "tests pass: 5",
	} {
		assert.Empty(t, secretform.Find(line), line)
	}
}

// A line of the length a place looks through takes a moment, whatever repeats in it.
func TestFind_TakesTimeInProportionToTheLine(t *testing.T) {
	for _, part := range []string{
		"a=", "a:b", "key=", "x://", `password="`, `token=\"`, "--token ", "-u a:", `-u "a:`, "mysql -p",
		"Authorization: ", "eyJ", "<password>", `"name":"`, `password="a"b`, "tokens: 5, ", "-u 1:2 ", "sshpass -p ", "api ", "-----BEGIN ", "a",
	} {
		line := strings.Repeat(part, 256<<10/len(part))
		began := time.Now()

		secretform.Find(line)

		assert.Less(t, time.Since(began), 2*time.Second, part)
	}
}
