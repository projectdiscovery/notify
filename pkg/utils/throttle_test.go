package utils

import (
	"net/http"
	"testing"
	"time"
)

func TestThrottledTransportBaseAndWithBase(t *testing.T) {
	first := http.DefaultTransport
	second := &http.Transport{}

	throttled, ok := NewThrottledTransport(time.Second, 10, first).(*ThrottledTransport)
	if !ok {
		t.Fatal("NewThrottledTransport did not return a *ThrottledTransport")
	}
	if throttled.Base() != first {
		t.Fatal("Base did not return the wrapped transport")
	}

	replaced := throttled.WithBase(second)
	if replaced == throttled {
		t.Fatal("WithBase returned the original transport")
	}
	if replaced.Base() != second {
		t.Fatal("WithBase did not replace the base transport")
	}
	if throttled.Base() != first {
		t.Fatal("WithBase mutated the original transport")
	}
}
