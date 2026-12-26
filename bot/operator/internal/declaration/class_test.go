package declaration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/garamsh/garam/bot/operator/internal/declaration"
)

const (
	memberClass = "class"
	memberSpec  = "spec"
	// standard is the class an earlier garam-server writes where none was chosen, and large another.
	standard = "standard"
	large    = "large"
)

// botOfClass is the Bot mira with a workspace whose template names class, and with none where it is empty.
func botOfClass(class string) map[string]any {
	template := map[string]any{"lifetime": "Bot"}
	if class != "" {
		template[memberClass] = class
	}
	object := bot(watched, "mira")
	spec := object[memberSpec].(map[string]any)
	spec["placement"] = "Shared"
	spec["workspaces"] = []any{map[string]any{memberName: "main", "template": template}}
	return object
}

// spaceOfClass is the Workspace a, whose spec names class.
func spaceOfClass(class string) map[string]any {
	object := space(watched, "a", 2)
	object[memberSpec].(map[string]any)[memberClass] = class
	return object
}

// logBuffer is a log read while the service still writes to it.
type logBuffer struct {
	mu  sync.Mutex
	out bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.out.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.out.String()
}

func outcomeIn(report map[string]any, id string) map[string]any {
	declarations, _ := report["declarations"].([]any)
	for _, d := range declarations {
		if d, _ := d.(map[string]any); d["id"] == id {
			return d
		}
	}
	return nil
}

// definitions has the API server serve interface 1's definitions of 0.17.0, which require a class, where
// classes is true, and those of 0.18.0, which know none, where it is false.
func definitions(h *harness, classes bool) {
	h.objects.mu.Lock()
	defer h.objects.mu.Unlock()
	h.objects.refuse = func(op string, o *unstructured.Unstructured) error {
		encoded, err := json.Marshal(o.Object[memberSpec])
		if err != nil {
			return err
		}
		switch named := strings.Contains(string(encoded), `"class":`); {
		case op == opDelete || named == classes:
			return nil
		case named:
			return apierrors.NewBadRequest(`strict decoding error: unknown field "class"`)
		default:
			return apierrors.NewInvalid(schema.GroupKind{Group: botGroup, Kind: o.GetKind()}, o.GetName(), nil)
		}
	}
}

// A definition before 0.18.0 requires a class and one from it refuses one, so what is written follows the
// definition installed.
func TestRun_AppliesAnEarlierServersClassOnlyWhereTheDefinitionRequiresOne(t *testing.T) {
	for class, classes := range map[string]bool{large: true, "": false} {
		t.Run(fmt.Sprintf("a definition with classes: %t", classes), func(t *testing.T) {
			h := newHarness(t)
			definitions(h, classes)
			h.setIntercept(func(w http.ResponseWriter, r *http.Request, next http.Handler) bool {
				return injectChange(t, botMira, 3, botOfClass(large))(w, r,
					http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if !injectChange(t, spaceA, 1, spaceOfClass(large))(w, r, next) {
							next.ServeHTTP(w, r)
						}
					}))
			})
			service := h.run(h.config())

			h.settled(service, func(s declaration.Status) bool {
				return hasOutcome(botMira, declaration.Applied)(s) && hasOutcome(spaceA, declaration.Applied)(s)
			})
			made, ok := h.objects.get(miraRef)
			require.True(t, ok)
			assert.Equal(t, botOfClass(class)[memberSpec], made.Object[memberSpec])
			made, ok = h.objects.get(ref(watched, "a"))
			require.True(t, ok)
			want := space(watched, "a", 2)
			if class != "" {
				want = spaceOfClass(class)
			}
			assert.Equal(t, want[memberSpec], made.Object[memberSpec])

			require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick,
				"the Bot is given its token")
			sent := h.lastReport(func(r map[string]any) bool { return outcomeIn(r, botMira) != nil })
			assert.Equal(t, map[string]any{"id": botMira, memberGeneration: float64(3), "outcome": "applied"}, outcomeIn(sent, botMira))
		})
	}
}

func TestRun_DropsTheClassOnceTheDefinitionsAreReplacedAndKeepsTheBotsToken(t *testing.T) {
	h := newHarness(t)
	definitions(h, true)
	h.setIntercept(injectChange(t, botMira, 1, botOfClass(standard)))
	service := h.run(h.config())
	h.settled(service, hasOutcome(botMira, declaration.Applied))
	made, _ := h.objects.get(miraRef)
	require.Equal(t, botOfClass(standard)[memberSpec], made.Object[memberSpec])

	definitions(h, false)

	h.objects.signal() // A pass runs every 10 minutes and on any change of an object.
	require.Eventually(t, func() bool {
		made, _ := h.objects.get(miraRef)
		return reflect.DeepEqual(botOfClass("")[memberSpec], made.Object[memberSpec])
	}, eventually, tick)
	h.settled(service, hasOutcome(botMira, declaration.Applied))
	_, ok := service.Bot(watched, "mira")
	assert.True(t, ok)
}

// A refusal for another reason than the class is reported with what the API server said of it.
func TestRun_ReportsWhyAnEarlierServersDeclarationIsRefusedInBothForms(t *testing.T) {
	h := newHarness(t)
	h.objects.refuse = func(string, *unstructured.Unstructured) error {
		return apierrors.NewBadRequest("the reason that has nothing to do with a class")
	}
	h.setIntercept(injectChange(t, botMira, 1, botOfClass(standard)))
	service := h.run(h.config())

	result, _ := outcome(h.settled(service, hasOutcome(botMira, declaration.Invalid)), botMira)
	assert.Contains(t, result.Message, "nothing to do with a class")
}

// What an earlier server's declaration carries beside a class is judged as any other's is.
func TestRun_RefusesWhatElseAnEarlierServersDeclarationCarries(t *testing.T) {
	change := func(object map[string]any, edit func(spec map[string]any)) map[string]any {
		edit(object[memberSpec].(map[string]any))
		return object
	}
	for name, object := range map[string]map[string]any{
		"a pool": change(botOfClass(standard), func(spec map[string]any) { spec["pool"] = "shared" }),
		"a field no release has": change(botOfClass(standard), func(spec map[string]any) {
			spec["workspaces"].([]any)[0].(map[string]any)["template"].(map[string]any)["classes"] = standard
		}),
		"a class on a Bot itself": change(botOfClass(standard), func(spec map[string]any) { spec[memberClass] = standard }),
		"a class that is no name": change(botOfClass(""), func(spec map[string]any) {
			spec["workspaces"].([]any)[0].(map[string]any)["template"].(map[string]any)[memberClass] = map[string]any{"size": large}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.setIntercept(injectChange(t, botMira, 1, object))
			service := h.run(h.config())

			h.settled(service, hasOutcome(botMira, declaration.Invalid))
			assert.Empty(t, h.objects.written(), "DECL-12: nothing of it is applied")
		})
	}
}

// The upgrade of garam-server writes each declaration again without its class, as its next generation, and
// its undoing writes it with one: the object differs in nothing but the generation, which replaces no Pod.
func TestRun_ChangesNothingButTheGenerationWhenTheServerDropsOrPutsBackTheClass(t *testing.T) {
	h := newHarness(t)
	definitions(h, false)
	var mu sync.Mutex
	generation, object := int64(1), botOfClass(standard)
	h.setIntercept(func(w http.ResponseWriter, r *http.Request, next http.Handler) bool {
		mu.Lock()
		defer mu.Unlock()
		return injectChange(t, botMira, generation, object)(w, r, next)
	})
	bare := func() map[string]any {
		made, ok := h.objects.get(miraRef)
		require.True(t, ok)
		made = made.DeepCopy()
		annotations := made.GetAnnotations()
		delete(annotations, "bot.garam.sh/source-generation")
		return map[string]any{"uid": made.GetUID(), "labels": made.GetLabels(), "annotations": annotations, memberSpec: made.Object[memberSpec]}
	}
	var before map[string]any
	for i, class := range []string{standard, "", large} {
		mu.Lock()
		generation, object = int64(i+1), botOfClass(class)
		mu.Unlock()
		// A connector of its own reads the full set, over the object the one before it applied.
		service := h.run(h.config())
		h.settled(service, func(s declaration.Status) bool {
			result, ok := outcome(s, botMira)
			return ok && result.Outcome == declaration.Applied && result.Generation == int64(i+1)
		})
		if before == nil {
			before = bare()
		}
		assert.Equal(t, before, bare(), "class %q", class)
	}
}

func TestRun_LogsAClassWhoseSizesTheWorkspaceDoesNotTake(t *testing.T) {
	for class, logged := range map[string]int{standard: 0, large: 1} {
		t.Run(class, func(t *testing.T) {
			h := newHarness(t)
			h.setIntercept(injectChange(t, botMira, 4, botOfClass(class)))
			var out logBuffer
			cfg := h.config()
			cfg.Log = slog.New(slog.NewJSONHandler(&out, nil))
			h.settled(h.run(cfg), hasOutcome(botMira, declaration.Applied))

			var lines []map[string]any
			for line := range strings.Lines(out.String()) {
				var read map[string]any
				require.NoError(t, json.Unmarshal([]byte(line), &read))
				if read[memberClass] != nil {
					lines = append(lines, read)
				}
			}
			require.Len(t, lines, logged)
			if logged == 1 {
				assert.Equal(t, class, lines[0][memberClass])
				assert.Equal(t, botMira, lines[0]["declaration"])
			}
		})
	}
}
