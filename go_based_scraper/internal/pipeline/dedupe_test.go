package pipeline

import "testing"

func TestDedupeCandidates(t *testing.T) {
	in := []string{
		"https://cmsac.edu.bd",
		"http://cmsac.edu.bd/",
		"https://www.cmsac.edu.bd",
		"https://cmsac.edu.bd?utm_source=x",
		"https://iccit2027.buet.ac.bd/cfp",
	}
	got := dedupeCandidates(in, nil)
	if len(got) != 2 {
		t.Fatalf("dedupeCandidates kept %d, want 2: %v", len(got), got)
	}
	if got[0] != "https://cmsac.edu.bd" {
		t.Errorf("first = %q, want the original form", got[0])
	}
}
