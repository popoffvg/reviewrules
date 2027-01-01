package review

import "slices"

// BugLikelihood records whether normal use of this repo reaches a confirmed hypothesis.
type BugLikelihood string

// BugLikelihood values.
const (
	BugLikelihoodLikely   BugLikelihood = "likely"
	BugLikelihoodUnlikely BugLikelihood = "unlikely"
)

// orLikely reads a missing or invalid likelihood as likely, so a skipped field never hides a bug.
func (l BugLikelihood) orLikely() BugLikelihood {
	if slices.Contains(bugLikelihoods, l) {
		return l
	}
	return BugLikelihoodLikely
}

var bugLikelihoods = []BugLikelihood{BugLikelihoodLikely, BugLikelihoodUnlikely}
