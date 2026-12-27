package remote

import "maps"

// Arrivals is what a device knows of the kept numbers of one sender. It
// is stored in the transaction that stores what an envelope did.
type Arrivals struct {
	// Through is the highest number up to which every one is used or has
	// ended. It is what the device's own words carry as received.
	Through int64 `json:"through"`
	// Used holds the message ID of each number that was used.
	Used map[int64]RandomID `json:"used"`
	// Ended holds the numbers above Through that ended.
	Ended map[int64]bool `json:"ended"`
	// Highest is the highest number there is known to be.
	Highest int64 `json:"highest"`
}

// Take notes an opened kept word. again says that it was taken before,
// so it gets the same receipt and nothing is done. With ErrIDUsed the
// number is used all the same. The other errors use none.
func (a *Arrivals) Take(number int64, id RandomID) (again bool, err error) {
	if before, ok := a.Used[number]; ok {
		if before != id {
			return false, ErrNumberUsed
		}
		return true, nil
	}
	if number <= a.Through || a.Ended[number] {
		return false, ErrEnded
	}
	for _, other := range a.Used {
		if other == id {
			err = ErrIDUsed
		}
	}
	if a.Used == nil {
		a.Used = map[int64]RandomID{}
	}
	a.Used[number] = id
	a.move(number)
	return false, err
}

// End notes a number whose head came without its body.
func (a *Arrivals) End(number int64) {
	if _, used := a.Used[number]; used || number <= a.Through {
		return
	}
	if a.Ended == nil {
		a.Ended = map[int64]bool{}
	}
	a.Ended[number] = true
	a.move(number)
}

// Oldest notes the lowest number the sender still keeps. What is lower
// and never came has ended. A lower value than before changes nothing.
func (a *Arrivals) Oldest(number int64) {
	if number-1 > a.Through {
		a.Through = number - 1
	}
	a.move(number - 1)
}

func (a *Arrivals) move(known int64) {
	a.Highest = max(a.Highest, known)
	for {
		_, used := a.Used[a.Through+1]
		if !used && !a.Ended[a.Through+1] {
			break
		}
		a.Through++
	}
	maps.DeleteFunc(a.Ended, func(number int64, _ bool) bool { return number <= a.Through })
}

// Missing are the numbers to ask for again, at most limit of them.
func (a *Arrivals) Missing(limit int) []int64 {
	var missing []int64
	for number := a.Through + 1; number <= a.Highest && len(missing) < limit; number++ {
		if _, used := a.Used[number]; !used && !a.Ended[number] {
			missing = append(missing, number)
		}
	}
	return missing
}
