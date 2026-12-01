// Package jsoncompat preserves the module's existing JSON stream contracts.
package jsoncompat

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"io"
)

// Write emits one complete value and newline in one writer call.
func Write(out io.Writer, value any, indent string) error {
	options := json.DefaultOptionsV1()
	if indent != "" {
		options = jsonv2.JoinOptions(options, jsontext.WithIndent(indent))
	}
	raw, err := jsonv2.Marshal(value, options)
	if err != nil {
		return err
	}
	_, err = out.Write(append(raw, '\n'))
	return err
}

// NewDecoder reads one value at a time, retaining trailing input for callers.
func NewDecoder(in io.Reader) *Decoder {
	// Hide bytes.Buffer optimizations so appending after Decode remains valid.
	return &Decoder{decoder: jsontext.NewDecoder(struct{ io.Reader }{in}), options: json.DefaultOptionsV1()}
}

// Decoder stages a complete value before legacy-compatible typed mutation.
type Decoder struct {
	decoder *jsontext.Decoder
	options jsonv2.Options
	err     error
}

// DisallowUnknownFields preserves the strict descriptor acceptance boundary.
func (d *Decoder) DisallowUnknownFields() {
	d.options = jsonv2.JoinOptions(d.options, jsonv2.RejectUnknownMembers(true))
}

// Decode retains first-value framing, sticky read failures and legacy errors.
func (d *Decoder) Decode(value any) error {
	if d.err != nil {
		return d.err
	}
	var raw json.RawMessage
	if err := jsonv2.UnmarshalDecode(d.decoder, &raw, json.DefaultOptionsV1()); err != nil {
		// Like the original Decoder, truncated framing reports unexpected EOF;
		// ordinary syntax, reader identity and offsets retain native legacy errors.
		if err.Error() == "unexpected end of JSON input" {
			err = io.ErrUnexpectedEOF
		}
		d.err = err
		return err
	}
	return jsonv2.Unmarshal(raw, value, d.options)
}
