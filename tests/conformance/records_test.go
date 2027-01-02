package conformance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states"
)

// A record the line keeps on an issue, as a case gives it: the case
// states the fields that matter to it, by the names the record has on a
// forge, in a comment of the simulated forge —
//
//	comments:
//	  - line-record: {state: ready, body: 8a828a06be19, hops: 1}
//	  - body: "**workline's line** blocks this issue."
//	    line-record: {state: blocked, hops: 9, why: 9 state steps}
//
// — and the engine's own writer writes the record (states.RecordMarker),
// its version and every field it always writes with it: a field the
// engine adds to every record reaches every case with no edit. The
// comment is its `body`, when it states one, a blank line, the record,
// and the line's sticky marker.
//
// A record the engine would not write stays the comment's raw text: one
// of another version, a damaged one, one with a field the engine does
// not have. Those cases test how a record is read, and say so.

// lineSticky ends the comment that holds the line's record.
var lineSticky = forge.Marker("sticky=line/state")

// writeRecords replaces, in a forge's state as a case gives it, each
// comment that states a record by the comment holding it. A comment left
// with its body alone is that text, as a case writes one. A comment's
// other keys are the simulated forge's, which reads a comment leniently:
// one it does not read, a record's key misspelt among them, fails here.
func writeRecords(state map[string]any) error {
	for _, kind := range []string{"issues", "merge-requests"} {
		items, _ := state[kind].([]any)
		for _, it := range items {
			item, _ := it.(map[string]any)
			comments, _ := item["comments"].([]any)
			for i, c := range comments {
				comment, keyed := c.(map[string]any)
				if !keyed {
					continue
				}
				where := fmt.Sprintf("%s: %v: comment %d", kind, item["id"], i+1)
				fields, stated := comment["line-record"]
				if stated {
					text, err := lineRecord(fields)
					if err != nil {
						return fmt.Errorf("%s: line-record: %v", where, err)
					}
					switch said := comment["body"].(type) {
					case nil:
					case string:
						text = said + "\n\n" + text
					default:
						return fmt.Errorf("%s: body: %v, want a text", where, said)
					}
					delete(comment, "line-record")
					comment["body"] = text
				}
				data, err := json.Marshal(comment)
				if err != nil {
					return fmt.Errorf("%s: %v", where, err)
				}
				dec := json.NewDecoder(bytes.NewReader(data))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&forge.Note{}); err != nil {
					return fmt.Errorf("%s: %v", where, err)
				}
				if stated && len(comment) == 1 {
					comments[i] = comment["body"]
				}
			}
		}
	}
	return nil
}

// lineRecord is the line's record of the fields a case states, as the
// engine writes it, then its sticky marker. The fields are read by the
// engine's own type, strictly: one it does not have fails. So does one
// the record written does not hold as stated — a zero or an empty value
// the engine leaves out, a name spelt in capitals —, and a record with
// no field stated: what a case states is what the engine reads back.
func lineRecord(fields any) (string, error) {
	stated, err := json.Marshal(fields)
	if err != nil {
		return "", err
	}
	var r states.Record
	dec := json.NewDecoder(bytes.NewReader(stated))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		var wrong *json.UnmarshalTypeError
		if errors.As(err, &wrong) && wrong.Type.Kind() == reflect.String {
			return "", fmt.Errorf("%v: a text YAML reads as a %s; quote it", err, wrong.Value)
		}
		return "", err
	}
	if r.V != 0 {
		return "", errors.New("`v` is the engine's to write; a record of another version is the comment's raw text")
	}
	marker := states.RecordMarker(r)
	var want, wrote map[string]any
	_ = json.Unmarshal(stated, &want)
	if err := json.Unmarshal([]byte(marker[strings.Index(marker, "{"):strings.LastIndex(marker, "}")+1]), &wrote); err != nil {
		return "", fmt.Errorf("the record written does not read: %v", err)
	}
	if len(want) == 0 {
		return "", errors.New("no field stated")
	}
	for name, value := range want {
		if got, held := wrote[name]; !held || !reflect.DeepEqual(got, value) {
			return "", fmt.Errorf("`%s: %v` is stated, and the record the engine writes does not hold it so (%s): a zero or an empty value it leaves out, or a name spelt another way", name, value, marker)
		}
	}
	return marker + "\n" + lineSticky, nil
}
