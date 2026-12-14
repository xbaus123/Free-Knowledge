package course

import (
	"errors"
	"fmt"
	"strings"
)

// Click questions show text or code and ask the learner to click the right
// part, or every right part. Authors wrap each clickable part in «…». Text
// without marks is clickable line by line. Regions are numbered from 0 in
// reading order; in line mode a region's number is its line's (blank lines
// count, but can't be clicked).
//
// src/lib/regions.ts parses the same format for display. Keep them in step.
const (
	regionOpen  = '«'
	regionClose = '»'
)

// maxClickContent caps a click question's text.
const maxClickContent = 20000

// Regions returns the clickable parts of a click question's content (or the
// devices on its diagram), in order. A blank string is a line that can't be clicked.
func (q QuizQuestion) Regions() ([]string, error) {
	if q.OnDiagram {
		if len(q.devices) == 0 {
			return nil, errors.New("needs a diagram to click on")
		}
		return q.devices, nil
	}
	if strings.TrimSpace(q.Content) == "" {
		return nil, errors.New(`needs "content" to click on`)
	}
	if len(q.Content) > maxClickContent {
		return nil, fmt.Errorf("has more than %d bytes of content", maxClickContent)
	}
	var regions []string
	clickable := 0
	if !strings.ContainsAny(q.Content, string([]rune{regionOpen, regionClose})) {
		for line := range strings.SplitSeq(q.Content, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				clickable++
			}
			regions = append(regions, line)
		}
	} else {
		var part strings.Builder
		open := false
		for _, r := range q.Content {
			switch {
			case r == regionOpen && open:
				return nil, errors.New("has a « inside another marked part")
			case r == regionOpen:
				open = true
				part.Reset()
			case r == regionClose && !open:
				return nil, errors.New("has a » without a « before it")
			case r == regionClose:
				open = false
				if strings.TrimSpace(part.String()) == "" {
					return nil, errors.New("has an empty marked part")
				}
				regions = append(regions, part.String())
				clickable++
			case open:
				part.WriteRune(r)
			}
		}
		if open {
			return nil, errors.New("has a « without a » after it")
		}
	}
	if clickable < 2 {
		return nil, errors.New("needs at least two clickable parts")
	}
	return regions, nil
}

// CheckClick reports what's wrong with a click question and its correct
// parts, if anything.
func (q QuizQuestion) CheckClick(correct []int) error {
	regions, err := q.Regions()
	if err != nil {
		return err
	}
	if len(correct) == 0 {
		return errors.New("needs at least one correct part")
	}
	if len(correct) > 1 && !q.Multiple {
		return errors.New(`has more than one correct part, so it needs "multiple": true`)
	}
	seen := map[int]bool{}
	for _, i := range correct {
		switch {
		case i < 0 || i >= len(regions):
			return fmt.Errorf("has no part %d (there are %d, counting from 0)", i, len(regions))
		case regions[i] == "":
			return fmt.Errorf("marks blank line %d as correct (counting from 0)", i)
		case seen[i]:
			return fmt.Errorf("lists correct part %d twice", i)
		}
		seen[i] = true
	}
	return nil
}
