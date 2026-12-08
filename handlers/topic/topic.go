// Package topic handles !topic, which records a topic and prepends it to the
// channel topic.
package topic

import (
	"goirc/db/model"
	"goirc/internal/responder"
	db "goirc/model"
)

const separator = " | "

// Channel reads and changes the channel topic.
type Channel interface {
	Topic() string
	SetTopic(topic string)
}

// Handle returns a handler that saves the matched text to the topics table
// and sets the channel topic to that text followed by the current topic.
func Handle(ch Channel) func(responder.Responder) error {
	return func(params responder.Responder) error {
		text := params.Match(1)
		if text == "" {
			return nil
		}

		q := model.New(db.DB)
		_, err := q.InsertTopic(params.Context(), model.InsertTopicParams{
			Nick: params.Nick(),
			Text: text,
		})
		if err != nil {
			return err
		}

		ch.SetTopic(Prepend(text, ch.Topic()))
		return nil
	}
}

// Prepend puts text in front of the current topic, separated by " | ".
func Prepend(text, current string) string {
	if current == "" {
		return text
	}
	return text + separator + current
}
