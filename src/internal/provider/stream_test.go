package provider

import (
	"reflect"
	"strings"
	"testing"
)

func TestReadSSEPreservesData(t *testing.T) {
	input := ":keepalive\r\nevent: first\r\ndata:  leading space\r\ndata: second line\r\n\r\ndata: [DONE]\n\n"
	var got [][2]string
	err := readSSE(strings.NewReader(input), func(name string, data []byte) error {
		got = append(got, [2]string{name, string(data)})
		return nil
	})
	want := [][2]string{{"first", " leading space\nsecond line"}, {"", "[DONE]"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("events: %q, %v", got, err)
	}
}
