package cloud

import "testing"

func TestDirectParts(t *testing.T) {
	good := "https://cpats01.115.com/a.ts?temporary=1"
	if !directPart(good) {
		t.Fatal("正常分片被拒绝")
	}
	for _, u := range []string{"https://115.com/a", "https://webapi.115.com/a", "https://cpats01.115.com.evil.org/", "https://cpats01.115.com:123/a", "http://cpats01.115.com/a", "https://x@cpats01.115.com/a"} {
		if directPart(u) {
			t.Fatal(u)
		}
	}
}
