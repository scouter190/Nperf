package probe

import (
	"reflect"
	"testing"
)

func TestFallbackPortsOrder(t *testing.T) {
	cases := map[int][]int{
		5300: {5300, 445, 135, 139, 80, 443, 22, 3389, 53, 62078},
		5301: {5301, 5300, 445, 135, 139, 80, 443, 22, 3389, 53, 62078},
		445:  {445, 5300, 135, 139, 80, 443, 22, 3389, 53, 62078},
	}
	for first, want := range cases {
		if got := FallbackPorts(first); !reflect.DeepEqual(got, want) {
			t.Errorf("first=%d: %v, esperado %v", first, got, want)
		}
	}
}
