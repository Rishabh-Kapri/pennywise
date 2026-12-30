package tools

import (
	"bytes"
	"encoding/json"
	"io"
)

// minTableRows is the shortest list worth a header.
const minTableRows = 3

// compact rewrites the lists in a JSON answer as columns and rows, which says
// each field's name once. 25 transactions take half the tokens. A model at home
// has a small window, and spends a token on every digit and quote.
func compact(data []byte) ([]byte, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	value, err := readOrdered(d)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = writeOrdered(&out, value)
	return out.Bytes(), err
}

type field struct {
	name  string
	value any
}

// object keeps the order of its fields, which a map would lose.
type object []field

func readOrdered(d *json.Decoder) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		out := object{}
		for d.More() {
			name, err := d.Token()
			if err != nil {
				return nil, err
			}
			value, err := readOrdered(d)
			if err != nil {
				return nil, err
			}
			out = append(out, field{name.(string), value})
		}
		_, err = d.Token()
		return out, err
	case json.Delim('['):
		out := []any{}
		for d.More() {
			value, err := readOrdered(d)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		_, err = d.Token()
		return table(out), err
	}
	return token, nil
}

// table is list as columns and rows, or list itself when it isn't made of
// enough objects.
func table(list []any) any {
	if len(list) < minTableRows {
		return list
	}
	at := map[string]int{}
	columns := []any{}
	for _, item := range list {
		row, ok := item.(object)
		if !ok {
			return list
		}
		for _, f := range row {
			if _, seen := at[f.name]; !seen {
				at[f.name] = len(columns)
				columns = append(columns, f.name)
			}
		}
	}
	rows := make([]any, len(list))
	for i, item := range list {
		cells := make([]any, len(columns))
		for c := range cells {
			cells[c] = "" // the field was left out
		}
		for _, f := range item.(object) {
			cells[at[f.name]] = f.value
		}
		rows[i] = cells
	}
	return object{{"columns", columns}, {"rows", rows}}
}

func writeOrdered(w *bytes.Buffer, value any) error {
	switch v := value.(type) {
	case object:
		w.WriteByte('{')
		for i, f := range v {
			if i > 0 {
				w.WriteByte(',')
			}
			if err := writeScalar(w, f.name); err != nil {
				return err
			}
			w.WriteByte(':')
			if err := writeOrdered(w, f.value); err != nil {
				return err
			}
		}
		w.WriteByte('}')
		return nil
	case []any:
		w.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				w.WriteByte(',')
			}
			if err := writeOrdered(w, item); err != nil {
				return err
			}
		}
		w.WriteByte(']')
		return nil
	}
	return writeScalar(w, value)
}

// writeScalar leaves & < and > as they are: a model reads "\\u0026" badly.
func writeScalar(w io.Writer, value any) error {
	var one bytes.Buffer
	e := json.NewEncoder(&one)
	e.SetEscapeHTML(false)
	if err := e.Encode(value); err != nil {
		return err
	}
	_, err := w.Write(bytes.TrimRight(one.Bytes(), "\n"))
	return err
}

// listLength reads how many entries a list in an answer had, in either shape.
type listLength int

func (n *listLength) UnmarshalJSON(data []byte) error {
	var list []json.RawMessage
	if json.Unmarshal(data, &list) != nil {
		var t struct {
			Rows []json.RawMessage `json:"rows"`
		}
		if err := json.Unmarshal(data, &t); err != nil {
			return err
		}
		list = t.Rows
	}
	*n = listLength(len(list))
	return nil
}
