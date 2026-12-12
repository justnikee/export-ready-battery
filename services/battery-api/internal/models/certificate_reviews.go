package models

// CertificateReviewWindowDays is the default calendar horizon for upcoming reviews.
const CertificateReviewWindowDays = 30

// CertificateReview is the advisory schedule for a recorded batch certificate date.
type CertificateReview struct {
	Field           string  `json:"field"`
	CertType        string  `json:"cert_type"`
	DateLabel       string  `json:"date_label"`
	ReviewMonths    int     `json:"review_months"`
	DateStatus      string  `json:"date_status"`
	RecordedOn      *string `json:"recorded_on"`
	ReviewDueOn     *string `json:"review_due_on"`
	DaysUntilReview *int    `json:"days_until_review"`
}
