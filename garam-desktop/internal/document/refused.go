package document

// Refused is a refusal a Cowork answered, with the HTTP status that
// names it. The screens tell refusals apart by that status and by the
// code the error in Err carries (ADR-0377).
type Refused struct {
	Status int
	Err    error
}

// Error implements error with the refusal's own words.
func (r *Refused) Error() string { return r.Err.Error() }

// Unwrap answers the refusal, whose kind and code it keeps.
func (r *Refused) Unwrap() error { return r.Err }
