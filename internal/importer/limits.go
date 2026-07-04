package importer

// Per-job download budget registry — the ONE shared byte budget that spans a
// job's fetch AND import phases (audit hardening: not a fresh cap per phase).
// Keyed by workspace since exactly one job runs per workspace at a time, so a
// new job naturally replaces any stale entry (bounding the map to one per
// workspace). The process-wide job / decode semaphores live on Service (New).

// setBudget gives the workspace's NEW job a fresh shared download budget,
// replacing any stale one left by an abandoned preview. budgetFor then returns
// this same object to BOTH the fetch and import phases, so a job's total
// download is capped ONCE. dropBudget clears it on a terminal state.
func (s *Service) setBudget(workspaceID string) {
	s.mu.Lock()
	s.budgets[workspaceID] = newByteBudget(jobByteCap)
	s.mu.Unlock()
}

// budgetFor returns the workspace job's shared budget, creating one if absent
// (post-restart safety for a job resumed without a prior setBudget).
func (s *Service) budgetFor(workspaceID string) *byteBudget {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.budgets[workspaceID]
	if b == nil {
		b = newByteBudget(jobByteCap)
		s.budgets[workspaceID] = b
	}
	return b
}

func (s *Service) dropBudget(workspaceID string) {
	s.mu.Lock()
	delete(s.budgets, workspaceID)
	s.mu.Unlock()
}
