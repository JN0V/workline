package record

// ObsoleteDays is how long an announcement waits, in days, when the
// role's settings do not say.
const ObsoleteDays = 7

// DefaultExempt are the labels that keep an issue from being announced
// obsolete, when the role's settings do not say.
var DefaultExempt = []string{"pinned", "security"}

// DateLayout is how an announcement's date is written.
const DateLayout = "2006-01-02"

// Delay reads close-obsolete's delay; ObsoleteDays when it is not set.
func (s Setting) Delay() int {
	if s.Days == nil {
		return ObsoleteDays
	}
	return max(*s.Days, 0)
}

// ExemptLabels reads close-obsolete's exempt labels; DefaultExempt when not set.
func (s Setting) ExemptLabels() []string {
	if s.Exempt == nil {
		return DefaultExempt
	}
	return s.Exempt
}

// NotPlanned is the reason of a closing the role proposes as not worth
// doing: always proposed, a person's yes closing it, never
// done by the role whatever the project sets.
const NotPlanned = "not-planned"
