package shelltoken_test

import (
	"testing"

	"github.com/sni/shelltoken"
)

func BenchmarkParseShort(b *testing.B) {
	tst := `"test" some more ' test test test 123'`

	b.ReportAllocs()

	for range b.N {
		if _, _, err := shelltoken.SplitLinux(tst); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseLong(b *testing.B) {
	tst := `"test" some more ' test test test 123'`
	for range 10 {
		tst += tst
	}

	b.ReportAllocs()

	for range b.N {
		if _, _, err := shelltoken.SplitLinux(tst); err != nil {
			b.Fatal(err)
		}
	}
}
