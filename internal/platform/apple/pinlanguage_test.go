//go:build darwin

package apple

import "testing"

// The languages a bundle's AppleLanguages holds are the user's own when
// they are not the single language a pin wrote.
func TestUserLangsTellsTheUsersFromAPin(t *testing.T) {
	for _, c := range []struct {
		pinned, chosen string
		count          int
		want           bool
	}{
		{"", "", 0, false},       // no AppleLanguages at all
		{"", "zh-Hans", 1, true}, // a per-app choice, never pinned
		{"", "en", 2, true},      // a per-app choice of several
		{"en", "en", 1, false},   // the pin itself
		{"en", "fr", 1, true},    // changed in Settings while pinned
		{"en", "en", 2, true},    // Settings' list while pinned
		{"en", "", 0, false},     // the pin's key gone, nothing to keep
	} {
		if got := userLangs(c.pinned, c.chosen, c.count); got != c.want {
			t.Errorf("userLangs(%q, %q, %d) = %v, want %v", c.pinned, c.chosen, c.count, got, c.want)
		}
	}
}

// A pin is intact while AppleLanguages holds the pinned language alone.
func TestPinIntactNeedsThePinnedLanguageAlone(t *testing.T) {
	for _, c := range []struct {
		pinned, chosen string
		count          int
		want           bool
	}{
		{"en", "en", 1, true},
		{"en", "en", 2, false}, // the user added a language in Settings
		{"en", "fr", 1, false}, // the user changed it in Settings
		{"", "", 1, false},     // nothing pinned
		{"en", "en", 0, false}, // AppleLanguages gone
	} {
		if got := pinIntact(c.pinned, c.chosen, c.count); got != c.want {
			t.Errorf("pinIntact(%q, %q, %d) = %v, want %v", c.pinned, c.chosen, c.count, got, c.want)
		}
	}
}

// pinPlanFor decides the whole pin and unpin: pinning keeps the user's
// own AppleLanguages before overwriting them, and the unpin gives the
// saved ones back only while the pin is intact.
func TestPinPlanForDecidesTheWriteAndTheUnpin(t *testing.T) {
	for _, c := range []struct {
		name                 string
		lang, pinned, chosen string
		count                int
		want                 pinPlan
	}{
		{"pin over a per-app choice keeps it", "en", "", "zh-Hans", 1,
			pinPlan{write: true, keep: true}},
		{"pin with nothing keeps nothing", "en", "", "", 0,
			pinPlan{write: true}},
		{"re-pin while pinned keeps the first save", "de", "en", "en", 1,
			pinPlan{write: true}},
		{"same pin is a no-op", "en", "en", "en", 1,
			pinPlan{}},
		{"unpin restores the saved languages", "", "en", "en", 1,
			pinPlan{restore: true}},
		{"unpin with none saved still takes the key off", "", "en", "en", 1,
			pinPlan{restore: true}},
		{"unpin leaves a Settings change", "", "en", "fr", 1,
			pinPlan{leave: true}},
		{"unpin leaves a list opening with the pin", "", "en", "en", 2,
			pinPlan{leave: true}},
		{"unpin takes the key off when AppleLanguages is gone", "", "en", "", 0,
			pinPlan{remove: true}},
		{"no pin means no unpin", "", "", "zh-Hans", 1,
			pinPlan{}},
	} {
		if got := pinPlanFor(c.lang, c.pinned, c.chosen, c.count); got != c.want {
			t.Errorf("%s: pinPlanFor(%q, %q, %q, %d) = %+v, want %+v",
				c.name, c.lang, c.pinned, c.chosen, c.count, got, c.want)
		}
	}
}
