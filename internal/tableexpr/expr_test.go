package tableexpr

import "testing"

func TestCompile(t *testing.T) {
	l, e := New([]string{"LINE(at, n) = at + COMPACT_SIZE_LEN(n)", "A(x)= LINE(x, LE(1,2)) + IF(x==0,0,BYTE(x-1))"})
	if e != nil {
		t.Fatal(e)
	}
	read, e := l.Compile("A(base)", map[string]int{"base": 0})
	if e != nil {
		t.Fatal(e)
	}
	r := Row{Raw: []byte{2, 253, 0}}
	for i, v := range []uint64{3, 6} {
		r.V[0] = uint64(i)
		if read(&r) != v || r.Err != nil {
			t.Fatal(i, v, read(&r), r.Err)
		}
	}
	for _, s := range []string{"BYTE(3)", "0 - 1", "3/0", "LE(0,9)", "LE(2,2)", "COMPACT_SIZE(1)", "COMPACT_SIZE(3)", "18446744073709551615 + 1", "18446744073709551615 * 2"} {
		f, e := l.Compile(s, nil)
		if e != nil {
			t.Fatal(s, e)
		}
		r.Err = nil
		f(&r)
		if r.Err == nil {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"unknown", "os.Exit(1)", "A(2,3)", "nil", "1.2", "a[1]", "BYTE(-1)", "010", "0b110", "COMPACT_SIZE()"} {
		if _, e := l.Compile(s, nil); e == nil {
			t.Fatal(s)
		}
	}
	for _, s := range [][]string{{"X(a)=X(a)"}, {"X(a)=Y(a)", "Y(a)=X(a)"}, {"F(a,a)=a"}, {"IF(a)=a"}, {"A(x)=x", "A(y)=y"}} {
		if _, e := New(s); e == nil {
			t.Fatal(s)
		}
	}
}
