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

func TestSqrt(t *testing.T) {
	if got := Sqrt(FromInt(16)); got.ToInt() != 4 {
		t.Fatalf("sqrt(16): want 4 got %d", got.ToInt())
	}
	if got := Sqrt(FromInt(2)); got <= FromInt(1) || got >= FromInt(2) {
		t.Fatalf("sqrt(2) should be between 1 and 2, got raw %d", int32(got))
	}
	if Sqrt(FromInt(0)) != 0 {
		t.Fatal("sqrt(0) must be 0")
	}
}
