package domain

import (
	"strings"
	"unicode/utf8"
)

type Decision struct {
	Action       string `json:"action"`
	Reason       string `json:"reason,omitempty"`
	CategoryID   *int64 `json:"resolved_category_id,omitempty"`
	CategoryName string `json:"resolved_category_name,omitempty"`
}

func (d *Decision) Validate() bool {
	d.Reason = strings.TrimSpace(d.Reason)
	d.CategoryName = strings.TrimSpace(d.CategoryName)
	return (d.Action == "approve" || d.Action == "reject") &&
		(d.Action != "reject" || d.Reason != "") && (d.Action != "approve" || d.Reason == "") &&
		!strings.ContainsRune(d.Reason, 0) && !strings.ContainsRune(d.CategoryName, 0) &&
		utf8.ValidString(d.Reason) && utf8.ValidString(d.CategoryName) &&
		utf8.RuneCountInString(d.Reason) <= 1000 && utf8.RuneCountInString(d.CategoryName) <= 100 &&
		(d.CategoryID == nil || *d.CategoryID > 0 && *d.CategoryID <= 2147483647) &&
		(d.CategoryID == nil || d.CategoryName == "") &&
		(d.Action != "reject" || (d.CategoryID == nil && d.CategoryName == ""))
}

type Result struct {
	Status     string `json:"status"`
	ObjectID   *int64 `json:"result_object_id"`
	CategoryID *int64 `json:"result_category_id"`
}
