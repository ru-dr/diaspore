package workload

import (
	"encoding/json"
	"reflect"
	"testing"
)

func str(s string) *string { return &s }

// TestFormatsMatchADR checks every example in ADR 0021 against the Go types,
// both ways, so the ADR and the code cannot drift apart.
func TestFormatsMatchADR(t *testing.T) {
	cases := []struct {
		name string
		v    any // pointer to the value
		json string
	}{
		{"put request", &Request{Op: OpPut, Req: 7, Key: "x", Value: str("5")},
			`{"op":"put","req":7,"key":"x","value":"5"}`},
		{"get request", &Request{Op: OpGet, Req: 8, Key: "x"},
			`{"op":"get","req":8,"key":"x"}`},
		{"put_ok", &Reply{Op: ReplyPutOK, Req: 7},
			`{"op":"put_ok","req":7}`},
		{"get_ok", &Reply{Op: ReplyGetOK, Req: 8, Value: str("5")},
			`{"op":"get_ok","req":8,"value":"5"}`},
		{"get_ok missing key", &Reply{Op: ReplyGetOK, Req: 8},
			`{"op":"get_ok","req":8}`},
		{"error", &Reply{Op: ReplyError, Req: 7, Reason: "not primary"},
			`{"op":"error","req":7,"reason":"not primary"}`},
		{"ok put entry", &Entry{Client: "c1", Node: "n1", Req: 7, Op: OpPut, Key: "x", Value: str("5"), Start: 1250, End: 21250, Outcome: OK},
			`{"client":"c1","node":"n1","req":7,"op":"put","key":"x","value":"5","start":1250,"end":21250,"outcome":"ok"}`},
		{"unknown get entry", &Entry{Client: "c2", Node: "n3", Req: 1, Op: OpGet, Key: "x", Start: 5000, End: 505000, Outcome: Unknown},
			`{"client":"c2","node":"n3","req":1,"op":"get","key":"x","value":null,"start":5000,"end":505000,"outcome":"unknown"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := json.Marshal(c.v)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != c.json {
				t.Errorf("marshal = %s\nwant      %s", got, c.json)
			}

			back := reflect.New(reflect.TypeOf(c.v).Elem()).Interface()
			if err := json.Unmarshal([]byte(c.json), back); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if !reflect.DeepEqual(back, c.v) {
				t.Errorf("unmarshal = %+v, want %+v", back, c.v)
			}
		})
	}
}
