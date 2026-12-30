package macaccess

import "testing"

func TestKinds_CanEachBeReadAndChangedInTheSettings(t *testing.T) {
	t.Parallel()
	for _, k := range Kinds {
		if _, ok := native[k]; !ok {
			t.Errorf("%s: the Mac is asked nothing", k)
		}
		if k.Settings("com.example") == "" {
			t.Errorf("%s: no page in the settings", k)
		}
	}
}

func TestGet_TellsAboutTheMicrophoneWithoutAsking(t *testing.T) {
	t.Parallel()
	if got := Microphone.Get(); got != Unasked && got != Denied && got != Given {
		t.Errorf("microphone = %q, want one of the three answers", got)
	}
}

func TestAnUnknownKind_AsksAndOpensNothing(t *testing.T) {
	t.Parallel()
	k := Kind("else")
	k.Ask() // comes back at once
	if k.Get() != Unknown || k.Settings("x") != "" {
		t.Errorf("an unknown kind = %q, %q, want nothing", k.Get(), k.Settings("x"))
	}
}
