package store

func LoadSnapshots(s *Store) []map[string]any {
	if s == nil {
		return nil
	}
	snaps, st := s.Snapshots()
	if st != StateOK {
		return nil
	}
	return snaps
}
