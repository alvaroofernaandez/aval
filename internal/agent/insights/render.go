package insights

import (
	"encoding/json"
	"fmt"
	"io"
)

// RenderJSON writes the report as indented JSON.
func RenderJSON(w io.Writer, r Report) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

// Render writes the report as text: the ranking first, then the six blocks.
func Render(w io.Writer, r Report) error {
	var err error
	p := func(format string, a ...any) {
		if err == nil {
			_, err = fmt.Fprintf(w, format, a...)
		}
	}
	p("Scanned %d files, %d lines (%d corrupt, %d oversized skipped)\n", r.Scan.Files, r.Scan.Lines, r.Scan.Corrupt, r.Scan.Skipped)
	p("\nRanking (estimated turns lost)\n")
	for i, f := range r.Ranking {
		p("  %2d. %-12s %-32s x%-4d ~%d turns\n      %s\n", i+1, f.Kind, f.Name, f.Count, f.TurnsLost, f.Suggestion)
	}
	if len(r.Ranking) == 0 {
		p("  nothing to report\n")
	}
	counts := func(title string, cs []Count) {
		p("\n%s\n", title)
		for _, c := range cs {
			p("  %-40s %d\n", c.Name, c.Count)
		}
		if len(cs) == 0 {
			p("  none\n")
		}
	}
	counts("Complaints", r.Complaints)
	p("\nTool errors\n")
	for _, e := range r.Errors {
		p("  %-40s %d\n", e.Tool+" "+e.Type, e.Count)
	}
	if len(r.Errors) == 0 {
		p("  none\n")
	}
	counts("Denials", r.Denials)
	counts("Skills", r.Skills)
	if len(r.UnusedSkills) > 0 {
		p("\nSkills never used\n")
		for _, n := range r.UnusedSkills {
			p("  %s\n", n)
		}
	}
	p("\nCompactions: %d auto, %d manual, %d other\n", r.Compactions.Auto, r.Compactions.Manual, r.Compactions.Other)
	p("Interruptions: %d\n", r.Interruptions)
	return err
}
