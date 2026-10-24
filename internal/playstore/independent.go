package playstore

// UseIndependent validates every independent record before disconnecting the
// database adapter. It never executes Android commands or invents missing data.
func (s *Service) UseIndependent() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.Load(); err != nil {
		return err
	}
	s.Records = nil
	return nil
}
