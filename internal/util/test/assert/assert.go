package assert

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func True(t *testing.T, value bool) {
	t.Helper()
	if !value {
		t.Errorf("Expected to be true")
	}
}

func False(t *testing.T, value bool) {
	t.Helper()
	if value {
		t.Errorf("Expected to be false")
	}
}

func Nil(t *testing.T, value any) {
	t.Helper()
	if !isNil(value) {
		t.Errorf("Expected `%v` (type %v) to be nil", value, reflect.TypeOf(value))
	}
}

func NotNil(t *testing.T, value any) {
	t.Helper()
	if isNil(value) {
		t.Errorf("Expected `%v` (type %v) to not be nil", value, reflect.TypeOf(value))
	}
}

func isNil(value any) bool {
	return value == nil ||
		(reflect.ValueOf(value).Kind() == reflect.Pointer && reflect.ValueOf(value).IsNil())
}

func Equal(t *testing.T, actual, expected any) {
	t.Helper()
	if !reflect.DeepEqual(actual, expected) && !cmp.Equal(actual, expected) {
		t.Errorf("Received (type %v):\n% #v", reflect.TypeOf(actual), actual)
		t.Errorf("\n---\n")
		t.Errorf("But expected (type %v):\n% #v", reflect.TypeOf(expected), expected)
		t.Errorf("\n---\n")
		t.Errorf("Diff (-expected +actual):\n%s", cmp.Diff(expected, actual))
	}
}

func NotEqual(t *testing.T, actual, other any) {
	t.Helper()
	if reflect.DeepEqual(actual, other) || cmp.Equal(actual, other) {
		t.Errorf("Received (type %v):\n% #v", reflect.TypeOf(actual), actual)
		t.Errorf("\n---\n")
		t.Errorf("Expected to be different from (type %v):\n% #v", reflect.TypeOf(other), other)
		t.Errorf("\n---\n")
	}
}

func Err(t *testing.T, err error, expected string) {
	t.Helper()
	switch {
	case err == nil:
		t.Errorf("Expected error `%v`, received nil", expected)
	case !strings.Contains(err.Error(), expected):
		t.Errorf("Expected error `%v`, received `%v`", expected, err.Error())
	}
}
