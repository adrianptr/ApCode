package tools

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

var openFileTool = tool{
	spec: Spec{
		Name:        "open_file",
		Description: "Show a file of the project in the editor of the user, so that they can look at it.",
		Schema:      schema(`{"path": {"type": "string"}}`, "path"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct{ Path string }
		if err := c.decode(&a); err != nil {
			return "", err
		}
		loc, err := s.resolve(c.ctx, a.Path, false)
		if err != nil {
			return "", err
		}
		c.title = "open " + loc.name()
		if loc.outside {
			return "", errors.New("only files of the project can be opened")
		}
		if info, err := os.Stat(loc.abs); err != nil || !info.Mode().IsRegular() {
			return "", errors.New("the file does not exist")
		}
		if s.cfg.Host == nil {
			return "", errors.New("there is no editor")
		}
		if err := s.cfg.Host.Open(loc.rel); err != nil {
			return "", err
		}
		return "opened " + loc.rel, nil
	},
}

var askUserTool = tool{
	spec: Spec{
		Name:        "ask_user",
		Description: "Ask the user a question with a few options to choose from. The user can also answer freely. Use it when you need a decision that you cannot make alone.",
		Schema: schema(`{
			"question": {"type": "string"},
			"options": {"type": "array", "items": {"type": "string"}, "description": "The choices offered."},
			"multiple": {"type": "boolean", "description": "Whether several options can be chosen."}
		}`, "question"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct {
			Question string   `json:"question"`
			Options  []string `json:"options"`
			Multiple bool     `json:"multiple"`
		}
		if err := c.decode(&a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Question) == "" {
			return "", errors.New("the question is empty")
		}
		if len(a.Options) > 12 {
			return "", errors.New("there are too many options: at most 12")
		}
		if s.cfg.Host == nil {
			return "", errors.New("there is no one to ask")
		}
		c.title = "ask " + a.Question
		answer, err := s.cfg.Host.Ask(c.ctx, Poll{Question: a.Question, Options: a.Options, Multiple: a.Multiple})
		if err != nil {
			return "", err
		}
		if answer.Skipped {
			c.text = "skipped"
			return "the user skipped the question", nil
		}
		var parts []string
		parts = append(parts, answer.Selected...)
		if answer.Other != "" {
			parts = append(parts, answer.Other)
		}
		c.text = strings.Join(parts, ", ")
		return fmt.Sprintf("the user answered: %s", strings.Join(parts, "; ")), nil
	},
}
