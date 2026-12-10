package tests

import (
	"fmt"
	"testing"
)

func TestCount(t *testing.T) {
	count++
	fmt.Println(Count())
}
