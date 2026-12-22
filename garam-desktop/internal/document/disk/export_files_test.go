package disk

// SetFree makes s take its disk to have free bytes of room.
func SetFree(s *Store, free uint64) {
	s.free = func(string) (uint64, error) { return free, nil }
}
