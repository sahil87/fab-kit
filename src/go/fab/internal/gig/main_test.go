package gig_test

import (
	"os"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// TestMain keeps every test in this package away from the real gig and the real
// ~/.config/gig: PATH is scrubbed of gig, and each test installs its own fake.
func TestMain(m *testing.M) { os.Exit(gigtest.Main(m)) }
