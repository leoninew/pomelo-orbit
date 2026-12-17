package envfile

import (
	"reflect"
	"testing"
)

func TestCodecPreservesLiteralValues(t *testing.T) {
	values := map[string]string{
		"EMPTY": "", "ZERO": "0012", "BOOL": "false", "DOLLAR": "${SECRET} $HOME",
		"QUOTES": "'quoted' and \"double\"", "PATH": " C:\\folder\\ ", "TRAILING": "C:\\folder\\",
		"MULTILINE": "line one\nline two\r\n", "COMMENT": "value # literal",
		"ESCAPES": "\x01\t\b\f", "UNICODE": "\u4e2d\u6587 \U0001f600\u2028",
	}
	content, err := Encode(values)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(content)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(values, decoded) {
		t.Fatalf("round-trip changed values: %#v", decoded)
	}
	decoded, err = Decode([]byte("# comment\nexport KEY=\"value\" # comment\nLITERAL='${HOME}'\nRAW=${HOME}\n"))
	if err != nil || decoded["KEY"] != "value" || decoded["LITERAL"] != "${HOME}" || decoded["RAW"] != "${HOME}" {
		t.Fatalf("decode = %#v, %v", decoded, err)
	}
}

func TestCodecHandlesBOMAndRejectsInvalidKeysAndSyntax(t *testing.T) {
	decoded, err := Decode(append([]byte{0xef, 0xbb, 0xbf}, []byte("VALID_KEY=hello\n")...))
	if err != nil || decoded["VALID_KEY"] != "hello" {
		t.Fatalf("BOM decode = %#v, %v", decoded, err)
	}
	if _, err := Encode(map[string]string{"1INVALID": "val"}); err == nil {
		t.Fatal("expected Encode to reject invalid ENV key")
	}
	if _, err := Decode([]byte("1INVALID=val\n")); err == nil {
		t.Fatal("expected Decode to reject invalid ENV key")
	}
	if _, err := Decode([]byte("KEY=\"unterminated\n")); err == nil {
		t.Fatal("expected Decode to reject malformed assignment")
	}
}
