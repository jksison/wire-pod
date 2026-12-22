package vars

import "testing"

func TestEnvBoolSetting(t *testing.T) {
	cases := []struct {
		in   string
		set  bool
		want bool
	}{
		{"", false, false},
		{"true", true, true},
		{"TRUE", true, true},
		{"1", true, true},
		{"false", true, false},
		{"0", true, false},
		{"garbage", true, false},
	}
	for _, c := range cases {
		set, val := EnvBoolSetting(c.in)
		if set != c.set || val != c.want {
			t.Errorf("EnvBoolSetting(%q) = (%v, %v), want (%v, %v)", c.in, set, val, c.set, c.want)
		}
	}
}
