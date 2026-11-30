package operations

import "sort"

type CompleteService struct{}

func NewCompleteService() OperationService { return &CompleteService{} }

func (s *CompleteService) Process(options ServiceOptions, _ ServiceArgs) error {
	m, err := options.CompletionManagerFactory()
	if err != nil {
		return err
	}
	entries, err := m.List()
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, entry := range entries {
		seen[entry.Ref] = true
		seen[entry.Branch] = true
	}
	candidates := make([]string, 0, len(seen))
	for candidate := range seen {
		if candidate != "" {
			candidates = append(candidates, candidate)
		}
	}
	sort.Strings(candidates)
	for _, candidate := range candidates {
		options.UI.Infof("%s\n", candidate)
	}
	return nil
}
