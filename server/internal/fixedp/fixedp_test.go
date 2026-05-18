package fixedp

import "testing"

func TestFromIntAndBack(t *testing.T) {
	if FromInt(3).ToInt() != 3 {
		t.Fatal("3 round-trip failed")
	}
	if FromInt(-7).ToInt() != -7 {
		t.Fatal("-7 round-trip failed")
	}
}

func TestMulTruncatesTowardZero(t *testing.T) {
	a := Fixed(0x18000) // 1.5
	if got := a.Mul(a); got != 0x24000 {
		t.Fatalf("1.5*1.5: want 0x24000 got %#x", int32(got))
	}
}

func TestDivInvertsMul(t *testing.T) {
	if FromInt(6).Div(FromInt(2)).ToInt() != 3 {
		t.Fatal("6/2 != 3")
	}
}
