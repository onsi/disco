package gifsearch_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestGifsearch(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Gifsearch Suite")
}
