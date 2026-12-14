package loadgen

import (
	"fmt"
	"io"
	"text/tabwriter"
	"time"
)

// PrintReport renders a snapshot as an aligned table to w.
func PrintReport(w io.Writer, title string, elapsed time.Duration, snaps []OpSnapshot) {
	count, errs := Total(snaps)
	rps := 0.0
	if elapsed > 0 {
		rps = float64(count) / elapsed.Seconds()
	}

	fmt.Fprintf(w, "\n== %s (elapsed %s, %d reqs, %.1f req/s, %d errors) ==\n",
		title, elapsed.Round(time.Millisecond), count, rps, errs)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "OP\tCOUNT\tERRORS\tMIN\tAVG\tP50\tP90\tP99\tMAX")
	for _, s := range snaps {
		if s.Count == 0 {
			fmt.Fprintf(tw, "%s\t0\t0\t-\t-\t-\t-\t-\t-\n", s.Op)
			continue
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			s.Op, s.Count, s.Errors,
			s.Min.Round(time.Millisecond), s.Avg.Round(time.Millisecond),
			s.P50.Round(time.Millisecond), s.P90.Round(time.Millisecond),
			s.P99.Round(time.Millisecond), s.Max.Round(time.Millisecond))
	}
	tw.Flush()
}
