package httpx

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/apperr"
)

// fuzzBody is a request body with every kind of field the endpoints
// decode: text, numbers, lists, nested objects and raw JSON.
type fuzzBody struct {
	Name  string          `json:"name"`
	Age   int             `json:"age"`
	ID    uint64          `json:"id"`
	Tags  []string        `json:"tags"`
	Flag  *bool           `json:"flag"`
	Inner struct{ X int } `json:"inner"`
	Raw   []byte          `json:"raw"`
}

// FuzzDecodeJSON sends arbitrary bodies through the decoder every JSON
// endpoint shares. It must not panic, and every failure must be the
// client-safe 400, never an error that would become a 500.
func FuzzDecodeJSON(f *testing.F) {
	for _, seed := range []string{
		`{"name":"a","age":25,"tags":["x"],"flag":true,"inner":{"X":1}}`,
		``, `{`, `null`, `[]`, `"x"`, `1e999`, `{"age":"25"}`, `{"id":-1}`, `{"id":18446744073709551616}`,
		`{"raw":"!!"}`, `{"name":"\u0000\ud800"}`, strings.Repeat(`[`, 20000), "\xff\xfe{}",
		`{"name":"a"} trailing`, `{"name":"a","name":"b"}`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		_, err := DecodeJSON[fuzzBody](httptest.NewRecorder(), req)
		if err == nil {
			return
		}
		if e, ok := apperr.As(err); !ok || e.Kind != apperr.Invalid {
			t.Fatalf("decode error %v is not a client error", err)
		}
	})
}

// The body cap holds however the bytes arrive.
func TestDecodeJSONRefusesBodiesOverTheCap(t *testing.T) {
	body := `{"name":"` + strings.Repeat("a", maxJSONBody) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if _, err := DecodeJSON[fuzzBody](httptest.NewRecorder(), req); !errors.Is(err, errBadBody) {
		t.Fatalf("a body over 1 MiB: %v, want errBadBody", err)
	}
}
