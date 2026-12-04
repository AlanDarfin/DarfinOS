package packages

// These data types are shared by the resolver, coordinator and frontend.
// Provider selections are identities, not commands or authorization.
type ProviderCandidate struct {Repository, Name, Version string}
type ProviderRequirement struct {Dependency string; Candidates []ProviderCandidate}
type ProviderSelection struct {Dependency, Repository, Name, Version string}
