package klipy_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestKlipy(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Klipy Suite")
}
