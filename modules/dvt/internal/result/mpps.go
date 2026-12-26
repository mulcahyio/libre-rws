package result

// MPPS is what an mpps step sent and got back (evidence-model.md §8).
type MPPS struct {
	SOPInstanceUID string        `json:"sop_instance_uid"`
	TestID         string        `json:"test_id,omitempty"` // Patient ID of a made-up order (DVT-SRS-227)
	Final          string        `json:"final,omitempty"`   // none with phase start
	References     int           `json:"references"`        // instances named in the final N-SET
	Refusals       []MPPSRefusal `json:"refusals,omitempty"`
	LeftOpen       []string      `json:"left_open,omitempty"` // instances the target may still hold open (DVT-SRS-225)
}

// MPPSRefusal is one request LibreDVT made wrong on purpose.
type MPPSRefusal struct {
	Case           string `json:"case"`
	ExpectedStatus string `json:"expected_status"`
	Status         string `json:"status"`
	Credited       bool   `json:"credited"` // refused, and the valid requests of the step were accepted (DVT-SRS-223)
}

// MPPSStatement is shown with every mpps result (DVT-SRS-198, -222).
const MPPSStatement = "Only the target's answers were checked: the stored content was not read back. The requests listed as refusals were wrong on purpose, to see whether the target refuses them."
