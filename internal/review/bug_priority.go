package review

import "slices"

// BugPriority records the user impact of a confirmed hypothesis.
type BugPriority string

// Bug priorities from lowest to highest impact.
const (
	BugPriorityLow      BugPriority = "low"
	BugPriorityHigh     BugPriority = "high"
	BugPriorityCritical BugPriority = "critical"
)

func (p BugPriority) rank() int {
	return slices.Index(bugPriorities, p)
}

func (p BugPriority) orHigh() BugPriority {
	if p.rank() >= 0 {
		return p
	}
	return BugPriorityHigh
}

// bugPriorities lists the priorities from least to most severe.
var bugPriorities = []BugPriority{BugPriorityLow, BugPriorityHigh, BugPriorityCritical}
