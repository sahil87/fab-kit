package setupcheck

import (
	"os"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// TestMain keeps the doctor's probes away from the real gig: PATH is scrubbed of
// every gig binary, and tests that need an answer install a fake.
func TestMain(m *testing.M) { os.Exit(gigtest.Main(m)) }
