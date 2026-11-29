package pdf

import (
	"os"
	"strconv"
	"time"
)

// nowUTC formats the document creation stamp.
//
// It honours SOURCE_DATE_EPOCH, the reproducible-builds convention, so a
// document generated twice from the same data is byte-identical. That is what
// lets the checked-in sample PDFs be regenerated without producing a spurious
// diff on every run.
func nowUTC() string {
	t := time.Now()
	if v := os.Getenv("SOURCE_DATE_EPOCH"); v != "" {
		if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
			t = time.Unix(secs, 0)
		}
	}
	return t.UTC().Format("20060102150405") + "Z"
}
